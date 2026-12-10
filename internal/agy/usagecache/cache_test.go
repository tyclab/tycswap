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

// A stop between two reads stages no further login; a read the stop ended puts
// no account into backoff, and no account the pass did not read stays claimed.
func TestCanceledPassStopsAndRecordsNoFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fetch  func(cancel context.CancelFunc) api.UsageFetch
		unread []int
	}{
		{"stop between reads", func(cancel context.CancelFunc) api.UsageFetch {
			cancel()
			return api.UsageFetch{Usage: map[string]any{"five_hour": map[string]any{"pct": 10}}}
		}, []int{1}},
		{"read ended by the stop", func(context.CancelFunc) api.UsageFetch {
			return api.UsageFetch{Sentinel: api.SentinelCanceled}
		}, []int{0, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clk, st, slots := twoSlots(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
				calls++
				return tc.fetch(cancel)
			}}
			cache := New(st, fc, clk)
			_ = cache.Refresh(ctx, slots, loginFor, 90, "1")
			if calls != 1 {
				t.Fatalf("agy ran %d times, want 1: the pass goes on after the stop", calls)
			}
			for num, e := range cache.Entries(slots) {
				if e.ConsecutiveFailures != 0 || e.InBackoff(clock.Seconds(clk)) {
					t.Fatalf("slot %s backs off after a stop: %+v", num, e)
				}
			}
			for _, i := range tc.unread {
				if !cache.AnyDue(slots[i : i+1]) {
					t.Fatalf("slot %s, not read, is held by the stopped pass's claim", slots[i].Number)
				}
			}
		})
	}
}

// A pass that has already stopped claims no account, so the next pass reads it.
func TestStoppedPassClaimsNothing(t *testing.T) {
	clk, st, slots := twoSlots(t)
	calls := 0
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		calls++
		return api.UsageFetch{Sentinel: api.SentinelCanceled}
	}}
	cache := New(st, fc, clk)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = cache.Refresh(ctx, slots, loginFor, 90, "1")
	if calls != 0 || !cache.AnyDue(slots) {
		t.Fatalf("a stopped pass ran agy %d times and left the accounts due %v", calls, cache.AnyDue(slots))
	}
}

// agy's sign-in prompt is an ordinary failure: the account shows as needing a
// new login, backs off and is read again once the backoff ends.
func TestSignInPromptBacksOffAndShowsReloginNeeded(t *testing.T) {
	clk, st, slots := twoSlots(t)
	slots = slots[:1]
	calls, signedIn := 0, false
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		calls++
		if signedIn {
			return api.UsageFetch{Usage: map[string]any{"five_hour": map[string]any{"pct": 10}}}
		}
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
	if got := shown(cache.Entries(slots)["1"]); got != "relogin_required" {
		t.Fatalf("cached usageStatus = %q, want relogin_required", got)
	}
	_ = cache.Refresh(context.Background(), slots, loginFor, 90, "")
	if calls != 1 || cache.AnyDue(slots) {
		t.Fatalf("read %d times, due %v during the backoff; want 1 read, not due", calls, cache.AnyDue(slots))
	}
	clk.Advance(time.Duration(usage.BackoffCapS+1) * time.Second)
	if !cache.AnyDue(slots) {
		t.Fatal("the account is still held after the longest backoff")
	}
	signedIn = true
	if got := shown(cache.Refresh(context.Background(), slots, loginFor, 90, "")["1"]); calls != 2 || got != "ok" {
		t.Fatalf("after the backoff: %d reads, usageStatus %q; want a second read and ok", calls, got)
	}
}

// tycswap agy add readies the account for the next pass at once, also right
// after a failed read whose claim and backoff would hold it.
func TestNewLoginIsReadByTheNextPass(t *testing.T) {
	clk, st, slots := twoSlots(t)
	slots = slots[:1]
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		return api.UsageFetch{Sentinel: api.SentinelReloginRequired}
	}}
	cache := New(st, fc, clk)
	_ = cache.Refresh(context.Background(), slots, loginFor, 90, "")
	if err := cache.NewLogin(slots[0]); err != nil {
		t.Fatal(err)
	}
	if !cache.AnyDue(slots) {
		t.Fatal("an added login waits for the claim or backoff of the read before it")
	}
}

// A pass that finds an account's stored login gone says so, also after an
// earlier read ended in agy's sign-in prompt.
func TestMissingLoginIsNotShownAsSignInPrompt(t *testing.T) {
	clk, st, slots := twoSlots(t)
	slots = slots[:1]
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		return api.UsageFetch{Sentinel: api.SentinelReloginRequired}
	}}
	cache := New(st, fc, clk)
	_ = cache.Refresh(context.Background(), slots, loginFor, 90, "")
	clk.Advance(time.Duration(usage.BackoffCapS+1) * time.Second)
	noLogin := func(store.Slot) map[string]any { return nil }
	if got := cache.Refresh(context.Background(), slots, noLogin, 90, "")["1"].Sentinel; got != SentinelNoCredentials {
		t.Fatalf("the pass without a stored login shows %q, want %q", got, SentinelNoCredentials)
	}
}
