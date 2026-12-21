//go:build linux

package switcher

import (
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/usage"
)

func TestDecisionPctAtZeroesRenewedWindows(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	fetched := float64(now.Add(-time.Minute).Unix())
	age := 60.0
	entry := usage.UsageEntry{
		FetchedAt: &fetched,
		AgeS:      &age,
		LastGood: map[string]any{
			"five_hour": map[string]any{"pct": 95.0, "resets_at": now.Add(-10 * time.Second).Format(time.RFC3339)},
			"seven_day": map[string]any{"pct": 18.0, "resets_at": now.Add(24 * time.Hour).Format(time.RFC3339)},
		},
	}
	got := DecisionPctAt(entry, now)
	if got == nil || *got != 18.0 {
		t.Fatalf("DecisionPctAt = %v, want 18", got)
	}
}
