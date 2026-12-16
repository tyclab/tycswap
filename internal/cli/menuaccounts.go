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
		if a.Logins.Default.Ending() {
			logins = slices.Insert(logins, 0, a.Logins.Default)
		}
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

// selectProviderAccount asks for an account of provider, as a command's
// missing argument; menuSelectProviderAccount is the menu's, ending in Back.
func selectProviderAccount(s ioStreams, title, provider string) (reporting.AccountSnapshot, int) {
	return selectAccount(s, title, provider, false)
}

func menuSelectProviderAccount(s ioStreams, title, provider string) (reporting.AccountSnapshot, int) {
	return selectAccount(s, title, provider, true)
}

func selectAccount(s ioStreams, title, provider string, back bool) (reporting.AccountSnapshot, int) {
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
	return pickAccounts(s, title, accounts, back)
}

func pickAccountRows(s ioStreams, title string, accounts []reporting.AccountSnapshot) (reporting.AccountSnapshot, int) {
	return pickAccounts(s, title, accounts, true)
}

func pickAccounts(s ioStreams, title string, accounts []reporting.AccountSnapshot, back bool) (reporting.AccountSnapshot, int) {
	if len(accounts) == 0 {
		fmt.Fprintln(s.err, "No matching accounts. Run tycswap menu add to sign in.")
		return reporting.AccountSnapshot{}, 1
	}
	labels := make([]string, len(accounts))
	for i, a := range accounts {
		labels[i] = menuAccountLabel(a)
	}
	choose := func() (int, bool) { i, _, ok := askMenu(s, title, labels, ""); return i, ok }
	if back {
		choose = func() (int, bool) { return menuChoose(s, title, labels) }
	}
	i, ok := choose()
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
	add := menuLabels([]menuItem{{label: "Add account…", hint: "add, add-token, codex, agy"}})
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

// menuAccountAct asks as menuDo does, checks that the account is still the
// one chosen, and runs the command.
func menuAccountAct(s ioStreams, a reporting.AccountSnapshot, question string, above []string, args ...string) int {
	if menuConfirms(args) && !menuConfirm(s, question, above...) || !menuAccountCurrent(s, a) {
		return menuStay
	}
	menuRun(s, args...)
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
		var items []menuItem
		switch a.ProviderName() {
		case reporting.ProviderClaude:
			items = menuClaudeActions(a)
		case reporting.ProviderAgy:
			items = menuAgyActions(a)
		default:
			items = menuCodexActions(a)
		}
		if i, ok := menuChoose(s, termsafe.Strip(a.Email), menuLabels(items)); ok {
			items[i].run(s)
		}
	}
}

func menuAccountName(a reporting.AccountSnapshot) string {
	return "Account-" + a.Number + " (" + termsafe.Strip(a.Email) + ")"
}

// menuAccountLine names an account on the line above a question.
func menuAccountLine(a reporting.AccountSnapshot) string {
	return "Account-" + a.Number + ": " + termsafe.Strip(a.Email)
}

// menuAPIKeyNote is what the switch onto an API-key account says before its
// question, which --yes answers once the menu asked.
const menuAPIKeyNote = "An API-key account authenticates with a key instead of a subscription login, and its usage is billed per token."

// menuSwitchArgs is the switch to a; one onto an API-key account carries
// --yes, the menu's question being the one the switch would ask.
func menuSwitchArgs(a reporting.AccountSnapshot, force bool) ([]string, []string) {
	args, above := []string{"switch", a.Number}, []string{menuAccountLine(a)}
	if force {
		args = append(args, "--force")
		above = append(above, "Its saved login replaces the current Claude login, even if the live login is newer.")
	}
	if a.Kind == "api_key" {
		args = append(args, "--yes")
		above = append(above, menuAPIKeyNote)
	}
	return args, above
}

func menuClaudeActions(a reporting.AccountSnapshot) []menuItem {
	num, name, ref, line := a.Number, menuAccountName(a), "Account-"+a.Number, menuAccountLine(a)
	var items []menuItem
	add := func(label, hint string, run func(ioStreams) int) {
		items = append(items, menuItem{label: label, hint: hint, run: run})
	}
	act := func(label, question, does string, args ...string) {
		above := []string{line}
		if does != "" {
			above = append(above, does)
		}
		add(label, strings.Join(args, " "), func(s ioStreams) int { return menuAccountAct(s, a, question, above, args...) })
	}
	if a.Disabled {
		why := name + " is disabled: choose Enable account first."
		items = append(items, menuUnsupported("Switch to it", "switch "+num, why), menuUnsupported("Use its saved login…", "switch "+num+" --force", why))
	} else {
		for _, force := range []bool{false, true} {
			args, above := menuSwitchArgs(a, force)
			label, question := "Switch to it", "Switch to "+ref+"?"
			if force {
				label, question = "Use its saved login…", "Use the saved login of "+ref+"?"
			}
			add(label, strings.Join(args, " "), func(s ioStreams) int { return menuAccountAct(s, a, question, above, args...) })
		}
	}
	renew, does := []string{"add", "--login"}, "The browser opens for the sign-in."
	if a.IsActive {
		renew, does = append(renew, "--switch"), "The sign-in replaces the active Claude login."
	}
	act("Sign in again…", "Sign in again as "+ref+"?", does, append(renew, "--", "--email", a.Email)...)
	if a.Kind != "api_key" {
		fable := "Sign in for Fable…"
		if a.FableLogin != nil {
			fable = "Sign in again for Fable…"
		}
		if menuFableStore() {
			act(fable, "Sign in "+ref+" for Fable?", "The browser opens for the sign-in.", fableSignInArgs(num)...)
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
			act(mythos, "Sign in "+ref+" for Mythos?", "The browser opens for the sign-in.", "add", "--login", "--lineage", "mythos", "--slot", num)
		} else {
			items = append(items, menuUnsupported(mythos, "add --login --lineage mythos", menuNoMythos))
		}
	}
	if a.MythosLogin != nil && a.MythosLogin.Selectable {
		act("Use for Mythos", "Use "+ref+" for Mythos?", "Mythos sessions start on its Mythos login.", "switch", "--store", "mythos", num)
	}
	items = append(items, menuAliasActions(a, nil)...)
	items = append(items, menuSlotActions(a, nil)...)
	if a.Disabled {
		act("Enable account", "Enable "+ref+"?", "Auto-switch and switches may take it again.", "enable", num)
	} else {
		act("Disable account", "Disable "+ref+"?", "Auto-switch and switches leave it out until it is enabled.", "disable", num)
	}
	add("Preferred models…", "models "+num+" SET", func(s ioStreams) int {
		set, ok := pickMenuModels(s)
		if !ok {
			return menuStay
		}
		return menuAccountAct(s, a, "Let "+ref+" serve "+set+"?", []string{line}, "models", num, set)
	})
	act("Clear preferred models", "Clear the models of "+ref+"?", "It serves what the policy derives.", "models", num, "--derived")
	if a.Kind != "api_key" {
		add("Force a model the provider does not offer…", "models "+num+" --force SET", func(s ioStreams) int {
			return menuForce(s, a)
		})
	}
	if a.StartLogin {
		act("Stop using it as a start login", "Stop "+ref+" as a start login?", "", "start", "--disallow", num)
	} else {
		act("Make it a start login", "Make "+ref+" a start login?", "tycswap start launches on start logins.", "start", "--allow", num)
	}
	act("Remove account…", "Remove "+ref+"?", "", "remove", num)
	return items
}

func menuCodexActions(a reporting.AccountSnapshot) []menuItem {
	num, ref := a.Number, "Codex Account-"+a.Number
	act := func(label, question, does string, args ...string) menuItem {
		above := []string{"Codex " + menuAccountLine(a)}
		if does != "" {
			above = append(above, does)
		}
		return menuItem{label: label, hint: strings.Join(args, " "), run: func(s ioStreams) int { return menuAccountAct(s, a, question, above, args...) }}
	}
	items := []menuItem{act("Switch to it", "Switch to "+ref+"?", "", "codex", "switch", num)}
	items = append(items, menuAliasActions(a, []string{"codex"})...)
	items = append(items, menuSlotActions(a, []string{"codex"})...)
	if a.Disabled {
		items = append(items, act("Enable account", "Enable "+ref+"?", "It returns to auto-rotation.", "codex", "enable", num))
	} else {
		items = append(items, act("Disable account", "Disable "+ref+"?", "It stays out of auto-rotation.", "codex", "disable", num))
	}
	// --yes answers the removal's own question, which the menu asked.
	return append(items, act("Remove account…", "Remove "+ref+"?", "Its stored login is deleted.", "codex", "remove", num, "--yes"))
}

func menuAgyActions(a reporting.AccountSnapshot) []menuItem {
	num, ref := a.Number, "Agy Account-"+a.Number
	act := func(label, question, does string, args ...string) menuItem {
		above := []string{"Agy " + menuAccountLine(a)}
		if does != "" {
			above = append(above, does)
		}
		return menuItem{label: label, hint: strings.Join(args, " "), run: func(s ioStreams) int { return menuAccountAct(s, a, question, above, args...) }}
	}
	items := []menuItem{act("Switch to it", "Switch to "+ref+"?", "", "agy", "switch", num)}
	items = append(items, menuAliasActions(a, []string{"agy"})...)
	items = append(items, menuSlotActions(a, []string{"agy"})...)
	if a.Disabled {
		items = append(items, act("Enable account", "Enable "+ref+"?", "It returns to auto-rotation.", "agy", "enable", num))
	} else {
		items = append(items, act("Disable account", "Disable "+ref+"?", "It stays out of auto-rotation.", "agy", "disable", num))
	}
	return append(items, act("Remove account…", "Remove "+ref+"?", "Its stored login is deleted.", "agy", "remove", num, "--yes"))
}

func menuAliasActions(a reporting.AccountSnapshot, prefix []string) []menuItem {
	num, ref, line := a.Number, "Account-"+a.Number, menuAccountLine(a)
	cmd := func(args ...string) []string { return append(append([]string(nil), prefix...), args...) }
	items := []menuItem{{label: "Set alias…", hint: strings.Join(cmd("alias", num, "NAME"), " "), run: func(s ioStreams) int {
		_, alias, ok := askMenu(s, "Alias (empty removes it)", nil, a.Alias)
		if !ok {
			return menuStay
		}
		if strings.TrimSpace(alias) == "" {
			return menuAccountAct(s, a, "Remove the alias of "+ref+"?", []string{line}, cmd("alias", num, "--unset")...)
		}
		return menuAccountAct(s, a, "Set the alias of "+ref+"?", []string{line, "New alias: " + alias}, cmd("alias", num, alias)...)
	}}}
	if a.Alias != "" {
		unset := cmd("alias", num, "--unset")
		items = append(items, menuItem{label: "Remove alias", hint: strings.Join(unset, " "), run: func(s ioStreams) int {
			return menuAccountAct(s, a, "Remove the alias of "+ref+"?", []string{line, "Alias now: " + a.Alias}, unset...)
		}})
	}
	return items
}

func menuSlotActions(a reporting.AccountSnapshot, prefix []string) []menuItem {
	num, ref, line := a.Number, "Account-"+a.Number, menuAccountLine(a)
	cmd := func(args ...string) []string { return append(append([]string(nil), prefix...), args...) }
	provider := a.ProviderName()
	return []menuItem{
		{label: "Move to another slot…", hint: strings.Join(cmd("move", num, "SLOT"), " "), run: func(s ioStreams) int {
			_, slot, ok := askMenu(s, "Destination slot", nil, "")
			if !ok || strings.TrimSpace(slot) == "" {
				return menuStay
			}
			return menuAccountAct(s, a, "Move "+ref+" to another slot?", []string{line, "To slot " + slot + "; an occupied slot is swapped."}, cmd("move", num, slot)...)
		}},
		{label: "Swap with another account…", hint: strings.Join(cmd("swap", num, "OTHER"), " "), run: func(s ioStreams) int {
			other, ok := menuPickAccount(s, "Swap with which account?", func(o reporting.AccountSnapshot) bool {
				return o.ProviderName() == provider && o.Number != num
			}, "There is no other account to swap with.")
			if !ok || !menuAccountCurrent(s, other) {
				return menuStay
			}
			return menuAccountAct(s, a, "Swap "+ref+" with Account-"+other.Number+"?", []string{line, menuAccountLine(other)}, cmd("swap", num, other.Number)...)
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
	i, ok := menuChoose(s, "Force what on Account-"+a.Number+"?", labels)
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
	ref, above := "Account-"+a.Number, []string{menuAccountLine(a)}
	value, question := "none", "Remove the force of "+words(forced)+" from "+ref+"?"
	if len(chosen) > 0 {
		value, question = strings.Join(chosen, ","), "Force "+words(chosen)+" on "+ref+"?"
		if len(removed) > 0 {
			above = append(above, "It removes the force of "+words(removed)+".")
		}
	}
	return menuAccountAct(s, a, question, above, "models", a.Number, "--force", value)
}

// pickMenuModels asks for a model set for an account's allocation.
func pickMenuModels(s ioStreams) (string, bool) {
	sets := []string{"mythos", "fable", "opus", "mythos,fable", "mythos,opus", "fable,opus", "mythos,fable,opus"}
	i, ok := menuChoose(s, "Preferred models", sets)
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
	i, ok := menuChoose(s, "Auto-switch settings", labels)
	if !ok {
		return
	}
	spec := values[i].Spec
	key := spec.Dotted()
	reset := func() {
		menuDo(s, "Reset "+key+"?", []string{"It goes back to its default."}, "config", "unset", key)
	}
	if spec.Kind == settings.KindBool || spec.Kind == settings.KindChoice {
		choices, args := append([]string(nil), spec.Choices...), append([]string(nil), spec.Choices...)
		if spec.Kind == settings.KindBool {
			choices, args = []string{"on", "off"}, []string{"true", "false"}
		}
		selected, ok := menuChoose(s, spec.Label(), append(choices, "Reset to default"))
		switch {
		case !ok:
		case selected == len(choices):
			reset()
		default:
			menuDo(s, "Set "+key+"?", []string{"New value: " + choices[selected]}, "config", "set", key, args[selected])
		}
		return
	}
	_, value, ok := askMenu(s, spec.Help+" (empty resets)", nil, settings.FormatSettingValue(values[i].Value))
	switch {
	case !ok:
	case value == "":
		reset()
	default:
		menuDo(s, "Set "+key+"?", []string{"New value: " + value}, "config", "set", key, value)
	}
}

func menuSettingValue(spec settings.Spec, value any) string {
	if b, ok := value.(bool); ok && spec.Kind == settings.KindBool {
		return onOffWord(b)
	}
	return settings.FormatSettingValue(value)
}
