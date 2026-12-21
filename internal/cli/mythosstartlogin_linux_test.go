//go:build linux

// Tests that a Mythos start, fresh or a resume, begins on a start login and
// leaves it from its SessionStart hook on.
package cli

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

const (
	spentStartLoginNotice = "tycswap start: Starting on start login Account-2, which is at its limit; auto-switch moves the session to a Mythos login with room once it is up.\n"
	startLoginSession     = "11111111-2222-4333-8444-000000000119"
)

var lateMythosReset = time.Date(2026, 11, 28, 9, 59, 0, 0, time.Local).UTC().Format(time.RFC3339)

// mythosStartLoginFixture: Account-2 is a start login whose Mythos login is
// at its limit, Account-3 an unmarked Mythos login with room and the selected
// one, accounts 1 and 4 start logins without a ready Mythos login. It returns
// both Mythos logins.
func mythosStartLoginFixture(t *testing.T, off bool) (*core.Switcher, *startRecord, string, string) {
	t.Helper()
	sw, rec := fableStartLogin(t, fableTickFixture{def: "1", off: off, usage: map[string][3]float64{
		"1": {5, 15, 25}, "2": {5, 15, 100}, "3": {5, 15, 30}, "4": {1, 1, 1},
	}}, "1", "2", "4")
	spent, room := addMythosTestLogins(t, sw)
	if err := store.SelectMythosLogin(sw.BackupDir(), room); err != nil {
		t.Fatal(err)
	}
	startResolve = func(name string) (string, error) { return filepath.Join("/fixture", name), nil }
	return sw, rec, spent, room
}

// selectedUnmarkedMythosLogin gives Account-4 a Mythos login with room,
// unmarks it as a start login and selects it; it returns the login.
func selectedUnmarkedMythosLogin(t *testing.T, sw *core.Switcher) string {
	t.Helper()
	dir := store.MythosLoginDir(sw.BackupDir(), fableEmail("4"), "")
	writeFile(t, filepath.Join(dir, ".credentials.json"), dryCreds("mythos-4", "refresh-4"))
	setRecord(t, sw, "4", "startLogin", false)
	writeMythosTestUsage(t, sw, "4", 10, 10, lateMythosReset, lateMythosReset)
	if err := store.SelectMythosLogin(sw.BackupDir(), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func loggedStart(t *testing.T, sw *core.Switcher, notice string) bool {
	t.Helper()
	line := strings.TrimSuffix(strings.TrimPrefix(notice, "tycswap start: "), "\n")
	return strings.Contains(readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")), "start: "+line)
}

func TestMythosStartBeginsOnAStartLoginAtItsLimit(t *testing.T) {
	for _, route := range []struct {
		name   string
		args   []string
		queued bool
	}{
		{"start --mythos", []string{"--mythos"}, false},
		{"launcher", []string{"--", "claude", "--model", fixtureMythosModel}, false},
		{"next start", nil, true},
	} {
		t.Run(route.name, func(t *testing.T) {
			sw, rec, spent, _ := mythosStartLoginFixture(t, false)
			if route.queued {
				expectStartCode(t, 0, "--next", "mythos")
			}
			msg := expectStartCode(t, 23, route.args...)
			assertNativeStore(t, rec.env, spent)
			if msg != spentStartLoginNotice || !loggedStart(t, sw, spentStartLoginNotice) {
				t.Fatalf("start notice %q, logged %t; want %q", msg, loggedStart(t, sw, spentStartLoginNotice), spentStartLoginNotice)
			}
			if envValue(rec.env, startFamilyEnv) != mythosFamily || envValue(rec.env, startHoldEnv) != "" {
				t.Fatalf("child environment: family %q, hold %q", envValue(rec.env, startFamilyEnv), envValue(rec.env, startHoldEnv))
			}
		})
	}
}

// startOnStartLogin starts a Mythos session with args (default --mythos),
// checks that its link is on login and returns the link.
func startOnStartLogin(t *testing.T, rec *startRecord, login string, args ...string) string {
	t.Helper()
	if args == nil {
		args = []string{"--mythos"}
	}
	expectStartCode(t, 23, args...)
	return assertNativeStore(t, rec.env, login)
}

// sessionStartHook runs the SessionStart hook of the session on link, as
// Claude Code reports source, session and model ("" for none).
func sessionStartHook(t *testing.T, rec *startRecord, link, source, session, model string) {
	t.Helper()
	t.Setenv(secureStorageEnv, link)
	t.Setenv(startFamilyEnv, envValue(rec.env, startFamilyEnv))
	t.Setenv(startReturnEnv, envValue(rec.env, startReturnEnv))
	input := fmt.Sprintf(`{"source":%q,"session_id":%q}`, source, session)
	if model != "" {
		input = fmt.Sprintf(`{"source":%q,"session_id":%q,"model":%q}`, source, session, model)
	}
	if code, out, msg := runCodex(t, input, "start", "--started"); code != 0 || out != "" || msg != "" {
		t.Fatalf("SessionStart hook: %d %q %q", code, out, msg)
	}
	testutil.Unsetenv(t, secureStorageEnv)
	testutil.Unsetenv(t, startFamilyEnv)
	testutil.Unsetenv(t, startReturnEnv)
}

func tickMovedSession(t *testing.T, out string) bool {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		if event := decodeJSON(t, line); event["event"] == "switch" && event["sessionId"] == startLoginSession {
			return true
		}
	}
	return false
}

// movedByHook: the log has the hook's move of startLoginSession off Account-2.
func movedByHook(t *testing.T, sw *core.Switcher, to string) bool {
	t.Helper()
	line := "Session " + startLoginSession[:8] + " moved from Mythos login (Account-2) to Mythos login (Account-" + to + ") by hook"
	return strings.Contains(readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")), line)
}

func TestMythosSessionLeavesItsStartLoginAtItsSessionStartHook(t *testing.T) {
	t.Run("nothing moves it before the hook; the hook moves it", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		link := startOnStartLogin(t, rec, spent)
		for range 2 {
			if _, out, _ := runCodex(t, "", "auto", "--once", "--json"); tickMovedSession(t, out) {
				t.Fatalf("a tick moved the session before its SessionStart hook: %s", out)
			}
			requireLinkTarget(t, link, spent)
		}
		if code, out, msg := runCodex(t, "", "switch", "--store", "mythos", "3", "--json"); code != 0 || decodeJSON(t, out)["movedSessions"] != 0.0 {
			t.Fatalf("switch --store mythos: %d %s %s", code, out, msg)
		}
		requireLinkTarget(t, link, spent)
		sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, room)
		if !movedByHook(t, sw, "3") {
			t.Fatalf("no hook move in the log: %s", readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")))
		}
	})
	t.Run("a hook without a model moves it by the family start read", func(t *testing.T) {
		_, rec, spent, room := mythosStartLoginFixture(t, false)
		link := startOnStartLogin(t, rec, spent)
		sessionStartHook(t, rec, link, "startup", startLoginSession, "")
		requireLinkTarget(t, link, room)
	})
}

// The client refreshes its login's token as it comes up and holds that login's
// refresh lock meanwhile: the hook waits for it and then moves the session,
// since the session's first request follows the hook.
func TestMythosSessionStartHookWaitsForTheClientsRefresh(t *testing.T) {
	_, rec, spent, room := mythosStartLoginFixture(t, false)
	link := startOnStartLogin(t, rec, spent)
	lock := filepath.Join(spent, ".oauth_refresh.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		t.Fatal(err)
	}
	const held = 400 * time.Millisecond
	released := make(chan error, 1)
	go func() {
		time.Sleep(held)
		released <- os.Remove(lock)
	}()
	start := time.Now()
	sessionStartHook(t, rec, link, "startup", startLoginSession, "")
	took := time.Since(start)
	if err := <-released; err != nil {
		t.Fatal(err)
	}
	if target, _ := os.Readlink(link); target != room || took < held {
		t.Fatalf("after a hook of %s the link points to %s, want %s once the refresh had ended", took, target, room)
	}
}

// A print-mode session draws no status line: the hook alone moves it, else
// the tick once a login has room. No status line runs here.
func TestMythosPrintModeSessionLeavesItsStartLogin(t *testing.T) {
	printMode := []string{"--", "claude", "-p", "--model", fixtureMythosModel, "say hi"}
	t.Run("its SessionStart hook moves it", func(t *testing.T) {
		_, rec, spent, room := mythosStartLoginFixture(t, false)
		link := startOnStartLogin(t, rec, spent, printMode...)
		sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, room)
	})
	t.Run("the tick moves it once a login has room", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		link := startOnStartLogin(t, rec, spent, printMode...)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, lateMythosReset)
		sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, spent)
		writeMythosTestUsage(t, sw, "3", 53, 30, lateMythosReset, lateMythosReset)
		if _, out, msg := runCodex(t, "", "auto", "--once", "--json"); !tickMovedSession(t, out) {
			t.Fatalf("the tick did not move the session: %s %s", out, msg)
		}
		requireLinkTarget(t, link, room)
	})
}

const previousStartLoginMythosEnv = "TYCSWAP_TEST_PREVIOUS_START_LOGIN_MYTHOS"

// TestMythosStartLoginPreviousSession is the first run of startLoginSession
// for recordedMythosSession, in a child process; alone it does nothing. On the
// Fable store it is a Fable session.
func TestMythosStartLoginPreviousSession(t *testing.T) {
	dir := os.Getenv(previousStartLoginMythosEnv)
	if dir == "" {
		return
	}
	root := paths.GetBackupRoot()
	link, err := reporting.CreateSessionLink(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	family, scope := mythosFamily, "mythos/"+filepath.Base(dir)
	if dir == fableStoreDir() {
		family, scope = "fable", "fable"
	} else if !isMythosDirectory(root, dir) {
		family, scope = "opus", ""
	}
	if err := reporting.BindSessionLink(root, startLoginSession, link, family, scope, time.Now()); err != nil {
		t.Fatal(err)
	}
}

// recordedMythosSession leaves startLoginSession as its first run on the login
// Mythos login dir leaves it: bound there by a process that has ended.
func recordedMythosSession(t *testing.T, dir string) {
	t.Helper()
	child := exec.Command(os.Args[0], "-test.run=^TestMythosStartLoginPreviousSession$")
	child.Env = append(os.Environ(), previousStartLoginMythosEnv+"="+dir)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("previous session: %s %v", out, err)
	}
}

func TestMythosResumeBeginsOnAStartLogin(t *testing.T) {
	const fork = "11111111-2222-4333-8444-000000000120"
	for _, route := range []struct {
		name     string
		args     []string
		recorded bool
		hookID   string
	}{
		{"--resume ID with --model", []string{"--resume", startLoginSession, "--model", fixtureMythosModel}, true, startLoginSession},
		{"--resume ID without --model", []string{"--resume", startLoginSession}, true, startLoginSession},
		{"--resume ID without a recorded login", []string{"--resume", startLoginSession, "--model", fixtureMythosModel}, false, startLoginSession},
		{"the picker", []string{"--resume", "--model", fixtureMythosModel}, true, startLoginSession},
		{"--continue", []string{"--continue", "--model", fixtureMythosModel}, true, startLoginSession},
		{"--fork-session", []string{"--resume", startLoginSession, "--fork-session", "--model", fixtureMythosModel}, true, fork},
		{"--from-pr", []string{"--from-pr", "7", "--model", fixtureMythosModel}, false, startLoginSession},
	} {
		t.Run(route.name, func(t *testing.T) {
			sw, rec, spent, room := mythosStartLoginFixture(t, false)
			if route.recorded {
				recordedMythosSession(t, room)
			}
			msg := expectStartCode(t, 23, append([]string{"--", "claude"}, route.args...)...)
			link := assertNativeStore(t, rec.env, spent)
			if msg != spentStartLoginNotice || !loggedStart(t, sw, spentStartLoginNotice) {
				t.Fatalf("start notice %q; want %q", msg, spentStartLoginNotice)
			}
			sessionStartHook(t, rec, link, "resume", route.hookID, fixtureMythosModel)
			requireLinkTarget(t, link, room)
		})
	}
}

func TestMythosResumeReturnsToItsRecordedLogin(t *testing.T) {
	resume := []string{"--", "claude", "--resume", startLoginSession, "--model", fixtureMythosModel}
	t.Run("the recorded login has room", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		selectedUnmarkedMythosLogin(t, sw)
		recordedMythosSession(t, room)
		link := startOnStartLogin(t, rec, spent, resume...)
		sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, room)
		if !movedByHook(t, sw, "3") {
			t.Fatalf("no hook move in the log: %s", readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")))
		}
	})
	t.Run("the recorded login has no room", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		other := selectedUnmarkedMythosLogin(t, sw)
		recordedMythosSession(t, room)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, lateMythosReset)
		if msg := expectStartCode(t, 23, resume...); msg != spentStartLoginNotice {
			t.Fatalf("start notice %q; want %q", msg, spentStartLoginNotice)
		}
		link := assertNativeStore(t, rec.env, spent)
		sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, other)
	})
	t.Run("a resume that ended on the start login before its return", func(t *testing.T) {
		_, rec, spent, room := mythosStartLoginFixture(t, false)
		recordedMythosSession(t, room)
		recordedMythosSession(t, spent)
		if msg := expectStartCode(t, 23, resume...); msg != spentStartLoginNotice {
			t.Fatalf("start notice %q; want %q", msg, spentStartLoginNotice)
		}
		link := assertNativeStore(t, rec.env, spent)
		sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, room)
	})
	t.Run("auto-switch off", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, true)
		recordedMythosSession(t, room)
		const plain = "tycswap start: Starting on start login Account-2, which is at its limit.\n"
		if msg := expectStartCode(t, 23, resume...); msg != plain || !loggedStart(t, sw, plain) {
			t.Fatalf("start notice %q; want %q", msg, plain)
		}
		link := assertNativeStore(t, rec.env, spent)
		sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, room)
	})
}

func TestMythosStartLoginExplicitAccount(t *testing.T) {
	t.Run("a start login at its limit while another has room", func(t *testing.T) {
		sw, rec, spent, _ := mythosStartLoginFixture(t, false)
		if msg := expectStartCode(t, 23, "--mythos", "--account", "2"); msg != spentStartLoginNotice || !loggedStart(t, sw, spentStartLoginNotice) {
			t.Fatalf("notice %q", msg)
		}
		assertNativeStore(t, rec.env, spent)
	})
	t.Run("a start login at its limit while none has room", func(t *testing.T) {
		sw, rec, spent, _ := mythosStartLoginFixture(t, false)
		writeMythosTestUsage(t, sw, "2", 100, 100, lateMythosReset, lateMythosReset)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, lateMythosReset)
		want := "tycswap start: Starting on start login Account-2, which is at its limit: no available Mythos login has quota for mythos; Account-2 returns Nov 28 09:59.\n"
		if msg := expectStartCode(t, 23, "--mythos", "--account", "2"); msg != want || rec.execs != 1 {
			t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, want)
		}
		assertNativeStore(t, rec.env, spent)
	})
	// Its organization may leave Mythos out: the session comes up on a start
	// login, and its hook places it where one that came up on the account's
	// login goes: with auto-switch on the selection, off the account's login.
	for _, tc := range []struct {
		off    bool
		notice string
		ret    bool
	}{
		{false, "tycswap start: Starting on start login Account-2, which is at its limit; auto-switch places the session once it is up.\n", false},
		{true, "tycswap start: Starting on start login Account-2, which is at its limit; the session moves to Account-3's Mythos login once it is up.\n", true},
	} {
		t.Run(fmt.Sprintf("an account that is no start login, auto-switch off %t", tc.off), func(t *testing.T) {
			sw, rec, spent, room := mythosStartLoginFixture(t, tc.off)
			selected := selectedUnmarkedMythosLogin(t, sw)
			if msg := expectStartCode(t, 23, "--mythos", "--account", "3"); msg != tc.notice || !loggedStart(t, sw, tc.notice) {
				t.Fatalf("notice %q; want %q", msg, tc.notice)
			}
			link := assertNativeStore(t, rec.env, spent)
			want, ret := selected, ""
			if tc.ret {
				want, ret = room, filepath.Base(room)
			}
			if digest, err := store.SelectedMythosDigest(sw.BackupDir()); envValue(rec.env, startReturnEnv) != ret || err != nil || digest != filepath.Base(selected) {
				t.Fatalf("return %q, selection %q (%v)", envValue(rec.env, startReturnEnv), digest, err)
			}
			sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
			requireLinkTarget(t, link, want)
		})
	}
	t.Run("an account that is no start login seeds an empty selection", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		if err := os.Remove(filepath.Join(sw.BackupDir(), "mythos", "selected")); err != nil {
			t.Fatal(err)
		}
		startOnStartLogin(t, rec, spent, "--mythos", "--account", "3")
		if digest, err := store.SelectedMythosDigest(sw.BackupDir()); err != nil || digest != filepath.Base(room) {
			t.Fatalf("selection %q (%v), want Account-3's login", digest, err)
		}
	})
	t.Run("an account that is no start login, its hook missed", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, true)
		selectedUnmarkedMythosLogin(t, sw)
		link := startOnStartLogin(t, rec, spent, "--mythos", "--account", "3")
		for _, key := range []string{startFamilyEnv, startReturnEnv} {
			t.Setenv(key, envValue(rec.env, key))
		}
		sessionStatus(t, link, startLoginSession, fixtureMythosModel, true)
		requireLinkTarget(t, link, room)
	})
	t.Run("an account that is no start login, every login at its limit", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, true)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, lateMythosReset)
		const want = "tycswap start: Starting on start login Account-2, which is at its limit; once it is up the session moves to Account-3's Mythos login, which is at its limit and returns Nov 28 09:59.\n"
		if msg := expectStartCode(t, 23, "--mythos", "--account", "3"); msg != want || rec.execs != 1 {
			t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, want)
		}
		assertNativeStore(t, rec.env, spent)
		if envValue(rec.env, startReturnEnv) != filepath.Base(room) {
			t.Fatalf("return %q", envValue(rec.env, startReturnEnv))
		}
	})
	// With auto-switch off the session goes to the account's Mythos login also
	// at its limit, from its hook or, the hook missed, its status line, and
	// stays there; with auto-switch on it stays on the start login with room.
	for _, tc := range []struct {
		off    bool
		route  string
		notice string
	}{
		{true, "hook", "tycswap start: Starting on start login Account-4; once it is up the session moves to Account-3's Mythos login, which is at its limit and returns Nov 28 09:59.\n"},
		{true, "status line", "tycswap start: Starting on start login Account-4; once it is up the session moves to Account-3's Mythos login, which is at its limit and returns Nov 28 09:59.\n"},
		{false, "hook", "tycswap start: Starting on start login Account-4; auto-switch places the session once it is up.\n"},
	} {
		t.Run(fmt.Sprintf("an account that is no start login at its limit, auto-switch off %t, %s", tc.off, tc.route), func(t *testing.T) {
			sw, rec, _, room := mythosStartLoginFixture(t, tc.off)
			four := store.MythosLoginDir(sw.BackupDir(), fableEmail("4"), "")
			writeFile(t, filepath.Join(four, ".credentials.json"), dryCreds("mythos-4", "refresh-4"))
			writeMythosTestUsage(t, sw, "4", 10, 10, lateMythosReset, lateMythosReset)
			writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, lateMythosReset)
			msg := expectStartCode(t, 23, "--mythos", "--account", "3")
			link := assertNativeStore(t, rec.env, four)
			want, ret := room, filepath.Base(room)
			if !tc.off {
				want, ret = four, ""
			}
			if msg != tc.notice || !loggedStart(t, sw, tc.notice) || envValue(rec.env, startReturnEnv) != ret {
				t.Fatalf("notice %q, return %q; want %q and %q", msg, envValue(rec.env, startReturnEnv), tc.notice, ret)
			}
			if tc.route == "hook" {
				sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
			} else {
				for _, key := range []string{startFamilyEnv, startReturnEnv} {
					t.Setenv(key, envValue(rec.env, key))
				}
			}
			for range 2 {
				sessionStatus(t, link, startLoginSession, fixtureMythosModel, true)
				requireLinkTarget(t, link, want)
			}
		})
	}
	t.Run("an account that is no start login, no start login ready", func(t *testing.T) {
		_, rec, spent, room := mythosStartLoginFixture(t, false)
		if err := os.RemoveAll(spent); err != nil {
			t.Fatal(err)
		}
		if msg := expectStartCode(t, 23, "--mythos", "--account", "3"); msg != "" {
			t.Fatalf("notice %q", msg)
		}
		assertNativeStore(t, rec.env, room)
		if envValue(rec.env, startReturnEnv) != "" {
			t.Fatalf("return %q", envValue(rec.env, startReturnEnv))
		}
	})
	t.Run("the terminal menu's login check takes the account's login", func(t *testing.T) {
		_, rec, spent, room := mythosStartLoginFixture(t, false)
		var out bytes.Buffer
		if code := startCommandFor("tycswap", []string{"--mythos", "--account", "3"}, ioStreams{out: &out, err: &out}, room); code != 23 || rec.execs != 1 {
			t.Fatalf("menu start %d, %d launches: %s", code, rec.execs, &out)
		}
		assertNativeStore(t, rec.env, spent)
		if code := startCommandFor("tycswap", []string{"--mythos", "--account", "3"}, ioStreams{out: &out, err: &out}, spent); code != 1 || rec.execs != 1 {
			t.Fatalf("a changed login launched: %d, %d launches: %s", code, rec.execs, &out)
		}
	})
	t.Run("a start without an account drops an inherited return", func(t *testing.T) {
		_, rec, spent, room := mythosStartLoginFixture(t, false)
		t.Setenv(startReturnEnv, filepath.Base(room))
		startOnStartLogin(t, rec, spent)
		if envValue(rec.env, startReturnEnv) != "" {
			t.Fatalf("inherited return %q", envValue(rec.env, startReturnEnv))
		}
	})
	t.Run("auto-switch off", func(t *testing.T) {
		sw, rec, spent, _ := mythosStartLoginFixture(t, true)
		const plain = "tycswap start: Starting on start login Account-2, which is at its limit.\n"
		if msg := expectStartCode(t, 23, "--mythos", "--account", "2"); msg != plain || !loggedStart(t, sw, plain) {
			t.Fatalf("notice %q; want %q", msg, plain)
		}
		assertNativeStore(t, rec.env, spent)
	})
}

// A resume whose recorded Mythos login is at its limit starts where a fresh
// start does, with no start login marked too: on the login with room, else on
// the default login's fallback, else on a login at its limit as a fresh start
// does, naming the first return of any Mythos login; a direct launch, which
// nothing would move on, stays on its recorded login and names its return.
func TestMythosResumeLeavesItsSpentRecordedLogin(t *testing.T) {
	resume := []string{"--", "claude", "--resume", startLoginSession, "--model", fixtureMythosModel}
	unmarked := func(t *testing.T) (*core.Switcher, *startRecord, string, string) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		for _, num := range []string{"1", "2", "4"} {
			setRecord(t, sw, num, "startLogin", false)
		}
		writeMythosTestUsage(t, sw, "2", 100, 100, lateMythosReset, lateMythosReset)
		recordedMythosSession(t, spent)
		return sw, rec, spent, room
	}
	const bound = "tycswap start: Starting on Account-2's Mythos login, which is at its limit: no available Mythos login has quota for mythos; Account-2 returns Nov 28 09:59.\n"
	t.Run("another login has room", func(t *testing.T) {
		sw, rec, _, room := unmarked(t)
		notice := "tycswap start: Account-2's Mythos login, where this session last ran, is at its limit; resuming on Account-3.\n"
		if msg := expectStartCode(t, 23, resume...); msg != notice || !loggedStart(t, sw, notice) {
			t.Fatalf("notice %q; want %q", msg, notice)
		}
		assertNativeStore(t, rec.env, room)
	})
	// Account-3 returns first; Account-4 has Mythos room but no Mythos login.
	early := time.Date(2026, 11, 26, 8, 15, 0, 0, time.Local).UTC().Format(time.RFC3339)
	t.Run("no login has room", func(t *testing.T) {
		sw, rec, _, room := unmarked(t)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, early)
		const fresh = "tycswap start: Starting on Account-3's Mythos login, which is at its limit: no available Mythos login has quota for mythos; " +
			"Account-3 returns Nov 26 08:15; Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4.\n"
		if msg := expectStartCode(t, 23, "--mythos"); msg != fresh {
			t.Fatalf("fresh start: notice %q; want %q", msg, fresh)
		}
		if msg := expectStartCode(t, 23, resume...); msg != fresh || rec.execs != 2 {
			t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, fresh)
		}
		assertNativeStore(t, rec.env, room)
	})
	t.Run("only the default login has Mythos room", func(t *testing.T) {
		sw, rec, _, _ := unmarked(t)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, early)
		setRecord(t, sw, "1", store.MythosMarkKey, true)
		const notice = "tycswap start: No Mythos login has room; starting on the default login, Account-1.\n"
		if msg := expectStartCode(t, 23, resume...); msg != notice || !loggedStart(t, sw, notice) {
			t.Fatalf("notice %q; want %q", msg, notice)
		}
		assertNativeStore(t, rec.env, "")
	})
	t.Run("a direct launch", func(t *testing.T) {
		sw, rec, spent, _ := unmarked(t)
		links := filepath.Join(sw.BackupDir(), "links")
		if err := os.MkdirAll(links, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(links, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(links, 0700) })
		if msg := expectStartCode(t, 23, resume...); !strings.HasSuffix(msg, bound) || rec.execs != 1 {
			t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, bound)
		}
		// The default login's fallback is no Mythos login: a failed link stays bound.
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, early)
		setRecord(t, sw, "1", store.MythosMarkKey, true)
		if msg := expectStartCode(t, 23, resume...); !strings.HasSuffix(msg, bound) || rec.execs != 2 {
			t.Fatalf("only the default login has room: notice %q, %d launches; want %q", msg, rec.execs, bound)
		}
		if got := envValue(rec.env, secureStorageEnv); got != spent {
			t.Fatalf("direct launch on %q; want the recorded login %q", got, spent)
		}
	})
}

// A resume whose recorded Mythos login is unavailable (its account disabled
// or removed, the login signed out) starts where a new Mythos session does,
// linked or launched directly, and says so; its hook then leaves it on the
// login it got.
func TestMythosResumeLeavesAnUnavailableRecordedLogin(t *testing.T) {
	resume := []string{"--", "claude", "--resume", startLoginSession, "--model", fixtureMythosModel}
	const named = "tycswap start: Account-2's Mythos login, where this session last ran, is unavailable; resuming on Account-3.\n"
	const unnamed = "tycswap start: The Mythos login this session last ran on is unavailable; resuming on Account-3.\n"
	// The session last ran on Account-2's Mythos login, which has room; no
	// start login is marked.
	recorded := func(t *testing.T) (*core.Switcher, *startRecord, string, string) {
		sw, rec, last, room := mythosStartLoginFixture(t, false)
		for _, num := range []string{"1", "2", "4"} {
			setRecord(t, sw, num, "startLogin", false)
		}
		writeMythosTestUsage(t, sw, "2", 15, 30, lateMythosReset, lateMythosReset)
		recordedMythosSession(t, last)
		return sw, rec, last, room
	}
	for _, tc := range []struct {
		name, notice string
		lose         func(t *testing.T, sw *core.Switcher, last string)
	}{
		{"its account is disabled", named, func(t *testing.T, sw *core.Switcher, _ string) { setRecord(t, sw, "2", "disabled", true) }},
		{"its login is signed out", named, func(t *testing.T, _ *core.Switcher, last string) {
			if err := os.Remove(filepath.Join(last, ".credentials.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"its account is removed", unnamed, func(t *testing.T, sw *core.Switcher, _ string) {
			if err := sw.RemoveAccount("2", true); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, rec, last, room := recorded(t)
			tc.lose(t, sw, last)
			if msg := expectStartCode(t, 23, resume...); msg != tc.notice || !loggedStart(t, sw, tc.notice) {
				t.Fatalf("notice %q; want %q", msg, tc.notice)
			}
			link := assertNativeStore(t, rec.env, room)
			sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
			requireLinkTarget(t, link, room)
		})
	}
	t.Run("a direct launch", func(t *testing.T) {
		sw, rec, _, room := recorded(t)
		setRecord(t, sw, "2", "disabled", true)
		links := filepath.Join(sw.BackupDir(), "links")
		if err := os.MkdirAll(links, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(links, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(links, 0700) })
		if msg := expectStartCode(t, 23, resume...); !strings.HasSuffix(msg, named) {
			t.Fatalf("notice %q; want it to end with %q", msg, named)
		}
		if got := envValue(rec.env, secureStorageEnv); got != room {
			t.Fatalf("launched on %q, want %q", got, room)
		}
	})
	// With a start login marked the resume begins there; its hook must not
	// wait for the lost login but move it on to the login with room.
	t.Run("the hook moves it on from a start login", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		recordedMythosSession(t, selectedUnmarkedMythosLogin(t, sw))
		setRecord(t, sw, "4", "disabled", true)
		link := startOnStartLogin(t, rec, spent, resume...)
		sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
		requireLinkTarget(t, link, room)
	})
	// A ready recorded login is not lost: naming another account for the
	// resume is refused as before.
	t.Run("another account is named while the recorded login is ready", func(t *testing.T) {
		_, rec, _, _ := recorded(t)
		const refusal = "tycswap start: the session's recorded login is unavailable for this resume\n"
		if msg := expectStartCode(t, 1, append([]string{"--account", "3"}, resume...)...); msg != refusal || rec.execs != 0 {
			t.Fatalf("refusal %q, %d launches; want %q", msg, rec.execs, refusal)
		}
	})
	t.Run("no Mythos login has room", func(t *testing.T) {
		sw, rec, _, room := recorded(t)
		setRecord(t, sw, "2", "disabled", true)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, lateMythosReset)
		const notice = "tycswap start: Starting on Account-3's Mythos login, which is at its limit: no available Mythos login has quota for mythos; Account-3 returns Nov 28 09:59"
		if msg := expectStartCode(t, 23, resume...); !strings.HasPrefix(msg, notice) || rec.execs != 1 {
			t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, notice)
		}
		assertNativeStore(t, rec.env, room)
	})
	t.Run("only the default login has Mythos room", func(t *testing.T) {
		sw, rec, _, _ := recorded(t)
		setRecord(t, sw, "2", "disabled", true)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, lateMythosReset)
		setRecord(t, sw, "1", store.MythosMarkKey, true)
		const notice = "tycswap start: No Mythos login has room; starting on the default login, Account-1.\n"
		if msg := expectStartCode(t, 23, resume...); msg != notice {
			t.Fatalf("notice %q; want %q", msg, notice)
		}
		assertNativeStore(t, rec.env, "")
	})
}

// A resume of another model whose recorded Mythos login has no room for it
// starts where a new session of that model does, linked or launched
// directly, and says so; no Mythos login is chosen for it.
func TestResumeOfAnotherModelLeavesItsSpentMythosLogin(t *testing.T) {
	// The session last ran on Account-2's Mythos login; it and Account-3's
	// are at their limits. The Fable store runs on Account-4 with room, the
	// default login on Account-1; no start login is marked.
	fixture := func(t *testing.T) (*core.Switcher, *startRecord) {
		t.Helper()
		sw, rec := fableStartLogin(t, fableTickFixture{def: "1", live: "4", logins: []string{"4"}, usage: map[string][3]float64{
			"1": {5, 15, 25}, "2": {5, 100, 100}, "3": {5, 100, 100}, "4": {5, 15, 10},
		}})
		spent, _ := addMythosTestLogins(t, sw)
		startResolve = func(name string) (string, error) { return filepath.Join("/fixture", name), nil }
		recordedMythosSession(t, spent)
		return sw, rec
	}
	for _, tc := range []struct {
		model, name string
		onFable     bool
	}{
		{"fable", "Fable", true},
		{"opus", "Opus", false},
	} {
		notice := "tycswap start: Account-2's Mythos login, where this session last ran, is at its limit; resuming on the login a new " + tc.name + " session gets.\n"
		resume := []string{"--", "claude", "--resume", startLoginSession, "--model", tc.model}
		t.Run(tc.model+" linked", func(t *testing.T) {
			sw, rec := fixture(t)
			login := ""
			if tc.onFable {
				login = fableStoreDir()
			}
			expectStartCode(t, 23, "--", "claude", "--model", tc.model)
			assertNativeStore(t, rec.env, login)
			msg := expectStartCode(t, 23, resume...)
			if !strings.HasSuffix(msg, notice) || !loggedStart(t, sw, notice) {
				t.Fatalf("notice %q; want it to end with %q", msg, notice)
			}
			link := assertNativeStore(t, rec.env, login)
			sessionStartHook(t, rec, link, "resume", startLoginSession, tc.model)
			requireLinkTarget(t, link, cmp.Or(login, paths.GetClaudeConfigHome()))
		})
		t.Run(tc.model+" a direct launch", func(t *testing.T) {
			sw, rec := fixture(t)
			links := filepath.Join(sw.BackupDir(), "links")
			if err := os.Chmod(links, 0500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(links, 0700) })
			login := ""
			if tc.onFable {
				login = fableStoreDir()
			}
			if msg := expectStartCode(t, 23, resume...); !strings.Contains(msg, notice) {
				t.Fatalf("notice %q; want %q", msg, notice)
			}
			if got := envValue(rec.env, secureStorageEnv); got != login {
				t.Fatalf("launched on %q, want %q", got, login)
			}
		})
	}
	t.Run("another Mythos login has room for the model", func(t *testing.T) {
		sw, rec := fixture(t)
		writeMythosTestUsage(t, sw, "3", 15, 10, lateMythosReset, lateMythosReset)
		const notice = "tycswap start: Account-2's Mythos login, where this session last ran, is at its limit; resuming on the login a new Fable session gets.\n"
		if msg := expectStartCode(t, 23, "--", "claude", "--resume", startLoginSession, "--model", "fable"); !strings.HasSuffix(msg, notice) {
			t.Fatalf("notice %q; want it to end with %q", msg, notice)
		}
		assertNativeStore(t, rec.env, fableStoreDir())
	})
}

func TestMythosStartWithoutAStartLoginChangeIsAsBefore(t *testing.T) {
	resume := []string{"--", "claude", "--resume", startLoginSession, "--model", fixtureMythosModel}
	unmark := func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "2", "startLogin", false) }
	for _, tc := range []struct {
		name     string
		off      bool
		setup    func(*testing.T, *core.Switcher)
		args     []string
		recorded bool
	}{
		{"no Mythos login is a start login", false, unmark, nil, false},
		{"no start login at all", false, func(t *testing.T, sw *core.Switcher) {
			for _, num := range []string{"1", "2", "4"} {
				setRecord(t, sw, num, "startLogin", false)
			}
		}, nil, false},
		{"the start login is allocated away from Mythos", false, func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "2", store.ModelsKey, []string{"opus"}) }, nil, false},
		{"the ranked choice is a start login", false, func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "3", "startLogin", true) }, nil, false},
		{"auto-switch off", true, nil, nil, false},
		{"a resume while no Mythos login is a start login", false, unmark, resume, true},
		{"a resume without a recorded login, auto-switch off", true, nil, resume, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, rec, _, room := mythosStartLoginFixture(t, tc.off)
			if tc.setup != nil {
				tc.setup(t, sw)
			}
			if tc.recorded {
				recordedMythosSession(t, room)
			}
			args := tc.args
			if args == nil {
				args = []string{"--mythos"}
			}
			if msg := expectStartCode(t, 23, args...); msg != "" {
				t.Fatalf("notice %q", msg)
			}
			assertNativeStore(t, rec.env, room)
		})
	}
	t.Run("a resume recorded on a start login", func(t *testing.T) {
		sw, rec, spent, _ := mythosStartLoginFixture(t, false)
		writeMythosTestUsage(t, sw, "2", 53, 60, lateMythosReset, lateMythosReset)
		recordedMythosSession(t, spent)
		if msg := expectStartCode(t, 23, resume...); msg != "" {
			t.Fatalf("notice %q", msg)
		}
		assertNativeStore(t, rec.env, spent)
		// At its limit while another login has room, the resume starts as a
		// fresh start does: on the start login, to move on once it is up.
		writeMythosTestUsage(t, sw, "2", 100, 100, lateMythosReset, lateMythosReset)
		if msg := expectStartCode(t, 23, resume...); msg != spentStartLoginNotice {
			t.Fatalf("at its limit: %q; want %q", msg, spentStartLoginNotice)
		}
		assertNativeStore(t, rec.env, spent)
	})
	t.Run("no Mythos login has room", func(t *testing.T) {
		sw, rec, spent, room := mythosStartLoginFixture(t, false)
		writeMythosTestUsage(t, sw, "2", 100, 100, lateMythosReset, lateMythosReset)
		early := time.Date(2026, 11, 26, 8, 15, 0, 0, time.Local).UTC().Format(time.RFC3339)
		writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, early)
		// A fresh start, a resume too, opens on the start login and names the
		// account with Mythos room whose Mythos login needs a sign-in.
		const named = "tycswap start: Starting on start login Account-2, which is at its limit: no available Mythos login has quota for mythos; " +
			"Account-3 returns Nov 26 08:15; Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4.\n"
		for i, args := range [][]string{{"--mythos"}, resume} {
			if msg := expectStartCode(t, 23, args...); msg != named || rec.execs != i+1 {
				t.Fatalf("%v: notice %q, %d launches; want %q", args, msg, rec.execs, named)
			}
			assertNativeStore(t, rec.env, spent)
		}
		// A resume off its spent recorded login opens as a fresh start does.
		recordedMythosSession(t, room)
		if msg := expectStartCode(t, 23, resume...); msg != named || rec.execs != 3 {
			t.Fatalf("recorded resume: notice %q, %d launches; want %q", msg, rec.execs, named)
		}
		assertNativeStore(t, rec.env, spent)
	})
	t.Run("the only room asks an allocation question", func(t *testing.T) {
		sw, rec, _, room := mythosStartLoginFixture(t, false)
		setRecord(t, sw, "3", store.ModelsKey, []string{"opus"})
		asked := 0
		previous := askPlacement
		t.Cleanup(func() { askPlacement = previous })
		askPlacement = func(ioStreams, string, string, bool) (bool, error) { asked++; return true, nil }
		if msg := expectStartCode(t, 23, "--mythos"); strings.Contains(msg, "start login") || asked != 1 {
			t.Fatalf("notice %q, %d questions; want the allocation question and no start login", msg, asked)
		}
		assertNativeStore(t, rec.env, room)
	})
}

// Without a selected Mythos login the start seeds the selection with the
// login it would have taken, so the hook moves the session off its start login.
func TestMythosStartLoginSeedsTheSelectionWithItsRankedChoice(t *testing.T) {
	sw, rec, spent, room := mythosStartLoginFixture(t, false)
	if err := os.Remove(filepath.Join(sw.BackupDir(), "mythos", "selected")); err != nil {
		t.Fatal(err)
	}
	writeMythosTestUsage(t, sw, "2", 53, 60, lateMythosReset, lateMythosReset)
	link := startOnStartLogin(t, rec, spent)
	if selected, err := store.SelectedMythosDigest(sw.BackupDir()); err != nil || selected != filepath.Base(room) {
		t.Fatalf("selection %q (%v); want the ranked choice %q", selected, err, filepath.Base(room))
	}
	sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
	requireLinkTarget(t, link, room)
}

// A failed link launches directly on the ranked login: nothing would move a
// direct launch off a start login.
func TestMythosStartWithAFailedLinkTakesNoStartLogin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		recorded bool
	}{
		{"a fresh start", []string{"--mythos"}, false},
		{"a resume with a recorded login", []string{"--", "claude", "--resume", startLoginSession, "--model", fixtureMythosModel}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, rec, _, room := mythosStartLoginFixture(t, false)
			if tc.recorded {
				recordedMythosSession(t, room)
			}
			links := filepath.Join(sw.BackupDir(), "links")
			if err := os.MkdirAll(links, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(links, 0500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(links, 0700) })
			msg := expectStartCode(t, 23, tc.args...)
			if got := envValue(rec.env, secureStorageEnv); got != room || strings.Contains(msg, "start login") || !strings.Contains(msg, "Session link unavailable") {
				t.Fatalf("launched on %q with %q; want %q and the link notice", got, msg, room)
			}
		})
	}
}

// A start login with room comes first; the session still moves to the
// selected Mythos login at its SessionStart hook.
func TestMythosStartTakesAStartLoginWithRoomFirst(t *testing.T) {
	sw, rec, spent, room := mythosStartLoginFixture(t, false)
	writeMythosTestUsage(t, sw, "2", 53, 60, lateMythosReset, lateMythosReset)
	const notice = "tycswap start: Starting on start login Account-2.\n"
	if msg := expectStartCode(t, 23, "--mythos"); msg != notice || !loggedStart(t, sw, notice) {
		t.Fatalf("notice %q; want %q", msg, notice)
	}
	link := assertNativeStore(t, rec.env, spent)
	sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
	requireLinkTarget(t, link, room)
}

// catalogStartLogins takes every start mark away and records model catalogs:
// those of offered list Mythos, the others leave it out, so only their force
// makes them serve it.
func catalogStartLogins(t *testing.T, sw *core.Switcher, offered ...string) {
	t.Helper()
	for _, num := range []string{"1", "2", "4"} {
		setRecord(t, sw, num, "startLogin", false)
	}
	data, err := sw.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	for _, num := range []string{"2", "3"} {
		models := []string{"claude-opus-5-5"}
		if slices.Contains(offered, num) {
			models = append(models, fixtureMythosModel)
		}
		if _, err := cvp.Record(sw.BackupDir(), store.CVPKey(data, num), cvp.Result{Status: cvp.Granted, Models: models, CheckedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
}

// With no account marked, the catalog names the start logins: a session that
// comes up on a login forced to serve Mythos runs Opus.
func TestMythosStartWithoutMarksBeginsWhereTheCatalogOffersMythos(t *testing.T) {
	sw, rec, spent, room := mythosStartLoginFixture(t, false)
	catalogStartLogins(t, sw, "2")
	if msg := expectStartCode(t, 23, "--mythos"); msg != spentStartLoginNotice || !loggedStart(t, sw, spentStartLoginNotice) {
		t.Fatalf("notice %q; want %q", msg, spentStartLoginNotice)
	}
	link := assertNativeStore(t, rec.env, spent)
	sessionStartHook(t, rec, link, "startup", startLoginSession, fixtureMythosModel)
	requireLinkTarget(t, link, room)
	if !movedByHook(t, sw, "3") {
		t.Fatalf("no hook move in the log: %s", readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")))
	}
}

func TestMythosStartWithoutMarksStaysOnItsRankedChoice(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offered []string
		mark    string
	}{
		{"its catalog offers Mythos", []string{"2", "3"}, ""},
		{"no catalog offers Mythos", nil, ""},
		{"a mark on another account decides", []string{"2"}, "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, rec, _, room := mythosStartLoginFixture(t, false)
			catalogStartLogins(t, sw, tc.offered...)
			if tc.mark != "" {
				setRecord(t, sw, tc.mark, "startLogin", true)
			}
			if msg := expectStartCode(t, 23, "--mythos"); msg != "" {
				t.Fatalf("notice %q", msg)
			}
			assertNativeStore(t, rec.env, room)
		})
	}
}
