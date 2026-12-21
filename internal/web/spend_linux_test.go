//go:build linux

package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/spend"
)

type fakeSpend struct {
	calls, rescans atomic.Int32
	snap           spend.Snapshot
}

func (f *fakeSpend) Snapshot() spend.Snapshot { f.calls.Add(1); return f.snap }

func (f *fakeSpend) Rescan() spend.Snapshot { f.rescans.Add(1); return f.snap }

func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("no zone data: %v", err)
	}
	return loc
}

// sl is a slice at a UTC instant, rounded down to its quarter hour.
func sl(ts time.Time, model, project string, in, cw, cr, out int64) spend.Slice {
	return spend.Slice{Slot: slotStart(ts.Unix()), Model: model, Project: project, Input: in, CacheWrite: cw, CacheRead: cr, Output: out}
}

// spendFixture: testNow is Saturday 2026-09-19 10:00 UTC, 12:00 in Berlin.
func spendFixture() spend.Snapshot {
	now := testNow
	h := func(hours float64) time.Time { return now.Add(time.Duration(hours * float64(time.Hour))) }
	return spend.Snapshot{
		HasData: true,
		Sessions: []spend.Session{
			{Provider: spend.Claude, ID: "sess-canary-parent", First: h(-30).Unix(), Last: h(-0.2).Unix(), Slices: []spend.Slice{
				sl(h(-30), "claude-opus-5-5", "tycswap", 100, 200, 3000, 50),
				sl(h(-0.5), "claude-opus-5-5", "tycswap", 10, 20, 300, 5),
			}},
			{Provider: spend.Claude, ID: "sess-canary-child", Parent: "sess-canary-parent", Subagent: true, Last: h(-1).Unix(), Slices: []spend.Slice{
				sl(h(-2), "claude-fable-5-1", "tycswap", 1000, 2000, 30000, 500),
			}},
			{Provider: spend.Claude, ID: "sess-mythos", Last: h(-3).Unix(), Slices: []spend.Slice{
				sl(h(-3), "claude-mythos-1", "flakelab", 7, 0, 0, 3),
				sl(h(-3), spend.ModelRedacted, "flakelab", 4, 0, 0, 1),
				sl(h(-3), spend.ModelUnknown, "<script>alert(1)</script>", 2, 0, 0, 1),
			}},
			{Provider: spend.Codex, ID: "sess-codex", AutoReview: true, CacheWriteUnreported: true, Last: h(-0.1).Unix(), Slices: []spend.Slice{
				sl(h(-0.25), "gpt-6.1", "alice@example.com", 400, 0, 600, 40),
				sl(h(-0.25), "claude-mythos-1", "/home/alice/private", 30, 0, 0, 3),
			}},
			{Provider: spend.Agy, ID: "sess-agy", Last: h(-50).Unix(), Slices: []spend.Slice{
				sl(h(-50), spend.ModelCompaction, "12-alice_example.com", 60, 0, 0, 6),
				sl(h(-50), "gemini-4-pro", "~", 6, 0, 0, 2),
			}},
			// Before the 7-day range: counted only in the range before it.
			{Provider: spend.Claude, ID: "sess-old", Last: h(-24 * 9).Unix(), Slices: []spend.Slice{
				sl(h(-24*9), "claude-opus-5-5", "tycswap", 1000, 0, 0, 0),
			}},
		},
		RateLimits: []spend.RateLimit{
			{At: h(-5).Unix(), Primary: &spend.Window{UsedPct: 40, WindowMinutes: 300, ResetsAt: h(-1).Unix()}, Secondary: &spend.Window{UsedPct: 70, WindowMinutes: 10080, ResetsAt: h(48).Unix()}},
			{At: h(-2).Unix(), Primary: &spend.Window{UsedPct: 100, WindowMinutes: 300, ResetsAt: h(-1).Unix() + 30}},
			{At: h(-0.5).Unix(), Primary: &spend.Window{UsedPct: 5, WindowMinutes: 300, ResetsAt: h(4).Unix()}},
		},
		Coverage: spend.Coverage{
			LogicalRoots: []spend.RootStatus{{Name: "claude", Present: true, Files: 3}, {Name: "archive", Archive: true}},
			DateFrom:     h(-24 * 9), DateTo: h(-0.1), LastScanAt: h(-0.05), AgeSeconds: 180,
			ArchiveConfigured: true, LastError: "write /home/alice/.cache/spend/x: no space left on device",
		},
	}
}

func spendHarness(t *testing.T, src SpendSource, opts ...option) *harness {
	loc := berlin(t)
	return newHarness(t, append([]option{func(h *harness, d *Deps) { d.Spend, d.Location = src, loc }}, opts...)...)
}

func decodeSpend(t *testing.T, resp *http.Response) (spendResponse, string) {
	t.Helper()
	body := string(readBody(t, resp))
	var got spendResponse
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode: %v (%s)", err, body)
	}
	return got, body
}

func TestSpendRouteAuthAndHeaders(t *testing.T) {
	src := &fakeSpend{snap: spendFixture()}
	h := spendHarness(t, src, withRemoteToken(remoteToken))
	for _, path := range []string{"/api/spend", "/api/spend/pace"} {
		req := h.authed(h.newReq(http.MethodGet, path, nil))
		req.Host = "evil.example.com"
		if resp := h.do(req); resp.StatusCode != http.StatusMisdirectedRequest {
			t.Errorf("%s with a foreign Host: %d", path, resp.StatusCode)
		}
		if resp := h.do(h.newReq(http.MethodGet, path, nil)); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without a cookie: %d", path, resp.StatusCode)
		}
		if resp := h.do(h.withCookie(h.newReq(http.MethodGet, path, nil))); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s with the cookie only: %d", path, resp.StatusCode)
		}
		if resp := h.do(h.withCookie(h.newReq(http.MethodGet, path+"?csrf="+h.s.Token(), nil))); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s with the CSRF token in the query: %d", path, resp.StatusCode)
		}
		if resp := h.do(h.authed(h.newReq(http.MethodPost, path, nil))); resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: %d", path, resp.StatusCode)
		}
	}
	if src.calls.Load() != 0 {
		t.Fatalf("a refused request read the snapshot %d times", src.calls.Load())
	}
	if resp := h.do(h.newReq(http.MethodGet, "/static/spend.js", nil)); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("spend.js without a cookie: %d", resp.StatusCode)
	}
	if resp := h.do(h.withCookie(h.newReq(http.MethodGet, "/static/spend.js", nil))); resp.StatusCode != http.StatusOK {
		t.Errorf("spend.js with the cookie: %d", resp.StatusCode)
	}
	resp := h.get("/api/spend")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated: %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q", cc)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "style-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP %q", csp)
	}
	if resp := h.do(bearer(h.newReq(http.MethodGet, "/api/spend?range=24h", nil), remoteToken)); resp.StatusCode != http.StatusOK {
		t.Errorf("bearer: %d", resp.StatusCode)
	}
	if resp := h.get("/api/spend?range=1y"); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown range: %d", resp.StatusCode)
	}
	facadesUntouched(t, h, false)
}

func TestSpendRouteColdWarmAndMissing(t *testing.T) {
	src := &fakeSpend{snap: spend.Snapshot{Coverage: spend.Coverage{Refreshing: true}}}
	h := spendHarness(t, src)
	resp := h.get("/api/spend")
	got, _ := decodeSpend(t, resp)
	if resp.StatusCode != http.StatusAccepted || got.HasData || !got.Refreshing || got.KPIs.Total != 0 {
		t.Fatalf("cold: %d %+v", resp.StatusCode, got)
	}
	src.snap = spendFixture()
	resp = h.get("/api/spend")
	if got, _ = decodeSpend(t, resp); resp.StatusCode != http.StatusOK || !got.HasData {
		t.Fatalf("warm: %d", resp.StatusCode)
	}
	if src.calls.Load() != 2 {
		t.Fatalf("snapshot read %d times for two requests", src.calls.Load())
	}
	if resp := newHarness(t).get("/api/spend"); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("without a source: %d", resp.StatusCode)
	}
}

// reconcile checks that every figure is the same sum.
func reconcile(t *testing.T, r spendResponse) {
	t.Helper()
	sum := func(xs []stackBucket) (n int64) {
		for _, x := range xs {
			var parts int64
			for _, v := range x.BySeries {
				parts += v
			}
			if parts != x.Total {
				t.Fatalf("bucket %s: series %d, total %d", x.Date, parts, x.Total)
			}
			n += x.Total
		}
		return n
	}
	var svc, comps, projects, models int64
	for _, c := range r.Composition {
		svc += c.Total
		if c.Input+c.CacheWrite+c.CacheRead+c.Output != c.Total {
			t.Fatalf("%s components do not add up: %+v", c.Service, c)
		}
		comps += c.Input + c.CacheWrite + c.CacheRead + c.Output
	}
	for _, p := range r.Projects {
		projects += p.Tokens
	}
	for _, m := range r.ModelsByService {
		models += m.Total
	}
	k := r.KPIs
	for name, v := range map[string]int64{"daily": sum(r.Daily), "weekly": sum(r.Weekly), "services": svc, "components": comps,
		"projects": projects, "models": models, "claude+codex+agy": k.Claude + k.Codex + k.Agy} {
		if v != k.Total {
			t.Fatalf("%s %d != total %d", name, v, k.Total)
		}
	}
}

func TestSpendAggregatesReconcileAndKeepMythosApart(t *testing.T) {
	loc := berlin(t)
	r := buildSpend(spendFixture(), "7d", testNow, loc)
	reconcile(t, r)
	k := r.KPIs
	want := spendKPIs{Total: 3685 + 33500 + 18 + 1073 + 74, Claude: 3685 + 33500 + 18, Opus: 3685, Fable: 33500, Mythos: 10 + 33,
		Codex: 1073, CodexAutoReview: 1073, Agy: 74, AgyCompaction: 66, Output: 55 + 500 + 5 + 43 + 8, Redacted: 5, Unclassified: 3}
	want.RangeDelta = k.RangeDelta
	if k != want {
		t.Fatalf("kpis\n got %+v\nwant %+v", k, want)
	}
	if k.RangeDelta == nil || k.RangeDelta.Previous != 1000 || *k.RangeDelta.Pct != 3735 {
		t.Fatalf("delta %+v", k.RangeDelta)
	}
	if strings.Join(r.Series, ",") != "Opus,Fable,Mythos,Claude other,Codex,agy,Redacted,Unclassified" {
		t.Fatalf("series %v", r.Series)
	}
	// Mythos is its own series whichever service ran it.
	var mythos int64
	for _, d := range r.Daily {
		mythos += d.BySeries["Mythos"]
	}
	if mythos != 43 {
		t.Fatalf("Mythos in the daily series %d", mythos)
	}
	for _, g := range r.ModelsByService {
		for _, m := range g.Models {
			if strings.Contains(m.Model, "mythos") && m.Series != "Mythos" {
				t.Fatalf("%s %s is in %s", g.Service, m.Model, m.Series)
			}
		}
	}
	// A subagent rolls into its parent; no session id leaves the server.
	top := r.BiggestSessions[0]
	if top.Tokens != 3685+33500 || top.SubagentTokens != 33500 || top.Subagents != 1 || top.Project != "tycswap" || top.Model != "claude-fable-5-1" {
		t.Fatalf("biggest %+v", top)
	}
	if r.Composition[1].Service != "codex" || !r.Composition[1].CacheWriteUnreported || strings.Join(r.Coverage.CacheWriteUnreported, ",") != "codex" {
		t.Fatalf("composition %+v", r.Composition)
	}
	// The last hour: one Claude project and Codex's two hidden labels as one.
	if len(r.RecentActivity) != 2 || r.RecentActivity[0] != (activityRow{Label: "(hidden)", Service: "codex", Tokens: 1073, LastAt: testNow.Add(-6 * time.Minute)}) {
		t.Fatalf("recent %+v", r.RecentActivity)
	}
	rl := r.RateLimits
	if rl.State != "observed" || len(rl.Windows) != 2 || rl.Windows[0] != (limitWindow{Label: "5-hour", WindowMinutes: 300, Cycles: 2, Hits: 1}) ||
		rl.Windows[1] != (limitWindow{Label: "weekly", WindowMinutes: 10080, Cycles: 1}) {
		t.Fatalf("rate limits %+v", rl)
	}
	if !r.Coverage.CacheNotWritten || r.Timezone != "CEST +02:00" {
		t.Fatalf("coverage %+v tz %q", r.Coverage, r.Timezone)
	}
}

func TestSpendLabelsAreCleanedAndBodiesCarryNoIdentity(t *testing.T) {
	src := &fakeSpend{snap: spendFixture()}
	h := spendHarness(t, src)
	for _, rng := range []string{"24h", "7d", "30d", "all"} {
		got, body := decodeSpend(t, h.get("/api/spend?range="+rng))
		for _, leak := range []string{"sess-", "alice", "example.com", "/home", "no space", "<script>"} {
			if strings.Contains(body, leak) {
				t.Fatalf("%s: body carries %q", rng, leak)
			}
		}
		if rng == "7d" {
			labels := map[string]bool{}
			for _, p := range got.Projects {
				labels[p.Label] = true
			}
			for _, l := range []string{"tycswap", "flakelab", "(hidden)", "~"} {
				if !labels[l] {
					t.Fatalf("project %q missing from %v", l, labels)
				}
			}
			if strings.Contains(body, "script") {
				t.Fatal("a label with markup must be hidden")
			}
		}
	}
	long := strings.Repeat("x", 80)
	for in, want := range map[string]string{
		"": "fb", "  \x00\x1b[31m ": "[31m", "C:\\Users\\x": "(hidden)", "~/src": "(hidden)",
		"3-bob_example.org": "(hidden)", "tycswap": "tycswap", long: strings.Repeat("x", 63) + "…",
	} {
		if got := cleanLabel(in, "fb"); got != want {
			t.Errorf("cleanLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSpendCalendarIsLocal(t *testing.T) {
	loc := berlin(t)
	// Sunday 23:30 UTC is Monday 01:30 in Berlin: the new week.
	sunday := time.Date(2026, 9, 20, 23, 30, 0, 0, time.UTC)
	asOf := time.Date(2026, 9, 22, 10, 0, 0, 0, time.UTC)
	snap := spend.Snapshot{HasData: true, Sessions: []spend.Session{{Provider: spend.Claude, ID: "a", Last: sunday.Unix(), Slices: []spend.Slice{
		sl(sunday, "claude-opus-5-5", "p", 1, 0, 0, 0),
		sl(sunday.Add(-2*time.Hour), "claude-opus-5-5", "p", 2, 0, 0, 0),
	}}}}
	r := buildSpend(snap, "7d", asOf, loc)
	reconcile(t, r)
	byWeek := map[string]int64{}
	for _, w := range r.Weekly {
		byWeek[w.Date] = w.Total
	}
	if byWeek["2026-09-21"] != 1 || byWeek["2026-09-14"] != 2 {
		t.Fatalf("weeks %+v", r.Weekly)
	}
	if len(r.Weekly) != 2 || !r.Weekly[0].Partial || !r.Weekly[1].Partial {
		t.Fatalf("both weeks are cut by the range: %+v", r.Weekly)
	}
	// The night the clocks go back has 25 hours and is one day.
	dst := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	snap = spend.Snapshot{HasData: true, Sessions: []spend.Session{{Provider: spend.Claude, ID: "a", Slices: []spend.Slice{
		sl(dst, "claude-opus-5-5", "p", 1, 0, 0, 0),
		sl(dst.Add(22*time.Hour), "claude-opus-5-5", "p", 2, 0, 0, 0),
		sl(dst.Add(23*time.Hour), "claude-opus-5-5", "p", 4, 0, 0, 0),
	}}}}
	r = buildSpend(snap, "7d", time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC), loc)
	reconcile(t, r)
	days := map[string]int64{}
	for _, d := range r.Daily {
		if _, dup := days[d.Date]; dup {
			t.Fatalf("day %s twice", d.Date)
		}
		days[d.Date] = d.Total
	}
	if len(r.Daily) != 7 || days["2026-10-25"] != 3 || days["2026-10-26"] != 4 {
		t.Fatalf("days %+v", r.Daily)
	}
	// All covers every day from the first transcript: 96 days here.
	first := asOf.AddDate(0, 0, -95)
	snap = spend.Snapshot{HasData: true, Coverage: spend.Coverage{DateFrom: first}, Sessions: []spend.Session{{Provider: spend.Codex, ID: "a", Slices: []spend.Slice{
		sl(first, "gpt-6.1", "p", 5, 0, 0, 0), sl(asOf.Add(-time.Minute), "gpt-6.1", "p", 6, 0, 0, 0),
	}}}}
	r = buildSpend(snap, "all", asOf, loc)
	reconcile(t, r)
	if len(r.Daily) != 96 || r.KPIs.Total != 11 || r.KPIs.RangeDelta != nil || len(r.Projects[0].Sparkline) != 96 {
		t.Fatalf("all: %d days, total %d, delta %v", len(r.Daily), r.KPIs.Total, r.KPIs.RangeDelta)
	}
	// 24h is the last 86,400 seconds, compared with the 86,400 before.
	r = buildSpend(snap, "24h", asOf, loc)
	if r.KPIs.Total != 6 || r.KPIs.RangeDelta.Previous != 0 || r.KPIs.RangeDelta.Pct != nil {
		t.Fatalf("24h: %+v", r.KPIs)
	}
}
