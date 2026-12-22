//go:build linux

// Read model, records, and the due-candidate selector for the usage table.
//
// Implements FetchRecord, UsageEntry + methods, due_candidate, with_sentinel. LastGood is a map[string]any
// (never a typed struct, for round-trip fidelity); DecisionValue returns the union
// dict|sentinel|nil as any.
package usage

import (
	"sort"

	"github.com/tyclab/tycswap/internal/oauth"
)

// Identity is the (email, organizationUuid) a slot number currently maps to
// (Identity = tuple[str, str]).
type Identity struct {
	Email   string
	OrgUUID string
}

// Exactly one shape: success (Usage may be nil), failure (Error, optional RetryAfterS) or skip (Sentinel and/or SkipReason; only the reason is persisted).
type FetchRecord struct {
	Usage map[string]any
	// Meters are the windows as the provider reported them, for quota history.
	Meters      []oauth.Meter
	Error       string
	RetryAfterS *float64
	Sentinel    string
	SkipReason  string
	// OtherLogin: the account's Fable or Mythos login was asked, not its default one.
	OtherLogin bool
}

// UsageEntry is the read model of one account's usage state at collect time. Sentinel is the collector's live overlay (never persisted); AgeS and
// TrustExtended are computed at snapshot time. Empty-string Sentinel/LastError
// and nil pointers stand in for Python's None.
type UsageEntry struct {
	Sentinel string
	LastGood map[string]any
	// LastGoodMeters are the windows the last successful fetch reported.
	LastGoodMeters      []oauth.Meter
	FetchedAt           *float64
	AgeS                *float64
	LastAttemptAt       *float64
	ConsecutiveFailures int
	LastError           string
	BackoffUntil        *float64
	NextPollAt          *float64
	PollIntervalS       *float64
	Last429At           *float64
	AuthDeadStrikes     int
	TrustExtended       bool
	SkipReason          string
	SkipAt              *float64
	// OtherLogin is the collector's overlay that another login of the account
	// reads its usage: Sentinel is then the rejected default login's state.
	OtherLogin bool
}

// Fresh reports whether lastGood is younger than ttl. Callers pass
// ServeTTLS for the default freshness floor.
func (e UsageEntry) Fresh(now, ttl float64) bool {
	return e.FetchedAt != nil && (now-*e.FetchedAt) <= ttl
}

// InBackoff reports whether the entry is inside its failure backoff window.
func (e UsageEntry) InBackoff(now float64) bool {
	return e.BackoffUntil != nil && now < *e.BackoffUntil
}

// Claimed reports whether a collector stamped this entry within CLAIM_TTL_S (a
// fetch may be in flight).
func (e UsageEntry) Claimed(now float64) bool {
	return e.LastAttemptAt != nil && (now-*e.LastAttemptAt) < ClaimTTLS
}

// TokenDead reports whether the credential's refresh-token lineage is provably
// dead (invalid_grant recurred AUTH_DEAD_STRIKES times without a success).
func (e UsageEntry) TokenDead() bool {
	return e.AuthDeadStrikes >= AuthDeadStrikes
}

// AccountReading is e for a reader of the account's Fable or Mythos login,
// which a rejection of its default login says nothing about.
func (e UsageEntry) AccountReading() UsageEntry {
	e.AuthDeadStrikes = 0
	if e.OtherLogin {
		e.Sentinel, e.SkipReason, e.SkipAt = "", "", nil
	}
	return e
}

// ReadWithOtherLogin: LastGood is the account's usage to show beside the default
// login's rejection. It can be older than that while no other login's read worked yet.
func (e UsageEntry) ReadWithOtherLogin() bool {
	return e.OtherLogin && e.LastGood != nil && !permanentAuthErrors[e.LastError]
}

// DecisionValue returns the dict|sentinel|nil value switch decisions run on. Sentinel wins; else lastGood while recent enough to trust
// (<= STALE_OK_S, or TrustExtended); else nil.
func (e UsageEntry) DecisionValue() any {
	if e.Sentinel != "" {
		return e.Sentinel
	}
	if e.LastGood != nil && e.AgeS != nil && (*e.AgeS <= StaleOKS || e.TrustExtended) {
		return e.LastGood
	}
	return nil
}

// Failure is the error the newest fetch attempt ended in, or "" when that
// attempt succeeded or none is recorded. LastGood is then older than the
// attempt, so a display names the failure instead of calling it current.
func (e UsageEntry) Failure() string {
	if e.ConsecutiveFailures > 0 {
		return e.LastError
	}
	return ""
}

// ShownValue is DecisionValue for a surface that names Failure itself: the
// sentinel a fetching pass overlays for its own failed request is dropped, so
// that pass shows what every later pass of the backoff shows.
func (e UsageEntry) ShownValue() any {
	if e.Sentinel != "" && e.Sentinel == e.Failure() {
		e.Sentinel = ""
	}
	return e.DecisionValue()
}

// WithSentinel overlays a derived sentinel state on a stored entry (read model
// only). An empty sentinel returns the entry unchanged.
func WithSentinel(entry UsageEntry, sentinel string) UsageEntry {
	if sentinel == "" {
		return entry
	}
	entry.Sentinel = sentinel
	return entry
}

func DueCandidate(candidates []string, entries map[string]UsageEntry, now float64) string {
	type dueRow struct {
		rank      int
		fetchedAt float64
		num       string
	}
	var due []dueRow
	for _, num := range candidates {
		entry, present := entries[num]
		if !present {
			due = append(due, dueRow{0, 0.0, num})
			continue
		}
		if entry.Sentinel != "" {
			continue
		}
		if entry.TokenDead() {
			continue
		}
		if entry.InBackoff(now) {
			continue
		}
		if entry.NextPollAt != nil && now < *entry.NextPollAt &&
			entry.FetchedAt != nil && now-*entry.FetchedAt < ParkCapS {
			continue
		}
		if entry.FetchedAt == nil {
			due = append(due, dueRow{0, 0.0, num})
		} else {
			due = append(due, dueRow{1, *entry.FetchedAt, num})
		}
	}
	if len(due) == 0 {
		return ""
	}
	sort.Slice(due, func(i, j int) bool {
		a, b := due[i], due[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.fetchedAt != b.fetchedAt {
			return a.fetchedAt < b.fetchedAt
		}
		return a.num < b.num
	})
	return due[0].num
}

// meterRows is how a fetch's meters are stored beside its lastGood: the
// windows as reported, for readers that need the reading itself.
func meterRows(ms []oauth.Meter) []any {
	out := make([]any, 0, len(ms))
	for _, m := range ms {
		out = append(out, map[string]any{"name": m.Name, "scope": m.Scope, "durationS": m.DurationS, "pct": m.Pct, "resetsAt": m.ResetsAt})
	}
	return out
}

func metersOf(v any) []oauth.Meter {
	rows, _ := v.([]any)
	var out []oauth.Meter
	for _, r := range rows {
		m, _ := r.(map[string]any)
		name, _ := m["name"].(string)
		pct, ok := m["pct"].(float64)
		if name == "" || !ok {
			continue
		}
		scope, _ := m["scope"].(string)
		dur, _ := m["durationS"].(float64)
		ra, _ := m["resetsAt"].(string)
		out = append(out, oauth.Meter{Name: name, Scope: scope, DurationS: dur, Pct: pct, ResetsAt: ra})
	}
	return out
}
