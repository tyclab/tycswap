//go:build windows

package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")

// hasConsole reports whether this process has a console window.
func hasConsole() bool {
	h, _, _ := procGetConsoleWindow.Call()
	return h != 0
}

func consoleCountForTest() int { return consoleProcessCount() }

// stdHandlesForTest also holds collections back until reusedHandlesAfterGC asks for them: a finalizer that runs before the
// values are reused closes nothing.
func stdHandlesForTest() []uintptr {
	debug.SetGCPercent(-1)
	return []uintptr{uintptr(syscall.Stdout), uintptr(syscall.Stderr)}
}

// reusedHandlesAfterGC opens events until they take the freed console's handle values, lets collections run their finalizers,
// and says whether those events are still ours: "kept", "closed" or "not reused".
func reusedHandlesAfterGC(freed []uintptr) string {
	taken := map[windows.Handle]bool{}
	for i := 0; i < 256 && len(taken) < len(freed); i++ {
		h, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			return "no event: " + err.Error()
		}
		for _, v := range freed {
			if uintptr(h) == v {
				taken[h] = true
			}
		}
	}
	if len(taken) < len(freed) {
		return "not reused"
	}
	// A finalizer of the same collection may run after the marker's, so several rounds.
	for range 4 {
		ran := make(chan struct{})
		runtime.SetFinalizer(new([64]byte), func(*[64]byte) { close(ran) })
		runtime.GC()
		select {
		case <-ran:
		case <-time.After(10 * time.Second):
			return "no finalizer ran"
		}
		for h := range taken {
			if windows.SetEvent(h) != nil {
				return "closed"
			}
		}
	}
	return "kept"
}

// The console hand-off for real: a child started the way Explorer starts a
// console program — with a console of its own — sees itself as that console's
// only process, frees it, rotates an oversized app.log to app.log.1, and leaves
// every pre-existing Windows store file untouched.
func TestReleaseOwnConsoleForReal(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	storeDir := filepath.Join(home, ".tycswap")
	before := seedWindowsStore(t, storeDir)
	oversized := bytes.Repeat([]byte("x"), maxAppLog+16)
	if err := os.WriteFile(filepath.Join(storeDir, "app.log"), oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	// Through the shell, as Explorer and Task Scheduler start it: only then are the child's standard handles the console's own,
	// which FreeConsole closes. A child of CreateProcess gets redirected handles that stay open.
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$p = Start-Process -FilePath $env:TEST_CHILD_EXE -WindowStyle Hidden -PassThru -Wait; exit $p.ExitCode")
	cmd.Env = append(os.Environ(), childRoleEnv+"=release-console", "USERPROFILE="+home, "HOME="+home, "TEST_CHILD_EXE="+exe)
	if err := cmd.Run(); err != nil {
		t.Fatalf("child: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(storeDir, "app.log"))
	if err != nil {
		t.Fatalf("no log written: %v", err)
	}
	log := string(raw)
	for _, want := range []string{"count before: 1", "released", "console: false", "reused handles: kept"} {
		if !strings.Contains(log, want) {
			t.Errorf("child log lacks %q:\n%s", want, log)
		}
	}
	rotated, err := os.ReadFile(filepath.Join(storeDir, "app.log.1"))
	if err != nil {
		t.Fatalf("app.log was not rotated to app.log.1: %v", err)
	}
	if !bytes.Equal(rotated, oversized) {
		t.Fatalf("rotated app.log.1 size = %d, want %d", len(rotated), len(oversized))
	}
	after := snapshotDirBytes(t, storeDir)
	for rel, wantBytes := range before {
		gotBytes, ok := after[rel]
		if !ok {
			t.Fatalf("seeded store file %s missing after console handoff", rel)
		}
		if !bytes.Equal(gotBytes, wantBytes) {
			t.Fatalf("seeded store file %s modified after console handoff", rel)
		}
	}
	for rel := range after {
		if _, seeded := before[rel]; seeded {
			continue
		}
		if rel != "app.log" && rel != "app.log.1" {
			t.Fatalf("unexpected file written in Windows store: %s", rel)
		}
	}
}
