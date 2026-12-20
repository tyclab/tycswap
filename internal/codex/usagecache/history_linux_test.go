//go:build linux

package usagecache

import (
	"testing"

	"github.com/tyclab/tycswap/internal/codex/api"
	"github.com/tyclab/tycswap/internal/oauth"
)

// A committed Codex fetch samples its windows with their declared seconds;
// a removed account's later reading is dropped.
func TestRefreshSamplesTheReportedWindows(t *testing.T) {
	f := newCacheFixture(t)
	f.uc.set(api.UsageFetch{Usage: usageDict(), Meters: []oauth.Meter{{Name: "primary", DurationS: 604800, Pct: 10}}})
	f.refresh(f.slots[:1])
	series := f.cache.usage.QuotaHistory(IdentityFor(f.slots[0]))
	if len(series) != 1 || series[0].Meter != "primary" || series[0].DurationS != 604800 || len(series[0].Samples) != 1 {
		t.Fatalf("history = %+v", series)
	}
	f.cache.RetireHistory(f.slots[0])
	if got := f.cache.usage.QuotaHistory(IdentityFor(f.slots[0])); got != nil {
		t.Fatalf("a retired account still has a live history: %+v", got)
	}
}
