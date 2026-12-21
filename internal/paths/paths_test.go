package paths

import (
	"os"
	"path/filepath"
	"testing"
)

// isolate points HOME and USERPROFILE (os.UserHomeDir on Windows) at a fresh
// temp dir and clears the two env vars that bypass the home in path
// resolution. testutil.IsolateHome imports this package, so this is its copy.
func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	unset(t, "CLAUDE_CONFIG_DIR")
	unset(t, "XDG_DATA_HOME")
	return home
}

func unset(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "") // installs parallel guard + restore
	_ = os.Unsetenv(key)
}

func TestGetGlobalConfigPathDefault(t *testing.T) {
	home := isolate(t)
	// Default: $HOME/.claude.json, NOT inside .claude/.
	if got := GetGlobalConfigPath(); got != filepath.Join(home, ".claude.json") {
		t.Errorf("GetGlobalConfigPath = %q", got)
	}
}

func TestGetGlobalConfigPathLegacyWins(t *testing.T) {
	home := isolate(t)
	legacy := filepath.Join(home, ".claude", ".config.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := GetGlobalConfigPath(); got != legacy {
		t.Errorf("GetGlobalConfigPath = %q, want legacy %q", got, legacy)
	}
}

func TestGetGlobalConfigPathRespectsCCD(t *testing.T) {
	isolate(t)
	ccd := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", ccd)
	if got := GetGlobalConfigPath(); got != filepath.Join(ccd, ".claude.json") {
		t.Errorf("GetGlobalConfigPath with CCD = %q", got)
	}
	if got := GetClaudeConfigHome(); got != ccd {
		t.Errorf("GetClaudeConfigHome = %q, want %q", got, ccd)
	}
	if got := GetCredentialsPath(); got != filepath.Join(ccd, ".credentials.json") {
		t.Errorf("GetCredentialsPath = %q", got)
	}
}
