// Tests for accounts that run Claude Mythos (DESIGN A106).
package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

const familyVar = "TYCSWAP_START_FAMILY"

// mythosStart is start over countingStore: the live default session runs
// liveModel ("" for one without a record), auto-switch is on, start and
// mythos name the marked accounts, and start's child is recorded.
func mythosStart(t *testing.T, liveModel string, usage map[string][3]float64, start, mythos []string) (*core.Switcher, *startRecord) {
	t.Helper()
	startTestLaunch(t)
	testutil.Unsetenv(t, holdVar)
	testutil.Unsetenv(t, familyVar)
	testutil.Unsetenv(t, "ANTHROPIC_MODEL")
	sw := countingStore(t, liveModel, usage)
	enabledStore(t, sw.BackupDir())
	for _, num := range start {
		if err := sw.SetStartLogin(num, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, num := range mythos {
		if err := sw.SetForced(num, "mythos", true); err != nil {
			t.Fatal(err)
		}
	}
	sw.Clk = clock.NewFake(time.Now())
	useSwitcher(t, sw)
	rec := &startRecord{}
	startExec = func(_ string, args, env []string) (int, error) {
		rec.execs++
		rec.args, rec.env = args, env
		return 23, nil
	}
	return sw, rec
}

func startModel(t *testing.T, model string) string {
	t.Helper()
	code, _, stderr := runCLI(t, []string{"start", "command", "--model", model}, false, false)
	if code != 23 {
		t.Fatalf("start: code=%d stderr=%q", code, stderr)
	}
	return stderr
}

// A Mythos session starts on an account marked for Mythos, not on a start
// login, and its child learns its family; any other session starts as before.
func TestMythosSessionStartsOnAMythosAccount(t *testing.T) {
	usage := map[string][3]float64{"1": {10, 20, 30}, "2": {10, 10, 10}, "5": {10, 20, 30}}
	for model, want := range map[string]string{"claude-mythos-5-2": "5", "opus": "2"} {
		t.Run(model, func(t *testing.T) {
			sw, rec := mythosStart(t, "", usage, []string{"2"}, []string{"5"})
			stderr := startModel(t, model)
			if liveSlot(sw) != want || stderr != "tycswap start: Switched to start login Account-"+want+".\n" {
				t.Fatalf("live %s, stderr %q; want %s", liveSlot(sw), stderr, want)
			}
			if got := envValue(rec.env, familyVar); got != map[string]string{"5": "mythos", "2": ""}[want] {
				t.Fatalf("child family %q", got)
			}
		})
	}
}

// With no account marked for Mythos a Mythos session starts as any session
// does, with one notice line.
func TestMythosSessionWithoutAMarkedAccount(t *testing.T) {
	sw, rec := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}, "2": {10, 10, 10}, "5": {10, 20, 30}}, []string{"2"}, nil)
	stderr := startModel(t, "claude-mythos-5-2")
	// --force sets the whole set: the hint names the form that keeps the
	// fixture's Fable forces.
	want := "tycswap start: no account runs Mythos (tycswap cvp; tycswap models ID --force mythos, or --force mythos,fable " +
		"for an account forced to Fable); selecting a start login as for any session.\n" +
		"tycswap start: Switched to start login Account-2.\n"
	if liveSlot(sw) != "2" || stderr != want {
		t.Fatalf("live %s, stderr %q", liveSlot(sw), stderr)
	}
	if envValue(rec.env, familyVar) != "mythos" {
		t.Fatalf("child family %q", envValue(rec.env, familyVar))
	}
	for _, num := range []string{"1", "2", "5"} {
		setRecord(t, sw, num, store.FableMarkKey, nil)
	}
	if stderr := startModel(t, "claude-mythos-5-2"); !strings.HasPrefix(stderr, "tycswap start: no account runs Mythos (tycswap cvp; "+
		"tycswap models ID --force mythos); selecting a start login as for any session.\n") {
		t.Fatalf("without a Fable force: stderr %q", stderr)
	}
}

// While a Mythos session runs every other session's start logins are the
// ones marked for Mythos too.
func TestStartWhileAMythosSessionRuns(t *testing.T) {
	usage := map[string][3]float64{"1": {10, 20, 30}, "2": {10, 10, 10}, "5": {10, 20, 30}}
	for live, want := range map[string]string{"claude-mythos-5-2": "5", "claude-opus-5-5": "2"} {
		t.Run(live, func(t *testing.T) {
			sw, _ := mythosStart(t, live, usage, []string{"2", "5"}, []string{"5"})
			startModel(t, "opus")
			if liveSlot(sw) != want {
				t.Fatalf("live %s, want %s", liveSlot(sw), want)
			}
		})
	}
}

// A Mythos start on the only marked account, at its limit: start holds the
// login and hands the family on; start --started records the session as
// Mythos before its tick. Mythos cannot be served there (a hard limit, no
// other marked account with room), so that tick moves the login as it would
// without the session (DESIGN A106).
func TestMythosStartAtItsLimitIsRecordedBeforeItsTick(t *testing.T) {
	sw, rec := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}, "2": {10, 100, 30}, "5": {10, 10, 10}}, nil, []string{"2"})
	startModel(t, "claude-mythos-5-2")
	token := envValue(rec.env, holdVar)
	if liveSlot(sw) != "2" || !holdTokenPattern.MatchString(token) || envValue(rec.env, familyVar) != "mythos" {
		t.Fatalf("live %s, hold %q, family %q", liveSlot(sw), token, envValue(rec.env, familyVar))
	}
	t.Setenv(holdVar, token)
	t.Setenv(familyVar, "mythos")
	if code, out, errb := runCodex(t, `{"session_id":"s-live","source":"startup"}`, "start", "--started"); code != 0 || out != "" || errb != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errb)
	}
	if family, _, ok := reporting.RecordedSession(sw.BackupDir(), "s-live"); !ok || family != "mythos" {
		t.Fatalf("recorded %q %v", family, ok)
	}
	if liveSlot(sw) != "5" {
		t.Fatalf("live account %s, want 5: Mythos is not served at a hard limit", liveSlot(sw))
	}
	if state := heldStateOf(t, sw); state["startHolds"] != nil || state["lastSwitchTo"] != "5" {
		t.Fatalf("state = %v", state)
	}
}

// Without a hold start --started records the family and does nothing else:
// no store is opened, no state written.
func TestStartedRecordsTheFamilyWithoutAHold(t *testing.T) {
	sw, _ := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}}, nil, nil)
	before := readOrAbsent(t, sw.StatePath())
	previous := newSwitcher
	newSwitcher = func(store.Options) (*core.Switcher, error) {
		t.Fatal("start --started without a hold opened the store")
		return nil, nil
	}
	t.Cleanup(func() { newSwitcher = previous })
	t.Setenv(familyVar, "mythos")
	for _, stdin := range []string{`{"session_id":"s-clear","source":"clear"}`, `{"session_id":"s-live","source":"startup"}`} {
		if code, out, errb := runCodex(t, stdin, "start", "--started"); code != 0 || out != "" || errb != "" {
			t.Fatalf("code=%d out=%q err=%q", code, out, errb)
		}
	}
	if family, _, ok := reporting.RecordedSession(sw.BackupDir(), "s-live"); !ok || family != "mythos" {
		t.Fatalf("recorded %q %v", family, ok)
	}
	if _, _, ok := reporting.RecordedSession(sw.BackupDir(), "s-clear"); ok {
		t.Fatal("a cleared session was recorded")
	}
	if readOrAbsent(t, sw.StatePath()) != before {
		t.Fatal("state written")
	}
}

// An inherited family leaves every child that is not a Mythos session,
// override paths included.
func TestStartRemovesAnInheritedFamily(t *testing.T) {
	for name, override := range map[string]bool{"selection": false, "override": true} {
		t.Run(name, func(t *testing.T) {
			_, rec := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}}, nil, nil)
			t.Setenv(familyVar, "mythos")
			if override {
				t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			}
			before := os.Environ()
			startModel(t, "opus")
			if !reflect.DeepEqual(rec.env, withoutVar(before, familyVar)) {
				t.Fatalf("child family %q", envValue(rec.env, familyVar))
			}
		})
	}
}

// tycswap mythos is removed (DESIGN A138): every form exits 2 with one line
// naming what replaces it and writes nothing; models --force mythos forces an
// account and --force none clears it.
func TestMythosCommand(t *testing.T) {
	sw, _ := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}}, nil, nil)
	before, _ := os.ReadFile(filepath.Join(sw.BackupDir(), "sequence.json"))
	for _, args := range [][]string{{"--list"}, {"--allow", "5"}, {"--disallow", "5"}, {"--auto", "2"}, {}, {"--help"}, {"--json"}} {
		code, out, errb := runCLI(t, append([]string{"mythos"}, args...), false, false)
		form := "mythos"
		if len(args) > 0 && args[0] != "--help" && args[0] != "--json" {
			form += " " + args[0]
		}
		if code != 2 || out != "" || errb != "tycswap: error: tycswap "+form+" was removed: "+marksReplaced+".\n" {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errb)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(sw.BackupDir(), "sequence.json")); string(after) != string(before) {
		t.Fatal("a removed form wrote the roster")
	}
	for _, step := range []struct {
		args []string
		code int
	}{
		{[]string{"models", "5", "--force", "mythos"}, 0},
		{[]string{"models", "2", "--force", "mythos,fable"}, 0},
		{[]string{"models", "5", "--force", "none"}, 0},
		{[]string{"models", "9", "--force", "mythos"}, 1},
	} {
		if code, _, errb := runCLI(t, step.args, false, false); code != step.code {
			t.Fatalf("%v: code=%d err=%q", step.args, code, errb)
		}
	}
	if !sw.Store.MythosCapable("2") || sw.Store.MythosCapable("5") {
		t.Fatal("forces not written")
	}
	data, _ := sw.ReadSequence()
	if _, set := store.MythosMarkFrom(data, "5"); set || !store.FableForced(data, "2") {
		t.Fatal("--force none left a key, or mythos,fable forced no Fable")
	}
}

// The dashboard's count names the accounts a live Mythos session leaves the
// login, or Mythos unservable when none is marked; its ranking (Next best)
// leaves unmarked accounts out.
func TestAutoViewReportsMythos(t *testing.T) {
	usage := map[string][3]float64{"1": {10, 20, 30}, "2": {10, 10, 10}, "5": {10, 20, 30}}
	for name, tc := range map[string]struct {
		marks                       []string
		mythos, unservable, ranking string
	}{
		"marked":     {[]string{"5"}, "5", "", "5"},
		"not-marked": {nil, "", "Mythos", "2,5"},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := mythosStart(t, "claude-mythos-5-2", usage, nil, tc.marks)
			a := newAutoFacade(sw, nil)
			a.managedBy = testOwner
			v := a.View()
			if v.Counting == nil || strings.Join(v.Counting.Mythos, ",") != tc.mythos || strings.Join(v.Counting.Unservable, ",") != tc.unservable {
				t.Fatalf("counting = %+v", v.Counting)
			}
			if got := strings.Join(v.Ranking, ","); got != tc.ranking {
				t.Fatalf("ranking %q, want %q", got, tc.ranking)
			}
		})
	}
}

// A switch by strategy best takes the account the engine ranks first, so
// while a Mythos session runs a marked one (DESIGN A99, A106).
func TestSwitchBestWhileAMythosSessionRuns(t *testing.T) {
	usage := map[string][3]float64{"1": {10, 70, 30}, "2": {10, 10, 10}, "5": {10, 20, 30}}
	for name, tc := range map[string]struct {
		marks []string
		want  string
	}{
		"marked":     {[]string{"5"}, "5"},
		"not-marked": {nil, "2"},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := mythosStart(t, "claude-mythos-5-2", usage, nil, tc.marks)
			code, out, errb := runCLI(t, []string{"switch", "--strategy", "best", "--json"}, false, false)
			var res map[string]any
			if err := json.Unmarshal([]byte(out), &res); err != nil || code != 0 {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errb)
			}
			wantLanding(t, "CLI", "best", res, tc.want)
			if liveSlot(sw) != tc.want {
				t.Fatalf("live %s", liveSlot(sw))
			}
		})
	}
}

// The tray's row tag and menu line name the mark, as they name a start login.
func TestTrayMythosTag(t *testing.T) {
	sh, _, _ := newTestShell(t)
	claude := panelRow("claude", 1, "work", "", nil, nil, nil)
	plain := panelRow("claude", 2, "home", "", nil, nil, nil)
	claude["startLogin"], claude["mythos"] = true, true
	p := sh.panelAt(panelState(claude, plain), panelNow)
	if got := rowByID(t, p, "claude:1").Tag; got != "start login · Mythos" {
		t.Fatalf("marked tag %q", got)
	}
	if got := rowByID(t, p, "claude:2").Tag; got != "" {
		t.Fatalf("unmarked tag %q", got)
	}
	items := gaugeGroup([]map[string]any{claude}, nil, "all", "Accounts")
	if len(items) != 1 || !strings.Contains(items[0].Sub, "Mythos") {
		t.Fatalf("menu tag %+v", items)
	}
}

// The dashboard the cli serves has no Mythos mark to set (DESIGN A138).
func TestDashboardSetsNoMythosMark(t *testing.T) {
	sw, _ := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}}, nil, nil)
	_, post := serveDashboard(t, sw, testOwner)
	for _, action := range []string{"allow", "disallow"} {
		if status, res := post("/api/accounts/claude:2/mythos/"+action, ""); status == 200 || sw.Store.MythosCapable("2") {
			t.Fatalf("%s: %d %v", action, status, res)
		}
	}
}

// onceTick runs `auto --once --json` (dry when asked) and returns the switch
// it made or would make ("switch to N", "" for none), its trigger and the poll
// event's unservable list as JSON ("" without one).
func onceTick(t *testing.T, dry bool) (moved, trigger, unservable string) {
	t.Helper()
	args := []string{"auto", "--once", "--json"}
	if dry {
		args = append(args, "--dry-run")
	}
	_, out, _ := runCodex(t, "", args...)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		ev := decodeJSON(t, line)
		switch ev["event"] {
		case "poll":
			if ev["unservable"] != nil {
				raw, _ := json.Marshal(ev["unservable"])
				unservable = string(raw)
			}
		case "switch":
			to, _ := ev["to"].(map[string]any)
			moved = fmt.Sprintf("switch to %v", to["number"])
			trigger, _ = ev["trigger"].(string)
		}
	}
	return moved, trigger, unservable
}

// writeCountingUsage rewrites the cached usage as countingStore writes it,
// as a fetch after a window's reset would: 5h, 7d and Fable per account.
func writeCountingUsage(t *testing.T, sw *core.Switcher, usage map[string][3]float64) {
	t.Helper()
	now := time.Now()
	rows := map[string]any{}
	for num, u := range usage {
		email := map[string]string{"1": "alice@example.com", "2": "bob@example.com", "5": "carol@example.com"}[num]
		reset := now.Add(3 * time.Hour).UTC().Format(time.RFC3339)
		rows[num] = map[string]any{"email": email, "organizationUuid": "", "fetchedAt": float64(now.Unix()) - 30, "lastGood": map[string]any{
			"five_hour": map[string]any{"pct": u[0], "resets_at": reset},
			"seven_day": map[string]any{"pct": u[1], "resets_at": reset},
			"scoped":    []any{map[string]any{"name": "Fable", "pct": u[2], "resets_at": reset}},
		}}
	}
	raw, _ := json.Marshal(map[string]any{"schemaVersion": 2, "accounts": rows})
	if err := os.WriteFile(filepath.Join(sw.BackupDir(), "cache", "usage.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A scheduled tick with the live login at its 5-hour limit and an unmarked
// account with the most room: a live Mythos session keeps the login among the
// marked accounts; with no account marked the tick is the one without the
// session, and its poll event names Mythos unservable (DESIGN A106).
func TestAutoOnceWithAMythosSession(t *testing.T) {
	usage := map[string][3]float64{"1": {100, 50, 30}, "2": {5, 10, 30}, "5": {20, 40, 30}}
	for name, tc := range map[string]struct {
		live       string
		marks      []string
		want       string
		unservable string
	}{
		"marked":       {"claude-mythos-5-2", []string{"1", "5"}, "switch to 5", ""},
		"not-marked":   {"claude-mythos-5-2", nil, "switch to 2", `["Mythos"]`},
		"opus-session": {"claude-opus-5-5", []string{"1", "5"}, "switch to 2", ""},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := mythosStart(t, tc.live, usage, nil, tc.marks)
			useCodexSource(t, &fakeCodexSource{})
			if moved, _, unservable := onceTick(t, true); moved != tc.want || unservable != tc.unservable {
				t.Fatalf("%q, unservable %s; want %q, %s", moved, unservable, tc.want, tc.unservable)
			}
			if liveSlot(sw) != "1" {
				t.Fatalf("dry run moved the login to %s", liveSlot(sw))
			}
		})
	}
}

// Mythos restricts the login only while it can be served (A91's rule): with
// every marked account at a limit the tick moves as without the session and
// names Mythos unservable; a marked login over its bar but below its hard
// limit stays, since the Mythos session still runs there; at its hard limit
// it leaves for an unmarked account; once a marked account is below its bars
// again, the next tick restricts again and moves the login there (DESIGN A106).
func TestAutoOnceServesMythosOnlyWithRoom(t *testing.T) {
	full := [3]float64{100, 40, 30}
	for name, tc := range map[string]struct {
		marks      []string
		login      [3]float64
		want       string
		unservable string
	}{
		"marked-full-login-unmarked": {[]string{"5"}, [3]float64{90, 50, 30}, "switch to 2", `["Mythos"]`},
		"login-marked-over-its-bar":  {[]string{"1", "5"}, [3]float64{90, 50, 30}, "", ""},
		"login-marked-at-its-limit":  {[]string{"1", "5"}, [3]float64{100, 50, 30}, "switch to 2", `["Mythos"]`},
	} {
		t.Run(name, func(t *testing.T) {
			usage := map[string][3]float64{"1": tc.login, "2": {5, 10, 30}, "5": full}
			sw, _ := mythosStart(t, "claude-mythos-5-2", usage, nil, tc.marks)
			useCodexSource(t, &fakeCodexSource{})
			if moved, _, unservable := onceTick(t, true); moved != tc.want || unservable != tc.unservable {
				t.Fatalf("%q, unservable %s; want %q, %s", moved, unservable, tc.want, tc.unservable)
			}
			if liveSlot(sw) != "1" {
				t.Fatalf("dry run moved the login to %s", liveSlot(sw))
			}
		})
	}
	t.Run("marked-account-back-below-its-bars", func(t *testing.T) {
		sw, _ := mythosStart(t, "claude-mythos-5-2", map[string][3]float64{"1": {90, 50, 30}, "2": {5, 10, 30}, "5": full}, nil, []string{"5"})
		useCodexSource(t, &fakeCodexSource{})
		if moved, _, unservable := onceTick(t, false); moved != "switch to 2" || unservable != `["Mythos"]` || liveSlot(sw) != "2" {
			t.Fatalf("first tick %q, unservable %s, live %s", moved, unservable, liveSlot(sw))
		}
		writeCountingUsage(t, sw, map[string][3]float64{"1": {90, 50, 30}, "2": {5, 10, 30}, "5": {10, 40, 30}})
		if moved, trigger, unservable := onceTick(t, false); moved != "switch to 5" || trigger != "model-missing" || unservable != "" || liveSlot(sw) != "5" {
			t.Fatalf("second tick %q (%s), unservable %s, live %s", moved, trigger, unservable, liveSlot(sw))
		}
	})
}
