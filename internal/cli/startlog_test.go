package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/store"
)

// startLogLine is the start's last line in root's log, "" when there is none.
func startLogLine(t *testing.T, root string) string {
	t.Helper()
	last := ""
	for _, line := range strings.Split(readOrAbsent(t, filepath.Join(root, "tycswap.log")), "\n") {
		if _, message, ok := strings.Cut(line, "INFO - start: session "); ok {
			last = "start: session " + message
		}
	}
	return last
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
			writeTestFile(t, filepath.Join(sw.BackupDir(), "tycswap.log"), "", 0o600)
			askPlacement = func(ioStreams, string, string, bool) (bool, error) {
				// The question is in the log before the answer is awaited.
				if !strings.Contains(readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")), "family opus; asking the allocation question") {
					t.Error("the allocation question was put before the log named it")
				}
				return allow, nil
			}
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

const tracedSession = "3f2b8c1e-4d5a-4b6c-9e7f-0a1b2c3d4e5f"

// startAskingUntilSignalled is the child of the test below: a start that
// puts the allocation question and waits for the answer.
func startAskingUntilSignalled() int {
	installSigint(ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr})
	beginStartTrace()
	askPlacement = func(ioStreams, string, string, bool) (bool, error) {
		fmt.Fprintln(os.Stdout, "asking")
		select {}
	}
	_ = confirmStartAllocation("Account-2", "opus", "opus", false, []string{"--session-id", tracedSession}, ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr})
	return awaitExit(0)
}

// hookHoldingUntilSignalled is the child of the hook test below: the hook of
// a session whose start hold waits for another start's.
func hookHoldingUntilSignalled() int {
	installSigint(ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr})
	startStarted(strings.NewReader(`{"source":"startup","session_id":"` + tracedSession + `"}`))
	return awaitExit(0)
}

// signalledChild runs the test binary as role, waits for ready, sends it
// SIGTERM and returns once it ended.
func signalledChild(t *testing.T, role string, ready func(*bufio.Reader) bool) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), childRoleEnv+"="+role)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if !ready(bufio.NewReader(stdout)) {
		_ = cmd.Process.Kill()
		t.Fatal("the child never got ready")
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

// A start ended while it waits for the allocation answer is in the log: the
// question is logged when it is put, and the signal writes the start's line
// with the wait so far (DESIGN A132).
func TestStartWaitingForTheAnswerLeavesItsLineOnSIGTERM(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows delivers no SIGTERM to another process")
	}
	cleanHome(t)
	root := paths.GetBackupRoot()
	writeTestFile(t, filepath.Join(root, "tycswap.log"), "", 0o600)
	signalledChild(t, "start-asking", func(r *bufio.Reader) bool {
		line, err := r.ReadString('\n')
		return err == nil && strings.TrimSpace(line) == "asking"
	})
	log := readOrAbsent(t, filepath.Join(root, "tycswap.log"))
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`INFO - start: session ` + tracedSession[:8] + `, family opus; asking the allocation question`),
		regexp.MustCompile(`INFO - start: session ` + tracedSession[:8] + `, family any, login the current login; no notice; allocation question answered unanswered after \d+\.\ds; selection took 0\.0s, the start \d+\.\ds; ended by terminated`),
	} {
		if !want.MatchString(log) {
			t.Errorf("log lacks %s:\n%s", want, log)
		}
	}
}

// A hook ended while it waits for another start's hold writes its line with
// the wait so far (DESIGN A132).
func TestHookWaitingForAHoldLeavesItsLineOnSIGTERM(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows delivers no SIGTERM to another process")
	}
	sw, _, rec := heldStart(t, false)
	first := startHeld(t, rec)
	if code, _, stderr := runCLI(t, []string{"start", "command"}, false, false); code != 23 {
		t.Fatalf("second start: %d %s", code, stderr)
	}
	t.Setenv(holdVar, first)
	signalledChild(t, "hook-holding", func(*bufio.Reader) bool { time.Sleep(3 * time.Second); return true })
	want := regexp.MustCompile(`INFO - start --started: session ` + tracedSession[:8] + `, family any; waited ([1-9]\d*\.\d)s for other starts' holds, 0\.0s for the tick, 0\.0s for the placement; ended by terminated`)
	if log := readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")); !want.MatchString(log) {
		t.Errorf("log lacks %s:\n%s", want, log)
	}
}
