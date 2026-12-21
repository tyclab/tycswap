//go:build linux

package paths

import (
	"os"
	"path/filepath"
)

// GetSecureStorageHome returns CLAUDE_SECURESTORAGE_CONFIG_DIR when set,
// ~/.claude when set but empty, else the config home.
func GetSecureStorageHome() string {
	if env, ok := os.LookupEnv("CLAUDE_SECURESTORAGE_CONFIG_DIR"); ok {
		if env == "" {
			return filepath.Join(home(), ".claude")
		}
		return env
	}
	return GetClaudeConfigHome()
}

// GetClaudeSettingsPath returns <config_home>/settings.json.
func GetClaudeSettingsPath() string {
	return filepath.Join(GetClaudeConfigHome(), "settings.json")
}

// OldBackupRoots returns the old store roots `tycswap migrate` inspects.
func OldBackupRoots() []string {
	legacy := filepath.Join(home(), OldDotStoreDirname)
	var roots []string
	if xdg, ok := xdgDataHome(); ok {
		roots = append(roots, filepath.Join(xdg, OldStoreDirname))
	} else {
		roots = append(roots, filepath.Join(home(), ".local", "share", OldStoreDirname))
	}
	return append(roots, legacy)
}

func FableScopeDir(root string) string { return filepath.Join(root, "fable") }

func FableStoreDir(root string) string { return filepath.Join(FableScopeDir(root), "store") }

func FableCredentialsDir(root string) string { return filepath.Join(root, "credentials-fable") }
