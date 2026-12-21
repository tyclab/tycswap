//go:build linux

// Package spend reads Claude Code, Codex and agy transcripts on this box (and,
// when TYCSWAP_SPEND_ARCHIVE_DIR names one, a replicated archive of them) into
// token counts per session, model, project and second (15-minute slot past
// ExactSeconds). Tokens are the ones the clients recorded: nothing here is
// priced or billed.
package spend

import (
	"slices"
	"sort"
	"strings"
	"time"
)

// Providers.
const (
	Claude = "claude"
	Codex  = "codex"
	Agy    = "agy"
)

// Model labels that are not a provider's model name.
const (
	ModelRedacted     = "Redacted"
	ModelUnknown      = "(unknown)"
	ModelCompaction   = "compaction"
	ModelUnclassified = "Unclassified"
	ProjectUnknown    = "(unknown)"
)

// SlotSeconds is the width of a time slot. A quarter hour keeps every local
// day boundary exact: all UTC offsets in use are whole quarter hours.
const SlotSeconds = 900

// ExactSeconds is how far back from a scan slices stay to the second: two
// days and a slot, so a rolling 24 hours and the 24 hours before it, cut at
// any instant from the scan on, never split a slot.
const ExactSeconds = 2*86400 + SlotSeconds

// Session is one conversation's counted tokens. ID is the conversation's own
// identifier (a session or agent id, a rollout name, an agy conversation id).
type Session struct {
	Provider   string `json:"provider"`
	ID         string `json:"id"`
	Parent     string `json:"parent,omitempty"`
	Subagent   bool   `json:"subagent,omitempty"`
	AutoReview bool   `json:"autoReview,omitempty"`
	// CacheWriteUnreported marks a provider that reports no cache-write figure:
	// its zero is not a measurement.
	CacheWriteUnreported bool    `json:"cacheWriteUnreported,omitempty"`
	First                int64   `json:"first"`
	Last                 int64   `json:"last"`
	Canceled             int     `json:"canceled,omitempty"`
	Errored              int     `json:"errored,omitempty"`
	Unmeasured           int     `json:"unmeasured,omitempty"`
	Slices               []Slice `json:"slices"`
}

// Slice is the tokens of one session in one slot, model and project. Slot
// is the slot's start, or with Exact the second its tokens were recorded.
type Slice struct {
	Slot       int64  `json:"t"`
	Exact      bool   `json:"x,omitempty"`
	Model      string `json:"m"`
	Project    string `json:"p"`
	Input      int64  `json:"i,omitempty"`
	CacheWrite int64  `json:"w,omitempty"`
	CacheRead  int64  `json:"r,omitempty"`
	Output     int64  `json:"o,omitempty"`
}

// Total is the slice's four components summed.
func (s Slice) Total() int64 { return s.Input + s.CacheWrite + s.CacheRead + s.Output }

// RateLimit is one rate_limits observation a Codex transcript recorded.
type RateLimit struct {
	At        int64   `json:"t"`
	LimitID   string  `json:"limit,omitempty"`
	Reached   string  `json:"reached,omitempty"`
	Primary   *Window `json:"primary,omitempty"`
	Secondary *Window `json:"secondary,omitempty"`
}

// Window is one observed rate-limit window.
type Window struct {
	UsedPct       float64 `json:"pct"`
	WindowMinutes int64   `json:"minutes,omitempty"`
	ResetsAt      int64   `json:"resetsAt,omitempty"`
}

// RootStatus is one logical source root: its name, never its path.
type RootStatus struct {
	Name    string `json:"name"`
	Archive bool   `json:"archive,omitempty"`
	Present bool   `json:"present"`
	// Unreadable: the root, or a folder in it, could not be read this scan.
	Unreadable bool `json:"unreadable,omitempty"`
	Files      int  `json:"files"`
}

// Coverage says what a snapshot was read from and how old it is.
type Coverage struct {
	LogicalRoots      []RootStatus `json:"logicalRoots"`
	ArchiveConfigured bool         `json:"archiveConfigured"`
	ArchivePresent    bool         `json:"archivePresent"`
	DateFrom          time.Time    `json:"dateFrom"`
	DateTo            time.Time    `json:"dateTo"`
	LastScanAt        time.Time    `json:"lastScanAt"`
	LastAttemptAt     time.Time    `json:"lastAttemptAt"`
	AgeSeconds        float64      `json:"ageSeconds"`
	Refreshing        bool         `json:"refreshing"`
	SkippedLines      int          `json:"skippedLines"`
	SkippedFiles      int          `json:"skippedFiles"`
	Quarantined       int          `json:"quarantined"`
	AmbiguousForks    int          `json:"ambiguousForks"`
	LastError         string       `json:"lastError,omitempty"`
	// Partial counts conversations counted while a copy's root could not be
	// read: they keep at least their last counts.
	Partial int `json:"partial"`
}

// Snapshot is the counted transcripts as of Coverage.LastScanAt.
type Snapshot struct {
	HasData    bool        `json:"hasData"`
	Sessions   []Session   `json:"sessions"`
	RateLimits []RateLimit `json:"rateLimits"`
	Coverage   Coverage    `json:"coverage"`
}

// ModelFamily names the family a model's tokens are shown under. A
// claude-mythos-* model is always Mythos, never folded into another family.
func ModelFamily(provider, model string) string {
	m := strings.ToLower(model)
	switch {
	case model == ModelRedacted, model == ModelUnknown, model == ModelCompaction, model == ModelUnclassified:
		return model
	case strings.HasPrefix(m, "claude-mythos-"):
		return "Mythos"
	case provider != Claude:
		return "Other"
	case strings.Contains(m, "opus"):
		return "Opus"
	case strings.Contains(m, "fable"):
		return "Fable"
	case strings.Contains(m, "sonnet"):
		return "Sonnet"
	case strings.Contains(m, "haiku"):
		return "Haiku"
	}
	return "Other"
}

// SeriesOther is the series the models beyond a chart's limit share.
const SeriesOther = "Other"

// ModelSeries names a chart's model series from tokens per model: Mythos and
// Redacted models always have their own, the largest others fill up to limit,
// and the rest share SeriesOther. Ties order by name.
func ModelSeries(tokens map[string]int64, limit int) []string {
	models := make([]string, 0, len(tokens))
	for m := range tokens {
		models = append(models, m)
	}
	sort.Slice(models, func(i, j int) bool {
		if tokens[models[i]] != tokens[models[j]] {
			return tokens[models[i]] > tokens[models[j]]
		}
		return models[i] < models[j]
	})
	var named []string
	for _, m := range models {
		if f := ModelFamily(Claude, m); f == "Mythos" || m == ModelRedacted {
			named = append(named, m)
		}
	}
	for _, m := range models {
		if len(named) >= limit {
			break
		}
		if !slices.Contains(named, m) {
			named = append(named, m)
		}
	}
	out := make([]string, 0, len(named)+1)
	for _, m := range models {
		if slices.Contains(named, m) {
			out = append(out, m)
		}
	}
	if len(out) < len(models) {
		out = append(out, SeriesOther)
	}
	return out
}

func slotOf(ts int64) int64 { return ts - ((ts%SlotSeconds)+SlotSeconds)%SlotSeconds }

// parseTime reads an RFC 3339 timestamp into unix seconds; ok is false
// without one.
func parseTime(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0, false
	}
	return t.Unix(), true
}

func redacted(s string) bool { return strings.HasPrefix(s, "[REDACTED:") }

// modelLabel is a recorded model name as it is counted: a redacted name is
// Redacted, an empty one unknown.
func modelLabel(s string) string {
	switch {
	case s == "":
		return ModelUnknown
	case redacted(s):
		return ModelRedacted
	}
	return s
}

// sliceKey identifies one slice of a session while it is built.
type sliceKey struct {
	slot           int64
	exact          bool
	model, project string
}

func keyOf(sl Slice) sliceKey { return sliceKey{sl.Slot, sl.Exact, sl.Model, sl.Project} }

// sessionBuilder sums tokens into a session's slices.
type sessionBuilder struct {
	s      Session
	slices map[sliceKey]*Slice
}

func newSessionBuilder(provider, id string) *sessionBuilder {
	return &sessionBuilder{s: Session{Provider: provider, ID: id}, slices: map[sliceKey]*Slice{}}
}

func (b *sessionBuilder) add(ts int64, model, project string, in, cw, cr, out int64) {
	if in == 0 && cw == 0 && cr == 0 && out == 0 {
		return
	}
	b.seen(ts)
	k := sliceKey{ts, true, model, project}
	sl := b.slices[k]
	if sl == nil {
		sl = &Slice{Slot: ts, Exact: true, Model: model, Project: project}
		b.slices[k] = sl
	}
	sl.Input += in
	sl.CacheWrite += cw
	sl.CacheRead += cr
	sl.Output += out
}

func (b *sessionBuilder) seen(ts int64) {
	if b.s.First == 0 || ts < b.s.First {
		b.s.First = ts
	}
	if ts > b.s.Last {
		b.s.Last = ts
	}
}

// done returns the session, or ok false when it counted nothing.
func (b *sessionBuilder) done() (Session, bool) {
	if len(b.slices) == 0 && b.s.Canceled == 0 && b.s.Errored == 0 && b.s.Unmeasured == 0 {
		return Session{}, false
	}
	s := b.s
	m := make(map[sliceKey]Slice, len(b.slices))
	for k, sl := range b.slices {
		m[k] = *sl
	}
	s.Slices = sortedSlices(m)
	return s, true
}

// sortedSlices lists slices by slot, model and project.
func sortedSlices(m map[sliceKey]Slice) []Slice {
	out := make([]Slice, 0, len(m))
	for _, sl := range m {
		out = append(out, sl)
	}
	sort.Slice(out, func(i, j int) bool {
		a, c := out[i], out[j]
		if a.Slot != c.Slot {
			return a.Slot < c.Slot
		}
		if a.Exact != c.Exact {
			return !a.Exact
		}
		if a.Model != c.Model {
			return a.Model < c.Model
		}
		return a.Project < c.Project
	})
	return out
}

// exactFrom is the first second a scan at now keeps exact: a slot start, so
// no slot holds both exact and slotted tokens.
func exactFrom(now time.Time) int64 { return slotOf(now.Unix()) - ExactSeconds }

// coarsen folds a conversation's exact slices older than from into their
// slots. It returns g itself when nothing is that old, else a copy: the
// published snapshot may still share g's slices.
func coarsen(g *groupResult, from int64) *groupResult {
	if g == nil {
		return nil
	}
	old := func(sl Slice) bool { return sl.Exact && sl.Slot < from }
	if !slices.ContainsFunc(g.Sessions, func(se Session) bool { return slices.ContainsFunc(se.Slices, old) }) {
		return g
	}
	c := *g
	c.Sessions = make([]Session, len(g.Sessions))
	for i, se := range g.Sessions {
		c.Sessions[i] = se
		if !slices.ContainsFunc(se.Slices, old) {
			continue
		}
		m := map[sliceKey]Slice{}
		for _, sl := range se.Slices {
			if old(sl) {
				sl.Slot, sl.Exact = slotOf(sl.Slot), false
			}
			k := keyOf(sl)
			sum := m[k]
			sum.Slot, sum.Exact, sum.Model, sum.Project = sl.Slot, sl.Exact, sl.Model, sl.Project
			sum.Input += sl.Input
			sum.CacheWrite += sl.CacheWrite
			sum.CacheRead += sl.CacheRead
			sum.Output += sl.Output
			m[k] = sum
		}
		c.Sessions[i].Slices = sortedSlices(m)
	}
	return &c
}
