//go:build linux

package reporting

import (
	"testing"

	"github.com/tyclab/tycswap/internal/oauth"
)

// Every fetch path, the default login's and an alternative login's, ends in
// recordFromOutcome, so each commits the meters its fetch read.
func TestRecordFromOutcomeCarriesTheMeters(t *testing.T) {
	ms := []oauth.Meter{{Name: "five_hour", Pct: 12}}
	rec := recordFromOutcome(oauth.UsageOutcome{Usage: map[string]any{"five_hour": map[string]any{"pct": 12}}, Meters: ms})
	if len(rec.Meters) != 1 || rec.Meters[0] != ms[0] {
		t.Fatalf("record meters = %+v", rec.Meters)
	}
}
