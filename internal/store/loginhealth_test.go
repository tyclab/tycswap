//go:build linux

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/trayview"
	"github.com/tyclab/tycswap/internal/usage"
)

const wipedLogin = `{"claudeAiOauth":{"accessToken":"","refreshToken":"","expiresAt":4102444800000}}`

// strike records a rejected usage fetch with num's default login.
func strike(t *testing.T, s *Store, num, email, org string) {
	t.Helper()
	if err := s.Usage.Record(map[string]usage.FetchRecord{num: {Error: oauth.ErrInvalidGrant}},
		map[string]usage.Identity{num: {Email: email, OrgUUID: org}}); err != nil {
		t.Fatal(err)
	}
}

func putMythosLogin(t *testing.T, s *Store, num, body string) {
	t.Helper()
	dir := MythosLoginDir(s.BackupDir(), fableEmails[num], "org-"+num)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ccfile.CredentialsFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func enter(t *testing.T, scope *Store, num, reason, login string) {
	t.Helper()
	quarantineLogin(t, scope, num, fableEmails[num], reason, login)
}

// The one answer, a row per scenario that says what counts as a rejected
// login. Account 1 is the default login's, account 2 the Fable store's.
// endingAt is a login whose sign-in ends at ends.
func endingAt(name string, ends time.Time) string {
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"at-%s","refreshToken":"rt-%s","expiresAt":4102444800000,"refreshTokenExpiresAt":%d}}`, name, name, ends.UnixMilli())
}

func TestLoginHealth(t *testing.T) {
	type want struct{ rejected, needsSignIn, held, ended bool }
	var (
		none     = want{}
		rejected = want{rejected: true, needsSignIn: true, held: true}
		conflict = want{held: true}
		wiped    = want{needsSignIn: true}
		ended    = want{ended: true}
		stored   = func(num string) string { return fableCreds("at-d"+num, "rt-d"+num) }
	)
	const conflictReason = "identity-conflict"
	// ending gives account 3 a login of each kind whose sign-in ends in from now.
	ending := func(in time.Duration) func(t *testing.T, s *Store) {
		return func(t *testing.T, s *Store) {
			creds := func(kind string) string { return endingAt(kind, s.Clk.Now().Add(in)) }
			if err := s.WriteAccountCredentials("3", fableEmails["3"], creds("d3")); err != nil {
				t.Fatal(err)
			}
			putFableLogin(t, s, "3", creds("f3"))
			putMythosLogin(t, s, "3", creds("m3"))
		}
	}
	for _, tc := range []struct {
		name          string
		set           func(t *testing.T, s *Store)
		num           string
		def, fab, myt want
	}{
		{name: "nothing against it", num: "3"},
		{name: "a strike without an entry", num: "3", def: rejected,
			set: func(t *testing.T, s *Store) { strike(t, s, "3", "three@example.com", "org-3") }},
		{name: "a strike of the row's former account", num: "3",
			set: func(t *testing.T, s *Store) { strike(t, s, "3", "former@example.com", "org-3") }},
		{name: "an entry without a strike", num: "3", def: rejected,
			set: func(t *testing.T, s *Store) { enter(t, s, "3", oauth.ErrInvalidGrant, stored("3")) }},
		{name: "an entry that names no login", num: "3", def: rejected,
			set: func(t *testing.T, s *Store) { enter(t, s, "3", oauth.ErrInvalidGrant, "") }},
		{name: "an entry about the login in use", num: "1", def: rejected,
			set: func(t *testing.T, s *Store) {
				enter(t, s, "1", oauth.ErrInvalidGrant, stored("1"))
				if err := s.WriteAccountCredentials("1", fableEmails["1"], fableCreds("at-new", "rt-new")); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "an entry about a login replaced since", num: "3",
			set: func(t *testing.T, s *Store) {
				enter(t, s, "3", oauth.ErrInvalidGrant, fableCreds("at-old", "rt-old"))
			}},
		{name: "an entry of another account that had the number", num: "3",
			set: func(t *testing.T, s *Store) {
				quarantineLogin(t, s, "3", "former@example.com", oauth.ErrInvalidGrant, stored("3"))
			}},
		{name: "a Fable entry", num: "3", fab: rejected,
			set: func(t *testing.T, s *Store) {
				enter(t, s.ForFable(), "3", oauth.ErrInvalidGrant, fableCreds("at-f3", "rt-f3"))
			}},
		{name: "a Fable entry about a login replaced since", num: "3",
			set: func(t *testing.T, s *Store) { enter(t, s.ForFable(), "3", oauth.ErrInvalidGrant, stored("3")) }},
		{name: "an identity conflict", num: "3", def: conflict,
			set: func(t *testing.T, s *Store) { enter(t, s, "3", conflictReason, stored("3")) }},
		{name: "an identity conflict of a login replaced since", num: "3",
			set: func(t *testing.T, s *Store) { enter(t, s, "3", conflictReason, fableCreds("at-old", "rt-old")) }},
		{name: "an identity conflict and a strike", num: "3", def: rejected,
			set: func(t *testing.T, s *Store) {
				enter(t, s, "3", conflictReason, stored("3"))
				strike(t, s, "3", "three@example.com", "org-3")
			}},
		{name: "a wiped default store", num: "1", def: wiped,
			set: func(t *testing.T, s *Store) { writeLiveCreds(t, s, wipedLogin) }},
		{name: "a wiped Fable store", num: "2", fab: wiped,
			set: func(t *testing.T, s *Store) {
				writeFableChain(t, s, fableCreds("at-f2", "rt-f2"), "2", oauth.Identity{UUID: "u-2", Email: "two@example.com", OrgUUID: "org-2"})
				putFableLive(t, s, wipedLogin)
			}},
		{name: "an empty Fable store", num: "2",
			set: func(t *testing.T, s *Store) {
				writeFableChain(t, s, fableCreds("at-f2", "rt-f2"), "2", oauth.Identity{UUID: "u-2", Email: "two@example.com", OrgUUID: "org-2"})
				putFableLive(t, s, `{`+storeMCP+`}`)
			}},
		{name: "a wiped store on an API-key account", num: "1",
			set: func(t *testing.T, s *Store) {
				writeSequenceRaw(t, s, `{"activeAccountNumber":1,"sequence":[1],"accounts":{"1":{"email":"one@example.com","organizationUuid":"org-1","kind":"api_key"}}}`)
				writeLiveCreds(t, s, wipedLogin)
			}},
		{name: "a Mythos login without an access token", num: "3", myt: rejected,
			set: func(t *testing.T, s *Store) { putMythosLogin(t, s, "3", wipedLogin) }},
		{name: "a Mythos login with one", num: "3",
			set: func(t *testing.T, s *Store) { putMythosLogin(t, s, "3", fableCreds("at-m3", "rt-m3")) }},
		{name: "sign-ins that ended", num: "3", def: ended, fab: ended, myt: ended, set: ending(-time.Millisecond)},
		{name: "sign-ins that end now", num: "3", def: ended, fab: ended, myt: ended, set: ending(0)},
		{name: "sign-ins that end later", num: "3", set: ending(time.Millisecond)},
		{name: "a saved login that ended, one in use that ends later", num: "1", def: ended,
			set: func(t *testing.T, s *Store) {
				if err := s.WriteAccountCredentials("1", fableEmails["1"], endingAt("d1", s.Clk.Now())); err != nil {
					t.Fatal(err)
				}
				writeLiveCreds(t, s, endingAt("d1", s.Clk.Now().Add(time.Hour)))
			}},
		{name: "a saved login that ends later, one in use that ended", num: "1",
			set: func(t *testing.T, s *Store) {
				if err := s.WriteAccountCredentials("1", fableEmails["1"], endingAt("d1", s.Clk.Now().Add(time.Hour))); err != nil {
					t.Fatal(err)
				}
				writeLiveCreds(t, s, endingAt("d1", s.Clk.Now()))
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fableFixture(t)
			for _, num := range []string{"2", "3"} {
				putFableLogin(t, s, num, fableCreds("at-f"+num, "rt-f"+num))
			}
			if tc.set != nil {
				tc.set(t, s)
			}
			data, err := s.ReadSequence()
			if err != nil {
				t.Fatal(err)
			}
			for lineage, want := range map[string]want{trayview.LineageDefault: tc.def, trayview.LineageFable: tc.fab, trayview.LineageMythos: tc.myt} {
				for _, scope := range []*Store{s, s.ForFable()} {
					got := scope.LoginHealth(data, lineage)
					h := got[tc.num]
					if h.Rejected() != want.rejected || h.NeedsSignIn() != want.needsSignIn || h.Held() != want.held ||
						h.Ended != want.ended || h.NoSwitch() != (want.rejected || want.ended) || h.NoTarget() != (want.held || want.ended) {
						t.Errorf("%s login from the Fable scope %v: %+v, want %+v", lineage, scope.IsFable(), h, want)
					}
					if want == none && len(got) != 0 {
						t.Errorf("%s logins %+v, want nothing against any", lineage, got)
					}
				}
			}
		})
	}
}

// A Fable store whose login file holds no tokens is not usable, an empty one
// is off.
func TestAWipedFableStoreIsNotUsable(t *testing.T) {
	s := fableFixture(t)
	putFableLogin(t, s, "2", fableCreds("at-f2", "rt-f2"))
	writeFableChain(t, s, fableCreds("at-f2", "rt-f2"), "2", oauth.Identity{UUID: "u-2", Email: "two@example.com", OrgUUID: "org-2"})
	putFableLive(t, s, wipedLogin)
	if st := s.FableStore(); !st.On || st.Usable || st.Reason != "Account-2's Fable login: sign in again" {
		t.Errorf("wiped store: %+v", st)
	}
	if err := s.ForgetFableLive(); err != nil {
		t.Fatal(err)
	}
	if st := s.FableStore(); st.Usable || st.Reason != "its login holds no tokens: sign in again" {
		t.Errorf("wiped store of an unknown account: %+v", st)
	}
}

// Reading the health of the logins writes nothing.
func TestLoginHealthWritesNothing(t *testing.T) {
	s := fableFixture(t)
	putFableLogin(t, s, "2", fableCreds("at-f2", "rt-f2"))
	enter(t, s, "3", oauth.ErrInvalidGrant, fableCreds("at-old", "rt-old"))
	before := snapshot(t, s.BackupDir())
	data, _ := s.ReadSequence()
	for _, lineage := range []string{trayview.LineageDefault, trayview.LineageFable, trayview.LineageMythos} {
		s.LoginHealth(data, lineage)
	}
	if !sameSnapshot(before, snapshot(t, s.BackupDir())) {
		t.Error("the read changed the store")
	}
	if _, held := autoswitch.ReadQuarantineEntries(s.StatePath())["3"]; !held {
		t.Error("the entry of the replaced login is gone")
	}
}
