//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/tui"
)

func TestDisableMovesMythosSessionsAtOnce(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		sw, from, to := mythosTickFixture(t, 20, 30, off)
		root := sw.BackupDir()
		if err := store.SelectMythosLogin(root, from); err != nil {
			t.Fatal(err)
		}
		if _, err := switchMythosBy(sw, "2", "test"); err != nil { // stamps the hold of a hand choice
			t.Fatal(err)
		}
		first := bindTickSession(t, sw, tickSessionA, "mythos", from)
		second := bindTickSession(t, sw, tickSessionB, "mythos", from)
		other := bindTickSession(t, sw, tickSessionC, "opus", from)
		code, out, msg := runHuman(t, "disable", "2")
		if code != 0 {
			t.Fatalf("disable 2: %d %s %s", code, out, msg)
		}
		requireLinkTarget(t, first, to)
		requireLinkTarget(t, second, to)
		requireLinkTarget(t, other, from)
		if got, err := store.SelectedMythosDigest(root); err != nil || got != filepath.Base(to) {
			t.Errorf("Mythos login in use: %q, %v", got, err)
		}
		for _, line := range []string{
			"  2 Mythos sessions moved to the Mythos login of Account-3.\n",
			"  Account-2 is still in use by 1 other session on its Mythos login: only Mythos sessions move off it.\n",
		} {
			if !strings.Contains(out, line) {
				t.Errorf("disable printed %q, want %q in it", out, line)
			}
		}
		moves := 0
		for _, line := range logLines(t, sw) {
			if strings.HasPrefix(line, "Session ") && strings.Contains(line, " moved from ") && strings.Contains(line, wantCLIActor(t)+" (disable)") {
				moves++
			}
		}
		if moves != 2 {
			t.Errorf("log %q names %d session moves, want 2", logLines(t, sw), moves)
		}
	})
}

// The Mythos login in use, another account's, is at its limit: the one the
// sessions move to takes its place.
func TestDisableChangesASpentMythosLoginInUse(t *testing.T) {
	sw, from, to := mythosTickFixture(t, 20, 30, true)
	spent := store.MythosLoginDir(sw.BackupDir(), fableEmail("4"), "")
	writeFile(t, filepath.Join(spent, ".credentials.json"), dryCreds("mythos-4", "refresh-4"))
	writeTickUsage(t, sw, map[string][3]float64{"2": {5, 15, 20}, "3": {5, 15, 30}, "4": {5, 15, 100}})
	if err := store.SelectMythosLogin(sw.BackupDir(), spent); err != nil {
		t.Fatal(err)
	}
	link := bindTickSession(t, sw, tickSessionA, "mythos", from)
	if code, _, msg := runHuman(t, "disable", "2"); code != 0 {
		t.Fatal(msg)
	}
	requireLinkTarget(t, link, to)
	if got, err := store.SelectedMythosDigest(sw.BackupDir()); err != nil || got != filepath.Base(to) {
		t.Errorf("Mythos login in use: %q, %v", got, err)
	}
}

func TestDisableLeavesMythosSessionsWithoutAnotherLogin(t *testing.T) {
	for name, tc := range map[string]struct {
		room  float64
		setup func(t *testing.T, sw *core.Switcher, to string)
	}{
		"at the limit": {room: 100},
		"usage unknown": {room: 30, setup: func(t *testing.T, sw *core.Switcher, _ string) {
			writeTickUsage(t, sw, map[string][3]float64{"2": {5, 15, 20}})
		}},
		"no signed-in login": {room: 30, setup: func(t *testing.T, _ *core.Switcher, to string) { _ = os.Remove(filepath.Join(to, ".credentials.json")) }},
		"allocated away": {room: 30, setup: func(t *testing.T, _ *core.Switcher, _ string) {
			if code, _, msg := runSub(t, "models", "3", "opus"); code != 0 {
				t.Fatal(msg)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			sw, from, to := mythosTickFixture(t, 20, tc.room, true)
			root := sw.BackupDir()
			if tc.setup != nil {
				tc.setup(t, sw, to)
			}
			if err := store.SelectMythosLogin(root, from); err != nil {
				t.Fatal(err)
			}
			link := bindTickSession(t, sw, tickSessionA, "mythos", from)
			code, out, msg := runHuman(t, "disable", "2")
			if code != 0 {
				t.Fatalf("disable 2: %d %s %s", code, out, msg)
			}
			requireLinkTarget(t, link, from)
			if got, err := store.SelectedMythosDigest(root); err != nil || got != "" {
				t.Errorf("the selection of the disabled account was not cleared: %q, %v", got, err)
			}
			if line := "  Account-2 is still in use by 1 Mythos session: no Mythos login has room. Run tycswap disable 2 again to retry.\n"; !strings.Contains(out, line) {
				t.Errorf("disable printed %q, want %q in it", out, line)
			}
			if line := "Account 2 is disabled and still in use by 1 Mythos session: no Mythos login has room"; !logHas(t, sw, line) {
				t.Errorf("log %q lacks %q", logLines(t, sw), line)
			}
		})
	}
}

func TestMythosSessionsThatStayedAreMovedLater(t *testing.T) {
	for _, by := range []string{"disable again", "scheduled run"} {
		t.Run(by, func(t *testing.T) {
			sw, from, to := mythosTickFixture(t, 20, 100, true)
			link := bindTickSession(t, sw, tickSessionA, "mythos", from)
			if code, _, msg := runHuman(t, "disable", "2"); code != 0 {
				t.Fatal(msg)
			}
			requireLinkTarget(t, link, from)
			writeTickUsage(t, sw, map[string][3]float64{"1": {5, 15, 25}, "3": {5, 15, 30}})
			if by == "disable again" {
				if code, _, msg := runHuman(t, "disable", "2"); code != 0 {
					t.Fatal(msg)
				}
			} else {
				if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "true"); err != nil {
					t.Fatal(err)
				}
				runCodex(t, "", "auto", "--once", "--json")
			}
			requireLinkTarget(t, link, to)
		})
	}
}

func TestDashboardAndTUIDisableMovesMythosSessions(t *testing.T) {
	disable := map[string]func(t *testing.T, f tui.Facade){
		"dashboard": nil,
		"tui": func(t *testing.T, f tui.Facade) {
			if err := f.SetAccountDisabled("2", true); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, run := range disable {
		t.Run(name, func(t *testing.T) {
			sw, from, to := mythosTickFixture(t, 20, 30, true)
			link := bindTickSession(t, sw, tickSessionA, "mythos", from)
			if run == nil {
				_, post := serveDashboard(t, sw, testOwner)
				if status, body := post("/api/accounts/claude:2/disable", ""); status != 200 {
					t.Fatalf("disable returned %d: %v", status, body)
				}
			} else {
				prev := tuiRun
				t.Cleanup(func() { tuiRun = prev })
				tuiRun = func(f tui.Facade, _ string, _ ...tui.Option) int { run(t, f); return 0 }
				runTUI(sw, "")
			}
			requireLinkTarget(t, link, to)
			if !sw.IsAccountDisabled("2") {
				t.Error("account 2 is not disabled")
			}
		})
	}
}
