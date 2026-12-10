package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/agy/authfile"
	agyauto "github.com/tyclab/tycswap/internal/agy/autoswitch"
	"github.com/tyclab/tycswap/internal/agy/procdetect"
	agystore "github.com/tyclab/tycswap/internal/agy/store"
	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/web"
)

func agyHome(t *testing.T, pids []int, usageFn func(ctx context.Context, payload map[string]any) api.UsageFetch) (string, keychain.KeychainClient) {
	t.Helper()
	cleanHome(t)
	home := os.Getenv("HOME")
	agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
	testutil.Setenv(t, "XDG_DATA_HOME", filepath.Join(home, "data"))
	if err := os.MkdirAll(agyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	kc := keychain.NewFake()
	client := &api.FakeClient{UsageFn: usageFn}
	mk := func(s ioStreams) *agyswitcher.Switcher {
		return agyswitcher.New(agyswitcher.Options{
			Keychain:    kc,
			Platform:    platform.Linux,
			Client:      client,
			Stdout:      s.out,
			Stdin:       s.in,
			RunningPIDs: func() []int { return pids },
		})
	}
	prevSw, prevQuiet := newAgySwitcher, newQuietAgySwitcher
	newAgySwitcher = mk
	newQuietAgySwitcher = func() *agyswitcher.Switcher { return mk(ioStreams{out: bytes.NewBuffer(nil)}) }
	t.Cleanup(func() {
		newAgySwitcher = prevSw
		newQuietAgySwitcher = prevQuiet
	})
	t.Cleanup(func() { setSigintNote("") })
	apiLog, procLog := api.Log, procdetect.Log
	t.Cleanup(func() { api.Log, procdetect.Log = apiLog, procLog })
	return home, kc
}

func offlineAgyUsage(t *testing.T) func(context.Context, map[string]any) api.UsageFetch {
	return func(context.Context, map[string]any) api.UsageFetch {
		t.Errorf("no usage fetch should be made")
		return api.UsageFetch{Sentinel: api.SentinelCLIError}
	}
}

func makeAgyJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	enc := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]any{"alg": "none"}) + "." + enc(claims) + ".sig"
}

func makeAgyPayload(t *testing.T, email, projectID string, expiry time.Time) map[string]any {
	t.Helper()
	idTok := makeAgyJWT(t, map[string]any{
		"email": email,
		"exp":   expiry.Unix(),
	})
	payload := map[string]any{
		"email":   email,
		"unified": true,
		"token": map[string]any{
			"access_token":  "ya29.synthetic-" + email,
			"refresh_token": "1//synthetic-rt-" + email,
			"token_type":    "Bearer",
			"expiry":        expiry.UTC().Format(time.RFC3339),
			"id_token":      idTok,
		},
		"auth_method": "consumer",
	}
	if projectID != "" {
		payload["project_id"] = projectID
	}
	return payload
}

func testAgyStore(kc keychain.KeychainClient) *agystore.Store {
	return agystore.New(agystore.Options{Keychain: kc, Platform: platform.Linux})
}

func seedAgy(t *testing.T, kc keychain.KeychainClient, email, projectID string) map[string]any {
	t.Helper()
	st := testAgyStore(kc)
	key := authfile.AccountKey("consumer", email)
	if _, err := st.UpsertSlot(key, agystore.Upsert{
		Email:     email,
		AuthMode:  "consumer",
		Plan:      "Google AI Pro",
		ProjectID: projectID,
	}); err != nil {
		t.Fatal(err)
	}
	payload := makeAgyPayload(t, email, projectID, time.Now().Add(time.Hour))
	if err := st.WriteSnapshot(key, payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func writeLiveAgyToken(t *testing.T, payload map[string]any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authfile.LiveAuthPath(), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func runAgyCLI(t *testing.T, stdin string, argv ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run("tycswap", argv, ioStreams{in: strings.NewReader(stdin), out: &out, err: &errb}, false, false)
	return code, out.String(), errb.String()
}

func TestAgyHelpAndUsageErrors(t *testing.T) {
	agyHome(t, nil, nil)
	for _, argv := range [][]string{{"agy", "--help"}, {"agy", "-h"}, {"agy", "--debug", "-h"}} {
		code, out, _ := runAgyCLI(t, "", argv...)
		if code != 0 {
			t.Fatalf("%v exit = %d", argv, code)
		}
		for _, want := range []string{"list", "switch", "add", "login", "remove", "alias", "import",
			"ALREADY RUNNING", "autoswitch.agyThreshold", "autoswitch.agyEnabled", "--no-browser",
			"tycswap never writes it to the live login", "keyring reads and writes require secret-tool"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v help missing %q", argv, want)
			}
		}
		if strings.Contains(out, "strip refresh_token") {
			t.Errorf("%v help says reads strip refresh_token; the staged copy keeps it", argv)
		}
	}
	for _, argv := range [][]string{
		{"agy"},
		{"agy", "frobnicate"},
		{"agy", "switch", "--strategy", "worst"},
		{"agy", "remove"},
		{"agy", "swap", "1"},
		{"agy", "list", "extra"},
		{"agy", "list", "--bogus"},
		{"agy", "add", "--alias"},
	} {
		if code, _, _ := runAgyCLI(t, "", argv...); code != 2 {
			t.Errorf("%v exit = %d, want 2", argv, code)
		}
	}
}

func TestAgyBareClaudeVerbsStayClaudeOnly(t *testing.T) {
	_, kc := agyHome(t, nil, offlineAgyUsage(t))
	writeLiveAgyToken(t, seedAgy(t, kc, "agy-only@example.com", "proj-a"))
	code, out, _ := runAgyCLI(t, "", "list", "--json")
	if code != 0 {
		t.Fatalf("bare list exit = %d", code)
	}
	if strings.Contains(out, "agy-only@example.com") {
		t.Fatalf("bare tycswap list leaked Agy account: %s", out)
	}
}

func TestAgyAddListStatusSwitchAndManageLifecycle(t *testing.T) {
	resetAt := time.Now().UTC().Add(3 * time.Hour).Format("2006-01-02T15:04:05+00:00")
	home, kc := agyHome(t, []int{4242}, func(_ context.Context, payload map[string]any) api.UsageFetch {
		at := authfile.AccessToken(payload)
		pct := 15.0
		if strings.HasSuffix(at, "g1@example.com") {
			pct = 80.0
		}
		return api.UsageFetch{
			Usage: map[string]any{
				"five_hour": map[string]any{"pct": pct, "resets_at": resetAt},
				"seven_day": map[string]any{"pct": pct / 2},
				"scoped":    []any{map[string]any{"name": "Claude/GPT", "pct": 25.0}},
			},
		}
	})

	// Empty list
	code, out, _ := runAgyCLI(t, "", "agy", "list", "--skip-api")
	if code != 0 || !strings.Contains(out, "No Agy accounts") {
		t.Fatalf("empty list = %d %q", code, out)
	}

	// Add live account 1
	writeLiveAgyToken(t, makeAgyPayload(t, "g1@example.com", "proj-1", time.Now().Add(time.Hour)))
	code, out, errb := runAgyCLI(t, "", "agy", "add", "--alias", "primary")
	if code != 0 || !strings.Contains(out, "Added Agy account 1") {
		t.Fatalf("add 1 = %d out=%q err=%q", code, out, errb)
	}

	// Login second account via stubbed `agy login --no-browser`
	prevLook, prevLogin := agyLookPath, runAgyLogin
	t.Cleanup(func() { agyLookPath, runAgyLogin = prevLook, prevLogin })
	var gotArgs []string
	agyLookPath = func(string) (string, error) { return "/usr/bin/agy", nil }
	runAgyLogin = func(_ string, args []string, _ ioStreams) (int, error) {
		gotArgs = append([]string(nil), args...)
		writeLiveAgyToken(t, makeAgyPayload(t, "g2@example.com", "proj-2", time.Now().Add(2*time.Hour)))
		return 0, nil
	}
	code, out, errb = runAgyCLI(t, "", "agy", "login", "--no-browser", "--alias", "backup")
	if code != 0 || !strings.Contains(out, "Added Agy account 2") {
		t.Fatalf("login 2 = %d out=%q err=%q", code, out, errb)
	}
	if strings.Join(gotArgs, " ") != "login --no-browser" {
		t.Fatalf("agy login args = %v", gotArgs)
	}

	// List JSON + token-status (never leaks token values)
	code, out, errb = runAgyCLI(t, "", "agy", "list", "--json", "--token-status")
	if code != 0 || errb != "" {
		t.Fatalf("list --json = %d err=%q", code, errb)
	}
	if strings.Contains(out, "ya29.synthetic") || strings.Contains(out, "1//synthetic-rt") {
		t.Fatalf("token leaked in list --json --token-status: %s", out)
	}
	data := decodeJSON(t, out)
	if data["provider"] != "agy" || data["activeNumber"] != "2" {
		t.Fatalf("envelope = %v", data)
	}
	if _, ok := data["tokenStatus"].([]any); !ok {
		t.Fatalf("missing tokenStatus: %v", data)
	}

	// Human list shows Claude/GPT scoped summary and marks active account 2
	code, out, _ = runAgyCLI(t, "", "agy", "list")
	if code != 0 || !strings.Contains(out, "* 2. g2@example.com") || !strings.Contains(out, "Claude/GPT 25%") || !strings.Contains(out, "resets in") {
		t.Fatalf("human list = %d %q", code, out)
	}

	// Status JSON
	code, out, _ = runAgyCLI(t, "", "agy", "status", "--json")
	st := decodeJSON(t, out)
	activeMap, _ := st["active"].(map[string]any)
	if code != 0 || st["provider"] != "agy" || activeMap["managed"] != true || activeMap["number"] != float64(2) {
		t.Fatalf("status --json = %d %v", code, st)
	}

	// Switch to primary (account 1) warns about running PID 4242
	code, out, _ = runAgyCLI(t, "", "agy", "switch", "primary")
	if code != 0 || !strings.Contains(out, "Switched to Agy account 1: g1@example.com") || !strings.Contains(out, "pid 4242") || !strings.Contains(out, "overwrite antigravity-oauth-token") {
		t.Fatalf("switch primary = %d %q", code, out)
	}

	// Switch --strategy best jumps back to account 2 (lower usage: 15% vs 80%)
	code, out, _ = runAgyCLI(t, "", "agy", "switch", "--strategy", "best")
	if code != 0 || !strings.Contains(out, "Switched to Agy account 2: g2@example.com") {
		t.Fatalf("switch best = %d %q", code, out)
	}

	// Alias, disable/enable, swap, move
	if code, out, _ = runAgyCLI(t, "", "agy", "alias", "1", "work"); code != 0 || !strings.Contains(out, "'work'") {
		t.Fatalf("alias = %d %q", code, out)
	}
	if code, out, _ = runAgyCLI(t, "", "agy", "alias", "1", "--unset"); code != 0 || !strings.Contains(out, "Cleared alias") {
		t.Fatalf("alias --unset = %d %q", code, out)
	}
	if code, out, _ = runAgyCLI(t, "", "agy", "disable", "1"); code != 0 || !strings.Contains(out, "disabled") {
		t.Fatalf("disable = %d %q", code, out)
	}
	if code, out, _ = runAgyCLI(t, "", "agy", "enable", "1"); code != 0 || !strings.Contains(out, "enabled") {
		t.Fatalf("enable = %d %q", code, out)
	}
	if code, out, _ = runAgyCLI(t, "", "agy", "swap", "1", "2"); code != 0 || !strings.Contains(out, "Swapped Agy slots 1 and 2") {
		t.Fatalf("swap = %d %q", code, out)
	}
	if code, out, _ = runAgyCLI(t, "", "agy", "move", "1", "4"); code != 0 || !strings.Contains(out, "Moved Agy account 1 to slot 4") {
		t.Fatalf("move = %d %q", code, out)
	}

	// Export -> Purge -> Import round-trip
	expPath := filepath.Join(home, "agy-export.json")
	if code, out, errb = runAgyCLI(t, "", "agy", "export", expPath); code != 0 {
		t.Fatalf("export = %d out=%q err=%q", code, out, errb)
	}
	if code, out, errb = runAgyCLI(t, "", "agy", "purge", "--yes"); code != 0 {
		t.Fatalf("purge = %d out=%q err=%q", code, out, errb)
	}
	if len(testAgyStore(kc).Slots()) != 0 {
		t.Fatalf("slots remain after purge")
	}
	if code, out, errb = runAgyCLI(t, "", "agy", "import", expPath); code != 0 || !strings.Contains(out, "Imported 2 Agy account(s)") {
		t.Fatalf("import = %d out=%q err=%q", code, out, errb)
	}
	if code, out, errb = runAgyCLI(t, "", "agy", "remove", "2", "--yes"); code != 0 || !strings.Contains(out, "Removed Agy account 2") {
		t.Fatalf("remove = %d out=%q err=%q", code, out, errb)
	}
}

func TestAutoOnceRotatesAgyAtThresholdAndRespectsAgyEnabled(t *testing.T) {
	_, kc := agyHome(t, nil, func(_ context.Context, payload map[string]any) api.UsageFetch {
		at := authfile.AccessToken(payload)
		pct := 20.0
		if strings.HasSuffix(at, "g1@example.com") {
			pct = 95.0
		}
		return api.UsageFetch{
			Usage: map[string]any{
				"five_hour": map[string]any{"pct": pct},
				"seven_day": map[string]any{"pct": 30.0},
			},
		}
	})
	p1 := seedAgy(t, kc, "g1@example.com", "proj-1")
	seedAgy(t, kc, "g2@example.com", "proj-2")
	writeLiveAgyToken(t, p1)

	if _, err := settings.SetSetting(paths.GetBackupRoot(), "autoswitch.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.SetSetting(paths.GetBackupRoot(), "autoswitch.agyThreshold", "85"); err != nil {
		t.Fatal(err)
	}

	_, out, _ := runAgyCLI(t, "", "auto", "--once", "--json")
	var agyEvent map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(line, `"event":"agy"`) {
			agyEvent = decodeJSON(t, line)
		}
	}
	if agyEvent == nil {
		t.Fatalf("expected agy event in auto --once --json output: %q", out)
	}
	if agyEvent["outcome"] != "switched" || agyEvent["switchedTo"] != "2" {
		t.Fatalf("agy event = %v", agyEvent)
	}

	// Disabling autoswitch.agyEnabled suppresses the Agy tick.
	if _, err := settings.SetSetting(paths.GetBackupRoot(), "autoswitch.agyEnabled", "false"); err != nil {
		t.Fatal(err)
	}
	_, out, _ = runAgyCLI(t, "", "auto", "--once", "--json", "--dry-run")
	if strings.Contains(out, `"event":"agy"`) {
		t.Fatalf("agyEnabled false, yet an agy event was emitted: %q", out)
	}
}

type gateAgySource struct{ switched []string }

func (f *gateAgySource) AccountsSnapshot(context.Context, map[string]bool) reporting.AccountsSnapshot {
	row := func(num string, active bool, pct float64) reporting.AccountSnapshot {
		age := 1.0
		return reporting.AccountSnapshot{Number: num, IsActive: active, Usage: usage.UsageEntry{
			LastGood: map[string]any{"five_hour": map[string]any{"pct": pct}}, AgeS: &age}}
	}
	return reporting.AccountsSnapshot{Accounts: []reporting.AccountSnapshot{row("1", true, 95), row("2", false, 20)}}
}

func (f *gateAgySource) SwitchableAccountNumbers() []string { return []string{"1", "2"} }

func (f *gateAgySource) SwitchTo(_ context.Context, id string) (agyswitcher.SwitchResult, error) {
	f.switched = append(f.switched, id)
	return agyswitcher.SwitchResult{Number: id}, nil
}

// The tycswap auto loop ticks Agy through agyAutoTick, so auto-switch off must stop it there.
func TestAgyAutoTickFollowsAutoSwitchOnOff(t *testing.T) {
	cleanHome(t)
	root := paths.GetBackupRoot()
	src := &gateAgySource{}
	eng := agyauto.New(src, 85, 10)
	if _, err := settings.SetSetting(root, "autoswitch.enabled", "false"); err != nil {
		t.Fatal(err)
	}
	if _, ran := agyAutoTick(context.Background(), eng, root, false); ran || len(src.switched) != 0 {
		t.Fatalf("auto-switch off: ran=%v switched=%v", ran, src.switched)
	}
	if tick, ran := agyAutoTick(context.Background(), eng, root, true); !ran || len(src.switched) != 0 || !strings.HasPrefix(tick.Detail, "would switch") {
		t.Fatalf("dry run with auto-switch off: ran=%v tick=%+v switched=%v", ran, tick, src.switched)
	}
	if _, err := settings.SetSetting(root, "autoswitch.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	if tick, ran := agyAutoTick(context.Background(), eng, root, false); !ran || tick.Outcome != agyauto.OutcomeSwitched || !slices.Equal(src.switched, []string{"2"}) {
		t.Fatalf("auto-switch on: ran=%v tick=%+v switched=%v", ran, tick, src.switched)
	}
}

func TestAgyWebFacadeAndTrayAppShell(t *testing.T) {
	_, kc := agyHome(t, []int{9001}, func(_ context.Context, _ map[string]any) api.UsageFetch {
		return api.UsageFetch{
			Usage: map[string]any{
				"five_hour": map[string]any{"pct": 30.0},
				"seven_day": map[string]any{"pct": 10.0},
				"scoped":    []any{map[string]any{"name": "Claude/GPT", "pct": 45.0}},
			},
		}
	})
	p1 := seedAgy(t, kc, "g1@example.com", "proj-1")
	seedAgy(t, kc, "g2@example.com", "proj-2")
	writeLiveAgyToken(t, p1)

	agySw := newQuietAgySwitcher()
	ops := newAgyOps(agySw)
	res, err := ops.SwitchTo("2")
	if err != nil || res["provider"] != "agy" || res["number"] != "2" {
		t.Fatalf("agyOps.SwitchTo = %v, %v", res, err)
	}

	ft := &fakeTray{}
	var switchedKey string
	sh := newAppShell(ft, shellActions{
		AutoRunning: func() bool { return true },
		SwitchTo: func(key string) ([]int, error) {
			switchedKey = key
			return []int{9001}, nil
		},
	})
	st := web.State{
		ActiveNumber: 1,
		Accounts: []map[string]any{
			{"number": 1, "email": "claude@example.com", "provider": "claude", "key": "claude:1", "isActive": true, "switchable": true, "rotationEligible": true,
				"usage": map[string]any{"fiveHour": map[string]any{"pct": 20.0}, "sevenDay": map[string]any{"pct": 35.0}}},
			{"number": 1, "email": "g1@example.com", "provider": "agy", "key": "agy:1", "isActive": false, "switchable": true, "rotationEligible": true,
				"usage": map[string]any{"fiveHour": map[string]any{"pct": 30.0}, "sevenDay": map[string]any{"pct": 10.0},
					"scoped": []any{map[string]any{"name": "Claude/GPT", "pct": 45.0}}}},
			{"number": 2, "email": "g2@example.com", "provider": "agy", "key": "agy:2", "isActive": true, "switchable": true, "rotationEligible": true,
				"usage": map[string]any{"fiveHour": map[string]any{"pct": 12.0}, "sevenDay": map[string]any{"pct": 8.0},
					"scoped": []any{map[string]any{"name": "Claude/GPT", "pct": 22.0}}}},
		},
		Auto: &web.AutoView{
			Available: true,
			Running:   true,
			Threshold: 97,
			Agy:       &web.CodexAutoView{Enabled: true, Running: true, Threshold: 85},
		},
	}
	sh.update(st)
	if tip := ft.tooltipNow(); !strings.Contains(tip, "agy #2 g2@example.com") || !strings.Contains(tip, "Claude/GPT 22%") {
		t.Fatalf("tooltip = %q", tip)
	}
	autoItem, ok := ft.item("auto")
	if !ok || !strings.Contains(autoItem.Sub, "Claude and Agy accounts") || !strings.Contains(autoItem.Sub, "agy 85%") {
		t.Fatalf("auto item = %+v", autoItem)
	}
	if _, ok := ft.item("switch:agy:1"); !ok {
		t.Fatalf("missing switch:agy:1 in tray menu")
	}
	// A dashboard whose auto-switch started before the first Agy account runs no Agy engine; the tray must not claim one.
	idle := st
	idle.Auto = &web.AutoView{Available: true, Running: true, Threshold: 97, Agy: &web.CodexAutoView{Enabled: true, Threshold: 85}}
	if label := rotatedAccounts(idle) + " " + sh.thresholdLabel(idle); strings.Contains(label, "Agy") || strings.Contains(label, "agy") {
		t.Fatalf("tray names an Agy engine that is not running: %q", label)
	}

	panel := sh.panelAt(st, time.Now())
	var foundAgyRow, foundScopedCol bool
	for _, col := range panel.Columns {
		if col.ID == "model:Claude/GPT" {
			foundScopedCol = true
		}
	}
	for _, row := range panel.Rows {
		if row.ID == "agy:1" && strings.HasPrefix(row.Name, "Agy #1") {
			foundAgyRow = true
		}
	}
	if !foundAgyRow || !foundScopedCol {
		t.Fatalf("panel rows=%+v cols=%+v", panel.Rows, panel.Columns)
	}

	sh.click("switch:agy:1")
	if switchedKey != "agy:1" {
		t.Fatalf("switchedKey = %q, want agy:1", switchedKey)
	}
	notes := ft.notesNow()
	if len(notes) == 0 || !strings.Contains(notes[len(notes)-1], "Switched Agy to account #1") || !strings.Contains(notes[len(notes)-1], "agy is running (pid 9001)") {
		t.Fatalf("switch notification = %v", notes)
	}

	sh.autoEvent(web.AutoEventView{Kind: "switch", Provider: reporting.ProviderAgy, Account: "2", Message: "agy: switched 1 -> 2"})
	notes = ft.notesNow()
	if !strings.Contains(notes[len(notes)-1], "Auto-switched Agy to account #2") {
		t.Fatalf("autoEvent notification = %v", notes)
	}
}

// An alias add would refuse stops login before agy login replaces the live login.
func TestAgyLoginRefusesInvalidAliasBeforeLogin(t *testing.T) {
	agyHome(t, nil, offlineAgyUsage(t))
	prevLook, prevLogin := agyLookPath, runAgyLogin
	t.Cleanup(func() { agyLookPath, runAgyLogin = prevLook, prevLogin })
	agyLookPath = func(string) (string, error) { return "/usr/bin/agy", nil }
	ran := false
	runAgyLogin = func(string, []string, ioStreams) (int, error) {
		ran = true
		return 0, nil
	}
	code, _, errb := runAgyCLI(t, "", "agy", "login", "--alias", "12")
	if ran || code != 1 || !strings.Contains(errb, "purely numeric") {
		t.Fatalf("login --alias 12: agy login ran %v, exit %d, stderr %q", ran, code, errb)
	}
}

func TestAgyLoginCaptureAndErrorPaths(t *testing.T) {
	_, kc := agyHome(t, []int{555}, offlineAgyUsage(t))
	orig := seedAgy(t, kc, "g1@example.com", "")
	refreshed := makeAgyPayload(t, "g1@example.com", "", time.Now().Add(3*time.Hour))
	refreshed["token"].(map[string]any)["access_token"] = "ya29.refreshed-before-login"
	writeLiveAgyToken(t, refreshed)
	_ = orig

	prevLook, prevLogin := agyLookPath, runAgyLogin
	t.Cleanup(func() { agyLookPath, runAgyLogin = prevLook, prevLogin })

	agyLookPath = func(string) (string, error) { return "", errors.New("not found") }
	if code, _, errb := runAgyCLI(t, "", "agy", "login"); code != 1 || !strings.Contains(errb, "not on PATH") {
		t.Fatalf("missing agy binary = %d err=%q", code, errb)
	}

	var capturedBeforeSpawn string
	agyLookPath = func(string) (string, error) { return "/usr/bin/agy", nil }
	runAgyLogin = func(string, []string, ioStreams) (int, error) {
		snap := testAgyStore(kc).ReadSnapshot(authfile.AccountKey("consumer", "g1@example.com"))
		capturedBeforeSpawn = authfile.AccessToken(snap)
		return 1, nil
	}
	if code, _, errb := runAgyCLI(t, "", "agy", "login"); code != 1 || !strings.Contains(errb, "did not complete") {
		t.Fatalf("failed agy login = %d err=%q", code, errb)
	}
	if capturedBeforeSpawn != "ya29.refreshed-before-login" {
		t.Fatalf("outgoing login not captured before spawn: %q", capturedBeforeSpawn)
	}

	code, out, _ := runAgyCLI(t, "", "agy", "switch", "1")
	if code != 0 || !strings.Contains(out, "already active") || strings.Contains(out, "pid 555") {
		t.Fatalf("already active switch = %d out=%q", code, out)
	}
	if code, out, _ := runAgyCLI(t, "n\n", "agy", "remove", "1"); code != 0 || !strings.Contains(out, "Cancelled") {
		t.Fatalf("declined remove = %d out=%q", code, out)
	}
	if len(testAgyStore(kc).Slots()) != 1 {
		t.Fatal("declined remove deleted slot")
	}
	if code, _, _ := runAgyCLI(t, "", "agy", "switch", "99"); code != 1 {
		t.Fatalf("missing account switch = %d, want 1", code)
	}
	if code, _, _ := runAgyCLI(t, "", "agy", "remove", "99", "--yes"); code != 1 {
		t.Fatalf("missing account remove = %d, want 1", code)
	}
}

// The dashboard's own loop ticks Agy through the same gate as `tycswap auto`.
func TestHostedAgyTickFollowsAutoSwitchOnOff(t *testing.T) {
	cleanHome(t)
	sw := fixtureSwitcher(t)
	a := newAutoFacade(sw, nil, nil)
	src := &gateAgySource{}
	eng := agyauto.New(src, 85, 10)
	if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "false"); err != nil {
		t.Fatal(err)
	}
	a.agyTick(context.Background(), eng)
	if len(src.switched) != 0 || a.agyLast != nil {
		t.Fatalf("auto-switch off: switched %v, last tick %+v", src.switched, a.agyLast)
	}
	if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	a.agyTick(context.Background(), eng)
	if !slices.Equal(src.switched, []string{"2"}) || a.agyLast == nil || a.agyLast.Outcome != agyauto.OutcomeSwitched {
		t.Fatalf("auto-switch on: switched %v, last tick %+v", src.switched, a.agyLast)
	}
}

// Stopping the web dashboard or the tray app cancels the Agy background quota
// read and waits for it, so its staged copy of the login is deleted.
func TestDashboardStopRowsEndsTheAgyRead(t *testing.T) {
	cleanHome(t)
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
	agySw := agyswitcher.New(agyswitcher.Options{Client: client, Keychain: keychain.NewFake(), Stdout: io.Discard, RunningPIDs: func() []int { return nil }})
	key := authfile.AccountKey("consumer", "g1@example.com")
	if _, err := agySw.Store().UpsertSlot(key, agystore.Upsert{Email: "g1@example.com"}); err != nil {
		t.Fatal(err)
	}
	login := map[string]any{"auth_method": "consumer", "id_token_email": "g1@example.com", "token": map[string]any{"access_token": "at", "refresh_token": "rt"}}
	if err := agySw.Store().WriteSnapshot(key, login); err != nil {
		t.Fatal(err)
	}
	rowsCtx, cancelRows := context.WithCancel(context.Background())
	agySw.RefreshInBackground(rowsCtx)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the background read never started agy")
	}
	(&dashboard{agySw: agySw}).stopRows(cancelRows)
	if staged, _ := filepath.Glob(filepath.Join(tmp, "tycswap-agy-*")); len(staged) != 0 {
		t.Fatalf("a staged copy of the login was left behind: %v", staged)
	}
}
