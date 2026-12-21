//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/filelock"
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
		if err := reporting.UpdateSessionLink(root, tickSessionA, first, sw.Clk.Now(), func(rec *reporting.SessionLink) error {
			rec.Placed = false
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		code, out, msg := runHuman(t, "disable", "2")
		if code != 0 {
			t.Fatalf("disable 2: %d %s %s", code, out, msg)
		}
		requireLinkTarget(t, first, to)
		if links, err := reporting.LinkedSessions(root); err != nil || !slices.ContainsFunc(links, func(rec reporting.SessionLink) bool { return rec.ID == tickSessionA && rec.Placed }) {
			t.Errorf("the moved Mythos session is not recorded as placed: %+v, %v", links, err)
		}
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

// Every session the row counts is named, also one without a usable record.
func TestDisableNamesSessionsWithoutAUsableRecord(t *testing.T) {
	records := func(sw *core.Switcher) string { return filepath.Join(sw.BackupDir(), "default_models.json") }
	for name, tc := range map[string]struct {
		setup func(t *testing.T, sw *core.Switcher, from string)
		code  int
	}{
		"no record": {setup: func(t *testing.T, sw *core.Switcher, from string) {
			if _, err := reporting.CreateSessionLink(sw.BackupDir(), from); err != nil {
				t.Fatal(err)
			}
		}},
		"a damaged record": {setup: func(t *testing.T, sw *core.Switcher, from string) {
			bindTickSession(t, sw, tickSessionA, "opus", from)
			writeFile(t, records(sw), `{"schemaVersion":1,"sessions":{"`+tickSessionA+`":{"store":"x"}}}`)
		}},
		"unreadable records": {code: 1, setup: func(t *testing.T, sw *core.Switcher, from string) {
			bindTickSession(t, sw, tickSessionA, "opus", from)
			writeFile(t, records(sw), "{")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			sw, from := ownLoginSessionFixture(t, true)
			tc.setup(t, sw, from)
			code, out, msg := runHuman(t, "disable", "2")
			want := "still in use by 1 session: no usable session record"
			if code != tc.code || !strings.Contains(out, "  Account-2 is "+want+". Run tycswap disable 2 again to retry.\n") || !logHas(t, sw, "Account 2 is disabled and "+want) {
				t.Errorf("disable 2: %d %q %q, want %d and %q", code, out, msg, tc.code, want)
			}
			if _, out, _ := runHuman(t, "list"); !strings.Contains(out, "(disabled, still in use by 1 session on its Mythos login)") {
				t.Errorf("list %q", out)
			}
		})
	}
}

// Only a Mythos session's move reads settings.json.
func TestDisableWithUnreadableSettings(t *testing.T) {
	for model, code := range map[string]int{"opus": 0, "mythos": 1} {
		t.Run(model, func(t *testing.T) {
			sw, from := ownLoginSessionFixture(t, true)
			link := bindTickSession(t, sw, tickSessionA, model, from)
			writeFile(t, settings.SettingsPath(sw.BackupDir()), "[]")
			got, out, msg := runHuman(t, "disable", "2")
			if got != code || !sw.IsAccountDisabled("2") {
				t.Fatalf("disable 2: %d %q %q, want %d", got, out, msg, code)
			}
			if model == "opus" {
				requireLinkTarget(t, link, sw.DefaultProfileDir())
				return
			}
			requireLinkTarget(t, link, from)
			if want := "Account-2 is disabled. Session moves pending: session " + tickSessionA + ": settings.json is not a JSON object"; !strings.Contains(msg, want) {
				t.Errorf("stderr %q, want %q in it", msg, want)
			}
		})
	}
}

// Clients that refresh the login hold its sessions back; one wait serves all
// of them, and the command fails and names each.
func TestDisableWaitsOnceForTheClientsRefresh(t *testing.T) {
	sw, from := ownLoginSessionFixture(t, true)
	ids := []string{tickSessionA, tickSessionB, tickSessionC}
	var links []string
	for _, id := range ids {
		links = append(links, bindTickSession(t, sw, id, "opus", from))
	}
	refresh := filepath.Join(from, ".oauth_refresh.lock")
	if err := os.Mkdir(refresh, 0o700); err != nil {
		t.Fatal(err)
	}
	began, end := time.Now(), cclock.RefreshWaitEnd()
	code, out, msg := runHuman(t, "disable", "2")
	if took, wait := time.Since(began), end.Sub(began); took >= 2*wait {
		t.Errorf("disable took %s, want one wait of %s", took, wait)
	}
	if code != 1 || !strings.Contains(msg, "Account-2 is disabled. Session moves pending: ") || strings.Contains(out, "moved to") {
		t.Fatalf("disable 2: %d %q %q", code, out, msg)
	}
	for i, id := range ids {
		if !strings.Contains(msg, "session "+id+": ") {
			t.Errorf("stderr %q does not name session %s", msg, id)
		}
		requireLinkTarget(t, links[i], from)
	}
	if err := os.Remove(refresh); err != nil {
		t.Fatal(err)
	}
	if code, _, msg := runHuman(t, "disable", "2"); code != 0 {
		t.Fatal(msg)
	}
	for _, link := range links {
		requireLinkTarget(t, link, sw.DefaultProfileDir())
	}
}

// A client's refresh that ends in time only delays the move.
func TestDisableMovesASessionOnceTheClientsRefreshEnds(t *testing.T) {
	sw, from, to := mythosTickFixture(t, 20, 30, true)
	link := bindTickSession(t, sw, tickSessionA, "mythos", from)
	refresh := filepath.Join(from, ".oauth_refresh.lock")
	if err := os.Mkdir(refresh, 0o700); err != nil {
		t.Fatal(err)
	}
	removed := make(chan error, 1)
	go func() {
		time.Sleep(time.Second)
		removed <- os.Remove(refresh)
	}()
	code, out, msg := runHuman(t, "disable", "2")
	if err := <-removed; err != nil || code != 0 {
		t.Fatalf("disable 2: %d %q %q, lock %v", code, out, msg, err)
	}
	requireLinkTarget(t, link, to)
}

// A session stayed for want of room. Later the Mythos login in use, allocated
// away from Mythos, and another have room: the scheduled run takes the other.
func TestScheduledRunMovesASessionPastAMythosLoginAllocatedAway(t *testing.T) {
	sw, from, inUse := mythosTickFixture(t, 20, 100, false)
	other := store.MythosLoginDir(sw.BackupDir(), fableEmail("4"), "")
	writeFile(t, filepath.Join(other, ".credentials.json"), dryCreds("mythos-4", "refresh-4"))
	writeTickUsage(t, sw, map[string][3]float64{"2": {5, 15, 20}, "3": {5, 15, 100}, "4": {5, 15, 100}})
	setRecord(t, sw, "3", store.ModelsKey, []string{"opus"})
	if err := store.SelectMythosLogin(sw.BackupDir(), inUse); err != nil {
		t.Fatal(err)
	}
	link := bindTickSession(t, sw, tickSessionA, "mythos", from)
	if code, _, msg := runHuman(t, "disable", "2"); code != 0 {
		t.Fatal(msg)
	}
	requireLinkTarget(t, link, from)
	writeTickUsage(t, sw, map[string][3]float64{"1": {5, 15, 25}, "2": {5, 15, 20}, "3": {5, 15, 30}, "4": {5, 15, 10}})
	_, out, _ := runCLI(t, []string{"auto", "--once", "--json"}, false, false)
	if target, err := os.Readlink(link); err != nil || target != other {
		t.Fatalf("session link %s, %v, want account 4's login; run %s", target, err, out)
	}
}

// The sessions move also when a login on the account could not.
func TestDisableMovesSessionsWhenALoginCannotMove(t *testing.T) {
	sw, from, to := mythosTickFixture(t, 20, 30, true)
	if _, err := sw.SwitchTo("2", true); err != nil {
		t.Fatal(err)
	}
	link := bindTickSession(t, sw, tickSessionA, "mythos", from)
	writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", "1.json"), "{")
	if code, out, msg := runHuman(t, "disable", "2"); code != 1 || !strings.Contains(defaultLive(t, sw), "at-d2") {
		t.Fatalf("disable 2: %d %q %q, default login %s", code, out, msg, defaultLive(t, sw))
	}
	requireLinkTarget(t, link, to)
}

// A session leaves the login between the listing and its move, which waits
// for the store lock: nothing is said of it.
func TestDisableLeavesASessionAloneThatLeftMeanwhile(t *testing.T) {
	sw, from, to := mythosTickFixture(t, 20, 30, true)
	root := sw.BackupDir()
	link := bindTickSession(t, sw, tickSessionA, "mythos", from)
	records := filepath.Join(root, "default_models.json")
	relink := func(target string) {
		t.Helper()
		if err := os.Symlink(target, link+".new"); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(link+".new", link); err != nil {
			t.Fatal(err)
		}
	}
	before := readOrAbsent(t, records)
	if err := reporting.UpdateSessionLink(root, tickSessionA, link, sw.Clk.Now(), func(rec *reporting.SessionLink) error {
		rec.Target = to
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	after := readOrAbsent(t, records)
	writeFile(t, records, before)
	relink(from)
	setRecord(t, sw, "2", "disabled", true)

	path := filepath.Join(root, ".lock")
	held := filelock.New(path, time.Second)
	if ok, err := held.Acquire(0); err != nil || !ok {
		t.Fatalf("hold the store lock: %v, %v", ok, err)
	}
	defer held.Release()
	opened := watchOpen(t, path)
	done := make(chan error, 1)
	go func() {
		done <- leaveMythosLogin(sw, groups.Account{Number: "2", Email: fableEmail("2")}, "test")
	}()
	opened()
	writeFile(t, records, after)
	relink(to)
	held.Release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	requireLinkTarget(t, link, to)
	if logStarts(t, sw, "Account 2 is disabled and still in use") {
		t.Errorf("log %q names a session that had left", logLines(t, sw))
	}
}

// watchOpen returns a wait for the next open of path.
func watchOpen(t *testing.T, path string) func() {
	t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(fd) })
	if _, err := unix.InotifyAddWatch(fd, path, unix.IN_OPEN); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		for {
			n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 5000)
			if err == unix.EINTR {
				continue
			}
			if n != 1 || err != nil {
				t.Fatalf("%s was not opened: %d, %v", path, n, err)
			}
			return
		}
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
