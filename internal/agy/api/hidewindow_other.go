//go:build !windows

package api

import "os/exec"

// No console window to hide off Windows; see hidewindow_windows.go.
func hideWindow(*exec.Cmd) {}
