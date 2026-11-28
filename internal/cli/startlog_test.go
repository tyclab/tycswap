package cli

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/store"
)

// startLogLine is the start's own line in sw's log, "" when there is none.
func startLogLine(t *testing.T, root string) string {
	t.Helper()
	for _, line := range strings.Split(readOrAbsent(t, filepath.Join(root, "tycswap.log")), "\n") {
		if _, message, ok := strings.Cut(line, "INFO - start: session "); ok {
			return "start: session " + message
		}
	}
	return ""
}

// A start that asks the allocation question writes the answer and how long
// it waited for it, the session it names, and whether it launched (DESIGN A132).
func TestStartLineNamesTheAllocationAnswer(t *testing.T) {
	const session = "3f2b8c1e-4d5a-4b6c-9e7f-0a1b2c3d4e5f"
	for _, allow := range []bool{true, false} {
		t.Run(map[bool]string{true: "use", false: "wait"}[allow], func(t *testing.T) {
			sw, child := fableStartLogin(t, fableTickFixture{def: "1", off: true}, "2")
			setRecord(t, sw, "2", store.ModelsKey, []string{"fable"})
			setRecord(t, sw, "1", store.ModelsKey, []string{"mythos"})
			startResolve = func(string) (string, error) { return "/verified/claude", nil }
			prev := askPlacement
			t.Cleanup(func() { askPlacement = prev })
			askPlacement = func(ioStreams, string, string, bool) (bool, error) { return allow, nil }
			writeTestFile(t, filepath.Join(sw.BackupDir(), "tycswap.log"), "", 0o600)
			runCLI(t, []string{"start", "--", "claude", "--model", "opus", "--session-id", session, "-p", "hello"}, false, false)
			want := `^start: session ` + session[:8] + `, family opus, login [^;]+; .+; allocation question answered wait after \d+\.\ds; selection took \d+\.\ds, the start \d+\.\ds; not launched, exit 1$`
			if allow {
				want = `^start: session ` + session[:8] + `, family opus, login [^;]+; .+; allocation question answered use after \d+\.\ds; selection took \d+\.\ds, the start \d+\.\ds; launching$`
			}
			if line := startLogLine(t, sw.BackupDir()); !regexp.MustCompile(want).MatchString(line) {
				t.Errorf("start's line %q, want %s (launched %d)", line, want, child.execs)
			}
		})
	}
}

// A start whose command cannot be found writes its line too: the session
// that would not start leaves its reason in the log.
func TestStartLineWhenTheCommandIsNotFound(t *testing.T) {
	sw, _, _ := heldStart(t, true)
	prev := startResolve
	t.Cleanup(func() { startResolve = prev })
	startResolve = func(string) (string, error) { return "", errors.New("not found") }
	writeTestFile(t, filepath.Join(sw.BackupDir(), "tycswap.log"), "", 0o600)
	if code, _, _ := runCLI(t, []string{"start", "missing-command"}, false, false); code == 0 {
		t.Fatal("a missing command started")
	}
	want := regexp.MustCompile(`^start: session new, family any, login the current login; Could not launch command: not found; no allocation question; selection took 0\.0s, the start \d+\.\ds; not launched, exit \d+$`)
	if line := startLogLine(t, sw.BackupDir()); !want.MatchString(line) {
		t.Errorf("start's line %q", line)
	}
}

// A home tycswap does not manage gets no log from a start.
func TestStartLineNeedsAStoreLog(t *testing.T) {
	root := t.TempDir()
	writeStartLog(root, "start: x")
	if _, err := os.Stat(filepath.Join(root, "tycswap.log")); !os.IsNotExist(err) {
		t.Fatalf("a log was created: %v", err)
	}
}
