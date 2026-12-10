package cli

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
)

const menuNoSessions = "Sessions move between logins on Linux and WSL only, where tycswap start links them."

const menuSessionCloses = "The menu closes when the session ends."

// menuLaunch is what run found in the variables it drops before a command
// (the session store, a retired profile's directory); nil for absent.
var menuLaunch map[string]*string

// menuKeepLaunch records those variables; run calls it before dropping them.
func menuKeepLaunch() {
	menuLaunch = map[string]*string{}
	for _, key := range []string{secureStorageEnv, "CLAUDE_CONFIG_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			menuLaunch[key] = &value
		} else {
			menuLaunch[key] = nil
		}
	}
}

// menuStartSession starts a session in this process, as tycswap start does,
// with the environment the process was started with; the menu closes with
// its exit code.
var menuStartSession = func(s ioStreams, args []string, expectedDir string) int {
	showMenuCommand(s, append([]string{"start"}, args...))
	for key, value := range menuLaunch {
		if value == nil {
			_ = os.Unsetenv(key)
		} else {
			_ = os.Setenv(key, *value)
		}
	}
	return startCommandFor("tycswap", args, s, expectedDir)
}

// menuOpenWeb runs web --reuse in this process: it opens the running
// dashboard, starting the tray app if needed.
var menuOpenWeb = func(prog string, s ioStreams, args ...string) int {
	showMenuCommand(s, args)
	return webCommand(prog, args[1:], s)
}

func stay(f func(ioStreams)) func(ioStreams) int {
	return func(s ioStreams) int { f(s); return menuStay }
}

func menuAccountsAndUsage(s ioStreams) {
	menuLoop(s, "Accounts and usage", func() []menuItem {
		p := menuProviders()
		items := menuOnly(p.claude,
			menuShow("List accounts and usage", "list"),
			menuShow("List accounts with token expiry", "list", "--token-status"),
			menuShow("Active account", "status"),
			menuShow("Logins of each account", "login", "--list"),
			menuShow("Model catalog and CVP grant", "cvp"),
			menuItem{label: "Check model catalogs now…", hint: "cvp --check", run: menuCVPCheck},
			menuShow("Preferred models", "models", "--list"),
			menuShow("Start logins", "start", "--list"),
			menuShow("Aliases", "alias"))
		items = append(items, menuOnly(p.codex,
			menuShow("Codex accounts and usage", "codex", "list"),
			menuShow("Codex accounts with token expiry", "codex", "list", "--token-status"),
			menuShow("Codex accounts, stored usage only", "codex", "list", "--skip-api"),
			menuShow("Active Codex account", "codex", "status"))...)
		return append(items, menuOnly(p.agy,
			menuShow("Agy accounts and usage", "agy", "list"),
			menuShow("Agy accounts with token expiry", "agy", "list", "--token-status"),
			menuShow("Agy accounts, stored usage only", "agy", "list", "--skip-api"),
			menuShow("Active Agy account", "agy", "status"))...)
	})
}

func menuCVPCheck(s ioStreams) int {
	accounts, err := menuAccounts(s)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return menuStay
	}
	labels := []string{"Every account"}
	var rows []reporting.AccountSnapshot
	for _, a := range accounts {
		if isClaude(a) {
			rows = append(rows, a)
			labels = append(labels, menuAccountLabel(a))
		}
	}
	i, ok := menuChoose(s, "Check the model catalog of which account?", labels)
	if !ok {
		return menuStay
	}
	args := []string{"cvp", "--check"}
	if i > 0 {
		args = append(args, rows[i-1].Number)
	}
	menuDo(s, "Ask for the model catalog now?", []string{"The provider is asked; it may refresh a stored login."}, args...)
	return menuStay
}

func menuSwitch(s ioStreams) {
	menuLoop(s, "Switch account", func() []menuItem {
		p := menuProviders()
		items := []menuItem{
			menuAct("Next best account", "Switch to the next best account?",
				[]string{"The default login moves to the account the account order ranks first."}, "switch", "--strategy", "best"),
			menuAct("Next account not at a limit", "Switch to the next account not at a limit?",
				[]string{"The default login moves to the next account not at a limit."}, "switch", "--strategy", "next-available"),
			menuAct("Next account in turn", "Switch to the next account in turn?",
				[]string{"The default login moves to the account after the active one."}, "switch"),
			{label: "Choose an account…", hint: "switch N", run: menuSwitchTo},
		}
		if !menuFableStore() {
			items = append(items,
				menuUnsupported("Fable store: choose an account…", "switch --store fable N", menuNoFable),
				menuUnsupported("Fable store: turn off", "switch --store fable --empty", menuNoFable),
				menuUnsupported("Mythos login: choose an account…", "switch --store mythos N", menuNoMythos))
		} else {
			items = append(items,
				menuItem{label: "Fable store: choose an account…", hint: "switch --store fable N", run: menuSwitchFable},
				menuAct("Fable store: turn off", "Turn the Fable store off?", []string{"Fable sessions then start on the default login."},
					"switch", "--store", "fable", "--empty"),
				menuItem{label: "Mythos login: choose an account…", hint: "switch --store mythos N", run: menuSwitchMythos})
		}
		items = menuOnly(p.claude, items...)
		items = append(items, menuOnly(p.codex,
			menuAct("Codex: next account in turn", "Switch Codex to the next account?",
				[]string{"Codex moves to the account after the active one."}, "codex", "switch"),
			menuAct("Codex: next best account", "Switch Codex to its best account?",
				[]string{"Codex moves to the account with the most room."}, "codex", "switch", "--strategy", "best"))...)
		return append(items, menuOnly(p.agy,
			menuAct("Agy: next account in turn", "Switch Agy to the next account?",
				[]string{"Agy moves to the account after the active one."}, "agy", "switch"),
			menuAct("Agy: next best account", "Switch Agy to its best account?",
				[]string{"Agy moves to the account with the most room."}, "agy", "switch", "--strategy", "best"))...)
	})
}

func menuSwitchTo(s ioStreams) int {
	a, ok := menuPickAccount(s, "Switch to which account?", isClaude, "No Claude account is stored.")
	if !ok {
		return menuStay
	}
	if a.Disabled {
		fmt.Fprintln(s.err, menuAccountName(a)+" is disabled: Manage an account… → Enable account first.")
		return menuStay
	}
	i, ok := menuChoose(s, "Switch how?", []string{"Switch to it", "Use its saved login, even if the live login is newer"})
	if !ok {
		return menuStay
	}
	args, above := menuSwitchArgs(a, i == 1)
	if i == 1 {
		return menuAccountAct(s, a, "Use the saved login of Account-"+a.Number+"?", above, args...)
	}
	return menuAccountAct(s, a, "Switch to Account-"+a.Number+"?", above, args...)
}

func menuSwitchFable(s ioStreams) int {
	rows, err := menuFableRows(s)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return menuStay
	}
	saved := map[string]bool{}
	for _, row := range rows {
		saved[row.Number] = row.Login && row.Answer.Capable
	}
	a, ok := menuPickAccount(s, "Use which saved Fable login?", func(a reporting.AccountSnapshot) bool {
		return isClaude(a) && !a.Disabled && a.Kind == "oauth" && saved[a.Number]
	}, "No enabled account has a saved Fable login: Sign in… → Fable logins… signs one in.")
	if !ok {
		return menuStay
	}
	i, ok := menuChoose(s, "Switch the Fable store how?", []string{"Switch now", "Only if the Fable store is idle"})
	if !ok {
		return menuStay
	}
	args, above := []string{"switch", "--store", "fable", a.Number}, []string{menuAccountLine(a)}
	if i == 1 {
		args, above = []string{"switch", "--store", "fable", "--if-idle", a.Number}, append(above, "Only while no Fable session runs.")
	}
	return menuAccountAct(s, a, "Switch the Fable store to Account-"+a.Number+"?", above, args...)
}

func menuSwitchMythos(s ioStreams) int {
	a, code := menuMythosAccount(s, true)
	if code != 0 {
		return menuStay
	}
	return menuAccountAct(s, a, "Use Account-"+a.Number+" for Mythos?", []string{menuAccountLine(a), "Mythos sessions start on its Mythos login."},
		"switch", "--store", "mythos", a.Number)
}

func menuStart(s ioStreams) int {
	return menuLoop(s, "Start a session", func() []menuItem {
		items := []menuItem{{label: "Start now", hint: "start", run: func(s ioStreams) int {
			if !menuConfirm(s, "Start a Claude session now?", menuSessionCloses) {
				return menuStay
			}
			return menuStartSession(s, nil, "")
		}}}
		if menuFableStore() {
			items = append(items, menuItem{label: "Start on Mythos…", hint: "start --mythos", run: menuStartMythos})
		} else {
			items = append(items, menuUnsupported("Start on Mythos…", "start --mythos", menuNoMythos))
		}
		items = append(items,
			menuItem{label: "Start on a chosen account…", hint: "start --account N", run: menuStartAccount},
			menuItem{label: "Start a command with its arguments…", hint: "start -- COMMAND ARGS", run: menuStartArgs},
			menuNextStart(),
			menuShow("Show the next start", "start", "--next", "show"))
		return items
	})
}

// menuNextStart switches Mythos for the next bare claude start on or off.
func menuNextStart() menuItem {
	if !menuFableStore() {
		return menuUnsupported("Next start: Mythos off", "start --next mythos|clear", menuNoMythos)
	}
	next, err := store.NextStartModel(paths.GetBackupRoot())
	switch {
	case err != nil:
		return menuUnsupported("Next start: unavailable", "start --next clear", err.Error())
	case next == mythosFamily:
		return menuAct("Next start: Mythos on", "Start the next claude without Mythos?", nil, "start", "--next", "clear")
	}
	return menuAct("Next start: Mythos off", "Start the next claude on Mythos?", []string{"Only the next bare claude start."}, "start", "--next", "mythos")
}

func menuStartMythos(s ioStreams) int {
	accounts, err := menuAccounts(s)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return menuStay
	}
	ready := menuMythosReady(accounts, false)
	labels := []string{"Any Mythos login with room"}
	for _, a := range ready {
		labels = append(labels, menuAccountLabel(a))
	}
	i, ok := menuChoose(s, "Start Mythos on which login?", labels)
	if !ok || !menuConfirm(s, "Start a Mythos session now?", menuSessionCloses) {
		return menuStay
	}
	if i == 0 {
		return menuStartSession(s, []string{"--mythos"}, "")
	}
	a := ready[i-1]
	if !menuAccountCurrent(s, a) {
		return menuStay
	}
	return menuStartSession(s, []string{"--mythos", "--account", a.Number}, store.MythosLoginDir(paths.GetBackupRoot(), a.Email, a.OrgUUID))
}

func menuStartAccount(s ioStreams) int {
	a, ok := menuPickAccount(s, "Start on which account?", func(a reporting.AccountSnapshot) bool {
		return isClaude(a) && !a.Disabled
	}, "No enabled Claude account is stored.")
	if !ok || !menuConfirm(s, "Start a session on Account-"+a.Number+"?", menuAccountLine(a), menuSessionCloses) || !menuAccountCurrent(s, a) {
		return menuStay
	}
	return menuStartSession(s, []string{"--account", a.Number}, "")
}

func menuStartArgs(s ioStreams) int {
	tail, ok := menuNativeArgs(s, "claude")
	if !ok || len(tail) == 0 {
		return menuStay
	}
	args := append([]string{"--"}, tail...)
	if !menuConfirm(s, "Start this command now?", menuCommandLine(append([]string{"start"}, args...)), menuSessionCloses) {
		return menuStay
	}
	return menuStartSession(s, args, "")
}

// menuNativeArgs reads one literal argument per entry until a blank one.
func menuNativeArgs(s ioStreams, first string) ([]string, bool) {
	var tail []string
	initial := first
	for {
		_, arg, ok := askMenu(s, "Command, then one argument per entry (blank finishes)", nil, initial)
		if !ok {
			return nil, false
		}
		if arg == "" {
			return tail, true
		}
		tail, initial = append(tail, arg), ""
	}
}

func menuSignIn(s ioStreams) {
	menuLoop(s, "Sign in", func() []menuItem {
		accounts, _ := menuAccounts(s)
		every := "Every login that needs one (none now)"
		if n := len(menuNeededLogins(accounts)); n > 0 {
			every = fmt.Sprintf("Every login that needs one (%d)", n)
		}
		items := []menuItem{
			menuShow(every, "login"),
			{label: "Every login of one account…", hint: "login N", run: menuSignInAccount},
			{label: "One login of one account…", hint: "login N --lineage L", run: menuSignInLogin},
		}
		if menuFableStore() {
			items = append(items,
				menuItem{label: "Fable logins…", hint: "fable --login, add --login --lineage fable", run: stay(menuFableSignIn)},
				menuItem{label: "Mythos logins…", hint: "add --login --lineage mythos", run: menuMythosSignIn})
		} else {
			items = append(items,
				menuUnsupported("Fable logins…", "fable --login, add --login --lineage fable", menuNoFable),
				menuUnsupported("Mythos logins…", "add --login --lineage mythos", menuNoMythos))
		}
		return append(items, menuShow("Logins of each account", "login", "--list"))
	})
}

// The sign-in walk asks before each browser sign-in, so these rows ask
// nothing first (menuConfirms).
func menuSignInAccount(s ioStreams) int {
	a, ok := menuPickAccount(s, "Sign in which account?", isClaude, "No Claude account is stored.")
	if !ok {
		return menuStay
	}
	return menuAccountAct(s, a, "", nil, "login", a.Number)
}

func menuSignInLogin(s ioStreams) int {
	a, ok := menuPickAccount(s, "Sign in a login of which account?", isClaude, "No Claude account is stored.")
	if !ok {
		return menuStay
	}
	labels := make([]string, len(reporting.Lineages))
	for i, lineage := range reporting.Lineages {
		labels[i] = reporting.LineageName(lineage)
		if a.Logins != nil {
			l := a.Logins.Of(lineage)
			l.Lineage = lineage
			if label := l.Label(); label != "" {
				labels[i] = label
			}
		}
	}
	i, ok := menuChoose(s, "Sign in which login of Account-"+a.Number+"?", labels)
	if !ok {
		return menuStay
	}
	lineage := reporting.Lineages[i]
	if lineage != reporting.LineageDefault && !menuFableStore() {
		fmt.Fprintln(s.err, map[string]string{reporting.LineageFable: menuNoFable, reporting.LineageMythos: menuNoMythos}[lineage])
		return menuStay
	}
	return menuAccountAct(s, a, "", nil, "login", a.Number, "--lineage", lineage)
}

func menuMythosSignIn(s ioStreams) int {
	a, ok := menuPickAccount(s, "Sign in for Mythos as which account?", func(a reporting.AccountSnapshot) bool {
		return isClaude(a) && !a.Disabled && a.Kind == "oauth" && a.Mythos
	}, "No enabled Claude account runs Mythos: tycswap cvp shows what each is offered; Manage an account… → Force a model… forces one.")
	if !ok {
		return menuStay
	}
	return menuAccountAct(s, a, "Sign in Account-"+a.Number+" for Mythos?", []string{menuAccountLine(a), "The browser opens for the sign-in."},
		"add", "--login", "--lineage", "mythos", "--slot", a.Number)
}

// menuField is one option of a form: a value or an on/off flag; a tail
// field goes after "--" to the native command.
type menuField struct {
	label, flag, empty string
	toggle, tail       bool
	value              string
}

// menuForm shows a command's options until the action or Back; it returns
// the options chosen.
func menuForm(s ioStreams, title, action string, fields []menuField) ([]string, bool) {
	for {
		items := []menuItem{{label: action}}
		for _, f := range fields {
			value := f.value
			switch {
			case f.toggle && value != "":
				value = "on"
			case f.toggle:
				value = "off"
			case value == "":
				value = f.empty
			}
			items = append(items, menuItem{label: f.label + ": " + termsafe.Strip(value), hint: f.flag})
		}
		i, ok := menuChoose(s, title, menuLabels(items))
		switch {
		case !ok:
			return nil, false
		case i == 0:
			var args, tail []string
			for _, f := range fields {
				switch {
				case f.value == "":
				case f.toggle:
					args = append(args, f.flag)
				case f.tail:
					tail = append(tail, f.flag, f.value)
				default:
					args = append(args, f.flag, f.value)
				}
			}
			if len(tail) > 0 {
				args = append(append(args, "--"), tail...)
			}
			return args, true
		}
		f := &fields[i-1]
		if f.toggle {
			f.value = map[bool]string{true: "", false: "on"}[f.value != ""]
			continue
		}
		if _, text, ok := askMenu(s, f.label+" (empty: "+f.empty+")", nil, f.value); ok {
			f.value = strings.TrimSpace(text)
		}
	}
}

// menuFormAct asks for the options, confirms, and runs command with them.
// Saving into a slot another account holds asks nothing first: the command
// asks whether to overwrite it, and no flag answers that.
func menuFormAct(title, action, question string, above []string, command []string, fields ...menuField) func(ioStreams) int {
	return func(s ioStreams) int {
		args, ok := menuForm(s, title, action, append([]menuField(nil), fields...))
		if !ok {
			return menuStay
		}
		args = append(append([]string(nil), command...), args...)
		if command[0] != "codex" && command[0] != "agy" && menuSlotTaken(s, args) {
			menuRun(s, args...)
			return menuStay
		}
		menuDo(s, question, above, args...)
		return menuStay
	}
}

// menuSlotTaken reports whether args name, with --slot, a slot a Claude
// account holds.
func menuSlotTaken(s ioStreams, args []string) bool {
	i := slices.Index(args, "--slot")
	if i < 0 || i+1 >= len(args) || slices.Contains(args[:i], "--") {
		return false
	}
	accounts, _ := menuAccounts(s)
	return slices.ContainsFunc(accounts, func(a reporting.AccountSnapshot) bool { return isClaude(a) && a.Number == args[i+1] })
}

var (
	menuAliasField = menuField{label: "Alias", flag: "--alias", empty: "none"}
	menuSlotField  = menuField{label: "Slot", flag: "--slot", empty: "the next free slot"}
)

func menuAdd(s ioStreams) {
	browser := []string{"The browser opens for the sign-in."}
	menuLoop(s, "Add account", func() []menuItem {
		p := menuProviders()
		items := menuOnly(p.claude,
			menuItem{label: "Sign in with Claude…", hint: "add --login", run: menuFormAct("Sign in with Claude", "Sign in now", "Sign in with Claude?", browser,
				[]string{"add", "--login"}, menuAliasField, menuSlotField,
				menuField{label: "Switch to it after signing in", flag: "--switch", toggle: true},
				menuField{label: "Email to sign in as", flag: "--email", empty: "any", tail: true})},
			menuItem{label: "Save the current Claude login…", hint: "add", run: menuFormAct("Save the current Claude login", "Save it",
				"Save the current Claude login?", []string{"It is stored as an account."}, []string{"add"}, menuAliasField, menuSlotField)},
			menuItem{label: "Setup token or API key…", hint: "add-token", run: menuFormAct("Setup token or API key", "Enter the token",
				"Add a setup token or API key?", []string{"The token is asked at a hidden prompt."},
				[]string{"add-token"}, menuField{label: "Email", flag: "--email", empty: "none"},
				menuField{label: "API endpoint", flag: "--base-url", empty: "Anthropic's"}, menuSlotField)})
		items = append(items, menuOnly(p.codex,
			menuItem{label: "Codex: sign in…", hint: "codex login", run: menuFormAct("Codex: sign in", "Sign in now", "Sign in to Codex?",
				[]string{"It changes the current Codex login; running sessions keep their account until restarted."},
				[]string{"codex", "login"}, menuAliasField, menuField{label: "Sign in with a device code", flag: "--device-auth", toggle: true})},
			menuItem{label: "Codex: save the current login…", hint: "codex add", run: menuFormAct("Codex: save the current login", "Save it",
				"Save the current Codex login?", []string{"It is stored as an account."}, []string{"codex", "add"}, menuAliasField)},
			menuAct("Codex: import from codex-auth", "Import the accounts codex-auth stored?", nil, "codex", "import-codex-auth"))...)
		return append(items, menuOnly(p.agy,
			menuItem{label: "Agy: sign in…", hint: "agy login", run: menuFormAct("Agy: sign in", "Sign in now", "Sign in to Agy?",
				[]string{"It changes the current Agy login; running sessions keep their account until restarted."},
				[]string{"agy", "login"}, menuAliasField, menuField{label: "Sign in without opening a browser", flag: "--no-browser", toggle: true})},
			menuItem{label: "Agy: save the current login…", hint: "agy add", run: menuFormAct("Agy: save the current login", "Save it",
				"Save the current Agy login?", []string{"It is stored as an account."}, []string{"agy", "add"}, menuAliasField)})...)
	})
}

func menuSessions(s ioStreams) {
	if !menuLinux() {
		fmt.Fprintln(s.err, menuNoSessions)
		return
	}
	menuLoop(s, "Sessions", func() []menuItem {
		return []menuItem{{label: "Move a session to another login…", hint: "use", run: stay(menuSessionDestination)}}
	})
}

func menuAuto(s ioStreams) {
	menuLoop(s, "Auto-switch", func() []menuItem {
		toggle := menuAct("Turn auto-switch on", "Turn auto-switch on?", []string{"It switches accounts before a limit."}, "auto", "on")
		if autoSwitchOn(paths.GetBackupRoot()) {
			toggle = menuAct("Turn auto-switch off", "Turn auto-switch off?", []string{"Accounts then switch only by hand."}, "auto", "off")
		}
		return []menuItem{
			toggle,
			menuShow("Status", "auto", "status"),
			menuAct("Check once now", "Run one auto-switch check now?", []string{"It may switch the default login."}, "auto", "--once"),
			menuShow("Dry run: what a check would do", "auto", "--once", "--dry-run"),
			menuAct("Run auto-switch in this terminal", "Run auto-switch in this terminal?", []string{"It runs until Ctrl-C."}, "auto"),
			{label: "Settings…", hint: "config set, config unset", run: stay(menuSettings)},
			{label: "Show one setting…", hint: "config get", run: menuConfigGet},
			menuShow("All settings", "config", "list"),
			menuShow("Settings file location", "config", "path"),
		}
	})
}

func menuConfigGet(s ioStreams) int {
	values := settings.EffectiveSettings(paths.GetBackupRoot())
	items := make([]menuItem, len(values))
	for i, value := range values {
		items[i] = menuItem{label: value.Spec.Dotted(), hint: menuSettingValue(value.Spec, value.Value)}
	}
	if i, ok := menuChoose(s, "Show which setting?", menuLabels(items)); ok {
		menuRun(s, "config", "get", values[i].Spec.Dotted())
	}
	return menuStay
}

func menuDashboards(prog string, s ioStreams) {
	portField := menuField{label: "Port", flag: "--port", empty: "a free port"}
	intervalField := menuField{label: "Refresh every (seconds)", flag: "--interval", empty: "5"}
	menuLoop(s, "Dashboards", func() []menuItem {
		return []menuItem{
			{label: "Live terminal view", hint: "tui", run: func(s ioStreams) int { menuRunScreen(s, "tui"); return menuStay }},
			{label: "Live watch view", hint: "watch", run: func(s ioStreams) int { menuRunScreen(s, "watch"); return menuStay }},
			{label: "Open the web dashboard", hint: "web --reuse", run: func(s ioStreams) int {
				args := []string{"web", "--reuse"}
				menuDone(s, args, menuOpenWeb(prog, s, args...), true)
				return menuStay
			}},
			{label: "Start the web server…", hint: "web --port --interval --no-open", run: func(s ioStreams) int {
				if args, ok := menuForm(s, "Start the web server (Ctrl-C stops it)", "Start it", []menuField{portField, intervalField,
					{label: "Do not open a browser", flag: "--no-open", toggle: true}}); ok {
					menuRun(s, append([]string{"web"}, args...)...)
				}
				return menuStay
			}},
			{label: "Start the tray app", hint: "app, in the background", run: func(s ioStreams) int {
				menuDone(s, []string{"app"}, menuStartApp(prog, s), true)
				return menuStay
			}},
			{label: "Run the tray app in this terminal…", hint: "app --open --port --interval", run: func(s ioStreams) int {
				if args, ok := menuForm(s, "Run the tray app in this terminal", "Run it", []menuField{
					{label: "Open the dashboard window at start", flag: "--open", toggle: true}, portField, intervalField}); ok {
					menuRun(s, append([]string{"app"}, args...)...)
				}
				return menuStay
			}},
			{label: "Tray app at login…", hint: "app --autostart on|off|status", run: menuAutostart},
		}
	})
}

func menuAutostart(s ioStreams) int {
	i, ok := menuChoose(s, "Start the tray app at login?", []string{"On", "Off", "Show the current setting"})
	switch {
	case !ok:
	case i == 2:
		menuRun(s, "app", "--autostart", "status")
	default:
		word := []string{"on", "off"}[i]
		menuDo(s, "Turn start at login "+word+"?", nil, "app", "--autostart", word)
	}
	return menuStay
}

// menuHelpVerbs are the commands whose help the menu shows.
var menuHelpVerbs = []string{"list", "status", "switch", "add", "add-token", "remove", "disable", "enable", "start", "use", "cvp", "models",
	"fable", "login", "alias", "swap", "move", "auto", "config", "export", "import", "menu", "tui", "watch", "web", "app", "upgrade", "purge", "migrate", "codex", "agy"}

// menuHelpArgs is the command that prints a verb's help: the main parser's
// verbs have only the main help (remove --help is a usage error, the flag
// remove takes a value), every other verb its own --help.
func menuHelpArgs(command ...string) []string {
	if _, main := subcommandFlags[command[0]]; main || command[0] == "switch" {
		return []string{"help"}
	}
	return append(slices.Clone(command), "--help")
}

func menuUpdate(s ioStreams) {
	menuLoop(s, "Update and version", func() []menuItem {
		return []menuItem{
			menuAct("Install the latest release", "Install the latest release?", nil, "upgrade"),
			menuShow("Version", "--version"),
			{label: "Help for a command…", hint: "help, COMMAND --help", run: func(s ioStreams) int {
				p := menuProviders()
				verbs := slices.DeleteFunc(slices.Clone(menuHelpVerbs), func(v string) bool { return !p.has(menuCommandProvider(v)) })
				i, ok := menuChoose(s, "Help for which command?", append([]string{"All commands"}, verbs...))
				switch {
				case !ok:
				case i == 0:
					menuRun(s, "help")
				default:
					menuRun(s, menuHelpArgs(verbs[i-1])...)
				}
				return menuStay
			}},
		}
	})
}
