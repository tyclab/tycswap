//go:build linux

package authfile

import (
	"os"
	"sync"
	"testing"
	"time"
)

type fakeLiveKeyring struct {
	mu       sync.Mutex
	values   map[[2]string]string
	getCalls int
	getErr   error
	setErr   error
}

func newFakeLiveKeyring() *fakeLiveKeyring {
	return &fakeLiveKeyring{values: map[[2]string]string{}}
}

func (f *fakeLiveKeyring) Get(service, account string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getCalls++
	if f.getErr != nil {
		return "", false, f.getErr
	}
	v, ok := f.values[[2]string{service, account}]
	return v, ok, nil
}

func (f *fakeLiveKeyring) Set(service, account, value string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return f.setErr
	}
	f.values[[2]string{service, account}] = value
	return nil
}

func stubBypassEnv(t *testing.T, goos string, env map[string]string, files map[string]string, mtimes map[string]time.Time, now time.Time) {
	t.Helper()
	origOS, origEnv, origStat, origRead, origNow := currentGOOS, getenv, statFile, readProcFile, nowFunc
	t.Cleanup(func() {
		currentGOOS, getenv, statFile, readProcFile, nowFunc = origOS, origEnv, origStat, origRead, origNow
	})
	currentGOOS = func() string { return goos }
	getenv = func(k string) string { return env[k] }
	readProcFile = func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
	statFile = func(p string) (os.FileInfo, error) {
		if mt, ok := mtimes[p]; ok {
			return fakeFileInfo{modTime: mt}, nil
		}
		return nil, os.ErrNotExist
	}
	nowFunc = func() time.Time { return now }
}

type fakeFileInfo struct {
	os.FileInfo
	modTime time.Time
}

func (f fakeFileInfo) ModTime() time.Time { return f.modTime }
