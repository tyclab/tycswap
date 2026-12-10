package usagecache

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/store"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/usage"
)

func TestCacheHandsBackRefreshedCopiesAndCaches(t *testing.T) {
	clk := clock.NewFake(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	st := store.New(store.Options{Root: filepath.Join(t.TempDir(), "agy"), Clock: clk, Platform: platform.Linux})
	s1, err := st.UpsertSlot("consumer::a@example.com", store.Upsert{Email: "a@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := st.UpsertSlot("consumer::b@example.com", store.Upsert{Email: "b@example.com"})
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	fc := &api.FakeClient{
		UsageFn: func(_ context.Context, payload map[string]any) api.UsageFetch {
			calls++
			at := authfile.AccessToken(payload)
			return api.UsageFetch{
				Usage:          map[string]any{"five_hour": map[string]any{"pct": 15}},
				UpdatedPayload: map[string]any{"token": map[string]any{"access_token": at + "-new"}},
			}
		},
	}

	updatedSlots := []string{}
	cache := New(st, fc, clk)
	cache.SetOnUpdated(func(s store.Slot, _ map[string]any) {
		updatedSlots = append(updatedSlots, s.Number)
	})
	payloadFor := func(s store.Slot) map[string]any {
		return map[string]any{"token": map[string]any{"access_token": "tok-" + s.Number}, "id_token_email": s.Email}
	}
	slots := []store.Slot{s1, s2}
	_ = cache.Refresh(context.Background(), slots, payloadFor, 90, "1")
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	// Both fetches came back refreshed; each slot is handed its copy, the active one too.
	if strings.Join(updatedSlots, ",") != "1,2" {
		t.Fatalf("updatedSlots = %v, want [1 2]", updatedSlots)
	}

	_ = cache.Refresh(context.Background(), slots, payloadFor, 90, "1")
	if calls != 2 {
		t.Fatalf("immediate repeat refresh should serve cache, calls = %d", calls)
	}
}

func twoSlots(t *testing.T) (*clock.Fake, *store.Store, []store.Slot) {
	t.Helper()
	clk := clock.NewFake(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	st := store.New(store.Options{Root: filepath.Join(t.TempDir(), "agy"), Clock: clk, Platform: platform.Linux})
	var slots []store.Slot
	for _, email := range []string{"a@example.com", "b@example.com"} {
		s, err := st.UpsertSlot("consumer::"+email, store.Upsert{Email: email})
		if err != nil {
			t.Fatal(err)
		}
		slots = append(slots, s)
	}
	return clk, st, slots
}

func loginFor(s store.Slot) map[string]any {
	return map[string]any{"token": map[string]any{"access_token": "tok-" + s.Number}, "id_token_email": s.Email}
}

// A stop mid-pass stages no further login and puts no account into backoff.
func TestCanceledPassStopsAndRecordsNoFailure(t *testing.T) {
	clk, st, slots := twoSlots(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		calls++
		cancel()
		return api.UsageFetch{Sentinel: api.SentinelCanceled}
	}}
	cache := New(st, fc, clk)
	_ = cache.Refresh(ctx, slots, loginFor, 90, "1")
	if calls != 1 {
		t.Fatalf("agy ran %d times after the stop, want the one it stopped", calls)
	}
	for num, e := range cache.Entries(slots) {
		if e.ConsecutiveFailures != 0 || e.InBackoff(clock.Seconds(clk)) {
			t.Fatalf("slot %s backs off after a stop: %+v", num, e)
		}
	}
}

// agy's sign-in prompt quarantines the account as a dead Claude login is: it
// shows as re-login needed and is not read again until a new login lands.
func TestSignInPromptQuarantinesUntilANewLogin(t *testing.T) {
	clk, st, slots := twoSlots(t)
	slots = slots[:1]
	calls := 0
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		calls++
		return api.UsageFetch{Sentinel: api.SentinelReloginRequired}
	}}
	cache := New(st, fc, clk)
	shown := func(e usage.UsageEntry) string {
		status, _ := jsonout.UsageFields(e.ShownValue())
		return status
	}
	if got := shown(cache.Refresh(context.Background(), slots, loginFor, 90, "")["1"]); got != "relogin_required" {
		t.Fatalf("after the sign-in prompt usageStatus = %q, want relogin_required", got)
	}
	clk.Advance(time.Hour)
	_ = cache.Refresh(context.Background(), slots, loginFor, 90, "")
	if calls != 1 || cache.AnyDue(slots) {
		t.Fatalf("a signed-out account was read %d times, due %v; want one read and quarantine", calls, cache.AnyDue(slots))
	}
	if got := shown(cache.Entries(slots)["1"]); got != "relogin_required" {
		t.Fatalf("cached usageStatus = %q, want relogin_required", got)
	}

	// A new live login for the active account lifts it on the next pass.
	prev := liveLoginChangedAt
	t.Cleanup(func() { liveLoginChangedAt = prev })
	liveLoginChangedAt = func() (float64, bool) { return clock.Seconds(clk), true }
	clk.Advance(time.Second)
	_ = cache.Refresh(context.Background(), slots, loginFor, 90, "1")
	if calls != 2 {
		t.Fatalf("a new live login was not read: %d reads", calls)
	}

	// So does tycswap agy add.
	clk.Advance(time.Hour)
	if err := cache.NewLogin(slots[0]); err != nil {
		t.Fatal(err)
	}
	if !cache.AnyDue(slots) || shown(cache.Entries(slots)["1"]) == "relogin_required" {
		t.Fatal("an added login stays quarantined")
	}
}
