//go:build linux

package cli

import (
	"path/filepath"
	"time"

	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/paths"
)

func appLockPath() string { return filepath.Join(paths.GetBackupRoot(), "app.lock") }

func acquireAppLock() (lock *filelock.FileLock, held bool, err error) {
	return acquireLockAt(appLockPath())
}

func appIsRunning() bool {
	held, err := lockHeldAt(appLockPath(), 50*time.Millisecond)
	return held || err != nil
}
