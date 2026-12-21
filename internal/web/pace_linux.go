//go:build linux

package web

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/tyclab/tycswap/internal/usage"
)

// QuotaAccount is one stored account's quota caches as last observed: the
// usage table's last successful fetch and the account's quota history.
type QuotaAccount struct {
	Slot   string
	Active bool
	// FetchedAt is the last successful fetch, epoch seconds; 0 without one.
	FetchedAt float64
	// Failing: the newest fetch attempt failed.
	Failing bool
	Series  []usage.QuotaSeries
}

// QuotaProvider is one provider's accounts. Present is false where the
// provider has no store here; Err says its store could not be read.
type QuotaProvider struct {
	Present  bool
	Err      error
	Accounts []QuotaAccount
}

// PaceSource reads quota caches and history from disk. It never fetches,
// refreshes or starts anything: GET /api/spend/pace only reads.
type PaceSource interface {
	Quotas() map[string]QuotaProvider
}

// paceFreshS is how old a reading may be and still count as current, and the
// longest gap a run of readings may have: usage.TrustMaxAgeS, past which no
// decision trusts a reading either.
const paceFreshS = usage.TrustMaxAgeS

// paceMinSpanS is the shortest run a projection is made from.
const paceMinSpanS = 15 * 60

// paceMaxPoints bounds a curve to its newest readings.
const paceMaxPoints = 400

type pacePoint struct {
	T   time.Time `json:"t"`
	Pct float64   `json:"pct"`
}

// paceProjection is one window's forecast. Status is exhausted, runs_dry
// (RunsDryAt set; Overdue when it has passed without a new reading),
// clears_reset, or a reason no instant is projected: no_data, stale,
// expired_reset, insufficient_span, flat, missing_reset.
type paceProjection struct {
	Status       string     `json:"status"`
	RunsDryAt    *time.Time `json:"runsDryAt,omitempty"`
	SlopePerHour *float64   `json:"slopePerHour,omitempty"`
	Overdue      bool       `json:"overdue,omitempty"`
}

type paceWindow struct {
	Name       string         `json:"name"`
	Label      string         `json:"label"`
	DurationS  float64        `json:"durationS,omitempty"`
	Pct        *float64       `json:"pct"`
	ResetsAt   *time.Time     `json:"resetsAt"`
	ObservedAt time.Time      `json:"observedAt"`
	AgeSeconds float64        `json:"ageSeconds"`
	State      string         `json:"state"`
	Curve      []pacePoint    `json:"curve"`
	Projection paceProjection `json:"projection"`
}

type paceAccount struct {
	Label   string       `json:"label"`
	Active  bool         `json:"active"`
	State   string       `json:"state"`
	Windows []paceWindow `json:"windows"`
}

type paceHits struct {
	Label  string `json:"label"`
	Cycles int    `json:"cycles"`
	Hits   int    `json:"hits"`
}

type paceHistory struct {
	State  string     `json:"state"`
	Since  *time.Time `json:"since,omitempty"`
	Meters []paceHits `json:"meters"`
}

type paceProvider struct {
	State            string        `json:"state"`
	Accounts         []paceAccount `json:"accounts"`
	HistoricalLimits paceHistory   `json:"historicalLimits"`
}

// paceResponse is GET /api/spend/pace: what the quota caches last observed,
// each account by its slot number only.
type paceResponse struct {
	SchemaVersion    int                     `json:"schemaVersion"`
	AsOf             time.Time               `json:"asOf"`
	FreshnessSeconds float64                 `json:"freshnessSeconds"`
	Providers        map[string]paceProvider `json:"providers"`
}

func (s *Server) handlePace(w http.ResponseWriter, _ *http.Request) {
	if s.d.Pace == nil {
		writeError(w, http.StatusServiceUnavailable, "quota history is not available in this app")
		return
	}
	writeJSON(w, http.StatusOK, buildPace(s.d.Pace.Quotas(), s.d.Clock.Now()))
}

func buildPace(quotas map[string]QuotaProvider, asOf time.Time) paceResponse {
	now := float64(asOf.UnixNano()) / 1e9
	resp := paceResponse{SchemaVersion: 1, AsOf: asOf.UTC(), FreshnessSeconds: paceFreshS, Providers: map[string]paceProvider{}}
	for _, name := range spendServices {
		q := quotas[name]
		p := paceProvider{State: "ok", Accounts: []paceAccount{}, HistoricalLimits: limitsOf(q.Accounts)}
		switch {
		case !q.Present:
			p.State = "unavailable"
		case q.Err != nil:
			p.State, p.HistoricalLimits = "error", paceHistory{State: "unavailable", Meters: []paceHits{}}
		default:
			for _, a := range q.Accounts {
				p.Accounts = append(p.Accounts, paceAccountOf(a, now))
			}
			sort.SliceStable(p.Accounts, func(i, j int) bool {
				if p.Accounts[i].Active != p.Accounts[j].Active {
					return p.Accounts[i].Active
				}
				return slotLess(p.Accounts[i].Label, p.Accounts[j].Label)
			})
		}
		resp.Providers[name] = p
	}
	return resp
}

func slotLess(a, b string) bool {
	x, errA := strconv.Atoi(a[1:])
	y, errB := strconv.Atoi(b[1:])
	if errA != nil || errB != nil {
		return a < b
	}
	return x < y
}

func paceAccountOf(a QuotaAccount, now float64) paceAccount {
	acct := paceAccount{Label: "#" + cleanLabel(a.Slot, "?"), Active: a.Active, State: "ok", Windows: []paceWindow{}}
	// The current cycle of each meter is the series read most recently.
	latest := map[string]usage.QuotaSeries{}
	var names []string
	for _, sr := range a.Series {
		if len(sr.Samples) == 0 {
			continue
		}
		cur, seen := latest[sr.Meter]
		if !seen {
			names = append(names, sr.Meter)
		}
		if !seen || sr.Samples[len(sr.Samples)-1].At > cur.Samples[len(cur.Samples)-1].At {
			latest[sr.Meter] = sr
		}
	}
	sort.Strings(names)
	for _, n := range names {
		acct.Windows = append(acct.Windows, paceWindowOf(latest[n], a, now))
	}
	switch {
	case a.Failing:
		acct.State = "error"
	case len(acct.Windows) == 0:
		acct.State = "no_data"
	}
	return acct
}

func paceWindowOf(sr usage.QuotaSeries, a QuotaAccount, now float64) paceWindow {
	pts := validPoints(sr.Samples, now)
	var reset int64
	if len(sr.Samples) > 0 {
		reset = sr.Samples[len(sr.Samples)-1].ResetsAt
	}
	// A fetch after the last sample that recorded nothing saw the same
	// reading: history skips an unchanged one until its heartbeat.
	if n := len(pts); n > 0 && !a.Failing && a.FetchedAt > pts[n-1].At && a.FetchedAt <= now+60 &&
		a.FetchedAt-pts[n-1].At < usage.HistoryHeartbeatS {
		pts = append(pts, usage.QuotaSample{At: a.FetchedAt, Pct: pts[n-1].Pct, ResetsAt: reset})
	}
	w := paceWindow{Name: cleanLabel(sr.Meter, "window"), Label: meterLabel(sr), DurationS: sr.DurationS,
		State: "ok", Curve: []pacePoint{}, Projection: project(pts, reset, now)}
	if reset > 0 {
		t := time.Unix(reset, 0).UTC()
		w.ResetsAt = &t
	}
	if len(pts) == 0 {
		w.State = "no_data"
		return w
	}
	last := pts[len(pts)-1]
	w.ObservedAt = secondsTime(last.At)
	w.AgeSeconds = math.Max(0, now-last.At)
	switch {
	case reset > 0 && float64(reset) <= now:
		w.State = "expired_reset"
	case now-last.At > paceFreshS:
		w.State = "stale"
	}
	if w.State != "expired_reset" {
		p := last.Pct
		w.Pct = &p
	}
	for _, p := range pts[max(0, len(pts)-paceMaxPoints):] {
		w.Curve = append(w.Curve, pacePoint{T: secondsTime(p.At), Pct: p.Pct})
	}
	return w
}

// validPoints keeps the readings a forecast may use: finite, not negative,
// not from the future, and each later than the one before.
func validPoints(samples []usage.QuotaSample, now float64) []usage.QuotaSample {
	var out []usage.QuotaSample
	for _, s := range samples {
		if math.IsNaN(s.Pct) || math.IsInf(s.Pct, 0) || s.Pct < 0 || s.At > now+60 {
			continue
		}
		if n := len(out); n > 0 && s.At <= out[n-1].At {
			continue
		}
		out = append(out, s)
	}
	return out
}

// project is the one runs-dry rule. It takes the first and last reading of
// the latest run that never drops and has no gap longer than paceFreshS; a
// run spanning paceMinSpanS that rose projects its slope to 100%, and the
// window runs dry when that is no later than its reset.
func project(pts []usage.QuotaSample, reset int64, now float64) paceProjection {
	if len(pts) == 0 {
		return paceProjection{Status: "no_data"}
	}
	last := pts[len(pts)-1]
	switch {
	case reset > 0 && float64(reset) <= now:
		return paceProjection{Status: "expired_reset"}
	case now-last.At > paceFreshS:
		return paceProjection{Status: "stale"}
	case last.Pct >= 100:
		return paceProjection{Status: "exhausted"}
	}
	i := len(pts) - 1
	for i > 0 && pts[i-1].Pct <= pts[i].Pct && pts[i].At-pts[i-1].At <= paceFreshS {
		i--
	}
	first := pts[i]
	span := last.At - first.At
	if span < paceMinSpanS {
		return paceProjection{Status: "insufficient_span"}
	}
	if last.Pct <= first.Pct {
		return paceProjection{Status: "flat"}
	}
	slope := (last.Pct - first.Pct) / (span / 3600)
	p := paceProjection{SlopePerHour: &slope}
	dry := last.At + (100-last.Pct)/slope*3600
	switch {
	case reset == 0:
		p.Status = "missing_reset"
	case dry <= float64(reset):
		t := secondsTime(dry)
		p.Status, p.RunsDryAt, p.Overdue = "runs_dry", &t, dry < now
	default:
		p.Status = "clears_reset"
	}
	return p
}

func secondsTime(s float64) time.Time {
	sec, frac := math.Modf(s)
	return time.Unix(int64(sec), int64(math.Round(frac*1e9))).UTC()
}

// meterLabel names a window by its scope and length: "5-hour", "weekly",
// "Fable weekly".
func meterLabel(sr usage.QuotaSeries) string {
	base := windowLabel(sr.DurationS)
	if sr.DurationS <= 0 {
		base = cleanLabel(sr.Meter, "window")
	}
	if sr.Scope != "" {
		return cleanLabel(sr.Scope, "model") + " " + base
	}
	return base
}

// limitsOf counts, per window, the reset cycles quota history holds and how
// many of them reached 100%.
func limitsOf(accounts []QuotaAccount) paceHistory {
	h := paceHistory{State: "unavailable", Meters: []paceHits{}}
	idx := map[string]int{}
	var since float64
	for _, a := range accounts {
		for _, sr := range a.Series {
			if len(sr.Samples) == 0 {
				continue
			}
			label := meterLabel(sr)
			i, ok := idx[label]
			if !ok {
				i = len(h.Meters)
				idx[label] = i
				h.Meters = append(h.Meters, paceHits{Label: label})
			}
			h.Meters[i].Cycles++
			for _, s := range sr.Samples {
				if since == 0 || s.At < since {
					since = s.At
				}
			}
			for _, s := range sr.Samples {
				if s.Pct >= 100 {
					h.Meters[i].Hits++
					break
				}
			}
		}
	}
	if len(h.Meters) > 0 {
		t := secondsTime(since)
		h.State, h.Since = "observed", &t
	}
	sort.Slice(h.Meters, func(i, j int) bool { return h.Meters[i].Label < h.Meters[j].Label })
	return h
}
