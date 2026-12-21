//go:build linux

package reporting

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/store"
)

// TestDefaultLoginIdleWithoutAsker: the hook asks for its session, whose
// link points at the own login it came up on and belongs to the Claude Code
// process, not to the hook's: the default login is idle while no other live
// link points at it.
func TestDefaultLoginIdleWithoutAsker(t *testing.T) {
	s := newStore(t, nil, nil)
	root := s.BackupDir()
	own := filepath.Join(store.MythosLoginRoot(root), strings.Repeat("ab", 32))
	if err := os.MkdirAll(own, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.DefaultProfileDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	// The session's process: a child that lives while the test runs.
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	start, ok := procdetect.ProcStartTime(child.Process.Pid)
	if !ok {
		t.Fatal("no start time for the session's process")
	}
	if _, err := CreateSessionLink(root, own); err != nil { // makes the private links folder
		t.Fatal(err)
	}
	caller := filepath.Join(root, "links", fmt.Sprintf("%d-%s-%032x", child.Process.Pid, start, 1))
	if err := os.Symlink(own, caller); err != nil {
		t.Fatal(err)
	}
	if !DefaultLoginIdle(root, caller) {
		t.Fatal("the default login is busy for a session that runs on its own login in another process")
	}
	other, err := CreateSessionLink(root, s.DefaultProfileDir())
	if err != nil {
		t.Fatal(err)
	}
	if DefaultLoginIdle(root, caller) {
		t.Fatal("another live session's link points at the default login, which reads idle")
	}
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if !DefaultLoginIdle(root, caller) {
		t.Fatal("the default login is busy once the other session left")
	}
}
