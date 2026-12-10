package switcher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/store"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/testutil"
)

func isolateAgyHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "true")
	testutil.Unsetenv(t, "AGY_UNIFIED_LOGIN")
}

// A shell's AGY_UNIFIED_LOGIN would send the tests' reads and writes to the unified file.
func TestIsolateAgyHomeClearsTheUnifiedLoginSwitch(t *testing.T) {
	testutil.Setenv(t, "AGY_UNIFIED_LOGIN", "true")
	isolateAgyHome(t)
	if v, ok := os.LookupEnv("AGY_UNIFIED_LOGIN"); ok {
		t.Fatalf("AGY_UNIFIED_LOGIN=%q survives isolateAgyHome", v)
	}
}

func tokenPayload(email, at, rt string, exp time.Time) map[string]any {
	return map[string]any{
		"auth_method":    "consumer",
		"id_token_email": email,
		"token": map[string]any{
			"access_token":  at,
			"refresh_token": rt,
			"expiry":        exp.UTC().Format(time.RFC3339),
		},
	}
}

func TestSwitcherCapturesOutgoingAlreadyActiveAndRollback(t *testing.T) {
	isolateAgyHome(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	fc := &api.FakeClient{
		UsageFn: func(context.Context, map[string]any) api.UsageFetch {
			return api.UsageFetch{Usage: map[string]any{"five_hour": map[string]any{"pct": 10}}}
		},
	}
	sw := New(Options{
		Root:        filepath.Join(t.TempDir(), "agy-store"),
		Clock:       clock.NewFake(now),
		Client:      fc,
		Platform:    platform.Linux,
		Stdout:      &bytes.Buffer{},
		RunningPIDs: func() []int { return nil },
	})
	ctx := context.Background()
	if _, err := authfile.WriteLiveAuth(tokenPayload("a@example.com", "at-a-1", "rt-a", now.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := sw.Add(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := authfile.WriteLiveAuth(tokenPayload("b@example.com", "at-b-1", "rt-b", now.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := sw.Add(ctx, "second"); err != nil {
		t.Fatal(err)
	}

	// Simulate running agy on account A refreshing the live file even while registry activeAccountKey still says B.
	if _, err := authfile.WriteLiveAuth(tokenPayload("a@example.com", "at-a-refreshed", "rt-a-2", now.Add(2*time.Hour))); err != nil {
		t.Fatal(err)
	}

	// Already-active switch to A must not invoke writeLive.
	writes := 0
	sw.writeLive = func(p map[string]any) (string, error) {
		writes++
		return authfile.WriteLiveAuth(p)
	}
	res, err := sw.SwitchTo(ctx, "1")
	if err != nil || !res.AlreadyActive || writes != 0 {
		t.Fatalf("already-active = %#v err=%v writes=%d", res, err, writes)
	}

	// Switch to B captures A's refreshed live token first.
	if _, err := sw.SwitchTo(ctx, "2"); err != nil {
		t.Fatalf("SwitchTo 2: %v", err)
	}
	snapA := sw.Store().ReadSnapshot(authfile.AccountKey("consumer", "a@example.com"))
	if authfile.AccessToken(snapA) != "at-a-refreshed" {
		t.Fatalf("captured A access token = %q, want at-a-refreshed", authfile.AccessToken(snapA))
	}

	// Failed writeLive rolls back live login and activeAccountKey to B.
	failNext := true
	sw.writeLive = func(p map[string]any) (string, error) {
		if failNext {
			failNext = false
			_, _ = authfile.WriteLiveAuth(tokenPayload("partial@example.com", "partial", "rt", now.Add(time.Hour)))
			return "", errors.New("disk full")
		}
		return authfile.WriteLiveAuth(p)
	}
	if _, err := sw.SwitchTo(ctx, "1"); err == nil {
		t.Fatal("expected SwitchTo failure when writeLive fails")
	}
	if sw.CurrentAccountNumber() != "2" || sw.Store().ActiveKey() != authfile.AccountKey("consumer", "b@example.com") {
		t.Fatalf("rollback left current=%q activeKey=%q", sw.CurrentAccountNumber(), sw.Store().ActiveKey())
	}
}

func TestSwitcherKeepsRefreshedCopiesOutOfTheLiveLogin(t *testing.T) {
	isolateAgyHome(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFake(now)
	var sw *Switcher
	switchDuringFetch := false

	fc := &api.FakeClient{
		UsageFn: func(_ context.Context, payload map[string]any) api.UsageFetch {
			email := authfile.ParseIdentity(payload).Email
			if email == "b@example.com" {
				if switchDuringFetch {
					_, _ = authfile.WriteLiveAuth(tokenPayload("b@example.com", "at-b-live", "rt-b", now.Add(3*time.Hour)))
				}
				return api.UsageFetch{
					Usage:          map[string]any{"five_hour": map[string]any{"pct": 20}},
					UpdatedPayload: tokenPayload("b@example.com", "at-b-refreshed", "rt-b-new", now.Add(2*time.Hour)),
				}
			}
			return api.UsageFetch{
				Usage:          map[string]any{"five_hour": map[string]any{"pct": 10}},
				UpdatedPayload: tokenPayload("a@example.com", "at-a-refreshed", "rt-a", now.Add(2*time.Hour)),
			}
		},
	}
	sw = New(Options{Root: filepath.Join(t.TempDir(), "agy-store"), Clock: clk, Client: fc, Platform: platform.Linux, Stdout: &bytes.Buffer{}, RunningPIDs: func() []int { return nil }})
	ctx := context.Background()
	_, _ = authfile.WriteLiveAuth(tokenPayload("b@example.com", "at-b-orig", "rt-b", now.Add(-time.Minute)))
	_, _ = sw.Add(ctx, "")
	_, _ = authfile.WriteLiveAuth(tokenPayload("a@example.com", "at-a-orig", "rt-a", now.Add(time.Hour)))
	_, _ = sw.Add(ctx, "")

	clk.Advance(time.Hour)
	_ = sw.AccountsSnapshot(ctx, nil)
	keyA := authfile.AccountKey("consumer", "a@example.com")
	if got := authfile.AccessToken(authfile.ReadLivePayload()); got != "at-a-orig" {
		t.Fatalf("active account's refreshed copy reached the live login: %q", got)
	}
	if got := authfile.AccessToken(sw.Store().ReadSnapshot(keyA)); got != "at-a-refreshed" {
		t.Fatalf("active account's refreshed copy was not kept in its snapshot: %q", got)
	}
	snapB := sw.Store().ReadSnapshot(authfile.AccountKey("consumer", "b@example.com"))
	if authfile.AccessToken(snapB) != "at-b-refreshed" {
		t.Fatalf("inactive snapshot not updated: %q", authfile.AccessToken(snapB))
	}

	// A refreshed copy never replaces a stored one that expires later; B also becomes active mid-pass.
	_ = sw.Store().WriteSnapshot(authfile.AccountKey("consumer", "b@example.com"), tokenPayload("b@example.com", "at-b-kept", "rt-b", now.Add(5*time.Hour)))
	// A running agy has just refreshed A's live login, so A's read takes it; B's read then writes B live.
	_, _ = authfile.WriteLiveAuth(tokenPayload("a@example.com", "at-a-running", "rt-a", now.Add(10*time.Hour)))
	switchDuringFetch = true
	clk.Advance(2 * time.Hour)
	snap := sw.AccountsSnapshot(ctx, nil)
	for _, acc := range snap.Accounts {
		if acc.Email != "a@example.com" {
			continue
		}
		if win, _ := acc.Usage.LastGood["five_hour"].(map[string]any); win == nil || fmt.Sprint(win["pct"]) != "10" {
			t.Fatalf("slot A shows another account's quota after the live login changed mid-pass: %v", acc.Usage.LastGood)
		}
	}
	snapB = sw.Store().ReadSnapshot(authfile.AccountKey("consumer", "b@example.com"))
	if authfile.AccessToken(snapB) != "at-b-kept" {
		t.Fatalf("a refreshed copy replaced a stored login that expires later: %q", authfile.AccessToken(snapB))
	}
}

// Add leaves the quota read to the background pass, so a dashboard's add holds
// its mutation lock for no agy usage --json.
func TestAddLeavesTheQuotaReadToTheBackground(t *testing.T) {
	isolateAgyHome(t)
	var fetches atomic.Int32
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		fetches.Add(1)
		return api.UsageFetch{Usage: map[string]any{"five_hour": map[string]any{"pct": 10}}}
	}}
	sw := New(Options{Root: filepath.Join(t.TempDir(), "agy-store"), Client: fc, Platform: platform.Linux, Stdout: &bytes.Buffer{}, RunningPIDs: func() []int { return nil }})
	if _, err := authfile.WriteLiveAuth(tokenPayload("a@example.com", "at-a", "rt-a", time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := sw.Add(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if n := fetches.Load(); n != 0 {
		t.Fatalf("Add ran agy usage itself (%d reads)", n)
	}
	_ = sw.CachedSnapshot(ctx)
	if !sw.WaitBackground(5*time.Second) || fetches.Load() != 1 {
		t.Fatalf("the background pass read the added account %d times, want 1", fetches.Load())
	}
}

func TestSwitcherZeroSlotsSkipsLiveRead(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sw := New(Options{Root: filepath.Join(t.TempDir(), "agy-store"), Platform: platform.Linux, Stdout: &bytes.Buffer{}})
	sw.readLive = func() map[string]any {
		t.Error("the live login (and its keyring entry) was read with no Agy account stored")
		return nil
	}
	if snap := sw.AccountsSnapshot(context.Background(), nil); len(snap.Accounts) != 0 {
		t.Fatalf("expected empty snapshot, got %#v", snap.Accounts)
	}
	if st := sw.Status(context.Background()); st.Slot != nil || st.TotalManaged != 0 {
		t.Fatalf("expected empty status, got %#v", st)
	}
}

func TestBindingPctUsesGeminiWindowsOnly(t *testing.T) {
	got := BindingPct(map[string]any{
		"five_hour": map[string]any{"pct": 20},
		"seven_day": map[string]any{"pct": 45},
		"scoped":    []any{map[string]any{"name": "Claude/GPT", "pct": 99}},
	})
	if got == nil || *got != 45 {
		t.Fatalf("BindingPct = %v, want 45", got)
	}
}

func TestSwitcherVerbsAndDiagnostics(t *testing.T) {
	isolateAgyHome(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	fc := &api.FakeClient{
		UsageFn: func(_ context.Context, payload map[string]any) api.UsageFetch {
			pct := 25
			if authfile.AccessToken(payload) == "tok-1" {
				pct = 75
			}
			return api.UsageFetch{Usage: map[string]any{
				"five_hour": map[string]any{"pct": pct},
				"seven_day": map[string]any{"pct": pct},
			}}
		},
	}
	sw := New(Options{
		Root:        filepath.Join(t.TempDir(), "agy-store"),
		Clock:       clock.NewFake(now),
		Client:      fc,
		Platform:    platform.Linux,
		Stdout:      &bytes.Buffer{},
		Stdin:       strings.NewReader("n\n"),
		RunningPIDs: func() []int { return nil },
	})
	ctx := context.Background()

	_, _ = authfile.WriteLiveAuth(map[string]any{"access_token": "tok-no-email"})
	if _, err := sw.Add(ctx, ""); err == nil {
		t.Fatal("expected Add without email identity to fail")
	}

	_, _ = authfile.WriteLiveAuth(tokenPayload("one@example.com", "tok-1", "secret-refresh-1", now.Add(30*time.Minute)))
	s1, err := sw.Add(ctx, "first")
	if err != nil || s1.Alias != "first" {
		t.Fatalf("Add 1 = %#v, %v", s1, err)
	}
	_, _ = authfile.WriteLiveAuth(tokenPayload("two@example.com", "tok-2", "secret-refresh-2", now.Add(2*time.Hour)))
	if _, err := sw.Add(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if rot, err := sw.Rotate(ctx); err != nil || rot.Number != "1" {
		t.Fatalf("Rotate = %#v, %v", rot, err)
	}
	if best, err := sw.SwitchBest(ctx); err != nil || best.Number != "2" {
		t.Fatalf("SwitchBest = %#v, %v", best, err)
	}
	if _, alias, err := sw.Alias("2", "work"); err != nil || alias != "work" {
		t.Fatalf("Alias = %q, %v", alias, err)
	}
	if _, err := sw.UnsetAlias("work"); err != nil {
		t.Fatal(err)
	}
	if _, err := sw.SetAccountDisabled("1", true); err != nil {
		t.Fatal(err)
	}
	if nums := sw.SwitchableAccountNumbers(); len(nums) != 1 || nums[0] != "2" {
		t.Fatalf("SwitchableAccountNumbers = %v", nums)
	}
	_, _ = sw.SetAccountDisabled("1", false)
	if _, _, err := sw.Swap("1", "2"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := sw.Move("2", "3"); err != nil {
		t.Fatal(err)
	}
	st := sw.Status(ctx)
	if st.JSON()["provider"] != ProviderID {
		t.Fatalf("Status provider = %v", st.JSON()["provider"])
	}
	var rendered bytes.Buffer
	st.Render(&rendered)
	if !strings.Contains(rendered.String(), "Agy-") {
		t.Fatalf("render = %q", rendered.String())
	}
	ts, err := sw.TokenStatus("1")
	if err != nil {
		t.Fatal(err)
	}
	rawTS, _ := json.Marshal(ts)
	if strings.Contains(string(rawTS), "secret-refresh") || strings.Contains(string(rawTS), "tok-") {
		t.Fatalf("TokenStatus leaked secret material: %s", rawTS)
	}
	if removed, err := sw.Remove("3", false); err != nil || removed {
		t.Fatalf("declined Remove = %v, %v", removed, err)
	}
	if removed, err := sw.Remove("3", true); err != nil || !removed {
		t.Fatalf("confirmed Remove = %v, %v", removed, err)
	}
}

// While no agy runs, the live login's access token stays expired; quota reads of
// the active account must not have agy mint a new one at every poll.
func TestSwitcherIdleActiveRefreshesOncePerTokenLifetime(t *testing.T) {
	isolateAgyHome(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFake(now)
	fetches, mints := 0, 0
	fc := &api.FakeClient{
		UsageFn: func(_ context.Context, payload map[string]any) api.UsageFetch {
			fetches++
			res := api.UsageFetch{Usage: map[string]any{"five_hour": map[string]any{"pct": 10}}}
			if exp := authfile.AccessTokenExpiry(payload); exp == nil || *exp <= clock.Seconds(clk) {
				mints++
				res.UpdatedPayload = tokenPayload("a@example.com", fmt.Sprintf("at-%d", mints), "rt-a", clk.Now().Add(3599*time.Second))
			}
			return res
		},
	}
	sw := New(Options{Root: filepath.Join(t.TempDir(), "agy-store"), Clock: clk, Client: fc, Platform: platform.Linux, Stdout: &bytes.Buffer{}, RunningPIDs: func() []int { return nil }})
	ctx := context.Background()
	_, _ = authfile.WriteLiveAuth(tokenPayload("a@example.com", "at-0", "rt-a", now.Add(-time.Minute)))
	if _, err := sw.Add(ctx, ""); err != nil {
		t.Fatal(err)
	}
	for elapsed := time.Duration(0); elapsed < 2*time.Hour; elapsed += time.Minute {
		_ = sw.AccountsSnapshot(ctx, nil)
		clk.Advance(time.Minute)
	}
	t.Logf("2 h of polls: %d quota reads, %d token refreshes", fetches, mints)
	if mints > 2 {
		t.Fatalf("%d token refreshes in 2 h of quota reads (%d reads), want at most one per token lifetime", mints, fetches)
	}
	if got := authfile.AccessToken(authfile.ReadLivePayload()); got != "at-0" {
		t.Fatalf("the live login was written: %q", got)
	}
}

// A dashboard build or TUI poll reads the live login once and starts a background
// quota read only when an account is due.
func TestCachedSnapshotReadsLiveOnceAndReadsQuotaOnlyWhenDue(t *testing.T) {
	isolateAgyHome(t)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFake(now)
	var fetches atomic.Int32
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch {
		fetches.Add(1)
		return api.UsageFetch{Usage: map[string]any{"five_hour": map[string]any{"pct": 10}}}
	}}
	sw := New(Options{Root: filepath.Join(t.TempDir(), "agy-store"), Clock: clk, Client: fc, Platform: platform.Linux, Stdout: &bytes.Buffer{}, RunningPIDs: func() []int { return nil }})
	ctx := context.Background()
	_, _ = authfile.WriteLiveAuth(tokenPayload("a@example.com", "at-a", "rt-a", now.Add(time.Hour)))
	if _, err := sw.Add(ctx, ""); err != nil {
		t.Fatal(err)
	}
	_ = sw.AccountsSnapshot(ctx, nil)
	var liveReads atomic.Int32
	sw.readLive = func() map[string]any { liveReads.Add(1); return authfile.ReadLivePayload() }

	snap := sw.CachedSnapshot(ctx)
	if !sw.WaitBackground(5*time.Second) || liveReads.Load() != 1 || fetches.Load() != 1 || snap.ActiveNumber != "1" {
		t.Fatalf("nothing due: %d live reads (want 1), %d quota reads (want 1), active %q", liveReads.Load(), fetches.Load(), snap.ActiveNumber)
	}
	clk.Advance(time.Hour)
	_ = sw.CachedSnapshot(ctx)
	if !sw.WaitBackground(5*time.Second) || fetches.Load() != 2 {
		t.Fatalf("an account due: %d quota reads, want 2", fetches.Load())
	}
}

// Stopping a dashboard or the TUI ends a running background read and deletes
// its staged copy of the login before the process exits.
func TestWaitBackgroundEndsTheReadAndDeletesItsStagedLogin(t *testing.T) {
	isolateAgyHome(t)
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	started := make(chan struct{})
	client := &api.CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Run: func(ctx context.Context, _ string, _, _ []string) ([]byte, []byte, int, error) {
			close(started)
			<-ctx.Done()
			return nil, nil, -1, ctx.Err()
		},
	}
	sw := New(Options{Root: filepath.Join(t.TempDir(), "agy-store"), Client: client, Platform: platform.Linux, Stdout: &bytes.Buffer{}, RunningPIDs: func() []int { return nil }})
	key := authfile.AccountKey("consumer", "a@example.com")
	if _, err := sw.Store().UpsertSlot(key, store.Upsert{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := sw.Store().WriteSnapshot(key, tokenPayload("a@example.com", "at-a", "rt-a", time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer sw.WaitBackground(5 * time.Second)
	defer cancel()
	sw.RefreshInBackground(ctx)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the background read never started agy")
	}
	if staged, _ := filepath.Glob(filepath.Join(tmp, "tycswap-agy-*")); len(staged) != 1 {
		t.Fatalf("staged HOMEs while agy runs = %v, want one", staged)
	}
	cancel()
	if !sw.WaitBackground(5 * time.Second) {
		t.Fatal("the background read outlived its canceled context")
	}
	if staged, _ := filepath.Glob(filepath.Join(tmp, "tycswap-agy-*")); len(staged) != 0 {
		t.Fatalf("a staged copy of the login was left behind: %v", staged)
	}
	// After the stop no new read starts: a state build or TUI poll that comes later
	// stages nothing, even for an account that is due.
	keyB := authfile.AccountKey("consumer", "b@example.com")
	if _, err := sw.Store().UpsertSlot(keyB, store.Upsert{Email: "b@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := sw.Store().WriteSnapshot(keyB, tokenPayload("b@example.com", "at-b", "rt-b", time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	runs := 0
	client.Run = func(context.Context, string, []string, []string) ([]byte, []byte, int, error) {
		runs++
		return nil, nil, -1, context.Canceled
	}
	sw.RefreshInBackground(ctx)
	_ = sw.CachedSnapshot(ctx)
	if !sw.WaitBackground(5*time.Second) || runs != 0 {
		t.Fatalf("a read started after the stop: agy ran %d time(s)", runs)
	}
}

// A panic in the background read must not end the dashboard, and it is written to tycswap.log.
func TestBackgroundReadPanicIsLogged(t *testing.T) {
	testutil.IsolateHome(t)
	t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "true")
	fc := &api.FakeClient{UsageFn: func(context.Context, map[string]any) api.UsageFetch { panic("boom") }}
	sw := New(Options{Root: filepath.Join(t.TempDir(), "agy-store"), Client: fc, Platform: platform.Linux, Stdout: &bytes.Buffer{}, RunningPIDs: func() []int { return nil }})
	key := authfile.AccountKey("consumer", "a@example.com")
	if _, err := sw.Store().UpsertSlot(key, store.Upsert{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := sw.Store().WriteSnapshot(key, tokenPayload("a@example.com", "at-a", "rt-a", time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	sw.RefreshInBackground(context.Background())
	if !sw.WaitBackground(5 * time.Second) {
		t.Fatal("the background read did not end")
	}
	raw, _ := os.ReadFile(filepath.Join(paths.GetBackupRoot(), "tycswap.log"))
	if !strings.Contains(string(raw), "Agy background quota read failed: boom") {
		t.Fatalf("tycswap.log = %q", raw)
	}
}
