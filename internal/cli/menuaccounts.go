package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
)

const (
	menuNoFable  = "The Fable store needs a file-based credential store; macOS keeps Claude Code's login in the Keychain."
	menuNoMythos = "Mythos logins need a file-based credential store; macOS keeps Claude Code's login in the Keychain."
)

// menuAccountLabel is an account row with list's markers, in list's order.
func menuAccountLabel(a reporting.AccountSnapshot) string {
	label := termsafe.Strip(a.Email)
	if a.Alias != "" {
		label = termsafe.Strip(a.Alias) + " (" + label + ")"
	}
	tag := termsafe.Strip(a.DisplayTag())
	if plan := termsafe.Strip(a.Plan); plan != "" {
		tag += " · " + plan
	}
	row := fmt.Sprintf("%s #%s  %s [%s]", a.ProviderName(), a.Number, label, tag)
	var markers []string
	mark := func(on bool, text string) {
		if on {
			markers = append(markers, text)
		}
	}
	mark(a.BaseURL != "", "→ "+ccsettings.Host(a.BaseURL))
	mark(a.IsActive, "(active)")
	mark(a.StartLogin, "(start login)")
	mark(a.FableCapable, "(Fable)")
	mark(a.Mythos, "(Mythos)")
	if a.CVP != nil {
		cvpLabel := reporting.CVPLabel(*a.CVP, true)
		mark(cvpLabel != "", "("+cvpLabel+")")
	}
	mark(a.Disabled, "(disabled)")
	mark(a.AtLimit, "at limit: "+strings.Join(a.LimitingWindows, ", "))
	for _, l := range menuLoginTags(a) {
		markers = append(markers, "("+l.Label()+")")
	}
	mark(a.MythosLogin != nil && a.MythosLogin.ChoiceNote != "", "(only ready login)")
	if len(markers) > 0 {
		row += " " + strings.Join(markers, " ")
	}
	return termsafe.Strip(row)
}

// menuLoginTags is list's login markers; a row read without the login model
// takes them from its Fable and Mythos logins.
func menuLoginTags(a reporting.AccountSnapshot) []reporting.LoginState {
	var logins []reporting.LoginState
	if a.Logins != nil {
		logins = []reporting.LoginState{a.Logins.Fable, a.Logins.Mythos}
	} else {
		if a.FableLogin != nil {
			l := reporting.LoginState{Lineage: reporting.LineageFable, Status: a.FableLogin.Status}
			if a.FableLogin.Live && l.Status == reporting.LoginOK {
				l.Status = reporting.LoginInUse
			}
			logins = append(logins, l)
		}
		if a.MythosLogin != nil {
			l := reporting.LoginState{Lineage: reporting.LineageMythos, Status: a.MythosLogin.Status}
			if a.MythosLogin.Live && l.Status == reporting.LoginOK {
				l.Status = reporting.LoginInUse
			}
			logins = append(logins, l)
		}
	}
	var out []reporting.LoginState
	for _, l := range logins {
		if l.Shown() {
			out = append(out, l)
		}
	}
	return out
}

func selectProviderAccount(s ioStreams, title, provider string) (reporting.AccountSnapshot, int) {
	accounts, err := menuAccounts(s)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return reporting.AccountSnapshot{}, 1
	}
	if provider != "" {
		filtered := make([]reporting.AccountSnapshot, 0, len(accounts))
		for _, account := range accounts {
			if account.ProviderName() == provider {
				filtered = append(filtered, account)
			}
		}
		accounts = filtered
	}
	return pickAccountRows(s, title, accounts)
}

func pickAccountRows(s ioStreams, title string, accounts []reporting.AccountSnapshot) (reporting.AccountSnapshot, int) {
	if len(accounts) == 0 {
		fmt.Fprintln(s.err, "No matching accounts. Run tycswap menu add to sign in.")
		return reporting.AccountSnapshot{}, 1
	}
	labels := make([]string, len(accounts))
	for i, a := range accounts {
		labels[i] = menuAccountLabel(a)
	}
	i, _, ok := askMenu(s, title, labels, "")
	if !ok {
		return reporting.AccountSnapshot{}, 130
	}
	return accounts[i], 0
}

// menuPickAccount asks for one of the accounts keep takes; none says why
// there is none. Without any account it offers Add account… in place.
func menuPickAccount(s ioStreams, title string, keep func(reporting.AccountSnapshot) bool, none string) (reporting.AccountSnapshot, bool) {
	accounts, err := menuAccounts(s)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return reporting.AccountSnapshot{}, false
	}
	if len(accounts) == 0 {
		menuOfferAdd(s)
		return reporting.AccountSnapshot{}, false
	}
	var rows []reporting.AccountSnapshot
	for _, a := range accounts {
		if keep == nil || keep(a) {
			rows = append(rows, a)
		}
	}
	if len(rows) == 0 {
		fmt.Fprintln(s.err, none)
		return reporting.AccountSnapshot{}, false
	}
	a, code := pickAccountRows(s, title, rows)
	return a, code == 0
}

func menuOfferAdd(s ioStreams) {
	add := menuLabels([]menuItem{{label: "Add account…", hint: "add, add-token, codex"}})
	if i, _, ok := askMenu(s, "No account yet", append(add, "Back"), ""); ok && i == 0 {
		menuAdd(s)
	}
}

func isClaude(a reporting.AccountSnapshot) bool { return a.ProviderName() == reporting.ProviderClaude }

func menuAccountCurrent(s ioStreams, selected reporting.AccountSnapshot) bool {
	accounts, err := menuAccounts(s)
	if err == nil {
		for _, a := range accounts {
			if a.Key() == selected.Key() && a.Email == selected.Email && a.OrgUUID == selected.OrgUUID && a.OrgName == selected.OrgName &&
				a.AccountKey == selected.AccountKey && a.Kind == selected.Kind && a.BaseURL == selected.BaseURL {
				return true
			}
		}
	}
	fmt.Fprintln(s.err, "The account changed while the menu was open. Choose it again.")
	return false
}

// menuAccountAct confirms, checks that the account is still the one chosen,
// and runs the command.
func menuAccountAct(s ioStreams, a reporting.AccountSnapshot, question string, args ...string) int {
	if menuConfirm(s, question) && menuAccountCurrent(s, a) {
		menuRun(s, args...)
	}
	return menuStay
}

// menuManage asks for an account, then for one action on it, until Back.
func menuManage(s ioStreams) {
	s = menuStreams(s)
	for {
		a, ok := menuPickAccount(s, "Manage which account?", nil, "")
		if !ok {
			return
		}
		items := menuCodexActions(a)
		if isClaude(a) {
			items = menuClaudeActions(a)
		}
		i, _, ok := askMenu(s, termsafe.Strip(a.Email), append(menuLabels(items), "Back"), "")
		if ok && i < len(items) {
			items[i].run(s)
		}
	}
}

func menuAccountName(a reporting.AccountSnapshot) string {
	return "Account-" + a.Number + " (" + termsafe.Strip(a.Email) + ")"
}

func menuClaudeActions(a reporting.AccountSnapshot) []menuItem {
	num, name := a.Number, menuAccountName(a)
	var items []menuItem
	add := func(label, hint string, run func(ioStreams) int) {
		items = append(items, menuItem{label: label, hint: hint, run: run})
	}
	act := func(label, question string, args ...string) {
		add(label, strings.Join(args, " "), func(s ioStreams) int { return menuAccountAct(s, a, question, args...) })
	}
	if a.Disabled {
		why := name + " is disabled: choose Enable account first."
		items = append(items, menuUnsupported("Switch to it", "switch "+num, why), menuUnsupported("Use its saved login…", "switch "+num+" --force", why))
	} else {
		act("Switch to it", "Switch the default login to "+name+"?", "switch", num)
		act("Use its saved login…", "Use the saved login of "+name+", even if the live login is newer? It replaces the current Claude login.", "switch", num, "--force")
	}
	renew, question := []string{"add", "--login"}, "Sign in again as "+termsafe.Strip(a.Email)+" in the browser?"
	if a.IsActive {
		renew, question = append(renew, "--switch"), "Sign in again and replace the active Claude login?"
	}
	add("Sign in again…", "add --login", func(s ioStreams) int {
		return menuAccountAct(s, a, question, append(renew, "--", "--email", a.Email)...)
	})
	if a.Kind != "api_key" {
		fable := "Sign in for Fable…"
		if a.FableLogin != nil {
			fable = "Sign in again for Fable…"
		}
		if menuFableStore() {
			act(fable, "Sign in for Fable as "+name+" in the browser?", fableSignInArgs(num)...)
		} else {
			items = append(items, menuUnsupported(fable, "add --login --lineage fable", menuNoFable))
		}
	}
	if a.Mythos && a.Kind == "oauth" && !a.Disabled {
		mythos := "Sign in for Mythos…"
		if a.MythosLogin != nil {
			mythos = "Sign in again for Mythos…"
		}
		if menuFableStore() {
			act(mythos, "Sign in for Mythos as "+name+" in the browser?", "add", "--login", "--lineage", "mythos", "--slot", num)
		} else {
			items = append(items, menuUnsupported(mythos, "add --login --lineage mythos", menuNoMythos))
		}
	}
	if a.MythosLogin != nil && a.MythosLogin.Selectable {
		act("Use for Mythos", "Use the Mythos login of "+name+" for Mythos sessions?", "switch", "--store", "mythos", num)
	}
	items = append(items, menuAliasActions(a, nil)...)
	items = append(items, menuSlotActions(a, nil)...)
	if a.Disabled {
		act("Enable account", "Enable "+name+"? Auto-switch and switches may take it again.", "enable", num)
	} else {
		act("Disable account", "Disable "+name+"? Auto-switch and switches leave it out until it is enabled.", "disable", num)
	}
	add("Preferred models…", "models "+num+" SET", func(s ioStreams) int {
		set, ok := pickMenuModels(s)
		if !ok {
			return menuStay
		}
		return menuAccountAct(s, a, "Let "+name+" serve "+set+"?", "models", num, set)
	})
	act("Clear preferred models", "Clear the preferred models of "+name+"? It serves what the policy derives.", "models", num, "--derived")
	if a.Kind != "api_key" {
		add("Force a model the provider does not offer…", "models "+num+" --force SET", func(s ioStreams) int {
			return menuForce(s, a)
		})
	}
	if a.StartLogin {
		act("Stop using it as a start login", "Stop using "+name+" as a start login?", "start", "--disallow", num)
	} else {
		act("Make it a start login", "Make "+name+" a start login? tycswap start launches on start logins.", "start", "--allow", num)
	}
	act("Remove account…", "Remove "+name+" from tycswap? Its stored login is deleted.", "remove", num)
	return items
}

func menuCodexActions(a reporting.AccountSnapshot) []menuItem {
	num, name := a.Number, "Codex "+menuAccountName(a)
	act := func(label, question string, args ...string) menuItem {
		return menuItem{label: label, hint: strings.Join(args, " "), run: func(s ioStreams) int { return menuAccountAct(s, a, question, args...) }}
	}
	items := []menuItem{act("Switch to it", "Switch Codex to "+name+"?", "codex", "switch", num)}
	items = append(items, menuAliasActions(a, []string{"codex"})...)
	items = append(items, menuSlotActions(a, []string{"codex"})...)
	if a.Disabled {
		items = append(items, act("Enable account", "Return "+name+" to auto-rotation?", "codex", "enable", num))
	} else {
		items = append(items, act("Disable account", "Hold "+name+" out of auto-rotation?", "codex", "disable", num))
	}
	return append(items, act("Remove account…", "Remove "+name+" from tycswap?", "codex", "remove", num))
}

func menuAliasActions(a reporting.AccountSnapshot, prefix []string) []menuItem {
	num, name := a.Number, menuAccountName(a)
	cmd := func(args ...string) []string { return append(append([]string(nil), prefix...), args...) }
	items := []menuItem{{label: "Set alias…", hint: strings.Join(cmd("alias", num, "NAME"), " "), run: func(s ioStreams) int {
		_, alias, ok := askMenu(s, "Alias (empty removes it)", nil, a.Alias)
		if !ok {
			return menuStay
		}
		if strings.TrimSpace(alias) == "" {
			return menuAccountAct(s, a, "Remove the alias of "+name+"?", cmd("alias", num, "--unset")...)
		}
		return menuAccountAct(s, a, "Set the alias of "+name+" to "+termsafe.Strip(alias)+"?", cmd("alias", num, alias)...)
	}}}
	if a.Alias != "" {
		unset := cmd("alias", num, "--unset")
		items = append(items, menuItem{label: "Remove alias", hint: strings.Join(unset, " "), run: func(s ioStreams) int {
			return menuAccountAct(s, a, "Remove the alias of "+name+"?", unset...)
		}})
	}
	return items
}

func menuSlotActions(a reporting.AccountSnapshot, prefix []string) []menuItem {
	num, name := a.Number, menuAccountName(a)
	cmd := func(args ...string) []string { return append(append([]string(nil), prefix...), args...) }
	provider := a.ProviderName()
	return []menuItem{
		{label: "Move to another slot…", hint: strings.Join(cmd("move", num, "SLOT"), " "), run: func(s ioStreams) int {
			_, slot, ok := askMenu(s, "Destination slot", nil, "")
			if !ok || strings.TrimSpace(slot) == "" {
				return menuStay
			}
			return menuAccountAct(s, a, "Move "+name+" to slot "+termsafe.Strip(slot)+"? An occupied slot is swapped.", cmd("move", num, slot)...)
		}},
		{label: "Swap with another account…", hint: strings.Join(cmd("swap", num, "OTHER"), " "), run: func(s ioStreams) int {
			other, ok := menuPickAccount(s, "Swap with which account?", func(o reporting.AccountSnapshot) bool {
				return o.ProviderName() == provider && o.Number != num
			}, "There is no other account to swap with.")
			if !ok || !menuAccountCurrent(s, other) {
				return menuStay
			}
			return menuAccountAct(s, a, "Swap the slots of "+name+" and "+menuAccountName(other)+"?", cmd("swap", num, other.Number)...)
		}},
	}
}

// menuForced is the families account num is forced to serve, from the
// roster; a store without one forces nothing.
var menuForced = func(s ioStreams, num string) ([]string, error) {
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		return nil, err
	}
	data, err := sw.SequenceForUpdate()
	if err != nil {
		return nil, err
	}
	var forced []string
	if store.MythosForced(data, num) {
		forced = append(forced, lifecycle.ForceMythos)
	}
	if store.FableForced(data, num) {
		forced = append(forced, lifecycle.ForceFable)
	}
	return forced, nil
}

// menuForce replaces the account's whole forced set, as models ID --force
// does: it shows what is forced now and says what a choice removes.
func menuForce(s ioStreams, a reporting.AccountSnapshot) int {
	forced, err := menuForced(s, a.Number)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return menuStay
	}
	words := func(set []string) string {
		if len(set) == 0 {
			return "nothing"
		}
		return strings.Join(set, " and ")
	}
	fmt.Fprintln(s.err, "Needed only when the model catalog does not list a model the account runs; tycswap cvp shows what it offers.")
	fmt.Fprintln(s.err, "Forced now: "+words(forced)+". The choice replaces the whole set.")
	sets := [][]string{{lifecycle.ForceMythos}, {lifecycle.ForceFable}, {lifecycle.ForceMythos, lifecycle.ForceFable}, nil}
	labels := []string{"Mythos only", "Fable only", "Mythos and Fable", "Nothing: the catalog decides"}
	for i, set := range sets {
		if slices.Equal(set, forced) {
			labels[i] += " (now)"
		}
	}
	i, _, ok := askMenu(s, "Force what on "+menuAccountName(a)+"?", labels, "")
	if !ok {
		return menuStay
	}
	chosen := sets[i]
	if slices.Equal(chosen, forced) {
		fmt.Fprintln(s.err, "That is forced already.")
		return menuStay
	}
	var removed []string
	for _, f := range forced {
		if !slices.Contains(chosen, f) {
			removed = append(removed, f)
		}
	}
	value, question := "none", "Remove the force of "+words(forced)+" from "+menuAccountName(a)+"?"
	if len(chosen) > 0 {
		value, question = strings.Join(chosen, ","), "Force "+words(chosen)+" on "+menuAccountName(a)+"?"
		if len(removed) > 0 {
			question += " It removes the force of " + words(removed) + "."
		}
	}
	return menuAccountAct(s, a, question, "models", a.Number, "--force", value)
}

// pickMenuModels asks for a model set for an account's allocation.
func pickMenuModels(s ioStreams) (string, bool) {
	sets := []string{"mythos", "fable", "opus", "mythos,fable", "mythos,opus", "fable,opus", "mythos,fable,opus"}
	i, _, ok := askMenu(s, "Preferred models", sets, "")
	if !ok {
		return "", false
	}
	return sets[i], true
}

// menuSettings changes one setting; a boolean reads on or off.
func menuSettings(s ioStreams) {
	values := settings.EffectiveSettings(paths.GetBackupRoot())
	labels := make([]string, len(values))
	for i, value := range values {
		labels[i] = menuLabels([]menuItem{{label: value.Spec.Label() + ": " + menuSettingValue(value.Spec, value.Value), hint: "config set " + value.Spec.Dotted()}})[0]
	}
	i, _, ok := askMenu(s, "Auto-switch settings", labels, "")
	if !ok {
		return
	}
	spec := values[i].Spec
	key := spec.Dotted()
	if spec.Kind == settings.KindBool || spec.Kind == settings.KindChoice {
		choices, args := append([]string(nil), spec.Choices...), append([]string(nil), spec.Choices...)
		if spec.Kind == settings.KindBool {
			choices, args = []string{"on", "off"}, []string{"true", "false"}
		}
		selected, _, ok := askMenu(s, spec.Label(), append(choices, "Reset to default"), "")
		switch {
		case !ok:
		case selected == len(choices):
			if menuConfirm(s, "Reset "+key+" to its default?") {
				menuRun(s, "config", "unset", key)
			}
		case menuConfirm(s, "Set "+key+" to "+choices[selected]+"?"):
			menuRun(s, "config", "set", key, args[selected])
		}
		return
	}
	_, value, ok := askMenu(s, spec.Help+" (empty resets)", nil, settings.FormatSettingValue(values[i].Value))
	switch {
	case !ok:
	case value == "":
		if menuConfirm(s, "Reset "+key+" to its default?") {
			menuRun(s, "config", "unset", key)
		}
	case menuConfirm(s, "Set "+key+" to "+termsafe.Strip(value)+"?"):
		menuRun(s, "config", "set", key, value)
	}
}

func menuSettingValue(spec settings.Spec, value any) string {
	if b, ok := value.(bool); ok && spec.Kind == settings.KindBool {
		return onOffWord(b)
	}
	return settings.FormatSettingValue(value)
}
