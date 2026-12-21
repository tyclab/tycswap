//go:build linux

package cli

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/trayview"
)

func setupHint(section string) string {
	if command := trayview.SetupCommand(section); command[0] == "login" {
		return "tycswap " + strings.Join(command, " ")
	}
	return "tycswap menu add"
}

func openAccountSetup(section string) error {
	if !trayview.ValidMenuSection(section) {
		return fmt.Errorf("unknown menu section")
	}
	if platform.Detect() == platform.WSL && os.Getenv("WSL_DISTRO_NAME") == "" {
		entry, command := "Add account", "tycswap"
		if trayview.SetupCommand(section)[0] == "login" {
			entry, command = "Sign in…", setupHint(section)
		}
		return fmt.Errorf("this background service has no desktop session; choose %s in the Windows tray, or run %s in a WSL terminal", entry, command)
	}
	exe := exePath()
	if exe == "" {
		return fmt.Errorf("cannot locate tycswap; open a terminal and run %s", setupHint(section))
	}
	cmd, err := accountSetupCommand(runtime.GOOS, os.Getenv("WSL_DISTRO_NAME"), exe, section)
	if err != nil {
		return err
	}
	return setupStart(cmd)
}

func accountSetupCommand(goos, distro, exe string, sections ...string) (*exec.Cmd, error) {
	section := "add"
	if len(sections) > 0 {
		section = sections[0]
	}
	if !trayview.ValidMenuSection(section) {
		return nil, fmt.Errorf("unknown menu section")
	}
	if goos == "windows" {
		if wt, err := setupLookPath("wt.exe"); err == nil {
			return windowsTerminalCommand(wt, exe, trayview.SetupCommand(section)...), nil
		}
		return windowsSetupCommand(exe, trayview.SetupCommand(section)...), nil
	}
	if distro != "" {
		if wt, err := setupLookPath("wt.exe"); err == nil {
			return windowsTerminalCommand(wt, "wsl.exe", wslLoginArgs(distro, exe, section)...), nil
		}
		args := append([]string{"--distribution", distro, "--exec"}, setupLoginArgs(exe, section)...)
		if ps, err := setupLookPath("powershell.exe"); err == nil {
			return powershellSetupCommand(ps, "wsl.exe", args...), nil
		}
		return nil, fmt.Errorf("Windows console launcher is unavailable; open a WSL terminal and run %s", setupHint(section))
	}
	for _, candidate := range []struct{ name, flag string }{
		{"x-terminal-emulator", "-e"}, {"gnome-terminal", "--"}, {"konsole", "-e"}, {"xterm", "-e"},
	} {
		if binary, err := setupLookPath(candidate.name); err == nil {
			return exec.Command(binary, append([]string{candidate.flag}, setupLoginArgs(exe, section)...)...), nil
		}
	}
	return nil, fmt.Errorf("no desktop terminal is available; run %s in a terminal on this computer", setupHint(section))
}
