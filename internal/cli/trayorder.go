package cli

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/trayview"
)

// The dashboard's Best order starts with the active Claude account and the
// engine's explicit ranking. Rows outside that ranking use rankCandidates'
// quota and availability groups. Codex and Agy retain the state document's order.
func trayAccountOrder(st trayview.State, now time.Time) (claude, codex, agy []map[string]any) {
	positions := make(map[string]int)
	var quarantine map[string]any
	if st.Auto != nil {
		for i, number := range st.Auto.Ranking {
			positions[number] = i
		}
		quarantine = st.Auto.Quarantine
		if nested, ok := quarantine["quarantine"].(map[string]any); ok {
			quarantine = nested
		}
	}
	strategy, _ := trayEngineSetting(st, "autoswitch.strategy").(string)
	soonest := strategy == "" || strategy == "soonest-reset"
	bar := func(key string, fallback float64) float64 {
		if value, ok := pctOf(trayEngineSetting(st, "autoswitch."+key)); ok && !math.IsNaN(value) && value != 0 {
			return value
		}
		return fallback
	}
	bars := [3]float64{bar("sevenDayThreshold", 97), bar("modelThreshold", 95), bar("fiveHourThreshold", 85)}
	ranks := make(map[int]trayRowRank)
	for _, row := range st.Accounts {
		switch rowProvider(row) {
		case trayview.ProviderCodex:
			codex = append(codex, row)
			continue
		case trayview.ProviderAgy:
			agy = append(agy, row)
			continue
		case trayview.ProviderClaude:
		default:
			continue
		}
		claude = append(claude, row)
		num := rowNumber(row)
		pos, placed := positions[num]
		_, held := quarantine[num]
		var rank trayRowRank
		switch {
		case boolOf(row["isActive"]):
			rank.group = trayActive
		case !boolOf(row["rotationEligible"]):
			rank.group = trayIneligible
		case placed:
			rank.group, rank.position = trayEngineRanked, pos
		case held:
			rank.group = trayQuarantined
		default:
			rank = trayUsageRank(row, accountModels(st, row), bars, soonest, now)
		}
		ranks[rowNumberInt(row)] = rank
	}
	slices.SortFunc(claude, func(a, b map[string]any) int {
		i, j := rowNumberInt(a), rowNumberInt(b)
		x, y := ranks[i], ranks[j]
		return cmp.Or(cmp.Compare(x.group, y.group), cmp.Compare(x.position, y.position),
			cmp.Compare(x.readyAt, y.readyAt), cmp.Compare(x.renewal, y.renewal),
			slices.Compare(x.pcts[:], y.pcts[:]), cmp.Compare(i, j))
	})
	return claude, codex, agy
}

func trayEngineSetting(st trayview.State, key string) any {
	if st.Auto != nil && st.Auto.Running {
		if value := st.Auto.Settings[key]; value != nil && value != "" {
			return value
		}
	}
	for _, s := range st.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return nil
}

const (
	trayActive = iota
	trayEngineRanked
	trayAvailable
	trayUnknownRenewal
	trayOverThreshold
	trayFullSoon
	trayFull
	trayQuarantined
	trayUsageError
	trayUnknownUsage
	trayIneligible
)

type trayRowRank struct {
	group, position  int
	readyAt, renewal int64
	pcts             [3]float64 // week, counted model, burst
}

func trayUsageRank(row map[string]any, models []string, bars [3]float64, soonest bool, now time.Time) trayRowRank {
	switch row["usageStatus"] {
	case "token_expired", "api_key", "relogin_required", "no_credentials":
		return trayRowRank{group: trayUsageError}
	}
	if defaultLoginIs(row, "ended") {
		return trayRowRank{group: trayUsageError}
	}
	if data, _ := row["usage"].(map[string]any); data == nil {
		return trayRowRank{group: trayUnknownUsage}
	}

	required := make(map[string]bool, len(models))
	for _, model := range models {
		if name := strings.ToLower(strings.TrimSpace(model)); name != "" {
			required[name] = false
		}
	}
	var rank trayRowRank
	var has [3]bool
	var renewal, readyAt time.Time
	var full, uncertainReset, over bool
	for _, w := range windowsOf(row, nil) {
		if math.IsNaN(w.pct) {
			continue
		}
		axis := trayview.ClassOf(w.label)
		if axis == trayview.ClassModel {
			name := strings.ToLower(w.label)
			if _, counts := required[name]; !counts {
				continue
			}
			required[name] = true
		}
		if !has[axis] || w.pct > rank.pcts[axis] {
			rank.pcts[axis], has[axis] = w.pct, true
		}
		reset, _ := time.Parse(time.RFC3339Nano, w.reset)
		if axis != trayview.ClassSession && reset.After(renewal) {
			renewal = reset
		}
		over = over || w.pct >= bars[axis]
		if w.pct >= 100 {
			full = true
			uncertainReset = uncertainReset || !reset.After(now)
			if reset.After(readyAt) {
				readyAt = reset
			}
		}
	}
	for _, reported := range required {
		if !reported {
			return trayRowRank{group: trayUsageError}
		}
	}
	if !has[trayview.ClassWeek] {
		switch {
		case has[trayview.ClassModel]:
			rank.pcts[trayview.ClassWeek] = rank.pcts[trayview.ClassModel]
		case has[trayview.ClassSession]:
			rank.pcts[trayview.ClassWeek] = rank.pcts[trayview.ClassSession]
		default:
			return trayRowRank{group: trayUnknownUsage}
		}
	}
	switch {
	case full && !uncertainReset && readyAt.Sub(now) < 5*time.Hour:
		rank.group, rank.readyAt = trayFullSoon, readyAt.UnixMilli()
	case full:
		rank.group = trayFull
	case over:
		rank.group = trayOverThreshold
	case soonest && renewal.IsZero():
		rank.group = trayUnknownRenewal
	default:
		rank.group = trayAvailable
	}
	if soonest && (full || rank.group == trayAvailable) {
		rank.renewal = math.MaxInt64
		if !renewal.IsZero() {
			rank.renewal = renewal.UnixMilli()
		}
	}
	return rank
}
