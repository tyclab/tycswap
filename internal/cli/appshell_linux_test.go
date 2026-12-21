//go:build linux

package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/switching"
)

// The command's usage errors exit 2, and its help names every flag.
func TestAppHelpAndUsage(t *testing.T) {
	cleanHome(t)
	code, out, _ := runCLI(t, []string{"app", "--help"}, false, false)
	if code != 0 {
		t.Fatalf("help exit = %d", code)
	}
	for _, flag := range []string{"--open", "--headless", "--no-update-check", "--port", "--interval", "--debug", "--remote", "--token-file", "--autostart", "TYCSWAP_REMOTE_TOKEN_FILE"} {
		if !strings.Contains(out, flag) {
			t.Errorf("help lacks %s", flag)
		}
	}
	if code, _, errStr := runCLI(t, []string{"app", "--bogus"}, false, false); code != 2 || !strings.Contains(errStr, "unrecognized arguments: --bogus") {
		t.Errorf("exit = %d, stderr = %q", code, errStr)
	}
}

// An API-key account changes how Claude Code authenticates: the tray asks
// first, or, without a way to ask, refuses and says where to switch.
// One with a base URL: the row names where its requests go, the dialog
// says it in the words every front-end uses and replaces the restart sentence
// with the endpoint's, and the notification after the switch is the one the
// CLI prints.
func TestShellAPIKeySwitchAsksFirst(t *testing.T) {
	sh, ft, calls := newTestShell(t)
	st := sampleState()
	key := acct(3, "key@example.com", "", false, nil, nil, "", nil)
	key["kind"] = "api_key"
	gw := acct(4, "gw@example.com", "", false, nil, nil, "", nil)
	gw["kind"] = "api_key"
	gw["baseUrl"] = "https://gateway.example/v1\x07"
	st.Accounts = append(st.Accounts, key, gw)
	sh.update(st)
	sh.click("switch:claude:3")
	if len(*calls) != 0 || len(ft.notes) != 1 || !strings.HasPrefix(ft.notes[0], "Switch needs confirmation |") {
		t.Fatalf("calls = %v, notes = %v", *calls, ft.notes)
	}
	var approved []string
	var asked string
	answer := false
	sh.act.ApproveAPIKey = func(num string) { approved = append(approved, num) }
	sh.act.RestartNotice = func() string { return "2 Claude Code sessions are running." }
	sh.act.Ask = func(title, body, ok, cancel string) (bool, error) {
		*calls = append(*calls, "ask:"+title)
		asked = body
		return answer, nil
	}
	sh.click("switch:claude:3")
	if len(approved) != 0 || strings.Contains(strings.Join(*calls, ","), "switch:claude:3") {
		t.Errorf("a cancelled ask switched: calls %v, approved %v", *calls, approved)
	}
	answer = true
	sh.click("switch:claude:3")
	if len(approved) != 1 || approved[0] != "3" || !strings.HasSuffix(strings.Join(*calls, ","), "ask:Switch to API-key account #3?,switch:claude:3") {
		t.Errorf("calls %v, approved %v", *calls, approved)
	}
	if !strings.Contains(asked, "2 Claude Code sessions are running.") || strings.Contains(asked, "ANTHROPIC_BASE_URL") {
		t.Errorf("dialog without a base URL = %q", asked)
	}
	if notes := ft.notesNow(); notes[len(notes)-1] != "Switched to account #3 | "+switching.APIKeyRestartNote {
		t.Errorf("notes = %v", notes)
	}

	// The account with a base URL.
	row, ok := ft.item("switch:claude:4")
	if !ok || !strings.Contains(row.Sub, "API key · billed per token · → gateway.example") || strings.Contains(row.Sub, "\x07") {
		t.Fatalf("row = %+v", row)
	}
	sh.act.EndpointSessionNotice = func() string { return switching.EndpointSessionNotice(2) }
	sh.click("switch:claude:4")
	if !strings.Contains(asked, switching.EndpointNotice("https://gateway.example/v1")) ||
		!strings.Contains(asked, switching.EndpointSessionNotice(2)) ||
		strings.Contains(asked, "2 Claude Code sessions are running.") || strings.Contains(asked, "\x07") {
		t.Errorf("dialog = %q", asked)
	}
	if len(approved) != 2 || approved[1] != "4" || !strings.HasSuffix(strings.Join(*calls, ","), "ask:Switch to API-key account #4?,switch:claude:4") {
		t.Errorf("calls %v, approved %v", *calls, approved)
	}
	want := "Switched to account #4 | " + switching.EndpointAppliedNote("gateway.example")
	if notes := ft.notesNow(); notes[len(notes)-1] != want {
		t.Errorf("notes = %v\nwant %q", notes, want)
	}
	// Without the hook the endpoint's sentence still replaces the restart one.
	sh.act.EndpointSessionNotice = nil
	sh.click("switch:claude:4")
	if !strings.Contains(asked, switching.EndpointSessionNotice(0)) || strings.Contains(asked, "2 Claude Code sessions are running.") {
		t.Errorf("dialog without the hook = %q", asked)
	}
}

// A build the tray cannot upgrade (a checkout, a go-installed binary on
// Windows, a binary it cannot write over) is never asked to install: it is
// told how, and the menu row says it too.
func TestOfferUpdateTellsTheCommandWhenTheTrayCannotInstall(t *testing.T) {
	asked := false
	sh, ft, calls := updateShell(t, "v2.2.0", func(string, string, string, string) (bool, error) { asked = true; return true, nil })
	sh.act.UpgradeHint = func() string { return "go install github.com/tyclab/tycswap/cmd/tycswap@latest" }
	sh.offerUpdate()
	if asked || strings.Contains(strings.Join(*calls, ","), "upgrade") {
		t.Fatalf("asked %v, calls %v", asked, *calls)
	}
	want := "tycswap 2.2.0 is available | To update: go install github.com/tyclab/tycswap/cmd/tycswap@latest"
	if len(ft.notes) != 1 || ft.notes[0] != want {
		t.Errorf("notes = %v", ft.notes)
	}
	it, has := ft.item("install-update")
	if !has || it.Title != "tycswap 2.2.0 is available…" || !strings.Contains(it.Sub, "to update: go install") {
		t.Errorf("row = %+v", it)
	}
	sh.click("install-update")
	if strings.Contains(strings.Join(*calls, ","), "upgrade") || len(ft.notes) != 2 || ft.notes[1] != want {
		t.Errorf("click: calls %v, notes %v", *calls, ft.notes)
	}
	if v := sh.updatesView(); v.App.Hint == "" || !v.App.Available {
		t.Errorf("card = %+v", v.App)
	}
	if _, _, err := sh.upgradeApp(); err == nil || !strings.Contains(err.Error(), "update it with: go install") {
		t.Errorf("upgradeApp = %v", err)
	}
}

// The card asks for the hint only while an update waits: there is nothing to
// say about installing otherwise, and the card is drawn on every poll.
func TestUpdatesViewAsksForTheHintOnlyWhenAnUpdateWaits(t *testing.T) {
	for _, latest := range []string{"v2.1.0", "v2.2.0"} {
		sh, _, _ := updateShell(t, latest, nil)
		hints := 0
		sh.act.UpgradeHint = func() string { hints++; return "git pull && make install" }
		sh.offerUpdate()
		hints = 0
		v := sh.updatesView()
		waits := latest == "v2.2.0"
		if v.App.Available != waits || (hints == 1) != waits || hints > 1 || (v.App.Hint != "") != waits {
			t.Errorf("latest %s: available %v, hint %q, %d hint calls", latest, v.App.Available, v.App.Hint, hints)
		}
	}
}

// A click hands the row's key to SwitchTo, so a slot number shared by a
// Claude and a Codex account never reaches the wrong one: a Claude switch is
// told as before (and only a Claude row asks about an API key); a Codex
// switch says the Codex account changed and which codex sessions still run.
func TestShellSwitchClickCarriesKey(t *testing.T) {
	sh, ft, calls := newTestShell(t)
	var pids []int
	var codexErr error
	sh.act.SwitchTo = func(key string) ([]int, error) {
		*calls = append(*calls, "switch:"+key)
		if strings.HasPrefix(key, "codex:") {
			return pids, codexErr
		}
		return nil, nil
	}
	sh.update(codexState()) // Claude #2 is OAuth, Codex #2 an API-key login
	sh.click("switch:claude:2")
	pids = []int{4242, 4343}
	sh.click("switch:codex:3")
	pids = nil
	sh.click("switch:codex:3")
	codexErr = errors.New("Another tycswap process is using the Codex store; try again.")
	sh.click("switch:codex:3")
	sh.click("switch:gemini:1") // a provider the tray does not know reaches no switcher
	if got := strings.Join(*calls, ","); got != "switch:claude:2,switch:codex:3,switch:codex:3,switch:codex:3" {
		t.Errorf("calls = %s", got)
	}
	want := []string{
		"Switched to account #2 | " + trayLoginNote(),
		"Switched Codex to account #3 | codex is running (pid 4242, 4343) — restart it for the new account to take effect.",
		"Switched Codex to account #3 | The next codex session uses it.",
		"Switch failed | Another tycswap process is using the Codex store; try again.",
		"Switch failed | No gemini accounts here.",
	}
	if got := ft.notesNow(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("notes = %q\nwant %q", got, want)
	}
}

// TestTrayManagedToggleWritesSetting: with an external owner in the engine
// host the tray's toggle works: a click turns autoswitch.enabled
// off and unchecks the item, the next turns it on again.
func TestTrayManagedToggleWritesSetting(t *testing.T) {
	a := newAutoFacade(fixtureSwitcher(t), nil, nil)
	a.managedBy = testOwner
	a.newEngine = func(settings.AutoSwitchSettings, func(autoswitch.Event)) autoEngine {
		t.Fatal("the tray built an engine under an external owner")
		return nil
	}
	root := a.sw.BackupDir()
	if _, err := settings.SetSetting(root, "autoswitch.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	ft := &fakeTray{}
	sh := newAppShell(ft, shellActions{
		AutoRunning: func() bool { return a.View().Running },
		AutoStart:   func() error { return a.Start() },
		AutoStop:    a.Stop,
	})
	st := sampleState()
	v := a.View()
	st.Auto = &v
	sh.update(st)
	for i, want := range []bool{true, false, true} {
		if i > 0 {
			sh.click(autoChoice(t, ft))
		}
		item, ok := ft.item("auto")
		if !ok || item.Disabled || item.Checked != want || settings.Load(root).Enabled != want {
			t.Fatalf("step %d: item %+v (present %v), enabled %v; want checked and enabled %v", i, item, ok, settings.Load(root).Enabled, want)
		}
	}
	if notes := strings.Join(ft.notesNow(), "\n"); !strings.Contains(notes, "Auto-switch off |") || !strings.Contains(notes, "Auto-switch on |") {
		t.Fatalf("notifications = %q", notes)
	}
}

// TestTrayClickAfterCLIOffTurnsOn: `tycswap auto off` while the app hosts an
// engine unchecks the tray item, and the next click turns auto-switch back on
// instead of stopping the engine.
func TestTrayClickAfterCLIOffTurnsOn(t *testing.T) {
	a := newAutoFacade(fixtureSwitcher(t), nil, nil)
	engines := countingEngines(a)
	t.Cleanup(func() { a.stopKeepingChoice() })
	root := a.sw.BackupDir()
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.SetSetting(root, "autoswitch.enabled", "false"); err != nil {
		t.Fatal(err)
	}
	ft := &fakeTray{}
	sh := newAppShell(ft, shellActions{
		AutoRunning: func() bool { return a.View().Running },
		AutoStart:   func() error { return a.Start() },
		AutoStop:    a.Stop,
	})
	st := sampleState()
	v := a.View()
	st.Auto = &v
	sh.update(st)
	if item, _ := ft.item("auto"); item.Checked {
		t.Fatalf("item checked while the setting is off: %+v", item)
	}
	sh.click(autoChoice(t, ft))
	item, _ := ft.item("auto")
	if !settings.Load(root).Enabled || !item.Checked || engines.built() != 1 {
		t.Fatalf("after the click: enabled %v, item %+v, %d engines", settings.Load(root).Enabled, item, engines.built())
	}
	if notes := strings.Join(ft.notesNow(), "\n"); !strings.Contains(notes, "Auto-switch on |") {
		t.Fatalf("notifications = %q", notes)
	}
}
