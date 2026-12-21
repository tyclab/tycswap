//go:build linux

// Package authfile reads and writes the Antigravity CLI's live OAuth token, derives identity and resolves Agy paths.
package authfile

import (
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/paths"
)

func userHome() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// Home returns ~/.gemini/antigravity-cli, the directory read by agy.
func Home() string {
	return filepath.Join(userHome(), ".gemini", "antigravity-cli")
}

func LiveAuthPath() string {
	return filepath.Join(Home(), "antigravity-oauth-token")
}

func UnifiedAuthPath() string {
	return filepath.Join(Home(), "antigravity-oauth-token-unified")
}

func KeyringUnavailablePath() string {
	return filepath.Join(Home(), "cache", "antigravity-keyring-unavailable")
}

func StoreRoot() string {
	return filepath.Join(paths.GetBackupRoot(), "agy")
}

func SequencePath() string {
	return filepath.Join(StoreRoot(), "sequence.json")
}

func CredentialsDir() string {
	return filepath.Join(StoreRoot(), "credentials")
}

func CacheDir() string {
	return filepath.Join(StoreRoot(), "cache")
}

func LockPath() string {
	return filepath.Join(StoreRoot(), ".lock")
}
