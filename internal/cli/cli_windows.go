//go:build windows

package cli

import (
	"os"

	"github.com/tyclab/tycswap/internal/printer"
)

// Main is the native Windows process entry point (remote tray only).
func Main() int {
	printer.ForceUTF8Output()
	prog := progName(os.Args[0])
	streams := ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr}
	return nativeWindowsMain(prog, os.Args[1:], streams)
}
