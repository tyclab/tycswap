//go:build linux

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
// it waited for it, the session it names, and whether it launched.
func TestStartLineNamesTheAllocationAnswer(t *testing.T) {
	const session = "3f2b8c1e-4d5a-4b6c-9e7f-0a1b2c3d4e5f"
	for _, allow := range []bool{true, false} {
		t.Run(map[bool]string{true: "use", false: "wait"}[allow], func(t *testing.T) {
			// Account-1, the default login, is allocated to Fable alone and
			// auto-switch is off: an Opus session there needs an answer.
			r := ruleFixture(t, fableTickFixture{off: true})
			r.sign(t, "2")
			setRecord(t, r.sw, "1", store.ModelsKey, []string{"fable"})
			writeTestFile(t, filepath.Join(r.sw.BackupDir(), "tycswap.log"), "", 0o600)
			askPlacement = func(ioStreams, string, string, bool) (bool, error) {
				// The question is in the log before the answer is awaited.
				if !strings.Contains(readOrAbsent(t, filepath.Join(r.sw.BackupDir(), "tycswap.log")), "family opus; asking the allocation question") {
					t.Error("the allocation question was put before the log named it")
				}
				return allow, nil
			}
			r.run(t, "--", "claude", "--model", "opus", "--session-id", session, "-p", "hello")
			want := `^start: session ` + session[:8] + `, family opus, login [^;]+; .+; allocation question answered wait after \d+\.\ds; the start \d+\.\ds; not launched, exit 1$`
			if allow {
				want = `^start: session ` + session[:8] + `, family opus, login [^;]+; .+; allocation question answered use after \d+\.\ds; the start \d+\.\ds; launching$`
			}
			if line := startLogLine(t, r.sw.BackupDir()); !regexp.MustCompile(want).MatchString(line) || strings.Contains(line, "selection took") {
				t.Errorf("start's line %q, want %s (launched %d)", line, want, r.rec.execs)
			}
		})
	}
}

// A start whose command cannot be found writes its line too: the session
// that would not start leaves its reason in the log.
func TestStartLineWhenTheCommandIsNotFound(t *testing.T) {
	startTestLaunch(t)
	sw := countingStore(t, "claude-fable-5-1", map[string][3]float64{"1": {10, 20, 30}})
	useSwitcher(t, sw)
	prev := startResolve
	t.Cleanup(func() { startResolve = prev })
	startResolve = func(string) (string, error) { return "", errors.New("not found") }
	writeTestFile(t, filepath.Join(sw.BackupDir(), "tycswap.log"), "", 0o600)
	if code, _, _ := runCLI(t, []string{"start", "missing-command"}, false, false); code == 0 {
		t.Fatal("a missing command started")
	}
	want := regexp.MustCompile(`^start: session new, family any, login the current login; Could not launch command: not found; no allocation question; the start \d+\.\ds; not launched, exit \d+$`)
	if line := startLogLine(t, sw.BackupDir()); !want.MatchString(line) {
		t.Errorf("start's line %q", line)
	}
}

// The lookup of the command belongs to the start: a signal during it writes
// the start's line.
func TestStartLineOfASignalDuringTheLookup(t *testing.T) {
	for name, args := range map[string][]string{"the default command": nil, "a named command": {"--", "claude"}} {
		t.Run(name, func(t *testing.T) {
			r := ruleFixture(t, fableTickFixture{})
			writeTestFile(t, filepath.Join(r.sw.BackupDir(), "tycswap.log"), "", 0o600)
			started.Store(&startTrace{})
			lookup := func() (string, error) {
				endTracesBySignal(syscall.SIGTERM)
				return "", errors.New("not found")
			}
			startResolveDefault = lookup
			startResolve = func(string) (string, error) { return lookup() }
			r.run(t, args...)
			if line := startLogLine(t, r.sw.BackupDir()); !strings.HasSuffix(line, "; ended by terminated") {
				t.Errorf("start's line %q", line)
			}
		})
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
// with the wait so far.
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
		regexp.MustCompile(`INFO - start: session ` + tracedSession[:8] + `, family any, login the current login; no notice; allocation question answered unanswered after \d+\.\ds; the start \d+\.\ds; ended by terminated`),
	} {
		if !want.MatchString(log) {
			t.Errorf("log lacks %s:\n%s", want, log)
		}
	}
}

func TestStartStartedIsAManagementForm(t *testing.T) {
	calls := startTestLaunch(t)
	for _, args := range [][]string{{"--started", "--list"}, {"--started", "command"}, {"--account", "1", "--started"}, {"--started", "--", "command"}} {
		if code, _, _ := runCLI(t, append([]string{"start"}, args...), false, false); code != 2 || *calls != 0 {
			t.Fatalf("args=%q code=%d calls=%d", args, code, *calls)
		}
	}
}

func TestStartHelpNamesStarted(t *testing.T) {
	cleanHome(t)
	code, out, _ := runCLI(t, []string{"start", "--help"}, false, false)
	for _, want := range []string{
		"\n       tycswap start --started\n",
		"\n--started, run as Claude Code's SessionStart hook, binds that link",
		"\nClaude Code's version, help and subcommands that open no session",
	} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("help lacks %q:\n%s", want, out)
		}
	}
}
