package cli

import (
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/filelock"
)

var startGrace = func() time.Duration {
	if testing.Testing() {
		return 100 * time.Millisecond
	}
	return 2 * time.Second
}()

func acquireLockAt(path string) (lock *filelock.FileLock, held bool, err error) {
	l := filelock.New(path, startGrace)
	ok, err := l.Acquire(startGrace)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	return l, true, nil
}

func lockHeldAt(path string, wait time.Duration) (bool, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	l := filelock.New(path, wait)
	ok, err := l.Acquire(wait)
	if err != nil {
		return false, err
	}
	if !ok {
		return true, nil
	}
	_ = l.Release()
	return false, nil
}
