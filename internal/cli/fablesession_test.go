//go:build linux

// Tests for the Fable store's variable in tycswap's own processes.
package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/testutil"
)

const secureStorageVar = "CLAUDE_SECURESTORAGE_CONFIG_DIR"

func resetFableSessionProcess(t *testing.T) {
	t.Helper()
	prev := fableSessionProcess
	fableSessionProcess = false
	t.Cleanup(func() { fableSessionProcess = prev })
}

func TestRunDropsTheFableStoreVariable(t *testing.T) {
	for name, value := range map[string]func(string) string{
		"exact":          func(dir string) string { return dir },
		"trailing slash": func(dir string) string { return dir + string(filepath.Separator) },
		"not clean":      func(dir string) string { return filepath.Join(dir, "..", "store") },
	} {
		t.Run(name, func(t *testing.T) {
			cleanHome(t)
			resetFableSessionProcess(t)
			home, _ := os.UserHomeDir()
			testutil.Setenv(t, secureStorageVar, value(paths.FableStoreDir(paths.GetBackupRoot())))
			if code, _, errb := runSub(t, "--version"); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errb)
			}
			if v, ok := os.LookupEnv(secureStorageVar); ok {
				t.Fatalf("%s is still %q", secureStorageVar, v)
			}
			if got, want := cclock.CredentialsLockDir(), filepath.Join(home, ".claude.lock"); got != want {
				t.Fatalf("CredentialsLockDir = %s, want %s", got, want)
			}
			if !fableSessionProcess {
				t.Fatal("fableSessionProcess is false")
			}
		})
	}
}

func TestRunKeepsAnotherSecureStorageDir(t *testing.T) {
	for name, value := range map[string]func(string) string{
		"user's own":   func(string) string { return filepath.Join(t.TempDir(), "mine") },
		"empty":        func(string) string { return "" },
		"fable parent": func(dir string) string { return filepath.Dir(dir) },
	} {
		t.Run(name, func(t *testing.T) {
			cleanHome(t)
			resetFableSessionProcess(t)
			want := value(paths.FableStoreDir(paths.GetBackupRoot()))
			testutil.Setenv(t, secureStorageVar, want)
			lock := cclock.CredentialsLockDir()
			if code, _, errb := runSub(t, "--version"); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errb)
			}
			if v, ok := os.LookupEnv(secureStorageVar); !ok || v != want {
				t.Fatalf("%s = %q (%v), want %q", secureStorageVar, v, ok, want)
			}
			if cclock.CredentialsLockDir() != lock || fableSessionProcess {
				t.Fatalf("lock %s, flag %v", cclock.CredentialsLockDir(), fableSessionProcess)
			}
		})
	}
}

// One helper says whether a value names the Fable store, for cli.run and for
// start alike.
func TestNamesFableStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fable", "store")
	upper := strings.ToUpper(dir)
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{dir, true},
		{dir + string(filepath.Separator), true},
		{filepath.Join(dir, "..", "store"), true},
		{upper, upper == dir},
		{filepath.Dir(dir), false},
		{"", false},
	} {
		if got := namesFableStore(tc.value, dir); got != tc.want {
			t.Errorf("namesFableStore(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
