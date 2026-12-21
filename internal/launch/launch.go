//go:build linux

package launch

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const LauncherMarker = "tycswap-start-launcher"

func Resolve(command string) (string, error) { return exec.LookPath(command) }

// IsWindowsExecutable reports whether bin or its resolved symlink target is a
// Windows executable (.exe or .cmd).
func IsWindowsExecutable(bin string) bool {
	if isWindowsExePath(bin) {
		return true
	}
	if real, err := filepath.EvalSymlinks(bin); err == nil && isWindowsExePath(real) {
		return true
	}
	return false
}

func isWindowsExePath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".exe" || ext == ".cmd"
}

// IsClaudeCommand also recognizes the versioned executable a provisioner's
// launcher passes after following the native installer's symlink.
func IsClaudeCommand(bin string) bool {
	if IsWindowsExecutable(bin) {
		return false
	}
	if strings.ToLower(filepath.Base(bin)) == "claude" {
		return true
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	dir := filepath.Join(home, ".local", "bin")
	return sameFile(bin, filepath.Join(dir, "claude"))
}

// ResolveDefault skips the provisioner's launcher so a plain start cannot recurse.
func ResolveDefault() (string, error) {
	self, _ := os.Executable()
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		path, err := filepath.Abs(filepath.Join(dir, "claude"))
		if err != nil {
			continue
		}
		bin, err := exec.LookPath(path)
		if err != nil || sameFile(bin, self) || isLauncher(bin) {
			continue
		}
		return bin, nil
	}
	return "", fmt.Errorf("real Claude executable not found; pass its verified path after 'tycswap start --': %w", exec.ErrNotFound)
}

func sameFile(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

func isLauncher(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() > 1024*1024 {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && bytes.Contains(data, []byte(LauncherMarker))
}

func ExitCode(err error) int {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return 127
	}
	return 1
}
