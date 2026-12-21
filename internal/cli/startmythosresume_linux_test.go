//go:build linux

// Tests that a Claude start names Claude Mythos by its model id, and that a
// Mythos resume of a session recorded on the Fable store starts where a new
// Mythos session does.
package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
)

const previousSessionOfFamilyEnv = "TYCSWAP_TEST_PREVIOUS_SESSION_OF_FAMILY"

// TestPreviousSessionOfFamily is the first run of startLoginSession for
// recordedSessionOf, in a child process; alone it does nothing.
func TestPreviousSessionOfFamily(t *testing.T) {
	family, dir, ok := strings.Cut(os.Getenv(previousSessionOfFamilyEnv), ":")
	if !ok {
		return
	}
	root := paths.GetBackupRoot()
	link, err := reporting.CreateSessionLink(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	scope := ""
	if dir == fableStoreDir() {
		scope = "fable"
	}
	if _, err := reporting.BindSessionLink(root, startLoginSession, link, family, scope, reporting.SessionBindOptions{}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

// recordedSessionOf leaves startLoginSession as a session of family that ran
// on dir, the Fable store or the default login, bound there by a process that
// has ended.
func recordedSessionOf(t *testing.T, family, dir string) {
	t.Helper()
	child := exec.Command(os.Args[0], "-test.run=^TestPreviousSessionOfFamily$")
	child.Env = append(os.Environ(), previousSessionOfFamilyEnv+"="+family+":"+dir)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("previous session: %s %v", out, err)
	}
}
