//go:build linux

// The menu's coverage table: every verb and option the parsers
// and the dispatch accept has a guided menu path, or is exempt with a reason.
package cli

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// menuCoverage is one verb and option: picks reach it from the top screen and
// run argv, or exempt says why the menu has no path for it.
type menuCoverage struct {
	command, option string
	picks           []string
	argv            []string
	exempt          string
	setup           func(t *testing.T)
}

// menuPauses records the pauses after commands instead of reading a line.
func menuPauses(t *testing.T) *[]string {
	t.Helper()
	old := menuPause
	t.Cleanup(func() { menuPause = old })
	var notes []string
	menuPause = func(_ ioStreams, note string) { notes = append(notes, note) }
	return &notes
}

// menuLabelOf is a row's label without its command hint.
func menuLabelOf(row string) string {
	label, _, _ := strings.Cut(row, "  ")
	return strings.TrimSpace(label)
}

const (
	coverImport  = "IMPORT"
	coverExport  = "EXPORT"
	coverSession = "0b8f61c2-3a5e-4c2c-9a41-5e0d6a1b2c3d"
)

const scriptOnly = "for scripts: the menu's commands print for people"

// menuCoverageTable is the table; paths name files of dir.
func menuCoverageTable(dir string) []menuCoverage {
	imp, exp := filepath.Join(dir, "accounts.tycswap"), filepath.Join(dir, "out.tycswap")
	file := func(picks ...string) []string {
		out := slices.Clone(picks)
		for i, p := range out {
			out[i] = strings.NewReplacer(coverImport, imp, coverExport, exp).Replace(p)
		}
		return out
	}
	g := func(command, option string, picks []string, argv ...string) menuCoverage {
		return menuCoverage{command: command, option: option, picks: file(picks...), argv: file(argv...)}
	}
	x := func(command, option, reason string) menuCoverage {
		return menuCoverage{command: command, option: option, exempt: reason}
	}
	p := func(picks ...string) []string { return picks }
	usage := func(label string) []string { return p("Accounts and usage", label) }
	manage := func(account string, picks ...string) []string {
		return append(p("Manage an account", account), picks...)
	}
	signIn := p("Add account", "Sign in with Claude", "Alias", "work", "Slot", "4", "Switch to it", "Email", "me@example.com", "Sign in now", "Continue")
	signInArgv := []string{"add", "--login", "--alias", "work", "--slot", "4", "--switch", "--", "--email", "me@example.com"}
	token := p("Add account", "Setup token", "Email", "gw@example.com", "API endpoint", "https://gateway.example.com", "Slot", "5", "Enter the token", "Continue")
	tokenArgv := []string{"add-token", "--email", "gw@example.com", "--base-url", "https://gateway.example.com", "--slot", "5"}
	web := p("Dashboards", "Start the web server", "Port", "7337", "Refresh every", "10", "Do not open", "Start it")
	webArgv := []string{"web", "--port", "7337", "--interval", "10", "--no-open"}
	app := p("Dashboards", "Run the tray app", "Open the dashboard window", "Port", "7338", "Refresh every", "3", "Run it")
	appArgv := []string{"app", "--open", "--port", "7338", "--interval", "3"}
	autoOn := func(t *testing.T) {
		writeFile(t, filepath.Join(paths.GetBackupRoot(), "settings.json"), `{"autoswitch":{"enabled":true}}`)
	}
	nextMythos := func(t *testing.T) {
		if err := store.SetNextStartModel(paths.GetBackupRoot(), mythosFamily); err != nil {
			t.Fatal(err)
		}
	}
	legacy := func(flag, verb string) menuCoverage {
		return x("", flag, "the original spelling of "+verb+", kept for scripts; the menu runs "+verb)
	}
	return []menuCoverage{
		g("*", "--help", p("Update and version", "Help for a command", "cvp"), "cvp", "--help"),
		x("*", "--debug", "debug logging for a bug report, not an action"),
		x("*", "--json", scriptOnly),
		g("", "--version", p("Update and version", "Version"), "--version"),
		g("switch", "--yes", p("Switch account", "Choose an account", "claude #9", "Switch to it", "Continue"), "switch", "9", "--yes"),
		g("help", "", p("Update and version", "Help for a command", "All commands"), "help"),
		x("menu", "", "the menu itself; its sections open with tycswap menu SECTION"),
		g("codex", "", p("Update and version", "Help for a command", "codex"), "codex", "--help"),
		g("agy", "", p("Update and version", "Help for a command", "agy"), "agy", "--help"),

		g("list", "", usage("List accounts and usage"), "list"),
		g("list", "--token-status", usage("List accounts with token expiry"), "list", "--token-status"),
		x("ls", "", "an alias of list, which Accounts and usage runs"),
		g("status", "", usage("Active account"), "status"),
		g("login", "--list", usage("Logins of each account"), "login", "--list"),
		g("cvp", "", usage("Model catalog and CVP grant"), "cvp"),
		g("cvp", "--check", p("Accounts and usage", "Check model catalogs now", "claude #2", "Continue"), "cvp", "--check", "2"),
		g("models", "--list", usage("Preferred models"), "models", "--list"),
		g("start", "--list", usage("Accounts with the no-start mark"), "start", "--list"),
		g("alias", "", usage("Aliases"), "alias"),
		g("codex list", "", usage("Codex accounts and usage"), "codex", "list"),
		g("codex list", "--token-status", usage("Codex accounts with token expiry"), "codex", "list", "--token-status"),
		g("codex list", "--skip-api", usage("Codex accounts, stored usage only"), "codex", "list", "--skip-api"),
		g("codex status", "", usage("Active Codex account"), "codex", "status"),
		g("agy list", "", usage("Agy accounts and usage"), "agy", "list"),
		g("agy list", "--token-status", usage("Agy accounts with token expiry"), "agy", "list", "--token-status"),
		g("agy list", "--skip-api", usage("Agy accounts, stored usage only"), "agy", "list", "--skip-api"),
		g("agy status", "", usage("Active Agy account"), "agy", "status"),

		g("switch", "", p("Switch account", "Next account in turn", "Continue"), "switch"),
		g("switch", "--strategy", p("Switch account", "Next best account", "Continue"), "switch", "--strategy", "best"),
		g("switch", "--strategy", p("Switch account", "Next account not at a limit", "Continue"), "switch", "--strategy", "next-available"),
		g("switch", "", p("Switch account", "Choose an account", "claude #2", "Switch to it", "Continue"), "switch", "2"),
		g("switch", "--force", p("Switch account", "Choose an account", "claude #2", "Use its saved login", "Continue"), "switch", "2", "--force"),
		g("switch", "--store", p("Switch account", "Fable store: choose", "claude #1", "Switch now", "Continue"), "switch", "--store", "fable", "1"),
		g("switch", "--if-idle", p("Switch account", "Fable store: choose", "claude #1", "Only if", "Continue"), "switch", "--store", "fable", "--if-idle", "1"),
		g("switch", "--empty", p("Switch account", "Fable store: turn off", "Continue"), "switch", "--store", "fable", "--empty"),
		g("switch", "--store", p("Switch account", "Mythos login: choose", "claude #1", "Continue"), "switch", "--store", "mythos", "1"),
		g("codex switch", "", p("Switch account", "Codex: next account in turn", "Continue"), "codex", "switch"),
		g("codex switch", "--strategy", p("Switch account", "Codex: next best account", "Continue"), "codex", "switch", "--strategy", "best"),
		g("codex switch", "", manage("codex #1", "Switch to it", "Continue"), "codex", "switch", "1"),
		g("agy switch", "", p("Switch account", "Agy: next account in turn", "Continue"), "agy", "switch"),
		g("agy switch", "--strategy", p("Switch account", "Agy: next best account", "Continue"), "agy", "switch", "--strategy", "best"),
		g("agy switch", "", manage("agy #1", "Switch to it", "Continue"), "agy", "switch", "1"),

		g("start", "", p("Start a session", "Start now", "Continue"), "start"),
		g("start", "--mythos", p("Start a session", "Start on Mythos", "Any Mythos login", "Continue"), "start", "--mythos"),
		g("start", "--account", p("Start a session", "Start on Mythos", "claude #1", "Continue"), "start", "--mythos", "--account", "1"),
		g("start", "--account", p("Start a session", "Start on a chosen account", "claude #2", "Continue"), "start", "--account", "2"),
		g("start", "--", p("Start a session", "Start a command", "claude", "--model", "opus", "", "Continue"), "start", "--", "claude", "--model", "opus"),
		g("start", "--next", p("Start a session", "Next start: Mythos off", "Continue"), "start", "--next", "mythos"),
		g("start", "--next", p("Start a session", "Show the next start"), "start", "--next", "show"),
		{command: "start", option: "--next", picks: p("Start a session", "Next start: Mythos on", "Continue"), argv: []string{"start", "--next", "clear"}, setup: nextMythos},
		g("start", "--allow", manage("claude #2", "Let it start sessions", "Continue"), "start", "--allow", "2"),
		g("start", "--disallow", manage("claude #1", "Keep it from starting sessions", "Continue"), "start", "--disallow", "1"),
		x("start", "--started", "the SessionStart hook tycswap start installs"),
		x("start", "--check", "the status-line check of a session's hook; All commands… runs it on a saved file"),

		g("login", "", p("Sign in", "Every login that needs one"), "login"),
		g("login", "", p("Sign in", "Every login of one account", "claude #2"), "login", "2"),
		g("login", "--lineage", p("Sign in", "One login of one account", "claude #2", "Fable login"), "login", "2", "--lineage", "fable"),
		g("fable", "--login", p("Sign in", "Fable logins", "All 2"), "fable", "--login"),
		g("add", "--lineage", p("Sign in", "Fable logins", "#2", "Continue"), "add", "--login", "--lineage", "fable", "--slot", "2"),
		g("add", "--lineage", p("Sign in", "Mythos logins", "claude #2", "Continue"), "add", "--login", "--lineage", "mythos", "--slot", "2"),
		g("add", "--lineage", manage("claude #2", "Sign in for Fable", "Continue"), "add", "--login", "--lineage", "fable", "--slot", "2"),
		g("add", "--lineage", manage("claude #2", "Sign in for Mythos", "Continue"), "add", "--login", "--lineage", "mythos", "--slot", "2"),
		g("add", "--", manage("claude #2", "Sign in again", "Continue"), "add", "--login", "--", "--email", "b@example.com"),
		x("fable", "--allow", "removed: it prints what replaces it"),
		x("fable", "--disallow", "removed: it prints what replaces it"),
		x("fable", "--list", "removed: it prints what replaces it"),
		x("mythos", "", "removed: every form prints what replaces it"),
		x("mythos", "--allow", "removed: it prints what replaces it"),
		x("mythos", "--disallow", "removed: it prints what replaces it"),
		x("mythos", "--auto", "removed: it prints what replaces it"),
		x("mythos", "--list", "removed: it prints what replaces it"),

		g("add", "", p("Add account", "Save the current Claude login", "Alias", "home", "Slot", "6", "Save it", "Continue"), "add", "--alias", "home", "--slot", "6"),
		g("add", "--login", signIn, signInArgv...),
		g("add", "--alias", signIn, signInArgv...),
		g("add", "--slot", signIn, signInArgv...),
		g("add", "--switch", signIn, signInArgv...),
		g("add", "--", signIn, signInArgv...),
		g("add-token", "", token, tokenArgv...),
		g("add-token", "--email", token, tokenArgv...),
		g("add-token", "--base-url", token, tokenArgv...),
		g("add-token", "--slot", token, tokenArgv...),
		g("codex login", "", p("Add account", "Codex: sign in", "Sign in now", "Continue"), "codex", "login"),
		g("codex login", "--alias", p("Add account", "Codex: sign in", "Alias", "cx2", "Sign in with a device code", "Sign in now", "Continue"), "codex", "login", "--alias", "cx2", "--device-auth"),
		g("codex login", "--device-auth", p("Add account", "Codex: sign in", "Sign in with a device code", "Sign in now", "Continue"), "codex", "login", "--device-auth"),
		g("codex add", "", p("Add account", "Codex: save the current login", "Save it", "Continue"), "codex", "add"),
		g("codex add", "--alias", p("Add account", "Codex: save the current login", "Alias", "home", "Save it", "Continue"), "codex", "add", "--alias", "home"),
		g("codex import-codex-auth", "", p("Add account", "Codex: import", "Continue"), "codex", "import-codex-auth"),
		g("agy login", "", p("Add account", "Agy: sign in", "Sign in now", "Continue"), "agy", "login"),
		g("agy login", "--alias", p("Add account", "Agy: sign in", "Alias", "ag2", "Sign in without opening a browser", "Sign in now", "Continue"), "agy", "login", "--alias", "ag2", "--no-browser"),
		g("agy login", "--no-browser", p("Add account", "Agy: sign in", "Sign in without opening a browser", "Sign in now", "Continue"), "agy", "login", "--no-browser"),
		g("agy add", "", p("Add account", "Agy: save the current login", "Save it", "Continue"), "agy", "add"),
		g("agy add", "--alias", p("Add account", "Agy: save the current login", "Alias", "home", "Save it", "Continue"), "agy", "add", "--alias", "home"),

		g("alias", "", manage("claude #2", "Set alias", "team", "Continue"), "alias", "2", "team"),
		g("alias", "--unset", manage("claude #1", "Remove alias", "Continue"), "alias", "1", "--unset"),
		g("move", "", manage("claude #2", "Move to another slot", "7", "Continue"), "move", "2", "7"),
		g("swap", "", manage("claude #2", "Swap with another account", "claude #1", "Continue"), "swap", "2", "1"),
		g("disable", "", manage("claude #2", "Disable account", "Continue"), "disable", "2"),
		g("enable", "", manage("claude #3", "Enable account", "Continue"), "enable", "3"),
		g("models", "", manage("claude #2", "Preferred models", "mythos,opus", "Continue"), "models", "2", "mythos,opus"),
		g("models", "--derived", manage("claude #2", "Clear preferred models", "Continue"), "models", "2", "--derived"),
		g("models", "--force", manage("claude #2", "Force a model", "Mythos and Fable", "Continue"), "models", "2", "--force", "mythos,fable"),
		g("remove", "", manage("claude #2", "Remove account"), "remove", "2"),
		x("rm", "", "an alias of remove, which Manage an account… runs"),
		g("codex alias", "", manage("codex #1", "Set alias", "main", "Continue"), "codex", "alias", "1", "main"),
		g("codex alias", "--unset", manage("codex #2", "Remove alias", "Continue"), "codex", "alias", "2", "--unset"),
		g("codex move", "", manage("codex #1", "Move to another slot", "5", "Continue"), "codex", "move", "1", "5"),
		g("codex swap", "", manage("codex #1", "Swap with another account", "codex #2", "Continue"), "codex", "swap", "1", "2"),
		g("codex disable", "", manage("codex #1", "Disable account", "Continue"), "codex", "disable", "1"),
		g("codex enable", "", manage("codex #2", "Enable account", "Continue"), "codex", "enable", "2"),
		g("codex remove", "", manage("codex #1", "Remove account", "Continue"), "codex", "remove", "1", "--yes"),
		g("codex remove", "--yes", manage("codex #1", "Remove account", "Continue"), "codex", "remove", "1", "--yes"),
		g("agy alias", "", manage("agy #1", "Set alias", "main", "Continue"), "agy", "alias", "1", "main"),
		g("agy alias", "--unset", manage("agy #2", "Remove alias", "Continue"), "agy", "alias", "2", "--unset"),
		g("agy move", "", manage("agy #1", "Move to another slot", "5", "Continue"), "agy", "move", "1", "5"),
		g("agy swap", "", manage("agy #1", "Swap with another account", "agy #2", "Continue"), "agy", "swap", "1", "2"),
		g("agy disable", "", manage("agy #1", "Disable account", "Continue"), "agy", "disable", "1"),
		g("agy enable", "", manage("agy #2", "Enable account", "Continue"), "agy", "enable", "2"),
		g("agy remove", "", manage("agy #1", "Remove account", "Continue"), "agy", "remove", "1", "--yes"),
		g("agy remove", "--yes", manage("agy #1", "Remove account", "Continue"), "agy", "remove", "1", "--yes"),

		g("use", "", p("Sessions", "Move a session", "Move to Mythos login", "Continue"), "use", "mythos", "--session", coverSession),
		g("use", "--session", p("Sessions", "Move a session", "Move to default login", "Continue"), "use", "default", "--session", coverSession),
		g("use", "--session", p("Sessions", "Move a session", "Move to Fable store", "Continue"), "use", "fable", "--session", coverSession),

		g("auto", "on", p("Auto-switch", "Turn auto-switch on", "Continue"), "auto", "on"),
		{command: "auto", option: "off", picks: p("Auto-switch", "Turn auto-switch off", "Continue"), argv: []string{"auto", "off"}, setup: autoOn},
		g("auto", "status", p("Auto-switch", "Status"), "auto", "status"),
		g("auto", "--once", p("Auto-switch", "Check once now", "Continue"), "auto", "--once"),
		g("auto", "--dry-run", p("Auto-switch", "Dry run"), "auto", "--once", "--dry-run"),
		g("auto", "", p("Auto-switch", "Run auto-switch in this terminal", "Continue"), "auto"),
		x("auto", "--if-unset", "for setup scripts: turns auto-switch on only where no choice is saved"),
		x("auto", "--observe", "the status line's tick"),
		x("auto", "--interval", "a one-run override of the setting Auto-switch → Settings… changes for every run"),
		x("auto", "--five-hour-threshold", "a one-run override of the setting Auto-switch → Settings… changes for every run"),
		x("auto", "--seven-day-threshold", "a one-run override of the setting Auto-switch → Settings… changes for every run"),
		x("auto", "--model-threshold", "a one-run override of the setting Auto-switch → Settings… changes for every run"),
		x("auto", "--cooldown", "a one-run override of the setting Auto-switch → Settings… changes for every run"),
		x("auto", "--model", "removed: it prints why"),
		g("config", "set", p("Auto-switch", "Settings", "5-hour threshold", "90", "Continue"), "config", "set", "autoswitch.fiveHourThreshold", "90"),
		g("config", "unset", p("Auto-switch", "Settings", "Account order", "Reset to default", "Continue"), "config", "unset", "autoswitch.strategy"),
		g("config", "get", p("Auto-switch", "Show one setting", "autoswitch.strategy"), "config", "get", "autoswitch.strategy"),
		g("config", "list", p("Auto-switch", "All settings"), "config", "list"),
		g("config", "path", p("Auto-switch", "Settings file location"), "config", "path"),

		g("export", "", p("Import / export", "Export accounts", "Claude", "All Claude", "Accounts and their logins", coverExport, "Continue"), "export", coverExport),
		g("export", "--account", p("Import / export", "Export accounts", "Claude", "Choose one account", "claude #2", "Accounts and their logins", coverExport, "Continue"), "export", coverExport, "--account", "2"),
		g("export", "--full", p("Import / export", "Export accounts", "Claude", "All Claude", "Also the full", coverExport, "Continue"), "export", coverExport, "--full"),
		g("import", "", p("Import / export", "Import accounts", "Claude", coverImport, "Keep existing", "Continue"), "import", coverImport),
		g("import", "--force", p("Import / export", "Import accounts", "Claude", coverImport, "Replace matching", "Continue"), "import", coverImport, "--force"),
		g("codex export", "", p("Import / export", "Export accounts", "Codex", "All Codex", coverExport, "Continue"), "codex", "export", coverExport),
		g("codex export", "--account", p("Import / export", "Export accounts", "Codex", "Choose one account", "codex #1", coverExport, "Continue"), "codex", "export", coverExport, "--account", "1"),
		g("codex import", "", p("Import / export", "Import accounts", "Codex", coverImport, "Keep existing", "Continue"), "codex", "import", coverImport),
		g("codex import", "--force", p("Import / export", "Import accounts", "Codex", coverImport, "Replace matching", "Continue"), "codex", "import", coverImport, "--force"),
		g("agy export", "", p("Import / export", "Export accounts", "Agy", "All Agy", coverExport, "Continue"), "agy", "export", coverExport),
		g("agy export", "--account", p("Import / export", "Export accounts", "Agy", "Choose one account", "agy #1", coverExport, "Continue"), "agy", "export", coverExport, "--account", "1"),
		g("agy import", "", p("Import / export", "Import accounts", "Agy", coverImport, "Keep existing", "Continue"), "agy", "import", coverImport),
		g("agy import", "--force", p("Import / export", "Import accounts", "Agy", coverImport, "Replace matching", "Continue"), "agy", "import", coverImport, "--force"),
		g("migrate", "--dry-run", p("Import / export", "Copy the old claude-swap store", "Continue"), "migrate", "--dry-run"),
		g("migrate", "", p("Import / export", "Copy the old claude-swap store", "Continue"), "migrate"),
		g("purge", "", p("Import / export", "Remove all Claude data"), "purge"),
		g("codex purge", "", p("Import / export", "Remove all Codex data", "Continue"), "codex", "purge", "--yes"),
		g("codex purge", "--yes", p("Import / export", "Remove all Codex data", "Continue"), "codex", "purge", "--yes"),
		g("agy purge", "", p("Import / export", "Remove all Agy data", "Continue"), "agy", "purge", "--yes"),
		g("agy purge", "--yes", p("Import / export", "Remove all Agy data", "Continue"), "agy", "purge", "--yes"),

		g("tui", "", p("Dashboards", "Live terminal view"), "tui"),
		g("watch", "", p("Dashboards", "Live watch view"), "watch"),
		g("web", "--reuse", p("Dashboards", "Open the web dashboard"), "web", "--reuse"),
		g("web", "", p("Dashboards", "Start the web server", "Start it"), "web"),
		g("web", "--port", web, webArgv...),
		g("web", "--interval", web, webArgv...),
		g("web", "--no-open", web, webArgv...),
		g("app", "", p("Dashboards", "Run the tray app", "Run it"), "app"),
		g("app", "--open", app, appArgv...),
		g("app", "--port", app, appArgv...),
		g("app", "--interval", app, appArgv...),
		g("app", "--autostart", p("Dashboards", "Tray app at login", "On", "Continue"), "app", "--autostart", "on"),
		g("app", "--autostart", p("Dashboards", "Tray app at login", "Off", "Continue"), "app", "--autostart", "off"),
		g("app", "--autostart", p("Dashboards", "Tray app at login", "Show the current setting"), "app", "--autostart", "status"),
		x("app", "--headless", "the dashboard service a systemd unit or a script runs"),
		x("app", "--remote", "the Windows tray's start-at-login entry for a dashboard in WSL"),
		x("app", "--token-file", "the Windows tray's start-at-login entry for a dashboard in WSL"),
		x("app", "--no-update-check", "for a service or a test box that must not look for releases"),

		g("upgrade", "", p("Update and version", "Install the latest release", "Continue"), "upgrade"),
		x("update", "", "an alias of upgrade, which Update and version runs"),

		x("groups", "", "the hook a session of a retired group still calls (groups guard --group)"),
		x("groups", "--group", "the hook a session of a retired group still calls"),
		x("groups", "guard", "the hook a session of a retired group still calls"),
		x("_placement-ask", "", "internal: the question a start's placement asks in a session"),
		x("_placement-ask", "hook", "internal: the question a start's placement asks in a session"),
		x("switch", "default", "--store default names the default login, which every switch without --store moves"),
		x("recovery", "", "removed: it prints why"),
		x("run", "", "removed: it prints what replaces it"),
		x("env", "", "removed: it prints what replaces it"),
		x("map", "", "removed: it prints what replaces it"),
		x("unmap", "", "removed: it prints what replaces it"),
		legacy("--add-account", "add"), legacy("--list", "list"), legacy("--switch", "switch"), legacy("--status", "status"),
		legacy("--purge", "purge"), legacy("--tui", "tui"), legacy("--watch", "watch"),
		legacy("--upgrade", "upgrade"), legacy("--remove-account", "remove"), legacy("--disable-account", "disable"),
		legacy("--enable-account", "enable"), legacy("--switch-to", "switch N"), legacy("--export", "export"),
		legacy("--import", "import"), legacy("--add-token", "add-token"),
	}
}

// menuForeignFlags are option strings tycswap passes to other programs or
// names in a message, never options of its own.
var menuForeignFlags = map[string]string{
	"--model": "claude's, which start passes", "--resume": "claude's", "--continue": "claude's", "--print": "claude's",
	"--bare": "claude's", "--fork-session": "claude's", "--from-pr": "claude's", "--settings": "claude's",
	"--session-id": "claude's", "--claudeai": "claude auth login's", "--console": "claude auth login's",
	"--distribution": "wsl.exe's", "--exec": "wsl.exe's", "--shell-type": "wsl.exe's", "--title": "Windows Terminal's",
	"--ask": "the placement broker helper's",
}

// The options of Claude Code's subcommands that open no session, which start
// lets through (subcommandOptions).
func init() {
	for _, flag := range []string{
		"--accept-command", "--all", "--api-url", "--author", "--author-email", "--available",
		"--callback-port", "--client-id", "--client-secret", "--config", "--data-size", "--description",
		"--discard", "--env", "--header", "--interactive", "--keep-data", "--key-file", "--label",
		"--marketplace", "--message", "--profile", "--prune", "--push", "--scope", "--sparse", "--sso",
		"--strict", "--text", "--transport", "--values-stdin", "--web", "--with",
	} {
		menuForeignFlags[flag] = "a claude subcommand's, which start lets through"
	}
}

var flagLiteral = regexp.MustCompile(`^--[a-z][a-z0-9-]*=?$`)

// cliSources parses the package's non-test Go files.
func cliSources(t *testing.T) map[string]*ast.File {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = f
	}
	return files
}

func stringLits(n ast.Node, keep func(string) bool) []string {
	var out []string
	ast.Inspect(n, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if v, err := strconv.Unquote(lit.Value); err == nil && keep(v) && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		return true
	})
	return out
}

func funcDecl(files map[string]*ast.File, name string) *ast.FuncDecl {
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name && fn.Recv == nil {
				return fn
			}
		}
	}
	return nil
}

// dispatchVerbs is every verb run() and translateSubcommand dispatch, and
// every Codex verb.
func dispatchVerbs(t *testing.T, files map[string]*ast.File) []string {
	t.Helper()
	verb := regexp.MustCompile(`^[a-z_][a-z-]*$`)
	var verbs []string
	for _, fn := range []string{"run", "translateSubcommand"} {
		decl := funcDecl(files, fn)
		if decl == nil {
			t.Fatalf("no func %s", fn)
		}
		ast.Inspect(decl.Body, func(n ast.Node) bool {
			var lits []ast.Expr
			switch n := n.(type) {
			case *ast.SwitchStmt:
				if ix, ok := n.Tag.(*ast.IndexExpr); ok && exprName(ix.X) == "argv" {
					for _, stmt := range n.Body.List {
						lits = append(lits, stmt.(*ast.CaseClause).List...)
					}
				}
			case *ast.BinaryExpr:
				if n.Op == token.EQL && (exprName(n.X) == "verb" || exprName(n.X) == "argv[0]") {
					lits = append(lits, n.Y)
				}
			}
			for _, e := range lits {
				if lit, ok := e.(*ast.BasicLit); ok {
					if v, _ := strconv.Unquote(lit.Value); verb.MatchString(v) {
						verbs = append(verbs, v)
					}
				}
			}
			return true
		})
	}
	for v := range subcommandFlags {
		verbs = append(verbs, v)
	}
	for v := range removedProfileCommands {
		verbs = append(verbs, v)
	}
	for v := range codexVerbs {
		verbs = append(verbs, "codex "+v)
	}
	for v := range agyVerbs {
		verbs = append(verbs, "agy "+v)
	}
	sort.Strings(verbs)
	return slices.Compact(verbs)
}

func exprName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.IndexExpr:
		if lit, ok := e.Index.(*ast.BasicLit); ok {
			return exprName(e.X) + "[" + lit.Value + "]"
		}
	}
	return ""
}

// argSlice is the identifier e is a slice of (argv, argv[1:], (rest));
// "" for one token (argv[0]) or anything else.
func argSlice(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SliceExpr:
		return argSlice(x.X)
	case *ast.ParenExpr:
		return argSlice(x.X)
	}
	return ""
}

func mentions(n ast.Node, names map[string]bool) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && names[id.Name] {
			found = true
		}
		return !found
	})
	return found
}

// taintIn grows names over fn's body: with wide, every name assigned from an
// expression that mentions one; else only a name assigned a slice of one.
func taintIn(fn *ast.FuncDecl, names map[string]bool, wide bool) {
	hit := func(e ast.Expr) bool { return names[argSlice(e)] || wide && mentions(e, names) }
	mark := func(exprs ...ast.Expr) {
		for _, e := range exprs {
			if id, ok := e.(*ast.Ident); ok && id.Name != "_" {
				names[id.Name] = true
			}
		}
	}
	for range 4 {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, rhs := range x.Rhs {
					switch {
					case !hit(rhs):
					case len(x.Rhs) == len(x.Lhs):
						mark(x.Lhs[i])
					default:
						mark(x.Lhs...)
					}
				}
			case *ast.RangeStmt:
				if wide && mentions(x.X, names) {
					mark(x.Key, x.Value)
				}
			}
			return true
		})
	}
}

// verbParser is one function that parses a verb's arguments, with the
// parameters that hold them.
type verbParser struct {
	fn     *ast.FuncDecl
	params map[string]bool
}

// verbParsers is, for each verb run() hands to a function of its own, that
// function and every package function a slice of the verb's arguments is
// passed to, followed through the parameters. It is derived from the code:
// a parser function added later is read without being listed.
func verbParsers(t *testing.T, files map[string]*ast.File) map[string][]verbParser {
	t.Helper()
	verbRe := regexp.MustCompile(`^[a-z_][a-z-]*$`)
	out := map[string][]verbParser{}
	var follow func(verb, name string, args []int)
	seen := map[string]bool{}
	follow = func(verb, name string, args []int) {
		fn := funcDecl(files, name)
		var params []string
		for _, field := range fn.Type.Params.List {
			for _, n := range field.Names {
				params = append(params, n.Name)
			}
		}
		held := map[string]bool{}
		for _, i := range args {
			if len(params) > 0 {
				held[params[min(i, len(params)-1)]] = true
			}
		}
		key := verb + "|" + name + "|" + fmt.Sprint(args)
		if seen[key] {
			return
		}
		seen[key] = true
		out[verb] = append(out[verb], verbParser{fn, held})
		slices := maps.Clone(held)
		taintIn(fn, slices, false)
		calls(fn.Body, files, slices, func(callee string, args []int) { follow(verb, callee, args) })
	}
	from := func(verb string, body ast.Node) {
		calls(body, files, map[string]bool{"argv": true}, func(callee string, args []int) { follow(verb, callee, args) })
	}
	ast.Inspect(funcDecl(files, "run").Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SwitchStmt:
			if exprName(x.Tag) != "argv[0]" {
				return true
			}
			for _, stmt := range x.Body.List {
				clause := stmt.(*ast.CaseClause)
				for _, e := range clause.List {
					if lit, ok := e.(*ast.BasicLit); ok {
						verb, _ := strconv.Unquote(lit.Value)
						for _, body := range clause.Body {
							from(verb, body)
						}
					}
				}
			}
			return false
		case *ast.IfStmt:
			verb := ""
			ast.Inspect(x.Cond, func(n ast.Node) bool {
				if b, ok := n.(*ast.BinaryExpr); ok && b.Op == token.EQL && exprName(b.X) == "argv[0]" {
					if lit, ok := b.Y.(*ast.BasicLit); ok && verb == "" {
						if v, _ := strconv.Unquote(lit.Value); verbRe.MatchString(v) {
							verb = v
						}
					}
				}
				return true
			})
			if verb != "" {
				from(verb, x.Body)
			}
		}
		return true
	})
	return out
}

// calls tells each call in body of a package function given a slice of one
// of held, with the positions it is given at.
func calls(body ast.Node, files map[string]*ast.File, held map[string]bool, call func(string, []int)) {
	ast.Inspect(body, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := c.Fun.(*ast.Ident)
		if !ok || funcDecl(files, id.Name) == nil {
			return true
		}
		var args []int
		for i, a := range c.Args {
			if held[argSlice(a)] {
				args = append(args, i)
			}
		}
		if len(args) > 0 {
			call(id.Name, args)
		}
		return true
	})
}

// comparedWords is every word a parser compares what it read with: a
// sub-verb or an option's value ("on", "best"), from ==, !=, a switch on
// it and a list of choices beside it in a call.
func comparedWords(p verbParser) []string {
	word := regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	read := maps.Clone(p.params)
	taintIn(p.fn, read, true)
	var out []string
	keep := func(e ast.Expr) {
		if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if v, _ := strconv.Unquote(lit.Value); word.MatchString(v) && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	ast.Inspect(p.fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				if mentions(x.X, read) {
					keep(x.Y)
				}
				if mentions(x.Y, read) {
					keep(x.X)
				}
			}
		case *ast.SwitchStmt:
			if x.Tag != nil && mentions(x.Tag, read) {
				for _, stmt := range x.Body.List {
					for _, e := range stmt.(*ast.CaseClause).List {
						keep(e)
					}
				}
			}
		case *ast.CallExpr:
			if slices.ContainsFunc(x.Args, func(a ast.Expr) bool { return mentions(a, read) }) {
				for _, a := range x.Args {
					if lit, ok := a.(*ast.CompositeLit); ok {
						for _, e := range lit.Elts {
							keep(e)
						}
					}
				}
			}
		}
		return true
	})
	return out
}

// parserWords is each verb's sub-verbs and option values. The main parser's
// (parseArgs, validateStore) are switch's --strategy and --store values,
// the only options it checks by value.
func parserWords(t *testing.T, files map[string]*ast.File) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for verb, parsers := range verbParsers(t, files) {
		for _, p := range parsers {
			out[verb] = append(out[verb], comparedWords(p)...)
		}
	}
	for name, param := range map[string]string{"parseArgs": "argv", "validateStore": "p"} {
		out["switch"] = append(out["switch"], comparedWords(verbParser{funcDecl(files, name), map[string]bool{param: true}})...)
	}
	return out
}

// parserOptions is each verb's options: the main parser's probed through
// parseArgs and crossFlagValidate, every other verb's read from its parser
// functions (verbParsers), and each Codex verb's grammar.
func parserOptions(t *testing.T, files map[string]*ast.File) map[string][]string {
	t.Helper()
	isFlag := func(v string) bool { return flagLiteral.MatchString(v) }
	options := map[string][]string{}
	addAll := func(verb string, flags []string) {
		for _, f := range flags {
			f = strings.TrimSuffix(f, "=")
			if f != "--help" && menuForeignFlags[f] == "" && !slices.Contains(options[verb], f) {
				options[verb] = append(options[verb], f)
			}
		}
	}
	for verb, parsers := range verbParsers(t, files) {
		for _, p := range parsers {
			addAll(verb, stringLits(p.fn.Body, isFlag))
		}
	}
	for verb, spec := range codexVerbs {
		addAll("codex "+verb, append(slices.Clone(spec.bools), spec.values...))
	}
	for verb, spec := range agyVerbs {
		addAll("agy "+verb, append(slices.Clone(spec.bools), spec.values...))
	}
	group := map[string]bool{}
	for _, flag := range subcommandFlags {
		group[flag] = true
	}
	group["--switch"], group["--switch-to"] = true, true
	mainFlags := stringLits(funcDecl(files, "parseArgs").Body, isFlag)
	values := map[string]string{"--strategy": "best", "--slot": "1", "--email": "a@example.com", "--base-url": "https://gateway.example.com",
		"--account": "1", "--alias": "a", "--store": "fable"}
	mainVerbs := []string{"switch"}
	for verb := range subcommandFlags {
		if verb != "help" {
			mainVerbs = append(mainVerbs, verb)
		}
	}
	for _, verb := range mainVerbs {
		for _, flag := range mainFlags {
			if group[flag] || flag == "--help" || flag == "--version" {
				continue
			}
			tokens := []string{flag}
			if v, ok := values[flag]; ok {
				tokens = append(tokens, v)
			}
			for _, shape := range [][]string{nil, {"1"}, {"/x"}, {"--store", "fable"}, {"1", "--store", "fable"}} {
				argv := append(append([]string{verb}, shape...), tokens...)
				if pr := parseArgs("tycswap", translateSubcommand(argv), io.Discard, io.Discard); !pr.done {
					if vr := crossFlagValidate("tycswap", pr.p, io.Discard); !vr.done {
						addAll(verb, []string{flag})
						break
					}
				}
			}
		}
	}
	return options
}

// Every verb and option has a guided path or a reason; a new one without
// either fails here.
func TestMenuCoverageWalksTheParser(t *testing.T) {
	files := cliSources(t)
	table := menuCoverageTable(t.TempDir())
	covered, verbs, options := map[string]bool{}, map[string]bool{}, map[string]bool{}
	guided, exempt := 0, 0
	for _, row := range table {
		switch {
		case row.picks != nil && row.exempt == "" && len(row.argv) > 0:
			guided++
		case row.picks == nil && row.exempt != "":
			exempt++
		default:
			t.Errorf("%s %s: a row needs picks and argv, or a reason", row.command, row.option)
		}
		covered[row.command+"|"+row.option], verbs[row.command], options[row.option] = true, true, true
	}
	t.Logf("coverage table: %d guided, %d exempt", guided, exempt)
	for _, verb := range dispatchVerbs(t, files) {
		if !verbs[verb] {
			t.Errorf("verb %q has no menu path and no exemption", verb)
		}
	}
	aliases := map[string]string{"ls": "list", "rm": "remove", "update": "upgrade"}
	for verb, flags := range parserOptions(t, files) {
		for _, flag := range flags {
			if canonical, ok := aliases[verb]; ok {
				verb = canonical
			}
			if !covered[verb+"|"+flag] && !covered["*|"+flag] && !covered["|"+flag] && !slices.ContainsFunc(table, func(row menuCoverage) bool {
				return strings.HasPrefix(row.command, verb+" ") && row.option == flag
			}) {
				t.Errorf("%s %s has no menu path and no exemption", verb, flag)
			}
		}
	}
	for verb, words := range parserWords(t, files) {
		for _, word := range words {
			if !slices.ContainsFunc(table, func(row menuCoverage) bool {
				return (row.command == verb || strings.HasPrefix(row.command, verb+" ")) && (row.option == word || slices.Contains(row.argv, word))
			}) {
				t.Errorf("%s %s (a sub-verb or an option's value) has no menu path and no exemption", verb, word)
			}
		}
	}
	seen := map[string]bool{}
	for _, f := range files {
		for _, lit := range stringLits(f, flagLiteral.MatchString) {
			lit = strings.TrimSuffix(lit, "=")
			seen[lit] = true
			if !options[lit] && menuForeignFlags[lit] == "" {
				t.Errorf("option %s appears in the code, but not in the coverage table", lit)
			}
		}
	}
	for flag := range menuForeignFlags {
		if !seen[flag] {
			t.Errorf("foreign option %s no longer appears in the code", flag)
		}
	}
}

// The walk derives each verb's parser functions from run(): an option a
// verb's own function handles (move's --force) and a new sub-verb (auto
// pause) are read without a list naming the function.
func TestMenuCoverageWalkDerivesTheParsers(t *testing.T) {
	src := `package cli
func run(prog string, argv []string) int {
	switch argv[0] {
	case "move":
		return moveCommand(prog, argv[1:])
	case "auto":
		return autoCommand(prog, argv[1:])
	}
	return 0
}
func moveCommand(prog string, argv []string) int {
	for _, tok := range argv {
		if tok == "--force" {
			return 1
		}
	}
	return len(parsePositional(argv))
}
func parsePositional(argv []string) []string {
	for _, tok := range argv {
		if tok == "--debug" {
			return nil
		}
	}
	return argv
}
func autoCommand(_ string, argv []string) int {
	if len(argv) > 0 && (argv[0] == "on" || argv[0] == "pause") {
		return 0
	}
	return 1
}
`
	f, err := parser.ParseFile(token.NewFileSet(), "walk.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*ast.File{"walk.go": f}
	parsers := verbParsers(t, files)
	var moveFlags, autoWords []string
	for _, p := range parsers["move"] {
		moveFlags = append(moveFlags, stringLits(p.fn.Body, flagLiteral.MatchString)...)
	}
	for _, p := range parsers["auto"] {
		autoWords = append(autoWords, comparedWords(p)...)
	}
	slices.Sort(moveFlags)
	if !reflect.DeepEqual(moveFlags, []string{"--debug", "--force"}) || !reflect.DeepEqual(autoWords, []string{"on", "pause"}) {
		t.Fatalf("move's options %q, auto's words %q", moveFlags, autoWords)
	}
}

// coverageFixture is a store of four Claude accounts (#9 an API key) and two
// Codex accounts with every menu seam recording what it would run.
func coverageFixture(t *testing.T, dir string) (*[][]string, *[]string) {
	t.Helper()
	cleanHome(t)
	oldStart, oldWeb, oldApp, oldPick, oldForced := menuStartSession, menuOpenWeb, menuStartApp, menuSessionPicker, menuForced
	t.Cleanup(func() {
		menuStartSession, menuOpenWeb, menuStartApp, menuSessionPicker, menuForced = oldStart, oldWeb, oldApp, oldPick, oldForced
	})
	menuForced = func(ioStreams, string) ([]string, error) { return []string{"mythos"}, nil }
	commands := workflowCommands(t)
	record := func(args ...string) { *commands = append(*commands, args) }
	menuStartSession = func(_ ioStreams, args []string) int {
		record(append([]string{"start"}, args...)...)
		return 0
	}
	menuOpenWeb = func(_ string, _ ioStreams, args ...string) int { record(args...); return 0 }
	menuStartApp = func(string, ioStreams) int { return 0 }
	menuSessionPicker = func(ioStreams, string) (string, []string, bool) {
		return coverSession, []string{"mythos", "fable", "default"}, true
	}
	pauses := menuPauses(t)
	ok := reporting.LoginState{Status: reporting.LoginOK}
	logins := &reporting.AccountLogins{Default: ok, Fable: ok, Mythos: ok}
	manageAccount(t,
		reporting.AccountSnapshot{Number: "1", Email: "a@example.com", Alias: "work", Kind: "oauth", IsActive: true, Mythos: true, Logins: logins,
			MythosLogin: &reporting.MythosLogin{Status: reporting.FableLoginOK, Selectable: true}, FableLogin: &reporting.FableLogin{Status: reporting.FableLoginOK}},
		reporting.AccountSnapshot{Number: "2", Email: "b@example.com", Kind: "oauth", NoStart: true, Mythos: true, Logins: logins},
		reporting.AccountSnapshot{Number: "3", Email: "c@example.com", Kind: "oauth", Disabled: true},
		reporting.AccountSnapshot{Number: "9", Email: "k@example.com", Kind: "api_key"},
		reporting.AccountSnapshot{Number: "1", Email: "x@example.com", Kind: "oauth", Provider: reporting.ProviderCodex},
		reporting.AccountSnapshot{Number: "2", Email: "y@example.com", Kind: "oauth", Provider: reporting.ProviderCodex, Alias: "cx", Disabled: true},
		reporting.AccountSnapshot{Number: "1", Email: "g1@example.com", Kind: "oauth", Provider: reporting.ProviderAgy},
		reporting.AccountSnapshot{Number: "2", Email: "g2@example.com", Kind: "oauth", Provider: reporting.ProviderAgy, Alias: "ag", Disabled: true})
	fableMenuRows(t, capable("1", "a@example.com", true),
		fableRow{Number: "2", Email: "b@example.com", Answer: capable("2", "", false).Answer, Missing: true},
		fableRow{Number: "3", Email: "c@example.com", Answer: capable("3", "", false).Answer, Missing: true})
	writeFile(t, filepath.Join(dir, "accounts.tycswap"), "{}")
	return commands, pauses
}

// menuEndsWithBack fails a list that does not end with Back: the top
// screen ends with Close, a confirmation is Cancel / Continue.
func menuEndsWithBack(t *testing.T, title string, choices []string) {
	t.Helper()
	if choices != nil && title != menuTopTitle && !slices.Equal(choices, []string{"Cancel", "Continue"}) && choices[len(choices)-1] != "Back" {
		t.Errorf("%q does not end with Back: %q", title, choices)
	}
}

// menuStrictScript is menuScript that fails on a pick no choice starts with
// and on a list without Back.
func menuStrictScript(t *testing.T, picks ...string) {
	t.Helper()
	old := askMenu
	t.Cleanup(func() { askMenu = old })
	askMenu = func(_ ioStreams, title string, choices []string, _ string) (int, string, bool) {
		menuEndsWithBack(t, title, choices)
		if menuAsked != nil && slices.Equal(choices, []string{"Cancel", "Continue"}) {
			menuAsked[title] = true
		}
		if len(picks) == 0 {
			return 0, "", false
		}
		pick := picks[0]
		picks = picks[1:]
		if choices == nil {
			return 0, pick, true
		}
		for i, c := range choices {
			if strings.HasPrefix(c, pick) {
				return i, "", true
			}
		}
		t.Errorf("%q: no choice of %q starts with %q", title, choices, pick)
		picks = nil
		return 0, "", false
	}
}

// menuInlineParsers are the verbs run() hands to a command that parses its
// arguments inline and builds its store right after.
var menuInlineParsers = map[string]bool{"auto": true, "config": true, "alias": true, "use": true, "cvp": true, "swap": true,
	"move": true, "migrate": true, "fable": true, "web": true}

// menuUsageExit is the exit status the real parsing of argv gives: 2 for a
// usage error, 0 when it accepts argv. A verb with a parser of its own is
// parsed by it; a verb that parses inline runs with a store that cannot be
// built, so it stops right after its parser (exit 1) or at a usage error.
func menuUsageExit(t *testing.T, argv []string) int {
	t.Helper()
	var errb strings.Builder
	s := ioStreams{in: strings.NewReader(""), out: io.Discard, err: &errb}
	mainParser := func(argv []string) int {
		pr := parseArgs("tycswap", translateSubcommand(argv), io.Discard, &errb)
		if pr.done {
			return pr.code
		}
		if vr := crossFlagValidate("tycswap", pr.p, &errb); vr.done {
			return vr.code
		}
		return 0
	}
	usage := func(err error) int {
		if err != nil {
			errb.WriteString(err.Error())
			return 2
		}
		return 0
	}
	code := 0
	verb, rest := argv[0], argv[1:]
	switch {
	case verb == "start":
		_, err := parseStartArguments(rest)
		code = usage(err)
	case verb == "login":
		_, err := parseLoginArguments(rest)
		code = usage(err)
	case verb == "models":
		_, err := parseModelsArguments(rest)
		code = usage(err)
	case verb == "app":
		if _, err := parseAppArgs(rest); !errors.Is(err, errHelp) {
			code = usage(err)
		}
	case verb == "codex" && len(rest) > 0 && rest[0] != "--help":
		_, code, _ = parseCodexVerb(rest[0], rest[1:], s)
	case verb == "agy" && len(rest) > 0 && rest[0] != "--help":
		_, code, _ = parseAgyVerb(rest[0], rest[1:], s)
	case verb == "add" && slices.Contains(rest, "--login"):
		if a := splitAddArgs(rest); a.lineageErr != "" {
			code = 2
		} else {
			code = mainParser(append([]string{"--add-account"}, a.rest...))
		}
	case verb == "web" && slices.Equal(rest, []string{"--reuse"}):
	case menuInlineParsers[verb]:
		prev := newSwitcher
		newSwitcher = func(store.Options) (*core.Switcher, error) { return nil, errors.New("parsed") }
		code = run("tycswap", argv, s, false, false)
		newSwitcher = prev
	default:
		code = mainParser(argv)
	}
	if code == 2 {
		t.Logf("%q: %s", argv, errb.String())
		return 2
	}
	return 0
}

// Each guided path, driven from the top screen, runs the command its row
// names, and the parser of that command accepts it.
func TestMenuGuidedPathsRunTheirCommands(t *testing.T) {
	for i, row := range menuCoverageTable("") {
		if row.picks == nil {
			continue
		}
		t.Run(row.command+" "+row.option+" "+strings.Join(row.argv, " "), func(t *testing.T) {
			dir := t.TempDir()
			commands, _ := coverageFixture(t, dir)
			row := menuCoverageTable(dir)[i]
			if row.setup != nil {
				row.setup(t)
			}
			menuStrictScript(t, row.picks...)
			if code := humanMenu("tycswap", "", ioStreams{out: io.Discard, err: io.Discard}); code != 0 {
				t.Fatalf("menu exit %d", code)
			}
			if !slices.ContainsFunc(*commands, func(c []string) bool { return slices.Equal(c, row.argv) }) {
				t.Fatalf("ran %q, want %q", *commands, row.argv)
			}
			words := strings.Fields(row.command)
			if row.command != "*" && row.command != "" && !slices.Equal(row.argv[:min(len(words), len(row.argv))], words) {
				t.Errorf("argv %q does not run %q", row.argv, row.command)
			}
			if row.option != "" && !strings.Contains(strings.Join(row.argv, " "), row.option) {
				t.Errorf("argv %q does not carry %s", row.argv, row.option)
			}
			if menuUsageExit(t, row.argv) == 2 {
				t.Errorf("the parser refuses %q", row.argv)
			}
		})
	}
}

// Every help the menu offers, under Update and version and as a command's
// help in All commands…, is a command the parser accepts.
func TestMenuHelpEntriesParse(t *testing.T) {
	cleanHome(t)
	var commands [][]string
	for _, verb := range menuHelpVerbs {
		commands = append(commands, menuHelpArgs(verb))
	}
	for _, action := range menuActions {
		words := strings.Fields(action.command)
		commands = append(commands, menuHelpArgs(words[:1]...))
	}
	for verb := range codexVerbs {
		commands = append(commands, menuHelpArgs("codex", verb))
	}
	for verb := range agyVerbs {
		commands = append(commands, menuHelpArgs("agy", verb))
	}
	for _, argv := range commands {
		if menuUsageExit(t, argv) == 2 {
			t.Errorf("help %q is a usage error", argv)
		}
	}
}
