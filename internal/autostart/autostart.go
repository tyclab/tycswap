// Package autostart registers `tycswap app` to start at login:
// an XDG autostart entry on Linux, a HKCU Run value on Windows, or there a
// scheduled logon task of the same name where a provisioner made one. Stdlib
// plus golang.org/x/sys/windows/registry.
package autostart

import (
	"errors"
	"os"
	"runtime"

	"github.com/tyclab/tycswap/internal/brand"
)

// Label is the desktop-entry and registry value name:
// the build's reverse-DNS identifier (brand.Identifier).
var Label = brand.Sanitized().Identifier

// ErrUnsupported means this OS has no autostart integration here.
var ErrUnsupported = errors.New("autostart: unsupported platform")

// Config locates the user's profile and the binary to start. Zero values are
// filled from the process (home dir, os.Executable).
type Config struct {
	Home string
	Exe  string
	// Args are appended to Exe; default {"app"}.
	Args []string
	// Label names the entry (the .desktop file, the Run value); default Label.
	// A remote tray uses its own, so a machine that also runs the local app
	// keeps both entries.
	Label string
	// GOOS overrides runtime.GOOS (tests only).
	GOOS string
}

func (c Config) withDefaults() Config {
	if c.Home == "" {
		c.Home, _ = os.UserHomeDir()
	}
	if c.Exe == "" {
		c.Exe, _ = os.Executable()
	}
	if c.Args == nil {
		c.Args = []string{"app"}
	}
	if c.Label == "" {
		c.Label = Label
	}
	if c.GOOS == "" {
		c.GOOS = runtime.GOOS
	}
	return c
}

// Enable registers the start-at-login entry, replacing an existing one.
func Enable(c Config) error {
	c = c.withDefaults()
	switch c.GOOS {
	case "linux":
		return xdgEnable(c)
	case "windows":
		return windowsSet(c, true)
	}
	return ErrUnsupported
}

// Disable removes the entry; a missing entry is not an error.
func Disable(c Config) error {
	c = c.withDefaults()
	switch c.GOOS {
	case "linux":
		return xdgDisable(c)
	case "windows":
		return windowsSet(c, false)
	}
	return ErrUnsupported
}

// Entry is start at login as its owner reports it.
type Entry struct {
	Enabled bool
	// Task names the scheduled logon task that owns start at login on this
	// Windows box; "" where the platform's own entry does.
	Task string
}

// Enabled reports whether start at login is on.
func Enabled(c Config) (bool, error) {
	e, err := Status(c)
	return e.Enabled, err
}

// Status reads start at login from its owner: on Linux whether the entry
// exists, on Windows the logon task's state where there is one, else whether
// the Run value exists.
func Status(c Config) (Entry, error) {
	c = c.withDefaults()
	switch c.GOOS {
	case "linux":
		on, err := fileExists(xdgPath(c))
		return Entry{Enabled: on}, err
	case "windows":
		return windowsStatus(c)
	}
	return Entry{}, ErrUnsupported
}

func fileExists(p string) (bool, error) {
	_, err := os.Stat(p)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}
