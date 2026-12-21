//go:build linux

package cli

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/atomicfile"
)

func mintRemoteToken(r io.Reader) (string, error) {
	buf := make([]byte, remoteTokenBytes)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", fmt.Errorf("minting the remote token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func remoteTokenPath(backupDir string) string { return filepath.Join(backupDir, "remote.token") }

func writeRemoteToken(path, token string) error {
	return atomicfile.Write(path, []byte(token+"\n"), atomicfile.Opts{FileMode: 0o600, DirMode: 0o700})
}

func removeRemoteToken(path string) { _ = os.Remove(path) }
