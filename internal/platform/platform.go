// Package platform detects the host OS family and container status.
package platform

import (
	"os"
	"runtime"
)

// Platform is the detected host OS family.
type Platform int

const (
	_ Platform = iota
	// Linux is a non-WSL Linux host.
	Linux
	// WSL is Linux running under Windows Subsystem for Linux.
	WSL
	// Windows is Microsoft Windows (GOOS=windows).
	Windows
	// Unknown is any other platform.
	Unknown
)

// Detect returns WSL on linux when WSL_DISTRO_NAME is non-empty; it never shells out to uname.
func Detect() Platform {
	switch {
	case runtime.GOOS == "windows":
		return Windows
	case runtime.GOOS == "linux":
		if os.Getenv("WSL_DISTRO_NAME") != "" {
			return WSL
		}
		return Linux
	default:
		return Unknown
	}
}

// String returns the export/JSON tag for the platform.
func (p Platform) String() string {
	switch p {
	case Linux:
		return "linux"
	case WSL:
		return "wsl"
	case Windows:
		return "windows"
	default:
		return "unknown"
	}
}

// IsWindows reports whether the process runs on Microsoft Windows.
func IsWindows() bool {
	return runtime.GOOS == "windows"
}
