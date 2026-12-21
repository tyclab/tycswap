//go:build linux

package web

import (
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/spend"
	"github.com/tyclab/tycswap/internal/usage"
)

// ex is a slice to the second, as the engine keeps the last two days.
func ex(ts time.Time, project string, out int64) spend.Slice {
	return spend.Slice{Slot: ts.Unix(), Exact: true, Model: "claude-opus-5-5", Project: project, Output: out}
}

// TestRollingRangesAreExact: at 10:02:00 the 24 hours are [yesterday
// 10:02:00, 10:02:00), the 24 before them end where they start, and the last
// hour starts at 09:02:00; a project's last activity is its own.
func TestRollingRangesAreExact(t *testing.T) {
	loc := berlin(t)
	asOf := time.Date(2026, 9, 19, 10, 2, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return asOf.Add(-d) }
	snap := spend.Snapshot{HasData: true, Sessions: []spend.Session{{Provider: spend.Claude, ID: "s", Last: asOf.Add(time.Minute).Unix(), Slices: []spend.Slice{
		ex(ago(48*time.Hour+time.Second), "a", 1),    // before both ranges
		ex(ago(48*time.Hour), "a", 2),                // first second of the range before
		ex(ago(24*time.Hour+time.Second), "a", 4),    // last second of the range before
		ex(ago(24*time.Hour), "a", 8),                // first second of the range
		ex(ago(21*time.Hour+3*time.Minute), "a", 16), // yesterday 10:05
		ex(ago(time.Hour+time.Second), "a", 32),      // 09:01:59, before the last hour
		ex(ago(time.Hour), "a", 64),                  // 09:02:00
		ex(ago(52*time.Minute), "a", 128),            // 09:10, project a's last
		ex(ago(12*time.Minute), "b", 256),            // 09:50, project b's last
		ex(asOf, "a", 512),                           // asOf itself: after the range
		ex(asOf.Add(time.Minute), "a", 1024),         // the future
	}}}}
	r := buildSpend(snap, "24h", asOf, loc)
	reconcile(t, r)
	if want := int64(8 + 16 + 32 + 64 + 128 + 256); r.KPIs.Total != want {
		t.Fatalf("24h total %d, want %d", r.KPIs.Total, want)
	}
	if r.KPIs.RangeDelta == nil || r.KPIs.RangeDelta.Previous != 2+4 {
		t.Fatalf("the 24 hours before: %+v", r.KPIs.RangeDelta)
	}
	last := map[string]activityRow{}
	for _, a := range r.RecentActivity {
		last[a.Label] = a
	}
	if last["a"].Tokens != 64+128 || !last["a"].LastAt.Equal(ago(52*time.Minute)) ||
		last["b"].Tokens != 256 || !last["b"].LastAt.Equal(ago(12*time.Minute)) {
		t.Fatalf("last hour %+v", r.RecentActivity)
	}
	if r7 := buildSpend(snap, "7d", asOf, loc); r7.KPIs.Total != 1+2+4+8+16+32+64+128+256 {
		t.Fatalf("7d ends at asOf: total %d", r7.KPIs.Total)
	}
}

// TestAllStartsAtTheFirstObservation: a rate-limit reading on a day without
// tokens is inside All, as it is inside 7d.
func TestAllStartsAtTheFirstObservation(t *testing.T) {
	loc := berlin(t)
	day := testNow.Add(-24 * time.Hour)
	snap := spend.Snapshot{HasData: true, Coverage: spend.Coverage{DateFrom: testNow.Add(-time.Hour)},
		Sessions:   []spend.Session{{Provider: spend.Codex, ID: "s", Slices: []spend.Slice{ex(testNow.Add(-time.Hour), "p", 3)}}},
		RateLimits: []spend.RateLimit{{At: day.Unix(), Primary: &spend.Window{UsedPct: 100, WindowMinutes: 300, ResetsAt: day.Unix() + 600}}}}
	for _, rng := range []string{"7d", "all"} {
		r := buildSpend(snap, rng, testNow, loc)
		if r.RateLimits.State != "observed" || len(r.RateLimits.Windows) != 1 || r.RateLimits.Windows[0].Hits != 1 {
			t.Fatalf("%s: rate limits %+v", rng, r.RateLimits)
		}
		if rng == "all" && (len(r.Daily) != 2 || r.Daily[0].Date != day.In(loc).Format(time.DateOnly)) {
			t.Fatalf("all starts on the first observed day: %+v", r.Daily)
		}
	}
}

// TestLimitIdentitiesStayApart: two Codex limits with the same window and
// reset are two cycles, never one.
func TestLimitIdentitiesStayApart(t *testing.T) {
	at := testNow.Add(-time.Hour).Unix()
	w := func(pct float64) *spend.Window {
		return &spend.Window{UsedPct: pct, WindowMinutes: 300, ResetsAt: testNow.Add(time.Hour).Unix()}
	}
	h := rateLimitHistory([]spend.RateLimit{{At: at, LimitID: "codex", Primary: w(100)}, {At: at, LimitID: "codex-spark", Primary: w(20)}},
		at-1, testNow.Unix())
	if len(h.Windows) != 2 || h.Windows[0].Cycles != 1 || h.Windows[1].Cycles != 1 || h.Windows[0].Hits+h.Windows[1].Hits != 1 {
		t.Fatalf("windows %+v", h.Windows)
	}
}

// TestHistoryWithoutAResetIsNoCycle: a reading without a reset time belongs
// to no reset cycle and is not counted as one, nor as a hit.
func TestHistoryWithoutAResetIsNoCycle(t *testing.T) {
	h := limitsOf([]QuotaAccount{{Series: []usage.QuotaSeries{{Meter: "five_hour", DurationS: 18000, Samples: samples(0, -10, 100)}}}}, at(0))
	if len(h.Meters) != 0 || h.State != "unavailable" {
		t.Fatalf("history %+v", h)
	}
}

// TestOmittedMeterGetsNoReadingAtTheFetch: the last fetch did not report
// Mythos, so Mythos keeps its two readings 10 minutes apart and no forecast.
func TestOmittedMeterGetsNoReadingAtTheFetch(t *testing.T) {
	reset := resetAt(600)
	a := QuotaAccount{Slot: "1", FetchedAt: at(0), Series: []usage.QuotaSeries{
		{Meter: "scoped:Mythos", Scope: "Mythos", DurationS: 604800, Cycle: reset, Samples: samples(reset, -20, 40, -10, 50)},
		{Meter: "scoped:Fable", Scope: "Fable", DurationS: 604800, Cycle: reset, Samples: samples(reset, -20, 10, 0, 11)},
	}}
	for _, w := range paceAccountOf(a, at(0)).Windows {
		if w.Label == "Mythos weekly" && (len(w.Curve) != 2 || w.Projection.Status != "insufficient_span") {
			t.Fatalf("Mythos %+v", w)
		}
	}
}

// TestLastGoodReadingIsTheFetchsOwn: a fetch whose history write failed adds
// what it read, not the older sample again; an account with a usage reading
// and no history sample shows that reading.
func TestLastGoodReadingIsTheFetchsOwn(t *testing.T) {
	reset := resetAt(600)
	ra := time.Unix(reset, 0).UTC().Format(time.RFC3339)
	a := QuotaAccount{Slot: "1", FetchedAt: at(0), Meters: []oauth.Meter{{Name: "seven_day", DurationS: 604800, Pct: 60, ResetsAt: ra}},
		Series: []usage.QuotaSeries{{Meter: "seven_day", DurationS: 604800, Cycle: reset, Samples: samples(reset, -20, 40, -10, 50)}}}
	w := paceAccountOf(a, at(0)).Windows
	if len(w) != 1 || len(w[0].Curve) != 3 || w[0].Curve[2].Pct != 60 || *w[0].Pct != 60 {
		t.Fatalf("windows %+v", w)
	}
	a.Series = nil
	acct := paceAccountOf(a, at(5))
	if acct.State != "ok" || len(acct.Windows) != 1 || *acct.Windows[0].Pct != 60 || acct.Windows[0].Projection.Status != "insufficient_span" {
		t.Fatalf("usage without history %+v", acct)
	}
}

// TestWindowsAreKeptApartByScopeAndLength: one meter name with two lengths is
// two windows.
func TestWindowsAreKeptApartByScopeAndLength(t *testing.T) {
	reset := resetAt(600)
	a := QuotaAccount{Slot: "1", Series: []usage.QuotaSeries{
		{Meter: "primary", DurationS: 18000, Cycle: reset, Samples: samples(reset, -20, 40)},
		{Meter: "primary", DurationS: 604800, Cycle: reset, Samples: samples(reset, -10, 10)},
	}}
	if w := paceAccountOf(a, at(0)).Windows; len(w) != 2 {
		t.Fatalf("windows %+v", w)
	}
}

// TestOutOfRangeAndFutureReadingsAreNeverUsed: 130% and a reading 20 seconds
// ahead are invalid; a series whose newest reading is invalid is not chosen
// for that reading, and an invalid 100% is no hit.
func TestOutOfRangeAndFutureReadingsAreNeverUsed(t *testing.T) {
	reset := resetAt(600)
	now := at(0)
	a := QuotaAccount{Slot: "1", Series: []usage.QuotaSeries{
		{Meter: "seven_day", DurationS: 604800, Cycle: reset, Samples: []usage.QuotaSample{
			{At: at(-20), Pct: 40, ResetsAt: reset}, {At: at(-5), Pct: 50, ResetsAt: reset}, {At: now - 1, Pct: 130, ResetsAt: reset}}},
		{Meter: "seven_day", DurationS: 604800, Cycle: reset + 3600, Samples: []usage.QuotaSample{{At: now + 20, Pct: 100, ResetsAt: reset + 3600}}},
	}}
	w := paceAccountOf(a, now).Windows
	if len(w) != 1 || *w[0].Pct != 50 || w[0].Projection.Status == "exhausted" || !w[0].ResetsAt.Equal(time.Unix(reset, 0)) {
		t.Fatalf("windows %+v", w)
	}
	if h := limitsOf([]QuotaAccount{a}, now); len(h.Meters) != 1 || h.Meters[0].Hits != 0 || h.Meters[0].Cycles != 1 {
		t.Fatalf("history %+v", h)
	}
}

// TestLabelsAreFilteredPositively: only short labels of letters, digits and
// a few marks pass; paths, opaque ids and anything else are hidden.
func TestLabelsAreFilteredPositively(t *testing.T) {
	for in, want := range map[string]string{
		"scoped:/home/fake/name": "(hidden)", "a/b": "(hidden)", "fake name/x": "(hidden)",
		"3f2b8c1e-9a7d-4c6b-8e5f-1a2b3c4d5e6f": "(hidden)", "Zk3xQ9mPa2Lr7Wn5Tb8Yc4Hd": "(hidden)",
		"x=1": "(hidden)", "$HOME": "(hidden)", "it's": "(hidden)",
		"claude-opus-5-5": "claude-opus-5-5", "gpt-6.1-codex": "gpt-6.1-codex", "scoped:Fable": "scoped:Fable",
		"my project (old)": "my project (old)", "(unknown)": "(unknown)", "claude-fable-5-1[1m]": "claude-fable-5-1[1m]",
		"Bäckerei": "Bäckerei", "spend_pace.v2+x": "spend_pace.v2+x",
	} {
		if got := cleanLabel(in, "fb"); got != want {
			t.Errorf("cleanLabel(%q) = %q, want %q", in, got, want)
		}
	}
	if got := cleanLabel(strings.Repeat("x", 65), "fb"); got != strings.Repeat("x", 63)+"…" {
		t.Errorf("a 65-character label: %q", got)
	}
}

// TestFailedReadsAreARetryableState: a count that could not read every
// transcript says so, and ?rescan=1 counts again at once.
func TestFailedReadsAreARetryableState(t *testing.T) {
	snap := spendFixture()
	src := &fakeSpend{snap: snap}
	h := spendHarness(t, src)
	if got, _ := decodeSpend(t, h.get("/api/spend")); got.State != "ok" {
		t.Fatalf("state %q", got.State)
	}
	for name, mutate := range map[string]func(*spend.Coverage){
		"failed file": func(c *spend.Coverage) { c.SkippedFiles = 1 },
		"partial":     func(c *spend.Coverage) { c.Partial = 1 },
		"root": func(c *spend.Coverage) {
			c.LogicalRoots = []spend.RootStatus{{Name: "claude", Present: true, Unreadable: true}}
		},
	} {
		src.snap = spendFixture()
		mutate(&src.snap.Coverage)
		if got, _ := decodeSpend(t, h.get("/api/spend")); got.State != "incomplete" {
			t.Fatalf("%s: state %q", name, got.State)
		}
	}
	if src.rescans.Load() != 0 {
		t.Fatal("a plain read rescanned")
	}
	if resp := h.get("/api/spend?rescan=1"); resp.StatusCode != 200 || src.rescans.Load() != 1 {
		t.Fatalf("rescan: %d, %d rescans", resp.StatusCode, src.rescans.Load())
	}
	if got, _ := decodeSpend(t, h.get("/api/spend")); got.State != "incomplete" {
		t.Fatal("state lost")
	}
	src.snap = spend.Snapshot{}
	if got, _ := decodeSpend(t, h.get("/api/spend")); got.State != "counting" {
		t.Fatalf("cold state %q", got.State)
	}
}

// TestResponsesCarryTheServersZone: the page shows times on the server's
// clock, with its offsets across a clock change.
func TestResponsesCarryTheServersZone(t *testing.T) {
	loc := berlin(t)
	asOf := time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC)
	r := buildSpend(spend.Snapshot{HasData: true}, "7d", asOf, loc)
	change := time.Date(2026, 10, 25, 1, 0, 0, 0, time.UTC).Unix()
	if len(r.Zone) != 2 || r.Zone[0].Offset != 7200 || r.Zone[1] != (zoneSpan{change, 3600}) {
		t.Fatalf("zone %+v", r.Zone)
	}
	p := buildPace(nil, asOf, loc)
	if n := len(p.Zone); n < 2 || p.Zone[n-1].Offset != 3600 || p.Zone[0].From != asOf.AddDate(0, 0, -31).Unix() {
		t.Fatalf("pace zone %+v", p.Zone)
	}
}
