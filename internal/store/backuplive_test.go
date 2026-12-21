//go:build linux

package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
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
		})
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
		locked := func(func() error) error { t.Error("took the live locks"); return nil }
		if s.ForFable().HarvestRotatedLogin(data, LiveSlot{Slot: "2", Source: SourceChain}, live, nil, locked, HarvestWords{}) {
			t.Error("harvested the login of the earlier sign-in")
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
		kept(t, s)
	})
}
