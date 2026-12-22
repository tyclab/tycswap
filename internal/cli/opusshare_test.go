//go:build linux

// End-to-end tests of the Opus share: the default login's rotation keeps part
// of each account's week for Fable and Mythos.
package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// liveSessionsOnDefault records each model as a live default-login session,
// one per live process (this test and its parent), as their status lines do.
func liveSessionsOnDefault(t *testing.T, sw *core.Switcher, models ...string) {
	t.Helper()
	pids := []int{os.Getpid(), os.Getppid()}
	for i, model := range models {
		if i >= len(pids) || pids[i] <= 1 {
			t.Skip("no live process left to stand for a session")
		}
		pid, id := strconv.Itoa(pids[i]), "s-"+strconv.Itoa(i)+"-"+model
		writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", pid+".json"), `{"pid":`+pid+`,"sessionId":"`+id+`"}`)
		if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), id, model, "", sw.Clk.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

func defaultTick(t *testing.T) []map[string]any {
	t.Helper()
	_, out, _ := runCodex(t, "", "auto", "--once", "--json")
	def, _, _ := splitByStore(t, out)
	return def
}

// endCooldown moves the default engine's last switch an hour back.
func endCooldown(t *testing.T, sw *core.Switcher) {
	t.Helper()
	path := autoswitch.StatePath(sw.BackupDir())
	var state map[string]any
	if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &state); err != nil {
		t.Fatal(err)
	}
	state["lastSwitchAt"] = state["lastSwitchAt"].(float64) - 3600
	raw, _ := json.Marshal(state)
	writeFile(t, path, string(raw))
}

func shareSetting(t *testing.T, sw *core.Switcher, value string) {
	t.Helper()
	if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.fableReserve", value); err != nil {
		t.Fatal(err)
	}
}

// overShare: the default login on 1, whose Opus work has used its week down
// to its reserve (week 70 %, Fable 10 %: 45 % kept); 2 within its share, the
// Fable store on 3 within its share, 4 at its limits.
var overShare = fableTickFixture{def: "1", live: "3", logins: []string{"1", "2", "3"},
	usage: map[string][3]float64{"1": {10, 70, 10}, "2": {10, 20, 10}, "3": {10, 20, 10}, "4": {10, 100, 100}}}

// The measured fault: Opus work on an account over its share moves once, with
// the reserved trigger and the numbers, to an account within its share, and
// the next ticks do not move it back.
func TestOverShareHandsOverOnceAndStays(t *testing.T) {
	sw, _ := overShare.build(t)
	liveSessionsOnDefault(t, sw, "claude-opus-5-5")
	def := defaultTick(t)
	ev := eventOf(def, "switch")
	to, _ := ev["to"].(map[string]any)
	if ev == nil || ev["trigger"] != "reserved" || to["number"] != 2.0 || liveSlot(sw) != "2" {
		t.Fatalf("tick 1: %v; want the reserved hand-over to Account-2", def)
	}
	if want := "Account-1 is over its Opus share: week 70%, Fable 10%, 45% kept for Fable and Mythos"; ev["detail"] != want {
		t.Fatalf("detail %q, want %q", ev["detail"], want)
	}
	if ns := eventOf(defaultTick(t), "no-switch"); ns == nil || ns["reason"] != "cooldown" || liveSlot(sw) != "2" {
		t.Fatalf("tick 2, within the cooldown: %v", ns)
	}
	endCooldown(t, sw)
	for i := 3; i <= 4; i++ {
		def := defaultTick(t)
		ns := eventOf(def, "no-switch")
		if eventOf(def, "switch") != nil || ns == nil || ns["reason"] != "reserved-no-target" || liveSlot(sw) != "2" {
			t.Fatalf("tick %d, after the cooldown: %v; want Account-2 kept", i, def)
		}
		if want := "the active account is within its Opus share: week 20%, Fable 10%, 45% kept for Fable and Mythos; no account without a Fable reserve is below every bar"; ns["detail"] != want {
			t.Fatalf("tick %d: detail %q, want %q", i, ns["detail"], want)
		}
	}
}

// An account over its share is left only where a login of its own can use
// what it keeps. Account-1 holds no Fable login: without a ready Mythos login
// that has room only a session on the default login reaches its room, so the
// login stays below its bars.
func TestOverShareIsLeftOnlyForALoginOfItsOwn(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		forced, login, spent, leaves bool
		ended, inUse                 bool
	}{
		{name: "no Fable or Mythos login"},
		{name: "runs Mythos without a Mythos login", forced: true},
		{name: "a ready Mythos login with room", forced: true, login: true, leaves: true},
		{name: "a ready Mythos login, Mythos spent", forced: true, login: true, spent: true},
		{name: "a Mythos login that has ended", forced: true, login: true, ended: true},
		{name: "the Mythos login in use, ended", forced: true, login: true, ended: true, inUse: true, leaves: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := overShare
			fx.logins = []string{"2", "3"}
			sw, _ := fx.build(t)
			if tc.forced {
				if err := sw.SetForced("1", "mythos", true); err != nil {
					t.Fatal(err)
				}
			}
			if tc.login {
				writeFile(t, filepath.Join(store.MythosLoginDir(sw.BackupDir(), fableEmail("1"), ""), ".credentials.json"), dryCreds("mythos-1", "refresh-1"))
			}
			if tc.ended {
				endStored(t, sw, "1", reporting.LineageMythos, sw.Clk.Now())
			}
			if tc.inUse {
				selectMythos(t, sw, "1")
			}
			if tc.spent {
				addScopedWindow(t, sw, "1", "Mythos", 100)
			}
			liveSessionsOnDefault(t, sw, "claude-opus-5-5")
			def := defaultTick(t)
			ev, ns := eventOf(def, "switch"), eventOf(def, "no-switch")
			if tc.leaves && (ev == nil || ev["trigger"] != "reserved" || liveSlot(sw) != "2") {
				t.Fatalf("tick: %v; want the reserved hand-over to Account-2", def)
			}
			if !tc.leaves && (ev != nil || ns == nil || ns["reason"] != "below-threshold" || liveSlot(sw) != "1") {
				t.Fatalf("tick: %v; want Account-1 kept below its bars", def)
			}
		})
	}
}

// addScopedWindow adds a scoped window to num's cached usage.
func addScopedWindow(t *testing.T, sw *core.Switcher, num, name string, pct float64) {
	t.Helper()
	path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	var doc map[string]any
	if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &doc); err != nil {
		t.Fatal(err)
	}
	reading, _ := doc["accounts"].(map[string]any)[num].(map[string]any)["lastGood"].(map[string]any)
	scoped, _ := reading["scoped"].([]any)
	reading["scoped"] = append(scoped, map[string]any{"name": name, "pct": pct})
	raw, _ := json.Marshal(doc)
	writeFile(t, path, string(raw))
}

// With every account over its share the login stays, nothing is blocked, and
// the tick says why with the numbers.
func TestEveryAccountOverItsShareStays(t *testing.T) {
	fx := overShare
	fx.usage = map[string][3]float64{"1": {10, 70, 10}, "2": {10, 70, 10}, "3": {10, 70, 10}, "4": {10, 100, 100}}
	sw, _ := fx.build(t)
	liveSessionsOnDefault(t, sw, "claude-opus-5-5")
	def := defaultTick(t)
	ns := eventOf(def, "no-switch")
	if eventOf(def, "switch") != nil || ns == nil || ns["reason"] != "reserved-no-target" || liveSlot(sw) != "1" {
		t.Fatalf("%v; want the login kept on Account-1", def)
	}
	if want := "the active account is over its Opus share: week 70%, Fable 10%, 45% kept for Fable and Mythos; no account within its Opus share is below every bar"; ns["detail"] != want {
		t.Fatalf("detail %q, want %q", ns["detail"], want)
	}
}

// An account whose Fable window is spent keeps nothing: Opus work fills its
// week to the week's bar, and moves on there. The Fable store runs on it too,
// which the reservation without the share would hand over at once.
func TestSpentWindowFillsTheWeekToItsBar(t *testing.T) {
	for week, want := range map[float64]string{90: "below-threshold", 96: "below-threshold", 97: "proactive"} {
		fx := overShare
		fx.live = "1"
		fx.usage = map[string][3]float64{"1": {10, week, 100}, "2": {10, 20, 10}, "3": {10, 20, 10}, "4": {10, 100, 100}}
		sw, _ := fx.build(t)
		liveSessionsOnDefault(t, sw, "claude-opus-5-5")
		def := defaultTick(t)
		switch ev, ns := eventOf(def, "switch"), eventOf(def, "no-switch"); {
		case want == "proactive" && (ev == nil || ev["trigger"] != "proactive"):
			t.Fatalf("week %v: %v; want the move at the week's bar", week, def)
		case want != "proactive" && (ev != nil || ns == nil || ns["reason"] != want || liveSlot(sw) != "1"):
			t.Fatalf("week %v: %v; want Account-1 kept", week, def)
		}
	}
}

// At a limit the default login takes an account that cannot run Fable or
// Mythos before one that keeps a reserve, though that one has more room: 2
// runs Fable without a Fable login, 4's plan has no Fable.
func TestAccountWithoutFableIsTakenFirst(t *testing.T) {
	fx := fableTickFixture{def: "1", live: "3", logins: []string{"3"},
		usage: map[string][3]float64{"1": {100, 20, 10}, "2": {10, 20, 10}, "3": {10, 100, 100}, "4": {10, 40, 0}}}
	sw, _ := fx.build(t)
	setRecord(t, sw, "4", "plan", "pro", "fableContinue", false)
	liveSessionsOnDefault(t, sw, "claude-opus-5-5")
	def := defaultTick(t)
	ev := eventOf(def, "switch")
	to, _ := ev["to"].(map[string]any)
	if ev == nil || ev["trigger"] != "at-limit" || to["number"] != 4.0 {
		t.Fatalf("%v; want the at-limit move to Account-4", def)
	}
}

// A switch by strategy ranks by the same classes as the engine.
func TestSwitchByStrategyPicksByClass(t *testing.T) {
	fx := fableTickFixture{def: "1", live: "3", logins: []string{"3"},
		usage: map[string][3]float64{"1": {100, 20, 10}, "2": {10, 20, 10}, "3": {10, 100, 100}, "4": {10, 40, 0}}}
	sw, _ := fx.build(t)
	setRecord(t, sw, "4", "plan", "pro", "fableContinue", false)
	code, out, errb := runCLI(t, []string{"switch", "--strategy", "best", "--json"}, false, false)
	var res map[string]any
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errb)
	}
	if liveSlot(sw) != "4" {
		t.Fatalf("switch --strategy best landed on %s, want 4: %s", liveSlot(sw), out)
	}
}

// A Fable or a Mythos session on the default login needs the scoped window
// there: the share moves nothing, as without it, whether the policy follows
// the session (no Fable store) or not. With an Opus session alone the
// same store hands over.
func TestFableOrMythosSessionOnTheDefaultLoginChangesNothing(t *testing.T) {
	noStore := overShare
	noStore.live, noStore.logins = "", nil
	for name, tc := range map[string]struct {
		fx     fableTickFixture
		models []string
		reason string
	}{
		"opus":              {noStore, []string{"claude-opus-5-5"}, ""},
		"fable":             {noStore, []string{"claude-opus-5-5", "claude-fable-5-1"}, "below-threshold"},
		"mythos":            {noStore, []string{"claude-opus-5-5", "claude-mythos-5-2"}, "reserved-no-target"},
		"opus, Fable store": {overShare, []string{"claude-opus-5-5"}, ""},
		"fable on the default login, Fable store": {overShare, []string{"claude-opus-5-5", "claude-fable-5-1"}, "reserved-no-target"},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := tc.fx.build(t)
			liveSessionsOnDefault(t, sw, tc.models...)
			def := defaultTick(t)
			ev, ns := eventOf(def, "switch"), eventOf(def, "no-switch")
			if tc.reason == "" {
				if ev == nil || ev["trigger"] != "reserved" || liveSlot(sw) != "2" {
					t.Fatalf("%v; want the reserved hand-over to Account-2", def)
				}
				return
			}
			if ev != nil || ns == nil || ns["reason"] != tc.reason || liveSlot(sw) != "1" {
				t.Fatalf("%v; want Account-1 kept with %s", def, tc.reason)
			}
			if tc.reason == "reserved-no-target" && ns["detail"] != "the active account can run Fable; no account without Fable is below every bar" {
				t.Fatalf("detail %q, want the reservation's own", ns["detail"])
			}
		})
	}
}

// autoswitch.fableReserve 0 is the rotation without the share: the account
// over its share keeps its reserved rank and stays, as before.
// Set back to 50, the next tick hands it over.
func TestShareOffIsTheReservationWithoutIt(t *testing.T) {
	sw, _ := overShare.build(t)
	shareSetting(t, sw, "0")
	liveSessionsOnDefault(t, sw, "claude-opus-5-5")
	def := defaultTick(t)
	ns := eventOf(def, "no-switch")
	if eventOf(def, "switch") != nil || ns == nil || ns["reason"] != "reserved-no-target" || liveSlot(sw) != "1" ||
		ns["detail"] != "the active account can run Fable; no account without Fable is below every bar" {
		t.Fatalf("%v; want Account-1 kept with the reservation's own detail", def)
	}
	if status := autoStatus(t); strings.Contains(status, "Fable reserve") {
		t.Fatalf("auto status with the share off names it:\n%s", status)
	}
	shareSetting(t, sw, "50")
	def = defaultTick(t)
	if ev := eventOf(def, "switch"); ev == nil || ev["trigger"] != "reserved" || liveSlot(sw) != "2" {
		t.Fatalf("share 50: %v; want the reserved hand-over to Account-2", def)
	}
}

func autoStatus(t *testing.T) string {
	t.Helper()
	code, out, errb := runCodex(t, "", "auto", "status")
	if code != 0 {
		t.Fatalf("auto status: exit %d, %s", code, errb)
	}
	return out
}

// auto status says the rule with every account's numbers, text and JSON.
func TestAutoStatusSaysTheShare(t *testing.T) {
	overShare.build(t)
	want := "Auto-switch: on\n" +
		"Fable reserve: 50% of an account's Fable or Mythos window room is kept in its week; other models fill the rest\n" +
		"  Account-1: 45% of the week kept for Fable and Mythos (week 70%, Fable window 10%) · over its Opus share\n" +
		"  Account-2: 45% of the week kept for Fable and Mythos (week 20%, Fable window 10%) · other models: 35% left\n" +
		"  Account-3: 45% of the week kept for Fable and Mythos (week 20%, Fable window 10%) · other models: 35% left\n"
	if got := autoStatus(t); got != want {
		t.Fatalf("auto status:\n%s\nwant:\n%s", got, want)
	}
	code, out, _ := runCodex(t, "", "auto", "status", "--json")
	var got struct {
		OpusShare struct {
			Share    float64          `json:"share"`
			Accounts []map[string]any `json:"accounts"`
		} `json:"opusShare"`
	}
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || got.OpusShare.Share != 50 || len(got.OpusShare.Accounts) != 3 {
		t.Fatalf("auto status --json: exit %d, %s", code, out)
	}
	if first := got.OpusShare.Accounts[0]; !reflect.DeepEqual(first, map[string]any{"number": 1.0, "reserve": 45.0, "free": 0.0, "over": true,
		"weekPct": 70.0, "window": "Fable", "windowPct": 10.0}) {
		t.Fatalf("first account %v", first)
	}
}

// The dashboard edits the setting where it edits the other auto-switch
// settings, refusing a value out of range.
func TestDashboardEditsTheFableReserve(t *testing.T) {
	sw, _ := overShare.build(t)
	_, post := serveDashboard(t, sw, "")
	if status, body := post("/api/settings/autoswitch.fableReserve", `{"value":30}`); status != http.StatusOK {
		t.Fatalf("set: %d %v", status, body)
	}
	if got := settings.Load(sw.BackupDir()).FableReserve; got != 30 {
		t.Fatalf("fableReserve = %v, want 30", got)
	}
	if status, _ := post("/api/settings/autoswitch.fableReserve", `{"value":101}`); status != http.StatusBadRequest {
		t.Fatalf("101: %d, want 400", status)
	}
	if got := settings.Load(sw.BackupDir()).FableReserve; got != 30 {
		t.Fatalf("a refused value changed the setting to %v", got)
	}
}

// The tray's row tag and menu line mark an account over its share; within it
// the menu line says what it keeps and the tag nothing; a Codex row has no
// share to tag.
func TestTrayShareTag(t *testing.T) {
	sh, _, _ := newTestShell(t)
	over := panelRow("claude", 1, "work", "", nil, nil, nil)
	within := panelRow("claude", 2, "home", "", nil, nil, nil)
	codex := panelRow("codex", 3, "side", "", nil, nil, nil)
	over["opusShare"] = map[string]any{"reserve": 45.0, "free": 0.0, "over": true}
	within["opusShare"] = map[string]any{"reserve": 45.0, "free": 25.0, "over": false}
	codex["opusShare"] = over["opusShare"]
	p := sh.panelAt(panelState(over, within, codex), panelNow)
	if got := rowByID(t, p, "claude:1").Tag; got != reporting.OverShareMarker {
		t.Fatalf("over tag %q", got)
	}
	if got := rowByID(t, p, "claude:2").Tag; got != "" {
		t.Fatalf("within tag %q", got)
	}
	if got := rowByID(t, p, "codex:3").Tag; got != "" {
		t.Fatalf("Codex tag %q", got)
	}
	if items := gaugeGroup([]map[string]any{over, within}, nil, "all", "Accounts"); len(items) != 2 ||
		!strings.Contains(items[0].Sub, reporting.OverShareMarker) || strings.Contains(items[1].Sub, reporting.OverShareMarker) ||
		!strings.Contains(items[1].Sub, "keeps 45% for Fable") {
		t.Fatalf("menu lines %+v", items)
	}
}
