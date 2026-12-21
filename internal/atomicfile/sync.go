//go:build linux

package atomicfile

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

// flush is false in a test binary: no crash has to spare a temporary store.
var flush = !testing.Testing()

// SyncFile flushes f to stable storage before it is renamed into place, so a
// crash cannot leave an empty or torn credential file under the final name. A
// filesystem that does not support fsync (EINVAL, ENOTSUP) is not an error.
func SyncFile(f *os.File) error {
	if !flush {
		return nil
	}
	if err := f.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}

// SyncDir flushes dir after a rename so the new directory entry survives a
// crash. Best effort: an error is ignored.
func SyncDir(dir string) {
	if !flush {
		return
	}
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}
