//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

func TestParkedFableRefillsOnlyForEligibleFreshNativeStart(t *testing.T) {
	fx := fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"}, off: true,
		usage: map[string][3]float64{"1": {10, 10, 10}, "2": {10, 10, 100}, "3": {10, 10, 10}}}
	sw, rec := fableStartLogin(t, fx)
	signInOwnLogin(t, sw, fx.def)
	startResolve = func(string) (string, error) { return "/verified/claude", nil }
	defaultBefore := defaultLive(t, sw)
	run := func(code int, args ...string) string {
		t.Helper()
		got, _, msg := runCLI(t, args, false, false)
		if got != code {
			t.Fatalf("%v: exit %d want %d: %s", args, got, code, msg)
		}
		return msg
	}
	parked := func(want bool) {
		t.Helper()
		got, err := store.FableAllocationParked(sw.BackupDir())
		if err != nil || got != want {
			t.Fatalf("parked = %t,%v; want %t", got, err, want)
		}
	}
	run(0, "models", "1", "opus")
	parked(true)
	// Account-3 leaves Fable out of its allocation until the store's
	// recovered account runs out: the refill reads no mark.
	setRecord(t, sw, "3", store.ModelsKey, []string{"opus"})
	if got := storeLive(t, sw); got != "<absent>" {
		t.Fatalf("automatic parking kept login: %s", got)
	}
	if msg := run(1, "start", "--", "claude", "--model", "fable"); !strings.Contains(msg, "no eligible") || rec.execs != 0 {
		t.Fatalf("out of quota: %s, execs=%d", msg, rec.execs)
	}
	usageFile := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	b, err := os.ReadFile(usageFile)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, usageFile, strings.ReplaceAll(string(b), `"pct":100`, `"pct":20`))
	if msg := run(1, "start", "--", "claude", "--model", "fable", "--continue"); !strings.Contains(msg, "original login") {
		t.Fatalf("unbound continuation: %s", msg)
	}
	run(23, "start", "--", "claude", "--model", "fable")
	parked(false)
	digest := envValue(rec.env, recoveredFableEnv)
	onAnOwnLogin(t, rec.env)
	if !validMythosDigest(digest) || rec.execs != 1 || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatalf("native recovery did not select eligible Fable-only login: execs=%d", rec.execs)
	}
	r, err := store.ReadFableReaders(sw.BackupDir())
	if err != nil || r.Identity != digest || len(r.PIDs) != 1 || r.PIDs[0] != os.Getpid() {
		t.Fatalf("reader: %+v, %v", r, err)
	}
	if _, err := sw.EngineSwitchFable("3", true); err == nil {
		t.Fatal("timer moved the recovered process")
	}
	if _, err := sw.SwitchFable("3", true); err == nil {
		t.Fatal("manual switch moved the recovered process")
	}
	if _, err := sw.EmptyFable(true); err == nil {
		t.Fatal("manual empty removed the recovered login")
	}
	if defaultLive(t, sw) != defaultBefore || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatal("runtime protection changed the live accounts")
	}

	const session = "19ee7961-7069-4e80-93e6-e92b36920010"
	t.Setenv(secureStorageEnv, envValue(rec.env, secureStorageEnv))
	t.Setenv(recoveredFableEnv, digest)
	t.Setenv(startFamilyEnv, "fable")
	if code, _, msg := runCodex(t, `{"source":"startup","session_id":"`+session+`","model":"fable"}`, "start", "--started"); code != 0 {
		t.Fatal(msg)
	}
	if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), "other", "opus", "", time.Now().Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if binding, err := reporting.SessionBinding(sw.BackupDir(), session); err != nil || binding != "fable/"+digest {
		t.Fatalf("delayed binding = %q, %v", binding, err)
	}
	if family, scope, ok := reporting.RecordedSession(sw.BackupDir(), session); !ok || family != "fable" || scope != "fable" {
		t.Fatalf("dashboard scope = %q/%q", family, scope)
	}
	run(23, "start", "--", "claude", "--model", "fable", "--resume", session)
	if rec.execs != 2 || envValue(rec.env, recoveredFableEnv) != digest {
		t.Fatal("resume changed its original identity")
	}

	// Exercise a stale PID using a child that the operating system has reaped.
	cmd := exec.Command(os.Args[0], "-test.run", "^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	r.PIDs = []int{cmd.Process.Pid}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(paths.FableScopeDir(sw.BackupDir()), "recovered-readers.json"), string(raw))
	setRecord(t, sw, "3", store.ModelsKey, []string{"opus", "fable"})
	rawUsage, err := os.ReadFile(usageFile)
	if err != nil {
		t.Fatal(err)
	}
	var cached struct {
		Accounts      map[string]map[string]any `json:"accounts"`
		SchemaVersion int                       `json:"schemaVersion"`
	}
	if err := json.Unmarshal(rawUsage, &cached); err != nil {
		t.Fatal(err)
	}
	cached.Accounts["2"]["lastGood"].(map[string]any)["scoped"].([]any)[0].(map[string]any)["pct"] = 100
	changed, err := json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, usageFile, string(changed))
	run(23, "start", "--", "claude", "--model", "fable")
	if rec.execs != 3 || !strings.Contains(storeLive(t, sw), "at-f3") {
		t.Fatal("a completed recovered process pinned its exhausted account forever")
	}
	if msg := run(1, "start", "--", "claude", "--model", "fable", "--resume", session); !strings.Contains(msg, "no eligible independently signed-in Fable startup account has quota for this session") {
		t.Fatalf("bound resume off its spent account: %q", msg)
	}
	if rec.execs != 3 || !strings.Contains(storeLive(t, sw), "at-f3") {
		t.Fatal("bound resume followed a later login")
	}

}

func TestParkedFableExplicitEmptyStaysOff(t *testing.T) {
	sw, rec := fableStartLogin(t, fableTickFixture{def: "4", live: "1", logins: []string{"1", "2"}, off: true})
	signInOwnLogin(t, sw, "4")
	startResolve = func(string) (string, error) { return "/verified/claude", nil }
	for _, args := range [][]string{{"models", "1", "opus"}, {"switch", "--store", "fable", "--empty"}} {
		if code, _, msg := runCLI(t, args, false, false); code != 0 {
			t.Fatalf("%v: %s", args, msg)
		}
	}
	parked, err := store.FableAllocationParked(sw.BackupDir())
	if err != nil || parked {
		t.Fatalf("manual off: %v/%v", parked, err)
	}
	code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false)
	if code != 23 || rec.execs != 1 || storeLive(t, sw) != "<absent>" {
		t.Fatalf("manual off: %d, %s", code, msg)
	}
	onAnOwnLogin(t, rec.env)
	if digest := envValue(rec.env, recoveredFableEnv); digest != "" {
		t.Fatalf("a store turned off by hand was recovered for %s", digest)
	}
}

func TestFableReallocationWaitsForObservedUsers(t *testing.T) {
	sw, rec := fableStartLogin(t, fableTickFixture{def: "4", live: "1", logins: []string{"1", "2"}, off: true})
	signInOwnLogin(t, sw, "4")
	startResolve = func(string) (string, error) { return "/verified/claude", nil }
	before := storeLive(t, sw)
	pid := os.Getpid()
	writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", fmt.Sprint(pid)+".json"), fmt.Sprintf(`{"pid":%d,"sessionId":"unknown-session"}`, pid))
	if code, _, msg := runCLI(t, []string{"models", "1", "opus"}, false, false); code != 0 {
		t.Fatal(msg)
	}
	if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 1 || !strings.Contains(msg, "still in use") {
		t.Fatalf("live reader: %d, %s", code, msg)
	}
	if rec.execs != 0 || storeLive(t, sw) != before {
		t.Fatal("existing client's credential was changed")
	}
}

// A parked Fable store refills from an account that runs Fable, whatever
// decided it, and from no other; the process comes up on the start account's
// own login. Lifting the force of the store's account parks it.
func TestParkedFableRefillsFromAnAccountThatRunsFable(t *testing.T) {
	newParked := func(t *testing.T) (*core.Switcher, *startRecord) {
		t.Helper()
		sw, rec := fableStartLogin(t, fableTickFixture{def: "4", live: "1", logins: []string{"1", "2"}, off: true,
			usage: map[string][3]float64{"1": {10, 10, 10}, "2": {10, 10, 10}, "4": {10, 10, 10}}})
		signInOwnLogin(t, sw, "4")
		startResolve = func(string) (string, error) { return "/verified/claude", nil }
		setRecord(t, sw, "4", store.FableMarkKey, false)
		setRecord(t, sw, "1", "plan", "Pro", store.FableMarkKey, true)
		if code, _, msg := runCLI(t, []string{"models", "1", "--force", "none"}, false, false); code != 0 {
			t.Fatal(msg)
		}
		return sw, rec
	}
	parked := func(t *testing.T, sw *core.Switcher, want bool) {
		t.Helper()
		if parked, err := store.FableAllocationParked(sw.BackupDir()); err != nil || parked != want || (storeLive(t, sw) == "<absent>") != want {
			t.Fatalf("parked %v, %v, the store holds %s; want parked and empty %v", parked, err, storeLive(t, sw), want)
		}
	}
	start := []string{"start", "--", "claude", "--model", "fable"}

	t.Run("a forced account", func(t *testing.T) {
		sw, rec := newParked(t)
		setRecord(t, sw, "2", "plan", "Pro", store.FableMarkKey, true)
		parked(t, sw, true)
		if code, _, msg := runCLI(t, start, false, false); code != 23 || rec.execs != 1 || !strings.Contains(storeLive(t, sw), "at-f2") {
			t.Fatalf("start: code=%d execs=%d msg=%s live=%s, want Account-2's login", code, rec.execs, msg, storeLive(t, sw))
		}
		parked(t, sw, false)
		onAnOwnLogin(t, rec.env)
		if target, _ := os.Readlink(envValue(rec.env, secureStorageEnv)); target != store.MythosLoginDir(sw.BackupDir(), fableEmail("4"), "") {
			t.Fatalf("the process came up on %s, want Account-4's own login", target)
		}
	})
	t.Run("the model list offers no Fable", func(t *testing.T) {
		sw, rec := newParked(t)
		setRecord(t, sw, "2", "plan", "Max", store.FableMarkKey, false)
		recordModelList(t, sw, "2", []string{"claude-opus-5-5"})
		parked(t, sw, true)
		if code, _, msg := runCLI(t, start, false, false); code != 1 || rec.execs != 0 || !strings.Contains(msg, "no eligible") {
			t.Fatalf("start: code=%d execs=%d msg=%s, want a refusal", code, rec.execs, msg)
		}
		parked(t, sw, true)
	})
}

func TestParkedFableTickPreparesIdentityWithoutInstalling(t *testing.T) {
	sw, rec := fableStartLogin(t, fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"}, usage: map[string][3]float64{"2": {10, 10, 10}, "3": {10, 10, 10}}})
	signInOwnLogin(t, sw, "4")
	startResolve = func(string) (string, error) { return "/verified/claude", nil }
	if code, _, msg := runCLI(t, []string{"models", "1", "opus"}, false, false); code != 0 {
		t.Fatal(msg)
	}
	runTick := func(dry bool) { fableTick(sw, settings.Load(sw.BackupDir()), func(autoswitch.Event) {}, dry) }
	state := func(want string) {
		t.Helper()
		p, err := sw.ParkingStatus()
		if err != nil || p == nil || p.ReadyAccount != want || storeLive(t, sw) != "<absent>" {
			t.Fatalf("readiness = %+v, %v; want %q with empty shared credentials", p, err, want)
		}
	}
	runTick(true)
	state("")
	runTick(false)
	state("2")
	for _, args := range [][]string{{"status", "--json"}, {"auto", "status"}, {"auto", "status", "--json"}} {
		if code, out, msg := runCLI(t, args, false, false); code != 0 || !strings.Contains(out, "Account-2 ready") {
			t.Fatalf("%v: %d %s %s", args, code, out, msg)
		}
	}
	if code, _, msg := runCLI(t, []string{"models", "2", "opus"}, false, false); code != 0 {
		t.Fatal(msg)
	}
	if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 23 || rec.execs != 1 || !strings.Contains(storeLive(t, sw), "at-f3") {
		t.Fatalf("stale timer choice won at native start: %d %s", code, msg)
	}
}

func TestRecoveredNativePIDExitsBeforeNextAccountStarts(t *testing.T) {
	if os.Getenv("TYCSWAP_TEST_PARKED_CHILD") == "1" {
		sw, err := core.New(store.Options{Clock: testutil.FixedClock(t, fableTickNow), OAuth: &oauth.FakeClient{}, Stderr: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		sw.Store.Platform = platform.Linux
		useSwitcher(t, sw)
		startResolve = func(string) (string, error) { return "/verified/claude", nil }
		startExec = func(_ string, _ []string, env []string) (int, error) {
			if !validMythosDigest(envValue(env, recoveredFableEnv)) {
				t.Fatal("fake native process did not receive its bound identity")
			}
			entersFableStore(t, sw, env, "startup")
			return 23, nil
		}
		if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 23 {
			t.Fatalf("child: %d %s", code, msg)
		}
		return
	}
	sw, rec := fableStartLogin(t, fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"}, off: true, usage: map[string][3]float64{"2": {10, 10, 31}, "3": {10, 10, 45}}})
	signInOwnLogin(t, sw, "4")
	startResolve = func(string) (string, error) { return "/verified/claude", nil }
	if code, _, msg := runCLI(t, []string{"models", "1", "opus"}, false, false); code != 0 {
		t.Fatal(msg)
	}
	cmd := exec.Command(os.Args[0], "-test.run", "^TestRecoveredNativePIDExitsBeforeNextAccountStarts$")
	cmd.Env = append(os.Environ(), "TYCSWAP_TEST_PARKED_CHILD=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native start fixture: %s, %v", out, err)
	}
	r, err := store.ReadFableReaders(sw.BackupDir())
	if err != nil || len(r.PIDs) != 1 || r.PIDs[0] != cmd.Process.Pid || r.InUse() || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatalf("completed native reader: %+v, %v", r, err)
	}
	t.Run("the ended session is resumed", func(t *testing.T) {
		if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable", "--resume", hookSession}, false, false); code != 23 || rec.execs != 1 {
			t.Fatalf("resume: %d %s", code, msg)
		}
		onAnOwnLogin(t, rec.env)
		if r, err := store.ReadFableReaders(sw.BackupDir()); err != nil || r.Identity != envValue(rec.env, recoveredFableEnv) || len(r.PIDs) != 1 || r.PIDs[0] != os.Getpid() {
			t.Fatalf("the store is not prepared for the resume: %+v, %v", r, err)
		}
		entersFableStore(t, sw, rec.env, "resume")
		if !strings.Contains(storeLive(t, sw), "at-f2") {
			t.Fatal("the resume changed the store's login")
		}
	})
	// The resumed session ended as well.
	if err := os.RemoveAll(filepath.Join(sw.BackupDir(), "links")); err != nil {
		t.Fatal(err)
	}
	writeRecords(t, sw.BackupDir(), map[string]string{})
	writeFableReaders(t, sw.BackupDir(), r.Identity, r.PIDs...)
	path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, strings.ReplaceAll(string(b), `"pct":31`, `"pct":100`))
	if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 23 || rec.execs != 2 || !strings.Contains(storeLive(t, sw), "at-f3") {
		t.Fatalf("new fresh native start: %d %s", code, msg)
	}
	onAnOwnLogin(t, rec.env)
	if digest := envValue(rec.env, recoveredFableEnv); digest != store.AccountIdentityDigest(fableEmail("3"), "") {
		t.Fatalf("the refill's identity = %q", digest)
	}
	entersFableStore(t, sw, rec.env, "startup")
}

// entersFableStore runs the hook of the start that launched with env and
// checks it moves the session into the Fable store.
func entersFableStore(t *testing.T, sw *core.Switcher, env []string, source string) {
	t.Helper()
	link, digest := envValue(env, secureStorageEnv), envValue(env, recoveredFableEnv)
	runHook(t, link, source, hookSession, hookFable, map[string]string{recoveredFableEnv: digest, startFamilyEnv: "fable"})
	checkLinkTarget(t, link, paths.FableStoreDir(sw.BackupDir()))
	if got, err := reporting.SessionBinding(sw.BackupDir(), hookSession); err != nil || got != "fable/"+digest {
		t.Fatalf("binding = %q, %v; want the recovered login", got, err)
	}
}

func startHoldProcess(t *testing.T, testPattern string) (*exec.Cmd, io.WriteCloser) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run", testPattern)
	cmd.Env = append(os.Environ(), "TYCSWAP_TEST_HOLD_PID=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1)
	if _, err := io.ReadFull(out, buf); err != nil {
		_ = in.Close()
		_ = cmd.Wait()
		t.Fatalf("hold process did not start: %v", err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Wait()
	})
	return cmd, in
}

func stopHoldProcess(cmd *exec.Cmd, in io.WriteCloser) {
	_ = in.Close()
	_ = cmd.Wait()
}

func TestParkedFableRefillsWithoutStartMarks(t *testing.T) {
	newParked := func(t *testing.T) (*core.Switcher, *startRecord) {
		t.Helper()
		fx := fableTickFixture{
			def:      "7",
			live:     "1",
			accounts: []string{"1", "2", "3", "4", "5", "6", "7"},
			logins:   []string{"1", "2", "3", "4", "5", "6"},
			usage: map[string][3]float64{
				"1": {10, 10, 10},
				"2": {10, 10, 5},
				"3": {10, 10, 5},
				"4": {10, 10, 100},
				"5": {10, 10, 0},
				"6": {10, 10, 15},
				"7": {10, 10, 10},
			},
		}
		sw, rec := fableStartLogin(t, fx)
		signInOwnLogin(t, sw, fx.def)
		startResolve = func(string) (string, error) { return "/verified/claude", nil }
		setRecord(t, sw, "2", "plan", "Pro", store.FableMarkKey, false)
		setRecord(t, sw, "3", store.ModelsKey, []string{"opus"})
		setRecord(t, sw, "5", "disabled", true)
		if code, _, msg := runCLI(t, []string{"models", "1", "opus"}, false, false); code != 0 {
			t.Fatal(msg)
		}
		if parked, err := store.FableAllocationParked(sw.BackupDir()); err != nil || !parked || storeLive(t, sw) != "<absent>" {
			t.Fatalf("expected parked empty store: parked=%v err=%v live=%s", parked, err, storeLive(t, sw))
		}
		return sw, rec
	}

	t.Run("no start marks picks eligible account", func(t *testing.T) {
		sw, rec := newParked(t)
		fableTick(sw, settings.Load(sw.BackupDir()), func(autoswitch.Event) {}, false)
		wantDigest := store.AccountIdentityDigest(fableEmail("6"), "")
		p, err := sw.ParkingStatus()
		if err != nil || p == nil || p.ReadyAccount != "6" || p.Identity != wantDigest || storeLive(t, sw) != "<absent>" {
			t.Fatalf("tick ready = %+v, %v; live=%s; want Account-6 ready with empty store", p, err, storeLive(t, sw))
		}
		code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false)
		if code != 23 || rec.execs != 1 {
			t.Fatalf("fresh native start without marks: code=%d execs=%d msg=%s", code, rec.execs, msg)
		}
		onAnOwnLogin(t, rec.env)
		if envValue(rec.env, recoveredFableEnv) != wantDigest || !strings.Contains(storeLive(t, sw), "at-f6") {
			t.Fatalf("wrong recovered login: digest=%q live=%s", envValue(rec.env, recoveredFableEnv), storeLive(t, sw))
		}
		if parked, err := store.FableAllocationParked(sw.BackupDir()); err != nil || parked {
			t.Fatalf("parked after recovery: %v, %v", parked, err)
		}
		r, err := store.ReadFableReaders(sw.BackupDir())
		if err != nil || r.Identity != wantDigest || len(r.PIDs) != 1 || r.PIDs[0] != os.Getpid() {
			t.Fatalf("readers = %+v, %v", r, err)
		}
	})

	t.Run("the refill reads no mark", func(t *testing.T) {
		sw, rec := newParked(t)
		setRecord(t, sw, "6", store.NoStartKey, true)
		fableTick(sw, settings.Load(sw.BackupDir()), func(autoswitch.Event) {}, false)
		if p, err := sw.ParkingStatus(); err != nil || p == nil || p.ReadyAccount != "6" || storeLive(t, sw) != "<absent>" {
			t.Fatalf("tick ready = %+v, %v; want the marked Account-6", p, err)
		}
		if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 23 || rec.execs != 1 || !strings.Contains(storeLive(t, sw), "at-f6") {
			t.Fatalf("start: code=%d execs=%d msg=%s live=%s", code, rec.execs, msg, storeLive(t, sw))
		}
	})
}

func TestRecoveredFableStartWithOtherSessionsRunning(t *testing.T) {
	if os.Getenv("TYCSWAP_TEST_HOLD_PID") == "1" {
		_, _ = os.Stdout.Write([]byte{'!'})
		_, _ = io.ReadAll(os.Stdin)
		return
	}
	if childArgs := os.Getenv("TYCSWAP_TEST_RECOVERED_CHILD_ARGS"); childArgs != "" {
		clk := testutil.FixedClock(t, fableTickNow)
		sw, err := core.New(store.Options{Clock: clk, OAuth: &oauth.FakeClient{}, Stderr: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		sw.Store.Platform = platform.Linux
		useSwitcher(t, sw)
		startResolve = func(string) (string, error) { return "/verified/claude", nil }
		startExec = func(_ string, _ []string, env []string) (int, error) {
			if !validMythosDigest(envValue(env, recoveredFableEnv)) {
				t.Fatal("fake native process did not receive its bound identity")
			}
			return 23, nil
		}
		if code, _, msg := runCLI(t, strings.Fields(childArgs), false, false); code != 23 {
			t.Fatalf("child %q: %d %s", childArgs, code, msg)
		}
		return
	}

	const selfPat = "^TestRecoveredFableStartWithOtherSessionsRunning$"
	fx := fableTickFixture{
		def:    "4",
		live:   "1",
		logins: []string{"1", "2", "3"},
		off:    true,
		usage: map[string][3]float64{
			"1": {10, 10, 10},
			"2": {10, 10, 21},
			"3": {10, 10, 41},
			"4": {10, 10, 10},
		},
	}
	sw, rec := fableStartLogin(t, fx)
	signInOwnLogin(t, sw, fx.def)
	startResolve = func(string) (string, error) { return "/verified/claude", nil }
	if code, _, msg := runCLI(t, []string{"models", "1", "opus"}, false, false); code != 0 {
		t.Fatal(msg)
	}

	runChildStart := func(args string) int {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run", selfPat)
		cmd.Env = append(os.Environ(), "TYCSWAP_TEST_RECOVERED_CHILD_ARGS="+args)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child start %q failed: %s, %v", args, out, err)
		}
		return cmd.Process.Pid
	}

	// Recover on Account-2, the account with the most room, and let the
	// process exit.
	firstPID := runChildStart("start -- claude --model fable")
	digest2 := store.AccountIdentityDigest(fableEmail("2"), "")
	r, err := store.ReadFableReaders(sw.BackupDir())
	if err != nil || r.Identity != digest2 || len(r.PIDs) != 1 || r.PIDs[0] != firstPID || r.InUse() || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatalf("after initial recovery exit: reader=%+v err=%v live=%s", r, err, storeLive(t, sw))
	}

	// Start a live default-login session and a live independent Mythos session.
	defCmd, _ := startHoldProcess(t, selfPat)
	mythosCmd, _ := startHoldProcess(t, selfPat)
	const (
		defSessID    = "22222222-1111-4111-8111-000000000001"
		mythosSessID = "22222222-1111-4111-8111-000000000002"
		fableSessID  = "22222222-1111-4111-8111-000000000003"
	)
	writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", fmt.Sprint(defCmd.Process.Pid)+".json"),
		fmt.Sprintf(`{"pid":%d,"sessionId":%q}`, defCmd.Process.Pid, defSessID))
	writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", fmt.Sprint(mythosCmd.Process.Pid)+".json"),
		fmt.Sprintf(`{"pid":%d,"sessionId":%q}`, mythosCmd.Process.Pid, mythosSessID))
	if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), defSessID, "opus", "", sw.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	digest4 := store.AccountIdentityDigest(fableEmail("4"), "")
	if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), mythosSessID, "mythos", "mythos/"+digest4, sw.Clk.Now()); err != nil {
		t.Fatal(err)
	}

	// Same account still has room: a fresh native Fable start launches on Account-2.
	secondPID := runChildStart("start -- claude --model fable")
	r, err = store.ReadFableReaders(sw.BackupDir())
	if err != nil || r.Identity != digest2 || len(r.PIDs) != 1 || r.PIDs[0] != secondPID || r.InUse() || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatalf("after same-account start exit: reader=%+v err=%v live=%s", r, err, storeLive(t, sw))
	}

	// Exhaust Account-2; Account-3 still has room.
	usagePath := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	rawUsage, err := os.ReadFile(usagePath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, usagePath, strings.ReplaceAll(string(rawUsage), `"pct":21`, `"pct":100`))

	// A live Fable-store session keeps Account-2 in place.
	fableCmd, fableIn := startHoldProcess(t, selfPat)
	fableReg := filepath.Join(sw.DefaultProfileDir(), "sessions", fmt.Sprint(fableCmd.Process.Pid)+".json")
	writeFile(t, fableReg, fmt.Sprintf(`{"pid":%d,"sessionId":%q}`, fableCmd.Process.Pid, fableSessID))
	if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), fableSessID, "fable", "fable", sw.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 1 || rec.execs != 0 || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatalf("live Fable session did not hold login: code=%d execs=%d msg=%s", code, rec.execs, msg)
	}
	if _, err := sw.SwitchFable("3", true); err == nil {
		t.Fatal("manual switch moved recovered store while Fable session lived")
	}
	stopHoldProcess(fableCmd, fableIn)
	_ = os.Remove(fableReg)

	// A live registered reader keeps Account-2 in place.
	readerCmd, readerIn := startHoldProcess(t, selfPat)
	readersPath := filepath.Join(paths.FableScopeDir(sw.BackupDir()), "recovered-readers.json")
	origReaders, err := os.ReadFile(readersPath)
	if err != nil {
		t.Fatal(err)
	}
	liveReaderRaw, err := json.Marshal(store.FableReaders{Identity: digest2, PIDs: []int{readerCmd.Process.Pid}})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, readersPath, string(liveReaderRaw))
	if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 1 || rec.execs != 0 || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatalf("live registered reader did not hold login: code=%d execs=%d msg=%s", code, rec.execs, msg)
	}
	stopHoldProcess(readerCmd, readerIn)
	writeFile(t, readersPath, string(origReaders))

	// An unidentified live process keeps Account-2 in place.
	unkCmd, unkIn := startHoldProcess(t, selfPat)
	unkReg := filepath.Join(sw.DefaultProfileDir(), "sessions", fmt.Sprint(unkCmd.Process.Pid)+".json")
	writeFile(t, unkReg, fmt.Sprintf(`{"pid":%d,"sessionId":"unidentified-session"}`, unkCmd.Process.Pid))
	if code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false); code != 1 || rec.execs != 0 || !strings.Contains(storeLive(t, sw), "at-f2") {
		t.Fatalf("unidentified live process did not hold login: code=%d execs=%d msg=%s", code, rec.execs, msg)
	}
	if _, err := sw.SwitchFable("3", true); err == nil {
		t.Fatal("manual switch moved recovered store while unidentified process lived")
	}
	stopHoldProcess(unkCmd, unkIn)
	_ = os.Remove(unkReg)

	// With only the live default and Mythos sessions running, start moves to Account-3.
	code, _, msg := runCLI(t, []string{"start", "--", "claude", "--model", "fable"}, false, false)
	if code != 23 || rec.execs != 1 || !strings.Contains(storeLive(t, sw), "at-f3") {
		t.Fatalf("exhausted recovered start with default+Mythos sessions: code=%d execs=%d live=%s msg=%s", code, rec.execs, storeLive(t, sw), msg)
	}
	digest3 := store.AccountIdentityDigest(fableEmail("3"), "")
	onAnOwnLogin(t, rec.env)
	if envValue(rec.env, recoveredFableEnv) != digest3 {
		t.Fatalf("new identity = %q, want %q", envValue(rec.env, recoveredFableEnv), digest3)
	}
	if r, err = store.ReadFableReaders(sw.BackupDir()); err != nil || r.Identity != digest3 || len(r.PIDs) != 1 || r.PIDs[0] != os.Getpid() {
		t.Fatalf("updated readers = %+v, %v", r, err)
	}
}

// onAnOwnLogin checks the child came up on a start account's own login.
func onAnOwnLogin(t *testing.T, env []string) {
	t.Helper()
	target, err := os.Readlink(envValue(env, secureStorageEnv))
	if err != nil || filepath.Dir(target) != filepath.Dir(store.MythosLoginDir(paths.GetBackupRoot(), "own", "")) {
		t.Fatalf("the child came up on %q, want a start account's own login: %v", target, err)
	}
}
