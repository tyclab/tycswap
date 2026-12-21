//go:build linux

// Tests that a Claude start names Claude Mythos by its model id, and that a
// Mythos resume of a session recorded on the Fable store starts where a new
// Mythos session does.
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
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// offMythosFixture is mythosStartLoginFixture with the Fable store on
// Account-4, a start login with Fable room: Account-2 is a start login whose
// Mythos login is at its limit, Account-3's Mythos login has room and is the
// selected one. It returns both Mythos logins.
func offMythosFixture(t *testing.T, off bool) (*core.Switcher, *startRecord, string, string) {
	t.Helper()
	sw, rec := fableStartLogin(t, fableTickFixture{def: "1", live: "4", logins: []string{"4"}, off: off, usage: map[string][3]float64{
		"1": {5, 15, 25}, "2": {5, 15, 100}, "3": {5, 15, 30}, "4": {1, 1, 1},
	}}, "1", "2", "4")
	spent, room := addMythosTestLogins(t, sw)
	if err := store.SelectMythosLogin(sw.BackupDir(), room); err != nil {
		t.Fatal(err)
	}
	startResolve = func(name string) (string, error) { return filepath.Join("/fixture", name), nil }
	return sw, rec, spent, room
}

// mythosOverResume are the sources whose model Claude Code applies over a
// resumed session's own.
var mythosOverResume = []struct {
	name  string
	args  []string
	apply func(t *testing.T)
}{
	{"--model", []string{"--model", "Mythos"}, nil},
	{"ANTHROPIC_MODEL", nil, func(t *testing.T) { t.Setenv("ANTHROPIC_MODEL", fixtureMythosModel) }},
	{"settings env.ANTHROPIC_MODEL", nil, func(t *testing.T) {
		writeFile(t, filepath.Join(".claude", "settings.json"), `{"env":{"ANTHROPIC_MODEL":"`+fixtureMythosModel+`"}}`)
	}},
}

// startOutcome is what a start did: its exit code, notice, the questions it
// asked (its directory written <cwd>) and the login it launched on, relative
// to the home directory.
type startOutcome struct {
	code          int
	notice, login string
	questions     []string
}

// runMythosStart starts the command args with every placement question
// answered Wait.
func runMythosStart(t *testing.T, rec *startRecord, args ...string) startOutcome {
	t.Helper()
	var out startOutcome
	previous := askPlacement
	t.Cleanup(func() { askPlacement = previous })
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	askPlacement = func(_ ioStreams, question, _ string, _ bool) (bool, error) {
		out.questions = append(out.questions, strings.ReplaceAll(question, " in "+filepath.Base(cwd)+"?", " in <cwd>?"))
		return false, nil
	}
	launches := rec.execs
	out.code, _, out.notice = runCLI(t, append([]string{"start", "--"}, args...), false, false)
	if rec.execs != launches {
		out.login = homeRelative(t, envValue(rec.env, secureStorageEnv))
	}
	return out
}

// homeRelative is the login dir, a session link resolved, relative to the
// home directory.
func homeRelative(t *testing.T, dir string) string {
	t.Helper()
	if target, err := os.Readlink(dir); err == nil {
		dir = target
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(home, dir)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

func sameStartOutcome(a, b startOutcome) bool {
	return a.code == b.code && a.notice == b.notice && a.login == b.login && slices.Equal(a.questions, b.questions)
}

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
	if _, err := reporting.BindSessionLink(root, startLoginSession, link, family, scope, time.Now()); err != nil {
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
