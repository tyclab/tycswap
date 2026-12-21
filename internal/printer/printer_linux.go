//go:build linux

package printer

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	codeBold   = "\033[1m"
	codeDim    = "\033[2m"
	codeYellow = "\033[33m"
	codeMuted  = "\033[38;5;250m"
)

func Muted(text string) string { return style(text, codeMuted) }

func Dimmed(text string) string { return style(text, codeDim) }

func Bolded(text string) string { return style(text, codeBold) }

func BoldAccent(text string) string { return style(text, codeBold, codeAccent) }

func Yellowed(text string) string { return style(text, codeYellow) }

func Warning(msg string) {
	fmt.Fprintln(os.Stdout, style(msg, codeYellow))
}

var entrypointLabels = map[string]string{
	"cli":            "CLI",
	"claude-vscode":  "VS Code",
	"claude-desktop": "Desktop",
	"sdk-cli":        "SDK",
	"sdk-ts":         "SDK",
	"sdk-py":         "SDK",
	"mcp":            "MCP",
	"local-agent":    "Agent",
	"remote":         "Remote",
}

var ideShortNames = map[string]string{
	"Visual Studio Code": "VS Code",
}

func EntrypointLabel(entrypoint string) string {
	if v, ok := entrypointLabels[entrypoint]; ok {
		return v
	}
	return entrypoint
}

func IDEShortName(ideName string) string {
	if v, ok := ideShortNames[ideName]; ok {
		return v
	}
	return ideName
}

func AbbreviatePath(path string) string {
	h, err := os.UserHomeDir()
	if err != nil || h == "" {
		return path
	}
	return abbreviateUnder(path, h, string(os.PathSeparator))
}

func abbreviateUnder(path, home, sep string) string {
	home = strings.TrimSuffix(home, sep)
	if home == "" {
		return path
	}
	if path == home || strings.HasPrefix(path, home+sep) {
		return "~" + path[len(home):]
	}
	return path
}

func FormatAge(startedAtMs int64) string {
	return formatAgeAt(startedAtMs, time.Now())
}

func FormatElapsed(seconds float64) string { return formatElapsed(int64(seconds)) }
