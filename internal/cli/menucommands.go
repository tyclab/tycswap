//go:build linux

package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
)

// A field is a positional input. An option is either a flag or flag=field.
// Only these static tokens are split; a person's input stays one argument.
type menuAction struct {
	command, fields, options, description string
}

var menuActions = []menuAction{
	{"list", "", "--json --token-status --debug", "List Claude accounts"},
	{"status", "", "--json --debug", "Show the active Claude account"},
	{"models --list", "", "--json", "List preferred models"},
	{"models", "Account Allocation", "", "Choose or clear preferred models"},
	{"models", "Account --force=mythos|fable|mythos,fable|none", "", "Force a model the model catalog does not offer"},
	{"add", "", "--slot=Slot --alias=Name --debug", "Save the current login"},
	{"add --login", "", "--slot=Slot --alias=Name --switch --debug NativeArgs", "Sign in to a new login"},
	{"add-token", "", "--slot=Slot --email=Email --base-url=URL --debug", "Enter a setup token or API key at the secure prompt"},
	{"alias", "", "--debug", "List aliases"},
	{"alias", "Account Name", "--debug", "Set an alias"},
	{"alias --unset", "Account", "--debug", "Clear an alias"},
	{"disable", "Account", "--debug", "Disable an account"},
	{"enable", "Account", "--debug", "Enable an account"},
	{"move", "Account Slot", "--debug", "Move an account to a slot"},
	{"swap", "Account OtherAccount", "--debug", "Exchange two slots"},
	{"remove", "Account", "--debug", "Remove an account"},
	{"switch", "", "--strategy=best|next-available --json --debug", "Rotate the default login"},
	{"switch", "Account", "--force --yes --json --debug", "Select the default login"},
	{"use mythos", "", "--session=Session", "Move a session to the Mythos login"},
	{"use fable", "", "--session=Session", "Move a session to the Fable store"},
	{"use default", "", "--session=Session", "Move a session to the default login"},
	{"start", "", "--account=Account NativeArgs", "Start a new native process"},
	{"start --check", "", "", "Check a Claude status-line file against this login store"},
	{"start --list", "", "", "List the accounts with the no-start mark"},
	{"start --next show", "", "", "Show the model requested for the next bare Claude start"},
	{"start --allow", "OAuthAccount", "", "Remove an account's no-start mark"},
	{"start --disallow", "OAuthAccount", "", "Set an account's no-start mark"},
	{"cvp", "", "--check --json", "Show each account's CVP grant"},
	{"login --list", "", "--json", "Show each account's default, Fable and Mythos login"},
	{"login", "", "--lineage=default|fable|mythos", "Sign in, one after another, every login that needs it"},
	{"login", "Account", "--lineage=default|fable|mythos", "Sign in one account's logins"},
	{"auto on", "", "--if-unset", "Enable automatic switching"},
	{"auto off", "", "", "Disable automatic switching"},
	{"auto status", "", "--json", "Show automatic switching status"},
	{"auto", "", "--once --dry-run --json --interval=Seconds --five-hour-threshold=Percent --seven-day-threshold=Percent --model-threshold=Percent --cooldown=Seconds --debug", "Run automatic switching"},
	{"config list", "", "--json --debug", "List settings"},
	{"config get", "Setting", "--json --debug", "Read a setting"},
	{"config set", "Setting Value", "--debug", "Change a setting"},
	{"config unset", "Setting", "--debug", "Reset a setting"},
	{"config path", "", "--debug", "Show the settings file path"},
	{"export", "ExportFile", "--account=Account --full --debug", "Export accounts to a file"},
	{"import", "ImportFile", "--force --debug", "Import accounts from a file"},
	{"tui", "", "--debug", "Open the terminal dashboard"},
	{"watch", "", "--debug", "Open the live watch page"},
	{"web", "", "--port=Port --no-open --interval=Seconds --debug", "Run the web dashboard"},
	{"web --reuse", "", "", "Open the running dashboard"},
	{"app", "", "--open --headless --port=Port --interval=Seconds --no-update-check --autostart=on|off|status --debug", "Run or configure the tray app"},
	{"app --remote", "URL", "--open --no-update-check --token-file=Path --autostart=on|off|status --debug", "Connect the tray to a remote dashboard"},
	{"upgrade", "", "--debug", "Install the latest release"},
	{"migrate", "", "--dry-run --json", "Import the old Claude store"},
	{"purge", "", "--debug", "Purge Claude data"},
	{"--version", "", "", "Print the version"},
	{"help", "", "", "Show CLI help"},
}

func menuCommands(s ioStreams) int {
	actions := menuCommandActions()
	labels := make([]string, len(actions))
	for i, action := range actions {
		labels[i] = action.command + "   " + action.description
	}
	i, ok := menuChoose(s, "Choose a command", labels)
	if !ok {
		return menuStay
	}
	return runMenuAction(s, actions[i])
}

// menuCommandActions are the rows of All commands for the providers present.
func menuCommandActions() []menuAction {
	actions := slices.Clone(menuActions)
	actions = append(actions,
		menuAction{"add --login --lineage mythos", "--slot=MythosAccount", "--debug NativeArgs", "Enroll an independent Mythos login"},
		menuAction{"start --mythos", "", "--account=MythosStart", "Start a native Mythos session"},
		menuAction{"start --next mythos", "", "", "Set Mythos for the next bare Claude start"},
		menuAction{"start --next clear", "", "", "Clear Mythos for the next bare Claude start"},
		menuAction{"switch --store mythos", "MythosLogin", "--json --debug", "Use this login for Mythos"},
		menuAction{"switch --store fable --if-idle", "FableLogin", "--json --debug", "Select a saved login before starting Fable"},
		menuAction{"add --login --lineage fable", "--slot=Account", "--debug NativeArgs", "Enroll an independent Fable login"},
		menuAction{"fable --login", "", "", "Sign in for Fable each account without a Fable login"},
		menuAction{"switch --store fable --empty", "", "--json --debug", "Turn the Fable store off"})
	p := menuProviders()
	actions = slices.DeleteFunc(actions, func(a menuAction) bool { return !p.has(menuCommandProvider(a.command)) })
	if p.codex {
		actions = append(actions, menuProviderActions("codex", "Codex", "a Codex", codexVerbOrder, codexVerbs)...)
	}
	if p.agy {
		actions = append(actions, menuProviderActions("agy", "Agy", "an Agy", agyVerbOrder, agyVerbs)...)
	}
	return actions
}

// menuProviderActions are a Codex or Agy provider's rows: its help, then each
// verb with its fields and options.
func menuProviderActions(prefix, display, article string, order []string, verbs map[string]codexVerb) []menuAction {
	actions := []menuAction{{prefix + " --help", "", "", "Show all " + display + " account commands"}}
	for _, verb := range order {
		spec := verbs[verb]
		action := menuAction{command: prefix + " " + verb, description: spec.usage}
		var fields, opts []string
		for _, field := range spec.required {
			switch field {
			case "A", "NUM|EMAIL|ALIAS", "NUM|EMAIL":
				fields = append(fields, "Account")
			case "B":
				fields = append(fields, "OtherAccount")
			case "PATH":
				if verb == "export" {
					fields = append(fields, "ExportFile")
				} else {
					fields = append(fields, "ImportFile")
				}
			case "SLOT":
				fields = append(fields, "Slot")
			}
		}
		switch verb {
		case "switch":
			actions = append(actions, menuAction{prefix + " switch", "Account", "--debug", "Select a specific " + display + " account"})
			action.description = "Rotate " + display + " accounts"
		case "alias":
			actions = append(actions, menuAction{prefix + " alias --unset", "Account", "--debug", "Clear " + article + " alias"})
			fields = append(fields, "Name")
			action.description = "Set " + article + " alias"
		}
		if verb != "alias" {
			opts = append(opts, spec.bools...)
		}
		for _, flag := range spec.values {
			field := map[string]string{"--strategy": "best", "--alias": "Name", "--account": "Account"}[flag]
			opts = append(opts, flag+"="+field)
		}
		action.fields, action.options = strings.Join(fields, " "), strings.Join(append(opts, "--debug"), " ")
		actions = append(actions, action)
	}
	return actions
}

func pickMenuAllocation(s ioStreams) (string, bool) {
	sets := []string{"--derived", "mythos", "fable", "opus", "mythos,fable", "mythos,opus", "fable,opus", "mythos,fable,opus"}
	labels := slices.Clone(sets)
	labels[0] = "Clear explicit allocation"
	i, ok := menuChoose(s, "Preferred models", labels)
	if !ok {
		return "", false
	}
	return sets[i], true
}

type menuInvocation struct {
	args, tail []string
	accounts   []reporting.AccountSnapshot
}

func (cmd *menuInvocation) field(s ioStreams, name string) (string, bool) {
	switch name {
	case "Session":
		id, _, ok := menuMoveSession(s, cmd.args[1])
		return id, ok
	case "MythosStart", "MythosLogin":
		a, code := menuMythosAccount(s, name == "MythosLogin")
		if code != 0 {
			return "", false
		}
		cmd.accounts = append(cmd.accounts, a)
		return a.Number, true
	case "Account", "OtherAccount", "MythosAccount", "FableLogin":
		provider := reporting.ProviderClaude
		if cmd.args[0] == "codex" || cmd.args[0] == "agy" {
			provider = cmd.args[0]
		}
		var a reporting.AccountSnapshot
		var code int
		if name == "MythosAccount" || name == "FableLogin" {
			accounts, err := menuAccounts(s)
			if err != nil {
				fmt.Fprintln(s.err, err)
				return "", false
			}
			var eligible []reporting.AccountSnapshot
			fable := map[string]bool{}
			if name == "FableLogin" {
				rows, err := menuFableRows(s)
				if err != nil {
					fmt.Fprintln(s.err, err)
					return "", false
				}
				for _, row := range rows {
					fable[row.Number] = row.Login && row.Answer.Capable
				}
			}
			for _, row := range accounts {
				if row.ProviderName() == provider && row.Kind == "oauth" && (name == "MythosAccount" && ownLoginOffered(row) || name == "FableLogin" && !row.Disabled && fable[row.Number]) {
					eligible = append(eligible, row)
				}
			}
			if len(eligible) == 0 {
				if name == "FableLogin" {
					fmt.Fprintln(s.err, "No enabled account has an eligible saved Fable login.")
				} else {
					fmt.Fprintln(s.err, "Independent sign-in needs a Claude OAuth account that runs Mythos, or an enabled one that can start sessions.")
				}
				return "", false
			}
			title := "Sign in independently as which account?"
			if name == "FableLogin" {
				title = "Use which saved Fable login?"
			}
			a, code = pickAccountRows(s, title, eligible)
		} else {
			title := "Choose the account"
			if name == "OtherAccount" {
				title = "Swap with which account?"
			}
			a, code = menuSelectProviderAccount(s, title, provider)
		}
		if code != 0 {
			return "", false
		}
		cmd.accounts = append(cmd.accounts, a)
		return a.Number, true
	case "OAuthAccount":
		a, ok := menuPickAccount(s, "Choose the account", func(a reporting.AccountSnapshot) bool {
			return isClaude(a) && a.Kind != "api_key"
		}, "No Claude account signs in with a login.")
		if !ok {
			return "", false
		}
		cmd.accounts = append(cmd.accounts, a)
		return a.Number, true
	case "Allocation":
		return pickMenuAllocation(s)
	case "Setting":
		var keys []string
		for _, spec := range settings.SettingSpecs {
			keys = append(keys, spec.Dotted())
		}
		i, ok := menuChoose(s, "Choose a setting", keys)
		if !ok {
			return "", false
		}
		return keys[i], true
	case "ExportFile", "ImportFile":
		return menuTransferFile(s, name == "ExportFile", "")
	}
	if strings.Contains(name, "|") || name == "best" {
		values := strings.Split(name, "|")
		i, ok := menuChoose(s, "Choose a value", values)
		if !ok {
			return "", false
		}
		return values[i], true
	}
	_, text, ok := askMenu(s, name, nil, "")
	return text, ok && text != ""
}

// runMenuAction asks for a command's options, then runs it on the path its
// guided row takes; the force opens the guided force screen.
func runMenuAction(s ioStreams, action menuAction) int {
	if action.command == "models" && strings.Contains(action.fields, "--force=") {
		a, ok := menuPickAccount(s, "Force a model on which account?", func(a reporting.AccountSnapshot) bool {
			return isClaude(a) && a.Kind != "api_key"
		}, "No Claude account signs in with a login.")
		if ok {
			menuForce(s, a)
		}
		return menuStay
	}
	command := strings.Fields(action.command)
	options := strings.Fields(action.options)
	chosen := map[string]bool{}
	cmd := menuInvocation{args: command}
	var optional []string
	for {
		choices := []string{strings.TrimSpace("Run " + action.command + " " + strings.Join(optional, " ")), "Command help"}
		for _, option := range options {
			if !chosen[option] {
				label := option
				if option == "NativeArgs" {
					label = "--   Pass arguments to the native command…"
				}
				choices = append(choices, label)
			}
		}
		i, ok := menuChoose(s, "Options for "+action.command, choices)
		if !ok {
			return menuStay
		}
		switch i {
		case 0:
			for _, name := range strings.Fields(action.fields) {
				if flag, field, named := strings.Cut(name, "="); named {
					cmd.args = append(cmd.args, flag)
					name = field
				}
				value, ok := cmd.field(s, name)
				if !ok {
					return menuStay
				}
				cmd.args = append(cmd.args, value)
			}
			for _, account := range cmd.accounts {
				if !menuAccountCurrent(s, account) {
					return menuStay
				}
			}
			args := append(append(cmd.args, optional...), cmd.tail...)
			if command[0] == "switch" && len(cmd.accounts) == 1 && cmd.accounts[0].Kind == "api_key" && !slices.Contains(args, "--yes") {
				args = append(args, "--yes")
			}
			if action.command == "start --check" {
				file, ok := menuStatusFile(s)
				if !ok {
					return menuStay
				}
				defer file.Close()
				s.in = file
				menuRun(s, args...)
				return menuStay
			}
			return menuRunCommand(s, args)
		case 1:
			verb := command[:1:1]
			if command[0] == "codex" || command[0] == "agy" {
				verb = command[:2:2]
			}
			menuRun(s, menuHelpArgs(verb...)...)
			continue
		}
		opt := choices[i]
		if strings.HasPrefix(opt, "--   ") {
			opt = "NativeArgs"
		}
		chosen[opt] = true
		key, field, hasValue := strings.Cut(opt, "=")
		switch {
		case key == "NativeArgs":
			var tail []string
			for {
				_, arg, ok := askMenu(s, "Native argument (blank finishes, one argument per entry)", nil, "")
				if !ok {
					return menuStay
				}
				if arg == "" {
					break
				}
				tail = append(tail, arg)
			}
			if len(tail) > 0 {
				cmd.tail = append([]string{"--"}, tail...)
			}
		case hasValue || !strings.HasPrefix(key, "-"):
			if !hasValue {
				field = key
			}
			value, ok := cmd.field(s, field)
			if !ok {
				return menuStay
			}
			if hasValue {
				optional = append(optional, key)
			}
			optional = append(optional, value)
		default:
			optional = append(optional, key)
		}
	}
}

// menuRunCommand runs a command All commands… built as its guided row runs
// it: a session in this process (the menu closes with it), a full-screen
// view, the running dashboard, else the command, asked first when
// menuConfirms says so, with the pause after it.
func menuRunCommand(s ioStreams, args []string) int {
	line := menuCommandLine(args)
	switch {
	case menuIsSession(args):
		if !menuConfirm(s, "Start this session now?", line, menuSessionCloses) {
			return menuStay
		}
		return menuStartSession(s, args[1:])
	case args[0] == "tui" || args[0] == "watch":
		menuRunScreen(s, args...)
	case slices.Equal(args, []string{"web", "--reuse"}):
		menuDone(s, args, menuOpenWeb("tycswap", s, args...), true)
	default:
		args = menuAnswered(args)
		above := []string{menuCommandLine(args)}
		switch {
		case slices.Contains(args, "export"):
			above = append(above, "The export file contains account tokens.")
		case args[0] == "switch" && slices.Contains(args, "--yes"):
			above = append(above, menuAPIKeyNote)
		}
		menuDo(s, "Run this command?", above, args...)
	}
	return menuStay
}

// menuAnswered adds the flag that answers a command's own question, which
// the menu asks instead: codex remove's and codex purge's --yes.
func menuAnswered(args []string) []string {
	if len(args) > 1 && (args[0] == "codex" || args[0] == "agy") && (args[1] == "remove" || args[1] == "purge") && !slices.Contains(args, "--yes") && !slices.Contains(args, "-y") {
		return append(slices.Clone(args), "--yes")
	}
	return args
}

// menuIsSession reports whether a start launches a session rather than
// managing the no-start marks or the next start.
func menuIsSession(args []string) bool {
	if args[0] != "start" {
		return false
	}
	for _, word := range []string{"--list", "--next", "--allow", "--disallow", "--check", "--started", "--help"} {
		if slices.Contains(args, word) && !slices.Contains(args[:slices.Index(args, word)], "--") {
			return false
		}
	}
	return true
}
