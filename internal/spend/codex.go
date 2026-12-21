//go:build linux

package spend

import (
	"bytes"
	"encoding/json"
	"math"
	"sort"
	"time"
)

type codexLine struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type codexMeta struct {
	ID                  string          `json:"id"`
	Cwd                 string          `json:"cwd"`
	Source              json.RawMessage `json:"source"`
	ThreadSource        string          `json:"thread_source"`
	ParentThreadID      string          `json:"parent_thread_id"`
	HistoryStartOrdinal *int            `json:"subagent_history_start_ordinal"`
}

type codexTurn struct {
	Model string `json:"model"`
	Cwd   string `json:"cwd"`
}

type codexTokenCount struct {
	Type string `json:"type"`
	Info *struct {
		Total *struct {
			Input     count `json:"input_tokens"`
			Cached    count `json:"cached_input_tokens"`
			Output    count `json:"output_tokens"`
			Reasoning count `json:"reasoning_output_tokens"`
		} `json:"total_token_usage"`
	} `json:"info"`
	RateLimits *struct {
		LimitID   string      `json:"limit_id"`
		Reached   *string     `json:"rate_limit_reached_type"`
		Primary   *codexLimit `json:"primary"`
		Secondary *codexLimit `json:"secondary"`
	} `json:"rate_limits"`
}

type codexLimit struct {
	UsedPercent   *float64 `json:"used_percent"`
	WindowMinutes *float64 `json:"window_minutes"`
	ResetsAt      *float64 `json:"resets_at"`
}

// codexEvent is one token_count total: the session's running sum when the
// line was written, in input, cached input, output, reasoning order.
type codexEvent struct {
	line  int
	ts    int64
	stamp string
	tot   [4]int64
	valid bool
	model string
	cwd   string
}

type codexLimitObs struct {
	line  int
	stamp string
	rl    RateLimit
}

// codexFacts is what one Codex rollout copy holds.
type codexFacts struct {
	metaSeen   bool
	id         string
	hist       int
	subagent   bool
	autoReview bool
	parent     string
	model, cwd string
	events     []codexEvent
	limits     []codexLimitObs
}

func (f *codexFacts) line(idx int, b []byte, skipped *int) {
	isCount := bytes.Contains(b, []byte(`"token_count"`))
	isTurn := bytes.Contains(b, []byte(`"turn_context"`))
	isMeta := !f.metaSeen && bytes.Contains(b, []byte(`"session_meta"`))
	if !isCount && !isTurn && !isMeta {
		return
	}
	var l codexLine
	if err := json.Unmarshal(b, &l); err != nil {
		*skipped++
		return
	}
	switch l.Type {
	case "session_meta":
		// A subagent's rollout repeats its parent's meta after its own: only
		// the first is this rollout's.
		if f.metaSeen {
			return
		}
		var m codexMeta
		if json.Unmarshal(l.Payload, &m) != nil {
			*skipped++
			return
		}
		f.metaSeen = true
		f.id = m.ID
		f.cwd = m.Cwd
		var src struct {
			Subagent json.RawMessage `json:"subagent"`
		}
		if json.Unmarshal(m.Source, &src) == nil && len(src.Subagent) > 0 {
			f.subagent = true
			var sub struct {
				Other string `json:"other"`
			}
			_ = json.Unmarshal(src.Subagent, &sub)
			f.autoReview = sub.Other == "guardian"
		}
		f.autoReview = f.autoReview || m.ThreadSource == "guardian_review"
		f.parent = m.ParentThreadID
		if m.HistoryStartOrdinal != nil && *m.HistoryStartOrdinal > 0 {
			f.hist = *m.HistoryStartOrdinal
		}
	case "turn_context":
		var t codexTurn
		if json.Unmarshal(l.Payload, &t) != nil {
			*skipped++
			return
		}
		if t.Model != "" {
			f.model = t.Model
		}
		if t.Cwd != "" {
			f.cwd = t.Cwd
		}
	case "event_msg":
		var tc codexTokenCount
		if json.Unmarshal(l.Payload, &tc) != nil {
			*skipped++
			return
		}
		if tc.Type != "token_count" {
			return
		}
		ts, ok := parseTime(l.Timestamp)
		if !ok {
			*skipped++
			return
		}
		if tc.RateLimits != nil && (tc.RateLimits.Primary != nil || tc.RateLimits.Secondary != nil) {
			rl := RateLimit{At: ts, LimitID: tc.RateLimits.LimitID,
				Primary: codexWindow(tc.RateLimits.Primary), Secondary: codexWindow(tc.RateLimits.Secondary)}
			if tc.RateLimits.Reached != nil {
				rl.Reached = *tc.RateLimits.Reached
			}
			f.limits = append(f.limits, codexLimitObs{line: idx, stamp: l.Timestamp, rl: rl})
		}
		if tc.Info == nil || tc.Info.Total == nil {
			return
		}
		t := tc.Info.Total
		e := codexEvent{line: idx, ts: ts, stamp: l.Timestamp, model: f.model, cwd: f.cwd,
			tot: [4]int64{t.Input.v, t.Cached.v, t.Output.v, t.Reasoning.v}}
		e.valid = t.Input.ok && t.Output.ok && (!t.Cached.set || t.Cached.ok) && (!t.Reasoning.set || t.Reasoning.ok) &&
			e.tot[1] <= e.tot[0] && e.tot[3] <= e.tot[2]
		f.events = append(f.events, e)
	}
}

func codexWindow(l *codexLimit) *Window {
	if l == nil || l.UsedPercent == nil || math.IsNaN(*l.UsedPercent) || math.IsInf(*l.UsedPercent, 0) {
		return nil
	}
	w := &Window{UsedPct: *l.UsedPercent}
	if l.WindowMinutes != nil && *l.WindowMinutes > 0 && *l.WindowMinutes < 1e7 {
		w.WindowMinutes = int64(*l.WindowMinutes)
	}
	if l.ResetsAt != nil && *l.ResetsAt > 0 && *l.ResetsAt < 253402300800 {
		w.ResetsAt = int64(*l.ResetsAt)
	}
	return w
}

// codexDelta is what one event adds over the session's validated running sum.
type codexDelta struct {
	add         [4]int64
	counted     bool
	quarantined bool
}

// codexDeltas walks a copy's totals in order. An invalid total, or one whose
// growth is impossible (more cached than input, more reasoning than output),
// is quarantined and does not become the baseline; if a later total grows
// from the quarantined one where it cannot from the baseline, the jump is
// dropped and counting goes on from there. The quarantined total repeated
// unchanged confirms nothing and is quarantined too. A total that shrinks
// starts a new baseline uncounted.
func codexDeltas(events []codexEvent) []codexDelta {
	out := make([]codexDelta, len(events))
	var base [4]int64
	var pending *[4]int64
	possible := func(from, to [4]int64) (d [4]int64, ok, shrank bool) {
		for i := range d {
			d[i] = to[i] - from[i]
			if d[i] < 0 {
				return d, false, true
			}
		}
		return d, d[1] <= d[0] && d[3] <= d[2], false
	}
	for i, e := range events {
		if !e.valid {
			out[i].quarantined = true
			continue
		}
		d, ok, shrank := possible(base, e.tot)
		switch {
		case ok:
			out[i] = codexDelta{add: d, counted: true}
			base, pending = e.tot, nil
		case shrank:
			base, pending = e.tot, nil
		case pending != nil:
			d2, ok2, _ := possible(*pending, e.tot)
			if ok2 && d2 != ([4]int64{}) {
				out[i] = codexDelta{add: d2, counted: true}
				base, pending = e.tot, nil
				continue
			}
			if ok2 {
				out[i].quarantined = true
				continue
			}
			out[i].quarantined = true
			p := e.tot
			pending = &p
		default:
			out[i].quarantined = true
			p := e.tot
			pending = &p
		}
	}
	return out
}

// sharedPrefix is how many leading token_count events two copies share,
// matched by line timestamp and totals, which the secret gate never rewrites.
func sharedPrefix(a, b []codexEvent) int {
	n := 0
	for n < len(a) && n < len(b) && a[n].stamp == b[n].stamp && a[n].tot == b[n].tot {
		n++
	}
	return n
}

// reconcileCodex counts one rollout from all its copies, best first. The
// first copy with totals counts its own events; every other copy (an older or
// newer copy of the same rollout, a parked diverged branch) counts only what
// follows the longest prefix it shares with a copy already counted. A branch
// that shares no event cannot be placed: it is flagged ambiguous and counts
// only its growth after its first total. Events before
// subagent_history_start_ordinal are the parent's history: they set the
// baseline and never count. The session is the thread its session_meta
// names, which a subagent's parent_thread_id joins; a rollout without one
// keeps its file name.
func reconcileCodex(id string, copies []*fileFacts, projects *projectNames) (Session, []RateLimit, int, int) {
	b := newSessionBuilder(Codex, id)
	b.s.CacheWriteUnreported = true
	var accepted [][]codexEvent
	quarantined, ambiguous := 0, 0
	limits := map[string]RateLimit{}
	named := false
	for _, c := range copies {
		f := c.codex
		if f == nil {
			continue
		}
		if !named && f.id != "" {
			b.s.ID, named = f.id, true
		}
		if f.subagent {
			b.s.Subagent, b.s.Parent = true, f.parent
		}
		b.s.AutoReview = b.s.AutoReview || f.autoReview
		own := sort.Search(len(f.events), func(i int) bool { return f.events[i].line >= f.hist })
		start := own
		if len(accepted) > 0 {
			k := 0
			for _, a := range accepted {
				k = max(k, sharedPrefix(a, f.events))
			}
			if k == 0 && len(f.events) > 0 {
				ambiguous++
				k = 1
			}
			start = max(start, k)
		}
		deltas := codexDeltas(f.events)
		for i := start; i < len(f.events); i++ {
			if deltas[i].quarantined {
				quarantined++
			}
			if !deltas[i].counted {
				continue
			}
			e, d := f.events[i], deltas[i].add
			b.add(e.ts, modelLabel(e.model), projects.label(e.cwd), d[0]-d[1], 0, d[1], d[2])
		}
		for _, e := range f.events[own:] {
			b.seen(e.ts)
		}
		for _, l := range f.limits {
			if l.line >= f.hist {
				k, _ := json.Marshal(l.rl)
				limits[l.stamp+"\x00"+string(k)] = l.rl
			}
		}
		if len(f.events) > 0 {
			accepted = append(accepted, f.events)
		}
	}
	rls := make([]RateLimit, 0, len(limits))
	for _, rl := range limits {
		rls = append(rls, rl)
	}
	sort.Slice(rls, func(i, j int) bool {
		if rls[i].At != rls[j].At {
			return rls[i].At < rls[j].At
		}
		a, _ := json.Marshal(rls[i])
		c, _ := json.Marshal(rls[j])
		return string(a) < string(c)
	})
	s, ok := b.done()
	if !ok && len(rls) > 0 {
		s, ok = b.s, true
	}
	return s, rls, quarantined, ambiguous
}

func unix(ts int64) time.Time {
	if ts == 0 {
		return time.Time{}
	}
	return time.Unix(ts, 0).UTC()
}
