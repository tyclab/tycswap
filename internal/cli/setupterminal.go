package cli

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/trayview"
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

func setupShellCommand(exe, section string) string {
	words := []string{shellWord(exe)}
	for _, word := range trayview.SetupCommand(section) {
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
	if !trayview.ValidMenuSection(section) {
		return fmt.Errorf("unknown menu section")
	}
	distro := remoteSetupDistro(tokenFile)
	if !platform.IsWindows() || distro == "" {
		return fallback()
	}
	if wt, err := setupLookPath("wt.exe"); err == nil {
		return setupStart(windowsTerminalCommand(wt, "wsl.exe", wslLoginArgs(distro, "tycswap", section)...))
	}
	args := append([]string{"--distribution", distro, "--exec"}, setupLoginArgs("tycswap", section)...)
	return setupStart(windowsSetupCommand("wsl.exe", args...))
}

func windowsTerminalCommand(wt, exe string, args ...string) *exec.Cmd {
	return exec.Command(wt, append([]string{"-w", "0", "new-tab", "--title", brandName() + " setup", exe}, args...)...)
}

func wslLoginArgs(distro, exe, section string) []string {
	return append([]string{"--distribution", distro, "--shell-type", "login", "--", exe}, trayview.SetupCommand(section)...)
}

func canOpenRemoteSetup(tokenFile string) bool {
	return platform.IsWindows() && remoteSetupDistro(tokenFile) != ""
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
