//go:build linux

package paths

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGetSecureStorageHome(t *testing.T) {
	home := isolate(t)
	ccd := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", ccd)
	unset(t, "CLAUDE_SECURESTORAGE_CONFIG_DIR")
	if got := GetSecureStorageHome(); got != ccd {
		t.Errorf("unset: %q, want %q", got, ccd)
	}
	t.Setenv("CLAUDE_SECURESTORAGE_CONFIG_DIR", "")
	if got, want := GetSecureStorageHome(), filepath.Join(home, ".claude"); got != want {
		t.Errorf("empty: %q, want %q", got, want)
	}
	t.Setenv("CLAUDE_SECURESTORAGE_CONFIG_DIR", "/ks")
	if got := GetSecureStorageHome(); got != "/ks" {
		t.Errorf("set: %q, want /ks", got)
	}
}

func TestGetBackupRootXDG(t *testing.T) {
	home := isolate(t)
	defaultRoot := filepath.Join(home, ".local", "share", "tycswap")
	absXDG := t.TempDir()

	tests := []struct {
		name    string
		xdg     string
		set     bool
		want    string
		wantOld string
	}{
		{"unset", "", false, defaultRoot, filepath.Join(home, ".local", "share", "claude-swap")},
		{"empty ignored", "", true, defaultRoot, filepath.Join(home, ".local", "share", "claude-swap")},
		{"absolute honored", absXDG, true, filepath.Join(absXDG, "tycswap"), filepath.Join(absXDG, "claude-swap")},
		{"relative ignored", "rel/data", true, defaultRoot, filepath.Join(home, ".local", "share", "claude-swap")},
		{"tilde expanded", "~/data", true, filepath.Join(home, "data", "tycswap"), filepath.Join(home, "data", "claude-swap")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv("XDG_DATA_HOME", tt.xdg)
			} else {
				unset(t, "XDG_DATA_HOME")
			}
			if got := GetBackupRoot(); got != tt.want {
				t.Errorf("GetBackupRoot = %q, want %q", got, tt.want)
			}
			old := OldBackupRoots()
			want := []string{tt.wantOld, filepath.Join(home, ".claude-swap-backup")}
			if strings.Join(old, "|") != strings.Join(want, "|") {
				t.Errorf("OldBackupRoots = %q, want %q", old, want)
			}
		})
	}
}
