//go:build linux

package lifecycle

import (
	"testing"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/usage"
)

// Removing an account ends its quota history: the same identity added again
// later starts a new one.
func TestRemoveRetiresTheAccountsQuotaHistory(t *testing.T) {
	s := newStore(t)
	seed(t, s, ip(1), switchable("1", "a@example.com"), switchable("2", "b@example.com"))
	id := usage.Identity{Email: "b@example.com"}
	rec := usage.FetchRecord{Usage: map[string]any{"five_hour": map[string]any{"pct": 5.0}},
		Meters: []oauth.Meter{{Name: "five_hour", DurationS: 18000, Pct: 5}}}
	ids := map[string]usage.Identity{"2": id}
	_, claim, err := s.Usage.ReserveClaim([]string{"2"}, ids, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Usage.RecordClaim(claim, map[string]usage.FetchRecord{"2": rec}, ids); err != nil {
		t.Fatal(err)
	}
	if len(s.Usage.QuotaHistory(id)) != 1 {
		t.Fatal("fixture: no history recorded")
	}
	if err := RemoveAccount(s, "2", true); err != nil {
		t.Fatal(err)
	}
	if got := s.Usage.QuotaHistory(id); got != nil {
		t.Fatalf("removed account still has a live history: %+v", got)
	}
}
