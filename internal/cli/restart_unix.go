//go:build !windows

package cli

import (
	"os"
	"syscall"
)

// restartSelf starts the updated executable in its own session so it
// survives the caller's exit. A Cocoa status item needs a fresh PID.
// With execve, LaunchServices and WindowServer still associate the PID
// with the old image, so the new process never gets its icon.
// Tests replace restartSelf to observe the handoff without launching a process.
var restartSelf = func(installedTag string) error {
	exe := exePath()
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return err
		}
	}
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()
	files := []*os.File{devnull, os.Stdout, os.Stderr}
	p, err := os.StartProcess(exe, os.Args, &os.ProcAttr{
		Env:   append(os.Environ(), justInstalledEnv()+"="+installedTag),
		Files: files,
		Sys:   &syscall.SysProcAttr{Setsid: true},
	})
	if err != nil {
		return err
	}
	return p.Release()
}
