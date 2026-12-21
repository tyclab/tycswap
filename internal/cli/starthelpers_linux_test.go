//go:build linux

package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

const startLoginSession = "11111111-2222-4333-8444-000000000119"

var lateMythosReset = time.Date(2026, 11, 28, 9, 59, 0, 0, time.Local).UTC().Format(time.RFC3339)

func liveSlot(sw *core.Switcher) string {
	if num := sw.CurrentAccountNumber(); num != nil {
		return *num
	}
	return ""
}

// fableStartLogin builds fx with marks on the given accounts and makes start
// record its child and its default selections.
func fableStartLogin(t *testing.T, fx fableTickFixture, marked ...string) (*core.Switcher, *startRecord) {
	t.Helper()
	sw, _ := fx.build(t)
	for _, num := range marked {
		setRecord(t, sw, num, "startLogin", true)
	}
	resetFableSessionProcess(t)
	for _, key := range append([]string{"CLAUDE_CONFIG_DIR", "ANTHROPIC_MODEL", holdVar}, launch.AuthOverrideEnvVars...) {
		testutil.Unsetenv(t, key)
	}
	rec := &startRecord{}
	prevExec, prevResolve, prevDefault, prevSelect := startExec, startResolve, startResolveDefault, startSelect
	t.Cleanup(func() {
		startExec, startResolve, startResolveDefault, startSelect = prevExec, prevResolve, prevDefault, prevSelect
	})
	startExec = func(_ string, args, env []string) (int, error) {
		rec.execs++
		rec.args, rec.env = args, env
		return 23, nil
	}
	startResolve = func(string) (string, error) { return "/verified/command", nil }
	startResolveDefault = func() (string, error) { return "/verified/claude", nil }
	startSelect = func(account, family string, stderr io.Writer) string {
		rec.selections = append(rec.selections, account)
		return prevSelect(account, family, stderr)
	}
	t.Chdir(t.TempDir())
	return sw, rec
}

func defaultLive(t *testing.T, sw *core.Switcher) string {
	return readOrAbsent(t, filepath.Join(sw.Home, ".claude", ".credentials.json"))
}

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
