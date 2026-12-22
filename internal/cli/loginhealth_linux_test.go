//go:build linux

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tyclab/tycswap/internal/transfer"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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

// signInReasons are the reasons a choice passes over a default login that needs a sign-in.
var signInReasons = map[string]func(t *testing.T, sw *core.Switcher, num string){
	"a strike":          rejections["a strike"],
	"an entry":          rejections["an entry"],
	"past its end date": func(t *testing.T, sw *core.Switcher, num string) { endedLogin(t, sw, num) },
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
// default login is held against it, by one signal alone, by its end date or by
// an identity conflict.
func TestALoginHeldAgainstItsAccountIsNoTarget(t *testing.T) {
	usage := map[string][3]float64{"1": {100, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {100, 100, 100}}
	held := map[string]func(t *testing.T, sw *core.Switcher, num string){
		"nothing": func(*testing.T, *core.Switcher, string) {},
		"an identity conflict": func(t *testing.T, sw *core.Switcher, num string) {
			enterLogin(t, sw.Store, num, "identity-conflict")
		},
	}
	for name, hold := range signInReasons {
		held[name] = hold
	}
	for name, hold := range held {
		_, signIn := signInReasons[name]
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
				if got := loginStatus(t, st, "2", reporting.LineageDefault); (got == reporting.LoginSignInAgain) != signIn {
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

// The same for the Fable store: an entry of its state, or the end date.
func TestAFableLoginHeldAgainstItsAccountIsNoTarget(t *testing.T) {
	base := fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"},
		usage: map[string][3]float64{"1": {10, 20, 100}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}
	for name, want := range map[string]string{"nothing": "2", oauth.ErrInvalidGrant: "3", "identity-conflict": "3", "past its end date": "3"} {
		build := func(t *testing.T, off bool) *core.Switcher {
			fx := base
			fx.off = off
			sw, _ := fx.build(t)
			switch name {
			case "nothing":
			case "past its end date":
				endStored(t, sw, "2", reporting.LineageFable, sw.Clk.Now())
			default:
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
			t.Run("list", func(t *testing.T) {
				build(t, true)
				_, list, _ := runHuman(t, "list")
				if row := block(list, "  2: "); strings.Contains(row, "(Fable login: sign in again)") != (want == "3") || !strings.Contains(row, "(Fable)") {
					t.Errorf("list: %s", row)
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
			if a.TokenDead("2") {
				t.Fatal("a working login reads rejected")
			}
			reject(t, sw, "2")
			if !a.TokenDead("2") {
				t.Error("the login does not read rejected")
			}
		})
	}
}

// An auto-switch run holds the state lock and then waits for the roster lock,
// which the import holds that has an entry to remove: neither blocks the other.
func TestAnImportAndARunDoNotBlockEachOther(t *testing.T) {
	sw, _ := atFableLimit.build(t)
	enterLogin(t, sw.Store, "2", oauth.ErrInvalidGrant)
	envelope := filepath.Join(t.TempDir(), "in.tycswap")
	writeFile(t, envelope, `{"version":1,"exportedAt":"2026-11-18T00:00:00Z","exportedFrom":"linux","swapVersion":"t","encrypted":false,"activeAccountNumber":null,"accounts":[`+
		`{"number":2,"email":"`+fableEmail("2")+`","uuid":"u-2","organizationUuid":"","organizationName":"","added":"t","credentials":{"claudeAiOauth":{"accessToken":"at-new","refreshToken":"rt-new"}},"config":{"oauthAccount":{"emailAddress":"`+fableEmail("2")+`"}}}]}`)
	prevErr := transfer.Stderr
	transfer.Stderr = &strings.Builder{}
	t.Cleanup(func() { transfer.Stderr = prevErr })
	held, ran := make(chan struct{}), make(chan error, 1)
	go func() {
		ran <- autoswitch.HandSwitch(sw.StatePath(), sw.Clk, nil, func() (string, error) {
			close(held)
			for start := time.Now(); !strings.Contains(readStored(t, sw.Store, "2"), "at-new"); time.Sleep(time.Millisecond) {
				if time.Since(start) > 5*time.Second {
					return "", errors.New("the login is not imported")
				}
			}
			start := time.Now()
			err := sw.Lock.With(func() error { return nil })
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("the run waited %s for the roster lock", took)
			}
			return "", err
		})
	}()
	<-held
	if err := transfer.Import(transferAdapter{sw}, envelope, true); err != nil {
		t.Error(err)
	}
	if err := <-ran; err != nil {
		t.Errorf("the run could not take the roster lock: %v", err)
	}
	if e, ok := entryOf(sw.Store, "2"); ok {
		t.Errorf("entry %+v after the import", e)
	}
}

// With the old login in use and the renewed one stored, a read never refreshes
// the old one, so its rejection cannot count against the renewed one.
func TestAReadWithTheOldLoginInUseStrikesNothing(t *testing.T) {
	expired := func(name string) string {
		return strings.Replace(signedInCreds(name, 2), strconv.FormatInt(farExpiry, 10), "1000", 1)
	}
	for name, live := range map[string]string{"its token expired": expired("old"), "its token is refused": signedInCreds("old", 2)} {
		for owner, running := range map[string]bool{"a session runs": true, "no session runs": false} {
			t.Run(name+", "+owner, func(t *testing.T) {
				sw, asked := (fableTickFixture{def: "1", usage: map[string][3]float64{"1": {10, 20, 30}, "2": {100, 100, 100}, "3": {100, 100, 100}, "4": {100, 100, 100}},
					refresh: func(string) oauth.RefreshOutcome { return oauth.RefreshOutcome{Error: oauth.ErrInvalidGrant} }}).build(t)
				server := serveUsage(sw, map[string]error{"at-old": &oauth.HTTPError{Code: 401}})
				if running {
					runningSession(t, sw, "opus")
				}
				renewed := signedInCreds("new", 28)
				if err := sw.WriteAccountCredentials("1", fableEmail("1"), renewed); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), live)
				setRecord(t, sw, "1", "disabled", true)
				for _, argv := range [][]string{{"list"}, {"status"}, {"auto", "--once", "--json"}} {
					ageUsage(t, sw, "1")
					runHuman(t, argv...)
				}
				reporting.CVPToken(t.Context(), sw.Store, "1")
				if n := strikesOf(sw, "1"); n != 0 || len(asked.all()) != 0 {
					t.Errorf("%d strikes, refreshed %v", n, asked.all())
				}
				if name == "its token is refused" && server.asked("at-old") == 0 {
					t.Error("no read asked with the old login")
				}
				if got := readStored(t, sw.Store, "1"); got != renewed {
					t.Errorf("stored login %s, want the renewed one", got)
				}
			})
		}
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

// A usage read of the old login that ends after the sign-in, or between it and
// the switch it makes itself, puts no strike on the new login.
func TestALateRefusalOfTheOldLoginLeavesTheNewOne(t *testing.T) {
	for name, num := range map[string]string{"idle": "2", "in use": "1"} {
		for _, between := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, before the sign-in ends: %v", name, between), func(t *testing.T) {
				sw := withdrawalFixture(t)
				ids := map[string]usage.Identity{num: {Email: fableEmail(num)}}
				ageUsage(t, sw, num)
				won, claim, err := sw.Usage.ReserveClaim([]string{num}, ids, false)
				if err != nil || len(won) != 1 {
					t.Fatalf("claim: %v, %v", won, err)
				}
				late := func() {
					if err := sw.Usage.RecordClaim(claim, map[string]usage.FetchRecord{num: {Error: oauth.ErrInvalidGrant}}, ids); err != nil {
						t.Error(err)
					}
				}
				ended := false
				if between {
					prev := lifecycle.Output
					t.Cleanup(func() { lifecycle.Output = prev })
					lifecycle.Output = writerFunc(func(p []byte) (int, error) {
						if strings.Contains(string(p), "Updated credentials") {
							late()
							ended = true
						}
						return len(p), nil
					})
				}
				fakeClaudeOnPath(t)
				testutil.Setenv(t, "FAKE_CLAUDE_PLAN", "Max")
				signInEnding(t, fableEmail(num), "new", 29)
				if code, out, msg := runCodex(t, "", "add", "--login"); code != 0 {
					t.Fatalf("sign-in: %d %s %s", code, out, msg)
				}
				if !between {
					late()
				} else if !ended {
					t.Fatal("the read did not end before the sign-in's switch")
				}
				if n := strikesOf(sw, num); n != 0 {
					t.Errorf("%d strikes on the new login", n)
				}
				if code, out, msg := runHuman(t, "switch", num, "--force"); code != 0 || !strings.Contains(defaultLive(t, sw), "access-new") {
					t.Errorf("switch %s --force: %d %s %s", num, code, out, msg)
				}
			})
		}
	}
}

// The same where /login inside a session brought the new login in and a switch
// stored it: the account had no strike before.
func TestALateRefusalLeavesTheLoginOfASession(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		sw := withdrawalFixtureAuto(t, off)
		ids := map[string]usage.Identity{"1": {Email: fableEmail("1")}}
		ageUsage(t, sw, "1")
		won, claim, err := sw.Usage.ReserveClaim([]string{"1"}, ids, false)
		if err != nil || len(won) != 1 {
			t.Fatalf("claim: %v, %v", won, err)
		}
		writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), signedInCreds("own", 29))
		if code, out, msg := runHuman(t, "switch", "2"); code != 0 || strikesOf(sw, "1") != 0 {
			t.Fatalf("switch 2: %d %s %s", code, out, msg)
		}
		if err := sw.Usage.RecordClaim(claim, map[string]usage.FetchRecord{"1": {Error: oauth.ErrInvalidGrant}}, ids); err != nil {
			t.Fatal(err)
		}
		if n := strikesOf(sw, "1"); n != 0 {
			t.Errorf("%d strikes on the new login", n)
		}
		if code, out, msg := runHuman(t, "switch", "1", "--force"); code != 0 || !strings.Contains(defaultLive(t, sw), "at-own") {
			t.Errorf("switch 1 --force: %d %s %s", code, out, msg)
		}
	})
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// The owner signs in with /login inside a session: the next backup stores that
// login, and with it the rejection of the old one ends.
func TestALoginSignedInInsideASessionEndsTheRejection(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for _, back := range [][]string{{"switch", "1"}, {"switch", "1", "--force"}} {
			t.Run(strings.Join(back, " "), func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				rejectBoth(t, sw, "1", reporting.LineageDefault)
				writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), signedInCreds("own", 29))
				for _, argv := range [][]string{{"switch", "2"}, back} {
					if code, out, msg := runHuman(t, argv...); code != 0 || liveSlot(sw) != argv[1] {
						t.Fatalf("%v: %d %s %s", argv, code, out, msg)
					}
				}
				if live := defaultLive(t, sw); !strings.Contains(live, "at-own") {
					t.Errorf("the login in use is %s", live)
				}
				if got := loginStatus(t, dashboardState(t, sw), "1", reporting.LineageDefault); got == reporting.LoginSignInAgain {
					t.Error("the row still asks for a sign-in")
				}
			})
		}
	})
}

// A swap puts another account under an entry's number: the entry holds neither.
func TestAnEntryIsNotTheOtherAccountsAfterASwap(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for store, argv := range map[string][]string{reporting.LineageDefault: {"switch", "2"}, reporting.LineageFable: {"switch", "--store", "fable", "2"}} {
			for _, force := range []bool{false, true} {
				if store == reporting.LineageFable && force {
					continue
				}
				t.Run(fmt.Sprintf("%s store, forced %v", store, force), func(t *testing.T) {
					sw, _ := (fableTickFixture{def: "1", live: "1", off: off, logins: []string{"1", "2", "3"},
						usage: map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {50, 20, 30}}}).build(t)
					scope, dir := sw.Store, filepath.Join(sw.Home, ".claude")
					if store == reporting.LineageFable {
						scope = scope.ForFable()
						dir = scope.ProfileDir()
					}
					rejected, _ := scope.ReadAccountCredentials("2", fableEmail("2"))
					enterLogin(t, scope, "2", oauth.ErrInvalidGrant)
					writeFile(t, filepath.Join(dir, ".credentials.json"), rejected)
					if _, _, err := sw.SwapAccounts("2", "3"); err != nil {
						t.Fatal(err)
					}
					if got := loginStatus(t, dashboardState(t, sw), "2", store); got == reporting.LoginSignInAgain {
						t.Error("the row of the account now numbered 2 asks for a sign-in")
					}
					if force {
						argv = append(slices.Clone(argv), "--force")
					}
					if code, out, msg := runHuman(t, argv...); code != 0 {
						t.Errorf("%v: %d %s %s", argv, code, out, msg)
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

// `tycswap switch` adds a login in use that no account holds while it holds the
// state lock: the entry an account of that number left goes there too.
func TestASwitchThatAddsTheLoginInUseClearsItsRejection(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for reason, left := range map[string]bool{oauth.ErrInvalidGrant: false, autoswitch.IdentityConflict: true} {
			t.Run(reason, func(t *testing.T) {
				sw, _ := (fableTickFixture{def: "4", off: off, usage: map[string][3]float64{"4": {10, 20, 30}}}).build(t)
				creds, err := sw.ReadAccountCredentials("4", fableEmail("4"))
				if err != nil || creds == "" {
					t.Fatalf("no stored login of account 4: %v", err)
				}
				if err := sw.RemoveAccount("4", true); err != nil {
					t.Fatal(err)
				}
				// As a run that judged the account while it was removed leaves it.
				if err := autoswitch.Quarantine(sw.StatePath(), sw.Clk, "4", fableEmail("4"), reason, creds, func(autoswitch.Event) {}); err != nil {
					t.Fatal(err)
				}
				if code, out, msg := runHuman(t, "switch"); code != 0 || !strings.Contains(out, "automatically added as Account-4") {
					t.Fatalf("switch: %d %s %s", code, out, msg)
				}
				if e, ok := entryOf(sw.Store, "4"); ok != left {
					t.Errorf("entry %+v, %v, want it left = %v", e, ok, left)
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

// refused runs argv, expects a refusal that names command, and checks that no
// store changed.
func refused(t *testing.T, sw *core.Switcher, command string, argv ...string) {
	t.Helper()
	files := func() string {
		selected, _ := store.SelectedMythosDigest(sw.BackupDir())
		return strings.Join([]string{defaultLive(t, sw), storeLive(t, sw), selected, readOrAbsent(t, sw.SequenceFile),
			readOrAbsent(t, filepath.Join(sw.Home, ".claude.json")), readOrAbsent(t, sw.StatePath()), readOrAbsent(t, fableStatePath(sw))}, "\n")
	}
	before := files()
	code, out, msg := runHuman(t, argv...)
	if code == 0 || !strings.Contains(out+msg, command) {
		t.Errorf("%v: exit %d, output %q, error %q, want %q named", argv, code, out, msg, command)
	}
	if files() != before {
		t.Errorf("%v changed a store", argv)
	}
}

// A switch by hand to a named account takes no login its own signals call
// rejected, and none past its end date.
func TestAHandSwitchTakesNoRejectedLogin(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		for name, reject := range signInReasons {
			t.Run("default login, "+name, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				reject(t, sw, "2")
				for _, argv := range [][]string{{"switch", "2"}, {"switch", "2", "--force"}, {"switch", "2", "--json"}} {
					refused(t, sw, "tycswap login 2 --lineage default", argv...)
				}
				if status, body := serveFableDashboard(t, sw).call(http.MethodPost, "/api/switch/claude:2?force=1"); status < 400 || !strings.Contains(string(body), "tycswap login 2 --lineage default") {
					t.Errorf("dashboard switch: %d %s", status, body)
				}
			})
			t.Run("the account in use, "+name, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				reject(t, sw, "1")
				if code, out, msg := runHuman(t, "switch", "1"); code != 0 || !strings.Contains(out, "Already on") ||
					!strings.Contains(out, "tycswap login 1 --lineage default") || strings.Contains(out, "--force") {
					t.Errorf("switch 1: %d %q %q", code, out, msg)
				}
				var answer struct{ Reason, Message string }
				if code, out, msg := runHuman(t, "switch", "1", "--json"); code != 0 || json.Unmarshal([]byte(out), &answer) != nil ||
					answer.Reason != "already-active" || !strings.Contains(answer.Message, "tycswap login 1 --lineage default") {
					t.Errorf("switch 1 --json: %d %q %q", code, out, msg)
				}
				refused(t, sw, "tycswap login 1 --lineage default", "switch", "1", "--force")
			})
			t.Run("the account in use whose config names another, "+name, func(t *testing.T) {
				sw := withdrawalFixtureAuto(t, off)
				reject(t, sw, "1")
				config := filepath.Join(sw.Home, ".claude.json")
				writeFile(t, config, `{"oauthAccount":{"emailAddress":"`+fableEmail("3")+`","organizationUuid":""}}`)
				if code, out, msg := runHuman(t, "switch", "1"); code != 0 || !strings.Contains(readOrAbsent(t, config), fableEmail("1")) {
					t.Errorf("switch 1: %d %q %q, config %s", code, out, msg, readOrAbsent(t, config))
				}
			})
		}
		t.Run("the account in use, its login works", func(t *testing.T) {
			withdrawalFixtureAuto(t, off)
			if code, out, msg := runHuman(t, "switch", "1", "--json"); code != 0 || !strings.Contains(out, `"Already on Account-1 (`+fableEmail("1")+`)"`) {
				t.Errorf("switch 1 --json: %d %q %q", code, out, msg)
			}
		})
		t.Run("the login file in use holds no tokens", func(t *testing.T) {
			sw := withdrawalFixtureAuto(t, off)
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
			if code, out, msg := runHuman(t, "switch", "1", "--force"); code != 0 || !strings.Contains(defaultLive(t, sw), "at-d1") {
				t.Errorf("switch 1 --force: %d %q %q, live %s", code, out, msg, defaultLive(t, sw))
			}
		})
		t.Run("an identity conflict", func(t *testing.T) {
			sw := withdrawalFixtureAuto(t, off)
			enterLogin(t, sw.Store, "2", autoswitch.IdentityConflict)
			if code, out, msg := runHuman(t, "switch", "2"); code != 0 || liveSlot(sw) != "2" {
				t.Errorf("switch 2: %d %q %q", code, out, msg)
			}
		})
		t.Run("Fable store", func(t *testing.T) {
			sw := withdrawalFixtureAuto(t, off)
			enterLogin(t, sw.Store.ForFable(), "3", oauth.ErrInvalidGrant)
			for _, argv := range [][]string{{"switch", "--store", "fable", "3"}, {"switch", "--store", "fable", "--if-idle", "3"}} {
				refused(t, sw, "tycswap login 3 --lineage fable", argv...)
			}
			enterLogin(t, sw.Store.ForFable(), "1", oauth.ErrInvalidGrant)
			if code, out, msg := runHuman(t, "switch", "--store", "fable", "1"); code != 0 {
				t.Errorf("the account in use: %d %q %q", code, out, msg)
			}
		})
		t.Run("Mythos login", func(t *testing.T) {
			sw, _, to := mythosTickFixture(t, 10, 20, off)
			writeFile(t, filepath.Join(to, ".credentials.json"), wipedLogin)
			num := "3"
			refused(t, sw, "tycswap login "+num+" --lineage mythos", "switch", "--store", "mythos", num)
			setRecord(t, sw, num, "disabled", true)
			refused(t, sw, "is disabled", "switch", "--store", "mythos", num)
		})
	})
}

// The dashboard row's default login reads rejected exactly where the switch by
// hand is refused, or ended where the end date refuses it: not for an empty
// login file in use, nor for one in use that ended while the saved one did not.
func TestTheRowSaysWhereAHandSwitchIsRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		num     string
		set     func(t *testing.T, sw *core.Switcher)
		refused bool
		ended   bool
	}{
		"nothing against it":   {"2", func(*testing.T, *core.Switcher) {}, false, false},
		"a strike":             {"2", func(t *testing.T, sw *core.Switcher) { strikeLogin(t, sw, "2") }, true, false},
		"an entry":             {"2", func(t *testing.T, sw *core.Switcher) { enterLogin(t, sw.Store, "2", oauth.ErrInvalidGrant) }, true, false},
		"an identity conflict": {"2", func(t *testing.T, sw *core.Switcher) { enterLogin(t, sw.Store, "2", autoswitch.IdentityConflict) }, false, false},
		"past its end date":    {"2", func(t *testing.T, sw *core.Switcher) { endedLogin(t, sw, "2") }, true, true},
		"in use, a strike":     {"1", func(t *testing.T, sw *core.Switcher) { strikeLogin(t, sw, "1") }, true, false},
		"in use, an empty file": {"1", func(t *testing.T, sw *core.Switcher) {
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
		}, false, false},
		"in use, past its end date": {"1", func(t *testing.T, sw *core.Switcher) { endedLogin(t, sw, "1") }, true, true},
		"in use, its login file alone past its end date": {"1", func(t *testing.T, sw *core.Switcher) {
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), endingAt(readStored(t, sw.Store, "1"), sw.Clk.Now()))
		}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			sw := withdrawalFixture(t)
			tc.set(t, sw)
			for _, row := range dashboardState(t, sw).Accounts {
				if row["key"] == "claude:"+tc.num {
					if login := row["logins"].(map[string]any)["default"].(map[string]any); login["rejected"] != (tc.refused && !tc.ended) || login["ended"] != tc.ended {
						t.Errorf("the row says %v", login)
					}
				}
			}
			if code, out, msg := runHuman(t, "switch", tc.num, "--force"); (code != 0) != tc.refused {
				t.Errorf("switch %s --force: %d %s %s", tc.num, code, out, msg)
			}
		})
	}
}

// An auto-switch run is no switch by hand: its own reads decide.
func TestARunIsNotRefusedAsAHandSwitch(t *testing.T) {
	sw := withdrawalFixture(t)
	strikeLogin(t, sw, "2")
	if _, err := sw.EngineSwitchTo("2", true); err != nil {
		t.Errorf("EngineSwitchTo: %v", err)
	}
	enterLogin(t, sw.Store.ForFable(), "3", oauth.ErrInvalidGrant)
	if _, err := sw.EngineSwitchFable("3", true); err != nil {
		t.Errorf("EngineSwitchFable: %v", err)
	}
}

// A switch by hand that chooses its target skips a login that needs a sign-in
// and says so.
func TestAChoosingSwitchSkipsARejectedLogin(t *testing.T) {
	const line = " Account-2 (needs a sign-in: tycswap login 2 --lineage default)"
	usage := map[string][3]float64{"1": {90, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {50, 20, 30}}
	for name, reject := range signInReasons {
		t.Run(name, func(t *testing.T) {
			for title, argv := range map[string][]string{
				"next in order":  {"switch"},
				"best":           {"switch", "--strategy", "best"},
				"next-available": {"switch", "--strategy", "next-available"},
			} {
				for _, noLogin := range []bool{false, true} {
					for _, inJSON := range []bool{false, true} {
						name := title
						if noLogin {
							name += ", no login in use"
						}
						if inJSON {
							name += ", JSON"
						}
						t.Run(name, func(t *testing.T) {
							sw, _ := (fableTickFixture{def: "1", off: true, usage: usage}).build(t)
							if noLogin {
								// The account last in use is the one taken again.
								if _, err := sw.SwitchTo("2", true); err != nil {
									t.Fatal(err)
								}
								if err := sw.Store.Creds.ClearActive(); err != nil {
									t.Fatal(err)
								}
								writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{}`)
								setRecord(t, sw, "1", "disabled", true)
							}
							reject(t, sw, "2")
							args := argv
							want := "Skipping" + line
							if inJSON {
								args, want = append(slices.Clone(argv), "--json"), "Skipped"+line
							}
							code, out, msg := runHuman(t, args...)
							if code != 0 || liveSlot(sw) != "3" {
								t.Fatalf("exit %d %s %s; the default login is on %q, want 3", code, out, msg, liveSlot(sw))
							}
							if strings.Count(out, want) != 1 {
								t.Errorf("output %q, want %q in it once", out, want)
							}
						})
					}
				}
			}
			t.Run("no other login is left", func(t *testing.T) {
				for _, strategy := range [][]string{nil, {"--strategy", "best"}, {"--strategy", "next-available"}} {
					for _, inJSON := range []bool{false, true} {
						sw, _ := (fableTickFixture{def: "1", off: true, usage: usage}).build(t)
						for _, num := range []string{"2", "3", "4"} {
							reject(t, sw, num)
						}
						argv, want := append([]string{"switch"}, strategy...), "No other account in rotation has a working login. Sign one in again with: tycswap login"
						if inJSON {
							argv, want = append(argv, "--json"), `"message": "`+want+`"`
						}
						code, out, msg := runHuman(t, argv...)
						if code != 0 || liveSlot(sw) != "1" || !strings.Contains(out, want) || strings.Contains(out, "--add-account") {
							t.Errorf("%v: exit %d %q %q, want %q", argv, code, out, msg, want)
						}
					}
				}
			})
			t.Run("the others are at their limit", func(t *testing.T) {
				spent := map[string][3]float64{"1": {90, 20, 30}, "2": {1, 2, 3}, "3": {100, 20, 30}, "4": {100, 20, 30}}
				for _, strategy := range []string{"best", "next-available"} {
					for _, inJSON := range []bool{false, true} {
						sw, _ := (fableTickFixture{def: "1", off: true, usage: spent}).build(t)
						reject(t, sw, "2")
						argv, said := []string{"switch", "--strategy", strategy}, ""
						if inJSON {
							argv = append(argv, "--json")
						}
						code, out, msg := runHuman(t, argv...)
						if inJSON {
							var answer struct{ Warnings []string }
							if err := json.Unmarshal([]byte(out), &answer); err != nil {
								t.Fatal(err)
							}
							said = strings.Join(answer.Warnings, "\n")
						} else {
							said = strings.ReplaceAll(out, "Skipping", "Skipped")
						}
						if code != 0 || liveSlot(sw) != "1" || strings.Count(said, "Skipped"+line) != 1 {
							t.Errorf("%v: exit %d %q %q", argv, code, out, msg)
						}
					}
				}
			})
			t.Run("no login is left", func(t *testing.T) {
				sw, _ := (fableTickFixture{def: "1", off: true, usage: usage}).build(t)
				if err := sw.Store.Creds.ClearActive(); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{}`)
				for _, num := range []string{"1", "2", "3", "4"} {
					reject(t, sw, num)
				}
				refused(t, sw, "No account in rotation has a working login. Sign one in again with: tycswap login", "switch")
			})
		})
	}
}
