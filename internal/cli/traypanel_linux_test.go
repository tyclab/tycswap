//go:build linux

package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/switching"
	"github.com/tyclab/tycswap/internal/tray"
)

// The footer: Quit (and the update buttons while one waits) on the left,
// the two switches and Open dashboard on the right, in Tab order.
func TestTrayPanelFooterActions(t *testing.T) {
	sh, ft, rig := updatesShell(t, false)
	pt := &panelCaptureTray{fakeTray: ft}
	sh.tray = pt
	sh.act.Autostart = func() (bool, error) { return true, nil }
	sh.repaint()
	if ids := footerIDs(pt.panel); !slices.Equal(ids, []string{"quit", "updates-open", "sessions-open", "auto", "autostart", "open"}) {
		t.Fatalf("footer without an update %v", ids)
	}
	for _, action := range pt.panel.Actions {
		want := map[string]string{"quit": "Quit", "updates-open": "Check for updates…", "sessions-open": "Sessions…", "auto": "Auto-switch", "autostart": "Start at login", "open": "Open dashboard"}[action.ID]
		toggle := action.ID == "auto" || action.ID == "autostart"
		if action.Title != want || (action.Kind == tray.KindToggle) != toggle || action.Disabled {
			t.Fatalf("footer action %+v", action)
		}
		if action.ID == "autostart" && !action.Checked || action.ID == "auto" && action.Checked {
			t.Fatalf("switch state %+v", action)
		}
	}
	rig.latest = "v2.2.0"
	rig.claude = brewSeat("2.1.280", "2.1.281")
	if _, err := sh.checkRelease(); err != nil {
		t.Fatal(err)
	}
	sh.checkClaudeCode(false)
	sh.repaint()
	if ids := footerIDs(pt.panel); !slices.Equal(ids, []string{"quit", "updates-open", "install-update", "claude-code", "sessions-open", "auto", "autostart", "open"}) {
		t.Fatalf("footer with updates %v", ids)
	}
	if pt.panel.Actions[2].Title != "Update tycswap" || pt.panel.Actions[3].Title != "Update Claude" {
		t.Fatalf("update buttons %+v", pt.panel.Actions[2:4])
	}
}

// trayLoginNote is what the switch notification says about running sessions.
func trayLoginNote() string {
	return switching.FileFollowupNote
}

// A switch onto a login says what a running session does, as `tycswap switch`
// says it: at its next message; never that every session must restart.
func TestTraySwitchSaysWhenSessionsTakeItUp(t *testing.T) {
	sh, ft, _ := switchShell(t, true)
	sh.click("switch:claude:2")
	if note := lastNote(ft); note != "Switched to account #2 | "+switching.FileFollowupNote {
		t.Errorf("notification %q", note)
	}
}

// A switch from the tray leaves auto-switch as it is: it writes
// no autoswitch.enabled, and the engine holds for the cooldown instead
// (TestHandSwitchesHoldTheEngine).
func TestTraySwitchLeavesAutoSwitchOn(t *testing.T) {
	sh, ft, calls := switchShell(t, true)
	sh.click("switch:claude:2")
	if got := strings.Join(*calls, ","); got != "switch:claude:2" {
		t.Fatalf("calls %s", got)
	}
	p := sh.panel(sh.last)
	if p.Note != "Switched to #2." || p.Alert {
		t.Fatalf("note %q", p.Note)
	}
	if note := lastNote(ft); note != "Switched to account #2 | "+trayLoginNote() {
		t.Fatalf("notification %q", note)
	}
	if auto := p.Actions[slices.IndexFunc(p.Actions, func(a tray.Item) bool { return a.ID == "auto" })]; !auto.Checked {
		t.Fatal("the auto-switch switch reads off")
	}
	sh.click("autostart")
	if p := sh.panel(sh.last); p.Note != "" {
		t.Fatalf("a click on a switch kept the note %q", p.Note)
	}
}

func TestTraySwitchWithAutoSwitchOffLeavesItAlone(t *testing.T) {
	sh, ft, calls := switchShell(t, false)
	sh.click("switch:claude:2")
	if got := strings.Join(*calls, ","); got != "switch:claude:2" {
		t.Fatalf("calls %s", got)
	}
	if p := sh.panel(sh.last); p.Note != "Switched to #2." {
		t.Fatalf("note %q", p.Note)
	}
	if note := lastNote(ft); note != "Switched to account #2 | "+trayLoginNote() {
		t.Fatalf("notification %q", note)
	}
}

// The API-key approval is recorded only for a switch that is made, right
// before it.
func TestTraySwitchApprovesAnAPIKeyOnlyWhenItSwitches(t *testing.T) {
	sh, _, calls := switchShell(t, true)
	st := sh.last
	key := acct(4, "key@example.com", "", false, nil, nil, "", nil)
	key["kind"] = "api_key"
	st.Accounts = append(st.Accounts, key)
	sh.update(st)
	sh.act.ApproveAPIKey = func(num string) { *calls = append(*calls, "approve:"+num) }
	sh.act.RestartNotice = func() string { return "" }
	answer := false
	sh.act.Ask = func(string, string, string, string) (bool, error) { return answer, nil }
	sh.click("switch:claude:4")
	answer = true
	sh.click("switch:claude:4")
	if got := strings.Join(*calls, ","); got != "approve:4,switch:claude:4" {
		t.Fatalf("calls %s", got)
	}
}

// The note is the last panel action's result or error, whichever action it
// was; the notification stays.
func TestTrayPanelNoteTellsEveryAction(t *testing.T) {
	sh, ft, rig := updatesShell(t, false)
	note := func() (string, bool) { p := sh.panel(sh.last); return p.Note, p.Alert }
	sh.act.OpenDashboard = func(string) error { return errors.New("no browser") }
	sh.click("open")
	if text, alert := note(); text != "Could not open the dashboard: no browser" || !alert {
		t.Fatalf("open: %q %v", text, alert)
	}
	sh.click("switch:gemini:1")
	if text, alert := note(); text != "Switch failed: no gemini accounts here." || !alert {
		t.Fatalf("unknown provider: %q %v", text, alert)
	}
	st := sh.last
	key := acct(3, "key@example.com", "", false, nil, nil, "", nil)
	key["kind"] = "api_key"
	st.Accounts = append(st.Accounts, key)
	sh.update(st)
	sh.act.Ask = nil
	sh.click("switch:claude:3")
	if text, alert := note(); !strings.HasPrefix(text, "Not switched: account #3 uses an API key") || !alert {
		t.Fatalf("API key without a question: %q %v", text, alert)
	}
	rig.latest = "v2.2.0"
	if _, err := sh.checkRelease(); err != nil {
		t.Fatal(err)
	}
	sh.act.Upgrade = func(string) (string, error) { return "", errors.New("offline") }
	sh.click("install-update")
	if text, alert := note(); text != "Update failed: offline" || !alert {
		t.Fatalf("failed update: %q %v", text, alert)
	}
	sh.act.Upgrade = func(string) (string, error) { return "Updated tycswap 2.1.0 → 2.2.0", nil }
	sh.click("install-update")
	if text, alert := note(); text != "Updated tycswap 2.1.0 → 2.2.0" || alert {
		t.Fatalf("update: %q %v", text, alert)
	}
	rig.claude = brewSeat("2.1.280", "2.1.281")
	sh.checkClaudeCode(false)
	sh.click("claude-code")
	if text, alert := note(); text != "Claude Code updated. Restart running Claude Code sessions to use the new version." || alert {
		t.Fatalf("Claude Code update: %q %v", text, alert)
	}
	if notes := strings.Join(ft.notesNow(), "\n"); !strings.Contains(notes, "Could not open the dashboard | No browser") || !strings.Contains(notes, "Update failed | offline") {
		t.Fatalf("notifications %q", notes)
	}
}

func TestTrayPanelRepaintsDoNotInterleave(t *testing.T) {
	sh, ft, rig := updatesShell(t, false)
	pt := &orderedPanelTray{fakeTray: ft}
	sh.tray = pt
	// Autostart is read while the panel is laid out; a pause there is the
	// window in which the other check's repaint could land first.
	sh.act.Autostart = func() (bool, error) { time.Sleep(2 * time.Millisecond); return false, nil }
	rig.latest = "v2.2.0"
	rig.claude = brewSeat("2.1.280", "2.1.281")
	sh.click("update")
	pt.mu.Lock()
	order, panel := pt.order, pt.panel
	pt.mu.Unlock()
	if len(order) < 4 {
		t.Fatalf("expected a repaint per check, got %v", order)
	}
	for i, step := range order {
		if want := []string{"menu", "panel"}[i%2]; step != want {
			t.Fatalf("repaints interleaved: %v", order)
		}
	}
	for _, id := range []string{"install-update", "claude-code"} {
		if !slices.ContainsFunc(panel.Actions, func(a tray.Item) bool { return a.ID == id && !a.Disabled }) {
			t.Fatalf("%s missing after both checks: %v", id, order)
		}
	}
}
