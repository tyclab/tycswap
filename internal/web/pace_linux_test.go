//go:build linux

package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/usage"
)

// at is testNow plus the given minutes, in epoch seconds.
func at(min float64) float64 { return float64(testNow.Unix()) + min*60 }

func samples(reset int64, pairs ...float64) []usage.QuotaSample {
	var out []usage.QuotaSample
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, usage.QuotaSample{At: at(pairs[i]), Pct: pairs[i+1], ResetsAt: reset})
	}
	return out
}

func resetAt(min float64) int64 { return int64(at(min)) }

func TestProjectRunsDryOnFixedReadings(t *testing.T) {
	// 40% at 10:00 and 50% at 10:30: 20 points an hour, 100% at 13:00.
	pts := samples(0, 0, 40, 30, 50)
	now := at(30)
	dry := testNow.Add(3 * time.Hour)
	cases := []struct {
		name  string
		reset int64
		want  string
	}{
		{"reset before the dry time", resetAt(120), "clears_reset"},
		{"reset at the dry time", resetAt(180), "runs_dry"},
		{"reset after the dry time", resetAt(240), "runs_dry"},
		{"no reset reported", 0, "missing_reset"},
	}
	for _, c := range cases {
		p := project(pts, c.reset, now)
		if p.Status != c.want {
			t.Fatalf("%s: status %q, want %q", c.name, p.Status, c.want)
		}
		if p.SlopePerHour == nil || *p.SlopePerHour != 20 {
			t.Fatalf("%s: slope %v, want 20", c.name, p.SlopePerHour)
		}
		if c.want == "runs_dry" && !p.RunsDryAt.Equal(dry) {
			t.Fatalf("%s: runs dry %v, want %v", c.name, p.RunsDryAt, dry)
		}
		if c.want != "runs_dry" && p.RunsDryAt != nil {
			t.Fatalf("%s: a dry time without running dry", c.name)
		}
	}
}

func TestProjectEdgeCases(t *testing.T) {
	reset := resetAt(600)
	cases := []struct {
		name  string
		pts   []usage.QuotaSample
		reset int64
		now   float64
		want  string
	}{
		{"no readings", nil, reset, at(0), "no_data"},
		{"under fifteen minutes", samples(reset, 0, 40, 14, 50), reset, at(14), "insufficient_span"},
		{"fifteen minutes exactly", samples(reset, 0, 40, 15, 50), reset, at(15), "runs_dry"},
		{"not rising", samples(reset, 0, 40, 30, 40), reset, at(30), "flat"},
		{"at the limit", samples(reset, 0, 90, 30, 100), reset, at(30), "exhausted"},
		{"older than an hour", samples(reset, 0, 40, 30, 50), reset, at(91), "stale"},
		{"reset passed", samples(reset, 0, 40, 30, 50), reset, at(601), "expired_reset"},
		// A drop starts a new run: 90 -> 10 -> 12 is 2 points in 20 minutes.
		{"a drop restarts the run", samples(reset, 0, 90, 10, 10, 30, 12), reset, at(30), "clears_reset"},
		// A gap longer than an hour starts a new run too.
		{"a long gap restarts the run", samples(reset, 0, 10, 70, 20, 80, 21), reset, at(80), "insufficient_span"},
	}
	for _, c := range cases {
		if got := project(c.pts, c.reset, c.now).Status; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	p := project(samples(reset, 0, 90, 10, 10, 30, 12), reset, at(30))
	if *p.SlopePerHour != 6 {
		t.Fatalf("slope after the drop %v, want 6", *p.SlopePerHour)
	}
	// Overdue: the projection passed while no newer reading came.
	p = project(samples(reset, 0, 40, 30, 90), reset, at(50))
	if p.Status != "runs_dry" || !p.Overdue {
		t.Fatalf("overdue projection %+v", p)
	}
}

func TestPaceWindowStatesAndTheLastFetch(t *testing.T) {
	now := at(30)
	reset := resetAt(600)
	sr := usage.QuotaSeries{Meter: "seven_day", DurationS: 604800, Cycle: reset, Samples: samples(reset, 0, 40, 15, 45)}
	read := []oauth.Meter{{Name: "seven_day", DurationS: 604800, Pct: 45, ResetsAt: time.Unix(reset, 0).UTC().Format(time.RFC3339)}}
	window := func(a QuotaAccount, now float64) paceWindow {
		t.Helper()
		a.Series = []usage.QuotaSeries{sr}
		w := paceAccountOf(a, now).Windows
		if len(w) != 1 {
			t.Fatalf("windows %+v", w)
		}
		return w[0]
	}
	// The last fetch read 45% again (history skips an unchanged reading):
	// 5 points in 30 minutes, not in 15.
	w := window(QuotaAccount{FetchedAt: now, Meters: read}, now)
	if len(w.Curve) != 3 || *w.Projection.SlopePerHour != 10 || w.Label != "weekly" {
		t.Fatalf("window with a later fetch: %+v", w)
	}
	// A fetch that did not report the window adds nothing.
	w = window(QuotaAccount{FetchedAt: now}, now)
	if len(w.Curve) != 2 || *w.Projection.SlopePerHour != 20 {
		t.Fatalf("fetch without the window: %+v", w)
	}
	// After the reset the old percentage is unknown, not 0 and not 45.
	w = window(QuotaAccount{}, at(601))
	if w.State != "expired_reset" || w.Pct != nil {
		t.Fatalf("expired window %+v", w)
	}
	raw, _ := json.Marshal(w)
	if !strings.Contains(string(raw), `"pct":null`) {
		t.Fatalf("expired pct must be null: %s", raw)
	}
	// Readings out of order, from the future or not a number are skipped.
	sr = usage.QuotaSeries{Meter: "five_hour", DurationS: 18000, Cycle: reset, Samples: []usage.QuotaSample{
		{At: at(0), Pct: 10, ResetsAt: reset}, {At: at(-5), Pct: 5, ResetsAt: reset},
		{At: at(20), Pct: -1, ResetsAt: reset}, {At: at(25), Pct: 20, ResetsAt: reset},
		{At: at(90), Pct: 30, ResetsAt: reset},
	}}
	w = window(QuotaAccount{}, now)
	if len(w.Curve) != 2 || *w.Pct != 20 || w.Label != "5-hour" {
		t.Fatalf("filtered window %+v", w)
	}
}

type countingPace struct {
	calls atomic.Int32
	q     map[string]QuotaProvider
}

func (c *countingPace) Quotas() map[string]QuotaProvider { c.calls.Add(1); return c.q }

func paceFixture() map[string]QuotaProvider {
	reset := resetAt(600)
	return map[string]QuotaProvider{
		"claude": {Present: true, Accounts: []QuotaAccount{
			{Slot: "10", Failing: true, Series: []usage.QuotaSeries{{Meter: "five_hour", DurationS: 18000, Samples: samples(reset, -30, 20, 0, 30)}}},
			{Slot: "2", Active: true, Series: []usage.QuotaSeries{
				{Meter: "seven_day", DurationS: 604800, Samples: samples(resetAt(-60), -9000, 60, -8000, 100)},
				{Meter: "seven_day", DurationS: 604800, Samples: samples(reset, -30, 40, 0, 50)},
				{Meter: "scoped:Fable", Scope: "Fable", DurationS: 604800, Samples: samples(reset, -30, 10, 0, 12)},
				{Meter: "scoped:<img src=x>", Scope: "<img src=x onerror=alert(1)>", DurationS: 604800, Samples: samples(reset, 0, 1)},
			}},
		}},
		"codex": {Present: true, Err: errors.New("open /home/someone/.codex/cache/usage.json: permission denied")},
	}
}

func TestPaceRouteServesQuotaHistoryOnly(t *testing.T) {
	src := &countingPace{q: paceFixture()}
	h := newHarness(t, func(h *harness, d *Deps) { d.Pace = src })
	resp := h.get("/api/spend/pace")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	body := string(readBody(t, resp))
	var got paceResponse
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if src.calls.Load() != 1 {
		t.Fatalf("Quotas called %d times, want 1", src.calls.Load())
	}
	facadesUntouched(t, h, false)
	cl := got.Providers["claude"]
	// A failing account keeps its last good readings and says it failed.
	if cl.State != "ok" || len(cl.Accounts) != 2 || cl.Accounts[0].Label != "#2" || !cl.Accounts[0].Active ||
		cl.Accounts[1].Label != "#10" || cl.Accounts[1].State != "error" || *cl.Accounts[1].Windows[0].Pct != 30 {
		t.Fatalf("claude accounts %+v", cl.Accounts)
	}
	names := []string{}
	for _, w := range cl.Accounts[0].Windows {
		names = append(names, w.Label)
		if w.Label == "Mythos weekly" {
			t.Fatal("a Mythos window without Mythos readings")
		}
	}
	if strings.Join(names, ",") != "(hidden) weekly,Fable weekly,weekly" {
		t.Fatalf("windows %v", names)
	}
	// The weekly meter shows its current cycle; history counts both.
	weekly := cl.Accounts[0].Windows[2]
	if *weekly.Pct != 50 || weekly.Projection.Status != "runs_dry" {
		t.Fatalf("weekly %+v", weekly)
	}
	hits := map[string][2]int{}
	for _, m := range cl.HistoricalLimits.Meters {
		hits[m.Label] = [2]int{m.Hits, m.Cycles}
	}
	if cl.HistoricalLimits.State != "observed" || hits["weekly"] != [2]int{1, 2} || hits["5-hour"] != [2]int{0, 1} {
		t.Fatalf("history %+v", cl.HistoricalLimits)
	}
	cx := got.Providers["codex"]
	if cx.State != "error" || cx.HistoricalLimits.State != "unavailable" || got.Providers["agy"].State != "unavailable" {
		t.Fatalf("providers %+v", got.Providers)
	}
	for _, leak := range []string{"someone", ".codex", "permission denied", "img"} {
		if strings.Contains(body, leak) {
			t.Fatalf("body carries %q: %s", leak, body)
		}
	}
}

func TestPaceRouteWithoutASource(t *testing.T) {
	h := newHarness(t)
	if resp := h.get("/api/spend/pace"); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
