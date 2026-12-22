//go:build linux

package cli

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/web"
)

const wipedLogin = `{"claudeAiOauth":{"accessToken":"","refreshToken":"","expiresAt":4102444800000}}`

// strikeLogin records a rejected usage fetch with num's default login.
func strikeLogin(t *testing.T, sw *core.Switcher, num string) {
	t.Helper()
	if err := sw.Usage.Record(map[string]usage.FetchRecord{num: {Error: oauth.ErrInvalidGrant}},
		map[string]usage.Identity{num: {Email: fableEmail(num)}}); err != nil {
		t.Fatal(err)
	}
}

func strikesOf(sw *core.Switcher, num string) int {
	return sw.Usage.Entries(map[string]usage.Identity{num: {Email: fableEmail(num)}})[num].AuthDeadStrikes
}

// enterLogin records num's stored login of scope in scope's auto-switch state.
func enterLogin(t *testing.T, scope *store.Store, num, reason string) {
	t.Helper()
	creds, err := scope.ReadAccountCredentials(num, fableEmail(num))
	if err != nil || creds == "" {
		t.Fatalf("no stored login of account %s: %v", num, err)
	}
	if err := autoswitch.Quarantine(scope.StatePath(), scope.Clk, num, fableEmail(num), reason, creds, func(autoswitch.Event) {}); err != nil {
		t.Fatal(err)
	}
}

func entryOf(scope *store.Store, num string) (autoswitch.QuarantineEntry, bool) {
	e, ok := autoswitch.ReadQuarantineEntries(scope.StatePath())[num]
	return e, ok
}

// rejections are the two signals of a rejected default login.
var rejections = map[string]func(t *testing.T, sw *core.Switcher, num string){
	"a strike": strikeLogin,
	"an entry": func(t *testing.T, sw *core.Switcher, num string) {
		enterLogin(t, sw.Store, num, oauth.ErrInvalidGrant)
	},
}

func dashboardState(t *testing.T, sw *core.Switcher) web.State {
	t.Helper()
	status, body := serveFableDashboard(t, sw).call(http.MethodGet, "/api/state")
	var st web.State
	if err := json.Unmarshal(body, &st); err != nil || status != http.StatusOK || st.Auto == nil {
		t.Fatalf("state: %d %v %s", status, err, body)
	}
	return st
}

// loginStatus is what num's dashboard row says of its login of lineage.
func loginStatus(t *testing.T, st web.State, num, lineage string) string {
	t.Helper()
	for _, row := range st.Accounts {
		if row["key"] == "claude:"+num {
			login, _ := row["logins"].(map[string]any)[lineage].(map[string]any)
			status, _ := login["status"].(string)
			return status
		}
	}
	t.Fatalf("no row of account %s", num)
	return ""
}

// Account 2 is the first choice for the default login everywhere until its
// default login is held against it, by one signal alone or by an identity
// conflict.
func TestALoginHeldAgainstItsAccountIsNoTarget(t *testing.T) {
	usage := map[string][3]float64{"1": {100, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {100, 100, 100}}
	held := map[string]func(t *testing.T, sw *core.Switcher, num string){
		"nothing": func(*testing.T, *core.Switcher, string) {},
		"an identity conflict": func(t *testing.T, sw *core.Switcher, num string) {
			enterLogin(t, sw.Store, num, "identity-conflict")
		},
	}
	for name, hold := range rejections {
		held[name] = hold
	}
	for name, hold := range held {
		_, rejected := rejections[name]
		want := "3"
		if name == "nothing" {
			want = "2"
		}
		t.Run(name, func(t *testing.T) {
			t.Run("auto-switch run", func(t *testing.T) {
				sw, _ := (fableTickFixture{def: "1", usage: usage}).build(t)
				hold(t, sw, "2")
				if code, out, msg := runCodex(t, "", "auto", "--once", "--json"); code != 0 {
					t.Fatalf("exit %d %s %s", code, out, msg)
				}
				if got := liveSlot(sw); got != want {
					t.Errorf("the default login is on account %s, want %s", got, want)
				}
			})
			t.Run("withdrawal", func(t *testing.T) {
				forEachAutoSwitch(t, func(t *testing.T, off bool) {
					sw, _ := (fableTickFixture{def: "1", off: off, usage: usage}).build(t)
					hold(t, sw, "2")
					if code, out, msg := runHuman(t, "disable", "1"); code != 0 {
						t.Fatalf("exit %d %s %s", code, out, msg)
					}
					if got := liveSlot(sw); got != want {
						t.Errorf("the default login is on account %s, want %s", got, want)
					}
				})
			})
			t.Run("move of the idle default login", func(t *testing.T) {
				fx := fableTickFixture{usage: map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 90, 30}}}
				sw, _, link := answerFixture(t, fx)
				hold(t, sw, "2")
				installAllocationBroker(t)
				runHook(t, link, "startup", hookSession, hookOpus, nil)
				if got := liveSlot(sw); got != want {
					t.Errorf("the default login is on account %s, want %s", got, want)
				}
			})
			t.Run("switch by strategy", func(t *testing.T) {
				sw, _ := (fableTickFixture{def: "1", off: true, usage: usage}).build(t)
				hold(t, sw, "2")
				if code, out, msg := runCodex(t, "", "switch", "--strategy", "best", "--json"); code != 0 {
					t.Fatalf("exit %d %s %s", code, out, msg)
				}
				if got := liveSlot(sw); got != want {
					t.Errorf("the default login is on account %s, want %s", got, want)
				}
			})
			t.Run("dashboard", func(t *testing.T) {
				sw, _ := (fableTickFixture{def: "1", off: true, usage: usage}).build(t)
				hold(t, sw, "2")
				st := dashboardState(t, sw)
				if got := loginStatus(t, st, "2", reporting.LineageDefault); (got == reporting.LoginSignInAgain) != rejected {
					t.Errorf("the row says %q of the default login", got)
				}
				if got := st.Auto.Ranking; slices.Contains(got, "2") != (want == "2") {
					t.Errorf("ranking %v", got)
				}
				if _, listed := st.Auto.Quarantine["2"]; listed != (name == "an entry" || name == "an identity conflict") {
					t.Errorf("quarantine %v", st.Auto.Quarantine)
				}
			})
		})
	}
}

// The same for the Fable store and an entry of its state.
func TestAFableLoginHeldAgainstItsAccountIsNoTarget(t *testing.T) {
	base := fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"},
		usage: map[string][3]float64{"1": {10, 20, 100}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}
	for name, want := range map[string]string{"nothing": "2", oauth.ErrInvalidGrant: "3", "identity-conflict": "3"} {
		build := func(t *testing.T, off bool) *core.Switcher {
			fx := base
			fx.off = off
			sw, _ := fx.build(t)
			if name != "nothing" {
				enterLogin(t, sw.Store.ForFable(), "2", name)
			}
			return sw
		}
		t.Run(name, func(t *testing.T) {
			t.Run("auto-switch run", func(t *testing.T) {
				sw := build(t, false)
				if code, out, msg := runCodex(t, "", "auto", "--once", "--json"); code != 0 || !strings.Contains(storeLive(t, sw), "at-f"+want) {
					t.Errorf("exit %d %s %s; Fable store %s, want account %s's login", code, out, msg, storeLive(t, sw), want)
				}
			})
			t.Run("withdrawal", func(t *testing.T) {
				forEachAutoSwitch(t, func(t *testing.T, off bool) {
					sw := build(t, off)
					if err := sw.SetAccountDisabled("1", true); err != nil || !strings.Contains(storeLive(t, sw), "at-f"+want) {
						t.Errorf("%v; Fable store %s, want account %s's login", err, storeLive(t, sw), want)
					}
				})
			})
			t.Run("refill", func(t *testing.T) {
				sw := build(t, false)
				if err := sw.Store.ForFable().Creds.ClearActive(); err != nil {
					t.Fatal(err)
				}
				parkFable(t, sw, true)
				if err := lifecycle.UpdateParkedFableReady(sw.Store); err != nil {
					t.Fatal(err)
				}
				p, err := store.ReadFableParking(sw.BackupDir())
				if err != nil || p == nil || p.ReadyAccount != want {
					t.Errorf("parking %+v, %v, want account %s", p, err, want)
				}
			})
			t.Run("dashboard", func(t *testing.T) {
				if got := loginStatus(t, dashboardState(t, build(t, true)), "2", reporting.LineageFable); (got == reporting.LoginSignInAgain) != (want == "3") {
					t.Errorf("the row says %q of the Fable login", got)
				}
			})
		})
	}
}

// A login file Claude Code cleared of its tokens shows on every list, whatever
// the account's own signals say.
func TestAWipedStoreShowsItsLoginAsRejected(t *testing.T) {
	const again = "sign in again"
	t.Run("default login", func(t *testing.T) {
		sw, _ := atFableLimit.build(t)
		writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
		if got := loginStatus(t, dashboardState(t, sw), "1", reporting.LineageDefault); got != again {
			t.Errorf("the row says %q of the default login", got)
		}
	})
	t.Run("Fable store", func(t *testing.T) {
		sw, _ := atFableLimit.build(t)
		if err := sw.Store.RecordFableLive("2", fableLoginOf("2", farExpiry)); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(sw.Store.ForFable().ProfileDir(), ".credentials.json"), wipedLogin)
		if st := sw.Store.FableStore(); st.Usable {
			t.Errorf("Fable store %+v, want it not usable", st)
		}
		if got := loginStatus(t, dashboardState(t, sw), "2", reporting.LineageFable); got != again {
			t.Errorf("the row says %q of the Fable login", got)
		}
		if _, out, _ := runHuman(t, "list"); !strings.Contains(out, "Fable login: "+again) {
			t.Errorf("list does not say it:\n%s", out)
		}
	})
	t.Run("empty Fable store", func(t *testing.T) {
		sw, _ := atFableLimit.build(t)
		if err := sw.Store.RecordFableLive("2", fableLoginOf("2", farExpiry)); err != nil {
			t.Fatal(err)
		}
		if err := sw.Store.ForFable().Creds.ClearActive(); err != nil {
			t.Fatal(err)
		}
		if got := loginStatus(t, dashboardState(t, sw), "2", reporting.LineageFable); got != reporting.LoginOK {
			t.Errorf("the row says %q of the Fable login", got)
		}
	})
}

func TestImportReadsEitherSignalOfARejectedLogin(t *testing.T) {
	for name, reject := range rejections {
		t.Run(name, func(t *testing.T) {
			sw, _ := atFableLimit.build(t)
			a := transferAdapter{sw}
			if a.TokenDead("2", fableEmail("2"), "") {
				t.Fatal("a working login reads rejected")
			}
			reject(t, sw, "2")
			if !a.TokenDead("2", fableEmail("2"), "") {
				t.Error("the login does not read rejected")
			}
		})
	}
}

// signInFor runs a sign-in of num's login of lineage whose grant ends days
// after the first of 2027.
func signInFor(t *testing.T, num, lineage, grant string, days int) {
	t.Helper()
	fakeClaudeOnPath(t)
	testutil.Setenv(t, "FAKE_CLAUDE_PLAN", "Max")
	signInEnding(t, fableEmail(num), grant, days)
	argv := []string{"add", "--login"}
	if lineage != reporting.LineageDefault {
		argv = append(argv, "--slot", num, "--lineage", lineage)
	}
	if code, out, msg := runHuman(t, argv...); code != 0 {
		t.Fatalf("sign-in: exit %d %s %s", code, out, msg)
	}
}

func checkCleared(t *testing.T, sw *core.Switcher, num, lineage string) {
	t.Helper()
	scope := sw.Store
	if lineage == reporting.LineageFable {
		scope = scope.ForFable()
	} else if n := strikesOf(sw, num); n != 0 {
		t.Errorf("%d strikes after the sign-in", n)
	}
	if e, ok := entryOf(scope, num); ok {
		t.Errorf("entry %+v after the sign-in", e)
	}
	st := dashboardState(t, sw)
	if got := loginStatus(t, st, num, lineage); got == reporting.LoginSignInAgain {
		t.Error("the row still asks for a sign-in")
	}
	if _, listed := st.Auto.Quarantine[num]; listed {
		t.Errorf("the Auto tab still lists the account: %v", st.Auto.Quarantine)
	}
}

func rejectBoth(t *testing.T, sw *core.Switcher, num, lineage string) {
	t.Helper()
	if lineage == reporting.LineageFable {
		enterLogin(t, sw.Store.ForFable(), num, oauth.ErrInvalidGrant)
		return
	}
	strikeLogin(t, sw, num)
	enterLogin(t, sw.Store, num, oauth.ErrInvalidGrant)
}

func liveOf(t *testing.T, sw *core.Switcher, lineage string) string {
	t.Helper()
	if lineage == reporting.LineageFable {
		return storeLive(t, sw)
	}
	return defaultLive(t, sw)
}

// A sign-in clears the rejection before the command returns, without an
// auto-switch run, for an idle login and for the one in use.
func TestASignInClearsTheRejectionAtOnce(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for _, lineage := range []string{reporting.LineageDefault, reporting.LineageFable} {
			for name, num := range map[string]string{"idle": "2", "in use": "1"} {
				t.Run(lineage+" login, "+name, func(t *testing.T) {
					sw, _ := (fableTickFixture{def: "1", live: "1", off: off, logins: []string{"1", "2", "3"},
						usage: map[string][3]float64{"1": {90, 20, 30}, "2": {1, 2, 3}, "3": {50, 20, 30}, "4": {50, 20, 30}}}).build(t)
					rejectBoth(t, sw, num, lineage)
					signInFor(t, num, lineage, "new", 29)
					if got := strings.Contains(liveOf(t, sw, lineage), "access-new"); got != (num == "1") {
						t.Errorf("the new login is in use = %v", got)
					}
					checkCleared(t, sw, num, lineage)
					if lineage == reporting.LineageDefault && num == "2" {
						if code, out, msg := runHuman(t, "switch", "--strategy", "best"); code != 0 || !strings.Contains(defaultLive(t, sw), "access-new") {
							t.Errorf("switch --strategy best: exit %d %s %s", code, out, msg)
						}
					}
				})
			}
		}
	})
}

// The rejected login of a disabled account stays in use while its renewal is
// stored; once it leaves, the later sign-in is the stored one.
func TestASignInOfADisabledAccountClearsTheRejection(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for _, lineage := range []string{reporting.LineageDefault, reporting.LineageFable} {
			t.Run(lineage+" login", func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				scope, dir, leave := sw.Store, filepath.Join(sw.Home, ".claude"), []string{"switch", "2", "--force"}
				if lineage == reporting.LineageFable {
					scope = scope.ForFable()
					dir, leave = scope.ProfileDir(), []string{"switch", "--store", "fable", "3"}
				}
				old := signedInCreds("old", 3)
				if err := scope.WriteAccountCredentials("1", fableEmail("1"), old); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(dir, ".credentials.json"), old)
				if scope.IsFable() {
					if err := sw.Store.RecordFableLive("1", old); err != nil {
						t.Fatal(err)
					}
				}
				rejectBoth(t, sw, "1", lineage)
				setRecord(t, sw, "1", "disabled", true)
				signInFor(t, "1", lineage, "new", 29)
				if got := liveOf(t, sw, lineage); got != old {
					t.Fatalf("the login in use changed: %s", got)
				}
				checkCleared(t, sw, "1", lineage)
				if code, out, msg := runHuman(t, leave...); code != 0 || strings.Contains(liveOf(t, sw, lineage), "at-old") {
					t.Fatalf("%v: exit %d %s %s", leave, code, out, msg)
				}
				if got, _ := scope.ReadAccountCredentials("1", fableEmail("1")); !strings.Contains(got, "access-new") {
					t.Errorf("stored login %s, want the new one", got)
				}
				if !scope.Creds.HasUnclaimed(*oauth.CredentialFingerprint(old)) {
					t.Error("the login that was in use is not among the unclaimed ones")
				}
			})
		}
	})
}

func TestAnImportClearsTheRejection(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		sw := withdrawalFixtureAuto(t, off)
		file := filepath.Join(t.TempDir(), "export.json")
		if code, out, msg := runHuman(t, "export", file, "--account", "2"); code != 0 {
			t.Fatalf("export: %d %s %s", code, out, msg)
		}
		if err := sw.WriteAccountCredentials("2", fableEmail("2"), dryCreds("at-dead", "rt-dead")); err != nil {
			t.Fatal(err)
		}
		rejectBoth(t, sw, "2", reporting.LineageDefault)
		if code, out, msg := runHuman(t, "import", file, "--force"); code != 0 {
			t.Fatalf("import: %d %s %s", code, out, msg)
		}
		checkCleared(t, sw, "2", reporting.LineageDefault)
		if code, out, msg := runHuman(t, "switch", "2", "--force"); code != 0 || !strings.Contains(defaultLive(t, sw), "at-d2") {
			t.Errorf("switch 2 --force: %d %s %s", code, out, msg)
		}
	})
}
