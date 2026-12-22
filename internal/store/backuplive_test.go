//go:build linux

package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/trayview"
	"github.com/tyclab/tycswap/internal/usage"
)

// endingCreds is a login whose sign-in ends at end; none for the zero time.
func endingCreds(name string, end time.Time) string {
	ends := ""
	if !end.IsZero() {
		ends = fmt.Sprintf(`,"refreshTokenExpiresAt":%d`, end.UnixMilli())
	}
	return `{"claudeAiOauth":{"accessToken":"at-` + name + `","refreshToken":"rt-` + name + `","expiresAt":4102444800000` + ends + `}}`
}

func TestBackUpLiveLoginKeepsALaterSignIn(t *testing.T) {
	const email = "user1@example.com"
	end := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		stored, live time.Time
		kept         bool
	}{
		"stored signed in later":                   {end.AddDate(0, 0, 20), end, true},
		"live signed in later":                     {end, end.AddDate(0, 0, 20), false},
		"one sign-in, dates seconds apart":         {end.Add(3 * time.Second), end, false},
		"the live login does not name its end":     {end, time.Time{}, false},
		"the stored login does not name its end":   {time.Time{}, end, false},
		"neither names its end":                    {time.Time{}, time.Time{}, false},
		"stored signed in shortly after the other": {end.Add(2 * time.Minute), end, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := twoSlotStore(t)
			stored, live := endingCreds("stored", tc.stored), endingCreds("live", tc.live)
			if err := s.WriteAccountCredentials("1", email, stored); err != nil {
				t.Fatal(err)
			}
			took, err := s.BackUpLiveLogin("1", email, withMCP(live))
			if err != nil || took == tc.kept {
				t.Fatalf("stored the live login: %v, %v", took, err)
			}
			want := live
			if tc.kept {
				want = stored
			}
			if got, _ := s.ReadAccountCredentials("1", email); !oauth.SameAccountBlock(got, want) {
				t.Errorf("stored login %s, want %s", got, want)
			}
			if got := s.stashed(live); got != tc.kept {
				t.Errorf("the login in use is stashed: %v, want %v", got, tc.kept)
			}
		})
	}
}

// quarantineLogin records num's login as the engine does.
func quarantineLogin(t *testing.T, s *Store, num, email, reason, login string) {
	t.Helper()
	if err := autoswitch.Quarantine(s.StatePath(), s.Clk, num, email, reason, login, func(autoswitch.Event) {}); err != nil {
		t.Fatal(err)
	}
}

// A stored login of a later sign-in that the server rejected gives way.
func TestBackUpLiveLoginReplacesARejectedLaterSignIn(t *testing.T) {
	const email = "user1@example.com"
	end := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	stored, live := endingCreds("stored", end.AddDate(0, 0, 1)), endingCreds("live", end)
	for name, tc := range map[string]struct {
		reason, login string
		replaced      bool
	}{
		"rejected":                  {oauth.ErrInvalidGrant, stored, true},
		"another login rejected":    {oauth.ErrInvalidGrant, live, false},
		"held for another conflict": {"identity-conflict", stored, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := twoSlotStore(t)
			if err := s.WriteAccountCredentials("1", email, stored); err != nil {
				t.Fatal(err)
			}
			quarantineLogin(t, s, "1", email, tc.reason, tc.login)
			if took, err := s.BackUpLiveLogin("1", email, live); err != nil || took != tc.replaced {
				t.Fatalf("stored the live login: %v, %v, want %v", took, err, tc.replaced)
			}
			want := stored
			if tc.replaced {
				want = live
			}
			if got, _ := s.ReadAccountCredentials("1", email); !oauth.SameAccountBlock(got, want) {
				t.Errorf("stored login %s, want %s", got, want)
			}
		})
	}
}

// A login stored over a rejected one ends the strike that one drew; the same
// login, a kept one and the Fable store's leave it.
func TestBackUpLiveLoginClearsTheStrikeOfTheLoginItReplaces(t *testing.T) {
	end := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	old := endingCreds("old", end)
	for name, tc := range map[string]struct {
		live   string
		fable  bool
		struck bool
	}{
		"another login":               {live: endingCreds("new", end.AddDate(0, 0, 20))},
		"the stored login":            {live: old, struck: true},
		"a login of a former sign-in": {live: endingCreds("former", end.AddDate(0, 0, -20)), struck: true},
		"another Fable login":         {live: endingCreds("new", end.AddDate(0, 0, 20)), fable: true, struck: true},
	} {
		t.Run(name, func(t *testing.T) {
			s := fableFixture(t)
			scope := s
			if tc.fable {
				scope = s.ForFable()
			}
			if err := scope.WriteAccountCredentials("2", fableEmails["2"], old); err != nil {
				t.Fatal(err)
			}
			strike(t, s, "2", fableEmails["2"], "org-2")
			if _, err := scope.BackUpLiveLogin("2", fableEmails["2"], tc.live); err != nil {
				t.Fatal(err)
			}
			data, _ := s.ReadSequence()
			if got := s.LoginHealth(data, trayview.LineageDefault)["2"].Strike; got != tc.struck {
				t.Errorf("struck %v, want %v", got, tc.struck)
			}
		})
	}
}

// A login stored over one that only failed for now keeps the backoff.
func TestBackUpLiveLoginKeepsABackoff(t *testing.T) {
	s := fableFixture(t)
	ids := map[string]usage.Identity{"2": {Email: fableEmails["2"], OrgUUID: "org-2"}}
	if err := s.Usage.Record(map[string]usage.FetchRecord{"2": {Error: "http-429"}}, ids); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BackUpLiveLogin("2", fableEmails["2"], endingCreds("new", time.Time{})); err != nil {
		t.Fatal(err)
	}
	if e := s.Usage.Entries(ids)["2"]; e.BackoffUntil == nil || e.LastError != "http-429" {
		t.Errorf("the backoff is gone: %+v", e)
	}
}

// A login that stays in use beside a stored one of a later sign-in has one
// stash entry, its latest rotation; another sign-in has its own.
func TestTheStashFollowsALoginThatStaysInUse(t *testing.T) {
	const email = "user1@example.com"
	end := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	s := twoSlotStore(t)
	if err := s.WriteAccountCredentials("1", email, endingCreds("stored", end.AddDate(0, 0, 20))); err != nil {
		t.Fatal(err)
	}
	first, rotated, other := endingCreds("first", end), endingCreds("rotated", end.Add(3*time.Second)), endingCreds("other", end.AddDate(0, 0, 1))
	for _, step := range []struct {
		live    string
		stashed []string
	}{{first, []string{first}}, {first, []string{first}}, {rotated, []string{rotated}}, {other, []string{rotated, other}}} {
		if took, err := s.BackUpLiveLogin("1", email, step.live); err != nil || took {
			t.Fatalf("stored the live login: %v, %v", took, err)
		}
		rows, err := s.Creds.ListUnclaimed()
		if err != nil || len(rows) != len(step.stashed) {
			t.Fatalf("stash %v, %v, want %d entries", rows, err, len(step.stashed))
		}
		for _, login := range step.stashed {
			if !s.stashed(login) {
				t.Errorf("%s is not stashed", login)
			}
		}
	}
	files, _ := filepath.Glob(filepath.Join(s.CredentialsDir, ".unclaimed-*.enc"))
	if len(files) != 2 {
		t.Fatalf("stash files %v, want 2", files)
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	if s.stashed(other) {
		t.Error("an entry without its file counts as a stashed login")
	}
}

// The live Fable login of an account whose Fable login was renewed since.
func TestLiveFableUpkeepKeepsARenewedLogin(t *testing.T) {
	end := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	live, renewed := endingCreds("old", end), endingCreds("new", end.AddDate(0, 0, 20))
	fixture := func(t *testing.T) *Store {
		s := fableFixture(t)
		putFableLogin(t, s, "2", renewed)
		putFableLive(t, s, live)
		writeFableChain(t, s, live, "2", fableTwo)
		return s
	}
	kept := func(t *testing.T, s *Store) {
		t.Helper()
		if got, _ := mustFable(t, s).ReadAccountCredentials("2", fableEmails["2"]); got != renewed {
			t.Errorf("Fable login %s, want the renewed one", got)
		}
	}
	t.Run("harvest", func(t *testing.T) {
		s := fixture(t)
		data, _ := s.ReadSequence()
		locks := 0
		counted := func(fn func() error) error { locks++; return fn() }
		for range 2 {
			if s.ForFable().HarvestRotatedLogin(data, LiveSlot{Slot: "2", Source: SourceChain}, live, nil, counted, HarvestWords{}) {
				t.Error("harvested the login of the earlier sign-in")
			}
		}
		if !s.ForFable().stashed(live) || locks != 1 {
			t.Errorf("the login in use is stashed: %v, under the locks %d times, want once", s.ForFable().stashed(live), locks)
		}
		kept(t, s)
	})
	t.Run("harvest, the stored one rejected since", func(t *testing.T) {
		s := fixture(t)
		f := s.ForFable()
		if _, err := f.BackUpLiveLogin("2", fableEmails["2"], live); err != nil || !f.stashed(live) {
			t.Fatalf("the login in use is not stashed: %v", err)
		}
		quarantineLogin(t, f, "2", fableEmails["2"], oauth.ErrInvalidGrant, renewed)
		data, _ := s.ReadSequence()
		if !f.HarvestRotatedLogin(data, LiveSlot{Slot: "2", Source: SourceChain}, live, nil, f.WithFableLocks, HarvestWords{}) {
			t.Error("the rejected login was kept")
		}
		if got, _ := f.ReadAccountCredentials("2", fableEmails["2"]); !oauth.SameAccountBlock(got, live) {
			t.Errorf("Fable login %s, want the one in use", got)
		}
	})
	t.Run("harvest, renewed while it waits for the locks", func(t *testing.T) {
		s := fixture(t)
		putFableLogin(t, s, "2", endingCreds("older", end))
		data, _ := s.ReadSequence()
		renewing := func(fn func() error) error {
			putFableLogin(t, s, "2", renewed)
			return fn()
		}
		if s.ForFable().HarvestRotatedLogin(data, LiveSlot{Slot: "2", Source: SourceChain}, live, nil, renewing, HarvestWords{}) {
			t.Error("harvested the login of the earlier sign-in")
		}
		kept(t, s)
	})
	t.Run("refresh", func(t *testing.T) {
		s := fixture(t)
		successor := endingCreds("old-2", end)
		c := &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
			return oauth.RefreshOutcome{Credentials: successor}
		}}
		if out := s.RefreshFableLiveGuarded(context.Background(), c, "2", fableEmails["2"], live); out.Credentials != successor {
			t.Fatalf("outcome %+v", out)
		}
		data, _ := s.ReadSequence()
		if owner := s.ForFable().ResolveOwnerSlot(data); owner.Slot != "2" || owner.Source != SourceChain {
			t.Errorf("owner of the refreshed login: %+v, want account 2 by the chain record", owner)
		}
		kept(t, s)
	})
}
