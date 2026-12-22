//go:build linux

package reporting

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/store"
)

// loginsStore: alice (1, live) and bob (2) on OAuth, carol (3) an API key;
// extra is spliced into bob's record.
func loginsStore(t *testing.T, extra string) *store.Store {
	t.Helper()
	s := newStore(t, nil, nil)
	writeLiveConfig(t, s, "alice@example.com", "")
	writeSequenceRaw(t, s, `{
  "activeAccountNumber": 1, "lastUpdated": "x", "sequence": [1, 2, 3],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": "", "organizationName": ""},
    "2": {"email": "bob@example.com", "organizationUuid": "", "organizationName": ""`+extra+`},
    "3": {"email": "carol@example.com", "organizationUuid": "", "organizationName": "", "kind": "api_key"}
  }
}`)
	writeActiveCreds(t, s, oauthCreds("at1", "rt1", 0))
	writeBackup(t, s, "1", "alice@example.com", oauthCreds("at1", "rt1", 0), `{"oauthAccount":{"emailAddress":"alice@example.com"}}`)
	writeBackup(t, s, "2", "bob@example.com", oauthCreds("at2", "rt2", 0), `{"oauthAccount":{"emailAddress":"bob@example.com"}}`)
	return s
}

// mythosCredential writes email's Mythos login file with creds; "" leaves
// only the directory.
func mythosCredential(t *testing.T, s *store.Store, email, creds string) string {
	t.Helper()
	dir := store.MythosLoginDir(s.BackupDir(), email, "")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if creds != "" {
		if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(creds), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func readLogins(t *testing.T, s *store.Store) map[string]AccountLogins {
	t.Helper()
	data, err := s.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	return ReadLogins(s, data)
}

// The Mythos login: none (no credential file) is not sign in again (a file
// without a token); its sign-in is needed only for an enabled account that
// runs Mythos and is allocated it, on a box where some account has a Mythos
// login.
func TestMythosLoginStates(t *testing.T) {
	for _, tc := range []struct {
		name, extra, creds string
		box                bool
		want               LoginState
	}{
		{"no Mythos login on the box", `, "mythos": true`, "", false, LoginState{Lineage: LineageMythos, Status: LoginNone, Offered: true}},
		{"none, the box has one", `, "mythos": true`, "", true, LoginState{Lineage: LineageMythos, Status: LoginNone, Needed: true}},
		{"a file without a token", `, "mythos": true`, `{"claudeAiOauth":{}}`, true, LoginState{Lineage: LineageMythos, Status: LoginSignInAgain, Needed: true}},
		{"signed in", `, "mythos": true`, oauthCreds("m2", "mr2", 0), true, LoginState{Lineage: LineageMythos, Status: LoginOK}},
		{"disabled", `, "mythos": true, "disabled": true`, "", true, LoginState{Lineage: LineageMythos, Status: LoginNone}},
		{"allocated away from Mythos", `, "mythos": true, "models": ["opus"]`, "", true, LoginState{Lineage: LineageMythos, Status: LoginNone}},
		{"no Mythos", ``, "", true, LoginState{Lineage: LineageMythos, Status: LoginNotApplicable}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := loginsStore(t, tc.extra)
			if tc.box {
				mythosCredential(t, s, "alice@example.com", oauthCreds("m1", "mr1", 0))
			}
			if tc.creds != "" {
				mythosCredential(t, s, "bob@example.com", tc.creds)
			}
			if got := readLogins(t, s)["2"].Mythos; got != tc.want {
				t.Fatalf("Mythos login %+v, want %+v", got, tc.want)
			}
		})
	}
	t.Run("in use", func(t *testing.T) {
		s := loginsStore(t, `, "mythos": true`)
		dir := mythosCredential(t, s, "bob@example.com", oauthCreds("m2", "mr2", 0))
		if err := store.SelectMythosLogin(s.BackupDir(), dir); err != nil {
			t.Fatal(err)
		}
		if got := readLogins(t, s)["2"].Mythos; got.Status != LoginInUse || got.Label() != "Mythos login: in use" {
			t.Fatalf("selected Mythos login %+v", got)
		}
	})
}

// The default login: in use while live, sign in again (needed) while the
// engine's quarantine names its stored login, not applicable for an API key;
// a quarantine entry whose login was signed in again since stands no more.
func TestDefaultLoginStates(t *testing.T) {
	s := loginsStore(t, "")
	rejected := rejectedDefault(true)
	logins := readLogins(t, s)
	if logins["1"].Default.Status != LoginInUse || logins["2"].Default.Status != LoginOK || logins["3"].Default.Status != LoginNotApplicable {
		t.Fatalf("default logins %+v %+v %+v", logins["1"].Default, logins["2"].Default, logins["3"].Default)
	}
	if err := autoswitch.Quarantine(s.StatePath(), clock.System{}, "2", "bob@example.com", "invalid_grant", oauthCreds("at2", "rt2", 0), func(autoswitch.Event) {}); err != nil {
		t.Fatal(err)
	}
	if got := readLogins(t, s)["2"].Default; !reflect.DeepEqual(got, rejected) {
		t.Fatalf("quarantined default login %+v", got)
	}
	if got := LoginsNeeded(readLogins(t, s), mustSeq(t, s)); len(got) != 1 || got[0] != "2" {
		t.Fatalf("accounts with a login to sign in %v, want [2]", got)
	}
	writeBackup(t, s, "2", "bob@example.com", oauthCreds("at2b", "rt2b", 0), `{"oauthAccount":{"emailAddress":"bob@example.com"}}`)
	if got := readLogins(t, s)["2"].Default; got.Status != LoginOK || got.Needed {
		t.Fatalf("default login signed in again since its quarantine: %+v", got)
	}
	// A refresh token the usage cache reads dead needs a sign-in as well.
	writeUsageRows(t, s, map[string]any{"2": map[string]any{"email": "bob@example.com", "organizationUuid": "", "authDeadStrikes": 1}})
	if got := readLogins(t, s)["2"].Default; !reflect.DeepEqual(got, rejected) {
		t.Fatalf("default login with a dead refresh token %+v", got)
	}
}

// endingCreds is a login whose sign-in ends at end.
func endingCreds(access string, end time.Time) string {
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":%q,"refreshToken":"rt-%s","refreshTokenExpiresAt":%d}}`, access, access, end.UnixMilli())
}

// A working login whose sign-in ends within signInNotice needs a renewal and
// keeps its status; one further off only carries the date, one past it reads
// sign in again, and a disabled account's is not asked. The live default
// login's date is the live credential's, not its backup's.
func TestALoginWhoseSignInEndsSoon(t *testing.T) {
	now := time.Date(2026, 12, 16, 19, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, extra string
		left        time.Duration
		status      string
		needed      bool
	}{
		{"far", "", signInNotice + time.Minute, LoginOK, false},
		{"soon", "", signInNotice - time.Minute, LoginOK, true},
		{"past", "", -time.Minute, LoginSignInAgain, true},
		{"soon, disabled", `, "disabled": true`, time.Hour, LoginOK, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := loginsStore(t, tc.extra+`, "mythos": true`)
			s.Clk = clock.NewFake(now)
			end := now.Add(tc.left)
			writeBackup(t, s, "2", "bob@example.com", endingCreds("at2", end), `{"oauthAccount":{"emailAddress":"bob@example.com"}}`)
			mythosCredential(t, s, "bob@example.com", endingCreds("m2", end))
			logins := readLogins(t, s)["2"]
			for _, l := range logins.Each() {
				if l.Lineage == LineageFable {
					continue
				}
				if l.Status != tc.status || l.Needed != tc.needed || !l.SignInEnds.Equal(end) || l.Ending() != (tc.needed && tc.status == LoginOK) {
					t.Errorf("%s %+v, want status %q needed %v ending %s", l.Lineage, l, tc.status, tc.needed, end)
				}
			}
		})
	}
	s := loginsStore(t, "")
	s.Clk = clock.NewFake(now)
	writeActiveCreds(t, s, endingCreds("at1", now.Add(time.Hour)))
	live := readLogins(t, s)["1"].Default
	if live.Status != LoginInUse || !live.Ending() {
		t.Fatalf("live default login %+v, want in use and ending", live)
	}
	clockText := now.Add(time.Hour).Local().Format("Jan 2 15:04")
	if got, want := live.Label(), "default login: sign-in ends "+clockText; got != want {
		t.Errorf("label %q, want %q", got, want)
	}
	if got := live.Remedy("1"); got != "tycswap login 1" {
		t.Errorf("remedy %q", got)
	}
	logins := readLogins(t, s)
	if got, want := LoginSignInLine(logins, LoginsNeeded(logins, mustSeq(t, s))), "Account-1 needs a sign-in before "+clockText+": tycswap login 1"; got != want {
		t.Errorf("line %q, want %q", got, want)
	}
	// Beside a dead login the line names no date: that one is due now.
	logins["2"] = AccountLogins{Default: LoginState{Lineage: LineageDefault, Status: LoginSignInAgain, Needed: true}}
	if got, want := LoginSignInLine(logins, []string{"1", "2"}), "Accounts 1 and 2 need a sign-in: tycswap login"; got != want {
		t.Errorf("line %q, want %q", got, want)
	}
}

func rejectedDefault(needed bool) LoginState {
	rejected, ended := true, false
	return LoginState{Lineage: LineageDefault, Status: LoginSignInAgain, Needed: needed, Rejected: &rejected, Ended: &ended}
}

// A disabled account's dead default login reads sign in again but is not
// asked for, as its Fable and Mythos logins are not; its remedy names the
// lineage, which signs it in anyway.
func TestADisabledAccountsDeadDefaultLoginIsNotAsked(t *testing.T) {
	s := loginsStore(t, `, "disabled": true`)
	writeUsageRows(t, s, map[string]any{"2": map[string]any{"email": "bob@example.com", "organizationUuid": "", "authDeadStrikes": 1}})
	got := readLogins(t, s)["2"].Default
	if !reflect.DeepEqual(got, rejectedDefault(false)) || got.Remedy("2") != "tycswap login 2 --lineage default" {
		t.Fatalf("disabled account's dead default login %+v, remedy %q", got, got.Remedy("2"))
	}
	if needed := LoginsNeeded(readLogins(t, s), mustSeq(t, s)); len(needed) != 0 {
		t.Fatalf("accounts with a login to sign in %v, want none", needed)
	}
}

func mustSeq(t *testing.T, s *store.Store) *store.SequenceData {
	t.Helper()
	data, err := s.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// One label and one remedy per status; the line names the lineage while
// every login to sign in is of one, and the one command for the accounts.
func TestLoginLabelsAndRemedies(t *testing.T) {
	for _, tc := range []struct {
		state       LoginState
		label, cure string
		shown       bool
	}{
		{LoginState{Lineage: LineageFable, Status: LoginOK}, "Fable login", "", true},
		{LoginState{Lineage: LineageFable, Status: LoginInUse}, "Fable login: in use", "", true},
		{LoginState{Lineage: LineageFable, Status: LoginNone}, "no Fable login", "tycswap login 4 --lineage fable", false},
		{LoginState{Lineage: LineageFable, Status: LoginNone, Needed: true}, "no Fable login", "tycswap login 4", true},
		{LoginState{Lineage: LineageMythos, Status: LoginSignInAgain, Needed: true}, "Mythos login: sign in again", "tycswap login 4", true},
		{LoginState{Lineage: LineageMythos, Status: LoginSignInAgain}, "Mythos login: sign in again", "tycswap login 4 --lineage mythos", true},
		{LoginState{Lineage: LineageDefault, Status: LoginSignInAgain, Needed: true}, "default login: sign in again", "tycswap login 4", true},
		{LoginState{Lineage: LineageDefault, Status: LoginSignInAgain}, "default login: sign in again", "tycswap login 4 --lineage default", true},
		{LoginState{Lineage: LineageMythos, Status: LoginNotApplicable}, "", "", false},
	} {
		if got := tc.state.Label(); got != tc.label {
			t.Errorf("%+v label %q, want %q", tc.state, got, tc.label)
		}
		if got := tc.state.Remedy("4"); got != tc.cure {
			t.Errorf("%+v remedy %q, want %q", tc.state, got, tc.cure)
		}
		if got := tc.state.Shown(); got != tc.shown {
			t.Errorf("%+v shown %v, want %v", tc.state, got, tc.shown)
		}
	}
	fable := AccountLogins{Fable: LoginState{Lineage: LineageFable, Status: LoginNone, Needed: true}}
	mixed := AccountLogins{Default: LoginState{Lineage: LineageDefault, Status: LoginSignInAgain, Needed: true}}
	logins := map[string]AccountLogins{"2": fable, "5": fable, "7": mixed}
	for _, tc := range []struct {
		nums []string
		want string
	}{
		{nil, ""},
		{[]string{"2"}, "Account-2 needs a Fable sign-in: tycswap login 2"},
		{[]string{"2", "5"}, "Accounts 2 and 5 need a Fable sign-in: tycswap login"},
		{[]string{"2", "7"}, "Accounts 2 and 7 need a sign-in: tycswap login"},
	} {
		if got := LoginSignInLine(logins, tc.nums); got != tc.want {
			t.Errorf("LoginSignInLine(%v) = %q, want %q", tc.nums, got, tc.want)
		}
	}
}

// fableAnswerReads counts the stored-credential reads made for an account's
// Fable answer (Store.FableEntitlement), as
// countingCreds attributes the live credential's reads by caller.
type fableAnswerReads struct {
	credstore.Store
	reads map[string]int
}

func (c *fableAnswerReads) ReadBackup(num, email string) (string, error) {
	pc := make([]uintptr, 64)
	frames := runtime.CallersFrames(pc[:runtime.Callers(2, pc)])
	for more := true; more; {
		var f runtime.Frame
		if f, more = frames.Next(); strings.HasSuffix(f.Function, ".FableEntitlement") {
			c.reads[num]++
			break
		}
	}
	return c.Store.ReadBackup(num, email)
}

// One snapshot reads no stored credential for the Fable answer: neither for a
// forced account nor for one without a recorded plan.
func TestOneSnapshotReadsNoCredentialForTheFableAnswer(t *testing.T) {
	s := loginsStore(t, `, "fableContinue": true`)
	counter := &fableAnswerReads{Store: s.Creds, reads: map[string]int{}}
	s.Creds = counter
	snap := Snapshot(s, map[string]bool{})
	if len(counter.reads) != 0 {
		t.Fatalf("stored-credential reads for the Fable answer in one snapshot: %v, want none", counter.reads)
	}
	bob := snap.Accounts[1]
	if !bob.FableCapable || bob.FableBy != store.FableByForced || bob.Logins == nil || bob.Logins.Fable.Status != LoginNone {
		t.Fatalf("the forced account's row: Fable %v by %q, logins %+v", bob.FableCapable, bob.FableBy, bob.Logins)
	}
	if alice := snap.Accounts[0]; alice.FableCapable || alice.Logins == nil || alice.Logins.Fable.Status != LoginNotApplicable {
		t.Fatalf("the account without a Fable login or answer: Fable %v, logins %+v", alice.FableCapable, alice.Logins)
	}
}

func enterDefault(t *testing.T, s *store.Store, num, email, reason, creds string) {
	t.Helper()
	if err := autoswitch.Quarantine(s.StatePath(), clock.System{}, num, email, reason, creds, func(autoswitch.Event) {}); err != nil {
		t.Fatal(err)
	}
}

// Each reader of a default login takes a strike alone and an entry alone as a
// rejection, and holds an account with an identity conflict out without
// calling its login rejected.
func TestReadersOfAHeldDefaultLogin(t *testing.T) {
	enter := func(reason string) func(*testing.T, *store.Store) {
		return func(t *testing.T, s *store.Store) {
			enterDefault(t, s, "2", "bob@example.com", reason, oauthCreds("at2", "rt2", 0))
		}
	}
	for name, tc := range map[string]struct {
		hold                  func(*testing.T, *store.Store)
		held, rejected, entry bool
	}{
		"nothing": {hold: func(*testing.T, *store.Store) {}},
		"a strike": {held: true, rejected: true, hold: func(t *testing.T, s *store.Store) {
			writeUsageRows(t, s, map[string]any{"2": map[string]any{"email": "bob@example.com", "organizationUuid": "", "authDeadStrikes": 1}})
		}},
		"an entry":             {hold: enter("invalid_grant"), held: true, rejected: true, entry: true},
		"an identity conflict": {hold: enter("identity-conflict"), held: true, entry: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := loginsStore(t, "")
			tc.hold(t, s)
			if got := readLogins(t, s)["2"].Default.Status == LoginSignInAgain; got != tc.rejected {
				t.Errorf("the row says sign in again = %v, want %v", got, tc.rejected)
			}
			if got := CountedForSwitch(s).Quarantined["2"]; got != tc.held {
				t.Errorf("switch by strategy leaves it out = %v, want %v", got, tc.held)
			}
			if got := newPolicyView(s, s.Clk.Now()).pool["2"]; got == tc.held {
				t.Errorf("in the default policy's pool = %v, want %v", got, !tc.held)
			}
			entries := CollectUsageEntries(s, BuildAccountsInfo(s), map[string]bool{})
			if got := entries["2"].Sentinel == jsonout.UsageReloginRequired; got != tc.rejected {
				t.Errorf("usage reads %q", entries["2"].Sentinel)
			}
			for _, a := range Snapshot(s, map[string]bool{}).Accounts {
				if a.Number == "2" && (a.Quarantine != nil) != tc.entry {
					t.Errorf("snapshot entry %+v, want one: %v", a.Quarantine, tc.entry)
				}
			}
		})
	}
}
