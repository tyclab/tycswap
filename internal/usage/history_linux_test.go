//go:build linux

package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
)

var (
	idA = Identity{Email: "a@example.com", OrgUUID: "org-a"}
	idB = Identity{Email: "b@example.com", OrgUUID: "org-b"}
)

func histStore(t *testing.T, dir string, epoch float64) *Store {
	t.Helper()
	s := NewStore(dir, fakeAt(epoch))
	s.EnableHistory("claude")
	return s
}

func meter(name string, pct float64, resets string) oauth.Meter {
	return oauth.Meter{Name: name, DurationS: 5 * 3600, Pct: pct, ResetsAt: resets}
}

// poll is a poll of the slots in ids starting now: the claim its
// reservation binds.
func poll(s *Store, ids map[string]Identity) Claim {
	nums := make([]string, 0, len(ids))
	for n := range ids {
		nums = append(nums, n)
	}
	return Claim{gens: s.bind(nums, ids)}
}

// commit records the successful fetches of the poll c.
func commit(t *testing.T, s *Store, c Claim, ids map[string]Identity, meters map[string][]oauth.Meter) {
	t.Helper()
	recs := map[string]FetchRecord{}
	for num, ms := range meters {
		recs[num] = FetchRecord{Usage: map[string]any{"five_hour": map[string]any{"pct": ms[0].Pct}}, Meters: ms}
	}
	if err := s.RecordClaim(c, recs, ids); err != nil {
		t.Fatal(err)
	}
}

// recordOK is a whole poll of ids: reserved, fetched and committed now.
func recordOK(t *testing.T, s *Store, ids map[string]Identity, meters map[string][]oauth.Meter) {
	t.Helper()
	commit(t, s, poll(s, ids), ids, meters)
}

func pcts(series []QuotaSeries, name string) []float64 {
	var out []float64
	for _, s := range series {
		if s.Meter == name {
			for _, x := range s.Samples {
				out = append(out, x.Pct)
			}
		}
	}
	return out
}

const reset1 = "2026-12-21T15:00:00+00:00"

func TestHistoryFollowsTheAccountAcrossSlotSwapAndRenumber(t *testing.T) {
	dir := t.TempDir()
	s := histStore(t, dir, 1_000_000)
	recordOK(t, s, map[string]Identity{"1": idA, "2": idB},
		map[string][]oauth.Meter{"1": {meter("five_hour", 10, reset1)}, "2": {meter("five_hour", 50, reset1)}})
	// The accounts swap slots; then A is renumbered to slot 7.
	s = histStore(t, dir, 1_000_600)
	recordOK(t, s, map[string]Identity{"1": idB, "2": idA},
		map[string][]oauth.Meter{"1": {meter("five_hour", 55, reset1)}, "2": {meter("five_hour", 12, reset1)}})
	s = histStore(t, dir, 1_001_200)
	recordOK(t, s, map[string]Identity{"7": idA}, map[string][]oauth.Meter{"7": {meter("five_hour", 15, reset1)}})
	if got := pcts(s.QuotaHistory(idA), "five_hour"); fmt.Sprint(got) != "[10 12 15]" {
		t.Fatalf("A's history = %v, want [10 12 15]", got)
	}
	if got := pcts(s.QuotaHistory(idB), "five_hour"); fmt.Sprint(got) != "[50 55]" {
		t.Fatalf("B's history = %v, want [50 55]", got)
	}
}

func TestHistoryRemoveReaddAndOrgChangeNeverPool(t *testing.T) {
	dir := t.TempDir()
	s := histStore(t, dir, 1_000_000)
	recordOK(t, s, map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {meter("five_hour", 40, reset1)}})
	// A poll for A starts, A is removed, the poll commits afterwards.
	late := poll(s, map[string]Identity{"1": idA})
	s.RetireHistory(idA)
	s = histStore(t, dir, 1_000_010)
	commit(t, s, late, map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {meter("five_hour", 41, reset1)}})
	if got := s.QuotaHistory(idA); got != nil {
		t.Fatalf("a late poll for a retired account was recorded: %v", got)
	}
	// Another account takes slot 1; the same email in another organization is
	// another account too.
	other := Identity{Email: idA.Email, OrgUUID: "org-new"}
	recordOK(t, s, map[string]Identity{"1": idB}, map[string][]oauth.Meter{"1": {meter("five_hour", 5, reset1)}})
	recordOK(t, s, map[string]Identity{"2": other}, map[string][]oauth.Meter{"2": {meter("five_hour", 70, reset1)}})
	if got := pcts(s.QuotaHistory(idB), "five_hour"); fmt.Sprint(got) != "[5]" {
		t.Fatalf("slot 1's new account history = %v, want [5]", got)
	}
	if got := pcts(s.QuotaHistory(other), "five_hour"); fmt.Sprint(got) != "[70]" {
		t.Fatalf("org-changed account history = %v, want [70]", got)
	}
	// Added again at once, A's next poll starts a new generation.
	s = histStore(t, dir, 1_000_011)
	recordOK(t, s, map[string]Identity{"3": idA}, map[string][]oauth.Meter{"3": {meter("five_hour", 2, reset1)}})
	if got := pcts(s.QuotaHistory(idA), "five_hour"); fmt.Sprint(got) != "[2]" {
		t.Fatalf("re-added account history = %v, want [2] (no samples of its old generation)", got)
	}
}

func TestHistoryFilesHoldNoIdentityAndReadersGetNoGeneration(t *testing.T) {
	dir := t.TempDir()
	s := histStore(t, dir, 1_000_000)
	recordOK(t, s, map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {meter("five_hour", 40, reset1)}})
	data, err := os.ReadFile(filepath.Join(dir, "quota-history.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, canary := range []string{idA.Email, idA.OrgUUID, "example.com"} {
		if strings.Contains(string(data), canary) {
			t.Fatalf("quota-history.json names %q", canary)
		}
	}
	for _, sr := range s.QuotaHistory(idA) {
		if sr.Generation != "" {
			t.Fatal("QuotaHistory hands out the private generation")
		}
	}
}

func TestHistoryKeepsProviderMetersAsReported(t *testing.T) {
	dir := t.TempDir()
	s := histStore(t, dir, 1_000_000)
	raw := map[string]any{"five_hour": map[string]any{"utilization": 30.0, "resets_at": reset1},
		"limits": []any{map[string]any{"kind": "weekly_scoped", "group": "weekly", "percent": 80.0,
			"scope": map[string]any{"model": map[string]any{"display_name": "Fable"}}}}}
	recordOK(t, s, map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": oauth.ClaudeMeters(raw)})
	var names []string
	for _, sr := range s.QuotaHistory(idA) {
		names = append(names, sr.Meter)
		if strings.Contains(strings.ToLower(sr.Meter), "mythos") {
			t.Fatal("a Mythos meter was derived from Fable")
		}
		if sr.Meter == "scoped:Fable" && (sr.Scope != "Fable" || sr.DurationS != 7*86400) {
			t.Fatalf("scoped meter = %+v", sr)
		}
	}
	if fmt.Sprint(names) != "[five_hour scoped:Fable]" {
		t.Fatalf("meters = %v", names)
	}
}

func TestHistoryIgnoresEverythingButSuccessfulFetches(t *testing.T) {
	dir := t.TempDir()
	s := histStore(t, dir, 1_000_000)
	ids := map[string]Identity{"1": idA}
	ms := []oauth.Meter{meter("five_hour", 40, reset1)}
	now := 1_000_100.0
	if err := s.SetPollPlan(map[string]PollPlan{"1": {NextPollAt: &now}}, ids); err != nil {
		t.Fatal(err)
	}
	for _, rec := range []FetchRecord{{Error: "invalid_grant", Meters: ms}, {Sentinel: "token expired", SkipReason: "owner", Meters: ms}} {
		if err := s.Record(map[string]FetchRecord{"1": rec}, ids); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "quota-history.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a poll plan, failure or skip wrote quota history (%v)", err)
	}
}

func TestHistoryDedupesFlatReadingsUntilTheHeartbeatAndReplacesEqualInstants(t *testing.T) {
	dir := t.TempDir()
	at := func(epoch, pct float64) {
		recordOK(t, histStore(t, dir, epoch), map[string]Identity{"1": idA},
			map[string][]oauth.Meter{"1": {meter("five_hour", pct, reset1)}})
	}
	at(1_000_000, 20)
	at(1_000_000, 21) // same instant: replaces
	at(1_000_300, 21) // unchanged within the heartbeat: skipped
	at(1_000_000+HistoryHeartbeatS+1, 21)
	at(1_000_000+HistoryHeartbeatS+60, 22)
	got := histStore(t, dir, 0).QuotaHistory(idA)
	if p := pcts(got, "five_hour"); fmt.Sprint(p) != "[21 21 22]" {
		t.Fatalf("samples = %v, want [21 21 22]", p)
	}
	// A new reset time is a new cycle, never one series with a drop in it.
	recordOK(t, histStore(t, dir, 1_010_060), map[string]Identity{"1": idA},
		map[string][]oauth.Meter{"1": {meter("five_hour", 3, "2026-12-21T20:00:00+00:00")}})
	cycles := map[int64]bool{}
	for _, sr := range histStore(t, dir, 0).QuotaHistory(idA) {
		cycles[sr.Cycle] = true
	}
	if len(cycles) != 2 {
		t.Fatalf("cycles = %v, want 2", cycles)
	}
}

func TestHistoryWriteFailureKeepsTheUsageCommit(t *testing.T) {
	dir := t.TempDir()
	s := histStore(t, dir, 1_000_000)
	s.history.failWrite = func(string) error { return errors.New("no space left on device") }
	recordOK(t, s, map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {meter("five_hour", 40, reset1)}})
	e := s.Entries(map[string]Identity{"1": idA})["1"]
	if e.LastGood == nil || e.FetchedAt == nil {
		t.Fatalf("usage commit lost on a history failure: %+v", e)
	}
	if _, err := os.Stat(filepath.Join(dir, "quota-history.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("history was written despite the failure")
	}
}

func TestHistoryPrunesByAgeCountAndBytes(t *testing.T) {
	defer func(n, b int) { HistoryMaxSamples, HistoryMaxBytes = n, b }(HistoryMaxSamples, HistoryMaxBytes)
	HistoryMaxSamples = 5
	dir := t.TempDir()
	start := 1_000_000.0
	for i := range 8 {
		recordOK(t, histStore(t, dir, start+float64(i)*60), map[string]Identity{"1": idA},
			map[string][]oauth.Meter{"1": {meter("five_hour", float64(i), reset1)}})
	}
	if p := pcts(histStore(t, dir, 0).QuotaHistory(idA), "five_hour"); fmt.Sprint(p) != "[3 4 5 6 7]" {
		t.Fatalf("count cap kept %v", p)
	}
	recordOK(t, histStore(t, dir, start+HistoryMaxAgeS+7*60-1), map[string]Identity{"1": idA},
		map[string][]oauth.Meter{"1": {meter("five_hour", 99, reset1)}})
	if p := pcts(histStore(t, dir, 0).QuotaHistory(idA), "five_hour"); fmt.Sprint(p) != "[7 99]" {
		t.Fatalf("age cap kept %v", p)
	}
	HistoryMaxSamples = 2000
	HistoryMaxBytes = 2048
	for i := range 200 {
		recordOK(t, histStore(t, dir, start+HistoryMaxAgeS+float64(i)*60), map[string]Identity{"1": idA},
			map[string][]oauth.Meter{"1": {meter(fmt.Sprintf("m%d", i%7), float64(i), reset1)}})
	}
	info, err := os.Stat(filepath.Join(dir, "quota-history.json"))
	if err != nil || info.Size() > int64(HistoryMaxBytes) {
		t.Fatalf("history file %v bytes, cap %d (%v)", info.Size(), HistoryMaxBytes, err)
	}
}

// TestHistoryConcurrentProcessesLoseNothing runs writers in separate
// processes, as tycswap auto and tycswap app are, and forces them to overlap:
// the first stops inside its locked update, and the others start only once
// they have seen the history lock held by it.
func TestHistoryConcurrentProcessesLoseNothing(t *testing.T) {
	if dir := os.Getenv("TYCSWAP_HISTORY_HELPER_DIR"); dir != "" {
		historyLockWait = 30 * time.Second
		meterName := os.Getenv("TYCSWAP_HISTORY_HELPER_METER")
		var epoch float64
		fmt.Sscan(os.Getenv("TYCSWAP_HISTORY_HELPER_AT"), &epoch)
		s := histStore(t, dir, epoch)
		if os.Getenv("TYCSWAP_HISTORY_HELPER_HOLD") != "" {
			paused := false
			s.history.failWrite = func(string) error {
				if !paused {
					paused = true
					touch(t, filepath.Join(dir, "inside"))
					waitFor(t, filepath.Join(dir, "go"))
				}
				return nil
			}
		} else {
			if ok, _ := filelock.New(s.history.lockPath(), time.Millisecond).Acquire(time.Millisecond); ok {
				t.Fatal("the history lock was free: no overlap was forced")
			}
			touch(t, filepath.Join(dir, "waiting-"+meterName))
		}
		for i := range 10 {
			s.clk = fakeAt(epoch + float64(i))
			recordOK(t, s, map[string]Identity{"1": idA},
				map[string][]oauth.Meter{"1": {meter(meterName, float64(i), reset1)}})
		}
		return
	}
	dir := t.TempDir()
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	start := func(p int, hold bool) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=^TestHistoryConcurrentProcessesLoseNothing$")
			cmd.Env = append(os.Environ(), "TYCSWAP_HISTORY_HELPER_DIR="+dir,
				fmt.Sprintf("TYCSWAP_HISTORY_HELPER_AT=%d", 1_000_000+p*100),
				fmt.Sprintf("TYCSWAP_HISTORY_HELPER_METER=m%d", p))
			if hold {
				cmd.Env = append(cmd.Env, "TYCSWAP_HISTORY_HELPER_HOLD=1")
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				errs <- fmt.Errorf("%v: %s", err, out)
			}
		}()
	}
	start(0, true)
	waitFor(t, filepath.Join(dir, "inside"))
	for p := 1; p < 4; p++ {
		start(p, false)
		waitFor(t, filepath.Join(dir, fmt.Sprintf("waiting-m%d", p)))
	}
	touch(t, filepath.Join(dir, "go"))
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	var f historyFile
	data, err := os.ReadFile(filepath.Join(dir, "quota-history.json"))
	if err != nil || json.Unmarshal(data, &f) != nil {
		t.Fatalf("history file unreadable after concurrent writes: %v", err)
	}
	got := histStore(t, dir, 0).QuotaHistory(idA)
	total := 0
	for _, sr := range got {
		total += len(sr.Samples)
	}
	if len(got) != 4 || total != 40 {
		t.Fatalf("series %d, samples %d; want 4 series of 10", len(got), total)
	}
	if ids, _ := readIdentities(filepath.Join(dir, "quota-identities.json")); len(ids.Bindings) != 1 {
		t.Fatalf("bindings = %d, want one generation for one account", len(ids.Bindings))
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// waitFor waits until path exists: another process's step, not a timing.
func waitFor(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared", filepath.Base(path))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Two windows that share a meter name, reading and reset but differ in
// length or scope are two series.
func TestHistorySeriesAreKeptApartByDurationAndScope(t *testing.T) {
	dir := t.TempDir()
	s := histStore(t, dir, 1_000_000)
	five := oauth.Meter{Name: "fable", Scope: "Fable", DurationS: 5 * 3600, Pct: 30, ResetsAt: reset1}
	week := oauth.Meter{Name: "fable", Scope: "Fable", DurationS: 7 * 86400, Pct: 30, ResetsAt: reset1}
	other := oauth.Meter{Name: "fable", Scope: "Fable (other)", DurationS: 7 * 86400, Pct: 30, ResetsAt: reset1}
	recordOK(t, s, map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {five, week, other}})
	if got := s.QuotaHistory(idA); len(got) != 3 {
		t.Fatalf("series = %+v, want three", got)
	}
}

// A history file that parses but holds no valid series is repaired, never a
// panic in the next poll's commit.
func TestHistoryWithInvalidEntriesIsRepairedNotFatal(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"quota-history.json":    `{"schemaVersion":1,"series":[null,{"gen":"x","meter":"m","samples":null}]}`,
		"quota-identities.json": `{"schemaVersion":1,"bindings":[{"email":"","gen":""}]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := histStore(t, dir, 1_000_000)
	recordOK(t, s, map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {meter("five_hour", 40, reset1)}})
	if got := pcts(s.QuotaHistory(idA), "five_hour"); fmt.Sprint(got) != "[40]" {
		t.Fatalf("history = %v, want [40]", got)
	}
}

// A history or identity file that cannot be read right now is not replaced
// by one that starts empty.
func TestUnreadableHistoryIsNotOverwritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	for _, name := range []string{"quota-history.json", "quota-identities.json"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			recordOK(t, histStore(t, dir, 1_000_000), map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {meter("five_hour", 40, reset1)}})
			path := filepath.Join(dir, name)
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			recordOK(t, histStore(t, dir, 1_000_600), map[string]Identity{"1": idA}, map[string][]oauth.Meter{"1": {meter("five_hour", 45, reset1)}})
			if err := os.Chmod(path, 0o600); err != nil {
				t.Fatal(err)
			}
			if got := pcts(histStore(t, dir, 0).QuotaHistory(idA), "five_hour"); fmt.Sprint(got) != "[40]" {
				t.Fatalf("history = %v, want the earlier [40] kept", got)
			}
		})
	}
}
