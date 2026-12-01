// Tests of the menu's top screen and its interaction style (DESIGN A139):
// the status header, the entries per platform, a store without a roster,
// one confirmation before a change, the pause after output, the failure
// line, and keys through both renderers.
package cli

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/version"
	"github.com/tyclab/tycswap/internal/wincred"
)

// headerAccounts: the default login and the Fable store on #11, the Mythos
// login on #8 at its limit, three Mythos logins to sign in.
func headerAccounts(t *testing.T) []reporting.AccountSnapshot {
	t.Helper()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	old := menuNow
	t.Cleanup(func() { menuNow = old })
	menuNow = func() time.Time { return now }
	age := 30.0
	fetched := float64(now.Unix()) - age
	entry := func(u map[string]any) usage.UsageEntry {
		return usage.UsageEntry{LastGood: u, AgeS: &age, FetchedAt: &fetched}
	}
	ok := reporting.LoginState{Status: reporting.LoginOK}
	needed := reporting.LoginState{Lineage: reporting.LineageMythos, Status: reporting.LoginNone, Needed: true}
	logins := func(mythos reporting.LoginState) *reporting.AccountLogins {
		return &reporting.AccountLogins{Default: ok, Fable: ok, Mythos: mythos}
	}
	return []reporting.AccountSnapshot{
		{Number: "7", Email: "seven@example.com", Kind: "oauth", Logins: logins(needed)},
		{Number: "8", Email: "other@example.com", Kind: "oauth", Logins: logins(ok), MythosLogin: &reporting.MythosLogin{Status: reporting.FableLoginOK, Live: true},
			Usage: entry(map[string]any{"seven_day": map[string]any{"pct": 30.0}, "scoped": []any{
				map[string]any{"name": "Mythos", "pct": 100.0, "resets_at": "2026-12-05T12:00:00Z"}}})},
		{Number: "11", Email: "name@example.com", Kind: "oauth", IsActive: true, Logins: logins(needed),
			FableLogin: &reporting.FableLogin{Status: reporting.FableLoginOK, Live: true},
			Usage:      entry(map[string]any{"seven_day": map[string]any{"pct": 12.0}, "scoped": []any{map[string]any{"name": "Fable", "pct": 40.0}}})},
		{Number: "12", Email: "twelve@example.com", Kind: "oauth", Logins: logins(needed)},
	}
}

// menuVersionIs makes the header's version v for the test.
func menuVersionIs(t *testing.T, v string) {
	t.Helper()
	old := menuVersion
	t.Cleanup(func() { menuVersion = old })
	menuVersion = v
}

func TestMenuHeaderFromTheCache(t *testing.T) {
	cleanHome(t)
	menuVersionIs(t, "v0.28.0")
	root := paths.GetBackupRoot()
	writeFile(t, filepath.Join(root, "cache", "update_check.json"), `{"timestamp": 1, "data": "v99.0.0"}`)
	got := menuHeader(headerAccounts(t), nil, root, 120)
	want := []string{
		"tycswap 0.28.0 · auto-switch off · 4 accounts",
		"  default  #11 name@example.com     7d 12% · Fable 40%",
		"  Fable    #11 name@example.com",
		"  Mythos   #8  other@example.com    at limit: Mythos · back Dec 5",
		"  ! 3 logins need a sign-in: Mythos on 7, 11, 12",
		"  ! Update waiting: tycswap 99.0.0 (Update and version…)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("header:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for i, line := range menuHeader(headerAccounts(t), nil, root, 30) {
		if n := len([]rune(line)); n > 29 || n == 29 && !strings.HasSuffix(line, "…") {
			t.Errorf("line %d is %d runes at width 30: %q", i, n, line)
		}
	}
	empty := menuHeader(nil, nil, root, 120)
	if !strings.Contains(empty[0], "0 accounts") || !slices.Contains(empty, "  ! No account yet: Add account… signs one in") {
		t.Fatalf("empty store header = %q", empty)
	}
}

// The header reads the snapshot without a fetch: no usage request and no
// token refresh, whatever the cache holds.
func TestMenuHeaderAsksNoProvider(t *testing.T) {
	fixtureSwitcher(t)
	prevEUID := geteuid
	geteuid = func() int { return 1000 }
	t.Cleanup(func() { geteuid = prevEUID })
	calls := 0
	client := &oauth.FakeClient{
		UsageFn: func(context.Context, string) (map[string]any, error) { calls++; t.Log("usage"); return nil, nil },
		RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
			calls++
			t.Log("refresh")
			return oauth.RefreshOutcome{Error: oauth.ErrTransient}
		},
		ProfileFn: func(context.Context, string) *oauth.Identity { calls++; t.Log("profile"); return nil },
	}
	// A switcher built with a network client gets the counting fake.
	prev := newSwitcher
	t.Cleanup(func() { newSwitcher = prev })
	newSwitcher = func(opts store.Options) (*core.Switcher, error) {
		if opts.OAuth != nil {
			opts.OAuth = client
		}
		opts.Keychain, opts.WinCred, opts.Stderr = keychain.NewFake(), wincred.NewFake(), io.Discard
		return core.New(opts)
	}
	var errb bytes.Buffer
	menuScript(t)
	if code := humanMenu("tycswap", "", ioStreams{out: io.Discard, err: &errb}); code != 0 {
		t.Fatal(code)
	}
	if calls != 0 || !strings.Contains(errb.String(), "tycswap "+version.Display()+" · auto-switch") || strings.Contains(errb.String(), "0 accounts") {
		t.Fatalf("%d provider calls; stderr %q", calls, errb.String())
	}
}

var approvedTop = []string{"Accounts and usage", "Switch account…", "Start a session…", "Sign in… (3 needed)", "Add account…",
	"Manage an account…", "Sessions…", "Auto-switch: off…", "Import / export…", "Dashboards…", "Update and version…", "All commands…", "Close"}

var approvedHints = []string{"list, status", "switch (default, Fable, Mythos)", "start, next start", "login", "add, add-token, codex",
	"alias, move, models, marks, remove", "use", "auto, settings", "export, import, purge", "tui, web, tray", "upgrade", "every command and option", ""}

// The approved entries, in order, with their hints, on every platform; an
// entry that does not apply says why when chosen.
func TestMenuTopScreenPerPlatform(t *testing.T) {
	for _, tc := range []struct {
		name         string
		linux, fable bool
	}{{"Linux", true, true}, {"Windows", false, true}, {"macOS", false, false}} {
		t.Run(tc.name, func(t *testing.T) {
			cleanHome(t)
			fableMenuPlatform(t, tc.fable)
			old := menuLinux
			t.Cleanup(func() { menuLinux = old })
			menuLinux = func() bool { return tc.linux }
			manageAccount(t, headerAccounts(t)...)
			commands := workflowCommands(t)
			offered := menuScript(t)
			humanMenu("tycswap", "", ioStreams{})
			rows := offered[menuTopTitle]
			if len(rows) != len(approvedTop) {
				t.Fatalf("top screen = %q", rows)
			}
			for i, row := range rows {
				if menuLabelOf(row) != approvedTop[i] || !strings.HasSuffix(row, approvedHints[i]) {
					t.Errorf("entry %d = %q, want %q with %q", i, row, approvedTop[i], approvedHints[i])
				}
			}
			explain := func(why string, picks ...string) {
				t.Helper()
				var errb strings.Builder
				menuStrictScript(t, picks...)
				humanMenu("tycswap", "", ioStreams{err: &errb})
				if strings.Contains(errb.String(), why) == (tc.linux && why == menuNoSessions || tc.fable && why != menuNoSessions) {
					t.Errorf("%q: stderr %q, reason %q", picks, errb.String(), why)
				}
			}
			explain(menuNoSessions, "Sessions")
			explain(menuNoSessions, "All commands", "use mythos")
			explain(menuNoFable, "Switch account", "Fable store: choose")
			explain(menuNoMythos, "Start a session", "Start on Mythos")
			explain(menuNoMythos, "Sign in", "Mythos logins")
			if !tc.linux && !tc.fable && len(*commands) != 0 {
				t.Errorf("an entry that does not apply ran %q", *commands)
			}
		})
	}
}

// A fresh install without a roster: the top screen and every sub-menu open,
// and each entry that asks for an account offers Add account… instead.
func TestMenuWorksWithoutARoster(t *testing.T) {
	fakeSwitcher(t)
	fableMenuPlatform(t, true)
	storeMenuRows(t)
	oldLinux, oldStart := menuLinux, menuStartSession
	t.Cleanup(func() { menuLinux, menuStartSession = oldLinux, oldStart })
	menuLinux = func() bool { return true }
	menuStartSession = func(ioStreams, []string, string) int { t.Error("started a session"); return 0 }
	workflowCommands(t)
	menuPauses(t)
	var errb strings.Builder
	offered := menuScript(t)
	humanMenu("tycswap", "", ioStreams{err: &errb})
	if !strings.Contains(errb.String(), "0 accounts") || !strings.Contains(errb.String(), "No account yet") {
		t.Fatalf("header %q", errb.String())
	}
	offerAdd := 0
	for _, top := range offered[menuTopTitle] {
		top = menuLabelOf(top)
		if top == "Close" {
			continue
		}
		sub := menuScript(t, top)
		humanMenu("tycswap", "", ioStreams{err: io.Discard})
		var title string
		for name := range sub {
			if name != menuTopTitle {
				title = name
			}
		}
		if title == "No account yet" {
			offerAdd++
			continue
		}
		for _, entry := range sub[title] {
			if entry == "Back" {
				continue
			}
			picks := menuScript(t, top, menuLabelOf(entry))
			humanMenu("tycswap", "", ioStreams{err: io.Discard})
			if rows, ok := picks["No account yet"]; ok {
				offerAdd++
				if menuLabelOf(rows[0]) != "Add account…" {
					t.Errorf("%s → %s offers %q", top, entry, rows)
				}
			}
		}
	}
	if offerAdd < 5 {
		t.Errorf("Add account… offered in place %d times", offerAdd)
	}
}

// menuChanges is whether a command changes state or signs in, judged here
// apart from the menu's code.
func menuChanges(argv []string) bool {
	has := func(word string) bool { return slices.Contains(argv, word) }
	switch argv[0] {
	case "codex":
		return argv[1] != "list" && argv[1] != "status" && argv[1] != "--help"
	case "list", "status", "tui", "watch", "web", "help", "--version":
		return false
	case "cvp":
		return has("--check")
	case "login", "models":
		return !has("--list") && !has("--help")
	case "start":
		return !has("--list") && !has("show") && !has("--check")
	case "auto":
		return !has("status") && !has("--dry-run")
	case "config":
		return has("set") || has("unset")
	case "alias":
		return len(argv) > 1 && !has("--help")
	case "migrate":
		return !has("--dry-run")
	case "app":
		return has("on") || has("off")
	}
	return !has("--help")
}

// menuChildAsks is whether a command asks its own question that no flag
// answers, so the menu asks none: remove's and purge's [y/N], the sign-in
// walk's question before each browser sign-in.
func menuChildAsks(argv []string) bool {
	switch argv[0] {
	case "remove", "purge":
		return true
	case "login":
		return !slices.Contains(argv, "--list") && !slices.Contains(argv, "--help")
	case "fable":
		return slices.Contains(argv, "--login")
	}
	return false
}

// Every row that changes state asks Cancel / Continue first, and Cancel runs
// nothing; a row whose command asks itself asks nothing first; every row
// that prints waits for Enter after it.
func TestMenuConfirmsEveryChangeAndPausesAfterOutput(t *testing.T) {
	for i, row := range menuCoverageTable("") {
		if row.picks == nil {
			continue
		}
		t.Run(row.command+" "+row.option+" "+strings.Join(row.argv, " "), func(t *testing.T) {
			dir := t.TempDir()
			commands, pauses := coverageFixture(t, dir)
			row := menuCoverageTable(dir)[i]
			if row.setup != nil {
				row.setup(t)
			}
			last := -1
			for j, pick := range row.picks {
				if pick == "Continue" {
					last = j
				}
			}
			switch {
			case menuChildAsks(row.argv):
				if last >= 0 {
					t.Fatalf("%q asks itself, and the menu asks first", row.argv)
				}
			case menuChanges(row.argv):
				if last < 0 {
					t.Fatalf("%q changes state without a confirmation", row.argv)
				}
				picks := slices.Clone(row.picks)
				picks[last] = "Cancel"
				menuStrictScript(t, picks...)
				humanMenu("tycswap", "", ioStreams{out: io.Discard, err: io.Discard})
				if slices.ContainsFunc(*commands, func(c []string) bool { return slices.Equal(c, row.argv) }) {
					t.Fatalf("Cancel ran %q", row.argv)
				}
				return
			}
			menuStrictScript(t, row.picks...)
			humanMenu("tycswap", "", ioStreams{out: io.Discard, err: io.Discard})
			screen := row.argv[0] == "tui" || row.argv[0] == "watch" || menuIsSession(row.argv)
			if len(*pauses) == 0 == !screen {
				t.Fatalf("%q: pauses %q", row.argv, *pauses)
			}
		})
	}
	t.Run("All commands", func(t *testing.T) {
		dir := t.TempDir()
		coverageFixture(t, dir)
		offered := menuScript(t)
		menuCommands(ioStreams{err: io.Discard})
		for i := range offered["Choose a command"] {
			if offered["Choose a command"][i] == "Back" {
				continue
			}
			for _, answer := range []string{"Cancel", "Continue"} {
				menuWalkCommand(t, dir, i, answer)
			}
		}
	})
}

// menuWalkCommand runs All commands… entry i with its first choices and
// answer to a confirmation, and checks the question and the pause.
func menuWalkCommand(t *testing.T, dir string, i int, answer string) {
	t.Helper()
	commands, pauses := workflowCommands(t), menuPauses(t)
	asked, entry := false, ""
	old := askMenu
	defer func() { askMenu = old }()
	askMenu = func(_ ioStreams, title string, choices []string, _ string) (int, string, bool) {
		menuEndsWithBack(t, title, choices)
		switch {
		case title == "Choose a command":
			entry = choices[i]
			return i, "", true
		case slices.Equal(choices, []string{"Cancel", "Continue"}):
			asked = true
			if menuAsked != nil {
				menuAsked[title] = true
			}
			return slices.Index(choices, answer), "", true
		case choices != nil:
			return 0, "", true
		case title == "Save export to":
			return 0, filepath.Join(dir, answer+".tycswap"), true
		case title == "File to import":
			return 0, filepath.Join(dir, "accounts.tycswap"), true
		case title == "Claude status-line JSON file":
			return 0, filepath.Join(dir, "accounts.tycswap"), true
		}
		return 0, "7", true
	}
	oldStart, oldWeb := menuStartSession, menuOpenWeb
	defer func() { menuStartSession, menuOpenWeb = oldStart, oldWeb }()
	menuStartSession = func(_ ioStreams, args []string, _ string) int {
		*commands = append(*commands, append([]string{"start"}, args...))
		return 0
	}
	menuOpenWeb = func(string, ioStreams) int { *commands = append(*commands, []string{"web", "--reuse"}); return 0 }
	menuCommands(ioStreams{out: io.Discard, err: io.Discard})
	if len(*commands) == 0 {
		if !asked && answer == "Continue" {
			t.Logf("%s: no command reached", entry)
		}
		return
	}
	argv := (*commands)[0]
	switch {
	case answer == "Cancel" && asked:
		t.Errorf("%s: Cancel ran %q", entry, argv)
	case menuChildAsks(argv) && asked:
		t.Errorf("%s: %q asks itself, and the menu asked first", entry, argv)
	case !menuChildAsks(argv) && menuChanges(argv) != asked:
		t.Errorf("%s: %q asked %v", entry, argv, asked)
	case menuIsSession(argv) || argv[0] == "tui" || argv[0] == "watch":
	case len(*pauses) == 0:
		t.Errorf("%s: %q did not wait after its output", entry, argv)
	}
}

func TestMenuFailureLineAndPause(t *testing.T) {
	cleanHome(t)
	readLine := menuPause
	oldExec := menuExecute
	t.Cleanup(func() { menuExecute = oldExec })
	for _, tc := range []struct {
		args []string
		code int
		want []string
	}{
		{[]string{"status"}, 0, []string{""}},
		{[]string{"status"}, 3, []string{"failed (exit 3) · "}},
		{[]string{"web"}, 130, []string{"stopped (exit 130) · "}},
		{[]string{"tui"}, 0, nil},
		{[]string{"tui"}, 2, []string{"failed (exit 2) · "}},
		{[]string{"auto", "--once"}, 2, []string{"no switch needed (exit 2) · "}},
		{[]string{"auto", "--once", "--dry-run"}, 3, []string{"blocked: no account to switch to (exit 3) · "}},
		{[]string{"auto", "--once"}, 1, []string{"failed (exit 1) · "}},
		{[]string{"auto", "status"}, 2, []string{"failed (exit 2) · "}},
	} {
		pauses := menuPauses(t)
		menuExecute = func(ioStreams, ...string) int { return tc.code }
		if tc.args[0] == "tui" {
			menuRunScreen(ioStreams{}, tc.args...)
		} else {
			menuRun(ioStreams{}, tc.args...)
		}
		if !reflect.DeepEqual(*pauses, tc.want) {
			t.Errorf("%q exit %d: pauses %q, want %q", tc.args, tc.code, *pauses, tc.want)
		}
	}
	// The pause itself reads one line and leaves the rest; from a raw
	// terminal Enter is a carriage return.
	for _, enter := range []string{"\n", "\r"} {
		in := strings.NewReader(enter + "next")
		var errb strings.Builder
		readLine(ioStreams{in: in, err: &errb}, "failed (exit 3) · ")
		rest, _ := io.ReadAll(in)
		if errb.String() != "failed (exit 3) · Enter: back to the menu " || string(rest) != "next" {
			t.Fatalf("%q: pause wrote %q, left %q", enter, errb.String(), rest)
		}
	}
}

// The terminal's state is put back after every child, also one that was
// killed while the terminal was raw.
func TestMenuRestoresTheTerminalAfterAChild(t *testing.T) {
	falseBin, err := exec.LookPath("false")
	if err != nil {
		t.Skip("no false on PATH")
	}
	oldExe, oldSave := exePath, menuSaveTerminal
	t.Cleanup(func() { exePath, menuSaveTerminal = oldExe, oldSave })
	exePath = func() string { return falseBin }
	var events []string
	in := strings.NewReader("")
	menuSaveTerminal = func(r io.Reader) func() {
		if r != io.Reader(in) {
			t.Errorf("saved the state of %v", r)
		}
		events = append(events, "saved")
		return func() { events = append(events, "restored") }
	}
	if code := menuExecute(ioStreams{in: in, out: io.Discard, err: io.Discard}, "tui"); code != 1 || !reflect.DeepEqual(events, []string{"saved", "restored"}) {
		t.Fatalf("exit %d, terminal %q", code, events)
	}
}

// The sign-in line comes only before a command that opens the browser at
// once; the sign-in walk asks first and may find nothing to sign in.
func TestMenuSignInLineOnlyBeforeABrowser(t *testing.T) {
	workflowCommands(t)
	menuPauses(t)
	for _, tc := range []struct {
		args []string
		line bool
	}{
		{[]string{"add", "--login"}, true}, {[]string{"add", "--login", "--lineage", "fable", "--slot", "2"}, true},
		{[]string{"codex", "login"}, true}, {[]string{"codex", "login", "--device-auth"}, false},
		{[]string{"login"}, false}, {[]string{"login", "2", "--lineage", "mythos"}, false}, {[]string{"fable", "--login"}, false},
	} {
		var errb strings.Builder
		menuRun(ioStreams{err: &errb}, tc.args...)
		if strings.Contains(errb.String(), "finish it in the browser") != tc.line {
			t.Errorf("%q: stderr %q", tc.args, errb.String())
		}
	}
}

// All commands… runs every command as its guided row does: models --force
// opens the guided force screen, a failure shows its line before the
// pause, codex remove gets the --yes that answers the question the menu
// asked.
func TestMenuAllCommandsRunAsTheRowsDo(t *testing.T) {
	commands, pauses := coverageFixture(t, t.TempDir())
	var errb strings.Builder
	offered := menuScript(t, "models   Force", "claude #2", "Fable only", "Continue")
	menuCommands(ioStreams{err: &errb})
	if !slices.Contains(offered["Force what on Account-2?"], "Mythos only (now)") || !strings.Contains(errb.String(), "It removes the force of mythos.") ||
		!reflect.DeepEqual(*commands, [][]string{{"models", "2", "--force", "fable"}}) {
		t.Fatalf("force: offered %q, stderr %q, ran %q", mapsKeys(offered), errb.String(), *commands)
	}
	*commands, *pauses = nil, nil
	menuExecute = func(_ ioStreams, args ...string) int { *commands = append(*commands, args); return 4 }
	menuScript(t, "codex remove", "Run", "codex #1", "Continue")
	menuCommands(ioStreams{err: io.Discard})
	if !reflect.DeepEqual(*commands, [][]string{{"codex", "remove", "1", "--yes"}}) || !reflect.DeepEqual(*pauses, []string{"failed (exit 4) · "}) {
		t.Fatalf("codex remove: ran %q, pauses %q", *commands, *pauses)
	}
}

// A switch onto an API-key account says what it changes above the question
// and passes --yes, the switch's own question being the one asked.
func TestMenuAPIKeySwitchAsksOnce(t *testing.T) {
	commands, _ := coverageFixture(t, t.TempDir())
	var errb strings.Builder
	menuScript(t, "claude #9", "Switch to it", "Continue")
	menuManage(ioStreams{err: &errb})
	if !strings.Contains(errb.String(), "Account-9: k@example.com\n"+menuAPIKeyNote) || !reflect.DeepEqual(*commands, [][]string{{"switch", "9", "--yes"}}) {
		t.Fatalf("stderr %q, ran %q", errb.String(), *commands)
	}
}

// The force entry shows what is forced and replaces the whole set; its
// confirmation names the force a choice removes.
func TestMenuForceReplacesTheWholeSet(t *testing.T) {
	for _, tc := range []struct {
		pick, question, removes string
		want                    []string
	}{
		{"Fable only", "Force fable on Account-2?", "It removes the force of mythos.", []string{"models", "2", "--force", "fable"}},
		{"Mythos and Fable", "Force mythos and fable on Account-2?", "", []string{"models", "2", "--force", "mythos,fable"}},
		{"Nothing", "Remove the force of mythos from Account-2?", "", []string{"models", "2", "--force", "none"}},
		{"Mythos only", "", "", nil},
	} {
		commands, _ := coverageFixture(t, t.TempDir())
		var errb strings.Builder
		offered := menuScript(t, "claude #2", "Force a model", tc.pick, "Continue")
		menuManage(ioStreams{err: &errb})
		if tc.removes != "" && !strings.Contains(errb.String(), "Account-2: b@example.com\n"+tc.removes+"\n") {
			t.Errorf("%s: the lines above the question: %q", tc.pick, errb.String())
		}
		choices := offered["Force what on Account-2?"]
		if !slices.Contains(choices, "Mythos only (now)") || !strings.Contains(errb.String(), "Forced now: mythos.") {
			t.Fatalf("choices %q, stderr %q", choices, errb.String())
		}
		if tc.want == nil {
			if len(*commands) != 0 || !strings.Contains(errb.String(), "That is forced already.") {
				t.Fatalf("the current set ran %q: %q", *commands, errb.String())
			}
			continue
		}
		if _, asked := offered[tc.question]; !asked || !reflect.DeepEqual(*commands, [][]string{tc.want}) {
			t.Fatalf("%s: asked %q, ran %q", tc.pick, mapsKeys(offered), *commands)
		}
	}
}

func mapsKeys(m map[string][]string) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Keys typed into the zsh renderer reach the top screen and a sub-menu:
// filter, Enter, Escape back, Close.
func TestMenuKeysThroughTheZshRenderer(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh unavailable")
	}
	cleanHome(t)
	manageAccount(t, headerAccounts(t)...)
	commands := workflowCommands(t)
	menuPauses(t)
	keys := []string{"auto\r", "status\r", "\x1b", "close\r"}
	oldAsk := askMenu
	t.Cleanup(func() { askMenu = oldAsk })
	askMenu = func(s ioStreams, title string, choices []string, initial string) (int, string, bool) {
		if len(keys) == 0 {
			t.Fatalf("unexpected prompt %q", title)
		}
		s.in = strings.NewReader(keys[0])
		keys = keys[1:]
		return askTerminal(s, title, choices, initial)
	}
	var trace bytes.Buffer
	if code := humanMenu("tycswap", "", ioStreams{in: strings.NewReader(""), out: io.Discard, err: &trace}); code != 0 || len(keys) != 0 {
		t.Fatalf("exit %d, keys left %q: %s", code, keys, trace.String())
	}
	if !reflect.DeepEqual(*commands, [][]string{{"auto", "status"}}) {
		t.Fatalf("ran %q", *commands)
	}
	out := trace.String()
	for _, want := range []string{"  default  #11 name@example.com", "? What do you want to do? › Auto-switch: off…", "? Auto-switch › Status", "? Auto-switch › cancelled"} {
		if !strings.Contains(out, want) {
			t.Errorf("trace lacks %q:\n%s", want, out)
		}
	}
}

// Key messages into the Go renderer pick from the top screen and a sub-menu,
// and a narrow terminal cuts the rows.
func TestMenuKeysThroughTheGoRenderer(t *testing.T) {
	cleanHome(t)
	type key = tea.KeyPressMsg
	press := func(m menuPrompt, msgs ...tea.Msg) menuPrompt {
		for _, msg := range msgs {
			next, _ := m.Update(msg)
			m = next.(menuPrompt)
		}
		return m
	}
	top := append(menuLabels(menuTopItems("tycswap", headerAccounts(t))), "Close")
	m := press(menuPrompt{title: menuTopTitle, choices: top, width: 80, height: 24}, key{Code: tea.KeyExtended, Text: "sign"}, key{Code: tea.KeyEnter})
	if !m.accepted || menuLabelOf(top[m.matches()[m.index]]) != "Sign in… (3 needed)" {
		t.Fatalf("top screen picked %q", top[m.matches()[m.index]])
	}
	offered := menuScript(t)
	menuSignIn(ioStreams{err: io.Discard})
	signIn := offered["Sign in"]
	m = press(menuPrompt{title: "Sign in", choices: signIn, width: 80, height: 24}, key{Code: tea.KeyDown}, key{Code: tea.KeyDown}, key{Code: tea.KeyEnter})
	if !m.accepted || menuLabelOf(signIn[m.matches()[m.index]]) != "One login of one account…" {
		t.Fatalf("sub-menu picked %q", signIn[m.matches()[m.index]])
	}
	view := press(menuPrompt{title: menuTopTitle, choices: top, width: 24, height: 24}).View().Content
	for _, line := range strings.Split(view, "\n") {
		if (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "› ")) && len([]rune(line)) > 24 {
			t.Errorf("row wider than the terminal: %q", line)
		}
	}
}

// tycswap menu SECTION opens that section first, then the top screen; the
// old names keep working and an unknown one is a usage error.
func TestMenuSections(t *testing.T) {
	cleanHome(t)
	manageAccount(t)
	titles := map[string]string{"accounts": "Accounts and usage", "switch": "Switch account", "start": "Start a session", "login": "Sign in",
		"login:3": "Sign in", "add": "Add account", "manage": "No account yet", "sessions": "Sessions", "auto": "Auto-switch",
		"transfer": "Import / export", "dashboards": "Dashboards", "update": "Update and version", "commands": "Choose a command", "main": menuTopTitle}
	old := menuLinux
	t.Cleanup(func() { menuLinux = old })
	menuLinux = func() bool { return true }
	for _, section := range append(slices.Clone(menuSections), "login:3") {
		var first string
		oldAsk := askMenu
		askMenu = func(_ ioStreams, title string, _ []string, _ string) (int, string, bool) {
			if first == "" {
				first = title
			}
			return 0, "", false
		}
		code := menuCommand("tycswap", []string{section}, ioStreams{out: io.Discard, err: io.Discard}, true)
		askMenu = oldAsk
		if code != 0 || first != titles[section] {
			t.Errorf("menu %s: exit %d, first prompt %q, want %q", section, code, first, titles[section])
		}
	}
	var errb strings.Builder
	if code := menuCommand("tycswap", []string{"groups"}, ioStreams{err: &errb}, true); code != 2 || !strings.Contains(errb.String(), "accounts, switch") {
		t.Errorf("unknown section: exit %d, %q", code, errb.String())
	}
}
