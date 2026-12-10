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
	"github.com/tyclab/tycswap/internal/platform"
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
