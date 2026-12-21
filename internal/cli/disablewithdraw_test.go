//go:build linux

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

func withdrawalFixture(t *testing.T) *core.Switcher {
	t.Helper()
	return withdrawalFixtureAuto(t, true)
}

func withdrawalFixtureAuto(t *testing.T, off bool) *core.Switcher {
	t.Helper()
	sw, _ := (fableTickFixture{def: "1", live: "1", off: off, logins: []string{"1", "2", "3"},
		usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	setRecord(t, sw, "2", store.ModelsKey, []string{"opus"})
	setRecord(t, sw, "3", store.ModelsKey, []string{"fable"})
	setRecord(t, sw, "4", "kind", "api_key")
	return sw
}

// runningSession registers this process as a session of model in the default
// profile, on the Fable store for fable, and returns its registry file.
func runningSession(t *testing.T, sw *core.Switcher, model string) string {
	t.Helper()
	pid := strconv.Itoa(os.Getpid())
	registration := filepath.Join(sw.DefaultProfileDir(), "sessions", pid+".json")
	writeFile(t, registration, `{"sessionId":"active","pid":`+pid+`}`)
	scope := ""
	if model == "fable" {
		scope = "fable"
	}
	if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), "active", model, scope, sw.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	return registration
}

func logHas(t *testing.T, sw *core.Switcher, want string) bool {
	t.Helper()
	return slices.Contains(logLines(t, sw), want)
}

func logStarts(t *testing.T, sw *core.Switcher, prefix string) bool {
	t.Helper()
	return slices.ContainsFunc(logLines(t, sw), func(line string) bool { return strings.HasPrefix(line, prefix) })
}

// forEachAutoSwitch runs run with auto-switch off and on.
func forEachAutoSwitch(t *testing.T, run func(t *testing.T, off bool)) {
	t.Helper()
	for name, off := range map[string]bool{"auto-switch off": true, "auto-switch on": false} {
		t.Run(name, func(t *testing.T) { run(t, off) })
	}
}

func TestDisableMovesLoginsThatSessionsUse(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for _, model := range []string{"opus", "fable"} {
			t.Run(model, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				for _, path := range []string{sw.StatePath(), sw.Store.ForFable().StatePath()} {
					if err := autoswitch.HandSwitch(path, sw.Clk, nil, func() (string, error) { return "1", nil }); err != nil {
						t.Fatal(err)
					}
				}
				registration := runningSession(t, sw, model)
				code, out, msg := runHuman(t, "disable", "1")
				if code != 0 || !strings.Contains(defaultLive(t, sw), "at-d2") || !strings.Contains(storeLive(t, sw), "at-f3") {
					t.Fatalf("logins in use did not move at once: exit %d: %s %s", code, out, msg)
				}
				if cfg, _, _ := sw.GetCurrentAccount(); cfg != fableEmail("2") {
					t.Fatalf("default config account %q", cfg)
				}
				for _, line := range []string{"  The default login is now Account-2.", "  The Fable login is now Account-3."} {
					if !strings.Contains(out, line+"\n") {
						t.Errorf("disable printed %q, want %q in it", out, line)
					}
				}
				if _, err := os.Stat(registration); err != nil {
					t.Errorf("the running session's registration: %v", err)
				}
			})
		}
	})
}

// A login under running sessions goes only to an account with known room.
func TestDisableLeavesLoginsInUseWithoutKnownRoom(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for name, usage := range map[string]map[string][3]float64{
			"at the limit":  {"2": {100, 20, 30}, "3": {10, 20, 100}},
			"usage unknown": {},
		} {
			t.Run(name, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				writeTickUsage(t, sw, usage)
				runningSession(t, sw, "fable")
				code, out, msg := runHuman(t, "disable", "1")
				if code != 0 || !strings.Contains(defaultLive(t, sw), "at-d1") || !strings.Contains(storeLive(t, sw), "at-f1") {
					t.Fatalf("logins did not stay: exit %d: %s %s", code, out, msg)
				}
				for _, login := range []string{"default login", "Fable store"} {
					line := "  Account-1 is still in use by the " + login + ": no account has room."
					if off {
						line += " Run tycswap disable 1 again to retry."
					}
					if !strings.Contains(out, line+"\n") {
						t.Errorf("disable printed %q, want %q in it", out, line)
					}
					if want := "Account 1 is disabled and still in use by the " + login + ": no account has room"; !logHas(t, sw, want) {
						t.Errorf("log %q lacks %q", logLines(t, sw), want)
					}
				}
				writeTickUsage(t, sw, map[string][3]float64{"2": {10, 20, 30}, "3": {10, 20, 30}})
				if err := sw.SetAccountDisabled("1", true); err != nil || !strings.Contains(defaultLive(t, sw), "at-d2") || !strings.Contains(storeLive(t, sw), "at-f3") {
					t.Fatalf("disabling again did not move the logins: %v", err)
				}
			})
		}
	})
}

// The target is chosen again under the write locks: here its room ends between
// the two readings, the second of which the enabled check precedes.
func TestWithdrawalChecksItsTargetUnderTheWriteLocks(t *testing.T) {
	sw := withdrawalFixtureAuto(t, false)
	runningSession(t, sw, "opus")
	setRecord(t, sw, "1", "disabled", true)
	asked := 0
	enabled := func() bool {
		if asked++; asked == 2 {
			writeTickUsage(t, sw, map[string][3]float64{"2": {100, 20, 30}, "3": {10, 20, 100}})
		}
		return true
	}
	err := lifecycle.RetryDisabledSelections(sw.Store, enabled, func(w lifecycle.Withdrawal) {
		if !w.Fable && w.Stays == "" {
			t.Errorf("withdrew %+v", w)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "the eligible replacement changed before withdrawal") || !strings.Contains(defaultLive(t, sw), "at-d1") {
		t.Fatalf("error %v, default login %s", err, defaultLive(t, sw))
	}
}

// Its room ends while disable waits for the write locks: disable chooses again.
func TestDisableChoosesAgainWhenItsTargetChanges(t *testing.T) {
	sw := withdrawalFixtureAuto(t, true)
	setRecord(t, sw, "3", store.ModelsKey, []string{"opus", "fable"})
	writeTickUsage(t, sw, map[string][3]float64{"2": {1, 2, 3}, "3": {10, 20, 30}})
	runningSession(t, sw, "opus")
	state := filelock.New(filepath.Join(sw.BackupDir(), ".autoswitch_state.lock"), time.Second)
	if ok, err := state.Acquire(0); err != nil || !ok {
		t.Fatalf("hold the state lock: %v, %v", ok, err)
	}
	defer state.Release()
	done := make(chan error, 1)
	go func() { done <- sw.SetAccountDisabled("1", true) }()
	for deadline := time.Now().Add(5 * time.Second); !sw.IsAccountDisabled("1"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("disable did not write the roster")
		}
	}
	path := filepath.Join(sw.BackupDir(), ".lock")
	held := filelock.New(path, 5*time.Second)
	if ok, err := held.Acquire(0); err != nil || !ok {
		t.Fatalf("hold the store lock: %v, %v", ok, err)
	}
	defer held.Release()
	opened := watchOpen(t, path)
	state.Release()
	opened()
	writeTickUsage(t, sw, map[string][3]float64{"2": {100, 20, 30}, "3": {10, 20, 30}})
	held.Release()
	if err := <-done; err != nil || !strings.Contains(defaultLive(t, sw), "at-d3") {
		t.Fatalf("disable: %v, default login %s, want account 3's", err, defaultLive(t, sw))
	}
}

const clearedLogin = `{"claudeAiOauth":{"accessToken":"","refreshToken":"","expiresAt":0}}`

// A login in use that nothing proves to be its account's stays, and says so.
func TestDisableLeavesALoginInUseWithoutAVerifiedOwner(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for name, tc := range map[string]struct{ model, live, login string }{
			"default login, unknown": {"opus", dryCreds("unrelated", "unrelated-refresh"), "default login"},
			"default login, cleared": {"opus", clearedLogin, "default login"},
			"Fable store, unknown":   {"fable", dryCreds("unrelated", "unrelated-refresh"), "Fable store"},
			"Fable store, cleared":   {"fable", clearedLogin, "Fable store"},
		} {
			t.Run(name, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				runningSession(t, sw, tc.model)
				live, saved := defaultLive, sw.Store
				if tc.model == "fable" {
					live, saved = storeLive, sw.Store.ForFable()
					if err := saved.RecordFableLive("1", storeLive(t, sw)); err != nil {
						t.Fatal(err)
					}
				}
				if err := saved.Creds.WriteActiveAccount(tc.live); err != nil {
					t.Fatal(err)
				}
				inUse := live(t, sw)
				stored, _ := saved.ReadAccountCredentials("1", fableEmail("1"))
				code, out, msg := runHuman(t, "disable", "1")
				said := "still in use by the " + tc.login + ": whose login it is cannot be verified"
				if code != 0 || !strings.Contains(out, "  Account-1 is "+said+".") || !logHas(t, sw, "Account 1 is disabled and "+said) {
					t.Fatalf("disable 1: %d %q %q, log %q, want %q", code, out, msg, logLines(t, sw), said)
				}
				if after, _ := saved.ReadAccountCredentials("1", fableEmail("1")); live(t, sw) != inUse || after != stored {
					t.Error("the login in use or the stored one changed")
				}
				if off {
					return
				}
				if code, out, _ := runCLI(t, []string{"auto", "--once", "--json"}, false, false); strings.Contains(out, "ownership") {
					t.Errorf("a scheduled run reports the login that stays: %d %s", code, out)
				}
			})
		}
	})
}

// The default login of a disabled account cannot leave: a scheduled run still
// moves the Fable store off an account at its limit.
func TestScheduledRunGoesOnWhereADisabledLoginCannotLeave(t *testing.T) {
	for name, inUse := range map[string]bool{"in use": true, "idle, an error": false} {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", live: "2", logins: []string{"2", "3"},
				usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 100}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
			if inUse {
				runningSession(t, sw, "opus")
			}
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), clearedLogin)
			setRecord(t, sw, "1", "disabled", true)
			_, out, _ := runCLI(t, []string{"auto", "--once", "--json"}, false, false)
			if failed := strings.Contains(out, "ownership cannot be verified"); failed == inUse || !strings.Contains(storeLive(t, sw), "at-f3") {
				t.Errorf("run %s; the Fable store holds %s", out, storeLive(t, sw))
			}
		})
	}
}

// The old login of a disabled account is dead and its renewal is stored only:
// scheduled runs and disable go on without an error.
func TestDeadLoginOfADisabledAccountRenewedInUse(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", usage: map[string][3]float64{"1": {10, 20, 30}, "2": {100, 100, 100}, "3": {100, 100, 100}, "4": {100, 100, 100}}}).build(t)
	runningSession(t, sw, "opus")
	old, renewed := signedInCreds("old", 2), signedInCreds("new", 28)
	if err := sw.WriteAccountCredentials("1", fableEmail("1"), old); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), old)
	if code, _, msg := runHuman(t, "disable", "1"); code != 0 {
		t.Fatal(msg)
	}
	if err := sw.WriteAccountCredentials("1", fableEmail("1"), renewed); err != nil {
		t.Fatal(err)
	}
	writeTickUsage(t, sw, map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}, "3": {10, 20, 30}, "4": {10, 20, 30}})
	if _, out, _ := runCLI(t, []string{"auto", "--once", "--json"}, false, false); strings.Contains(out, "cannot be verified") {
		t.Errorf("scheduled run %s", out)
	}
	if code, out, msg := runHuman(t, "disable", "1"); code != 0 {
		t.Errorf("disable 1 again: %d %q %q", code, out, msg)
	}
	if got, _ := sw.ReadAccountCredentials("1", fableEmail("1")); got != renewed {
		t.Errorf("stored login %s, want the renewed one", got)
	}
}

// The record of a recovered login's readers holds the store while one of them
// runs, and after they ended while a session uses the store.
func TestDisableLeavesTheFableStoreToARecoveredSession(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for name, pid := range map[string]int{"the reader runs": os.Getpid(), "the reader ended, a session runs": 1<<31 - 2} {
			t.Run(name, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				writeFile(t, filepath.Join(paths.FableScopeDir(sw.BackupDir()), "recovered-readers.json"),
					`{"identity":"`+store.AccountIdentityDigest(fableEmail("1"), "")+`","pids":[`+strconv.Itoa(pid)+`]}`)
				if pid != os.Getpid() {
					runningSession(t, sw, "fable")
				}
				code, out, msg := runHuman(t, "disable", "1")
				if code != 0 || !strings.Contains(storeLive(t, sw), "at-f1") || !strings.Contains(defaultLive(t, sw), "at-d2") {
					t.Fatalf("recovered session's store: exit %d: %s %s", code, out, msg)
				}
				if line := "  Account-1 is still in use by the Fable store: a recovered session holds it."; !strings.Contains(out, line) {
					t.Errorf("disable printed %q, want %q in it", out, line)
				}
				if want := "Account 1 is disabled and still in use by the Fable store: a recovered session holds it"; !logHas(t, sw, want) {
					t.Errorf("log %q lacks %q", logLines(t, sw), want)
				}
			})
		}
	})
}

// The default login moves under its sessions only to an account that may run
// each of their models and has room for it.
func TestDisableMovesTheDefaultLoginWhereItsSessionsCanRun(t *testing.T) {
	allocate := func(num string, models ...string) func(*testing.T, *core.Switcher) {
		return func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, num, store.ModelsKey, models) }
	}
	plan := func(num, name string) func(*testing.T, *core.Switcher) {
		return func(t *testing.T, sw *core.Switcher) {
			setRecord(t, sw, num, "plan", name)
			setRecord(t, sw, num, store.FableMarkKey, false)
		}
	}
	force := func(num, model string, runs bool) func(*testing.T, *core.Switcher) {
		return func(t *testing.T, sw *core.Switcher) {
			if err := sw.SetForced(num, model, runs); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		models     []string
		fableStore string
		setup      []func(*testing.T, *core.Switcher)
		fable3     float64
		stays      string
	}{
		"Fable, the first allocated to Opus":        {models: []string{"fable"}, fableStore: "3", setup: []func(*testing.T, *core.Switcher){allocate("2", "opus")}},
		"Fable without a Fable store":               {models: []string{"fable"}, setup: []func(*testing.T, *core.Switcher){allocate("2", "opus")}},
		"Fable, the first at its Fable limit":       {models: []string{"fable"}, fableStore: "3", setup: []func(*testing.T, *core.Switcher){spentFable}},
		"Fable, the first does not run it":          {models: []string{"fable"}, fableStore: "3", setup: []func(*testing.T, *core.Switcher){plan("2", "pro")}},
		"Fable, no other has Fable room":            {models: []string{"fable"}, fableStore: "3", setup: []func(*testing.T, *core.Switcher){allocate("2", "opus")}, fable3: 100, stays: "no account that may run Fable has room"},
		"Fable and Opus, the first for Fable alone": {models: []string{"opus", "fable"}, fableStore: "3", setup: []func(*testing.T, *core.Switcher){allocate("2", "fable")}},
		"Mythos, the first does not run it":         {models: []string{"mythos"}, setup: []func(*testing.T, *core.Switcher){force("2", "mythos", false), force("3", "mythos", true)}},
		"Mythos, none runs it":                      {models: []string{"mythos"}, setup: []func(*testing.T, *core.Switcher){force("2", "mythos", false), force("3", "mythos", false)}, stays: "no account that may run Mythos has room"},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", live: tc.fableStore, logins: []string{"3"}, off: true,
				usage: map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, max(30, tc.fable3)}}}).build(t)
			setRecord(t, sw, "4", "kind", "api_key")
			for _, setup := range tc.setup {
				setup(t, sw)
			}
			for i, model := range tc.models {
				pid := strconv.Itoa([]int{os.Getpid(), os.Getppid()}[i])
				writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", pid+".json"), `{"sessionId":"`+model+`","pid":`+pid+`}`)
				if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), model, model, "", sw.Clk.Now()); err != nil {
					t.Fatal(err)
				}
			}
			code, out, msg := runHuman(t, "disable", "1")
			want, line := "at-d3", "  The default login is now Account-3."
			if tc.stays != "" {
				want, line = "at-d1", "  Account-1 is still in use by the default login: "+tc.stays+"."
			}
			if code != 0 || !strings.Contains(defaultLive(t, sw), want) || !strings.Contains(out, line) {
				t.Fatalf("exit %d, %q %s; the default login is %s, want %s and %q", code, out, msg, defaultLive(t, sw), want, line)
			}
		})
	}
}

func spentFable(t *testing.T, sw *core.Switcher) {
	writeTickUsage(t, sw, map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 100}, "3": {10, 20, 30}})
}

// A parked store moves too, whether a session still uses it or none, and is no
// longer parked.
func TestDisableMovesAParkedFableStore(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for name, inUse := range map[string]bool{"in use": true, "idle": false} {
			t.Run(name, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				if inUse {
					runningSession(t, sw, "fable")
				}
				parkFable(t, sw, true)
				if err := sw.SetAccountDisabled("1", true); err != nil {
					t.Fatal(err)
				}
				parked, err := store.FableAllocationParked(sw.BackupDir())
				if err != nil || parked || !strings.Contains(storeLive(t, sw), "at-f3") {
					t.Fatalf("parked=%v err=%v, Fable store %s", parked, err, storeLive(t, sw))
				}
			})
		}
	})
}

// A session that refreshed the login leaves it unlike every saved one; the
// profile endpoint names its owner before the locks.
func TestDisableMovesALoginItsSessionRefreshed(t *testing.T) {
	sw := withdrawalFixture(t)
	runningSession(t, sw, "opus")
	rotated := dryCreds("at-d1-rotated", "rt-d1-rotated")
	writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), rotated)
	sw.Store.OAuth.(*oauth.FakeClient).ProfileFn = func(context.Context, string) *oauth.Identity {
		return &oauth.Identity{Email: fableEmail("1"), UUID: "u-1"}
	}
	if err := sw.SetAccountDisabled("1", true); err != nil || !strings.Contains(defaultLive(t, sw), "at-d2") {
		t.Fatalf("refreshed login did not move: %v", err)
	}
	if saved, err := sw.ReadAccountCredentials("1", fableEmail("1")); err != nil || !strings.Contains(saved, "rt-d1-rotated") {
		t.Fatalf("the refreshed login was not saved: %v", err)
	}
}

func TestDisableSaysThatAnIdleLoginWasEmptied(t *testing.T) {
	sw := withdrawalFixture(t)
	setRecord(t, sw, "2", "disabled", true)
	setRecord(t, sw, "3", "disabled", true)
	code, out, msg := runHuman(t, "disable", "1")
	for _, line := range []string{"  No eligible default login is available. Account-1 is saved.", "  No eligible Fable login is available. Account-1 is saved."} {
		if code != 0 || !strings.Contains(out, line+"\n") {
			t.Errorf("disable: exit %d, %q %q, want %q in it", code, out, msg, line)
		}
	}
	if _, out, _ := runHuman(t, "disable", "1"); strings.Contains(out, "login") {
		t.Errorf("nothing is on the account, yet disable says %q", out)
	}
}

func TestDisableWithdrawsIdleStoresWithAutomaticSwitchingOff(t *testing.T) {
	sw := withdrawalFixture(t)
	if err := sw.SetAccountDisabled("1", true); err != nil {
		t.Fatal(err)
	}
	if !sw.IsAccountDisabled("1") || !strings.Contains(defaultLive(t, sw), "at-d2") || !strings.Contains(storeLive(t, sw), "at-f3") {
		t.Fatal("idle default and secondary stores did not move to compatible enabled logins")
	}
	if cfg, _, _ := sw.GetCurrentAccount(); cfg != fableEmail("2") {
		t.Fatalf("default config account %q", cfg)
	}
}

func TestDisableParksUnavailableStoresAndPreservesTheirGrants(t *testing.T) {
	sw := withdrawalFixture(t)
	setRecord(t, sw, "2", "disabled", true)
	setRecord(t, sw, "3", "disabled", true)
	f := sw.Store.ForFable()
	if err := sw.SetAccountDisabled("1", true); err != nil {
		t.Fatal(err)
	}
	data, err := sw.ReadSequence()
	if err != nil || data.ActiveAccountNumber != nil || sw.HasLiveLogin() || f.HasLiveLogin() {
		t.Fatalf("unavailable selection: recorded=%v default=%v secondary=%v error=%v", data.ActiveAccountNumber, sw.HasLiveLogin(), f.HasLiveLogin(), err)
	}
	for _, c := range []struct {
		s     *store.Store
		token string
	}{{sw.Store, "at-d1"}, {f, "at-f1"}} {
		backup, err := c.s.ReadAccountCredentials("1", fableEmail("1"))
		if err != nil || !strings.Contains(backup, c.token) {
			t.Fatal("disabled account's saved grant was lost")
		}
	}
	if err := sw.SetAccountDisabled("1", true); err != nil {
		t.Fatalf("repeat withdrawal: %v", err)
	}
	if err := sw.SetAccountDisabled("1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := sw.SwitchTo("1", true); err != nil || !strings.Contains(defaultLive(t, sw), "at-d1") {
		t.Fatalf("saved login could not be selected after re-enable: %v", err)
	}
}

func TestDisableMovesLoginsUnderSessionsUnlessTheRegistryIsUnreadable(t *testing.T) {
	for _, tc := range []string{"unknown live session", "default live session", "unreadable registry"} {
		t.Run(tc, func(t *testing.T) {
			sw := withdrawalFixture(t)
			pid := strconv.Itoa(os.Getpid())
			registration := filepath.Join(sw.DefaultProfileDir(), "sessions", pid+".json")
			unreadable := tc == "unreadable registry"
			switch tc {
			case "unreadable registry":
				writeFile(t, registration, "{")
			case "unknown live session":
				writeFile(t, registration, `{"sessionId":"active","pid":`+pid+`}`)
			default:
				runningSession(t, sw, "opus")
			}
			wantDefault, wantFable := "at-d2", "at-f3"
			if unreadable {
				wantDefault, wantFable = "at-d1", "at-f1"
			}
			err := sw.SetAccountDisabled("1", true)
			if (err != nil) != unreadable || !sw.IsAccountDisabled("1") || !strings.Contains(defaultLive(t, sw), wantDefault) || !strings.Contains(storeLive(t, sw), wantFable) {
				t.Fatalf("disabled flag, default login or Fable store: %v", err)
			}
			for _, login := range []string{"default login", "Fable store"} {
				if logged := logStarts(t, sw, "Account 1 is disabled and still in use by the "+login+": "); logged != unreadable {
					t.Errorf("logged that the %s stays: %v, want %v in %q", login, logged, unreadable, logLines(t, sw))
				}
			}
			if err := os.Remove(registration); err != nil {
				t.Fatal(err)
			}
			if err := sw.SetAccountDisabled("1", true); err != nil || !strings.Contains(defaultLive(t, sw), "at-d2") || !strings.Contains(storeLive(t, sw), "at-f3") {
				t.Fatalf("retry on an already-disabled account did not withdraw the idle selection: %v", err)
			}
		})
	}
}

// A login that stayed under its sessions moves in a scheduled run with
// auto-switch on: once an account has known room, or, by the placement
// ranking, once nothing uses it.
func TestScheduledWithdrawalAfterLastClientExits(t *testing.T) {
	for _, tc := range []string{"an account has room", "the last client exits"} {
		t.Run(tc, func(t *testing.T) {
			sw := withdrawalFixture(t)
			writeTickUsage(t, sw, nil)
			registration := runningSession(t, sw, "fable")
			if err := sw.SetAccountDisabled("1", true); err != nil {
				t.Fatal(err)
			}
			tick := func(extra ...string) string {
				t.Helper()
				_, out, _ := runCLI(t, append([]string{"auto", "--once", "--json"}, extra...), false, false)
				return out
			}
			stays := func(what string) {
				t.Helper()
				if !strings.Contains(defaultLive(t, sw), "at-d1") || !strings.Contains(storeLive(t, sw), "at-f1") {
					t.Fatalf("%s changed a deferred selection", what)
				}
			}
			autoSwitch := func(on string) {
				t.Helper()
				if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", on); err != nil {
					t.Fatal(err)
				}
			}
			said := func() int {
				return len(slices.DeleteFunc(logLines(t, sw), func(line string) bool { return !strings.Contains(line, "still in use") }))
			}
			before := said()
			if before != 2 {
				t.Fatalf("disable logged %d logins that stayed, want 2", before)
			}
			autoSwitch("true")
			if out := tick(); strings.Contains(out, "withdrawn") || strings.Contains(out, "disabled-account") {
				t.Errorf("a tick without room reported a withdrawal: %s", out)
			}
			stays("a tick without room")
			if said() != before {
				t.Error("a scheduled run logged a login that stays")
			}
			autoSwitch("false")
			if tc == "an account has room" {
				writeTickUsage(t, sw, map[string][3]float64{"2": {10, 20, 30}, "3": {10, 20, 30}})
			} else if err := os.Remove(registration); err != nil {
				t.Fatal(err)
			}
			tick()
			stays("an off tick")
			autoSwitch("true")
			tick("--dry-run")
			stays("a dry run")
			out := tick()
			if !strings.Contains(out, "disabled-account") || !strings.Contains(defaultLive(t, sw), "at-d2") || !strings.Contains(storeLive(t, sw), "at-f3") {
				t.Fatalf("scheduled tick did not complete the disable: %s", out)
			}
		})
	}
}

func TestDisableParksOwnedEndpointAndKeepsSavedKey(t *testing.T) {
	fakeSwitcher(t)
	const address, key = "https://gateway.example.test/anthropic", "sk-gw-synthetic-fixture"
	if code, _, msg := runHuman(t, "add-token", key, "--base-url", address, "--email", "gw@example.test"); code != 0 {
		t.Fatal(msg)
	}
	if code, _, msg := runHuman(t, "switch", "1", "--yes"); code != 0 {
		t.Fatal(msg)
	}
	settingsPath := filepath.Join(paths.GetClaudeConfigHome(), "settings.json")
	if ccsettings.Live(settingsPath).BaseURL != address {
		t.Fatal("native fixture endpoint was not installed")
	}
	if code, _, msg := runHuman(t, "disable", "1"); code != 0 {
		t.Fatal(msg)
	}
	if got := ccsettings.Live(settingsPath); got.BaseURL != "" || got.Token != "" {
		t.Fatal("disabled endpoint remained installed")
	}
	sw, err := newSwitcher(store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := sw.ReadAccountCredentials("1", "gw@example.test")
	if err != nil || backup != key || sw.HasLiveLogin() {
		t.Fatalf("parked endpoint grant or active selection incorrect: %v", err)
	}
}

func TestDisableLeavesUnverifiedOAuthOwnershipAlone(t *testing.T) {
	sw := withdrawalFixture(t)
	unknown := dryCreds("unrelated-native-login", "unrelated-native-refresh")
	writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), unknown)
	before, err := sw.ReadAccountCredentials("1", fableEmail("1"))
	if err != nil {
		t.Fatal(err)
	}
	err = sw.SetAccountDisabled("1", true)
	if err == nil || !strings.Contains(err.Error(), "ownership cannot be verified") || !sw.IsAccountDisabled("1") || defaultLive(t, sw) != unknown {
		t.Fatalf("unverified live owner did not stop default withdrawal: %v", err)
	}
	if want := "Account 1 is disabled and still in use by the default login: Account-1 is disabled, but its live credential ownership cannot be verified"; !logHas(t, sw, want) {
		t.Errorf("log %q lacks %q", logLines(t, sw), want)
	}
	after, err := sw.ReadAccountCredentials("1", fableEmail("1"))
	if err != nil || before != after {
		t.Fatalf("the disabled account's backup was overwritten: %v", err)
	}
}

type failAfterWithdrawalClear struct{ credstore.Store }

func (s failAfterWithdrawalClear) ClearActive() error {
	if err := s.Store.ClearActive(); err != nil {
		return err
	}
	return errors.New("injected failure after credential clear")
}

func TestDisableParkingRollsBackPartialClearAndCanRetry(t *testing.T) {
	sw := withdrawalFixture(t)
	setRecord(t, sw, "2", "disabled", true)
	setRecord(t, sw, "3", "disabled", true)
	orig := sw.Creds
	before := defaultLive(t, sw)
	sw.Creds = failAfterWithdrawalClear{orig}
	err := sw.SetAccountDisabled("1", true)
	if err == nil || !strings.Contains(err.Error(), "injected failure") || !sw.IsAccountDisabled("1") ||
		defaultLive(t, sw) != before || !sw.HasLiveLogin() {
		t.Fatalf("partial default withdrawal was not rolled back: %v", err)
	}
	sw.Creds = orig
	if err := sw.SetAccountDisabled("1", true); err != nil || sw.HasLiveLogin() {
		t.Fatalf("retry did not complete pending default withdrawal: %v", err)
	}
}

func TestDisableRechecksSourceAfterWaitingForStateLock(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", off: true}).build(t)
	lock := filelock.New(filepath.Join(sw.BackupDir(), ".autoswitch_state.lock"), time.Second)
	if ok, err := lock.Acquire(0); err != nil || !ok {
		t.Fatalf("acquire fixture lock: %v", err)
	}
	defer lock.Release()
	done := make(chan error, 1)
	go func() { done <- sw.SetAccountDisabled("1", true) }()
	deadline := time.Now().Add(5 * time.Second)
	for !sw.IsAccountDisabled("1") {
		if time.Now().After(deadline) {
			t.Fatal("disable did not release the roster lock before waiting for the state lock")
		}
		time.Sleep(time.Millisecond)
	}
	if err := sw.SetAccountDisabled("1", false); err != nil {
		t.Fatal(err)
	}
	lock.Release()
	if err := <-done; err != nil || sw.IsAccountDisabled("1") || !strings.Contains(defaultLive(t, sw), "at-d1") {
		t.Fatalf("superseded disable changed the re-enabled login: %v", err)
	}
}

// A wiped default login of an account being disabled never reaches the park:
// the withdraw refuses a login only the config or the last install attributes
// first, and the stored login stays.
func TestDisablingAnAccountWithAWipedDefaultLoginKeepsItsStoredLogin(t *testing.T) {
	const wiped = `{"claudeAiOauth":{"accessToken":"","refreshToken":"","expiresAt":4102444800000}}`
	for _, others := range []bool{true, false} {
		sw := withdrawalFixture(t)
		if !others {
			setRecord(t, sw, "2", "disabled", true)
			setRecord(t, sw, "3", "disabled", true)
		}
		writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wiped)
		before, _ := sw.ReadAccountCredentials("1", fableEmail("1"))
		err := sw.SetAccountDisabled("1", true)
		if after, _ := sw.ReadAccountCredentials("1", fableEmail("1")); err == nil || after != before {
			t.Errorf("others enabled %v: SetAccountDisabled = %v, stored login unchanged %v; want a refusal and no change", others, err, after == before)
		}
	}
}
