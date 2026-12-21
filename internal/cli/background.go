package cli

import (
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/paths"
)

func appLogPath() string {
	return filepath.Join(paths.GetBackupRoot(), "app.log")
}

const maxAppLog = 5 << 20

func openAppLog(logPath string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return nil, err
	}
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > maxAppLog {
		_ = os.Rename(logPath, logPath+".1")
	}
	return os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}
