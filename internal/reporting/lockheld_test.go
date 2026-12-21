//go:build linux

package reporting

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/store"
)

const holdLockEnv = "TYCSWAP_TEST_HOLD_STORE_LOCK"

// TestHoldStoreLockChild is the other process of the test below: it holds
// the lock file named by holdLockEnv until its stdin closes, 5 s at most.
func TestHoldStoreLockChild(t *testing.T) {
	path := os.Getenv(holdLockEnv)
	if path == "" {
		t.Skip("child process of TestActiveFetchWhileAnotherProcessHoldsTheStoreLock")
	}
	l := filelock.New(path, time.Second)
	if ok, err := l.Acquire(0); err != nil || !ok {
		t.Fatalf("hold %s: %v %v", path, ok, err)
	}
	os.Stdout.WriteString("held\n")
	closed := make(chan struct{})
	go func() { _, _ = bufio.NewReader(os.Stdin).ReadString('\n'); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
	}
}

// holdStoreLockInChild holds path in another process until the test ends.
func holdStoreLockInChild(t *testing.T, path string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHoldStoreLockChild$")
	cmd.Env = append(os.Environ(), holdLockEnv+"="+path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); _ = cmd.Wait() })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "held" {
		t.Fatalf("the child did not take the lock: %q %v", line, err)
	}
}

// While another process holds the store lock, the active login's expired
// token is not refreshed: nothing is sent, and the row says why. One
// attempt waits for one lock timeout; the in-process wait on the lock's
// mutex before its timer starts is not at issue here.
func TestActiveFetchWhileAnotherProcessHoldsTheStoreLock(t *testing.T) {
	var sent atomic.Int32
	s, creds := refreshingStore(t, func(*store.Store) { sent.Add(1) })
	const timeout = 500 * time.Millisecond
	s.Lock = filelock.New(s.LockFile, timeout)
	holdStoreLockInChild(t, s.LockFile)
	start := time.Now()
	rec := fetchActiveUsage(s, "1", skipEmail, creds)
	if n := sent.Load(); n != 0 {
		t.Fatalf("%d refreshes sent while another process held the store lock", n)
	}
	if !strings.HasPrefix(rec.SkipReason, "refresh skipped: ") {
		t.Errorf("SkipReason = %q, want the lock's refusal", rec.SkipReason)
	}
	if waited := time.Since(start); waited > timeout+2*time.Second {
		t.Errorf("the fetch took %s, more than one lock timeout (%s) for its one attempt", waited.Round(time.Millisecond), timeout)
	}
	if live, _ := s.Creds.ReadActive(); live != creds {
		t.Errorf("the live login changed")
	}
}
