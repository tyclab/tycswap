//go:build linux

package autoswitch

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/usage"
)

func TestStartTargets(t *testing.T) {
	set := settings.Default()
	entries := map[string]usage.UsageEntry{
		"1": dictEntry(usageOf(90, 30)), "2": nilEntry(),
		"3": dictEntry(usageOf(20, 30)), "4": dictEntry(usageOf(20, 30)),
		"5": dictEntry(usageOf(100, 0)), "6": dictEntry(usageOf(5, 10)),
	}
	got := StartTargets([]string{"1", "2", "3", "4", "5", "6"}, entries, set, nil, baseTime)
	if want := []string{"6", "3", "4", "1", "2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("targets = %v, want %v", got, want)
	}
	entries["6"] = dictEntry(map[string]any{"seven_day": win(10, ""), "scoped": []any{scopedWin("Opus", 20, "")}})
	if got := StartTargets([]string{"1", "2", "6"}, entries, set, []string{"Opus"}, baseTime); !reflect.DeepEqual(got, []string{"6"}) {
		t.Fatalf("model coverage = %v", got)
	}
	if got := StartTargets([]string{"1", "6"}, entries, set, []string{"missing"}, baseTime); len(got) != 0 {
		t.Fatalf("invented model coverage: %v", got)
	}
}

func TestIndependentPlacementUsesTheResetOfTheBindingWindow(t *testing.T) {
	at := func(hours int) string { return baseTime.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	entries := map[string]usage.UsageEntry{
		"later":         dictEntry(map[string]any{"five_hour": win(10, at(1)), "seven_day": win(20, at(24))}),
		"sooner":        dictEntry(map[string]any{"five_hour": win(30, at(2)), "seven_day": win(10, at(48))}),
		"tied-windows":  dictEntry(map[string]any{"five_hour": win(15, at(1)), "seven_day": win(15, at(30))}),
		"unknown-reset": dictEntry(map[string]any{"five_hour": win(10, at(1)), "seven_day": win(15, "")}),
		"unknown-usage": nilEntry(),
		"full":          dictEntry(map[string]any{"five_hour": win(100, at(1)), "seven_day": win(0, at(24))}),
	}
	candidates := []string{"unknown-usage", "unknown-reset", "later", "tied-windows", "full", "sooner"}
	set := settings.Default()
	got := InitialPlacementTargets(candidates, entries, set, "", baseTime)
	want := []string{"sooner", "later", "tied-windows", "unknown-reset", "unknown-usage"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("soonest binding reset: got %v, want %v", got, want)
	}
	shared := StartTargets(candidates, entries, set, nil, baseTime)
	set.Strategy = "best"
	got = InitialPlacementTargets(candidates, entries, set, "", baseTime)
	if !reflect.DeepEqual(got, shared) || got[0] != "unknown-reset" {
		t.Fatalf("headroom strategy: got %v, shared recovery order %v", got, shared)
	}
}

func TestDedicatedPlacementRanksTheRequestedModelWindow(t *testing.T) {
	at := func(hours int) string { return baseTime.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	entries := map[string]usage.UsageEntry{
		"1": dictEntry(map[string]any{"seven_day": win(55, at(1)), "scoped": []any{scopedWin("Opus weekly", 60, at(48))}}),
		"2": dictEntry(map[string]any{"seven_day": win(25, at(72)), "scoped": []any{scopedWin("Opus", 65, at(3))}}),
		"3": dictEntry(map[string]any{"seven_day": win(15, at(5)), "scoped": []any{scopedWin("Fable", 100, at(6))}}),
	}
	got := InitialPlacementTargets([]string{"1", "2", "3"}, entries, settings.Default(), "opus", baseTime)
	if want := []string{"2", "3", "1"}; !slices.Equal(got, want) {
		t.Fatalf("rank %v, want %v", got, want)
	}
}

func TestIndependentPlacementUsesEachAccountsModelWindow(t *testing.T) {
	scoped := func(windows ...any) usage.UsageEntry {
		return dictEntry(map[string]any{"seven_day": win(20, ""), "scoped": windows})
	}
	entries := map[string]usage.UsageEntry{
		"1": scoped(scopedWin("Fable", 100, "")),
		"2": scoped(scopedWin("Fable", 100, ""), scopedWin("Weekly MYTHOS", 15, "")),
		"3": scoped(scopedWin("Fable", 15, ""), scopedWin("Weekly MYTHOS", 100, "")),
	}
	for family, want := range map[string][]string{
		"mythos": {"2"},
		"fable":  {"3"},
		"opus":   {"1", "2", "3"},
	} {
		got := InitialPlacementTargets([]string{"1", "2", "3"}, entries, settings.Default(), family, baseTime)
		if !slices.Equal(got, want) {
			t.Errorf("%s placement = %v, want %v", family, got, want)
		}
	}
}

func TestOpusStartPreservesUsefulPremiumAndCountsItsOwnWindow(t *testing.T) {
	snap := StartSnapshot{IdleOpus: true, Settings: settings.Default(), Entries: map[string]usage.UsageEntry{}}
	for num, windows := range map[string][]any{
		"spent":     {scopedWin("Fable", 100, ""), scopedWin("Mythos", 100, ""), scopedWin("Opus", 50, "")},
		"has room":  {scopedWin("Fable", 100, ""), scopedWin("Mythos", 10, ""), scopedWin("Opus", 5, "")},
		"opus full": {scopedWin("Fable", 100, ""), scopedWin("Opus", 100, "")},
	} {
		snap.Entries[num] = dictEntry(map[string]any{"seven_day": win(20, ""), "scoped": windows})
	}
	ranked := snap.rank([]string{"has room", "opus full", "spent"}, nil, baseTime)
	if got := startTargetsWithRoom(ranked); !reflect.DeepEqual(got, []string{"spent", "has room"}) {
		t.Fatalf("Opus candidates with room = %v", got)
	}
}

// NotKnownAtALimit keeps an unread account, one with room and one whose
// counted model window has room, in order, and drops a known 5h, 7d or
// counted model window at 100 %.
func TestNotKnownAtALimit(t *testing.T) {
	entries := map[string]usage.UsageEntry{
		"1": dictEntry(usageOf(10, 100)), "2": nilEntry(), "3": dictEntry(usageOf(100, 10)),
		"4": dictEntry(usageOf(10, 20)), "5": dictEntry(map[string]any{"seven_day": win(10, ""), "scoped": []any{scopedWin("Fable", 100, "")}}),
		"6": dictEntry(map[string]any{"seven_day": win(10, ""), "scoped": []any{scopedWin("Fable", 20, "")}}),
	}
	got := NotKnownAtALimit([]string{"1", "2", "3", "4", "5", "6"}, entries, []string{"Fable"}, baseTime)
	if want := []string{"2", "4", "6"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("not known at a limit = %v, want %v", got, want)
	}
}

// startRanks gives an idle Opus start the default rotation's ranks.
func startRanks(snap *StartSnapshot, ranks map[string]int) {
	snap.ReservedRank = func(n string) int { return ranks[n] }
}

// An idle Opus start takes an unreserved login first, then the Fable store's
// account, and the account whose Mythos login is in use last, whatever their
// room.
func TestIdleOpusStartRanksABusyMythosLoginAfterTheFableStore(t *testing.T) {
	snap := StartSnapshot{IdleOpus: true, Settings: settings.Default(), Entries: map[string]usage.UsageEntry{
		"2": dictEntry(usageOf(10, 10)), "3": dictEntry(usageOf(10, 20)), "4": dictEntry(usageOf(10, 30)),
	}}
	startRanks(&snap, map[string]int{"2": 3, "3": 2})
	var got []string
	for _, row := range snap.rank([]string{"2", "3", "4"}, nil, baseTime) {
		got = append(got, row.num)
	}
	if want := []string{"4", "3", "2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("start order = %v, want %v", got, want)
	}
}

// An idle Opus start takes the accounts by the reserve classes: one
// without a reserve, then one within its share, the Fable store's, and one
// over its share last before the logins at a limit, whatever their room.
func TestIdleOpusStartRanksByClass(t *testing.T) {
	snap := StartSnapshot{IdleOpus: true, Settings: settings.Default(), Entries: map[string]usage.UsageEntry{
		"2": dictEntry(usageOf(10, 10)), "3": dictEntry(usageOf(10, 20)), "4": dictEntry(usageOf(10, 30)),
		"5": dictEntry(usageOf(10, 40)), "6": dictEntry(usageOf(100, 50)),
	}}
	startRanks(&snap, map[string]int{"2": RankOverShare, "3": RankReserved, "5": RankFableStore, "6": RankFree})
	var got []string
	for _, row := range snap.rank([]string{"2", "3", "4", "5", "6"}, nil, baseTime) {
		got = append(got, row.num)
	}
	if want := []string{"4", "3", "5", "2", "6"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("start order = %v, want %v", got, want)
	}
}

// Among the accounts not kept back the bar tier decides before the class, as
// the engine orders its targets: one within its share and below every bar is
// taken before one without a reserve that is over a bar or has no reading.
func TestIdleOpusStartTakesTheBarTierBeforeTheClass(t *testing.T) {
	entries := map[string]usage.UsageEntry{
		"2": dictEntry(usageOf(10, 20)), "3": dictEntry(usageOf(10, 98)), "4": nilEntry(), "5": dictEntry(usageOf(99, 20)),
	}
	ranks := map[string]int{"2": RankReserved}
	snap := StartSnapshot{IdleOpus: true, Settings: settings.Default(), Entries: entries}
	startRanks(&snap, ranks)
	var got []string
	for _, row := range snap.rank([]string{"2", "3", "4", "5"}, nil, baseTime) {
		got = append(got, row.num)
	}
	if want := []string{"2", "3", "5", "4"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("start order = %v, want %v", got, want)
	}
	values := map[string]any{}
	for num, e := range entries {
		values[num] = e.DecisionValue()
	}
	engine := RankTargets([]string{"2", "3", "4", "5"}, values, settings.Default(), nil, func(n string) int { return ranks[n] }, baseTime)
	if want := []string{"2", "3", "5"}; !reflect.DeepEqual(engine, want) {
		t.Fatalf("the engine's order for the same ranks = %v, want %v", engine, want)
	}
}

// Below every bar, then room (unknown, or over a bar and below 100 %), then
// at a limit in sequence order; a dead token stays out. StartTargets, which
// the move off a dead Fable login ranks with, still leaves the limits out.
func TestStartRanksALoginAtItsLimitLast(t *testing.T) {
	entries := map[string]usage.UsageEntry{
		"1": dictEntry(usageOf(100, 0)), "2": nilEntry(), "3": dictEntry(usageOf(90, 30)),
		"4": dictEntry(usageOf(5, 10)), "5": dictEntry(usageOf(0, 100)),
		"6": {LastGood: usageOf(1, 1), AuthDeadStrikes: usage.AuthDeadStrikes},
	}
	candidates := []string{"1", "2", "3", "4", "5", "6"}
	var nums []string
	var tiers []int
	for _, row := range rankStartTargets(candidates, entries, settings.Default(), nil, baseTime) {
		nums, tiers = append(nums, row.num), append(tiers, row.tier)
	}
	if want := []string{"4", "3", "2", "1", "5"}; !reflect.DeepEqual(nums, want) {
		t.Fatalf("ranking = %v, want %v", nums, want)
	}
	if want := []int{startBelowBars, startRoom, startRoom, startAtLimit, startAtLimit}; !reflect.DeepEqual(tiers, want) {
		t.Fatalf("tiers = %v, want %v", tiers, want)
	}
	if got := StartTargets(candidates, entries, settings.Default(), nil, baseTime); !reflect.DeepEqual(got, []string{"4", "3", "2"}) {
		t.Fatalf("StartTargets = %v", got)
	}
}

// The logins at a limit keep sequence order whatever their room: one read
// over 100 % keeps its place.
func TestStartRanksLoginsAtALimitInSequenceOrder(t *testing.T) {
	entries := map[string]usage.UsageEntry{"1": dictEntry(usageOf(0, 101)), "2": dictEntry(usageOf(100, 0))}
	var nums []string
	for _, row := range rankStartTargets([]string{"1", "2"}, entries, settings.Default(), nil, baseTime) {
		nums = append(nums, row.num)
	}
	if !reflect.DeepEqual(nums, []string{"1", "2"}) {
		t.Fatalf("ranking = %v, want sequence order", nums)
	}
}
