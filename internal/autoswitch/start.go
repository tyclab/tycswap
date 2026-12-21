//go:build linux

package autoswitch

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/usage"
)

type StartSnapshot struct {
	Current  string
	IdleOpus bool
	// ReservedRank orders an idle Opus start's candidates.
	ReservedRank func(string) int
	Candidates   []string
	Entries      map[string]usage.UsageEntry
	Settings     settings.AutoSwitchSettings
}

// StartLoginHasRoom reports whether num ranks below its limits by start's
// ranking: a session can start on it and stay.
func StartLoginHasRoom(snap StartSnapshot, num string, now time.Time) bool {
	ranked := rankStartTargets([]string{num}, snap.Entries, snap.Settings, settings.ParseModelNames(snap.Settings.Model), now)
	return len(ranked) == 1 && ranked[0].tier != startAtLimit
}

// Start's tiers: below every counted bar, room (unknown, or over a bar and
// below 100 %), at a limit.
const (
	startBelowBars = iota
	startRoom
	startAtLimit
)

type startTarget struct {
	num          string
	tier         int
	known        bool
	room         float64
	reset        *float64
	spentPremium bool
}

// rankStartTargets ranks cached candidates by tier and binding utilization,
// read as of now like the engine's; stable ties keep sequence
// order, which alone orders the logins at a limit.
func rankStartTargets(candidates []string, entries map[string]usage.UsageEntry, set settings.AutoSwitchSettings, models []string, now time.Time) []startTarget {
	return orderStartTargets(candidates, entries, set, models, now, startOrder{})
}

type startOrder struct {
	soonestBinding, idleOpus bool
	family                   string
}

func (s StartSnapshot) rank(candidates, models []string, now time.Time) []startTarget {
	order := startOrder{idleOpus: s.IdleOpus, soonestBinding: s.IdleOpus && s.Settings.Strategy == "soonest-reset"}
	ranked := orderStartTargets(candidates, s.Entries, s.Settings, models, now, order)
	if s.IdleOpus && s.ReservedRank != nil {
		// The accounts kept back (above RankReserved) follow the others by
		// rank, before the logins at a limit; among the others the bar tier
		// decides before the rank, as the engine orders.
		key := func(row startTarget) [3]int {
			if row.tier == startAtLimit {
				return [3]int{RankOverShare + 1}
			}
			rank := s.ReservedRank(row.num)
			return [3]int{max(rank, RankReserved), row.tier, rank}
		}
		sort.SliceStable(ranked, func(i, j int) bool {
			a, b := key(ranked[i]), key(ranked[j])
			return slices.Compare(a[:], b[:]) < 0
		})
	}
	return ranked
}

func orderStartTargets(candidates []string, entries map[string]usage.UsageEntry, set settings.AutoSwitchSettings, models []string, now time.Time, order startOrder) []startTarget {
	values := decisionValuesAt(entries, now)
	required := requiredModels(models)
	var ranked []startTarget
	for _, num := range candidates {
		if entries[num].TokenDead() || !hasRequiredModels(values[num], required) {
			continue
		}
		value := usageDict(values[num])
		applicable := models
		spent := false
		if order.idleOpus {
			applicable, spent = opusQuota(value, models)
		} else if order.family != "" {
			applicable = oauth.FamilyWindows(oauth.NewUsage(value), order.family)
		}
		h := usage.AccountHeadroomByClass(value, applicable)
		room := h.Binding()
		row := startTarget{num: num, tier: startRoom, known: room != nil}
		if room != nil {
			row.room = *room
			row.spentPremium = spent
			if order.soonestBinding {
				row.reset = bindingWindowReset(value, applicable, *room)
			}
			if *room <= 0 {
				row.tier = startAtLimit
			} else if belowEveryBar(h, set) {
				row.tier = startBelowBars
			}
		}
		ranked = append(ranked, row)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		if a.tier == startAtLimit {
			return false
		}
		if a.known != b.known {
			return a.known
		}
		if a.spentPremium != b.spentPremium {
			return a.spentPremium
		}
		if (a.reset == nil) != (b.reset == nil) {
			return a.reset != nil
		}
		if a.reset != nil && *a.reset != *b.reset {
			return *a.reset < *b.reset
		}
		return a.room > b.room
	})
	return ranked
}

// A below-threshold Opus session can use an earlier reset while both logins
// still have room. Require a known, strictly earlier binding reset, so ties
// and missing telemetry leave the current login alone.
func (e *Engine) earlierOpusTarget(current string, entries map[string]usage.UsageEntry, set settings.AutoSwitchSettings, quarantined map[string]bool) string {
	candidates := slices.DeleteFunc(slices.Clone(e.sw.SwitchableAccountNumbers()), func(num string) bool {
		return num != current && (quarantined[num] || e.isReserved(num) || !e.servesAccount(num) || e.sw.AccountKindFor(num) != "oauth")
	})
	rows := orderStartTargets(candidates, entries, set, e.models, e.clk.Now(), startOrder{soonestBinding: true, idleOpus: true})
	var source *startTarget
	for i := range rows {
		if rows[i].num == current {
			source = &rows[i]
			break
		}
	}
	if source == nil || source.reset == nil || source.tier != startBelowBars {
		return ""
	}
	for _, row := range rows {
		if row.tier == startBelowBars && row.reset != nil && *row.reset < *source.reset && (!source.spentPremium || row.spentPremium) {
			return row.num
		}
	}
	return ""
}

// A missing premium window provides no evidence its quota is spent.
func opusQuota(value map[string]any, models []string) ([]string, bool) {
	u := oauth.NewUsage(value)
	if u == nil {
		return models, false
	}
	models = slices.Clone(models)
	spent, hasRoom := false, false
	for _, window := range u.Scoped {
		name := strings.ToLower(window.Name)
		switch {
		case strings.Contains(name, "opus"):
			models = append(models, window.Name)
		case strings.Contains(name, "fable"), strings.Contains(name, "mythos"):
			spent = spent || window.Pct >= 100
			hasRoom = hasRoom || window.Pct < 100
		}
	}
	return models, spent && !hasRoom
}

// A tie in remaining room lasts until all equally binding windows have reset.
func bindingWindowReset(value map[string]any, models []string, room float64) *float64 {
	var latest *float64
	for _, window := range oauth.RelevantWindows(oauth.NewUsage(value), models) {
		if 100-window.Pct != room {
			continue
		}
		reset := parseResetTS(window.ResetsAt)
		if reset == nil {
			return nil
		}
		if latest == nil || *reset > *latest {
			latest = reset
		}
	}
	return latest
}

// StartTargets is start's ranking without the logins at a limit: the move
// off a dead live Fable login ranks its pool by it.
func StartTargets(candidates []string, entries map[string]usage.UsageEntry, set settings.AutoSwitchSettings, models []string, now time.Time) []string {
	return startTargetsWithRoom(rankStartTargets(candidates, entries, set, models, now))
}

// InitialPlacementTargets orders independently signed-in candidates for a new native session.
func InitialPlacementTargets(candidates []string, entries map[string]usage.UsageEntry, set settings.AutoSwitchSettings, family string, now time.Time) []string {
	return startTargetsWithRoom(initialPlacementRows(candidates, entries, set, family, now))
}

func KnownRoomTargets(candidates []string, entries map[string]usage.UsageEntry, set settings.AutoSwitchSettings, family string, now time.Time) []string {
	rows := initialPlacementRows(candidates, entries, set, family, now)
	return startTargetsWithRoom(slices.DeleteFunc(rows, func(r startTarget) bool { return !r.known }))
}

func initialPlacementRows(candidates []string, entries map[string]usage.UsageEntry, set settings.AutoSwitchSettings, family string, now time.Time) []startTarget {
	return orderStartTargets(candidates, entries, set, nil, now, startOrder{soonestBinding: set.Strategy == "soonest-reset", family: family})
}

func startTargetsWithRoom(rows []startTarget) []string {
	result := []string{}
	for _, row := range rows {
		if row.tier != startAtLimit {
			result = append(result, row.num)
		}
	}
	return result
}

// NotKnownAtALimit is candidates, in their order, less those whose cached
// usage, read as of now, shows a limit reached: the move off a dead live
// Fable login takes an account whose usage is not read yet before one known
// to be full when start's ranking names none.
func NotKnownAtALimit(candidates []string, entries map[string]usage.UsageEntry, models []string, now time.Time) []string {
	values := decisionValuesAt(entries, now)
	var out []string
	for _, num := range candidates {
		if room := usage.AccountHeadroomByClass(usageDict(values[num]), models).Binding(); room == nil || *room > 0 {
			out = append(out, num)
		}
	}
	return out
}
