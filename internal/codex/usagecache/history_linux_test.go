//go:build linux

package usagecache

import (
	"context"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/codex/api"
	"github.com/tyclab/tycswap/internal/codex/store"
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

// A poll that was in flight when its account was removed never starts a live
// history, even for an account that had none yet.
func TestPollInFlightAtRemovalStartsNoHistory(t *testing.T) {
	f := newCacheFixture(t)
	slot := f.slots[0]
	f.cache.client = &api.FakeClient{UsageFn: func(context.Context, string, string) api.UsageFetch {
		f.cache.RetireHistory(slot)
		f.clk.Advance(10 * time.Second)
		return api.UsageFetch{Usage: usageDict(), Meters: []oauth.Meter{{Name: "primary", DurationS: 18000, Pct: 41}}}
	}}
	f.refresh([]store.Slot{slot})
	if got := f.cache.usage.QuotaHistory(IdentityFor(slot)); got != nil {
		t.Fatalf("the removed account's in-flight poll started a live history: %+v", got)
	}
}

// An account removed and added again at once is judged by when each poll
// started, not by a time window: the poll from before the removal is
// dropped, the first poll after the re-add is kept.
func TestReaddedAccountKeepsItsFirstPollAndDropsTheOldOne(t *testing.T) {
	f := newCacheFixture(t)
	slot := f.slots[0]
	second := New(f.open(), &api.FakeClient{UsageFn: func(context.Context, string, string) api.UsageFetch {
		return api.UsageFetch{Usage: usageDict(), Meters: []oauth.Meter{{Name: "primary", DurationS: 18000, Pct: 7}}}
	}}, f.clk)
	f.cache.client = &api.FakeClient{UsageFn: func(context.Context, string, string) api.UsageFetch {
		second.RetireHistory(slot)
		f.clk.Advance(11 * time.Second) // past the claim, as a re-add's first poll would be
		second.Refresh(context.Background(), []store.Slot{slot}, f.payloadFor, 100, "")
		return api.UsageFetch{Usage: usageDict(), Meters: []oauth.Meter{{Name: "primary", DurationS: 18000, Pct: 99}}}
	}}
	f.refresh([]store.Slot{slot})
	series := f.cache.usage.QuotaHistory(IdentityFor(slot))
	var got []float64
	for _, s := range series {
		for _, x := range s.Samples {
			got = append(got, x.Pct)
		}
	}
	if len(got) != 1 || got[0] != 7 {
		t.Fatalf("history after remove and re-add = %v, want only the re-added account's 7", got)
	}
}
