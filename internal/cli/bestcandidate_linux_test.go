//go:build linux

// The dashboard's labels against the account a real run takes.
package cli

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/trayview"
)

// pageLabels is what the dashboard's page shows of a state document: the
// "Best candidate" tile, the Next best rows as "rank #account verdict", the
// Accounts tab's order and the Fable store's line.
type pageLabels struct {
	Best               string
	NextBest, Accounts []string
	Fable              string
}

func labelsOf(t *testing.T, state string) pageLabels {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; page test skipped")
	}
	cmd := exec.Command(node, "../web/testdata/autotab.cjs", "../web/static/app.js", "[]", "--page")
	cmd.Stdin = strings.NewReader(state)
	out, err := cmd.CombinedOutput()
	var page pageLabels
	if err != nil || json.Unmarshal(out, &page) != nil {
		t.Fatalf("page: %v\n%s", err, out)
	}
	return page
}

func trayOrderOf(t *testing.T, state string, now time.Time) []string {
	t.Helper()
	var st trayview.State
	if err := json.Unmarshal([]byte(state), &st); err != nil {
		t.Fatal(err)
	}
	rows, _, _ := trayAccountOrder(st, now)
	var order []string
	for _, row := range rows {
		order = append(order, fmt.Sprint(row["number"]))
	}
	return order
}

// resetsAhead gives the accounts resets the page's own clock has not passed,
// the lower number first.
func resetsAhead(t *testing.T, sw *core.Switcher) {
	t.Helper()
	resets := map[string]time.Duration{}
	for i, num := range []string{"1", "2", "3", "4"} {
		resets[num] = time.Duration(90000+i) * time.Hour
	}
	setResets(t, sw, resets)
}

func allocate(models ...string) []any { return []any{store.ModelsKey, models} }

const (
	opusSession   = "claude-opus-5-5"
	fableSession  = "claude-fable-5-1"
	mythosSession = "claude-mythos-5-2"
)

// Account 1 is in use and at its limit; account 2 would rank first.
var roomy = map[string][3]float64{"1": {100, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}

func TestTheDefaultLabelsAreTheRuns(t *testing.T) {
	full := [3]float64{100, 50, 100}
	leftOut2 := pageLabels{Best: "#3", NextBest: []string{"1 #3 next pick", "2 #4 eligible", "— #2 —"}, Accounts: []string{"1", "3", "4", "2"}}
	unchanged := pageLabels{Best: "#2", NextBest: []string{"1 #2 next pick", "2 #3 eligible", "3 #4 eligible"}, Accounts: []string{"1", "2", "3", "4"}}
	hold := func(t *testing.T, sw *core.Switcher) {
		writeFile(t, autoswitch.StatePath(sw.BackupDir()), fmt.Sprintf(`{"lastSwitchTo":"1","lastSwitchBy":"hand","lastSwitchAt":%d}`, sw.Clk.Now().Unix()))
	}
	for name, tc := range map[string]struct {
		usage    map[string][3]float64
		logins   []string // Fable logins, the first in the Fable store
		records  map[string][]any
		sessions []string
		hold     func(t *testing.T, sw *core.Switcher)
		want     pageLabels
	}{
		"allocated to another model": {
			records: map[string][]any{"2": allocate("mythos")}, sessions: []string{opusSession}, want: leftOut2},
		"two models, no Fable store": {
			records: map[string][]any{"2": allocate("opus")}, sessions: []string{opusSession, fableSession}, want: leftOut2},
		"two models, a usable Fable store": {logins: []string{"4"},
			records: map[string][]any{"2": allocate("opus")}, sessions: []string{opusSession, fableSession}, want: leftOut2},
		"two models, allocated to the other": {
			records: map[string][]any{"2": allocate("fable")}, sessions: []string{opusSession, fableSession}, want: leftOut2},
		"runs Mythos and is allocated to Opus": {
			records:  map[string][]any{"2": append(allocate("opus"), "mythos", true), "3": {"mythos", true}, "4": {"mythos", true}},
			sessions: []string{mythosSession}, want: leftOut2},
		"does not run the session's model": {
			records: map[string][]any{"3": {"mythos", true}}, sessions: []string{mythosSession},
			want: pageLabels{Best: "#3", NextBest: []string{"1 #3 next pick", "— #2 —", "— #4 —"}, Accounts: []string{"1", "3", "2", "4"}}},
		"left out at its limit": {usage: map[string][3]float64{"1": full, "2": full, "3": {10, 20, 30}, "4": full},
			records: map[string][]any{"2": allocate("mythos")}, sessions: []string{opusSession},
			want: pageLabels{Best: "#3", NextBest: []string{"1 #3 next pick", "2 #2 at limit", "3 #4 at limit"}, Accounts: []string{"1", "3", "2", "4"}}},
		"no candidate": {usage: map[string][3]float64{"1": full, "2": {1, 2, 3}, "3": full, "4": full},
			records: map[string][]any{"2": allocate("mythos")}, sessions: []string{opusSession},
			want: pageLabels{Best: "—", NextBest: []string{"— #2 —", "1 #3 at limit", "2 #4 at limit"}, Accounts: []string{"1", "2", "3", "4"}}},
		"no account runs the session's model": {usage: map[string][3]float64{"1": {90, 20, 30}, "2": {1, 2, 3}, "3": {10, 20, 30}, "4": {10, 20, 30}}, sessions: []string{mythosSession}, records: map[string][]any{"1": {"mythos", true}},
			want: pageLabels{Best: "—", NextBest: []string{"— #2 —", "— #3 —", "— #4 —"}, Accounts: []string{"1", "2", "3", "4"}}},
		"no session of a known model": {
			records: map[string][]any{"2": allocate("mythos")}, want: unchanged},
		"a session of a model no allocation names": {
			records: map[string][]any{"2": allocate("mythos")}, sessions: []string{"claude-sonnet-5-6"}, want: unchanged},
		"a Fable session beside a usable Fable store": {logins: []string{"4"},
			records: map[string][]any{"2": allocate("opus")}, sessions: []string{fableSession}, want: leftOut2},
		"allocated to the session's model": {
			records: map[string][]any{"2": allocate("opus")}, sessions: []string{opusSession}, want: unchanged},
		"no allocation": {sessions: []string{opusSession}, want: unchanged},
		"held by hand": {
			records: map[string][]any{"2": allocate("mythos")}, sessions: []string{opusSession}, hold: hold, want: leftOut2},
		"off": {
			records: map[string][]any{"2": allocate("mythos")}, sessions: []string{opusSession}, want: leftOut2,
			hold: func(t *testing.T, sw *core.Switcher) { setAutoSwitch(t, sw, "false") }},
	} {
		t.Run(name, func(t *testing.T) {
			fx := fableTickFixture{def: "1", usage: roomy, logins: tc.logins}
			if tc.usage != nil {
				fx.usage = tc.usage
			}
			if len(tc.logins) > 0 {
				fx.live = tc.logins[0]
			}
			sw, _ := fx.build(t)
			resetsAhead(t, sw)
			for num, kv := range tc.records {
				setRecord(t, sw, num, kv...)
			}
			liveSessionsOnDefault(t, sw, tc.sessions...)
			if tc.hold != nil {
				tc.hold(t, sw)
			}
			_, _, get := serveDashboardPage(t, sw, testOwner)
			state := get("/api/state")
			page := labelsOf(t, state)
			page.Fable = ""
			if fmt.Sprint(page) != fmt.Sprint(tc.want) {
				t.Errorf("the page shows %+v, want %+v", page, tc.want)
			}
			if order := trayOrderOf(t, state, sw.Clk.Now()); !slices.Equal(order, page.Accounts) {
				t.Errorf("the tray's order %v, the page's %v", order, page.Accounts)
			}
			if tc.hold != nil {
				if defaultTick(t); liveSlot(sw) != "1" {
					t.Fatalf("the held run moved the login to account %s", liveSlot(sw))
				}
				writeFile(t, autoswitch.StatePath(sw.BackupDir()), `{}`)
				setAutoSwitch(t, sw, "true")
				// A run expires session records by the real clock, not the fixture's.
				liveSessionsOnDefault(t, sw, tc.sessions...)
			}
			defaultTick(t)
			taken := "#" + liveSlot(sw)
			if taken == "#1" {
				taken = "—"
			}
			if taken != page.Best {
				t.Errorf("the run took %s, the page's best candidate is %s", taken, page.Best)
			}
		})
	}
}

func setAutoSwitch(t *testing.T, sw *core.Switcher, value string) {
	t.Helper()
	if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", value); err != nil {
		t.Fatal(err)
	}
}

// The run the dashboard hosts reads no session model, and its labels neither.
func TestTheLabelsOfAHostedRunIgnoreTheSessions(t *testing.T) {
	for name, tc := range map[string]struct {
		num     string
		record  []any
		session string
	}{
		"allocated to another model":       {"2", allocate("mythos"), opusSession},
		"does not run the session's model": {"3", []any{"mythos", true}, mythosSession},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", usage: roomy, off: true}).build(t)
			resetsAhead(t, sw)
			setRecord(t, sw, tc.num, tc.record...)
			liveSessionsOnDefault(t, sw, tc.session)
			d, _, get := serveDashboardPage(t, sw, "")
			if err := d.auto.startHosted(); err != nil {
				t.Fatal(err)
			}
			page := labelsOf(t, get("/api/state"))
			d.auto.stopKeepingChoice()
			want := []string{"1 #2 next pick", "2 #3 eligible", "3 #4 eligible"}
			if page.Best != "#2" || !slices.Equal(page.NextBest, want) || !slices.Equal(page.Accounts, []string{"1", "2", "3", "4"}) {
				t.Errorf("the page shows %+v, want %v", page, want)
			}
			setAutoSwitch(t, sw, "true")
			newAutoEngine(sw, settings.Load(sw.BackupDir()), func(autoswitch.Event) {}, false, sw.OAuth).Tick()
			if got := liveSlot(sw); got != "2" {
				t.Errorf("the hosted run took account %s, want the labelled 2", got)
			}
		})
	}
}

// The run never moves from an API-key account or without a managed login in
// use; the label stays, as with a hold.
func TestTheLabelStaysWhereTheRunNeverMoves(t *testing.T) {
	for reason, stop := range map[string]func(t *testing.T, sw *core.Switcher){
		"active-api-key": func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "1", "kind", "api_key") },
		"unmanaged-active-account": func(t *testing.T, sw *core.Switcher) {
			writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"other@example.com","organizationUuid":""}}`)
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), dryCreds("at-other", "rt-other"))
		},
	} {
		t.Run(reason, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", usage: roomy}).build(t)
			resetsAhead(t, sw)
			setRecord(t, sw, "2", allocate("mythos")...)
			liveSessionsOnDefault(t, sw, opusSession)
			stop(t, sw)
			_, _, get := serveDashboardPage(t, sw, testOwner)
			if page := labelsOf(t, get("/api/state")); page.Best != "#3" || page.NextBest[0] != "1 #3 next pick" {
				t.Errorf("the page shows %+v, want account 3 labelled", page)
			}
			def := defaultTick(t)
			if ns := eventOf(def, "no-switch"); eventOf(def, "switch") != nil || ns == nil || ns["reason"] != reason {
				t.Errorf("the run: %v, want no switch for %s", def, reason)
			}
		})
	}
}

// Beside a dashboard that hosts nothing and names no scheduler only a run
// without allocations can act: the one it would host, or a loop.
func TestTheLabelsWithoutASchedulerIgnoreAllocations(t *testing.T) {
	for name, tc := range map[string]struct {
		off bool
		run func(t *testing.T, sw *core.Switcher, d *dashboard)
	}{
		"off, then started": {true, func(t *testing.T, sw *core.Switcher, d *dashboard) {
			if err := d.auto.Start(); err != nil {
				t.Fatal(err)
			}
			waitFor(t, 10*time.Second, func() bool { return liveSlot(sw) != "1" }, "the started run did not switch")
			d.auto.stopKeepingChoice()
		}},
		"the looping run": {false, func(t *testing.T, sw *core.Switcher, _ *dashboard) {
			defaultEngine(sw, reporting.PolicyResult{Settings: settings.Load(sw.BackupDir())}, func(autoswitch.Event) {}, false).Tick()
		}},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", usage: roomy, off: tc.off}).build(t)
			resetsAhead(t, sw)
			setRecord(t, sw, "2", allocate("mythos")...)
			liveSessionsOnDefault(t, sw, opusSession)
			d, _, get := serveDashboardPage(t, sw, "")
			page := labelsOf(t, get("/api/state"))
			if want := []string{"1 #2 next pick", "2 #3 eligible", "3 #4 eligible"}; page.Best != "#2" || !slices.Equal(page.NextBest, want) {
				t.Errorf("the page shows %+v, want %v", page, want)
			}
			tc.run(t, sw, d)
			if got := "#" + liveSlot(sw); got != page.Best {
				t.Errorf("the run took %s, the page's best candidate is %s", got, page.Best)
			}
		})
	}
}

// There a Mythos session still restricts the ranking to accounts that run Mythos.
func TestTheRankingWithoutASchedulerKeepsTheMythosRestriction(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", usage: roomy}).build(t)
	resetsAhead(t, sw)
	setRecord(t, sw, "3", "mythos", true)
	liveSessionsOnDefault(t, sw, mythosSession)
	_, _, get := serveDashboardPage(t, sw, "")
	if page := labelsOf(t, get("/api/state")); page.Best != "#3" || !slices.Equal(page.NextBest, []string{"1 #3 next pick", "— #2 —", "— #4 —"}) {
		t.Errorf("the page shows %+v, want account 3 alone ranked", page)
	}
}

func TestTheFableStoresNextAccountIsTheRuns(t *testing.T) {
	for name, tc := range map[string]struct {
		records map[string][]any
		next    string // "" for none
	}{
		"allocated to Opus only": {map[string][]any{"3": allocate("opus"), "4": allocate("fable")}, "4"},
		"no account is left":     {map[string][]any{"3": allocate("opus"), "4": allocate("opus")}, ""},
		"no allocation":          {nil, "3"},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := (fableTickFixture{def: "1", live: "2", logins: []string{"2", "3", "4"},
				usage: map[string][3]float64{"1": {10, 10, 30}, "2": {10, 20, 100}, "3": {5, 10, 10}, "4": {40, 50, 40}}}).build(t)
			resetsAhead(t, sw)
			for num, kv := range tc.records {
				setRecord(t, sw, num, kv...)
			}
			_, _, get := serveDashboardPage(t, sw, testOwner)
			line, want, live := labelsOf(t, get("/api/state")).Fable, "no account to take next", "2"
			if tc.next != "" {
				want, live = "next #"+tc.next, tc.next
			}
			if !strings.HasSuffix(line, " · "+want) {
				t.Errorf("the page says %q, want %q", line, want)
			}
			runCodex(t, "", "auto", "--once", "--json")
			if got := storeLive(t, sw); !strings.Contains(got, "at-f"+live) {
				t.Errorf("the run left %s in the Fable store, want account %s", got, live)
			}
		})
	}
}
