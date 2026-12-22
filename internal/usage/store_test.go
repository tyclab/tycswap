//go:build linux

package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/testutil"
)

// fakeAt returns a Fake clock whose Seconds() equals epoch.
func fakeAt(epoch float64) *clock.Fake {
	sec := int64(epoch)
	nsec := int64((epoch - float64(sec)) * 1e9)
	return clock.NewFake(time.Unix(sec, nsec))
}

func fp(v float64) *float64 { return &v }

// storeAt builds a Store over a fresh temp cache dir at the given wall time.
func storeAt(t *testing.T, epoch float64) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	return NewStore(dir, fakeAt(epoch)), dir
}

func writeUsageFile(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "usage.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestEntriesParsesPythonFixture reads the Python-produced schema-v2 usage.json
// (http-401 error records) via a fake clock and asserts identity-mismatch
// invisibility.
func TestEntriesParsesPythonFixture(t *testing.T) {
	src := filepath.Join(testutil.FixturesDir(t), "claude-swap-data", "cache", "usage.json")
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "usage.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	// The fixture's backoffUntil is 1784278000.047882; lastAttemptAt is
	// 1784277970.047882. Anchor 5s after the last attempt so the accounts read
	// as claimed and in-backoff.
	const now = 1784277975.0
	s := NewStore(dir, fakeAt(now))

	ids := map[string]Identity{
		"1": {Email: "alice@example.com"},
		"2": {Email: "bob@example.com"},
		"3": {Email: "key@example.com"},
		"5": {Email: "carol@example.com"},
	}
	got := s.Entries(ids)

	// Slot 1: an http-401 failure record.
	e1 := got["1"]
	if e1.ConsecutiveFailures != 1 {
		t.Errorf("slot 1 ConsecutiveFailures = %d, want 1", e1.ConsecutiveFailures)
	}
	if e1.LastError != "http-401" {
		t.Errorf("slot 1 LastError = %q, want http-401", e1.LastError)
	}
	if e1.BackoffUntil == nil || *e1.BackoffUntil != 1784278000.047882 {
		t.Errorf("slot 1 BackoffUntil = %v, want 1784278000.047882", e1.BackoffUntil)
	}
	if !e1.InBackoff(now) {
		t.Error("slot 1 should be in backoff at now")
	}
	if !e1.Claimed(now) {
		t.Error("slot 1 should read as claimed 5s after lastAttemptAt")
	}
	if e1.FetchedAt != nil || e1.AgeS != nil {
		t.Errorf("slot 1 never fetched: FetchedAt=%v AgeS=%v", e1.FetchedAt, e1.AgeS)
	}
	if v := e1.DecisionValue(); v != nil {
		t.Errorf("slot 1 DecisionValue = %v, want nil", v)
	}

	// Slot 3: the API-key account, no failures, no backoff.
	e3 := got["3"]
	if e3.ConsecutiveFailures != 0 || e3.LastError != "" || e3.BackoffUntil != nil {
		t.Errorf("slot 3 = %+v, want clean state", e3)
	}
	if e3.InBackoff(now) {
		t.Error("slot 3 should not be in backoff")
	}

	// Identity mismatch: slot reuse must never serve the previous account.
	mismatch := s.Entries(map[string]Identity{"1": {Email: "someone-else@example.com"}})
	if got := mismatch["1"]; got.LastError != "" || got.ConsecutiveFailures != 0 || got.BackoffUntil != nil {
		t.Errorf("identity mismatch should be invisible, got %+v", got)
	}
}

// TestEntriesLegacyAndForeign covers the empty-table reads: missing, corrupt,
// version-less legacy snapshot, and a future schema.
func TestEntriesLegacyAndForeign(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}}
	cases := []struct {
		name string
		body *string // nil = do not write the file at all
	}{
		{"missing", nil},
		{"corrupt", ptr(`{not json`)},
		{"not-a-dict", ptr(`[1,2,3]`)},
		{"version-less-legacy", ptr(`{"timestamp":123,"data":{"1":{"pct":5}}}`)},
		{"future-schema", ptr(`{"schemaVersion":3,"accounts":{"1":{"email":"a@x.com","organizationUuid":"","consecutiveFailures":9}}}`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, dir := storeAt(t, 1000)
			if tc.body != nil {
				writeUsageFile(t, dir, *tc.body)
			}
			e := s.Entries(ids)["1"]
			if !isEmptyEntry(e) {
				t.Errorf("%s: want empty UsageEntry, got %+v", tc.name, e)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// isEmptyEntry reports whether e is the zero UsageEntry (missing/mismatch read).
func isEmptyEntry(e UsageEntry) bool {
	return e.Sentinel == "" && e.LastGood == nil && e.FetchedAt == nil &&
		e.AgeS == nil && e.LastAttemptAt == nil && e.ConsecutiveFailures == 0 &&
		e.LastError == "" && e.BackoffUntil == nil && e.NextPollAt == nil &&
		e.PollIntervalS == nil && e.Last429At == nil && e.AuthDeadStrikes == 0 &&
		!e.TrustExtended && e.SkipReason == "" && e.SkipAt == nil
}

// TestRecordSuccessFailure verifies stale-on-error, last429At persistence, and
// dead-token strikes.
func TestRecordSuccessFailure(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}}

	t.Run("success resets failure fields and proves token alive", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		usage := map[string]any{"five_hour": map[string]any{"pct": 22.0}}
		if err := s.Record(map[string]FetchRecord{"1": {Usage: usage}}, ids); err != nil {
			t.Fatal(err)
		}
		e := s.Entries(ids)["1"]
		if e.FetchedAt == nil || *e.FetchedAt != 1000 {
			t.Errorf("FetchedAt = %v, want 1000", e.FetchedAt)
		}
		if e.ConsecutiveFailures != 0 || e.AuthDeadStrikes != 0 || e.LastError != "" {
			t.Errorf("success should clear failure state, got %+v", e)
		}
		if e.LastGood == nil || e.LastGood["five_hour"] == nil {
			t.Errorf("LastGood not persisted: %v", e.LastGood)
		}
	})

	t.Run("failure keeps lastGood and bumps backoff", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		usage := map[string]any{"five_hour": map[string]any{"pct": 22.0}}
		if err := s.Record(map[string]FetchRecord{"1": {Usage: usage}}, ids); err != nil {
			t.Fatal(err)
		}
		// A later transient failure.
		if err := s.Record(map[string]FetchRecord{"1": {Error: "timeout"}}, ids); err != nil {
			t.Fatal(err)
		}
		e := s.Entries(ids)["1"]
		if e.LastGood == nil {
			t.Error("stale-on-error: lastGood must survive a failure")
		}
		if e.FetchedAt == nil || *e.FetchedAt != 1000 {
			t.Errorf("failure must not touch fetchedAt, got %v", e.FetchedAt)
		}
		if e.ConsecutiveFailures != 1 || e.LastError != "timeout" {
			t.Errorf("failure fields = %d/%q, want 1/timeout", e.ConsecutiveFailures, e.LastError)
		}
		if e.BackoffUntil == nil || *e.BackoffUntil != 1000+30 {
			t.Errorf("BackoffUntil = %v, want 1030 (30s base)", e.BackoffUntil)
		}
		if e.Last429At != nil {
			t.Error("timeout must not set last429At")
		}
		if e.AuthDeadStrikes != 0 {
			t.Error("transient error must not advance dead strikes")
		}
	})

	t.Run("http-429 sets last429At and survives a later success", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		if err := s.Record(map[string]FetchRecord{"1": {Error: "http-429"}}, ids); err != nil {
			t.Fatal(err)
		}
		e := s.Entries(ids)["1"]
		if e.Last429At == nil || *e.Last429At != 1000 {
			t.Fatalf("last429At = %v, want 1000", e.Last429At)
		}
		if err := s.Record(map[string]FetchRecord{"1": {Usage: map[string]any{}}}, ids); err != nil {
			t.Fatal(err)
		}
		e = s.Entries(ids)["1"]
		if e.Last429At == nil || *e.Last429At != 1000 {
			t.Errorf("last429At must survive a later success, got %v", e.Last429At)
		}
	})

	t.Run("invalid_grant quarantines on a single strike", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		if err := s.Record(map[string]FetchRecord{"1": {Error: "invalid_grant"}}, ids); err != nil {
			t.Fatal(err)
		}
		e := s.Entries(ids)["1"]
		if e.AuthDeadStrikes != 1 || !e.TokenDead() {
			t.Errorf("invalid_grant should mark dead: strikes=%d dead=%v", e.AuthDeadStrikes, e.TokenDead())
		}
	})

	t.Run("five http-429 never mark dead", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		for i := 0; i < 5; i++ {
			if err := s.Record(map[string]FetchRecord{"1": {Error: "http-429"}}, ids); err != nil {
				t.Fatal(err)
			}
		}
		e := s.Entries(ids)["1"]
		if e.TokenDead() {
			t.Error("transient 429s must never mark a token dead")
		}
		if e.ConsecutiveFailures != 5 {
			t.Errorf("ConsecutiveFailures = %d, want 5", e.ConsecutiveFailures)
		}
	})

	t.Run("sentinel record is a no-op", func(t *testing.T) {
		s, dir := storeAt(t, 1000)
		if err := s.Record(map[string]FetchRecord{"1": {Sentinel: "api key"}}, ids); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "usage.json")); !os.IsNotExist(err) {
			t.Error("a sole sentinel record must not write the file")
		}
	})
}

// TestReserveRaceSemantics covers the claim-is-the-stamp race fix and the two
// caller modes.
func TestReserveRaceSemantics(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}}

	t.Run("missing row is won immediately, second reserve loses", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		won, err := s.Reserve([]string{"1"}, ids, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(won) != 1 || won[0] != "1" {
			t.Fatalf("first reserve won = %v, want [1]", won)
		}
		won2, err := s.Reserve([]string{"1"}, ids, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(won2) != 0 {
			t.Errorf("second immediate reserve won = %v, want []", won2)
		}
	})

	t.Run("fresh entry not won by respect_plans=true", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		if err := s.Record(map[string]FetchRecord{"1": {Usage: map[string]any{}}}, ids); err != nil {
			t.Fatal(err)
		}
		// Advance past the claim window but stay inside the serve TTL.
		s.clk.(*clock.Fake).Advance(20 * time.Second)
		won, err := s.Reserve([]string{"1"}, ids, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(won) != 0 {
			t.Errorf("on-demand reserve of a fresh entry won = %v, want []", won)
		}
	})

	t.Run("due plan wins for respect_plans=false inside serve TTL", func(t *testing.T) {
		s, _ := storeAt(t, 1000)
		if err := s.Record(map[string]FetchRecord{"1": {Usage: map[string]any{}}}, ids); err != nil {
			t.Fatal(err)
		}
		// A poll plan already due (nextPollAt in the past).
		if err := s.SetPollPlan(map[string]PollPlan{"1": {NextPollAt: fp(999), IntervalS: fp(60)}}, ids); err != nil {
			t.Fatal(err)
		}
		s.clk.(*clock.Fake).Advance(20 * time.Second) // past claim, inside serve TTL
		won, err := s.Reserve([]string{"1"}, ids, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(won) != 1 {
			t.Errorf("auto reserve of a due-plan entry won = %v, want [1]", won)
		}
		// The same inputs are NOT won on-demand (freshness respected).
		s2, dir := storeAt(t, 1000)
		_ = s2
		writeUsageFile(t, dir, `{"schemaVersion":2,"accounts":{"1":{"email":"a@x.com","organizationUuid":"","fetchedAt":1000,"nextPollAt":999,"pollIntervalS":60}}}`)
		s3 := NewStore(dir, fakeAt(1020))
		wonOnDemand, err := s3.Reserve([]string{"1"}, ids, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(wonOnDemand) != 0 {
			t.Errorf("on-demand reserve of a fresh (due) entry won = %v, want []", wonOnDemand)
		}
	})

	t.Run("backoff blocks both modes", func(t *testing.T) {
		s, dir := storeAt(t, 1000)
		_ = s
		writeUsageFile(t, dir, `{"schemaVersion":2,"accounts":{"1":{"email":"a@x.com","organizationUuid":"","backoffUntil":2000}}}`)
		for _, respect := range []bool{true, false} {
			s2 := NewStore(dir, fakeAt(1500))
			won, err := s2.Reserve([]string{"1"}, ids, respect)
			if err != nil {
				t.Fatal(err)
			}
			if len(won) != 0 {
				t.Errorf("respect_plans=%v: backoff should block, won %v", respect, won)
			}
		}
	})

	t.Run("dead token never won", func(t *testing.T) {
		s, dir := storeAt(t, 1000)
		_ = s
		writeUsageFile(t, dir, `{"schemaVersion":2,"accounts":{"1":{"email":"a@x.com","organizationUuid":"","authDeadStrikes":1}}}`)
		s2 := NewStore(dir, fakeAt(9_999_999))
		won, err := s2.Reserve([]string{"1"}, ids, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(won) != 0 {
			t.Errorf("dead token must never be won even after backoff, got %v", won)
		}
	})
}

// TestClearDeadToken lifts the quarantine and failure state.
func TestClearDeadToken(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}}
	s, _ := storeAt(t, 1000)
	if err := s.Record(map[string]FetchRecord{"1": {Error: "invalid_grant"}}, ids); err != nil {
		t.Fatal(err)
	}
	if !s.Entries(ids)["1"].TokenDead() {
		t.Fatal("precondition: token should be dead")
	}
	if err := s.ClearDeadToken([]string{"1"}, ids); err != nil {
		t.Fatal(err)
	}
	e := s.Entries(ids)["1"]
	if e.TokenDead() || e.ConsecutiveFailures != 0 || e.LastError != "" || e.BackoffUntil != nil {
		t.Errorf("clear_dead_token should reset quarantine + failure state, got %+v", e)
	}
}

// A read whose claim a new login's store ended adds no failure to that login,
// also after the next read claimed the slot; its own failure counts.
func TestALateFailureOfAnEndedClaimIsDropped(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}}
	rejected := map[string]FetchRecord{"1": {Error: "invalid_grant"}}
	dir := t.TempDir()
	claimAt := func(epoch float64) (*Store, Claim) {
		s := NewStore(dir, fakeAt(epoch))
		won, claim, err := s.ReserveClaim([]string{"1"}, ids, false)
		if err != nil || len(won) != 1 {
			t.Fatalf("claim at %v: %v, %v", epoch, won, err)
		}
		return s, claim
	}
	late := func(s *Store, claim Claim) {
		t.Helper()
		if err := s.RecordClaim(claim, rejected, ids); err != nil {
			t.Fatal(err)
		}
		if e := s.Entries(ids)["1"]; e.TokenDead() || e.LastError != "" || e.BackoffUntil != nil {
			t.Errorf("the old login's failure is the new one's: %+v", e)
		}
	}
	s, old := claimAt(1000)
	if err := s.ClearDeadToken([]string{"1"}, ids); err != nil {
		t.Fatal(err)
	}
	late(s, old)
	s, own := claimAt(1001)
	late(s, old)
	read := map[string]FetchRecord{"1": {Usage: map[string]any{"five_hour": map[string]any{"pct": 1.0}}}}
	if err := s.RecordClaim(old, read, ids); err != nil || s.Entries(ids)["1"].LastGood == nil {
		t.Errorf("the account's usage the old login read is lost: %v", err)
	}
	s, own = claimAt(1300)
	if err := s.RecordClaim(own, rejected, ids); err != nil || !s.Entries(ids)["1"].TokenDead() {
		t.Errorf("the new login's own rejection is lost: %v", err)
	}
}

// Two readers of one account whose reads outlast the claim: each failure is
// recorded, so the account backs off although the other reader claimed it.
func TestAFailureOfASlowReadCountsBesideAnotherReader(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}}
	for code, dead := range map[string]bool{"http-429": false, "invalid_grant": true} {
		t.Run(code, func(t *testing.T) {
			dir := t.TempDir()
			readers := make([]*Claim, 2)
			reads, recorded := 0, 0
			for at := 1000.0; at < 1600 || readers[0] != nil || readers[1] != nil; at += 5 {
				s := NewStore(dir, fakeAt(at))
				for i, claim := range readers {
					if claim != nil && at == claim.at+15 {
						if err := s.RecordClaim(*claim, map[string]FetchRecord{"1": {Error: code}}, ids); err != nil {
							t.Fatal(err)
						}
						recorded++
						if e := s.Entries(ids)["1"]; e.ConsecutiveFailures != recorded || e.LastError != code || !e.InBackoff(at) || e.TokenDead() != dead {
							t.Fatalf("failure %d at %v: %+v", recorded, at, e)
						}
						readers[i] = nil
					} else if claim == nil && at < 1600 {
						won, c, err := s.ReserveClaim([]string{"1"}, ids, false)
						if err != nil {
							t.Fatal(err)
						}
						if len(won) == 1 {
							readers[i], reads = &c, reads+1
						}
					}
				}
			}
			if reads < 2 || reads > 10 || recorded != reads {
				t.Errorf("%d reads, %d failures recorded", reads, recorded)
			}
			if e := NewStore(dir, fakeAt(1600)).Entries(ids)["1"]; (e.Last429At != nil) == dead {
				t.Errorf("the 429 is not remembered: %+v", e)
			}
		})
	}
}

// A replaced login is due at once, also out of a dead-login quarantine: the
// strike was the old login's.
func TestForgetAttemptsEndsAQuarantine(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}}
	s, _ := storeAt(t, 1000)
	if err := s.Record(map[string]FetchRecord{"1": {Error: "invalid_grant"}}, ids); err != nil {
		t.Fatal(err)
	}
	if err := s.ForgetAttempts([]string{"1"}, ids); err != nil {
		t.Fatal(err)
	}
	if e := s.Entries(ids)["1"]; e.TokenDead() || len(s.Due([]string{"1"}, ids, true)) != 1 {
		t.Fatalf("after a new login the slot is not due: %+v", e)
	}
	if err := s.RecordClaim(Claim{at: 1000}, map[string]FetchRecord{"1": {Error: "invalid_grant"}}, ids); err != nil || s.Entries(ids)["1"].TokenDead() {
		t.Errorf("the old login's late refusal is the new one's: %v", err)
	}
}

// A stopped pass ends only its own claims: not one another pass took after a
// new login cleared it, even at the same instant, and not another account's.
func TestReleaseClaimsEndsOnlyItsOwnClaim(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}, "2": {Email: "b@x.com"}, "3": {Email: "c@x.com"}}
	s, _ := storeAt(t, 1000)
	won, claim, err := s.ReserveReleasable([]string{"1", "2", "3"}, ids, true)
	if err != nil || len(won) != 3 {
		t.Fatalf("ReserveReleasable = %v, %v", won, err)
	}
	if err := s.ForgetAttempts([]string{"2"}, ids); err != nil {
		t.Fatal(err)
	}
	if won, _, err := s.ReserveReleasable([]string{"2"}, ids, true); err != nil || len(won) != 1 {
		t.Fatalf("the second pass's claim = %v, %v", won, err)
	}
	if err := s.ReleaseClaims([]string{"1", "2", "3"}, claim, map[string]Identity{"1": ids["1"], "2": ids["2"], "3": {Email: "d@x.com"}}); err != nil {
		t.Fatal(err)
	}
	e := s.Entries(ids)
	if e["1"].LastAttemptAt != nil || e["2"].LastAttemptAt == nil || e["3"].LastAttemptAt == nil {
		t.Fatalf("claims after the release: 1 %v, 2 %v, 3 %v; want 1 ended, 2 and 3 kept", e["1"].LastAttemptAt, e["2"].LastAttemptAt, e["3"].LastAttemptAt)
	}
}

// TestWriteRoundTrip proves a Go-written file re-reads identically and stays
// schema-v2 (round-trip fidelity).
func TestWriteRoundTrip(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com", OrgUUID: "org-1"}}
	s, dir := storeAt(t, 1000)
	usage := map[string]any{
		"five_hour": map[string]any{"pct": 22.0, "resets_at": "2026-07-05T20:39:00Z"},
		"scoped":    []any{map[string]any{"name": "Fable", "pct": 100.0}},
	}
	if err := s.Record(map[string]FetchRecord{"1": {Usage: usage}}, ids); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]any
	if err := json.Unmarshal(body, &top); err != nil {
		t.Fatal(err)
	}
	if !numEqualsInt(top["schemaVersion"], 2) {
		t.Errorf("schemaVersion = %v, want 2", top["schemaVersion"])
	}
	e := s.Entries(ids)["1"]
	if e.LastGood["scoped"] == nil {
		t.Errorf("round-trip lost scoped: %v", e.LastGood)
	}
}

func TestLegacyParkRecoversWithoutBypassingFetchGuards(t *testing.T) {
	const now = 500000.0
	ids := map[string]Identity{"1": {Email: "a@x.com"}}
	for _, tc := range []struct {
		name  string
		field string
		value any
		want  bool
	}{
		{name: "old reset plan", want: true},
		{name: "recent measurement", field: "fetchedAt", value: now - ParkCapS + 1},
		{name: "cap reached", field: "fetchedAt", value: now - ParkCapS, want: true},
		{name: "backoff", field: "backoffUntil", value: now + 60},
		{name: "in-flight", field: "lastAttemptAt", value: now - 1},
		{name: "quarantined", field: "authDeadStrikes", value: AuthDeadStrikes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, dir := storeAt(t, now)
			row := map[string]any{"email": "a@x.com", "organizationUuid": "", "fetchedAt": now - 4*86400, "lastAttemptAt": now - 4*86400, "nextPollAt": now + 86400}
			if tc.field != "" {
				row[tc.field] = tc.value
			}
			raw, err := json.Marshal(map[string]any{"schemaVersion": 2, "accounts": map[string]any{"1": row}})
			if err != nil {
				t.Fatal(err)
			}
			writeUsageFile(t, dir, string(raw))
			candidate := DueCandidate([]string{"1"}, s.Entries(ids), now)
			if tc.name != "in-flight" && (candidate == "1") != tc.want {
				t.Fatalf("candidate = %q, want eligible %v", candidate, tc.want)
			}
			won, err := s.Reserve([]string{"1"}, ids, true)
			if err != nil || (len(won) == 1) != tc.want {
				t.Fatalf("reserve = %v, %v; want eligible %v", won, err, tc.want)
			}
			if tc.want {
				won, err = s.Reserve([]string{"1"}, ids, true)
				if err != nil || len(won) != 0 {
					t.Fatalf("second collector won %v: %v", won, err)
				}
			}
		})
	}
}

func readRow(t *testing.T, dir, num string) map[string]any {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dir, "usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	var top struct {
		Accounts map[string]map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal(body, &top); err != nil {
		t.Fatal(err)
	}
	return top.Accounts[num]
}

const ownerExpired = "owner holds an expired token; Claude Code refreshes it on next use"

func TestRecordPersistsSkipReasonForSentinel(t *testing.T) {
	ids := map[string]Identity{"5": {Email: "e@x.com"}}
	s, dir := storeAt(t, 1000)
	if err := s.Record(map[string]FetchRecord{"5": {Sentinel: "token expired", SkipReason: ownerExpired}}, ids); err != nil {
		t.Fatal(err)
	}
	row := readRow(t, dir, "5")
	if row == nil {
		t.Fatal("a sentinel with a reason must write its row")
	}
	if row["skipReason"] != ownerExpired {
		t.Errorf("skipReason = %v, want %q", row["skipReason"], ownerExpired)
	}
	if row["skipAt"] != 1000.0 {
		t.Errorf("skipAt = %v, want 1000", row["skipAt"])
	}
	for _, key := range []string{"fetchedAt", "lastGood", "consecutiveFailures", "lastError", "backoffUntil", "lastAttemptAt"} {
		if _, present := row[key]; present {
			t.Errorf("a skip must not write %s, row = %v", key, row)
		}
	}
}

func TestRecordSkipReasonLeavesFetchStateAlone(t *testing.T) {
	ids := map[string]Identity{"5": {Email: "e@x.com"}}
	s, dir := storeAt(t, 1000)
	writeUsageFile(t, dir, `{"schemaVersion": 2, "accounts": {"5": {"email": "e@x.com", "organizationUuid": "",
		"lastGood": {"five_hour": {"pct": 10}}, "fetchedAt": 900, "consecutiveFailures": 2, "lastError": "timeout",
		"backoffUntil": 1100, "lastAttemptAt": 950}}}`)
	if err := s.Record(map[string]FetchRecord{"5": {Sentinel: "token expired", SkipReason: ownerExpired}}, ids); err != nil {
		t.Fatal(err)
	}
	e := s.Entries(ids)["5"]
	if e.SkipReason != ownerExpired || e.SkipAt == nil || *e.SkipAt != 1000 {
		t.Errorf("skip = %q/%v, want %q/1000", e.SkipReason, ptrVal(e.SkipAt), ownerExpired)
	}
	if e.LastGood == nil || e.FetchedAt == nil || *e.FetchedAt != 900 || e.ConsecutiveFailures != 2 ||
		e.LastError != "timeout" || e.BackoffUntil == nil || *e.BackoffUntil != 1100 ||
		e.LastAttemptAt == nil || *e.LastAttemptAt != 950 {
		t.Errorf("a skip touched the fetch state: %+v", e)
	}
}

func TestRecordSuccessClearsSkipReason(t *testing.T) {
	ids := map[string]Identity{"5": {Email: "e@x.com"}}
	s, dir := storeAt(t, 1000)
	if err := s.Record(map[string]FetchRecord{"5": {Sentinel: "token expired", SkipReason: ownerExpired}}, ids); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(map[string]FetchRecord{"5": {Usage: map[string]any{"five_hour": map[string]any{"pct": 3.0}}}}, ids); err != nil {
		t.Fatal(err)
	}
	row := readRow(t, dir, "5")
	for _, key := range []string{"skipReason", "skipAt"} {
		if _, present := row[key]; present {
			t.Errorf("a success must delete %s, row = %v", key, row)
		}
	}
}

func TestRecordFailureClearsSkipReason(t *testing.T) {
	ids := map[string]Identity{"5": {Email: "e@x.com"}}
	s, dir := storeAt(t, 1000)
	if err := s.Record(map[string]FetchRecord{"5": {Sentinel: "token expired", SkipReason: ownerExpired}}, ids); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(map[string]FetchRecord{"5": {Error: "timeout"}}, ids); err != nil {
		t.Fatal(err)
	}
	row := readRow(t, dir, "5")
	for _, key := range []string{"skipReason", "skipAt"} {
		if _, present := row[key]; present {
			t.Errorf("an attempted fetch that failed must delete %s, row = %v", key, row)
		}
	}
	if row["lastError"] != "timeout" || row["consecutiveFailures"] != 1.0 {
		t.Errorf("the failure itself was not recorded, row = %v", row)
	}
}

func TestEntriesExposeSkipReason(t *testing.T) {
	_, dir := storeAt(t, 1000)
	writeUsageFile(t, dir, `{"schemaVersion": 2, "accounts": {
		"5": {"email": "e@x.com", "organizationUuid": "", "skipReason": "no credential in the live store", "skipAt": 990.5},
		"6": {"email": "other@x.com", "organizationUuid": "", "skipReason": "stale", "skipAt": 990.5}}}`)
	s := NewStore(dir, fakeAt(1000))
	entries := s.Entries(map[string]Identity{"5": {Email: "e@x.com"}, "6": {Email: "f@x.com"}})
	if e := entries["5"]; e.SkipReason != "no credential in the live store" || e.SkipAt == nil || *e.SkipAt != 990.5 {
		t.Errorf("entry 5 skip = %q/%v, want the stored reason at 990.5", e.SkipReason, ptrVal(e.SkipAt))
	}
	if e := entries["6"]; e.SkipReason != "" || e.SkipAt != nil {
		t.Errorf("a mismatched row must not leak its skip reason, got %q/%v", e.SkipReason, ptrVal(e.SkipAt))
	}
}

func TestRecordRepeatedSkipReasonChangesNothing(t *testing.T) {
	ids := map[string]Identity{"5": {Email: "e@x.com"}}
	dir := t.TempDir()
	clk := fakeAt(1000)
	s := NewStore(dir, clk)
	changes := 0
	s.SetOnChange(func() { changes++ })
	skip := map[string]FetchRecord{"5": {Sentinel: "token expired", SkipReason: ownerExpired}}
	if err := s.Record(skip, ids); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(filepath.Join(dir, "usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(60 * time.Second)
	if err := s.Record(skip, ids); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(dir, "usage.json"))
	if string(again) != string(first) {
		t.Errorf("a repeated reason rewrote the file:\n%s\nwant\n%s", again, first)
	}
	if e := s.Entries(ids)["5"]; e.SkipAt == nil || *e.SkipAt != 1000 {
		t.Errorf("skipAt = %v, want 1000 (skipped since)", ptrVal(e.SkipAt))
	}
	if changes != 1 {
		t.Errorf("onChange ran %d times, want 1", changes)
	}

	if err := s.Record(map[string]FetchRecord{"5": {Sentinel: "no credentials", SkipReason: "no credential in the live store"}}, ids); err != nil {
		t.Fatal(err)
	}
	if e := s.Entries(ids)["5"]; e.SkipReason != "no credential in the live store" || e.SkipAt == nil || *e.SkipAt != 1060 {
		t.Errorf("a changed reason = %q/%v, want the new reason since 1060", e.SkipReason, ptrVal(e.SkipAt))
	}
	if changes != 2 {
		t.Errorf("onChange ran %d times after a changed reason, want 2", changes)
	}
}

// A fetch with another login of the account neither resets nor adds a strike
// of its default login, and a strike holds back only the default login's fetch.
func TestAnotherLoginsFetchLeavesTheStrike(t *testing.T) {
	ids := map[string]Identity{"1": {Email: "a@x.com"}, "2": {Email: "b@x.com"}}
	s, dir := storeAt(t, 1000)
	before := FetchRecord{Usage: map[string]any{"five_hour": map[string]any{"pct": 2.0}}}
	for _, recs := range []map[string]FetchRecord{{"1": before}, {"1": {Error: "invalid_grant"}, "2": {Error: "http-500"}}} {
		if err := s.Record(recs, ids); err != nil {
			t.Fatal(err)
		}
	}
	reserve := func(other map[string]bool) int {
		won, _, err := s.ReserveClaimOther([]string{"1"}, ids, false, other)
		if err != nil {
			t.Fatal(err)
		}
		return len(won)
	}
	if got := reserve(map[string]bool{"1": true}); got != 0 {
		t.Errorf("won %d within the backoff", got)
	}
	s = NewStore(dir, fakeAt(2000))
	if got := reserve(nil); got != 0 {
		t.Errorf("the struck login won %d", got)
	}
	if got := reserve(map[string]bool{"1": true}); got != 1 {
		t.Errorf("the other login won %d", got)
	}
	for _, step := range []struct {
		rec  FetchRecord
		read bool
	}{
		{FetchRecord{Error: "invalid_grant", OtherLogin: true}, false},
		{FetchRecord{Usage: map[string]any{"five_hour": map[string]any{"pct": 1.0}}, OtherLogin: true}, true},
		{FetchRecord{Error: "http-429", OtherLogin: true}, true},
	} {
		if err := s.Record(map[string]FetchRecord{"1": step.rec, "2": step.rec}, ids); err != nil {
			t.Fatal(err)
		}
		struck, other := s.Entries(ids)["1"], s.Entries(ids)["2"]
		if struck.AuthDeadStrikes != 1 || other.AuthDeadStrikes != 0 {
			t.Errorf("after %+v: %d and %d strikes", step.rec, struck.AuthDeadStrikes, other.AuthDeadStrikes)
		}
		struck.OtherLogin, struck.Sentinel = true, "relogin"
		if struck.ReadWithOtherLogin() != step.read {
			t.Errorf("after %+v: read with the other login = %v", step.rec, !step.read)
		}
		if a := struck.AccountReading(); a.TokenDead() || a.Sentinel != "" {
			t.Errorf("the account's reading keeps the rejection: %+v", a)
		}
	}
	at := 1.0
	if a := (UsageEntry{OtherLogin: true, SkipReason: "relogin", SkipAt: &at}).AccountReading(); a.SkipReason != "" || a.SkipAt != nil {
		t.Errorf("the default login's skip is the other login's: %+v", a)
	}
	if a := (UsageEntry{Sentinel: "relogin"}).AccountReading(); a.Sentinel != "relogin" {
		t.Error("a sentinel without another login was dropped")
	}
}
