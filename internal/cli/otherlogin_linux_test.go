//go:build linux

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// usageServer answers every usage request with 5h 11, 7d 22 and Fable 33 %,
// except the tokens in errs, and keeps the tokens it was asked with.
type usageServer struct {
	mu     sync.Mutex
	tokens []string
	errs   map[string]error
}

func serveUsage(sw *core.Switcher, errs map[string]error) *usageServer {
	u := &usageServer{errs: errs}
	sw.Store.OAuth.(*oauth.FakeClient).UsageFn = func(_ context.Context, token string) (map[string]any, error) {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.tokens = append(u.tokens, token)
		if err := u.errs[token]; err != nil {
			return nil, err
		}
		reset := sw.Clk.Now().Add(4 * time.Hour).UTC().Format(time.RFC3339)
		return map[string]any{"five_hour": map[string]any{"utilization": 11.0, "resets_at": reset},
			"seven_day": map[string]any{"utilization": 22.0, "resets_at": reset},
			"limits": []any{map[string]any{"kind": "weekly_scoped", "group": "weekly", "percent": 33.0, "resets_at": reset,
				"scope": map[string]any{"model": map[string]any{"display_name": "Fable"}}}}}, nil
	}
	return u
}

func (u *usageServer) asked(token string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(u.tokens), func(t string) bool { return t != token }))
}

// ageUsage makes num's cached usage due and its failure's backoff over.
func ageUsage(t *testing.T, sw *core.Switcher, nums ...string) {
	t.Helper()
	path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	var table struct {
		SchemaVersion int                       `json:"schemaVersion"`
		Accounts      map[string]map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &table); err != nil {
		t.Fatal(err)
	}
	now := clock.Seconds(sw.Clk)
	for _, num := range nums {
		row := table.Accounts[num]
		row["fetchedAt"], row["nextPollAt"], row["lastAttemptAt"], row["backoffUntil"] = now-1200, now-600, now-600, nil
	}
	raw, _ := json.Marshal(table)
	writeFile(t, path, string(raw))
}

func rowOf(sw *core.Switcher, num string) usage.UsageEntry {
	return sw.Usage.Entries(map[string]usage.Identity{num: {Email: fableEmail(num)}})[num]
}

func freshRead(t *testing.T, sw *core.Switcher, num string) {
	t.Helper()
	e := rowOf(sw, num)
	if e.FetchedAt == nil || *e.FetchedAt != clock.Seconds(sw.Clk) {
		t.Errorf("the usage of account %s was not read: %+v", num, e)
	}
	if e.AuthDeadStrikes != 1 {
		t.Errorf("%d strikes of the default login, want the one it had", e.AuthDeadStrikes)
	}
}

func autoOnce(t *testing.T, want int) string {
	t.Helper()
	code, out, msg := runCodex(t, "", "auto", "--once", "--json")
	if code != want {
		t.Fatalf("exit %d, want %d: %s %s", code, want, out, msg)
	}
	return out
}

func TestTheFableStoreStaysOnAnAccountWithARejectedDefaultLogin(t *testing.T) {
	sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1", "2"},
		usage: map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	server := serveUsage(sw, nil)
	strikeLogin(t, sw, "1")
	for run := 1; run <= 4; run++ {
		ageUsage(t, sw, "1")
		autoOnce(t, 2)
		if got := storeLive(t, sw); !strings.Contains(got, "at-f1") {
			t.Fatalf("run %d: the Fable store holds %s", run, got)
		}
		freshRead(t, sw, "1")
	}
	if server.asked("at-f1") != 4 || server.asked("at-d1") != 0 {
		t.Errorf("asked with %v", server.tokens)
	}
}

func TestAFableTargetWithARejectedDefaultLogin(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		fx := fableTickFixture{def: "4", live: "1", logins: []string{"1", "2"}, off: off,
			usage: map[string][3]float64{"1": {10, 20, 100}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}
		for name, move := range map[string]func(t *testing.T, sw *core.Switcher){
			"auto-switch run": func(t *testing.T, _ *core.Switcher) {
				if !off {
					autoOnce(t, 0)
				}
			},
			"withdrawal": func(t *testing.T, sw *core.Switcher) {
				if err := sw.SetAccountDisabled("1", true); err != nil {
					t.Fatal(err)
				}
			},
		} {
			if off && name == "auto-switch run" {
				continue
			}
			for signal, reject := range signInReasons {
				t.Run(name+", "+signal, func(t *testing.T) {
					sw, _ := fx.build(t)
					serveUsage(sw, nil)
					reject(t, sw, "2")
					move(t, sw)
					if got := storeLive(t, sw); !strings.Contains(got, "at-f2") {
						t.Errorf("the Fable store holds %s, want account 2's login", got)
					}
				})
			}
		}
	})
}

// mythosOnly is the Mythos login in use on account 2, whose default login is
// rejected and which holds no Fable login.
func mythosOnly(t *testing.T, off bool) (*core.Switcher, *usageServer, string) {
	t.Helper()
	sw, from, _ := mythosTickFixture(t, 30, 20, off)
	writeFile(t, filepath.Join(from, ".credentials.json"), fableLoginOf("m2", farExpiry))
	if err := store.SelectMythosLogin(sw.BackupDir(), from); err != nil {
		t.Fatal(err)
	}
	strikeLogin(t, sw, "2")
	ageUsage(t, sw, "2")
	return sw, serveUsage(sw, nil), from
}

func TestTheMythosLoginReadsTheUsageOfARejectedDefaultLogin(t *testing.T) {
	t.Run("its token is good", func(t *testing.T) {
		sw, server, from := mythosOnly(t, false)
		link := bindTickSession(t, sw, tickSessionA, mythosFamily, from)
		autoOnce(t, 2)
		freshRead(t, sw, "2")
		if server.asked("at-fm2") != 1 || server.asked("at-d2") != 0 {
			t.Errorf("asked with %v", server.tokens)
		}
		requireLinkTarget(t, link, from)
		next, err := chooseMythosLogin(sw.Store, mythosFamily, mythosLoginRequest{bound: filepath.Base(from)}, settings.Load(sw.BackupDir()))
		if err != nil || next.number != "2" {
			t.Errorf("target %+v, %v, want account 2", next, err)
		}
	})
	t.Run("the better of two targets", func(t *testing.T) {
		sw, _, from := mythosOnly(t, false)
		writeTickUsage(t, sw, map[string][3]float64{"2": {5, 15, 30}, "3": {5, 15, 90}})
		strikeLogin(t, sw, "2")
		ageUsage(t, sw, "2")
		autoOnce(t, 2)
		freshRead(t, sw, "2")
		set := settings.Load(sw.BackupDir())
		set.Strategy = "best"
		next, err := chooseMythosLogin(sw.Store, mythosFamily, mythosLoginRequest{}, set)
		if err != nil || next.number != "2" || next.dir != from {
			t.Errorf("target %+v, %v, want account 2", next, err)
		}
	})
	t.Run("its token expired", func(t *testing.T) {
		_, server, from := mythosOnly(t, false)
		writeFile(t, filepath.Join(from, ".credentials.json"), fableLoginOf("m2", 1000))
		autoOnce(t, 2)
		if server.asked("at-fm2") != 0 || server.asked("at-d2") != 0 {
			t.Errorf("asked with %v", server.tokens)
		}
	})
	t.Run("a refusal records nothing", func(t *testing.T) {
		sw, server, from := mythosOnly(t, false)
		server.errs = map[string]error{"at-fm2": &oauth.HTTPError{Code: 401}}
		autoOnce(t, 2)
		if server.asked("at-fm2") != 1 || rowOf(sw, "2").AuthDeadStrikes != 1 {
			t.Errorf("asked with %v, row %+v", server.tokens, rowOf(sw, "2"))
		}
		if _, ok := entryOf(sw.Store.ForFable(), "2"); ok || !strings.Contains(readOrAbsent(t, filepath.Join(from, ".credentials.json")), "at-fm2") {
			t.Error("the refusal was recorded")
		}
	})
	t.Run("another account signed in there", func(t *testing.T) {
		_, server, from := mythosOnly(t, false)
		writeFile(t, filepath.Join(from, ".claude.json"), `{"oauthAccount":{"emailAddress":"`+fableEmail("3")+`","organizationUuid":""}}`)
		autoOnce(t, 2)
		if server.asked("at-fm2") != 0 {
			t.Errorf("asked with %v", server.tokens)
		}
	})
	t.Run("auto-switch off", func(t *testing.T) {
		sw, server, _ := mythosOnly(t, true)
		autoOnce(t, 2)
		if len(server.tokens) != 0 {
			t.Errorf("asked with %v", server.tokens)
		}
		if code, out, msg := runHuman(t, "list"); code != 0 || server.asked("at-fm2") != 1 {
			t.Errorf("list: %d %s %s, asked with %v", code, out, msg, server.tokens)
		}
		freshRead(t, sw, "2")
	})
}

// A scheduled run reads one account no store's own run reads, and an error
// of that read stops neither the Fable store's run nor the Mythos one.
func TestAScheduledRunReadsOneRejectedAccount(t *testing.T) {
	sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"},
		usage: map[string][3]float64{"1": {10, 20, 100}, "2": {10, 20, 30}, "3": {1, 2, 3}, "4": {10, 20, 30}}}).build(t)
	server := serveUsage(sw, map[string]error{"at-f2": &oauth.HTTPError{Code: 500}})
	logins := map[string]string{}
	for _, num := range []string{"1", "3"} {
		if err := sw.SetForced(num, "mythos", true); err != nil {
			t.Fatal(err)
		}
		logins[num] = store.MythosLoginDir(sw.BackupDir(), fableEmail(num), "")
		writeFile(t, filepath.Join(logins[num], ".credentials.json"), fableLoginOf("m"+num, farExpiry))
	}
	link := bindTickSession(t, sw, tickSessionA, mythosFamily, logins["1"])
	strikeLogin(t, sw, "2")
	ageUsage(t, sw, "2")
	autoOnce(t, 0)
	if server.asked("at-f2") != 1 || rowOf(sw, "2").LastError != "http-500" {
		t.Errorf("asked with %v, row %+v", server.tokens, rowOf(sw, "2"))
	}
	requireLinkTarget(t, link, logins["3"])
	if got := storeLive(t, sw); !strings.Contains(got, "at-f3") {
		t.Errorf("the Fable store holds %s, want account 3's login", got)
	}
}

func TestTheDefaultLoginInUseStaysRejectedWhileItsUsageIsRead(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", logins: []string{"1"},
		usage: map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	server := serveUsage(sw, nil)
	strikeLogin(t, sw, "1")
	for run := 1; liveSlot(sw) == "1"; run++ {
		if run > 3 {
			t.Fatalf("the default login is still on account 1 after %d runs", run-1)
		}
		ageUsage(t, sw, "1")
		runCodex(t, "", "auto", "--once", "--json")
		if run == 1 {
			freshRead(t, sw, "1")
		}
	}
	if server.asked("at-f1") == 0 || server.asked("at-d1") != 0 || liveSlot(sw) != "2" {
		t.Errorf("asked with %v, the default login is on %s", server.tokens, liveSlot(sw))
	}
}

func TestARejectedFableLoginIsEnteredByTheUsageRead(t *testing.T) {
	for title, live := range map[string]string{"stored": "", "in the Fable store": "2"} {
		t.Run(title, func(t *testing.T) {
			sw, asked := (fableTickFixture{def: "4", live: live, logins: []string{"1", "2"}, off: true,
				usage:   map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}},
				refresh: func(string) oauth.RefreshOutcome { return oauth.RefreshOutcome{Error: oauth.ErrInvalidGrant} }}).build(t)
			server := serveUsage(sw, map[string]error{"at-f2": &oauth.HTTPError{Code: 401}})
			strikeLogin(t, sw, "2")
			ageUsage(t, sw, "2")
			if code, out, msg := runHuman(t, "list"); code != 0 {
				t.Fatalf("list: %d %s %s", code, out, msg)
			}
			if server.asked("at-f2") != 1 || len(asked.all()) != 1 {
				t.Fatalf("asked with %v, refreshed %v", server.tokens, asked.all())
			}
			if e, ok := entryOf(sw.Store.ForFable(), "2"); !ok || e.Reason != oauth.ErrInvalidGrant || e.Email != fableEmail("2") {
				t.Errorf("Fable entry %+v, %v", e, ok)
			}
			if log := readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")); strings.Count(log, "WARNING - The Fable login of account 2 was rejected while it read the account's usage: tycswap login 2 --lineage fable") != 1 {
				t.Errorf("the log does not name the account once: %s", log)
			}
			if _, ok := entryOf(sw.Store, "2"); ok || strikesOf(sw, "2") != 1 {
				t.Errorf("default entry %v, %d strikes", ok, strikesOf(sw, "2"))
			}
			// The Mythos login is asked while the Fable login is rejected.
			writeFile(t, filepath.Join(store.MythosLoginDir(sw.BackupDir(), fableEmail("2"), ""), ".credentials.json"), fableLoginOf("m2", farExpiry))
			ageUsage(t, sw, "2")
			runHuman(t, "list")
			if server.asked("at-f2") != 1 || server.asked("at-fm2") != 1 {
				t.Errorf("asked with %v", server.tokens)
			}
			freshRead(t, sw, "2")
		})
	}
}

// A Fable login refreshed first and rejected then is out with that read: the
// entry names the refreshed login, not the one it replaced.
func TestAFableLoginRejectedAfterItsRefreshIsEntered(t *testing.T) {
	for title, live := range map[string]string{"stored": "", "in the Fable store": "2"} {
		t.Run(title, func(t *testing.T) {
			refreshes := 0
			sw, _ := (fableTickFixture{def: "4", live: live, logins: []string{"1", "2"}, off: true,
				usage: map[string][3]float64{"2": {1, 2, 3}},
				refresh: func(string) oauth.RefreshOutcome {
					if refreshes++; refreshes == 1 {
						return oauth.RefreshOutcome{Credentials: fableLoginOf("9", farExpiry)}
					}
					return oauth.RefreshOutcome{Error: oauth.ErrInvalidGrant}
				}}).build(t)
			expired := fableLoginOf("2", 1000)
			if err := sw.Store.ForFable().WriteAccountCredentials("2", fableEmail("2"), expired); err != nil {
				t.Fatal(err)
			}
			if live != "" {
				writeFile(t, filepath.Join(sw.Store.ForFable().ProfileDir(), ".credentials.json"), expired)
			}
			serveUsage(sw, map[string]error{"at-f9": &oauth.HTTPError{Code: 401}})
			strikeLogin(t, sw, "2")
			ageUsage(t, sw, "2")
			if code, out, msg := runHuman(t, "list"); code != 0 || refreshes != 2 {
				t.Fatalf("list: %d %s %s after %d refreshes", code, out, msg, refreshes)
			}
			data, _ := sw.ReadSequence()
			if !sw.Store.LoginHealth(data, reporting.LineageFable)["2"].Rejected() {
				t.Error("the Fable login still counts as working")
			}
		})
	}
}

// The Auto tab's Fable ranking holds the account the next Fable run takes.
func TestTheFableRankingIsTheRuns(t *testing.T) {
	for name, reject := range rejections {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"},
				usage: map[string][3]float64{"1": {10, 20, 100}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
			serveUsage(sw, nil)
			reject(t, sw, "2")
			st := dashboardState(t, sw)
			if st.Auto.Fable == nil || !slices.Equal(st.Auto.Fable.Ranking, []string{"2", "3"}) {
				t.Errorf("Fable ranking %+v, want 2 before 3", st.Auto.Fable)
			}
			if slices.Contains(st.Auto.Ranking, "2") {
				t.Errorf("the default login's ranking %v holds account 2", st.Auto.Ranking)
			}
			autoOnce(t, 0)
			if got := storeLive(t, sw); !strings.Contains(got, "at-f2") {
				t.Errorf("the run took %s, want the ranking's first", got)
			}
		})
	}
}

// Where the Fable login reads the usage, the run and the JSON still say why the
// default login's is unknown; the Fable run says nothing of it.
func TestTheDefaultLoginsReasonStandsBesideAnotherLoginsRead(t *testing.T) {
	for reason, reject := range map[string]func(t *testing.T, sw *core.Switcher){
		"re-login needed": func(t *testing.T, sw *core.Switcher) { strikeLogin(t, sw, "1") },
		"no credential in the live store": func(t *testing.T, sw *core.Switcher) {
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
		},
	} {
		t.Run(reason, func(t *testing.T) {
			build := func(errs map[string]error) *core.Switcher {
				sw, _ := (fableTickFixture{def: "1", live: "1", logins: []string{"1"},
					usage: map[string][3]float64{"2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
				serveUsage(sw, errs)
				if err := sw.Usage.Record(map[string]usage.FetchRecord{"1": {Error: "http-500"}}, map[string]usage.Identity{"1": {Email: fableEmail("1")}}); err != nil {
					t.Fatal(err)
				}
				reject(t, sw)
				ageUsage(t, sw, "1")
				return sw
			}
			sw := build(nil)
			if row := listed(t, "1"); fmt.Sprint(row["usageRefresh"]) != "map[skipReason:"+reason+"]" || row["usage"] == nil {
				t.Errorf("list --json: %v", row)
			}
			for _, row := range dashboardState(t, sw).Accounts {
				refresh, _ := row["usageRefresh"].(map[string]any)
				if got, _ := refresh["skipReason"].(string); row["key"] == "claude:1" && got != reason {
					t.Errorf("the dashboard row says %q", got)
				}
			}
			build(nil)
			if out := autoOnce(t, 2); !strings.Contains(out, "before failover · "+reason) {
				t.Errorf("the run does not say why: %s", out)
			}
			// The Fable run cannot read the account either, for a reason of its own.
			build(map[string]error{"at-f1": &oauth.HTTPError{Code: 500}})
			if out := autoOnce(t, 2); strings.Count(out, "before failover") != 2 || strings.Count(out, "· "+reason) != 1 {
				t.Errorf("want the reason in the default store's event alone: %s", out)
			}
		})
	}
}

// An expired Fable login is refreshed first, in its own store alone.
func TestTheUsageReadRefreshesAnExpiredFableLogin(t *testing.T) {
	fresh := fableLoginOf("9", farExpiry)
	for title, live := range map[string]string{"stored": "", "in the Fable store": "2"} {
		t.Run(title, func(t *testing.T) {
			sw, asked := (fableTickFixture{def: "4", live: live, logins: []string{"1", "2"}, off: true,
				usage:   map[string][3]float64{"2": {1, 2, 3}},
				refresh: func(string) oauth.RefreshOutcome { return oauth.RefreshOutcome{Credentials: fresh} }}).build(t)
			expired := fableLoginOf("2", 1000)
			if err := sw.Store.ForFable().WriteAccountCredentials("2", fableEmail("2"), expired); err != nil {
				t.Fatal(err)
			}
			if live != "" {
				writeFile(t, filepath.Join(sw.Store.ForFable().ProfileDir(), ".credentials.json"), expired)
			}
			server := serveUsage(sw, nil)
			strikeLogin(t, sw, "2")
			ageUsage(t, sw, "2")
			before, stored := defaultLive(t, sw), readStored(t, sw.Store, "2")
			runHuman(t, "list")
			if server.asked("at-f9") != 1 || len(asked.all()) != 1 {
				t.Fatalf("asked with %v, refreshed %v", server.tokens, asked.all())
			}
			if got := readStored(t, sw.Store.ForFable(), "2"); !strings.Contains(got, "at-f9") {
				t.Errorf("stored Fable login %s", got)
			}
			if live != "" && !strings.Contains(storeLive(t, sw), "at-f9") {
				t.Errorf("the Fable store holds %s", storeLive(t, sw))
			}
			if defaultLive(t, sw) != before || readStored(t, sw.Store, "2") != stored {
				t.Error("a default login changed")
			}
			freshRead(t, sw, "2")
		})
	}
}

func readStored(t *testing.T, scope *store.Store, num string) string {
	t.Helper()
	creds, err := scope.ReadAccountCredentials(num, fableEmail(num))
	if err != nil {
		t.Fatal(err)
	}
	return creds
}

// Without another login, and for an identity conflict of the Fable login, a
// rejected default login's usage is not read.
func TestNoOtherLoginReadsNoUsage(t *testing.T) {
	for title, prepare := range map[string]func(t *testing.T, sw *core.Switcher){
		"no other login": func(*testing.T, *core.Switcher) {},
		"the Fable login is another account's": func(t *testing.T, sw *core.Switcher) {
			f := sw.Store.ForFable()
			if err := f.WriteAccountCredentials("3", fableEmail("3"), fableLoginOf("3", farExpiry)); err != nil {
				t.Fatal(err)
			}
			enterLogin(t, f, "3", "identity-conflict")
		},
	} {
		t.Run(title, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "3", logins: []string{"1"}, off: true,
				usage: map[string][3]float64{"3": {10, 20, 30}}}).build(t)
			prepare(t, sw)
			server := serveUsage(sw, nil)
			strikeLogin(t, sw, "3")
			ageUsage(t, sw, "3")
			runHuman(t, "list")
			if slices.ContainsFunc(server.tokens, func(token string) bool { return strings.HasSuffix(token, "3") }) {
				t.Errorf("asked with %v", server.tokens)
			}
			if row := rowOf(sw, "3"); row.SkipReason == "" {
				t.Errorf("no reason recorded: %+v", row)
			}
		})
	}
}

// listed is num's row of list --json.
func listed(t *testing.T, num string) map[string]any {
	t.Helper()
	code, out, msg := runHuman(t, "list", "--json")
	var payload struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || code != 0 {
		t.Fatalf("list --json: %d %v %s", code, err, msg)
	}
	n, _ := strconv.Atoi(num)
	for _, row := range payload.Accounts {
		if row["number"] == float64(n) {
			return row
		}
	}
	t.Fatalf("no row of account %s", num)
	return nil
}

func block(out, start string) string {
	_, rest, _ := strings.Cut(out, start)
	row, _, _ := strings.Cut(rest, "\n\n")
	return row
}

func TestTheListsShowARejectedDefaultLogin(t *testing.T) {
	const remedy = "sign in again: tycswap login 1"
	usage := map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}
	t.Run("only an entry", func(t *testing.T) {
		for title, def := range map[string]string{"in use": "1", "stored": "2"} {
			t.Run(title, func(t *testing.T) {
				sw, _ := (fableTickFixture{def: def, off: true, usage: usage}).build(t)
				enterLogin(t, sw.Store, "1", oauth.ErrInvalidGrant)
				_, out, _ := runHuman(t, "list")
				if row := block(out, "  1: "); !strings.Contains(row, remedy) {
					t.Errorf("list: %s", row)
				}
				if def == "1" {
					if _, out, _ := runHuman(t, "status"); !strings.Contains(out, remedy) {
						t.Errorf("status: %s", out)
					}
				}
			})
		}
	})
	t.Run("a login file without tokens", func(t *testing.T) {
		sw, _ := (fableTickFixture{def: "1", off: true, usage: usage}).build(t)
		writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
		_, out, _ := runHuman(t, "list")
		if row := block(out, "  1: "); !strings.Contains(row, remedy) {
			t.Errorf("list: %s", row)
		}
		if _, out, _ := runHuman(t, "status"); !strings.Contains(out, remedy) {
			t.Errorf("status: %s", out)
		}
		if row := listed(t, "1"); row["usageStatus"] != "no_credentials" {
			t.Errorf("list --json: %v", row)
		}
	})
	t.Run("a login file without tokens beside a Fable login", func(t *testing.T) {
		for title, struck := range map[string]bool{"": false, "struck": true} {
			t.Run(title, func(t *testing.T) {
				sw, _ := (fableTickFixture{def: "1", logins: []string{"1"}, off: true, usage: usage}).build(t)
				writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
				serveUsage(sw, nil)
				if struck {
					strikeLogin(t, sw, "1")
				}
				ageUsage(t, sw, "1")
				if row := listed(t, "1"); row["usageStatus"] != "no_credentials" || row["usage"] == nil {
					t.Errorf("list --json: %v", row)
				}
			})
		}
	})
	t.Run("usage read with the Fable login", func(t *testing.T) {
		sw, _ := (fableTickFixture{def: "1", logins: []string{"1"}, off: true, usage: usage}).build(t)
		serveUsage(sw, nil)
		strikeLogin(t, sw, "1")
		ageUsage(t, sw, "1")
		row := listed(t, "1")
		fetched, _ := row["usage"].(map[string]any)
		five, _ := fetched["fiveHour"].(map[string]any)
		if row["usageStatus"] != "relogin_required" || five["pct"] != 11.0 || row["usageFetchedAt"] == nil {
			t.Errorf("list --json: %v", row)
		}
		_, out, _ := runHuman(t, "list")
		_, status, _ := runHuman(t, "status")
		for name, text := range map[string]string{"list": block(out, "  1: "), "status": status} {
			if !strings.Contains(text, remedy) || !strings.Contains(text, " 11%") || !strings.Contains(text, " 22%") || strings.Contains(text, "last seen") {
				t.Errorf("%s: %s", name, text)
			}
		}
		if active := activeOf(t); active["usageStatus"] != "relogin_required" || active["usage"] == nil {
			t.Errorf("status --json: %v", active)
		}
	})
	t.Run("usage of the login before it was rejected", func(t *testing.T) {
		sw, _ := (fableTickFixture{def: "1", logins: []string{"1"}, off: true, usage: usage}).build(t)
		strikeLogin(t, sw, "1")
		if row := listed(t, "1"); row["usageStatus"] != "relogin_required" || row["usage"] != nil {
			t.Errorf("list --json: %v", row)
		}
	})
}

// A sign-in that only reached its end date still reads usage: the row shows it
// and calls no refresh token dead.
func TestALoginPastItsEndDateIsNotCalledDead(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", off: true, usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}}}).build(t)
	endInUse(t, sw, "1", reporting.LineageDefault)
	if got := loginStatus(t, dashboardState(t, sw), "1", reporting.LineageDefault); got != reporting.LoginSignInAgain {
		t.Fatalf("fixture: the row says %q", got)
	}
	for disabled, remedy := range map[bool]string{false: "tycswap login 1\n", true: "tycswap login 1 --lineage default\n"} {
		setRecord(t, sw, "1", "disabled", disabled)
		_, list, _ := runHuman(t, "list")
		_, status, _ := runHuman(t, "status")
		for name, text := range map[string]string{"list": block(list, "  1: "), "status": status} {
			if strings.Contains(text, "refresh token dead") || !strings.Contains(text, " 10%") || strings.Count(text, "sign-in ended; sign in again: "+remedy) != 1 {
				t.Errorf("disabled %v, %s: %s", disabled, name, text)
			}
		}
	}
}

// The same for an idle account's saved login; a login in use that ends later
// says nothing.
func TestTheListsShowAnEndedDefaultLogin(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", off: true, usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}}}).build(t)
	endedLogin(t, sw, "1")
	endedLogin(t, sw, "2")
	for disabled, remedy := range map[bool]string{false: "tycswap login 2\n", true: "tycswap login 2 --lineage default\n"} {
		setRecord(t, sw, "2", "disabled", disabled)
		_, list, _ := runHuman(t, "list")
		if row := block(list, "  2: "); !strings.Contains(row, "sign-in ended; sign in again: "+remedy) || !strings.Contains(row, " 10%") {
			t.Errorf("disabled %v: %s", disabled, row)
		}
		if login := listed(t, "2")["logins"].(map[string]any)["default"].(map[string]any); login["status"] != reporting.LoginSignInAgain || login["ended"] != true {
			t.Errorf("list --json: %v", login)
		}
	}
	_, list, _ := runHuman(t, "list")
	_, status, _ := runHuman(t, "status")
	if row := block(list, "  1: "); strings.Contains(row, "sign-in ended") || strings.Contains(status, "sign-in ended") {
		t.Errorf("the login in use has not ended: %s\n%s", row, status)
	}
	if login := listed(t, "1")["logins"].(map[string]any)["default"].(map[string]any); login["status"] != reporting.LoginInUse {
		t.Errorf("list --json, the login in use: %v", login)
	}
}

// A Fable session writes its own account into ~/.claude.json: status shows a
// login file without tokens on the account whose login it was.
func TestStatusShowsALoginFileWithoutTokensOnItsAccount(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", live: "3", logins: []string{"3"}, off: true,
		usage: map[string][3]float64{"1": {10, 20, 30}, "3": {10, 20, 30}}}).build(t)
	writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"`+fableEmail("3")+`","organizationUuid":""}}`)
	writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), wipedLogin)
	if _, out, _ := runHuman(t, "status"); !strings.Contains(out, "Account-1 ("+fableEmail("1")) || !strings.Contains(out, "sign in again: tycswap login 1") {
		t.Errorf("status: %s", out)
	}
	if active := activeOf(t); active["number"] != 1.0 || active["email"] != fableEmail("1") || active["usageStatus"] != "no_credentials" {
		t.Errorf("status --json: %v", active)
	}
}

// Where nothing names the owner of the login in use, status shows the account
// of ~/.claude.json.
func TestStatusOfALoginWithoutAKnownOwner(t *testing.T) {
	for name, live := range map[string]string{"a working login": dryCreds("at-own", "rt-own"), "a login file without tokens": wipedLogin} {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "4", live: "3", logins: []string{"3"}, off: true,
				usage: map[string][3]float64{"1": {10, 20, 30}, "3": {10, 20, 30}}}).build(t)
			setRecord(t, sw, "4", "kind", "api_key")
			writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"`+fableEmail("1")+`","organizationUuid":""}}`)
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), live)
			if _, out, _ := runHuman(t, "status"); !strings.Contains(out, "Account-1 (") {
				t.Errorf("status: %s", out)
			}
			if active := activeOf(t); active["number"] != 1.0 {
				t.Errorf("status --json: %v", active)
			}
		})
	}
}

// After /login as another managed account only ~/.claude.json names the login:
// status and list name that account, and its row gets the usage read with it.
func TestStatusAndListNameOneAccountAfterALogin(t *testing.T) {
	for _, first := range []string{"status", "list"} {
		t.Run(first+" first", func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", live: "3", logins: []string{"3"}, off: true,
				usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}, "3": {10, 20, 30}}}).build(t)
			server := serveUsage(sw, nil)
			writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"`+fableEmail("2")+`","organizationUuid":""}}`)
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), dryCreds("at-own", "rt-own"))
			ageUsage(t, sw, "1")
			ageUsage(t, sw, "2")
			if first == "list" {
				listed(t, "2")
			}
			if active := activeOf(t); active["number"] != 2.0 {
				t.Errorf("status --json: %v", active)
			}
			if row := listed(t, "2"); row["active"] != true {
				t.Errorf("list --json: %v", row)
			}
			if server.asked("at-own") != 1 {
				t.Errorf("asked with %v", server.tokens)
			}
			rows := sw.Usage.Entries(map[string]usage.Identity{"1": {Email: fableEmail("1")}, "2": {Email: fableEmail("2")}})
			if pct := rows["2"].LastGood["five_hour"].(map[string]any)["pct"]; pct != 11.0 {
				t.Errorf("row 2 holds %v", rows["2"].LastGood)
			}
		})
	}
}

func activeOf(t *testing.T) map[string]any {
	t.Helper()
	code, out, msg := runHuman(t, "status", "--json")
	var st struct{ Active map[string]any }
	if err := json.Unmarshal([]byte(out), &st); err != nil || code != 0 {
		t.Fatalf("status --json: %d %v %s", code, err, msg)
	}
	return st.Active
}

// An entry can name the stored login while a newer one is in use: that one
// still reads the account's usage. Only a strike stops it.
func TestAnEntryDoesNotStopTheUsageReadOfTheLoginInUse(t *testing.T) {
	for name, struck := range map[string]bool{"an entry": false, "a strike": true} {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", off: true, usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}}}).build(t)
			server := serveUsage(sw, nil)
			enterLogin(t, sw.Store, "1", oauth.ErrInvalidGrant)
			if struck {
				strikeLogin(t, sw, "1")
			}
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), dryCreds("at-newer", "rt-newer"))
			ageUsage(t, sw, "1")
			row, want := listed(t, "1"), "ok"
			if struck {
				want = "relogin_required"
			}
			if row["usageStatus"] != want || (server.asked("at-newer") == 0) != struck {
				t.Errorf("asked with %v, list --json: %v", server.tokens, row)
			}
		})
	}
}

// The Fable store's account needs a sign-in where the store's login file holds
// no tokens, as its row says.
func TestAFableStoreWithoutTokensNeedsASignIn(t *testing.T) {
	sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1", "2"}, off: true,
		usage: map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	if err := sw.Store.RecordFableLive("1", fableLoginOf("1", farExpiry)); err != nil {
		t.Fatal(err)
	}
	needed := func() bool { return slices.Contains(reporting.FableSignInNeeded(sw.Store), "1") }
	if needed() {
		t.Fatal("a working login reads as one to sign in")
	}
	writeFile(t, filepath.Join(paths.FableStoreDir(sw.BackupDir()), ".credentials.json"), wipedLogin)
	if got := loginStatus(t, dashboardState(t, sw), "1", reporting.LineageFable); got != reporting.LoginSignInAgain || !needed() {
		t.Errorf("the row says %q, to sign in: %v", got, reporting.FableSignInNeeded(sw.Store))
	}
}

// The Fable store's line and object give the usage its account's Fable login
// read.
func TestTheFableStoresLineShowsUsageReadWithItsLogin(t *testing.T) {
	sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1"}, off: true,
		usage: map[string][3]float64{"1": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	serveUsage(sw, nil)
	strikeLogin(t, sw, "1")
	ageUsage(t, sw, "1")
	if _, out, _ := runHuman(t, "status"); !strings.Contains(out, "Fable 33%") || !strings.Contains(out, "7d 22%") {
		t.Errorf("status: %s", out)
	}
	if fable := dashboardState(t, sw).Fable; fable["usageStatus"] != "ok" {
		t.Errorf("dashboard: %v", fable)
	}
}

// A start account's room is its account's, whatever became of its default login.
func TestAStartAccountWithARejectedDefaultLoginHasRoom(t *testing.T) {
	sw, _, _ := mythosTickFixture(t, 10, 20, true)
	set, now := settings.Load(sw.BackupDir()), sw.Clk.Now()
	strikeLogin(t, sw, "2")
	if startAtLimit(sw.Store, &set, "2", now) {
		t.Error("account 2 reads at its limit")
	}
	setRecord(t, sw, "3", "disabled", true)
	data, err := sw.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	if line := mythosNoQuota(sw.Store, data, set, "2", "", now); line != "" {
		t.Errorf("the start says %q", line)
	}
}

// A Fable session that leaves a disabled account's Mythos login joins the
// Fable store, whose account has known room although its default login is
// rejected.
func TestAFableSessionJoinsTheStoreOfARejectedDefaultLogin(t *testing.T) {
	forEachAutoSwitch(t, func(t *testing.T, off bool) {
		sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1"}, off: off,
			usage: map[string][3]float64{"1": {10, 20, 30}, "2": {1, 2, 3}, "4": {10, 20, 100}}}).build(t)
		from, _ := addMythosTestLogins(t, sw)
		link := bindTickSession(t, sw, tickSessionA, "fable", from)
		strikeLogin(t, sw, "1")
		if code, out, msg := runHuman(t, "disable", "2"); code != 0 {
			t.Fatalf("disable: %d %s %s", code, out, msg)
		}
		requireLinkTarget(t, link, paths.FableStoreDir(sw.BackupDir()))
	})
}

// The menu's header judges each login in use by itself.
func TestTheMenuShowsTheUsageOfAFableLoginInUse(t *testing.T) {
	sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1"}, off: true,
		usage: map[string][3]float64{"1": {10, 20, 30}, "4": {10, 20, 30}}}).build(t)
	serveUsage(sw, nil)
	strikeLogin(t, sw, "1")
	ageUsage(t, sw, "1")
	lines := menuLiveLogins(sw.AccountsSnapshot(nil).Accounts, sw.Clk.Now())
	if len(lines) != 2 || !strings.HasPrefix(lines[1], "  Fable ") || !strings.Contains(lines[1], "Fable 33%") || strings.Contains(lines[1], "sign in") {
		t.Errorf("header: %q", lines)
	}
}

// `tycswap auto`, with and without --once, reads such an account beside its
// own ticks, not in a dry run and not with auto-switch off.
func TestTheAutoLoopReadsARejectedAccount(t *testing.T) {
	for name, tc := range map[string]struct {
		dryRun, off bool
		want        int
	}{"on": {want: 1}, "dry run": {dryRun: true}, "off": {off: true}} {
		t.Run("once, "+name, func(t *testing.T) {
			sw, server, _ := mythosOnly(t, tc.off)
			merged, quiet := settings.Load(sw.BackupDir()), func(autoswitch.Event) {}
			policy := defaultSessionPolicy(sw.Store, merged, sw.Clk.Now())
			onceTicks(sw, defaultEngine(sw, policy, quiet, tc.dryRun), merged, quiet, tc.dryRun)
			if server.asked("at-fm2") != tc.want {
				t.Errorf("asked with %v", server.tokens)
			}
		})
		t.Run(name, func(t *testing.T) {
			sw, server, _ := mythosOnly(t, tc.off)
			autoSideRound(context.Background(), sw, settings.Load(sw.BackupDir()), func(autoswitch.Event) {}, tc.dryRun, false, func(context.Context) {})
			if server.asked("at-fm2") != tc.want {
				t.Errorf("asked with %v", server.tokens)
			}
		})
	}
}

// A Mythos login whose token expired does not keep the read from the next
// account, and a disabled account is not read.
func TestAScheduledRunPassesAccountsItCannotRead(t *testing.T) {
	for name, block := range map[string]func(t *testing.T, sw *core.Switcher, from string){
		"expired": func(t *testing.T, _ *core.Switcher, from string) {
			writeFile(t, filepath.Join(from, ".credentials.json"), fableLoginOf("m2", 1000))
		},
		"disabled": func(t *testing.T, sw *core.Switcher, _ string) { setRecord(t, sw, "2", "disabled", true) },
	} {
		t.Run(name, func(t *testing.T) {
			sw, from, to := mythosTickFixture(t, 30, 20, false)
			writeFile(t, filepath.Join(from, ".credentials.json"), fableLoginOf("m2", farExpiry))
			writeFile(t, filepath.Join(to, ".credentials.json"), fableLoginOf("m3", farExpiry))
			strikeLogin(t, sw, "2")
			strikeLogin(t, sw, "3")
			ageUsage(t, sw, "2", "3")
			block(t, sw, from)
			server := serveUsage(sw, nil)
			reporting.ReadRejectedAccount(sw.Store)
			if len(server.tokens) != 1 || server.tokens[0] != "at-fm3" {
				t.Errorf("asked with %v, want account 3's Mythos login alone", server.tokens)
			}
		})
	}
}

// The pass in which the server rejects the default login already tells the
// Fable store's readers that another login reads the account.
func TestTheRejectingPassLeavesTheFableStoreItsReading(t *testing.T) {
	sw, _ := (fableTickFixture{def: "4", live: "1", logins: []string{"1"}, off: true,
		usage:   map[string][3]float64{"1": {10, 20, 30}, "4": {10, 20, 30}},
		refresh: func(string) oauth.RefreshOutcome { return oauth.RefreshOutcome{Error: oauth.ErrInvalidGrant} }}).build(t)
	ageUsage(t, sw, "1")
	serveUsage(sw, map[string]error{"at-d1": &oauth.HTTPError{Code: 401}})
	entry := sw.UsageEntriesByAccount(map[string]bool{"1": true})["1"]
	if entry.Sentinel != jsonout.UsageReloginRequired || !entry.TokenDead() || entry.AccountReading().Sentinel != "" || entry.AccountReading().TokenDead() {
		t.Errorf("entry %+v", entry)
	}
}
