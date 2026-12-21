//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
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
		requireLinkTarget(t, other, sw.DefaultProfileDir())
		if got, err := store.SelectedMythosDigest(root); err != nil || got != filepath.Base(to) {
			t.Errorf("Mythos login in use: %q, %v", got, err)
		}
		for _, line := range []string{
			"  2 Mythos sessions moved to the Mythos login of Account-3.\n",
			"  1 Opus session moved to the default login of Account-1.\n",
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
		if moves != 3 {
			t.Errorf("log %q names %d session moves, want 3", logLines(t, sw), moves)
		}
	})
}

// ownLoginSessionFixture is mythosTickFixture with the Fable store on
// account 3.
func ownLoginSessionFixture(t *testing.T, off bool) (*core.Switcher, string) {
	t.Helper()
	sw, _ := (fableTickFixture{def: "1", live: "3", logins: []string{"3"}, off: off, usage: map[string][3]float64{
		"1": {5, 15, 25}, "2": {5, 15, 20}, "3": {5, 15, 30}, "4": {1, 1, 1},
	}}).build(t)
	from, _ := addMythosTestLogins(t, sw)
	return sw, from
}

// A session of another model goes where its placement puts it.
func TestDisableMovesSessionsOfEveryModelAtOnce(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for model, tc := range map[string]struct{ fable, line string }{
			"opus":   {line: "1 Opus session moved to the default login of Account-1."},
			"sonnet": {line: "1 Sonnet session moved to the default login of Account-1."},
			"":       {line: "1 session moved to the default login of Account-1."},
			"fable":  {fable: "3", line: "1 Fable session moved to the Fable login of Account-3."},
		} {
			t.Run("model "+model, func(t *testing.T) {
				sw, from := ownLoginSessionFixture(t, off)
				link := bindTickSession(t, sw, tickSessionA, model, from)
				code, out, msg := runHuman(t, "disable", "2")
				if code != 0 || !strings.Contains(out, "  "+tc.line+"\n") {
					t.Fatalf("disable 2: %d %q %s, want %q", code, out, msg, tc.line)
				}
				want := sw.DefaultProfileDir()
				if tc.fable != "" {
					want = paths.FableStoreDir(sw.BackupDir())
				}
				requireLinkTarget(t, link, want)
			})
		}
	})
}

// A login chosen by hand holds, and what the session waited for on the old
// login ends with the move.
func TestDisableMovesAHeldSessionAndEndsItsWait(t *testing.T) {
	sw, from := ownLoginSessionFixture(t, true)
	links := map[string]string{"default": bindTickSession(t, sw, tickSessionA, "opus", from), "fable": bindTickSession(t, sw, tickSessionB, "opus", from)}
	ids := map[string]string{"default": tickSessionA, "fable": tickSessionB}
	for login, link := range links {
		if err := reporting.UpdateSessionLink(sw.BackupDir(), ids[login], link, sw.Clk.Now(), func(rec *reporting.SessionLink) error {
			rec.Question, rec.ResumeMythos, rec.Placed = "asked", filepath.Base(from), false
			if login == "fable" {
				rec.Wanted = "fable"
			} else {
				rec.FableAdmission = filepath.Base(from)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, msg := runHuman(t, "disable", "2"); code != 0 {
		t.Fatal(msg)
	}
	for login, link := range links {
		want := sw.DefaultProfileDir()
		if login == "fable" {
			want = paths.FableStoreDir(sw.BackupDir())
		}
		requireLinkTarget(t, link, want)
		rec, err := reporting.InspectSessionLink(sw.BackupDir(), ids[login], sw.Clk.Now())
		if err != nil || rec.Question != "" || rec.ResumeMythos != "" || rec.FableAdmission != "" || !rec.Placed {
			t.Errorf("%s: %+v, %v", login, rec, err)
		}
	}
}

// The account is enabled again before its sessions are moved.
func TestSessionsOfAnAccountEnabledMeanwhileStay(t *testing.T) {
	sw, from := ownLoginSessionFixture(t, true)
	link := bindTickSession(t, sw, tickSessionA, "opus", from)
	if err := leaveMythosLogin(sw, groups.Account{Number: "2", Email: fableEmail("2")}, "test"); err != nil {
		t.Fatal(err)
	}
	requireLinkTarget(t, link, from)
}

// The session of a disabled account that had the default login too follows it
// to the account it went to.
func TestDisableMovesSessionsAfterTheDefaultLogin(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		sw, from := ownLoginSessionFixture(t, off)
		if _, err := sw.SwitchTo("2", true); err != nil {
			t.Fatal(err)
		}
		setRecord(t, sw, "1", "disabled", true)
		setRecord(t, sw, "4", "kind", "api_key")
		link := bindTickSession(t, sw, tickSessionA, "opus", from)
		code, out, msg := runHuman(t, "disable", "2")
		if line := "  1 Opus session moved to the default login of Account-3.\n"; code != 0 || !strings.Contains(out, line) {
			t.Fatalf("disable 2: %d %q %s, want %q", code, out, msg, line)
		}
		requireLinkTarget(t, link, sw.DefaultProfileDir())
	})
}

func TestDisableLeavesSessionsWhosePlacementHasNoRoom(t *testing.T) {
	room := map[string][3]float64{"1": {5, 15, 25}, "3": {5, 15, 30}}
	for name, tc := range map[string]struct {
		model, why string
		setup      func(t *testing.T, sw *core.Switcher)
		clear      func(t *testing.T, sw *core.Switcher)
	}{
		"the default login is at its limit": {model: "opus", why: "Account-1 has no remaining quota for this session",
			setup: func(t *testing.T, sw *core.Switcher) {
				writeTickUsage(t, sw, map[string][3]float64{"1": {100, 15, 25}, "3": {5, 15, 30}})
			},
			clear: func(t *testing.T, sw *core.Switcher) { writeTickUsage(t, sw, room) }},
		"the default login's usage is unknown": {model: "opus", why: "it is not known whether Account-1 has room",
			setup: func(t *testing.T, sw *core.Switcher) {
				writeTickUsage(t, sw, map[string][3]float64{"3": {5, 15, 30}})
			},
			clear: func(t *testing.T, sw *core.Switcher) { writeTickUsage(t, sw, room) }},
		"the Fable store's usage is unknown": {model: "fable", why: "it is not known whether Account-3 has room",
			setup: func(t *testing.T, sw *core.Switcher) {
				writeTickUsage(t, sw, map[string][3]float64{"1": {5, 15, 100}})
			},
			clear: func(t *testing.T, sw *core.Switcher) { writeTickUsage(t, sw, room) }},
		"the default login is allocated away": {model: "opus", why: "Account-1 is allocated to fable",
			setup: func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "1", store.ModelsKey, []string{"fable"}) },
			clear: func(t *testing.T, sw *core.Switcher) {
				setRecord(t, sw, "1", store.ModelsKey, []string{"fable", "opus"})
			}},
		"the default login is on a disabled account": {model: "opus", why: "Account-1 is disabled",
			setup: func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "1", "disabled", true) },
			clear: func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "1", "disabled", false) }},
		"the Fable store is reserved": {model: "fable", why: errFableReserved.Error(),
			setup: func(t *testing.T, sw *core.Switcher) { parkFable(t, sw, true) },
			clear: func(t *testing.T, sw *core.Switcher) { parkFable(t, sw, false) }},
	} {
		t.Run(name, func(t *testing.T) {
			forEachAutoSwitch(t, func(t *testing.T, off bool) {
				sw, from := ownLoginSessionFixture(t, off)
				link := bindTickSession(t, sw, tickSessionA, tc.model, from)
				tc.setup(t, sw)
				code, out, msg := runHuman(t, "disable", "2")
				user := strings.ToUpper(tc.model[:1]) + tc.model[1:] + " session"
				said := "still in use by 1 " + user + ": no login can take over: " + tc.why
				line := "  Account-2 is " + said + "."
				if off {
					line += " Run tycswap disable 2 again to retry."
				}
				if code != 0 || !strings.Contains(out, line+"\n") {
					t.Fatalf("disable 2: %d %q %s, want %q", code, out, msg, line)
				}
				if !logHas(t, sw, "Account 2 is disabled and "+said) {
					t.Errorf("log %q lacks %q", logLines(t, sw), said)
				}
				requireLinkTarget(t, link, from)
				if rec, err := reporting.InspectSessionLink(sw.BackupDir(), tickSessionA, sw.Clk.Now()); err != nil || rec.Question != "" {
					t.Errorf("the disable asked a question: %+v, %v", rec, err)
				}
				tc.clear(t, sw)
				if code, _, msg := runHuman(t, "disable", "2"); code != 0 {
					t.Fatal(msg)
				}
				if got, err := os.Readlink(link); err != nil || got == from {
					t.Errorf("disabling again left the session on %s, %v", got, err)
				}
			})
		})
	}
}

func parkFable(t *testing.T, sw *core.Switcher, parked bool) {
	t.Helper()
	if err := sw.Store.ForFable().SetFableAllocationParked(parked); err != nil {
		t.Fatal(err)
	}
}

// The Mythos login in use, another account's, cannot take the sessions: the
// one they move to takes its place.
func TestDisableChangesAMythosLoginInUseThatCannotTakeOver(t *testing.T) {
	for name, tc := range map[string]struct {
		used   float64
		models []string
	}{
		"at its limit":   {used: 100},
		"allocated away": {used: 10, models: []string{"opus"}},
	} {
		t.Run(name, func(t *testing.T) {
			sw, from, to := mythosTickFixture(t, 20, 30, true)
			inUse := store.MythosLoginDir(sw.BackupDir(), fableEmail("4"), "")
			writeFile(t, filepath.Join(inUse, ".credentials.json"), dryCreds("mythos-4", "refresh-4"))
			writeTickUsage(t, sw, map[string][3]float64{"2": {5, 15, 20}, "3": {5, 15, 30}, "4": {5, 15, tc.used}})
			if tc.models != nil {
				setRecord(t, sw, "4", store.ModelsKey, tc.models)
			}
			if err := store.SelectMythosLogin(sw.BackupDir(), inUse); err != nil {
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
		})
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
