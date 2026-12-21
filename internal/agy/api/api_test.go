//go:build linux

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/lifecycle"
)

// Sanitized output recorded live from `agy usage --json` (agy 1.5.28; contains no email or token).
const realUsageFixture = `{"conversation_id":"","status":"SUCCESS","response":"Gemini Models\tWeekly Limit Remaining\t96%\t2026-12-17T11:33:06Z\nGemini Models\tFive Hour Limit Remaining\t85%\t2026-12-10T16:33:06Z\nClaude and GPT models\tWeekly Limit Remaining\t100%\t\nClaude and GPT models\tFive Hour Limit Remaining\t100%\t\n","duration_seconds":0,"num_turns":0,"usage":{"input_tokens":0,"output_tokens":0,"thinking_tokens":0,"cache_read_tokens":0,"total_tokens":0},"command":{"name":"usage","data":{"description":"Within each group, models share a weekly limit and a 5-hour limit.","groups":[{"name":"Gemini Models","description":"Models within this group: Gemini","buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.9601819515228271,"reset_time":"2026-12-17T11:33:06Z"},{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":0.849450945854187,"reset_time":"2026-12-10T16:33:06Z"}]},{"name":"Claude and GPT models","description":"Models within this group: Claude, GPT","buckets":[{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":1},{"id":"3p-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1}]}]}}}`

func mustDecodeFixture(t *testing.T, raw string) any {
	t.Helper()
	v, err := decodeJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return v
}

func TestBuildUsageResultRealFixture(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	doc := mustDecodeFixture(t, realUsageFixture).(map[string]any)
	doc["command"].(map[string]any)["data"].(map[string]any)["plan"] = "should-be-ignored"
	got := buildUsageResult(doc, now)
	if got == nil {
		t.Fatal("expected parsed usage result")
	}
	if _, hasPlan := got["plan"]; hasPlan {
		t.Fatalf("unexpected plan field in quota result: %v", got["plan"])
	}
	fh := got["five_hour"].(map[string]any)
	if fh["pct"] != 15.1 || fh["resets_at"] != "2026-12-10T16:33:06+00:00" {
		t.Fatalf("five_hour = %#v", fh)
	}
	sd := got["seven_day"].(map[string]any)
	if sd["pct"] != 4 || sd["resets_at"] != "2026-12-17T11:33:06+00:00" {
		t.Fatalf("seven_day = %#v", sd)
	}
	scoped := got["scoped"].([]any)
	if len(scoped) != 1 {
		t.Fatalf("scoped = %#v", scoped)
	}
	cg := scoped[0].(map[string]any)
	if cg["name"] != "Claude/GPT" || cg["pct"] != 0 {
		t.Fatalf("scoped[0] = %#v", cg)
	}
	if _, hasReset := cg["resets_at"]; hasReset {
		t.Fatalf("unused bucket should omit resets_at: %#v", cg)
	}
}

func wrapGroups(groups []any) map[string]any {
	return map[string]any{
		"status": "SUCCESS",
		"command": map[string]any{
			"name": "usage",
			"data": map[string]any{"groups": groups},
		},
	}
}

func TestBuildUsageResultBucketEdgeCases(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		input   any
		wantNil bool
		want7d  any
	}{
		{
			name: "explicit zero fraction means 100 pct used",
			input: wrapGroups([]any{map[string]any{
				"name": "Gemini Models",
				"buckets": []any{
					map[string]any{"id": "gemini-5h", "window": "5h", "remaining_fraction": json.Number("0.5")},
					map[string]any{"id": "gemini-weekly", "window": "weekly", "remaining_fraction": json.Number("0")},
				},
			}}),
			want7d: 100,
		},
		{
			name: "fuller of two buckets on one window wins",
			input: wrapGroups([]any{map[string]any{
				"name": "Gemini Models",
				"buckets": []any{
					map[string]any{"id": "gemini-weekly", "window": "weekly", "remaining_fraction": json.Number("0.9")},
					map[string]any{"id": "gemini-weekly-pro", "window": "weekly", "remaining_fraction": json.Number("0")},
				},
			}}),
			want7d: 100,
		},
		{
			name: "disabled bucket without fraction means 100 pct used",
			input: wrapGroups([]any{map[string]any{
				"name":    "Gemini Models",
				"buckets": []any{map[string]any{"id": "gemini-weekly", "window": "weekly", "disabled": true}},
			}}),
			want7d: 100,
		},
		{
			name: "zero remaining_amount means 100 pct used",
			input: wrapGroups([]any{map[string]any{
				"name":    "Gemini Models",
				"buckets": []any{map[string]any{"id": "gemini-weekly", "window": "weekly", "remaining_amount": json.Number("0")}},
			}}),
			want7d: 100,
		},
		{
			name: "positive remaining_amount without fraction rejects snapshot",
			input: wrapGroups([]any{map[string]any{
				"name": "Gemini Models",
				"buckets": []any{
					map[string]any{"id": "gemini-5h", "window": "5h", "remaining_fraction": json.Number("1")},
					map[string]any{"id": "gemini-weekly", "window": "weekly", "remaining_amount": json.Number("42")},
				},
			}}),
			wantNil: true,
		},
		{
			name: "missing fraction with active reset_time treated as depleted",
			input: wrapGroups([]any{map[string]any{
				"name":    "Gemini Models",
				"buckets": []any{map[string]any{"id": "gemini-weekly", "window": "weekly", "reset_time": "2026-12-17T00:00:00Z"}},
			}}),
			want7d: 100,
		},
		{
			name: "missing fraction without reset_time rejects whole primary snapshot",
			input: wrapGroups([]any{map[string]any{
				"name": "Gemini Models",
				"buckets": []any{
					map[string]any{"id": "gemini-5h", "window": "5h", "remaining_fraction": json.Number("1")},
					map[string]any{"id": "gemini-weekly", "window": "weekly"},
				},
			}}),
			wantNil: true,
		},
		{
			name: "unparseable secondary bucket rejects snapshot",
			input: wrapGroups([]any{
				map[string]any{
					"name":    "Gemini Models",
					"buckets": []any{map[string]any{"id": "gemini-5h", "window": "5h", "remaining_fraction": json.Number("1")}},
				},
				map[string]any{
					"name":    "Claude and GPT models",
					"buckets": []any{map[string]any{"id": "3p-weekly", "window": "weekly"}},
				},
			}),
			wantNil: true,
		},
		{
			name:    "non-SUCCESS status rejected",
			input:   map[string]any{"status": "ERROR", "command": map[string]any{"name": "usage", "data": map[string]any{"groups": []any{}}}},
			wantNil: true,
		},
		{
			name:    "raw legacy groups without command envelope rejected",
			input:   map[string]any{"groups": []any{map[string]any{"name": "Gemini Models", "buckets": []any{map[string]any{"id": "gemini-5h", "remaining_fraction": 0.5}}}}},
			wantNil: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildUsageResult(tc.input, now)
			if tc.wantNil {
				if got != nil {
					t.Fatalf("got %#v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("got nil, want result")
			}
			sd := got["seven_day"].(map[string]any)
			if sd["pct"] != tc.want7d {
				t.Fatalf("seven_day.pct = %#v, want %#v", sd["pct"], tc.want7d)
			}
		})
	}
}

func envMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok {
			m[k] = v
		}
	}
	return m
}

// isolateTemp points the staged HOMEs and the stale-stage sweep at a fresh
// directory, never at the host's temp dir.
func isolateTemp(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	return tmp
}

func samplePayload(email, at, rt string, exp time.Time) map[string]any {
	return map[string]any{
		"auth_method":    "consumer",
		"id_token_email": email,
		"token": map[string]any{
			"access_token":  at,
			"refresh_token": rt,
			"token_type":    "Bearer",
			"expiry":        exp.UTC().Format(time.RFC3339),
		},
	}
}

func TestCLIClientStagesLoginAndIsolatesEnv(t *testing.T) {
	isolateTemp(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/tmp/should-not-leak")
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	var stagedHome string
	client := &CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Now:      func() time.Time { return now },
		Run: func(_ context.Context, _ string, args, env []string) ([]byte, []byte, int, error) {
			if strings.Join(args, " ") != "usage --json" {
				t.Fatalf("args = %v", args)
			}
			em := envMap(env)
			if em["AGY_CLI_FORCE_FILE_TOKEN_STORAGE"] != "true" || em["AGY_CLI_DISABLE_AUTO_UPDATE"] != "true" {
				t.Fatalf("missing file storage or auto-update env: %v", em)
			}
			if _, leaked := em["DBUS_SESSION_BUS_ADDRESS"]; leaked {
				t.Fatal("DBUS_SESSION_BUS_ADDRESS leaked into subprocess env")
			}
			stagedHome = em["HOME"]
			tokPath := filepath.Join(stagedHome, ".gemini", "antigravity-cli", "antigravity-oauth-token")
			raw, err := os.ReadFile(tokPath)
			if err != nil {
				t.Fatalf("read staged token: %v", err)
			}
			if !bytes.Contains(raw, []byte("secret-rt")) {
				t.Fatalf("staged login lacks its refresh_token, so agy cannot renew an expired copy: %s", raw)
			}
			if runtime.GOOS != "windows" {
				fi, err := os.Stat(tokPath)
				if err != nil {
					t.Fatal(err)
				}
				if fi.Mode().Perm() != 0o600 {
					t.Fatalf("staged token mode = %o, want 0600", fi.Mode().Perm())
				}
			}
			if err := os.WriteFile(tokPath, []byte(`{"auth_method":"consumer","id_token_email":"a@example.com","token":{"access_token":"refreshed","refresh_token":"secret-rt"}}`), 0o600); err != nil {
				t.Fatal(err)
			}
			return []byte(realUsageFixture), nil, 0, nil
		},
	}

	orig := samplePayload("a@example.com", "at-live", "secret-rt", now.Add(time.Hour))
	res := client.FetchUsage(context.Background(), orig)
	if res.Usage == nil || res.Sentinel != "" {
		t.Fatalf("unexpected result: %#v", res)
	}
	if authfile.AccessToken(res.UpdatedPayload) != "refreshed" {
		t.Fatalf("agy's rewrite of the staged copy must come back to the caller: %#v", res.UpdatedPayload)
	}
	if orig["token"].(map[string]any)["refresh_token"] != "secret-rt" {
		t.Fatal("caller payload was mutated")
	}
	if _, err := os.Stat(stagedHome); !os.IsNotExist(err) {
		t.Fatalf("temp HOME %s was not deleted", stagedHome)
	}
}

// A tycswap killed mid-read leaves its staged HOME, with a copy of the login, behind; the next read removes it.
func TestCLIClientSweepsStaleStagedHomes(t *testing.T) {
	tmp := isolateTemp(t)
	now := time.Now()
	stale, fresh := filepath.Join(tmp, "tycswap-agy-stale"), filepath.Join(tmp, "tycswap-agy-fresh")
	for _, d := range []string{stale, fresh} {
		if err := os.MkdirAll(filepath.Join(d, ".gemini"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(stale, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	client := &CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Now:      func() time.Time { return now },
		Run: func(context.Context, string, []string, []string) ([]byte, []byte, int, error) {
			return []byte(realUsageFixture), nil, 0, nil
		},
	}
	if res := client.FetchUsage(context.Background(), samplePayload("a@example.com", "at", "rt", now.Add(time.Hour))); res.Usage == nil {
		t.Fatalf("fetch failed: %#v", res)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("a staged HOME older than any read was left behind")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("a staged HOME of a read that may still run was removed")
	}
}

// An idle agy leaves the live access token expired after an hour; agy renews the staged copy itself.
func TestCLIClientExpiredLoginStillReadsQuota(t *testing.T) {
	isolateTemp(t)
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	called := false
	client := &CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Now:      func() time.Time { return now },
		Run: func(context.Context, string, []string, []string) ([]byte, []byte, int, error) {
			called = true
			return []byte(realUsageFixture), nil, 0, nil
		},
	}
	res := client.FetchUsage(context.Background(), samplePayload("a@example.com", "at-old", "secret-rt", now.Add(-time.Minute)))
	if !called || res.Usage == nil || res.Sentinel != "" {
		t.Fatalf("called=%v res=%#v, want agy run and quota read", called, res)
	}
}

func TestCLIClientCapturesMatchingRefreshOnly(t *testing.T) {
	isolateTemp(t)
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	runWithRewrite := func(rewritten string, exitCode int) UsageFetch {
		client := &CLIClient{
			LookPath: func(string) (string, error) { return "/fake/agy", nil },
			Now:      func() time.Time { return now },
			Run: func(_ context.Context, _ string, _, env []string) ([]byte, []byte, int, error) {
				tokPath := filepath.Join(envMap(env)["HOME"], ".gemini", "antigravity-cli", "antigravity-oauth-token")
				raw, err := os.ReadFile(tokPath)
				if err != nil || !bytes.Contains(raw, []byte("secret-rt")) {
					t.Fatalf("staged login must include refresh_token: %v", err)
				}
				if err := os.WriteFile(tokPath, []byte(rewritten), 0o600); err != nil {
					t.Fatal(err)
				}
				if exitCode != 0 {
					return nil, []byte("transient"), exitCode, errors.New("exit")
				}
				return []byte(realUsageFixture), nil, 0, nil
			},
		}
		return client.FetchUsage(context.Background(), samplePayload("a@example.com", "at-old", "secret-rt", now.Add(-time.Minute)))
	}

	ok := runWithRewrite(`{"auth_method":"consumer","id_token_email":"A@example.com","token":{"access_token":"at-new","refresh_token":"rt-new"}}`, 0)
	if ok.UpdatedPayload == nil || ok.UpdatedPayload["token"].(map[string]any)["access_token"] != "at-new" {
		t.Fatalf("expected matching UpdatedPayload, got %#v", ok.UpdatedPayload)
	}
	onErr := runWithRewrite(`{"auth_method":"consumer","id_token_email":"a@example.com","token":{"access_token":"at-new","refresh_token":"rt-new"}}`, 1)
	if onErr.Sentinel != SentinelCLIError || onErr.UpdatedPayload == nil {
		t.Fatalf("expected rotated payload preserved on post-refresh error: %#v", onErr)
	}
	mismatch := runWithRewrite(`{"auth_method":"consumer","id_token_email":"other@example.com","token":{"access_token":"at-other"}}`, 0)
	if mismatch.UpdatedPayload != nil {
		t.Fatalf("expected mismatched account rewrite ignored: %#v", mismatch.UpdatedPayload)
	}
	corrupt := runWithRewrite(`{broken`, 0)
	if corrupt.UpdatedPayload != nil {
		t.Fatalf("expected corrupt rewrite ignored: %#v", corrupt.UpdatedPayload)
	}
	// Kept, it would replace the account's stored login and lose its refresh token.
	dropped := runWithRewrite(`{"auth_method":"consumer","id_token_email":"a@example.com","token":{"access_token":"at-new"}}`, 0)
	if dropped.UpdatedPayload != nil {
		t.Fatalf("a rewrite without the refresh token was kept: %#v", dropped.UpdatedPayload)
	}
}

// A read whose pass has stopped stages no copy of the login and runs no agy.
func TestCLIClientStagesNothingAfterAStop(t *testing.T) {
	tmp := isolateTemp(t)
	ran := false
	client := &CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Run: func(context.Context, string, []string, []string) ([]byte, []byte, int, error) {
			ran = true
			return []byte(realUsageFixture), nil, 0, nil
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := client.FetchUsage(ctx, samplePayload("a@example.com", "at", "rt", time.Now().Add(time.Hour)))
	if ran || res.Sentinel != SentinelCanceled {
		t.Fatalf("after the stop agy ran %v, sentinel %q", ran, res.Sentinel)
	}
	if staged, _ := filepath.Glob(filepath.Join(tmp, stageDirPattern)); len(staged) != 0 {
		t.Fatalf("staged after the stop: %v", staged)
	}
}

// A signal, or an exit that leaves a read running, runs the registered
// cleanups: agy is stopped, its staged login removed, and no later read
// stages one.
func TestCLIClientProcessEndRemovesStagedLogin(t *testing.T) {
	tmp := isolateTemp(t)
	t.Cleanup(ReopenStages)
	started := make(chan string, 1)
	runs := 0
	client := &CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Run: func(ctx context.Context, _ string, _, env []string) ([]byte, []byte, int, error) {
			runs++
			started <- envMap(env)["HOME"]
			select {
			case <-ctx.Done():
				return nil, nil, -1, errors.New("signal: killed")
			case <-time.After(5 * time.Second):
				return []byte(realUsageFixture), nil, 0, nil
			}
		},
	}
	payload := samplePayload("a@example.com", "at", "rt", time.Now().Add(time.Hour))
	done := make(chan UsageFetch, 1)
	go func() { done <- client.FetchUsage(context.Background(), payload) }()
	home := <-started
	lifecycle.RunCleanups()
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("the staged login outlived the cleanups: %v", err)
	}
	if res := <-done; res.Sentinel != SentinelCanceled {
		t.Fatalf("the stopped read = %#v, want %q", res, SentinelCanceled)
	}
	if res := client.FetchUsage(context.Background(), payload); runs != 1 || res.Sentinel != SentinelCanceled {
		t.Fatalf("a read after the cleanups ran agy (%d runs), sentinel %q", runs, res.Sentinel)
	}
	if staged, _ := filepath.Glob(filepath.Join(tmp, stageDirPattern)); len(staged) != 0 {
		t.Fatalf("staged after the cleanups: %v", staged)
	}
}

// The cleanups end staging also when they run before the process's first
// read: a read that starts after them stages no login.
func TestCLIClientStagesNothingOnceCleanupsRan(t *testing.T) {
	tmp := isolateTemp(t)
	t.Cleanup(ReopenStages)
	lifecycle.RunCleanups()
	ran := false
	client := &CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Run: func(context.Context, string, []string, []string) ([]byte, []byte, int, error) {
			ran = true
			return []byte(realUsageFixture), nil, 0, nil
		},
	}
	res := client.FetchUsage(context.Background(), samplePayload("a@example.com", "at", "rt", time.Now().Add(time.Hour)))
	if ran || res.Sentinel != SentinelCanceled {
		t.Fatalf("after the cleanups agy ran %v, sentinel %q", ran, res.Sentinel)
	}
	if staged, _ := filepath.Glob(filepath.Join(tmp, stageDirPattern)); len(staged) != 0 {
		t.Fatalf("staged after the cleanups: %v", staged)
	}
}

// A process agy leaves holding its output does not keep a stopped read
// waiting past closeStages' wait.
func TestStoppedRunReturnsWhileItsChildHoldsTheOutput(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs a POSIX sh")
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	begun := time.Now()
	_, _, _, _ = runCLI(ctx, sh, []string{"-c", "sleep 5 & exec sleep 5"}, nil)
	if took := time.Since(begun); took >= stageStopWait {
		t.Fatalf("the stopped run returned after %v, past closeStages' %v", took, stageStopWait)
	}
}

func TestCLIClientErrorSentinels(t *testing.T) {
	isolateTemp(t)
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	payload := samplePayload("a@example.com", "at", "rt", now.Add(time.Hour))

	missing := (&CLIClient{LookPath: func(string) (string, error) { return "", errors.New("not found") }, Now: func() time.Time { return now }}).FetchUsage(context.Background(), payload)
	if missing.Sentinel != SentinelCLINotFound {
		t.Fatalf("missing binary = %q", missing.Sentinel)
	}

	cases := []struct {
		name     string
		stdout   string
		stderr   string
		exitCode int
		err      error
		want     string
	}{
		{"sign-in prompt", "", "Error: Please sign in to view account usage.", 1, errors.New("exit"), SentinelReloginRequired},
		{"timeout", "", "", -1, context.DeadlineExceeded, SentinelTimeout},
		{"non-zero exit", "", "boom", 2, errors.New("exit"), SentinelCLIError},
		{"invalid json", "{bad", "", 0, nil, SentinelBadResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &CLIClient{
				LookPath: func(string) (string, error) { return "/fake/agy", nil },
				Now:      func() time.Time { return now },
				Run: func(context.Context, string, []string, []string) ([]byte, []byte, int, error) {
					return []byte(tc.stdout), []byte(tc.stderr), tc.exitCode, tc.err
				},
			}
			if got := c.FetchUsage(context.Background(), payload).Sentinel; got != tc.want {
				t.Fatalf("sentinel = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLookPathFallback(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := func(string) (string, error) { return "", exec.ErrNotFound }
	if _, err := lookPath("agy", "linux", home, missing); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("missing fallback err = %v, want ErrNotFound", err)
	}

	unixBin := filepath.Join(binDir, "agy")
	if err := os.WriteFile(unixBin, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if _, err := lookPath("agy", "linux", home, missing); !errors.Is(err, exec.ErrNotFound) {
			t.Fatalf("non-executable fallback err = %v, want ErrNotFound", err)
		}
		if err := os.Chmod(unixBin, 0o755); err != nil {
			t.Fatal(err)
		}
		got, err := lookPath("agy", "linux", home, missing)
		if err != nil || got != unixBin {
			t.Fatalf("unix fallback = (%q, %v), want (%q, nil)", got, err, unixBin)
		}
	}

	fromPath, err := lookPath("agy", "linux", home, func(string) (string, error) { return "/usr/bin/agy", nil })
	if err != nil || fromPath != "/usr/bin/agy" {
		t.Fatalf("PATH hit = (%q, %v), want (/usr/bin/agy, nil)", fromPath, err)
	}
	if _, err := lookPath("./agy", "linux", home, missing); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("explicit path err = %v, want ErrNotFound", err)
	}

	winBin := filepath.Join(binDir, "agy.exe")
	if err := os.WriteFile(winBin, []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotWin, err := lookPath("agy", "windows", home, missing)
	if err != nil || gotWin != winBin {
		t.Fatalf("windows fallback = (%q, %v), want (%q, nil)", gotWin, err, winBin)
	}
	if _, err := lookPath(`sub\agy`, "windows", home, missing); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("windows explicit path err = %v, want ErrNotFound", err)
	}
}
