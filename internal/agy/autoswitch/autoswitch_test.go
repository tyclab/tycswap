package autoswitch_test

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/autoswitch"
	"github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/platform"
)

func writeLiveToken(t *testing.T, email, accessToken string, exp time.Time) {
	t.Helper()
	_, err := authfile.WriteLiveAuth(map[string]any{
		"token": map[string]any{
			"access_token":  accessToken,
			"refresh_token": "rt-" + email,
			"expiry":        exp.UTC().Format(time.RFC3339),
		},
		"auth_method":    "consumer",
		"id_token_email": email,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAutoSwitcherGeminiBindingHysteresisAndWarning(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "true")
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFake(now)

	usages := map[string]map[string]any{
		"tok-a": {
			"five_hour": map[string]any{"pct": 20},
			"seven_day": map[string]any{"pct": 40},
			"scoped":    []any{map[string]any{"name": "Claude/GPT", "pct": 95}},
		},
		"tok-b": {
			"five_hour": map[string]any{"pct": 85},
			"seven_day": map[string]any{"pct": 15},
			"scoped":    []any{map[string]any{"name": "Claude/GPT", "pct": 5}},
		},
	}

	fc := &api.FakeClient{
		UsageFn: func(_ context.Context, payload map[string]any) api.UsageFetch {
			if u, ok := usages[authfile.AccessToken(payload)]; ok {
				return api.UsageFetch{Usage: u}
			}
			return api.UsageFetch{Sentinel: api.SentinelBadResponse}
		},
	}
	sw := switcher.New(switcher.Options{
		Root:        filepath.Join(t.TempDir(), "agy-store"),
		Clock:       clk,
		Client:      fc,
		Platform:    platform.Linux,
		Stdout:      &bytes.Buffer{},
		RunningPIDs: func() []int { return []int{4242} },
	})
	ctx := context.Background()
	writeLiveToken(t, "a@example.com", "tok-a", now.Add(time.Hour))
	_, _ = sw.Add(ctx, "first")
	writeLiveToken(t, "b@example.com", "tok-b", now.Add(time.Hour))
	_, _ = sw.Add(ctx, "second")
	_, _ = sw.SwitchTo(ctx, "first")

	eng := autoswitch.New(sw, 90, 10)
	// Claude/GPT at 95% does not trigger rotation while Gemini windows are 20% / 40%.
	if tick := eng.Tick(ctx, false); tick.Outcome != autoswitch.OutcomeOK {
		t.Fatalf("scoped-only high usage tick = %#v, want ok", tick)
	}

	// Gemini at 92% with candidate at 85% violates hysteresis 10 -> blocked.
	usages["tok-a"]["seven_day"] = map[string]any{"pct": 92}
	clk.Advance(time.Hour)
	if tick := eng.Tick(ctx, false); tick.Outcome != autoswitch.OutcomeBlocked {
		t.Fatalf("hysteresis tick = %#v, want blocked", tick)
	}

	// Lower candidate B to 15%: dry-run leaves active on 1, real tick switches to 2 and warns about overwrite.
	usages["tok-b"]["five_hour"] = map[string]any{"pct": 15}
	clk.Advance(time.Hour)
	if dry := eng.Tick(ctx, true); dry.Outcome != autoswitch.OutcomeOK || dry.SwitchedTo != "" {
		t.Fatalf("dry tick = %#v", dry)
	}
	tick := eng.Tick(ctx, false)
	if tick.Outcome != autoswitch.OutcomeSwitched || tick.SwitchedTo != "2" {
		t.Fatalf("real tick = %#v, want switched to 2", tick)
	}
	if !strings.Contains(tick.Human(), "overwrite antigravity-oauth-token") {
		t.Fatalf("tick warning missing overwrite notice: %q", tick.Human())
	}
}
