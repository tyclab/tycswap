//go:build linux

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// endingAt is creds with a sign-in that ends at ends.
func endingAt(creds string, ends time.Time) string {
	return strings.Replace(creds, `"expiresAt":`, fmt.Sprintf(`"refreshTokenExpiresAt":%d,"expiresAt":`, ends.UnixMilli()), 1)
}

// endStored gives num's saved login of lineage a sign-in that ends at ends.
func endStored(t *testing.T, sw *core.Switcher, num, lineage string, ends time.Time) {
	t.Helper()
	if lineage == reporting.LineageMythos {
		path := filepath.Join(ownOf(sw, num), ".credentials.json")
		writeFile(t, path, endingAt(readOrAbsent(t, path), ends))
		return
	}
	scope := sw.Store
	if lineage == reporting.LineageFable {
		scope = scope.ForFable()
	}
	if err := scope.WriteAccountCredentials(num, fableEmail(num), endingAt(readStored(t, scope, num), ends)); err != nil {
		t.Fatal(err)
	}
}

// endedLogin gives num a default login whose sign-in ended an hour ago.
func endedLogin(t *testing.T, sw *core.Switcher, num string) {
	t.Helper()
	endStored(t, sw, num, reporting.LineageDefault, sw.Clk.Now().Add(-time.Hour))
}

// endInUse ends num's login of lineage where a store or the Mythos choice is
// on it: the saved login and the login file in use.
func endInUse(t *testing.T, sw *core.Switcher, num, lineage string) {
	t.Helper()
	ended := sw.Clk.Now().Add(-time.Hour)
	endStored(t, sw, num, lineage, ended)
	switch lineage {
	case reporting.LineageDefault:
		writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), endingAt(defaultLive(t, sw), ended))
	case reporting.LineageFable:
		writeFile(t, filepath.Join(paths.FableStoreDir(sw.BackupDir()), ".credentials.json"), endingAt(storeLive(t, sw), ended))
	}
}

func selectMythos(t *testing.T, sw *core.Switcher, num string) {
	t.Helper()
	if err := store.SelectMythosLogin(sw.BackupDir(), ownOf(sw, num)); err != nil {
		t.Fatal(err)
	}
}

// inUseFixture: accounts with room, Account-1's default and Fable login in use,
// a Fable login of 2 and 3 and a Mythos login of 2 and 3.
func inUseFixture(t *testing.T, off bool) *core.Switcher {
	t.Helper()
	sw, _ := (fableTickFixture{def: "1", live: "1", off: off, logins: []string{"1", "2", "3"},
		usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	addMythosTestLogins(t, sw)
	return sw
}

// A switch by hand asks when the saved login ends, by the store's clock.
func TestAHandSwitchTakesNoEndedLogin(t *testing.T) {
	kinds := map[string]struct {
		argv  [][]string
		inUse func(t *testing.T, sw *core.Switcher) bool
	}{
		reporting.LineageDefault: {[][]string{{"switch", "3"}, {"switch", "3", "--force"}, {"switch", "3", "--json"}, {"switch", "3", "--force", "--json"}},
			func(_ *testing.T, sw *core.Switcher) bool { return liveSlot(sw) == "3" }},
		reporting.LineageFable: {[][]string{{"switch", "--store", "fable", "3"}, {"switch", "--store", "fable", "--if-idle", "3"}},
			func(t *testing.T, sw *core.Switcher) bool { return strings.Contains(storeLive(t, sw), "at-f3") }},
		reporting.LineageMythos: {[][]string{{"switch", "--store", "mythos", "3"}, {"switch", "--store", "mythos", "3", "--json"}},
			func(t *testing.T, sw *core.Switcher) bool {
				return selectedMythos(t, sw.BackupDir()) == digestOf(ownOf(sw, "3"))
			}},
	}
	build := func(t *testing.T, off bool) *core.Switcher {
		sw := inUseFixture(t, off)
		selectMythos(t, sw, "2")
		return sw
	}
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for lineage, kind := range kinds {
			for name, tc := range map[string]struct {
				in    time.Duration
				ended bool
			}{"in the past": {-time.Millisecond, true}, "now": {0, true}, "later": {time.Millisecond, false}} {
				for _, argv := range kind.argv {
					t.Run(fmt.Sprintf("%s login, its sign-in ends %s, %v", lineage, name, argv), func(t *testing.T) {
						sw := build(t, off)
						endStored(t, sw, "3", lineage, sw.Clk.Now().Add(tc.in))
						if tc.ended {
							refused(t, sw, "login has ended; nothing switched. Sign it in again: tycswap login 3 --lineage "+lineage, argv...)
							return
						}
						if code, out, msg := runHuman(t, argv...); code != 0 || !kind.inUse(t, sw) {
							t.Errorf("exit %d %s %s", code, out, msg)
						}
					})
				}
			}
		}
		t.Run("the dashboard", func(t *testing.T) {
			sw := build(t, off)
			for _, lineage := range []string{reporting.LineageDefault, reporting.LineageFable, reporting.LineageMythos} {
				endStored(t, sw, "3", lineage, sw.Clk.Now())
			}
			for query, lineage := range map[string]string{"": "default", "?force=1": "default", "?store=fable": "fable", "?store=mythos": "mythos"} {
				if status, body := serveFableDashboard(t, sw).call(http.MethodPost, "/api/switch/claude:3"+query); status < 400 || !strings.Contains(string(body), "tycswap login 3 --lineage "+lineage) {
					t.Errorf("%q: %d %s", query, status, body)
				}
			}
			for lineage, kind := range kinds {
				if kind.inUse(t, sw) {
					t.Errorf("the %s login of account 3 is in use", lineage)
				}
			}
		})
	})
}

// A login that was rejected and has ended as well is refused as rejected.
func TestARejectedLoginThatHasEndedIsCalledRejected(t *testing.T) {
	for lineage, argvs := range map[string][][]string{
		reporting.LineageDefault: {{"switch", "3"}, {"switch", "3", "--force"}},
		reporting.LineageFable:   {{"switch", "--store", "fable", "3"}, {"switch", "--store", "fable", "--if-idle", "3"}},
	} {
		sw := inUseFixture(t, true)
		endStored(t, sw, "3", lineage, sw.Clk.Now())
		scope := sw.Store
		if lineage == reporting.LineageFable {
			scope = scope.ForFable()
		}
		enterLogin(t, scope, "3", "invalid_grant")
		for _, argv := range argvs {
			refused(t, sw, "login was rejected; nothing switched. Sign it in again: tycswap login 3 --lineage "+lineage, argv...)
		}
	}
}

// With auto-switch off every Mythos session follows the login chosen by hand,
// also once it has ended.
func TestAMythosLoginChosenByHandCountsOnceItHasEnded(t *testing.T) {
	for _, ended := range []bool{false, true} {
		t.Run(fmt.Sprintf("ended %v", ended), func(t *testing.T) {
			sw, from, to := mythosTickFixture(t, 20, 30, true)
			if code, out, msg := runHuman(t, "switch", "--store", "mythos", "3"); code != 0 {
				t.Fatalf("exit %d %s %s", code, out, msg)
			}
			if ended {
				endStored(t, sw, "3", reporting.LineageMythos, sw.Clk.Now())
			}
			next, err := mythosTickPlacement(sw.Store, from, "", settings.Load(sw.BackupDir()), false)
			if err != nil || next.dir != to {
				t.Errorf("the session is to move to %+v, %v", next, err)
			}
		})
	}
}

// The date of the saved login counts, not that of the login file in use.
func TestAForcedSwitchInstallsASavedLoginThatEndsLater(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		sw := withdrawalFixtureAuto(t, off)
		endInUse(t, sw, "1", reporting.LineageDefault)
		saved := signedInCreds("d1", 28)
		if err := sw.WriteAccountCredentials("1", fableEmail("1"), saved); err != nil {
			t.Fatal(err)
		}
		if code, out, msg := runHuman(t, "switch", "1", "--force"); code != 0 || defaultLive(t, sw) != saved {
			t.Errorf("exit %d %s %s; in use: %s", code, out, msg, defaultLive(t, sw))
		}
	})
}

// "Already on" names the end of a login in use and not the forced switch it
// refuses.
func TestAlreadyOnAnEndedLogin(t *testing.T) {
	sw := inUseFixture(t, true)
	endInUse(t, sw, "1", reporting.LineageDefault)
	const line = "Its default login has ended. Sign it in again: tycswap login 1 --lineage default"
	for _, argv := range [][]string{{"switch", "1"}, {"switch", "1", "--json"}} {
		if code, out, msg := runHuman(t, argv...); code != 0 || !strings.Contains(out, line) || strings.Contains(out, "--force") {
			t.Errorf("%v: %d %q %q", argv, code, out, msg)
		}
	}
	writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
	refused(t, sw, "tycswap login 1 --lineage default", "switch", "1", "--force")
	selectMythos(t, sw, "3")
	endStored(t, sw, "3", reporting.LineageMythos, sw.Clk.Now())
	if code, out, msg := runHuman(t, "switch", "--store", "mythos", "3", "--json"); code != 0 || !strings.Contains(out, "already-active") {
		t.Errorf("the Mythos login in use: %d %q %q", code, out, msg)
	}
	endInUse(t, sw, "1", reporting.LineageFable)
	if code, out, msg := runHuman(t, "switch", "--store", "fable", "1"); code != 0 {
		t.Errorf("the Fable login in use: %d %q %q", code, out, msg)
	}
}

func TestASignInRenewsTheEndedLoginInUse(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for _, lineage := range []string{reporting.LineageDefault, reporting.LineageFable} {
			t.Run(lineage, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				endInUse(t, sw, "1", lineage)
				signInFor(t, "1", lineage, "new", 29)
				scope := sw.Store
				if lineage == reporting.LineageFable {
					scope = scope.ForFable()
				}
				if live := liveOf(t, sw, lineage); !strings.Contains(live, "access-new") || !strings.Contains(readStored(t, scope, "1"), "access-new") {
					t.Errorf("in use: %s, stored: %s", live, readStored(t, scope, "1"))
				}
			})
		}
	})
}

// With every candidate ended a run keeps the login in use and says that it has
// no target.
func TestARunWithOnlyEndedCandidatesHasNoTarget(t *testing.T) {
	spent := map[string][3]float64{"1": {100, 100, 100}, "2": {1, 2, 3}, "3": {1, 2, 3}, "4": {1, 2, 3}}
	for lineage, reason := range map[string]string{reporting.LineageDefault: "no-candidates", reporting.LineageFable: "no-candidates", reporting.LineageMythos: "mythos-session"} {
		t.Run(lineage, func(t *testing.T) {
			fx := fableTickFixture{def: "1", usage: spent}
			if lineage == reporting.LineageFable {
				fx = fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"}, usage: map[string][3]float64{"1": {10, 20, 100}, "2": {1, 2, 3}, "3": {1, 2, 3}, "4": {1, 2, 3}}}
			}
			if lineage == reporting.LineageMythos {
				fx = fableTickFixture{def: "1", usage: map[string][3]float64{"1": {1, 2, 3}, "2": {5, 15, 100}, "3": {1, 2, 3}, "4": {1, 2, 3}}}
			}
			sw, _ := fx.build(t)
			inUse := func() string { return liveOf(t, sw, lineage) }
			ended := []string{"2", "3"}
			switch lineage {
			case reporting.LineageDefault:
				ended = append(ended, "4")
			case reporting.LineageMythos:
				from, _ := addMythosTestLogins(t, sw)
				selectMythos(t, sw, "2")
				link := bindTickSession(t, sw, tickSessionA, "mythos", from)
				ended = []string{"3"}
				inUse = func() string {
					target, _ := os.Readlink(link)
					return target + " " + selectedMythos(t, sw.BackupDir())
				}
			}
			for _, num := range ended {
				endStored(t, sw, num, lineage, sw.Clk.Now())
			}
			before := inUse()
			out := autoOnce(t, 3)
			if !strings.Contains(out, `"reason":"`+reason+`"`) || strings.Contains(out, `"event":"error"`) {
				t.Errorf("the run says %s", out)
			}
			if got := inUse(); got != before {
				t.Errorf("in use: %s, before %s", got, before)
			}
		})
	}
}

// A rejected Fable login is left in any case: with only ended ones beside it
// the Fable store is emptied, and its sessions go to the default login.
func TestARejectedFableLoginBesideEndedOnesEmptiesTheStore(t *testing.T) {
	for _, ended := range []bool{false, true} {
		t.Run(fmt.Sprintf("ended %v", ended), func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"}, usage: hookUsage}).build(t)
			link := bindFableSession(t, sw, tickSessionA, fableStoreDir())
			enterLogin(t, sw.Store.ForFable(), "1", "invalid_grant")
			if ended {
				endStored(t, sw, "2", reporting.LineageFable, sw.Clk.Now())
				endStored(t, sw, "3", reporting.LineageFable, sw.Clk.Now())
			}
			_, out, msg := runCodex(t, "", "auto", "--once", "--json")
			live, err := sw.Store.ForFable().Creds.ReadActive()
			if err != nil || ended != (live == "") || !ended && !strings.Contains(live, "at-f3") {
				t.Errorf("the Fable store holds %q, %v: %s %s", live, err, out, msg)
			}
			if strings.Contains(out, "the Fable store is empty") != ended {
				t.Errorf("the run says %s", out)
			}
			want := fableStoreDir()
			if ended {
				runCodex(t, "", "auto", "--once", "--json")
				want = sw.DefaultProfileDir()
			}
			requireLinkTarget(t, link, want)
		})
	}
}

// Every account is full and 2 resets first: each run names the reset of the
// first account whose login for its own store works.
func TestAFullRunNamesNoResetOfALoginItPassesOver(t *testing.T) {
	const two, three = "2026-11-18T05:00:00Z", "2026-11-18T08:00:00Z"
	for name, tc := range map[string]struct {
		hurt       func(*testing.T, *core.Switcher)
		def, fable string
	}{
		"nothing wrong":       {func(*testing.T, *core.Switcher) {}, two, two},
		"default login ended": {func(t *testing.T, sw *core.Switcher) { endedLogin(t, sw, "2") }, three, two},
		"Fable login ended": {func(t *testing.T, sw *core.Switcher) {
			endStored(t, sw, "2", reporting.LineageFable, sw.Clk.Now())
		}, two, three},
		"Fable login rejected": {func(t *testing.T, sw *core.Switcher) {
			enterLogin(t, sw.Store.ForFable(), "2", "invalid_grant")
		}, two, three},
		"default login rejected, seen by a usage read alone": {func(t *testing.T, sw *core.Switcher) { strikeLogin(t, sw, "2") }, three, two},
	} {
		t.Run(name, func(t *testing.T) {
			full := [3]float64{100, 100, 100}
			sw, _ := (fableTickFixture{def: "1", live: "1", logins: []string{"1", "2", "3", "4"},
				usage: map[string][3]float64{"1": full, "2": full, "3": full, "4": full}}).build(t)
			setResets(t, sw, map[string]time.Duration{"1": 9 * time.Hour, "2": 2 * time.Hour, "3": 5 * time.Hour, "4": 7 * time.Hour})
			tc.hurt(t, sw)
			_, out, msg := runCodex(t, "", "auto", "--once", "--json")
			def, fable, _ := splitByStore(t, out)
			for store, run := range map[string]struct {
				events []map[string]any
				want   string
			}{"default": {def, tc.def}, "Fable": {fable, tc.fable}} {
				var got []any
				for _, event := range run.events {
					if event["event"] == "all-exhausted" {
						got = append(got, event["earliestResetAt"])
					}
				}
				if len(got) != 1 || got[0] != run.want {
					t.Errorf("the %s run names %v, want %s: %s %s", store, got, run.want, out, msg)
				}
			}
		})
	}
}

// setResets has every window of an account reset that long from now.
func setResets(t *testing.T, sw *core.Switcher, resets map[string]time.Duration) {
	t.Helper()
	path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	var file struct {
		SchemaVersion int                       `json:"schemaVersion"`
		Accounts      map[string]map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &file); err != nil {
		t.Fatal(err)
	}
	for num, in := range resets {
		at, good := sw.Clk.Now().Add(in).UTC().Format(time.RFC3339), file.Accounts[num]["lastGood"].(map[string]any)
		for _, window := range []any{good["five_hour"], good["seven_day"], good["scoped"].([]any)[0]} {
			window.(map[string]any)["resets_at"] = at
		}
	}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(raw))
}

// An account passed over for its ended default login keeps its usage reads:
// its Fable and Mythos logins are chosen by them.
func TestARunReadsTheUsageOfAnEndedDefaultLogin(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", usage: map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	server := serveUsage(sw, nil)
	endedLogin(t, sw, "2")
	ageUsage(t, sw, "2")
	autoOnce(t, 2)
	if server.asked("at-d2") != 1 {
		t.Errorf("asked with %v", server.tokens)
	}
}

// Account 3 is the first choice of a Mythos login until its own has ended.
func TestNoChoiceTakesAnEndedMythosLogin(t *testing.T) {
	for _, ended := range []bool{false, true} {
		want := "3"
		if ended {
			want = "4"
		}
		build := func(t *testing.T, off bool, spent float64) *core.Switcher {
			sw, _, _ := mythosTickFixture(t, spent, 2, off)
			writeFile(t, filepath.Join(ownOf(sw, "4"), ".credentials.json"), dryCreds("mythos-4", "refresh-4"))
			writeTickUsage(t, sw, map[string][3]float64{"1": {5, 15, 25}, "2": {5, 15, spent}, "3": {1, 1, 2}, "4": {5, 15, 30}})
			selectMythos(t, sw, "2")
			if ended {
				endStored(t, sw, "3", reporting.LineageMythos, sw.Clk.Now())
			}
			return sw
		}
		t.Run(fmt.Sprintf("ended %v", ended), func(t *testing.T) {
			t.Run("auto-switch run", func(t *testing.T) {
				sw := build(t, false, 100)
				link := bindTickSession(t, sw, tickSessionA, "mythos", ownOf(sw, "2"))
				autoOnce(t, 0)
				requireLinkTarget(t, link, ownOf(sw, want))
				if got := selectedMythos(t, sw.BackupDir()); got != digestOf(ownOf(sw, want)) {
					t.Errorf("the Mythos login in use is %s, want account %s's", got, want)
				}
			})
			t.Run("withdrawal", func(t *testing.T) {
				forEachAutoSwitch(t, func(t *testing.T, off bool) {
					sw := build(t, off, 20)
					link := bindTickSession(t, sw, tickSessionA, "mythos", ownOf(sw, "2"))
					if code, out, msg := runHuman(t, "disable", "2"); code != 0 {
						t.Fatalf("exit %d %s %s", code, out, msg)
					}
					requireLinkTarget(t, link, ownOf(sw, want))
				})
			})
			t.Run("a new session", func(t *testing.T) {
				forEachAutoSwitch(t, func(t *testing.T, off bool) {
					sw, own := hookFixture(t, fableTickFixture{usage: map[string][3]float64{"1": {60, 60, 60}, "2": {60, 60, 60}, "3": {1, 1, 2}, "4": {5, 15, 30}}, off: off})
					if ended {
						endStored(t, sw, "3", reporting.LineageMythos, sw.Clk.Now())
					}
					link := launchOn(t, sw, own["2"])
					runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
					checkLinkTarget(t, link, own[want])
				})
			})
			t.Run("the only one with room", func(t *testing.T) {
				r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"1": {5, 5, 5}, "2": {5, 5, 100}, "3": {5, 5, 5}, "4": {5, 5, 5}}})
				r.sign(t, "2", "3")
				r.list(t, "2", listBoth)
				r.list(t, "3", listMyth)
				if ended {
					endStored(t, r.sw, "3", reporting.LineageMythos, r.sw.Clk.Now())
				}
				code, msg := r.run(t, "--mythos", "--account", "2")
				if code != 23 || strings.Contains(msg, "No available Mythos login has quota") != ended {
					t.Errorf("start: %d %q", code, msg)
				}
				// The one in use takes the session although it has ended.
				selectMythos(t, r.sw, "3")
				if code, msg := r.run(t, "--mythos", "--account", "2"); code != 23 || strings.Contains(msg, "No available Mythos login has quota") {
					t.Errorf("start with it in use: %d %q", code, msg)
				}
			})
		})
	}
}

// A session that leaves a reserved Fable store goes to the first own login
// that can take it.
func TestLeavingAReservedFableStorePassesOverAnEndedOwnLogin(t *testing.T) {
	for _, ended := range []bool{false, true} {
		t.Run(fmt.Sprintf("ended %v", ended), func(t *testing.T) {
			sw, own, link, digest := recoveredFixture(t)
			root := sw.BackupDir()
			writeFableReaders(t, root, digest, os.Getpid(), liveReader(t))
			runHook(t, link, "startup", hookSession, hookFable, map[string]string{recoveredFableEnv: digest})
			checkLinkTarget(t, link, paths.FableStoreDir(root))
			setRecord(t, sw, "1", "disabled", true)
			setHookUsage(t, sw, map[string][3]float64{"1": {100, 100, 100}})
			want := own["2"]
			if ended {
				endStored(t, sw, "2", reporting.LineageMythos, sw.Clk.Now())
				want = own["3"]
			}
			sessionRegistryEntry(t, hookOtherSession, "")
			runHook(t, link, "resume", hookOtherSession, hookFable, map[string]string{recoveredFableEnv: digest})
			checkLinkTarget(t, link, want)
		})
	}
}

// Account 2 holds the only login a parked Fable store could be refilled with.
func TestAParkedFableStoreIsNotRefilledFromAnEndedLogin(t *testing.T) {
	for _, ended := range []bool{false, true} {
		t.Run(fmt.Sprintf("ended %v", ended), func(t *testing.T) {
			r := parkedFixture(t)
			ready := "2"
			if ended {
				endStored(t, r.sw, "2", reporting.LineageFable, r.sw.Clk.Now())
				ready = ""
			}
			if _, err := settings.SetSetting(r.sw.BackupDir(), "autoswitch.enabled", "true"); err != nil {
				t.Fatal(err)
			}
			if code, out, msg := runCodex(t, "", "auto", "--once", "--json"); code == 1 {
				t.Fatalf("the run: %s %s", out, msg)
			}
			if p, err := store.ReadFableParking(r.sw.BackupDir()); err != nil || p == nil || p.ReadyAccount != ready {
				t.Errorf("after the run: parking %+v, %v; want account %q ready", p, err, ready)
			}
			code, msg := r.run(t, "--", "claude", "--model", "fable")
			if refilled := strings.Contains(storeLive(t, r.sw), "at-f2"); refilled == ended {
				t.Errorf("the start: %d %q, Fable store %q", code, msg, storeLive(t, r.sw))
			}
		})
	}
}

// A session returns to its recorded login although it has ended, which does not
// make that login the one every new session follows.
func TestAResumeMakesNoEndedLoginTheOneInUse(t *testing.T) {
	for _, ended := range []bool{false, true} {
		t.Run(fmt.Sprintf("ended %v", ended), func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
			inUse, next := digestOf(own["4"]), "4"
			if ended {
				endStored(t, sw, "4", reporting.LineageMythos, sw.Clk.Now())
				inUse, next = "", "3"
			}
			writeRecords(t, sw.BackupDir(), map[string]string{hookSession: fmt.Sprintf(`{"family":"mythos","seenAt":1,"binding":"mythos/%s"}`, digestOf(own["4"]))})
			for _, from := range []string{"2", "4"} {
				link := launchOn(t, sw, own[from])
				runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
				checkLinkTarget(t, link, own["4"])
				if got := selectedMythos(t, sw.BackupDir()); got != inUse {
					t.Errorf("resumed from %s: the Mythos login in use is %q, want %q", from, got, inUse)
				}
			}
			second := launchOn(t, sw, own["2"])
			sessionRegistryEntry(t, hookOtherSession, "")
			runHook(t, second, "startup", hookOtherSession, fixtureMythosModel, nil)
			checkLinkTarget(t, second, own[next])
		})
	}
}

// Sessions judged together get the answer of the login each is on.
func TestASharedMythosAnswerIsPerLogin(t *testing.T) {
	sw, own := hookFixture(t, fableTickFixture{usage: map[string][3]float64{"2": {5, 5, 5}, "3": {5, 5, 100}, "4": {5, 5, 100}}})
	selectMythos(t, sw, "3")
	endStored(t, sw, "2", reporting.LineageMythos, sw.Clk.Now())
	place := placementFor(sw.Store, true)
	if _, err := place.mythosMove(""); !errors.Is(err, errNoMythosQuota) {
		t.Errorf("a session on no Mythos login: %v", err)
	}
	if target, err := place.mythosMove(own["2"]); err != nil || target.dir != own["2"] {
		t.Errorf("the session on the ended login: %+v, %v", target, err)
	}
	if _, err := place.mythosMove(own["3"]); !errors.Is(err, errNoMythosQuota) {
		t.Errorf("a session on another login: %v", err)
	}
}

// Account 3's Mythos login is offered until it has ended; the one in use is no
// login to switch to in either case.
func TestNoSurfaceOffersAnEndedMythosLogin(t *testing.T) {
	for _, ended := range []bool{false, true} {
		t.Run(fmt.Sprintf("ended %v", ended), func(t *testing.T) {
			sw, _ := hookFixture(t, fableTickFixture{usage: hookUsage})
			selectMythos(t, sw, "2")
			if ended {
				endStored(t, sw, "3", reporting.LineageMythos, sw.Clk.Now())
			}
			code, out, msg := runHuman(t, "list", "--json")
			if code != 0 {
				t.Fatal(msg)
			}
			for _, row := range decodeJSON(t, out)["accounts"].([]any) {
				a := row.(map[string]any)
				num := fmt.Sprint(a["number"])
				if num == "1" {
					continue
				}
				want := num == "4" || num == "3" && !ended
				if login := a["mythosLogin"].(map[string]any); login["selectable"] != want {
					t.Errorf("Account-%s: %v, want selectable %v", num, login, want)
				}
			}
			streams := ioStreams{out: io.Discard, err: io.Discard}
			for forSwitch, title := range map[bool]string{true: "Use which Mythos login?", false: "Start Mythos as which account?"} {
				offered := menuScript(t)
				menuMythosAccount(streams, forSwitch)
				rows := strings.Join(offered[title], "\n")
				if strings.Contains(rows, fableEmail("3")) == ended || !strings.Contains(rows, fableEmail("4")) || strings.Contains(rows, fableEmail("2")) == forSwitch {
					t.Errorf("%s %q", title, rows)
				}
			}
			offered := menuScript(t, "claude #3")
			menuManage(streams)
			page := strings.Join(offered[fableEmail("3")], "\n")
			if page == "" || strings.Contains(page, "Use for Mythos") == ended {
				t.Errorf("the account's page: %q of %v", page, offered)
			}
		})
	}
}

// An own login that has ended takes no start.
func TestNoStartComesUpOnAnEndedOwnLogin(t *testing.T) {
	for name, in := range map[string]time.Duration{"past": -time.Hour, "now": 0, "later": time.Hour} {
		t.Run("ends "+name, func(t *testing.T) {
			r := ruleFixture(t, fableTickFixture{})
			r.sign(t, "1", "2")
			endStored(t, r.sw, "1", reporting.LineageMythos, r.sw.Clk.Now().Add(in))
			want := "2"
			if in > 0 {
				want = "1"
			}
			if code, msg := r.run(t); code != 23 || msg != "" {
				t.Fatalf("start: %d %q", code, msg)
			}
			r.cameUpOn(t, 1, want)
			if in > 0 {
				return
			}
			r.rec.execs = 0
			r.refused(t, `^tycswap start: Account-1's own login has ended: run tycswap login 1 --lineage mythos\.\n?$`, "--account", "1")
			endStored(t, r.sw, "2", reporting.LineageMythos, r.sw.Clk.Now())
			r.refused(t, `tycswap login 1 --lineage mythos`)
			code, out, msg := runHuman(t, "list", "--json")
			var payload struct{ StartRefusedWarning string }
			if err := json.Unmarshal([]byte(out), &payload); err != nil || code != 0 || !strings.Contains(payload.StartRefusedWarning, "tycswap login 1 --lineage mythos") {
				t.Errorf("list --json: %d %v %q %s", code, err, payload.StartRefusedWarning, msg)
			}
		})
	}
}

// waitingSession is the link of a Mythos session on own that found no Mythos
// login with room when it came up: every status line and every run place it
// afresh.
func waitingSession(t *testing.T, sw *core.Switcher, own string) string {
	t.Helper()
	link := launchOn(t, sw, own)
	sessionRegistryEntry(t, hookSession, "")
	if _, err := reporting.BindSessionLink(sw.BackupDir(), hookSession, link, mythosFamily, "mythos/"+digestOf(own), reporting.SessionBindOptions{}, sw.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	if err := reporting.UpdateSessionLink(sw.BackupDir(), hookSession, link, sw.Clk.Now(), func(rec *reporting.SessionLink) error {
		rec.Placed, rec.MythosFallback = true, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return link
}

// An ended login in use serves as before: the date alone moves nothing.
func TestAnEndedLoginInUseKeepsServing(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		stays := func(t *testing.T, sw *core.Switcher, lineage string) {
			t.Helper()
			before := liveOf(t, sw, lineage)
			for run := 1; run <= 3; run++ {
				if code, out, msg := runCodex(t, "", "auto", "--once", "--json"); code == 1 {
					t.Fatalf("run %d: %s %s", run, out, msg)
				}
				if got := liveOf(t, sw, lineage); got != before {
					t.Fatalf("run %d: in use is %s, before %s", run, got, before)
				}
			}
		}
		t.Run("the Fable store across runs, a new session and a refresh of the readiness", func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{live: "1", logins: []string{"1", "2"}, usage: hookUsage, off: off})
			endInUse(t, sw, "1", reporting.LineageFable)
			registration := runningSession(t, sw, "fable")
			first := launchOn(t, sw, own["4"])
			runHook(t, first, "startup", hookSession, hookFable, nil)
			checkLinkTarget(t, first, paths.FableStoreDir(sw.BackupDir()))
			stays(t, sw, reporting.LineageFable)
			checkLinkTarget(t, first, paths.FableStoreDir(sw.BackupDir()))
			if _, err := os.Stat(registration); err != nil {
				t.Errorf("the running session: %v", err)
			}
			second := launchOn(t, sw, own["4"])
			runHook(t, second, "startup", hookOtherSession, hookFable, nil)
			checkLinkTarget(t, second, paths.FableStoreDir(sw.BackupDir()))
			setHookUsage(t, sw, map[string][3]float64{"2": {100, 100, 100}})
			if !reporting.ReadFableRoom(sw.Store).Room {
				t.Error("the room of the store's account does not count")
			}
		})
		t.Run("a recovered Fable store", func(t *testing.T) {
			r := parkedFixture(t)
			if code, msg := r.run(t, "--", "claude", "--model", "fable"); code != 23 || !strings.Contains(storeLive(t, r.sw), "at-f2") {
				t.Fatalf("the refill: %d %q", code, msg)
			}
			endInUse(t, r.sw, "2", reporting.LineageFable)
			setHookUsage(t, r.sw, map[string][3]float64{"3": {1, 1, 1}})
			before := storeLive(t, r.sw)
			if code, msg := r.run(t, "--", "claude", "--model", "fable"); code != 23 || storeLive(t, r.sw) != before {
				t.Errorf("the next start: %d %q, Fable store %s", code, msg, storeLive(t, r.sw))
			}
			if got := envValue(r.rec.env, recoveredFableEnv); got != store.AccountIdentityDigest(fableEmail("2"), "") {
				t.Errorf("the start's Fable identity is %q", got)
			}
		})
		t.Run("the Mythos login in use", func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: hookUsage, off: off})
			selectMythos(t, sw, "4")
			endInUse(t, sw, "4", reporting.LineageMythos)
			link := launchOn(t, sw, own["3"])
			runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
			checkLinkTarget(t, link, own["4"])
			stays(t, sw, reporting.LineageDefault)
			checkLinkTarget(t, link, own["4"])
			if got := selectedMythos(t, sw.BackupDir()); got != digestOf(own["4"]) {
				t.Errorf("the Mythos login in use is %s", got)
			}
		})
		t.Run("a session on an ended Mythos login that is not the one in use", func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: hookUsage, off: off})
			selectMythos(t, sw, "2")
			endInUse(t, sw, "4", reporting.LineageMythos)
			writeRecords(t, sw.BackupDir(), map[string]string{hookSession: fmt.Sprintf(`{"family":"mythos","seenAt":1,"binding":"mythos/%s"}`, digestOf(own["4"]))})
			link := launchOn(t, sw, own["2"])
			runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
			checkLinkTarget(t, link, own["4"])
		})
		t.Run("a session on an ended Mythos login while none is in use", func(t *testing.T) {
			sw, from, _ := mythosTickFixture(t, 30, 2, off)
			endStored(t, sw, "2", reporting.LineageMythos, sw.Clk.Now())
			next, err := mythosTickPlacement(sw.Store, from, "", settings.Load(sw.BackupDir()), false)
			if err != nil || next.dir != "" {
				t.Errorf("the session is to move to %+v, %v", next, err)
			}
		})
		for name, tc := range map[string]struct {
			usage map[string][3]float64
			inUse bool
			run   string // where an auto-switch run leaves it
		}{
			"it alone has room":         {usage: map[string][3]float64{"2": {5, 5, 5}, "3": {5, 5, 100}, "4": {5, 5, 100}}, inUse: true, run: "2"},
			"another has less room":     {usage: map[string][3]float64{"2": {1, 1, 1}, "3": {5, 5, 100}, "4": {60, 60, 60}}, inUse: true, run: "4"},
			"no other login, none used": {usage: map[string][3]float64{"2": {5, 5, 5}, "3": {5, 5, 5}, "4": {5, 5, 5}}, run: "2"},
		} {
			for _, by := range []string{"status line", "run", "use"} {
				t.Run("a session placed afresh by the "+by+", "+name, func(t *testing.T) {
					sw, own := hookFixture(t, fableTickFixture{usage: tc.usage, off: off})
					if tc.inUse {
						selectMythos(t, sw, "3")
					} else {
						for _, num := range []string{"1", "3", "4"} {
							if err := os.Remove(filepath.Join(own[num], ".credentials.json")); err != nil {
								t.Fatal(err)
							}
						}
					}
					endStored(t, sw, "2", reporting.LineageMythos, sw.Clk.Now())
					link := waitingSession(t, sw, own["2"])
					want := "2"
					switch by {
					case "status line":
						if line := sessionStatus(t, link, hookSession, fixtureMythosModel, false); line != "" {
							t.Errorf("the status line says %q", line)
						}
					case "run":
						if !off {
							want = tc.run
						}
						if _, out, _ := runCodex(t, "", "auto", "--once", "--json"); strings.Contains(out, errNoMythosLogin.Error()) || off && strings.Contains(out, "mythos-session") {
							t.Errorf("the run says %s", out)
						}
					case "use":
						if code, out, msg := runHuman(t, "use", "mythos", "--session", hookSession); code != 0 || !strings.Contains(out+msg, "already on the Mythos login") {
							t.Errorf("use mythos: %d %q %q", code, out, msg)
						}
					}
					checkLinkTarget(t, link, own[want])
					if got := savedLinkField(t, sw.BackupDir(), hookSession, "mythosFallback"); got == true {
						t.Error("the session still waits for a Mythos login with room")
					}
				})
			}
		}
		// The login a session is on is no better a choice for that.
		t.Run("a session placed afresh takes the login with more room", func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: map[string][3]float64{"2": {60, 60, 60}, "3": {5, 5, 100}, "4": {1, 1, 1}}, off: off})
			selectMythos(t, sw, "3")
			endStored(t, sw, "2", reporting.LineageMythos, sw.Clk.Now())
			link := waitingSession(t, sw, own["2"])
			if line := sessionStatus(t, link, hookSession, fixtureMythosModel, false); line != "" {
				t.Errorf("the status line says %q", line)
			}
			checkLinkTarget(t, link, own["4"])
		})
		t.Run("the default login", func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: hookUsage, off: off})
			endInUse(t, sw, "1", reporting.LineageDefault)
			link := launchOn(t, sw, own["4"])
			runHook(t, link, "startup", hookSession, hookOpus, nil)
			checkLinkTarget(t, link, sw.DefaultProfileDir())
			stays(t, sw, reporting.LineageDefault)
		})
	})
}
