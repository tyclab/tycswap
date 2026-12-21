//go:build linux

// Tests that a Mythos start, fresh or a resume, begins on a start login and
// leaves it from its SessionStart hook on.
package cli

import (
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
)

const spentStartLoginNotice = "tycswap start: Starting on start login Account-2, which is at its limit; auto-switch moves the session to a Mythos login with room once it is up.\n"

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
	if _, err := reporting.BindSessionLink(root, startLoginSession, link, family, scope, time.Now()); err != nil {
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
