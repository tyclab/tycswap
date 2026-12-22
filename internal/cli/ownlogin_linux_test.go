//go:build linux

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/web"
)

func seedOwnLoginAccount(t *testing.T, email, org string, extra map[string]any) (*core.Switcher, string) {
	t.Helper()
	cleanHome(t)
	sw, err := core.New(store.Options{Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := sw.SetupDirectories(); err != nil {
		t.Fatal(err)
	}
	rec := map[string]any{"email": email, "organizationUuid": org}
	for k, v := range extra {
		rec[k] = v
	}
	rawAcc, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	seq := map[string]any{
		"sequence": []int{1},
		"accounts": map[string]json.RawMessage{"1": rawAcc},
	}
	rawSeq, err := json.Marshal(seq)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sw.SequenceFile, rawSeq, 0o600); err != nil {
		t.Fatal(err)
	}
	creds := `{"claudeAiOauth":{"accessToken":"at-def","refreshToken":"rt-def","expiresAt":4102444800000,"subscriptionType":"max"}}`
	if err := sw.WriteAccountCredentials("1", email, creds); err != nil {
		t.Fatal(err)
	}
	if err := sw.Creds.WriteActive(creds); err != nil {
		t.Fatal(err)
	}
	cfg := `{"oauthAccount":{"emailAddress":"` + email + `","organizationUuid":"` + org + `"}}`
	if err := os.WriteFile(sw.GlobalConfigPath(), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	loginDir := t.TempDir()
	ownCreds := `{"claudeAiOauth":{"accessToken":"at-own","refreshToken":"rt-own","expiresAt":4102444800000,"subscriptionType":"max"}}`
	if err := os.WriteFile(filepath.Join(loginDir, ".credentials.json"), []byte(ownCreds), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(loginDir, ".claude.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	slot := 1
	if _, err := lifecycle.AddMythosLogin(sw.Store, lifecycle.LoginDir(loginDir), &slot); err != nil {
		t.Fatalf("AddMythosLogin: %v", err)
	}
	return sw, store.MythosLoginDir(sw.BackupDir(), email, org)
}

func TestOwnLoginIsNoMythosLogin(t *testing.T) {
	sw, ownDir := seedOwnLoginAccount(t, "a@example.com", "org-a", nil)
	data, err := sw.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	if dir, ok := sw.Store.OwnLoginSignedIn(data, "1"); !ok || dir != ownDir {
		t.Fatalf("OwnLoginSignedIn = (%q, %v), want (%q, true)", dir, ok, ownDir)
	}
	if _, ready := sw.Store.MythosLoginReady(data, "1"); ready {
		t.Fatal("non-Mythos account must not be a ready Mythos login")
	}

	// Dashboard state and tray panel must not offer Account-1 as a Mythos switch target.
	srv := serveFableDashboard(t, sw)
	status, body := srv.call(http.MethodGet, "/api/state")
	if status != http.StatusOK {
		t.Fatalf("GET /api/state: %d %s", status, body)
	}
	var state web.State
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatal(err)
	}
	for _, a := range state.Accounts {
		ml, _ := a["mythosLogin"].(map[string]any)
		if ml != nil && (ml["selectable"] == true || ml["live"] == true) {
			t.Fatalf("dashboard offered non-Mythos account as Mythos login: %+v", ml)
		}
	}
	sh, _, _ := newTestShell(t)
	panelBytes, _ := json.Marshal(sh.panel(state))
	menuBytes, _ := json.Marshal(sh.menu(state))
	for name, b := range map[string][]byte{"panel": panelBytes, "menu": menuBytes} {
		if strings.Contains(string(b), "Use for Mythos") || strings.Contains(string(b), "Mythos login: in use") {
			t.Errorf("tray %s exposed non-Mythos own login as Mythos: %s", name, b)
		}
	}

	// switch --store mythos refuses the non-Mythos account.
	code, _, stderr := runCLI(t, []string{"switch", "--store", "mythos", "1"}, false, false)
	if code != 1 || !strings.Contains(stderr, "does not run Mythos") {
		t.Fatalf("switch --store mythos 1: code=%d stderr=%q", code, stderr)
	}
	if digest, err := store.SelectedMythosDigest(paths.GetBackupRoot()); err != nil || digest != "" {
		t.Fatalf("refused switch selected Mythos digest %q (err=%v)", digest, err)
	}

	// Mythos placement must not select Account-1's own login.
	if placed, err := mythosMovePlacement(placementFor(sw.Store, false).view, ""); err == nil && placed.dir == ownDir {
		t.Fatalf("Mythos placement chose non-Mythos own login: %+v", placed)
	}
}

func TestObserveMarksNonMythosOwnLoginDue(t *testing.T) {
	sw, ownDir := seedOwnLoginAccount(t, "a@example.com", "org-a", map[string]any{
		"fable": true,
	})
	if err := sw.SetFableAllocationParked(true); err != nil {
		t.Fatal(err)
	}
	data, err := sw.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	if _, ready := sw.Store.MythosLoginReady(data, "1"); ready {
		t.Fatal("Fable-only account must be excluded from Mythos choices")
	}
	if dir, ok := sw.Store.OwnLoginSignedIn(data, "1"); !ok || dir != ownDir {
		t.Fatalf("OwnLoginSignedIn = (%q, %v), want (%q, true)", dir, ok, ownDir)
	}

	prevDir := mythosSessionDir
	mythosSessionDir = ownDir
	t.Cleanup(func() { mythosSessionDir = prevDir })

	markObservedDue(sw, "")
	ids := map[string]usage.Identity{"1": {Email: "a@example.com", OrgUUID: "org-a"}}
	entry := sw.Usage.Entries(ids)["1"]
	if entry.NextPollAt == nil || *entry.NextPollAt > clock.Seconds(sw.Clk) {
		t.Fatalf("Fable-only own login poll not marked due: %+v", entry.NextPollAt)
	}
}

func TestOwnLoginSignInByModelList(t *testing.T) {
	signIn := func(t *testing.T, models []string) (r *ruleStart, claudeLog string, code int, msg string) {
		t.Helper()
		r = ruleFixture(t, fableTickFixture{})
		r.list(t, "2", models)
		bin, log := filepath.Join(t.TempDir(), "bin"), filepath.Join(t.TempDir(), "claude")
		installFakeClaude(t, bin, "claude-login")
		testutil.Setenv(t, "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		for key, value := range map[string]string{"FAKE_CLAUDE_LOG": log, "FAKE_CLAUDE_MODE": "ok", "FAKE_CLAUDE_EMAIL": fableEmail("2"),
			"FAKE_CLAUDE_ORG": "", "FAKE_CLAUDE_ORGNAME": "", "FAKE_CLAUDE_PLAN": "", "FAKE_CLAUDE_TOKEN": "access-own-2", "FAKE_CLAUDE_REFRESH": "refresh-own-2"} {
			testutil.Setenv(t, key, value)
		}
		var out, errb bytes.Buffer
		code = run("tycswap", []string{"login", "2", "--lineage", "mythos"}, ioStreams{in: strings.NewReader("\n"), out: &out, err: &errb}, true, true)
		return r, log, code, out.String() + errb.String()
	}
	t.Run("Fable and not Mythos", func(t *testing.T) {
		r, _, code, msg := signIn(t, listFable)
		if code != 0 {
			t.Fatalf("login 2 --lineage mythos: %d %q", code, msg)
		}
		data, err := r.sw.ReadSequence()
		if err != nil {
			t.Fatal(err)
		}
		if creds := readOrAbsent(t, filepath.Join(ownOf(r.sw, "2"), ".credentials.json")); !strings.Contains(creds, "access-own-2") || !r.sw.CanTakeStart(data, "2") {
			t.Fatalf("own login %q, can take a start %t", creds, r.sw.CanTakeStart(data, "2"))
		}
		if code, msg := r.run(t); code != 23 {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
	})
	t.Run("neither model", func(t *testing.T) {
		r, log, code, msg := signIn(t, listOpus)
		if code != 1 || !strings.Contains(msg, "Account-2's model list offers neither Fable nor Mythos") {
			t.Fatalf("login 2 --lineage mythos: %d %q", code, msg)
		}
		if ran, _ := filepath.Glob(log + "*"); len(ran) != 0 {
			t.Fatalf("a sign-in was opened: %v", ran)
		}
		if got := readOrAbsent(t, filepath.Join(ownOf(r.sw, "2"), ".credentials.json")); got != "<absent>" {
			t.Fatal("a refused sign-in stored a login")
		}
	})
}

func TestMenuOffersOwnLoginSignIn(t *testing.T) {
	oldExec, oldAccounts := menuExecute, menuAccounts
	t.Cleanup(func() { menuExecute, menuAccounts = oldExec, oldAccounts })
	accounts := []reporting.AccountSnapshot{
		{Number: "1", Email: "plain@example.com", Kind: "oauth"},
		{Number: "2", Email: "disabled@example.com", Kind: "oauth", Disabled: true},
		{Number: "3", Email: "key@example.com", Kind: "api_key"},
		// A known model list that offers neither Fable nor Mythos.
		{Number: "4", Email: "neither@example.com", Kind: "oauth", CVP: &cvp.Result{Status: cvp.None, Models: []string{"claude-opus-5-5"}}},
		{Number: "5", Email: "fable@example.com", Kind: "oauth", CVP: &cvp.Result{Status: cvp.None, Models: []string{"claude-opus-5-5", "claude-fable-5-2"}}},
		{Number: "6", Email: "disabled-mythos@example.com", Kind: "oauth", Disabled: true, Mythos: true},
		{Number: "7", Email: "disabled-neither@example.com", Kind: "oauth", Disabled: true, CVP: &cvp.Result{Status: cvp.None, Models: []string{"claude-opus-5-5"}}},
	}
	menuAccounts = func(ioStreams) ([]reporting.AccountSnapshot, error) { return accounts, nil }
	var ran []string
	menuExecute = func(_ ioStreams, args ...string) int { ran = args; return 0 }
	menuPauses(t)

	// 1. Account action menu offers own-login sign-in for enabled non-Mythos OAuth.
	offered := menuScript(t, "claude #1", "Sign in for Mythos", "Continue")
	menuManage(ioStreams{err: io.Discard})
	if got := strings.Join(offered["plain@example.com"], "\n"); !strings.Contains(got, "Sign in for Mythos") {
		t.Fatalf("account actions omitted own-login sign-in: %v", offered["plain@example.com"])
	}
	if strings.Join(ran, " ") != "add --login --lineage mythos --slot 1" {
		t.Fatalf("account action ran %q", ran)
	}

	// The account whose model list offers neither model is not offered.
	offered = menuScript(t, "claude #4", "Continue")
	menuManage(ioStreams{err: io.Discard})
	if got := strings.Join(offered["neither@example.com"], "\n"); strings.Contains(got, "Sign in for Mythos") {
		t.Fatalf("account actions offered an own login nobody starts on: %v", offered["neither@example.com"])
	}

	offered = menuScript(t, "claude #5", "Continue")
	menuManage(ioStreams{err: io.Discard})
	if got := strings.Join(offered["fable@example.com"], "\n"); !strings.Contains(got, "Sign in for Mythos") {
		t.Fatalf("account actions omitted the own-login sign-in of a Fable account: %v", offered["fable@example.com"])
	}

	for id, want := range map[string]bool{"2": true, "6": true, "7": false} {
		email := accounts[map[string]int{"2": 1, "6": 5, "7": 6}[id]].Email
		offered = menuScript(t, "claude #"+id, "Continue")
		menuManage(ioStreams{err: io.Discard})
		if got := strings.Contains(strings.Join(offered[email], "\n"), "Sign in for Mythos"); got != want {
			t.Fatalf("account actions of %s offer the Mythos sign-in: %v, want %v", email, got, want)
		}
	}

	// 2. Guided sign-in menu offers all accounts but the API-key one and the two whose list offers neither model.
	ran = nil
	offered = menuScript(t, "Mythos logins", "claude #1", "Continue")
	menuSignIn(ioStreams{err: io.Discard})
	choices := offered["Sign in for Mythos as which account?"]
	eligible := func(choices []string) bool {
		return len(choices) == 5 && strings.Contains(choices[0], "plain@example.com") && strings.Contains(choices[1], "disabled@example.com") &&
			strings.Contains(choices[2], "fable@example.com") && strings.Contains(choices[3], "disabled-mythos@example.com")
	}
	if !eligible(choices) {
		t.Fatalf("menuMythosSignIn choices = %v, want only accounts 1, 2, 5 and 6 + Back", choices)
	}

	// 3. All commands… MythosAccount picker offers the same accounts.
	var errb bytes.Buffer
	oldAsk := askMenu
	t.Cleanup(func() { askMenu = oldAsk })
	var pickerChoices []string
	askMenu = func(_ ioStreams, title string, items []string, _ string) (int, string, bool) {
		if title == "Sign in independently as which account?" {
			pickerChoices = append([]string(nil), items...)
		}
		return 0, "", false
	}
	cmd := &menuInvocation{args: []string{"add", "--login", "--lineage", "mythos"}}
	_, _ = cmd.field(ioStreams{err: &errb}, "MythosAccount")
	if !eligible(pickerChoices) {
		t.Fatalf("All commands MythosAccount picker = %v (stderr=%q), want only accounts 1, 2, 5 and 6 + Back", pickerChoices, errb.String())
	}
}
