package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"

	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/web"
)

func humanTerminal(stdinTTY, stdoutTTY bool) bool {
	return stdinTTY && stdoutTTY && os.Getenv("TERM") != "dumb" &&
		os.Getenv("TYCSWAP_NO_PROMPT") == "" && os.Getenv("CLAUDECODE") == "" && os.Getenv("CODEX_THREAD_ID") == ""
}

const menuActionEnv = "TYCSWAP_MENU_ACTION"

// menuStay keeps the menu open; an action returning anything else closes it
// with that exit code (a session the menu started).
const menuStay = -1

const menuTopTitle = "What do you want to do?"

var menuExecute = func(s ioStreams, args ...string) int {
	showMenuCommand(s, args)
	cmd := exec.Command(exePath(), args...)
	if len(args) == 0 || args[0] != "start" {
		cmd.Env = append(os.Environ(), "TYCSWAP_NO_PROMPT=1")
		if len(args) > 0 && args[0] == "switch" {
			cmd.Env = append(cmd.Env, menuActionEnv+"=1")
		}
		if len(args) > 0 && args[0] == "use" && sessionLinkPath != "" {
			cmd.Env = withStartVar(cmd.Env, secureStorageEnv, sessionLinkPath)
		}
	} else if len(args) == 2 && args[1] == "--check" {
		if mythosSessionDir != "" {
			cmd.Env = withFableStore(os.Environ(), mythosSessionDir)
		} else if fableSessionProcess {
			cmd.Env = withFableStore(os.Environ(), paths.FableStoreDir(paths.GetBackupRoot()))
		}
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, s.out, s.err
	// Ctrl-C stops the child (a server, the auto-switch loop); the menu stays.
	ignore := make(chan os.Signal, 1)
	signal.Notify(ignore, os.Interrupt)
	release := claimSigint()
	restore := menuSaveTerminal(s.in)
	err := cmd.Run()
	restore()
	release()
	signal.Stop(ignore)
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			return e.ExitCode()
		}
		fmt.Fprintln(s.err, err)
		return 1
	}
	return 0
}

// menuSaveTerminal saves the terminal's state and returns what puts it back:
// a full-screen child that was killed leaves the terminal raw.
var menuSaveTerminal = func(in io.Reader) func() {
	f, ok := in.(*os.File)
	if !ok || !term.IsTerminal(f.Fd()) {
		return func() {}
	}
	state, err := term.GetState(f.Fd())
	if err != nil {
		return func() {}
	}
	return func() { _ = term.Restore(f.Fd(), state) }
}

// menuPause holds the output of a command on screen until Enter, a line
// feed or, from a raw terminal, a carriage return.
var menuPause = func(s ioStreams, note string) {
	fmt.Fprint(s.err, note+"Enter: back to the menu ")
	if s.in == nil {
		fmt.Fprintln(s.err)
		return
	}
	var b [1]byte
	for {
		if n, err := s.in.Read(b[:]); err != nil || n == 1 && (b[0] == '\n' || b[0] == '\r') {
			break
		}
	}
}

// menuRun runs a command for its output: the menu waits for Enter after it.
func menuRun(s ioStreams, args ...string) int {
	s = menuStreams(s)
	if menuOpensBrowser(args) {
		fmt.Fprintln(s.err, "Running the sign-in: finish it in the browser that opens, then come back here.")
	}
	code := menuExecute(s, args...)
	menuDone(s, args, code, true)
	if code == 0 && slices.Equal(args, []string{"upgrade"}) {
		menuVersion = menuInstalledVersion()
	}
	return code
}

// menuRunScreen runs a full-screen command (tui, watch): quitting it
// returns to the menu, which waits only after a failure.
func menuRunScreen(s ioStreams, args ...string) int {
	code := menuExecute(s, args...)
	menuDone(s, args, code, false)
	return code
}

// menuDone shows how a command ended before the pause: an outcome the
// command reports by its exit code, a stop, or a failure.
func menuDone(s ioStreams, args []string, code int, pause bool) {
	note, outcome := menuOutcomes(args)[code]
	switch {
	case outcome:
		menuPause(s, fmt.Sprintf("%s (exit %d) · ", note, code))
	case code == 130:
		menuPause(s, "stopped (exit 130) · ")
	case code != 0:
		menuPause(s, fmt.Sprintf("failed (exit %d) · ", code))
	case pause:
		menuPause(s, "")
	}
}

// menuOutcomes are the exit codes that report an outcome, not a failure:
// one auto-switch tick's (reference, auto, Exit status).
func menuOutcomes(args []string) map[int]string {
	if len(args) > 1 && args[0] == "auto" && slices.Contains(args, "--once") {
		return map[int]string{2: "no switch needed", 3: "blocked: no account to switch to"}
	}
	return nil
}

// menuOpensBrowser reports whether a command starts a browser sign-in at
// once; the sign-in walk asks before each one and may find none.
func menuOpensBrowser(args []string) bool {
	switch {
	case len(args) >= 2 && args[0] == "add" && slices.Contains(args, "--login"):
		return true
	case len(args) >= 2 && args[0] == "codex" && args[1] == "login":
		return !slices.Contains(args, "--device-auth")
	case len(args) >= 2 && args[0] == "agy" && args[1] == "login":
		return !slices.Contains(args, "--no-browser")
	}
	return false
}

// menuConfirms is whether the menu asks Cancel / Continue before a command:
// one that changes state or signs in, unless the command asks its own
// question that no flag answers (remove's and purge's [y/N], the sign-in
// walk's Enter to open the browser), so a person is asked once. Every row
// and All commands… ask through it.
func menuConfirms(args []string) bool {
	has := func(word string) bool { return slices.Contains(args, word) }
	if len(args) == 0 || has("--help") {
		return false
	}
	switch args[0] {
	case "list", "status", "help", "--version", "tui", "watch", "web", "remove", "purge", "login", "fable":
		return false
	case "codex", "agy":
		return len(args) > 1 && args[1] != "list" && args[1] != "status"
	case "cvp":
		return has("--check")
	case "models":
		return !has("--list")
	case "start":
		return !has("--list") && !has("show") && !has("--check")
	case "auto":
		return !has("status") && !has("--dry-run")
	case "config":
		return has("set") || has("unset")
	case "alias":
		return len(args) > 1
	case "migrate":
		return !has("--dry-run")
	case "app":
		return has("on") || has("off")
	}
	return true
}

// menuDo runs a command as every row does: the question first when
// menuConfirms asks one, with the lines above it that name the account and
// what the command does, then the command and the pause after it.
func menuDo(s ioStreams, question string, above []string, args ...string) {
	if menuConfirms(args) && !menuConfirm(s, question, above...) {
		return
	}
	menuRun(s, args...)
}

// menuCommandLine is a command as the confirmation of All commands… names it.
func menuCommandLine(args []string) string {
	words := []string{"tycswap"}
	for _, word := range args {
		word = termsafe.Strip(word)
		if strings.ContainsAny(word, " \t\"'`$\\;|&()<>*?[]{}!#~") || word == "" {
			word = posixQuote(word)
		}
		words = append(words, word)
	}
	return strings.Join(words, " ")
}

// menuAccounts reads the accounts from what is stored and cached: without a
// network client no usage is fetched, no token refreshed and no profile
// asked; without migrations and the org backfill it takes no lock and
// writes nothing; on macOS it reads no Keychain item per account. A roster
// that cannot be read is its error, not an empty store.
var menuAccounts = func(s ioStreams) ([]reporting.AccountSnapshot, error) {
	sw, err := newSwitcher(store.Options{Keychain: menuKeychain{keychain.Security{}}, Stderr: s.err, SkipMigrations: true})
	if err != nil {
		return nil, err
	}
	sw.Store = sw.Store.WithoutBackfill()
	if _, err := sw.Store.SequenceForUpdate(); err != nil {
		return nil, err
	}
	var agySw *agyswitcher.Switcher
	if agyIsPresent() {
		agySw = newQuietAgySwitcher()
	}
	src := providers.NewMultiSnapshotSource(context.Background(), sw, newQuietCodexSwitcher(), agySw)
	snapshot := src.AccountsSnapshot(map[string]bool{})
	if snapshot == nil {
		return nil, fmt.Errorf("accounts are unavailable")
	}
	return snapshot.Accounts, nil
}

// menuKeychain is the menu's Keychain: tycswap's own items (a backup per
// account, which macOS keeps in the Keychain) read as absent without asking
// it, Claude Code's live login is read, and nothing is written.
type menuKeychain struct{ keychain.KeychainClient }

func (k menuKeychain) Get(service, account string) (string, bool, error) {
	if service == keychain.BackupService {
		return "", false, nil
	}
	return k.KeychainClient.Get(service, account)
}

func (k menuKeychain) Exists(service, account string) bool {
	return service != keychain.BackupService && k.KeychainClient.Exists(service, account)
}

func (menuKeychain) Set(string, string, string) error { return errMenuReadOnly }

func (menuKeychain) Delete(string, string) error { return errMenuReadOnly }

var errMenuReadOnly = errors.New("the menu's account read writes nothing")

var runHumanMenu = humanMenu

// menuLinux reports whether linked sessions can move here (Linux, WSL).
var menuLinux = func() bool { return runtime.GOOS == "linux" }

// menuSections are the names tycswap menu takes; web.ValidMenuSection adds
// the dashboard's login and login:N.
var menuSections = []string{"main", "accounts", "switch", "start", "login", "add", "manage", "sessions", "auto", "transfer", "dashboards", "update", "commands"}

func menuCommand(prog string, args []string, s ioStreams, terminal bool) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintf(s.out, "usage: %s menu [SECTION]\n\nChoose an action interactively. Escape goes back; closing the menu leaves the tray running.\nSections: %s.\n", prog, strings.Join(menuSections, ", "))
		return 0
	}
	if len(args) > 1 || len(args) == 1 && !slices.Contains(menuSections, args[0]) && !web.ValidMenuSection(args[0]) {
		return subError(prog+" menu", s.err, "expected one of "+strings.Join(menuSections, ", "))
	}
	if !terminal {
		return subError(prog+" menu", s.err, "an interactive terminal is required")
	}
	start := ""
	if len(args) == 1 {
		start = args[0]
	}
	return runHumanMenu(prog, start, s)
}

// menuStreams gives a missing writer a sink.
func menuStreams(s ioStreams) ioStreams {
	if s.out == nil {
		s.out = io.Discard
	}
	if s.err == nil {
		s.err = io.Discard
	}
	return s
}

func humanMenu(prog, start string, s ioStreams) int {
	s = menuStreams(s)
	if code, blocked := guardRoot(s.err); blocked {
		return code
	}
	if start != "" && start != "main" {
		if code := menuSection(prog, start, s); code != menuStay {
			return code
		}
	}
	for {
		accounts, err := menuAccounts(s)
		width := menuWidth(s.err)
		for _, line := range menuHeader(accounts, err, paths.GetBackupRoot(), width) {
			fmt.Fprintln(s.err, line)
		}
		items := menuTopItems(prog, accounts)
		labels := append(menuLabels(items), "Close")
		i, _, ok := askMenu(s, menuTopTitle, labels, "")
		if !ok || i == len(items) {
			return 0
		}
		if code := items[i].run(s); code != menuStay {
			return code
		}
	}
}

// menuSection opens one section of the top screen, as tycswap menu S does.
func menuSection(prog, name string, s ioStreams) int {
	if strings.HasPrefix(name, "login:") {
		name = "login"
	}
	for _, item := range menuTopItems(prog, nil) {
		if item.section == name {
			return item.run(s)
		}
	}
	return menuStay
}

// menuItem is one entry of a screen: the action in words and the command it
// runs as the hint.
type menuItem struct {
	label, hint, section string
	run                  func(ioStreams) int
}

func menuTopItems(prog string, accounts []reporting.AccountSnapshot) []menuItem {
	signIn := "Sign in…"
	if n := len(menuNeededLogins(accounts)); n > 0 {
		signIn = fmt.Sprintf("Sign in… (%d needed)", n)
	}
	auto := "Auto-switch: " + onOffWord(autoSwitchOn(paths.GetBackupRoot())) + "…"
	stay := func(f func(ioStreams)) func(ioStreams) int {
		return func(s ioStreams) int { f(s); return menuStay }
	}
	p := menuProviders()
	// A hint names Claude's commands, or without Claude the other providers'.
	hint := func(claude, codex, agy string) string {
		if p.claude {
			return claude
		}
		return p.hint("", codex, agy)
	}
	items := menuOnly(p.any(),
		menuItem{"Accounts and usage", hint("list, status", "codex list", "agy list"), "accounts", stay(menuAccountsAndUsage)},
		menuItem{"Switch account…", hint("switch (default, Fable, Mythos)", "codex switch", "agy switch"), "switch", stay(menuSwitch)})
	items = append(items, menuOnly(p.claude,
		menuItem{"Start a session…", "start, next start", "start", menuStart},
		menuItem{signIn, "login", "login", stay(menuSignIn)})...)
	items = append(items, menuOnly(p.any(),
		menuItem{"Add account…", p.hint("add, add-token", "codex", "agy"), "add", stay(menuAdd)},
		menuItem{"Manage an account…", "alias, move, models, marks, remove", "manage", stay(menuManage)})...)
	items = append(items, menuOnly(p.claude, menuItem{"Sessions…", "use", "sessions", stay(menuSessions)})...)
	items = append(items, menuItem{auto, "auto, settings", "auto", stay(menuAuto)})
	items = append(items, menuOnly(p.any(),
		menuItem{"Import / export…", hint("export, import, purge", "codex export", "agy export"), "transfer", stay(menuTransfer)})...)
	return append(items,
		menuItem{"Dashboards…", "tui, web, tray", "dashboards", stay(func(s ioStreams) { menuDashboards(prog, s) })},
		menuItem{"Update and version…", "upgrade", "update", stay(menuUpdate)},
		menuItem{"All commands…", "every command and option", "commands", menuCommands})
}

// menuLabels lines the hints up in one column; labels and hints are plain
// text, readable without colour.
func menuLabels(items []menuItem) []string {
	width := 0
	for _, item := range items {
		width = max(width, utf8.RuneCountInString(item.label))
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.label
		if item.hint != "" {
			out[i] += strings.Repeat(" ", width-utf8.RuneCountInString(item.label)+2) + item.hint
		}
	}
	return out
}

// menuLoop shows a sub-menu until Back or Escape; items is read again
// each time, so labels follow what an action changed.
func menuLoop(s ioStreams, title string, items func() []menuItem) int {
	s = menuStreams(s)
	for {
		list := items()
		i, _, ok := askMenu(s, title, append(menuLabels(list), "Back"), "")
		if !ok || i == len(list) {
			return menuStay
		}
		if code := list[i].run(s); code != menuStay {
			return code
		}
	}
}

// menuShow is an entry that runs a command for its output.
func menuShow(label string, args ...string) menuItem {
	return menuAct(label, "", nil, args...)
}

// menuAct is an entry that runs a command: menuConfirms decides whether the
// question comes first, the lines above it say what the command does.
func menuAct(label, question string, above []string, args ...string) menuItem {
	return menuItem{label: label, hint: strings.Join(args, " "), run: func(s ioStreams) int {
		menuDo(s, question, above, args...)
		return menuStay
	}}
}

// menuUnsupported is an entry that does not apply here: choosing it says why.
func menuUnsupported(label, hint, why string) menuItem {
	return menuItem{label: label, hint: hint, run: func(s ioStreams) int {
		fmt.Fprintln(s.err, why)
		return menuStay
	}}
}

// menuConfirm asks Cancel / Continue. The question is short, the action and
// the account first ("Remove Account-2?"): the prompt cuts a long question
// from the left. What it does and the address go on the lines above.
func menuConfirm(s ioStreams, question string, above ...string) bool {
	if question == "" {
		question = "Run this command?"
	}
	for _, line := range above {
		fmt.Fprintln(s.err, termsafe.Strip(line))
	}
	i, _, ok := askMenu(s, question, []string{"Cancel", "Continue"}, "")
	return ok && i == 1
}

// menuChoose asks for one of choices; every list ends with Back, which
// returns false as Escape does.
func menuChoose(s ioStreams, title string, choices []string) (int, bool) {
	i, _, ok := askMenu(s, title, append(slices.Clone(choices), "Back"), "")
	return i, ok && i < len(choices)
}

// menuTruncate cuts a line to the width as the prompt cuts its rows.
func menuTruncate(line string, width int) string {
	runes := []rune(line)
	if width < 2 || len(runes) <= width-1 {
		return line
	}
	return string(runes[:width-2]) + "…"
}
