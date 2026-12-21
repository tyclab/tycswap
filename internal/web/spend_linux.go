//go:build linux

package web

import (
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tyclab/tycswap/internal/spend"
)

// SpendSource is the transcript token counts the Spend & Pace view reads: the
// last good snapshot, which starts a scan of its own when it is old, and
// Rescan, which starts one at once (the retry after reads failed).
type SpendSource interface {
	Snapshot() spend.Snapshot
	Rescan() spend.Snapshot
}

// SpendDeps serves the Spend & Pace view. A nil Spend or Pace makes its route
// answer 503.
type SpendDeps struct {
	Spend SpendSource
	Pace  PaceSource
	// Location draws day and week boundaries; default time.Local.
	Location *time.Location
}

func (s *Server) spendRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/spend", s.handleSpend)
	api.HandleFunc("GET /api/spend/pace", s.handlePace)
}

func (s *Server) spendLocation() *time.Location {
	if s.d.Location != nil {
		return s.d.Location
	}
	return time.Local
}

// handleSpend answers the counted tokens of one range: 202 while the first
// scan runs and nothing is counted yet, else 200 with the last good counts.
func (s *Server) handleSpend(w http.ResponseWriter, r *http.Request) {
	rng := r.URL.Query().Get("range")
	if rng == "" {
		rng = "7d"
	}
	if _, ok := rangeDays[rng]; !ok {
		writeError(w, http.StatusBadRequest, "range must be 24h, 7d, 30d or all")
		return
	}
	if s.d.Spend == nil {
		writeError(w, http.StatusServiceUnavailable, "token counts are not available in this app")
		return
	}
	var snap spend.Snapshot
	if r.URL.Query().Get("rescan") == "1" {
		snap = s.d.Spend.Rescan()
	} else {
		snap = s.d.Spend.Snapshot()
	}
	status := http.StatusOK
	if !snap.HasData {
		status = http.StatusAccepted
	}
	writeJSON(w, status, buildSpend(snap, rng, s.d.Clock.Now(), s.spendLocation()))
}

// rangeDays is each range's length in local calendar days; 24h is the last
// 86,400 seconds and all has no start.
var rangeDays = map[string]int{"24h": 0, "7d": 7, "30d": 30, "all": -1}

// Series are the model groups the charts stack, in their fixed order: Mythos
// always has its own, never folded into another.
var spendSeries = []string{"Opus", "Fable", "Mythos", "Claude other", "Codex", "agy", "Redacted", "Unclassified"}

func seriesOf(provider, model string) string {
	switch model {
	case spend.ModelRedacted:
		return "Redacted"
	case spend.ModelUnclassified, spend.ModelUnknown:
		return "Unclassified"
	}
	f := spend.ModelFamily(provider, model)
	switch {
	case f == "Mythos":
		return "Mythos"
	case provider == spend.Codex:
		return "Codex"
	case provider == spend.Agy:
		return "agy"
	case f == "Opus" || f == "Fable":
		return f
	}
	return "Claude other"
}

var spendServices = []string{spend.Claude, spend.Codex, spend.Agy}

type spendKPIs struct {
	Total           int64       `json:"total"`
	Claude          int64       `json:"claude"`
	Opus            int64       `json:"opus"`
	Fable           int64       `json:"fable"`
	Mythos          int64       `json:"mythos"`
	Codex           int64       `json:"codex"`
	CodexAutoReview int64       `json:"codexAutoReview"`
	Agy             int64       `json:"agy"`
	AgyCompaction   int64       `json:"agyCompaction"`
	Output          int64       `json:"output"`
	Redacted        int64       `json:"redacted"`
	Unclassified    int64       `json:"unclassified"`
	RangeDelta      *rangeDelta `json:"rangeDelta"`
}

// rangeDelta compares the range with the one of equal length before it.
type rangeDelta struct {
	Previous int64    `json:"previous"`
	Pct      *float64 `json:"pct"`
}

type stackBucket struct {
	Date     string           `json:"date"`
	Partial  bool             `json:"partial,omitempty"`
	Total    int64            `json:"total"`
	BySeries map[string]int64 `json:"bySeries"`
}

type composition struct {
	Service              string `json:"service"`
	Total                int64  `json:"total"`
	Input                int64  `json:"input"`
	CacheWrite           int64  `json:"cacheWrite"`
	CacheRead            int64  `json:"cacheRead"`
	Output               int64  `json:"output"`
	CacheWriteUnreported bool   `json:"cacheWriteUnreported,omitempty"`
}

type shareSegment struct {
	Label  string `json:"label"`
	Tokens int64  `json:"tokens"`
}

type weeklyShare struct {
	WeekStart string         `json:"weekStart"`
	Total     int64          `json:"total"`
	Segments  []shareSegment `json:"segments"`
}

type projectRow struct {
	Label     string           `json:"label"`
	Tokens    int64            `json:"tokens"`
	Sparkline []int64          `json:"sparkline"`
	ByService map[string]int64 `json:"byService"`
}

type activityRow struct {
	Label   string    `json:"label"`
	Service string    `json:"service"`
	Tokens  int64     `json:"tokens"`
	LastAt  time.Time `json:"lastAt"`
}

type sessionRow struct {
	Service        string    `json:"service"`
	Project        string    `json:"project"`
	Model          string    `json:"model"`
	Tokens         int64     `json:"tokens"`
	SubagentTokens int64     `json:"subagentTokens"`
	Subagents      int       `json:"subagents"`
	LastAt         time.Time `json:"lastAt"`
}

type modelRow struct {
	Model  string `json:"model"`
	Series string `json:"series"`
	Tokens int64  `json:"tokens"`
}

type serviceModels struct {
	Service string     `json:"service"`
	Total   int64      `json:"total"`
	Models  []modelRow `json:"models"`
}

type limitWindow struct {
	Label string `json:"label"`
	// Limit names the provider's limit when transcripts recorded one.
	Limit         string `json:"limit,omitempty"`
	WindowMinutes int64  `json:"windowMinutes,omitempty"`
	Cycles        int    `json:"cycles"`
	Hits          int    `json:"hits"`
}

// limitHistory is what Codex transcripts recorded of their rate limits: the
// windows seen in the range and how many reached 100%.
type limitHistory struct {
	State   string        `json:"state"`
	Since   *time.Time    `json:"since,omitempty"`
	Windows []limitWindow `json:"windows"`
}

type spendCoverage struct {
	LogicalRoots         []spend.RootStatus `json:"logicalRoots"`
	ArchiveConfigured    bool               `json:"archiveConfigured"`
	ArchivePresent       bool               `json:"archivePresent"`
	DateFrom             *time.Time         `json:"dateFrom"`
	DateTo               *time.Time         `json:"dateTo"`
	SkippedLines         int                `json:"skippedLines"`
	SkippedFiles         int                `json:"skippedFiles"`
	Partial              int                `json:"partial"`
	Quarantined          int                `json:"quarantined"`
	AmbiguousForks       int                `json:"ambiguousForks"`
	CacheWriteUnreported []string           `json:"cacheWriteUnreported"`
	CacheNotWritten      bool               `json:"cacheNotWritten,omitempty"`
}

// spendResponse is GET /api/spend: counted client tokens, never a price, and
// labels only (project and model names, logical root names), never a path,
// an account or a transcript's text. State is counting (nothing counted
// yet), incomplete (the last count could not read every transcript: the
// figures are at least the last ones, and ?rescan=1 counts again) or ok.
type spendResponse struct {
	SchemaVersion   int             `json:"schemaVersion"`
	Range           string          `json:"range"`
	AsOf            time.Time       `json:"asOf"`
	Timezone        string          `json:"timezone"`
	Zone            []zoneSpan      `json:"zone"`
	State           string          `json:"state"`
	HasData         bool            `json:"hasData"`
	Refreshing      bool            `json:"refreshing"`
	LastScanAt      *time.Time      `json:"lastScanAt"`
	LastAttemptAt   *time.Time      `json:"lastAttemptAt"`
	AgeSeconds      float64         `json:"ageSeconds"`
	Series          []string        `json:"series"`
	KPIs            spendKPIs       `json:"kpis"`
	Weekly          []stackBucket   `json:"weeklySeries"`
	Daily           []stackBucket   `json:"dailySeries"`
	Composition     []composition   `json:"compositionByService"`
	WeeklyShare     weeklyShare     `json:"weeklyProjectShare"`
	Projects        []projectRow    `json:"projects"`
	RecentActivity  []activityRow   `json:"recentActivity"`
	BiggestSessions []sessionRow    `json:"biggestSessions"`
	ModelsByService []serviceModels `json:"modelsByService"`
	RateLimits      limitHistory    `json:"rateLimitHistory"`
	Coverage        spendCoverage   `json:"coverage"`
}

const (
	slot         = int64(spend.SlotSeconds)
	maxProjects  = 12
	maxShare     = 6
	maxActivity  = 5
	maxSessions  = 8
	otherProject = "Other projects"
)

func slotStart(ts int64) int64 { return ts - ((ts%slot)+slot)%slot }

// localDay is the local midnight of t's day, days days later.
func localDay(t time.Time, loc *time.Location, days int) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day()+days, 0, 0, 0, 0, loc)
}

// weekStart is the local Monday midnight of t's week.
func weekStart(t time.Time, loc *time.Location) time.Time {
	d := localDay(t, loc, 0)
	return localDay(d, loc, -((int(d.Weekday()) + 6) % 7))
}

// spanOf is a range in epoch seconds, half-open [from, to) and ending at
// asOf; prevFrom starts the range of equal length before. The engine keeps
// the seconds wherever a bound is not a slot start, so every bound is exact.
func spanOf(rng string, asOf time.Time, loc *time.Location) (from, to, prevFrom int64) {
	to = asOf.Unix()
	switch days := rangeDays[rng]; {
	case days < 0:
		return math.MinInt64, to, math.MinInt64
	case days == 0:
		return to - 86400, to, to - 2*86400
	default:
		return localDay(asOf, loc, 1-days).Unix(), to, localDay(asOf, loc, 1-2*days).Unix()
	}
}

// dayKeys maps slots to local dates, computing each slot's date once.
type dayKeys struct {
	loc  *time.Location
	seen map[int64]string
}

func (d *dayKeys) of(ts int64) string {
	if k, ok := d.seen[ts]; ok {
		return k
	}
	k := time.Unix(ts, 0).In(d.loc).Format(time.DateOnly)
	d.seen[ts] = k
	return k
}

// buildSpend aggregates a snapshot's slices in the range. Every figure is a
// sum of the same slices, so weekly, daily, per-service and per-component
// totals agree exactly.
func buildSpend(snap spend.Snapshot, rng string, asOf time.Time, loc *time.Location) spendResponse {
	asOf = asOf.Truncate(time.Second)
	from, to, prevFrom := spanOf(rng, asOf, loc)
	cov := snap.Coverage
	resp := spendResponse{
		SchemaVersion: 1, Range: rng, AsOf: asOf.UTC(), Timezone: asOf.In(loc).Format("MST -07:00"),
		HasData: snap.HasData, Refreshing: cov.Refreshing, LastScanAt: optTime(cov.LastScanAt),
		LastAttemptAt: optTime(cov.LastAttemptAt), AgeSeconds: cov.AgeSeconds, Series: spendSeries,
		Weekly: []stackBucket{}, Daily: []stackBucket{}, Projects: []projectRow{}, RecentActivity: []activityRow{},
		BiggestSessions: []sessionRow{}, ModelsByService: []serviceModels{},
	}
	if from == math.MinInt64 {
		first := asOf
		if !cov.DateFrom.IsZero() && cov.DateFrom.Before(first) {
			first = cov.DateFrom
		}
		for _, rl := range snap.RateLimits {
			if t := time.Unix(rl.At, 0); t.Before(first) {
				first = t
			}
		}
		from = localDay(first, loc, 0).Unix()
	}
	days := dayList(from, to, loc)
	dayIndex := map[string]int{}
	for i, d := range days {
		dayIndex[d] = i
	}
	keys := &dayKeys{loc: loc, seen: map[int64]string{}}
	daily := make([]stackBucket, len(days))
	for i, d := range days {
		daily[i] = stackBucket{Date: d, BySeries: map[string]int64{}}
	}
	comp := map[string]*composition{}
	for _, svc := range spendServices {
		comp[svc] = &composition{Service: svc}
	}
	projects := map[string]*projectRow{}
	recent := map[[2]string]*activityRow{}
	models := map[string]map[string]int64{}
	modelSeries := map[[2]string]string{}
	weekFrom := weekStart(asOf, loc).Unix()
	shares := map[string]int64{}
	var prev int64
	recentFrom := to - 3600
	roots := map[[2]string]*sessionRow{}
	rootModels := map[[2]string]map[string]int64{}
	rootProjects := map[[2]string]map[string]int64{}
	for _, se := range snap.Sessions {
		rootID := se.ID
		if se.Subagent && se.Parent != "" {
			rootID = se.Parent
		}
		rk := [2]string{se.Provider, rootID}
		counted := false
		for _, sl := range se.Slices {
			n := sl.Total()
			project := cleanLabel(sl.Project, spend.ProjectUnknown)
			if sl.Slot >= weekFrom && sl.Slot < to {
				shares[project] += n
			}
			if sl.Slot >= prevFrom && sl.Slot < from {
				prev += n
			}
			if sl.Slot < from || sl.Slot >= to {
				continue
			}
			counted = true
			series := seriesOf(se.Provider, sl.Model)
			k := &resp.KPIs
			k.Total += n
			k.Output += sl.Output
			switch se.Provider {
			case spend.Claude:
				k.Claude += n
				switch spend.ModelFamily(spend.Claude, sl.Model) {
				case "Opus":
					k.Opus += n
				case "Fable":
					k.Fable += n
				}
			case spend.Codex:
				k.Codex += n
				if se.AutoReview {
					k.CodexAutoReview += n
				}
			case spend.Agy:
				k.Agy += n
				if sl.Model == spend.ModelCompaction {
					k.AgyCompaction += n
				}
			}
			switch series {
			case "Mythos":
				k.Mythos += n
			case "Redacted":
				k.Redacted += n
			case "Unclassified":
				k.Unclassified += n
			}
			day := &daily[dayIndex[keys.of(sl.Slot)]]
			day.Total += n
			day.BySeries[series] += n
			if c := comp[se.Provider]; c != nil {
				c.Total += n
				c.Input += sl.Input
				c.CacheWrite += sl.CacheWrite
				c.CacheRead += sl.CacheRead
				c.Output += sl.Output
				c.CacheWriteUnreported = c.CacheWriteUnreported || se.CacheWriteUnreported
			}
			p := projects[project]
			if p == nil {
				p = &projectRow{Label: project, Sparkline: make([]int64, len(days)), ByService: map[string]int64{}}
				projects[project] = p
			}
			p.Tokens += n
			p.Sparkline[dayIndex[keys.of(sl.Slot)]] += n
			p.ByService[se.Provider] += n
			if models[se.Provider] == nil {
				models[se.Provider] = map[string]int64{}
			}
			label := cleanLabel(sl.Model, spend.ModelUnknown)
			models[se.Provider][label] += n
			modelSeries[[2]string{se.Provider, label}] = series
			if sl.Slot >= recentFrom {
				a := recent[[2]string{project, se.Provider}]
				if a == nil {
					a = &activityRow{Label: project, Service: se.Provider}
					recent[[2]string{project, se.Provider}] = a
				}
				a.Tokens += n
				if last := sliceLast(se, sl, to); last.After(a.LastAt) {
					a.LastAt = last
				}
			}
			r := roots[rk]
			if r == nil {
				r = &sessionRow{Service: se.Provider}
				roots[rk], rootModels[rk], rootProjects[rk] = r, map[string]int64{}, map[string]int64{}
			}
			r.Tokens += n
			if se.Subagent {
				r.SubagentTokens += n
			}
			rootModels[rk][label] += n
			rootProjects[rk][project] += n
		}
		if counted {
			if r := roots[rk]; r != nil {
				if se.Subagent {
					r.Subagents++
				}
				if last := time.Unix(se.Last, 0).UTC(); last.After(r.LastAt) {
					r.LastAt = last
				}
			}
		}
	}
	resp.Daily = daily
	resp.Weekly = weekly(daily, from, to, loc)
	for _, svc := range spendServices {
		resp.Composition = append(resp.Composition, *comp[svc])
	}
	resp.KPIs.RangeDelta = deltaOf(rng, resp.KPIs.Total, prev)
	resp.WeeklyShare = shareOf(shares, time.Unix(weekFrom, 0).In(loc).Format(time.DateOnly))
	resp.Projects = topProjects(projects, len(days))
	resp.RecentActivity = topActivity(recent)
	resp.BiggestSessions = topSessions(roots, rootModels, rootProjects)
	for _, svc := range spendServices {
		if m := modelRows(svc, models[svc], modelSeries); m.Total > 0 {
			resp.ModelsByService = append(resp.ModelsByService, m)
		}
	}
	resp.RateLimits = rateLimitHistory(snap.RateLimits, from, to)
	resp.Coverage = coverageOf(cov, resp.Composition)
	resp.State = spendState(snap)
	zoneFrom := time.Unix(from, 0)
	if !cov.DateFrom.IsZero() && cov.DateFrom.Before(zoneFrom) {
		zoneFrom = cov.DateFrom
	}
	resp.Zone = zoneOf(loc, zoneFrom.Add(-24*time.Hour), asOf.Add(24*time.Hour))
	return resp
}

// spendState is the response's State.
func spendState(snap spend.Snapshot) string {
	c := snap.Coverage
	switch {
	case !snap.HasData:
		return "counting"
	case c.SkippedFiles > 0 || c.Partial > 0 || slices.ContainsFunc(c.LogicalRoots, func(r spend.RootStatus) bool { return r.Unreadable }):
		return "incomplete"
	}
	return "ok"
}

// zoneSpan is one stretch of the server's zone: its UTC offset in seconds
// from the instant From on, so the page shows times on the server's clock.
type zoneSpan struct {
	From   int64 `json:"from"`
	Offset int   `json:"offset"`
}

// zoneOf lists the zone's offsets from from to to.
func zoneOf(loc *time.Location, from, to time.Time) []zoneSpan {
	var out []zoneSpan
	for t := from.In(loc); len(out) < 1000; {
		_, off := t.Zone()
		out = append(out, zoneSpan{t.Unix(), off})
		_, end := t.ZoneBounds()
		if end.IsZero() || !end.Before(to) {
			break
		}
		t = end
	}
	return out
}

// sliceLast is when a slice's tokens were last recorded: its second, or for
// a slot its end, never past the session's last record or the range.
func sliceLast(se spend.Session, sl spend.Slice, to int64) time.Time {
	if sl.Exact {
		return time.Unix(sl.Slot, 0).UTC()
	}
	return time.Unix(min(se.Last, sl.Slot+slot, to), 0).UTC()
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}

// dayList is every local date from from's day up to the day of the slot
// before to.
func dayList(from, to int64, loc *time.Location) []string {
	var out []string
	last := time.Unix(to-1, 0).In(loc).Format(time.DateOnly)
	for d := localDay(time.Unix(from, 0), loc, 0); ; d = localDay(d, loc, 1) {
		k := d.Format(time.DateOnly)
		out = append(out, k)
		if k >= last || len(out) > 20000 {
			return out
		}
	}
}

// weekly sums the days into local Monday weeks; a week the range cuts is
// partial.
func weekly(days []stackBucket, from, to int64, loc *time.Location) []stackBucket {
	var out []stackBucket
	for _, d := range days {
		day, _ := time.ParseInLocation(time.DateOnly, d.Date, loc)
		ws := weekStart(day, loc)
		key := ws.Format(time.DateOnly)
		if len(out) == 0 || out[len(out)-1].Date != key {
			out = append(out, stackBucket{Date: key, BySeries: map[string]int64{},
				Partial: ws.Unix() < from || localDay(ws, loc, 7).Unix() > to})
		}
		w := &out[len(out)-1]
		w.Total += d.Total
		for k, v := range d.BySeries {
			w.BySeries[k] += v
		}
	}
	if out == nil {
		return []stackBucket{}
	}
	return out
}

func deltaOf(rng string, total, prev int64) *rangeDelta {
	if rng == "all" {
		return nil
	}
	d := &rangeDelta{Previous: prev}
	if prev > 0 {
		pct := math.Round(float64(total-prev)/float64(prev)*1000) / 10
		d.Pct = &pct
	}
	return d
}

// byTokens orders labels by tokens, largest first, then by name.
func byTokens(m map[string]int64) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v > 0 {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if m[out[i]] != m[out[j]] {
			return m[out[i]] > m[out[j]]
		}
		return out[i] < out[j]
	})
	return out
}

func shareOf(shares map[string]int64, week string) weeklyShare {
	ws := weeklyShare{WeekStart: week, Segments: []shareSegment{}}
	var other int64
	for i, p := range byTokens(shares) {
		ws.Total += shares[p]
		if i < maxShare {
			ws.Segments = append(ws.Segments, shareSegment{Label: p, Tokens: shares[p]})
		} else {
			other += shares[p]
		}
	}
	if other > 0 {
		ws.Segments = append(ws.Segments, shareSegment{Label: otherProject, Tokens: other})
	}
	return ws
}

func topProjects(projects map[string]*projectRow, days int) []projectRow {
	tokens := map[string]int64{}
	for k, p := range projects {
		tokens[k] = p.Tokens
	}
	out := []projectRow{}
	var other *projectRow
	for i, k := range byTokens(tokens) {
		p := projects[k]
		if i < maxProjects {
			out = append(out, *p)
			continue
		}
		if other == nil {
			other = &projectRow{Label: otherProject, Sparkline: make([]int64, days), ByService: map[string]int64{}}
		}
		other.Tokens += p.Tokens
		for j, v := range p.Sparkline {
			other.Sparkline[j] += v
		}
		for s, v := range p.ByService {
			other.ByService[s] += v
		}
	}
	if other != nil {
		out = append(out, *other)
	}
	return out
}

func topActivity(recent map[[2]string]*activityRow) []activityRow {
	out := []activityRow{}
	for _, a := range recent {
		if a.Tokens > 0 {
			out = append(out, *a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Label+out[i].Service < out[j].Label+out[j].Service
	})
	return out[:min(len(out), maxActivity)]
}

func topSessions(roots map[[2]string]*sessionRow, models, projects map[[2]string]map[string]int64) []sessionRow {
	keys := make([][2]string, 0, len(roots))
	for k, r := range roots {
		if r.Tokens > 0 {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := roots[keys[i]], roots[keys[j]]
		if a.Tokens != b.Tokens {
			return a.Tokens > b.Tokens
		}
		return a.LastAt.After(b.LastAt)
	})
	out := []sessionRow{}
	for _, k := range keys[:min(len(keys), maxSessions)] {
		r := *roots[k]
		r.Model = byTokens(models[k])[0]
		r.Project = byTokens(projects[k])[0]
		out = append(out, r)
	}
	return out
}

func modelRows(svc string, models map[string]int64, series map[[2]string]string) serviceModels {
	sm := serviceModels{Service: svc, Models: []modelRow{}}
	for _, m := range byTokens(models) {
		sm.Total += models[m]
		sm.Models = append(sm.Models, modelRow{Model: m, Series: series[[2]string{svc, m}], Tokens: models[m]})
	}
	return sm
}

// rateLimitHistory counts the Codex rate-limit windows seen in the range, per
// limit, by their reset (to five minutes) and how many of them reached 100%.
func rateLimitHistory(events []spend.RateLimit, from, to int64) limitHistory {
	type cycle struct {
		limit, label string
		minutes      int64
		reset        int64
	}
	peak := map[cycle]float64{}
	var since int64
	for _, ev := range events {
		if ev.At < from || ev.At >= to {
			continue
		}
		if since == 0 || ev.At < since {
			since = ev.At
		}
		for _, w := range []*spend.Window{ev.Primary, ev.Secondary} {
			if w == nil || w.ResetsAt == 0 {
				continue
			}
			c := cycle{cleanLabel(ev.LimitID, ""), windowLabel(float64(w.WindowMinutes * 60)), w.WindowMinutes, int64(math.Round(float64(w.ResetsAt)/300)) * 300}
			peak[c] = math.Max(peak[c], w.UsedPct)
		}
	}
	h := limitHistory{State: "unavailable", Windows: []limitWindow{}}
	if len(peak) == 0 {
		return h
	}
	h.State = "observed"
	s := time.Unix(since, 0).UTC()
	h.Since = &s
	idx := map[[2]string]int{}
	for c, p := range peak {
		k := [2]string{c.limit, c.label}
		i, ok := idx[k]
		if !ok {
			i = len(h.Windows)
			idx[k] = i
			h.Windows = append(h.Windows, limitWindow{Label: c.label, Limit: c.limit, WindowMinutes: c.minutes})
		}
		h.Windows[i].Cycles++
		if p >= 100 {
			h.Windows[i].Hits++
		}
	}
	sort.Slice(h.Windows, func(i, j int) bool {
		a, b := h.Windows[i], h.Windows[j]
		if a.WindowMinutes != b.WindowMinutes {
			return a.WindowMinutes < b.WindowMinutes
		}
		return a.Limit < b.Limit
	})
	return h
}

// windowLabel names a quota window by its length.
func windowLabel(seconds float64) string {
	switch s := int64(seconds); {
	case s == 5*3600:
		return "5-hour"
	case s == 7*86400:
		return "weekly"
	case s <= 0:
		return "window"
	case s%86400 == 0:
		return strconv.FormatInt(s/86400, 10) + "-day"
	case s%3600 == 0:
		return strconv.FormatInt(s/3600, 10) + "-hour"
	default:
		return strconv.FormatInt((s+59)/60, 10) + "-minute"
	}
}

func coverageOf(cov spend.Coverage, comp []composition) spendCoverage {
	c := spendCoverage{
		LogicalRoots: cov.LogicalRoots, ArchiveConfigured: cov.ArchiveConfigured, ArchivePresent: cov.ArchivePresent,
		DateFrom: optTime(cov.DateFrom), DateTo: optTime(cov.DateTo), SkippedLines: cov.SkippedLines,
		SkippedFiles: cov.SkippedFiles, Partial: cov.Partial, Quarantined: cov.Quarantined, AmbiguousForks: cov.AmbiguousForks,
		CacheWriteUnreported: []string{}, CacheNotWritten: cov.LastError != "",
	}
	if c.LogicalRoots == nil {
		c.LogicalRoots = []spend.RootStatus{}
	}
	for _, x := range comp {
		if x.CacheWriteUnreported {
			c.CacheWriteUnreported = append(c.CacheWriteUnreported, x.Service)
		}
	}
	return c
}

// sessionSlug is a session profile's directory name, which carries its
// account's email: "<slot>-<email with unsafe characters replaced>".
var sessionSlug = regexp.MustCompile(`^\d+-.*_[^_]*\.[A-Za-z]{2,}$`)

// opaqueID is an identifier rather than a name: a UUID, or 20 or more
// letters and digits without a break.
var opaqueID = regexp.MustCompile(`(?i)^([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[a-z0-9]{20,})$`)

// labelRune is what a shown label may hold: letters, digits, spaces and the
// marks project, model and window names use.
func labelRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" ._-+:()[]#", r)
}

// cleanLabel is a project or model name as the view may show it, filtered
// positively: control characters dropped, then only labelRune characters
// (or "~", the home folder), never a session profile's name or an opaque
// id, cut to 64 characters; anything else is "(hidden)".
func cleanLabel(s, fallback string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
	switch {
	case s == "":
		return fallback
	case s == "~":
		return s
	case strings.IndexFunc(s, func(r rune) bool { return !labelRune(r) }) >= 0, sessionSlug.MatchString(s),
		opaqueID.MatchString(s) && strings.ContainsAny(s, "0123456789"):
		return "(hidden)"
	case utf8.RuneCountInString(s) > 64:
		return string([]rune(s)[:63]) + "…"
	}
	return s
}
