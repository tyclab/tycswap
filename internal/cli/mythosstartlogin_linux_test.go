//go:build linux

// Tests that a Mythos start, fresh or a resume, begins on a start login and
// leaves it from its SessionStart hook on.
package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
)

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
	if _, err := reporting.BindSessionLink(root, startLoginSession, link, family, scope, reporting.SessionBindOptions{}, time.Now()); err != nil {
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
