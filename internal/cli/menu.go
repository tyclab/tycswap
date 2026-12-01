package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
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
	err := cmd.Run()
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

// menuPause holds the output of a command on screen until Enter.
var menuPause = func(s ioStreams, note string) {
	fmt.Fprint(s.err, note+"Enter: back to the menu ")
	if s.in == nil {
		fmt.Fprintln(s.err)
		return
	}
	var b [1]byte
	for {
		if n, err := s.in.Read(b[:]); err != nil || n == 1 && b[0] == '\n' {
			break
		}
	}
}

// menuRun runs a command for its output: the menu waits for Enter after it.
func menuRun(s ioStreams, args ...string) int {
	s = menuStreams(s)
	if menuIsSignIn(args) {
		fmt.Fprintln(s.err, "Running the sign-in: finish it in the browser that opens, then come back here.")
	}
	code := menuExecute(s, args...)
	menuDone(s, code, true)
	return code
}

// menuRunScreen runs a full-screen command (tui, watch): quitting it
// returns to the menu, which waits only after a failure.
func menuRunScreen(s ioStreams, args ...string) int {
	code := menuExecute(s, args...)
	menuDone(s, code, false)
	return code
}

func menuDone(s ioStreams, code int, pause bool) {
	switch {
	case code == 130:
		menuPause(s, "stopped (exit 130) · ")
	case code != 0:
		menuPause(s, fmt.Sprintf("failed (exit %d) · ", code))
	case pause:
		menuPause(s, "")
	}
}

func menuIsSignIn(args []string) bool {
	switch {
	case len(args) >= 2 && args[0] == "add" && slices.Contains(args, "--login"):
		return true
	case len(args) >= 1 && args[0] == "login" && !slices.Contains(args, "--list") && !slices.Contains(args, "--help"):
		return true
	case len(args) == 2 && args[0] == "fable" && args[1] == "--login":
		return true
	}
	return len(args) >= 2 && args[0] == "codex" && args[1] == "login"
}

// menuAccounts reads the accounts from what is stored and cached: without a
// network client no usage is fetched, no token refreshed and no profile asked.
var menuAccounts = func(s ioStreams) ([]reporting.AccountSnapshot, error) {
	sw, err := newSwitcher(store.Options{Keychain: keychain.Security{}, Stderr: s.err})
	if err != nil {
		return nil, err
	}
	src := providers.NewMultiSnapshotSource(context.Background(), sw, newQuietCodexSwitcher())
	snapshot := src.AccountsSnapshot(map[string]bool{})
	if snapshot == nil {
		return nil, fmt.Errorf("accounts are unavailable")
	}
	return snapshot.Accounts, nil
}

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
	return []menuItem{
		{"Accounts and usage", "list, status", "accounts", stay(menuAccountsAndUsage)},
		{"Switch account…", "switch (default, Fable, Mythos)", "switch", stay(menuSwitch)},
		{"Start a session…", "start, next start", "start", menuStart},
		{signIn, "login", "login", stay(menuSignIn)},
		{"Add account…", "add, add-token, codex", "add", stay(menuAdd)},
		{"Manage an account…", "alias, move, models, marks, remove", "manage", stay(menuManage)},
		{"Sessions…", "use", "sessions", stay(menuSessions)},
		{auto, "auto, settings", "auto", stay(menuAuto)},
		{"Import / export…", "export, import, purge", "transfer", stay(menuTransfer)},
		{"Dashboards…", "tui, web, tray", "dashboards", stay(func(s ioStreams) { menuDashboards(prog, s) })},
		{"Update and version…", "upgrade", "update", stay(menuUpdate)},
		{"All commands…", "every command and option", "commands", stay(menuCommands)},
	}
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
	return menuItem{label: label, hint: strings.Join(args, " "), run: func(s ioStreams) int {
		menuRun(s, args...)
		return menuStay
	}}
}

// menuAct is an entry that changes state: one confirmation, then the command.
func menuAct(label, question string, args ...string) menuItem {
	return menuItem{label: label, hint: strings.Join(args, " "), run: func(s ioStreams) int {
		if menuConfirm(s, question) {
			menuRun(s, args...)
		}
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

func menuConfirm(s ioStreams, question string) bool {
	i, _, ok := askMenu(s, question, []string{"Cancel", "Continue"}, "")
	return ok && i == 1
}

// menuTruncate cuts a line to the width as the prompt cuts its rows.
func menuTruncate(line string, width int) string {
	runes := []rune(line)
	if width < 2 || len(runes) <= width-1 {
		return line
	}
	return string(runes[:width-2]) + "…"
}
