//go:build linux

package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveDefaultSkipsLauncherAndSelf(t *testing.T) {
	launcher, real, selfDir := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(launcher, "claude"), []byte("#!/usr/bin/env sh\n# "+LauncherMarker+"\nexit 99\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(real, "claude")
	if err := os.WriteFile(path, []byte("#!/usr/bin/env sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	self, _ := os.Executable()
	if err := os.Symlink(self, filepath.Join(selfDir, "claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.Join([]string{selfDir, launcher, real}, string(os.PathListSeparator)))
	got, err := ResolveDefault()
	if err != nil || got != path {
		t.Fatalf("resolved=%q err=%v", got, err)
	}
	t.Setenv("PATH", launcher)
	_, err = ResolveDefault()
	if err == nil || ExitCode(err) != 127 {
		t.Fatalf("launcher-only err=%v code=%d", err, ExitCode(err))
	}
}

func TestWindowsExecutablesRejectedAndVersionedLinuxClaudeRecognized(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o700); err != nil {
		t.Fatal(err)
	}
	winDir := t.TempDir()
	exePath := filepath.Join(winDir, "claude.exe")
	cmdPath := filepath.Join(winDir, "claude.CMD")
	for _, p := range []string{exePath, cmdPath} {
		if err := os.WriteFile(p, []byte("stub"), 0o700); err != nil {
			t.Fatal(err)
		}
		if !IsWindowsExecutable(p) {
			t.Errorf("IsWindowsExecutable(%q) = false, want true", p)
		}
		if IsClaudeCommand(p) {
			t.Errorf("IsClaudeCommand(%q) = true, want false", p)
		}
	}

	alias := filepath.Join(localBin, "claude")
	if err := os.Symlink(exePath, alias); err != nil {
		t.Fatal(err)
	}
	if !IsWindowsExecutable(alias) {
		t.Errorf("IsWindowsExecutable(%q -> %q) = false, want true", alias, exePath)
	}
	if IsClaudeCommand(alias) {
		t.Errorf("IsClaudeCommand(%q -> %q) = true, want false", alias, exePath)
	}

	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	versionedDir := filepath.Join(home, ".local", "share", "claude", "versions")
	if err := os.MkdirAll(versionedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	versioned := filepath.Join(versionedDir, "2.1.0")
	if err := os.WriteFile(versioned, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(versioned, alias); err != nil {
		t.Fatal(err)
	}
	if IsWindowsExecutable(versioned) || IsWindowsExecutable(alias) {
		t.Errorf("Linux versioned Claude flagged as Windows executable")
	}
	if !IsClaudeCommand(versioned) || !IsClaudeCommand(alias) {
		t.Errorf("IsClaudeCommand(versioned=%v, alias=%v), want true for both", IsClaudeCommand(versioned), IsClaudeCommand(alias))
	}
}
