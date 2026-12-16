// logins.go — the three logins of each account in one model:
// the default login, the Fable login and the Mythos login, each with one
// status, one label and one remedy, and whether `tycswap login` asks for its
// sign-in. Every surface that names a login's state renders from it.
package reporting

import (
	"slices"
	"strconv"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// The lineages, in the order a walk asks them.
const (
	LineageDefault = "default"
	LineageFable   = "fable"
	LineageMythos  = "mythos"
)

// Lineages is every lineage in walk order.
var Lineages = []string{LineageDefault, LineageFable, LineageMythos}

// The statuses of a login.
const (
	LoginOK            = "ok"
	LoginInUse         = "in use"
	LoginNone          = "none"
	LoginSignInAgain   = "sign in again"
	LoginNotApplicable = "not applicable"
)

// signInNotice is how long before a sign-in ends its renewal is asked. It may
// end up to three days before its date, so Claude Code's own warning three
// days ahead can be too late, and it names only the login in use.
const signInNotice = 7 * 24 * time.Hour

// LoginState is one login of an account. Needed: every surface names its
// sign-in. Offered: `tycswap login` asks for it although no surface does.
// SignInEnds: when the browser sign-in ends, zero when unknown.
type LoginState struct {
	Lineage    string    `json:"-"`
	Status     string    `json:"status"`
	Needed     bool      `json:"needed,omitempty"`
	Offered    bool      `json:"-"`
	SignInEnds time.Time `json:"signInEnds,omitzero"`
}

// Ending: the login works and its sign-in ends soon.
func (l LoginState) Ending() bool {
	return l.Needed && (l.Status == LoginOK || l.Status == LoginInUse)
}

// endsAt gives a signed-in login its sign-in's end: past it the login needs a
// sign-in again, within signInNotice of it a renewal, each while wanted.
func (l *LoginState) endsAt(ends, now time.Time, wanted bool) {
	if ends.IsZero() || l.Status != LoginOK && l.Status != LoginInUse {
		return
	}
	l.SignInEnds = ends
	if !now.Before(ends) {
		l.Status = LoginSignInAgain
	}
	l.Needed = wanted && now.Add(signInNotice).After(ends)
}

// AccountLogins are an account's three logins, the `logins` object of list
// JSON and the dashboard's rows.
type AccountLogins struct {
	Default LoginState `json:"default"`
	Fable   LoginState `json:"fable"`
	Mythos  LoginState `json:"mythos"`
}

// Each is the three logins in walk order.
func (a AccountLogins) Each() []LoginState { return []LoginState{a.Default, a.Fable, a.Mythos} }

// Needed is the logins whose sign-in `tycswap login` asks, in walk order.
func (a AccountLogins) Needed() []LoginState {
	return slices.DeleteFunc(a.Each(), func(l LoginState) bool { return !l.Needed })
}

// Of is the login of lineage.
func (a AccountLogins) Of(lineage string) LoginState {
	switch lineage {
	case LineageFable:
		return a.Fable
	case LineageMythos:
		return a.Mythos
	}
	return a.Default
}

// LineageName names a lineage's login in a sentence.
func LineageName(lineage string) string {
	switch lineage {
	case LineageFable:
		return "Fable login"
	case LineageMythos:
		return "Mythos login"
	}
	return "default login"
}

// Label is the login's one label per status: "Fable login", "Fable login:
// in use", "no Fable login", "Fable login: sign in again", "Fable login:
// sign-in ends Dec 17 17:29"; "" when the lineage does not apply.
func (l LoginState) Label() string {
	name := LineageName(l.Lineage)
	if l.Ending() {
		return name + ": sign-in ends " + l.EndClock()
	}
	switch l.Status {
	case LoginOK:
		return name
	case LoginInUse, LoginSignInAgain:
		return name + ": " + l.Status
	case LoginNone:
		return "no " + name
	}
	return ""
}

// EndClock is SignInEnds in local time.
func (l LoginState) EndClock() string { return l.SignInEnds.Local().Format("Jan 2 15:04") }

// Shown: a surface names the login. A login that is not there is named only
// while its sign-in is needed, so a box that does not use a lineage is not
// nagged.
func (l LoginState) Shown() bool {
	switch l.Status {
	case LoginOK, LoginInUse, LoginSignInAgain:
		return true
	case LoginNone:
		return l.Needed
	}
	return false
}

// Remedy is the command that signs the login in: "tycswap login N" while
// its sign-in is needed, else "tycswap login N --lineage <lineage>", which
// signs it in although the walk does not ask for it.
func (l LoginState) Remedy(num string) string {
	if l.Status != LoginNone && l.Status != LoginSignInAgain && !l.Ending() {
		return ""
	}
	if !l.Needed {
		return LoginRemedy([]string{num}) + " --lineage " + l.Lineage
	}
	return LoginRemedy([]string{num})
}

// LoginRemedy is the one command for logins of nums to sign in: `tycswap
// login N` for one account, `tycswap login` for several.
func LoginRemedy(nums []string) string {
	nums = slices.Compact(slices.Clone(nums))
	if len(nums) == 1 {
		return "tycswap login " + nums[0]
	}
	return "tycswap login"
}

// LoginsNeeded is, in roster order, the accounts with a login whose sign-in
// is needed.
func LoginsNeeded(logins map[string]AccountLogins, data *store.SequenceData) []string {
	var out []string
	for _, n := range sequenceOf(data) {
		if num := strconv.Itoa(n); len(logins[num].Needed()) > 0 {
			out = append(out, num)
		}
	}
	return out
}

func sequenceOf(data *store.SequenceData) []int {
	if data == nil {
		return nil
	}
	return data.Sequence
}

// ReadLogins is every roster account's three logins. It reads the roster,
// the stored logins, the quarantines and the cached usage: no request, no
// write, no lock. s is the default store.
func ReadLogins(s *store.Store, data *store.SequenceData) map[string]AccountLogins {
	s = s.OneRead()
	if data == nil || s.IsFable() {
		return map[string]AccountLogins{}
	}
	return loginsFrom(s, data, readFableView(s, data), readMythosView(s, data), nil)
}

// loginsFrom is ReadLogins on views the caller has read; infos, when it has
// them, carry the default logins' credentials.
func loginsFrom(s *store.Store, data *store.SequenceData, fable *fableView, mythos mythosView, infos []AccountInfo) map[string]AccountLogins {
	out := map[string]AccountLogins{}
	if data == nil {
		return out
	}
	ids := map[string]usage.Identity{}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		rec, _ := recordFor(data, num)
		ids[num] = usage.Identity{Email: recStr(rec, "email"), OrgUUID: recStr(rec, "organizationUuid")}
	}
	entries := s.Usage.Entries(ids)
	dead := DefaultQuarantine(s)
	view := s.WithoutLineageWrites()
	view.OAuth = nil // the live login's account from backup or chain: no request
	active := view.ResolveLiveSlot(data).Slot
	_, fableErr := s.ForFable()
	fableNeeded := FableSignInNeeded(s)
	box := s.HasMythosLogins()
	now := s.Clk.Now()
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		kind := s.AccountKindFor(num)
		logins := AccountLogins{
			Default: LoginState{Lineage: LineageDefault, Status: LoginOK},
			Fable:   LoginState{Lineage: LineageFable, Status: LoginNotApplicable},
			Mythos:  LoginState{Lineage: LineageMythos, Status: LoginNotApplicable},
		}
		_, quarantined := dead[num]
		switch {
		case kind == "api_key":
			logins.Default.Status = LoginNotApplicable
		case quarantined || entries[num].TokenDead():
			// Needed for an enabled account, as the Fable and Mythos logins.
			logins.Default = LoginState{Lineage: LineageDefault, Status: LoginSignInAgain, Needed: !store.DisabledFrom(data, num)}
		case num == active:
			logins.Default.Status = LoginInUse
		}
		if logins.Default.Status == LoginOK || logins.Default.Status == LoginInUse {
			ends := oauth.SignInEnds(defaultCreds(s, infos, n, ids[num].Email, num == active))
			logins.Default.endsAt(ends, now, !store.DisabledFrom(data, num))
		}
		if kind == "oauth" && fableErr == nil {
			logins.Fable = fableLoginState(s, data, fable, num, slices.Contains(fableNeeded, num))
			logins.Mythos = mythosLoginState(s, data, mythos, num, box)
		}
		out[num] = logins
	}
	return out
}

// defaultCreds is account n's default credential: its info's, else the live
// one while it is active, else the stored one; "" when it cannot be read.
func defaultCreds(s *store.Store, infos []AccountInfo, n int, email string, active bool) string {
	if i := slices.IndexFunc(infos, func(info AccountInfo) bool { return info.Number == n }); i >= 0 {
		return infos[i].Creds
	}
	if active {
		if live, _, err := s.Creds.ReadActive(); err == nil && live != "" {
			return live
		}
	}
	creds, _ := s.ReadAccountCredentials(strconv.Itoa(n), email)
	return creds
}

// fableLoginState: the Fable login's state from the Fable view; an account
// without one has none while FableSignInNeeded names it (needed) or its
// catalog or a force makes it run Fable, the answer the snapshot shows,
// read without the credential.
func fableLoginState(s *store.Store, data *store.SequenceData, fable *fableView, num string, needed bool) LoginState {
	state := LoginState{Lineage: LineageFable, Status: LoginNotApplicable}
	runsFable, _ := s.FableFromCatalog(data, num)
	switch login := fable.login(num); {
	case login != nil && login.Status == FableSignInAgain:
		state.Status = LoginSignInAgain
	case login != nil && login.Live:
		state.Status = LoginInUse
	case login != nil:
		state.Status = LoginOK
	case needed || runsFable.Capable:
		state.Status = LoginNone
	}
	state.Needed = needed && (state.Status == LoginNone || state.Status == LoginSignInAgain)
	if login := fable.login(num); login != nil {
		state.endsAt(login.signInEnds, s.Clk.Now(), fableServable(s, data, num))
	}
	return state
}

// mythosLoginState: the Mythos login's state from the Mythos view; needed
// while the account runs Mythos, is enabled and allocated Mythos, and its
// login has no credential file or one without a token, on a box where some
// account has a Mythos login (box); on a box without one it is offered.
func mythosLoginState(s *store.Store, data *store.SequenceData, mythos mythosView, num string, box bool) LoginState {
	state := LoginState{Lineage: LineageMythos, Status: LoginNotApplicable}
	login := mythos.logins[num]
	switch {
	case login == nil && s.MythosFor(data, num):
		state.Status = LoginNone
	case login == nil:
		return state
	case login.Status == LoginNone:
		state.Status = LoginNone
	case login.Status != FableLoginOK:
		state.Status = LoginSignInAgain
	case login.Live:
		state.Status = LoginInUse
	default:
		state.Status = LoginOK
	}
	wanted := !store.DisabledFrom(data, num) && s.MythosFor(data, num) && allocatedTo(data, num, LineageMythos)
	if state.Status == LoginNone || state.Status == LoginSignInAgain {
		state.Needed, state.Offered = box && wanted, !box && wanted
	}
	if login != nil {
		state.endsAt(login.signInEnds, s.Clk.Now(), wanted)
	}
	return state
}

// allocatedTo: num's model allocation, explicit or derived, includes family.
func allocatedTo(data *store.SequenceData, num, family string) bool {
	models, explicit := store.ModelsFrom(data, num)
	return !explicit || slices.Contains(models, family)
}

// LoginSignInLine names the accounts with a login to sign in and the one
// command for them: "Account-7 needs a Fable sign-in: tycswap login 7",
// "Accounts 7 and 11 need a sign-in: tycswap login"; the lineage is named
// while every such login is a Fable or every one a Mythos login, and the
// first end while each of them still works: "Account-7 needs a sign-in before
// Dec 17 17:29: tycswap login 7". "" for none.
func LoginSignInLine(logins map[string]AccountLogins, nums []string) string {
	kinds := map[string]bool{}
	ending, first := true, LoginState{}
	for _, num := range nums {
		for _, l := range logins[num].Needed() {
			kinds[l.Lineage] = true
			ending = ending && l.Ending()
			if first.SignInEnds.IsZero() || l.SignInEnds.Before(first.SignInEnds) {
				first = l
			}
		}
	}
	what := " a sign-in"
	if len(kinds) == 1 && !kinds[LineageDefault] {
		for lineage := range kinds {
			what = " a " + lineageWord(lineage) + " sign-in"
		}
	}
	if ending && !first.SignInEnds.IsZero() {
		what += " before " + first.EndClock()
	}
	return accountsHint(nums, "needs", "need", what+": "+LoginRemedy(nums))
}

func lineageWord(lineage string) string {
	if lineage == LineageMythos {
		return "Mythos"
	}
	return "Fable"
}

// loginTags is list's markers for an account's Fable and Mythos logins, and
// for a default login whose sign-in ends soon.
func loginTags(logins AccountLogins) []LoginState {
	var out []LoginState
	if logins.Default.Ending() {
		out = append(out, logins.Default)
	}
	for _, l := range []LoginState{logins.Fable, logins.Mythos} {
		if l.Shown() {
			out = append(out, l)
		}
	}
	return out
}

// loginTag is list's marker for a login: in use in bold, one to sign in in
// yellow, else muted.
func loginTag(l LoginState) string {
	tag := "(" + l.Label() + ")"
	switch {
	case l.Ending():
		return printer.Yellowed(tag)
	case l.Status == LoginInUse:
		return printer.BoldAccent(tag)
	case l.Status == LoginSignInAgain || l.Status == LoginNone:
		return printer.Yellowed(tag)
	}
	return printer.Muted(tag)
}

// loginLine is status's and list's line for logins to sign in: the Fable-room hint
// while no account the Fable store can hold has Fable room, else the
// accounts with a login whose sign-in is needed and the one command for
// them; "" for neither.
func loginLine(s *store.Store, data *store.SequenceData, logins map[string]AccountLogins, fable *fableView) string {
	if fable != nil {
		if _, hint := fableRoomWithoutLogin(s); hint != "" {
			return hint
		}
	}
	if hint := LoginSignInLine(logins, LoginsNeeded(logins, data)); hint != "" {
		return printer.Yellowed(hint)
	}
	return ""
}

// MythosSignInHint names accounts with Mythos room whose Mythos login needs
// a sign-in, and the one command for them; "" for none.
func MythosSignInHint(nums []string) string {
	switch len(nums) {
	case 0:
		return ""
	case 1:
		return "Account-" + nums[0] + " has Mythos room but its Mythos login needs a sign-in: " + LoginRemedy(nums)
	}
	return accountsHint(nums, "", "have", " Mythos room but their Mythos logins need a sign-in: "+LoginRemedy(nums))
}
