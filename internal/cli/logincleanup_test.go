//go:build linux

package cli

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	agyapi "github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/lifecycle"
)

func TestConsoleLoginRefusedBeforeLaunching(t *testing.T) {
	for _, flag := range []string{"--console", "--console=true", "--console=false"} {
		t.Run(flag, func(t *testing.T) {
			f := newLoginFixture(t)
			before := f.liveCreds(t)
			code, _, errb := f.run(t, "add", "--login", "--", flag)
			if code != 1 || !strings.Contains(errb, "--console is not supported") {
				t.Fatalf("exit=%d stderr=%q", code, errb)
			}
			if _, err := os.Stat(f.log + ".args"); !os.IsNotExist(err) {
				t.Fatalf("login subprocess ran: %v", err)
			}
			if f.liveCreds(t) != before || len(f.sequence(t).Accounts) != 1 {
				t.Fatal("refused login changed the account")
			}
			assertNoScratch(t)
		})
	}
}

func blockScratchRemoval(t *testing.T, dir string) func() {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod 0500 requires non-root POSIX")
	}
	sub := filepath.Join(dir, "locked")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0o500); err != nil {
		t.Fatal(err)
	}
	unblock := func() { _ = os.Chmod(sub, 0o700) }
	t.Cleanup(unblock)
	return unblock
}

func TestLoginCleanupFailureRetriedWithoutTouchingActiveLogin(t *testing.T) {
	root := t.TempDir()
	dir, remove, err := makeLoginScratch(root)
	if err != nil {
		t.Fatal(err)
	}
	unblock := blockScratchRemoval(t, dir)
	t.Cleanup(func() { unblock(); _ = remove() })
	if err := remove(); err == nil || !strings.Contains(err.Error(), "retained for retry") {
		t.Fatalf("cleanup error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, loginCleanupMarker)); err != nil {
		t.Fatal(err)
	}
	// Another login may be active: it has no cleanup marker and must survive.
	active, err := os.MkdirTemp(root, "login.")
	if err != nil {
		t.Fatal(err)
	}
	unblock()
	if err := retryLoginCleanups(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("scratch directory survived: %v", err)
	}
	if _, err := os.Stat(active); err != nil {
		t.Fatalf("active login was removed: %v", err)
	}
	if err := remove(); err != nil {
		t.Fatalf("cleanup was not idempotent: %v", err)
	}
}

func TestLoginCleanupClosureRetriesTransientFailure(t *testing.T) {
	dir, remove, err := makeLoginScratch(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unblock := blockScratchRemoval(t, dir)
	t.Cleanup(func() { unblock(); _ = remove() })
	if err := remove(); err == nil {
		t.Fatal("failed deletion reported success")
	}
	unblock()
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("retry left the scratch directory")
	}
}

func TestSavedLoginReportsIncompleteCleanup(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod 0500 requires non-root POSIX")
	}
	f := newLoginFixture(t)
	t.Setenv("FAKE_CLAUDE_BLOCK_CLEANUP", "1")
	t.Cleanup(func() {
		if dir, err := os.ReadFile(f.log + ".dir"); err == nil {
			_ = os.Chmod(filepath.Join(string(dir), "locked"), 0o700)
			_ = os.RemoveAll(string(dir))
		}
	})
	code, _, errb := f.run(t, "add", "--login")
	if code != 0 {
		t.Fatalf("saved login exited %d: %q", code, errb)
	}
	if !strings.Contains(f.out.String(), "Added Account 2") {
		t.Fatalf("stdout = %q, want Added Account 2", f.out.String())
	}
	if !strings.Contains(errb, "cleanup incomplete") {
		t.Fatalf("stderr = %q, want cleanup incomplete warning", errb)
	}
	if len(f.sequence(t).Accounts) != 2 {
		t.Fatalf("accounts = %d, want 2", len(f.sequence(t).Accounts))
	}
	dirBytes, err := os.ReadFile(f.log + ".dir")
	if err != nil {
		t.Fatal(err)
	}
	dir := string(dirBytes)
	if err := os.Chmod(filepath.Join(dir, "locked"), 0o700); err != nil {
		t.Fatal(err)
	}
	runCleanupsInProcess(t)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("scratch directory survived cleanup retry: %v", err)
	}
}

// The cleanups a signal or an exit runs retry a scratch login a failed removal
// left; they warn only if no caller has reported that failure already.
func TestLoginCleanupWarnsOnce(t *testing.T) {
	dir1, reportedRemove, err := makeLoginScratch(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir2, unreportedRemove, err := makeLoginScratch(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unblock1 := blockScratchRemoval(t, dir1)
	unblock2 := blockScratchRemoval(t, dir2)
	t.Cleanup(func() { unblock1(); unblock2(); _ = reportedRemove(); _ = unreportedRemove() })
	if err := reportedRemove(); err == nil {
		t.Fatal("failed deletion reported success")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stderr
	os.Stderr = w
	runCleanupsInProcess(t)
	os.Stderr = prev
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if n := strings.Count(string(out), "Warning: "); n != 1 {
		t.Fatalf("the cleanups warned %d times, want once (for the unreported failure): %q", n, out)
	}
}

// runCleanupsInProcess runs the registered cleanups as a signal does; Agy
// staging, which they end, opens again for the tests after.
func runCleanupsInProcess(t *testing.T) {
	t.Helper()
	t.Cleanup(agyapi.ReopenStages)
	lifecycle.RunCleanups()
}
