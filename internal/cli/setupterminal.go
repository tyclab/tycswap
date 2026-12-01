package cli

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/web"
)

var setupLookPath = exec.LookPath
var setupStart = func(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func shellWord(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

func setupLoginArgs(exe string, sections ...string) []string {
	section := "add"
	if len(sections) > 0 {
		section = sections[0]
	}
	return []string{"/bin/sh", "-lc", `exec "${SHELL:-/bin/sh}" -lc "$1"`, "tycswap-setup", "exec " + setupShellCommand(exe, section)}
}

// setupShellCommand is the setup's command line for a shell: exe and the
// command the section names (web.SetupCommand), each word quoted.
func setupShellCommand(exe, section string) string {
	words := []string{shellWord(exe)}
	for _, word := range web.SetupCommand(section) {
		words = append(words, shellWord(word))
	}
	return strings.Join(words, " ")
}

func powershellSetupCommand(ps, exe string, args ...string) *exec.Cmd {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = windowsArgument(arg)
	}
	script := "Start-Process -ErrorAction Stop -WindowStyle Normal -FilePath '" + strings.ReplaceAll(exe, "'", "''") + "' -ArgumentList '" + strings.ReplaceAll(strings.Join(quoted, " "), "'", "''") + "'"
	return exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", script)
}

// setupHint is the command to run by hand when the setup's terminal cannot
// open: the sign-in walk's for a sign-in section (DESIGN A137), else the
// menu's.
func setupHint(section string) string {
	if command := web.SetupCommand(section); command[0] == "login" {
		return "tycswap " + strings.Join(command, " ")
	}
	return "tycswap menu add"
}

func openAccountSetup(section string) error {
	if !web.ValidMenuSection(section) {
		return fmt.Errorf("unknown menu section")
	}
	if platform.Detect() == platform.WSL && os.Getenv("WSL_DISTRO_NAME") == "" {
		entry, command := "Add account", "tycswap"
		if web.SetupCommand(section)[0] == "login" {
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
	if !web.ValidMenuSection(section) {
		return nil, fmt.Errorf("unknown menu section")
	}
	if goos == "windows" {
		if wt, err := setupLookPath("wt.exe"); err == nil {
			return windowsTerminalCommand(wt, exe, web.SetupCommand(section)...), nil
		}
		return windowsSetupCommand(exe, web.SetupCommand(section)...), nil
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
	if goos == "darwin" {
		command := setupShellCommand(exe, section)
		return exec.Command("osascript", "-e", "tell application \"Terminal\" to do script "+strconv.Quote(command), "-e", "tell application \"Terminal\" to activate"), nil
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

func remoteSetupDistro(tokenFile string) string {
	parts := strings.Split(strings.ReplaceAll(tokenFile, "/", `\`), `\`)
	if len(parts) < 5 || parts[0] != "" || parts[1] != "" ||
		(!strings.EqualFold(parts[2], "wsl.localhost") && !strings.EqualFold(parts[2], "wsl$")) ||
		parts[3] == "" || parts[3] == "." || parts[3] == ".." {
		return ""
	}
	return parts[3]
}

func openRemoteAccountSetup(tokenFile string, fallback func() error, sections ...string) error {
	section := "add"
	if len(sections) > 0 {
		section = sections[0]
	}
	if !web.ValidMenuSection(section) {
		return fmt.Errorf("unknown menu section")
	}
	distro := remoteSetupDistro(tokenFile)
	if runtime.GOOS != "windows" || distro == "" {
		return fallback()
	}
	if wt, err := setupLookPath("wt.exe"); err == nil {
		return setupStart(windowsTerminalCommand(wt, "wsl.exe", wslLoginArgs(distro, "tycswap", section)...))
	}
	args := append([]string{"--distribution", distro, "--exec"}, setupLoginArgs("tycswap", section)...)
	return setupStart(windowsSetupCommand("wsl.exe", args...))
}

// windowsTerminalCommand opens the setup as a new tab of the current Windows
// Terminal window (DESIGN A81); without an open window Windows Terminal
// opens one. The tab runs exe with args under the default profile's look,
// instead of the fresh console Start-Process allocates.
func windowsTerminalCommand(wt, exe string, args ...string) *exec.Cmd {
	return exec.Command(wt, append([]string{"-w", "0", "new-tab", "--title", brandName() + " setup", exe}, args...)...)
}

// wslLoginArgs runs the setup in the distro through wsl.exe's own login
// shell. Windows Terminal splits every argument at ";" and cannot carry a
// double quote, which rules out the sh wrapper of setupLoginArgs there.
// wsl.exe quotes each word for that shell itself, so exe is passed as is.
func wslLoginArgs(distro, exe, section string) []string {
	return append([]string{"--distribution", distro, "--shell-type", "login", "--", exe}, web.SetupCommand(section)...)
}

func canOpenRemoteSetup(tokenFile string) bool {
	return runtime.GOOS == "windows" && remoteSetupDistro(tokenFile) != ""
}

func windowsArgument(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, c := range s {
		if c == '\\' {
			slashes++
			continue
		}
		if c == '"' {
			b.WriteString(strings.Repeat("\\", slashes*2+1))
		} else {
			b.WriteString(strings.Repeat("\\", slashes))
		}
		slashes = 0
		b.WriteRune(c)
	}
	b.WriteString(strings.Repeat("\\", slashes*2))
	b.WriteByte('"')
	return b.String()
}
