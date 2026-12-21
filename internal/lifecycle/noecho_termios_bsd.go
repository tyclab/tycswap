//go:build dragonfly || freebsd || netbsd || openbsd

package lifecycle

import "golang.org/x/sys/unix"

// BSD termios read/write ioctl requests.
const (
	ioctlReadTermios  = unix.TIOCGETA
	ioctlWriteTermios = unix.TIOCSETA
)
