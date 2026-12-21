//go:build windows

package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

var procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")

// hasConsole reports whether this process has a console window.
func hasConsole() bool {
	h, _, _ := procGetConsoleWindow.Call()
	return h != 0
}

func consoleCountForTest() int { return consoleProcessCount() }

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
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), childRoleEnv+"=release-console", "USERPROFILE="+home, "HOME="+home)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	if err := cmd.Run(); err != nil {
		t.Fatalf("child: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(storeDir, "app.log"))
	if err != nil {
		t.Fatalf("no log written: %v", err)
	}
	log := string(raw)
	for _, want := range []string{"count before: 1", "released", "console: false"} {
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
