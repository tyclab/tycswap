//go:build !windows

package cli

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// exitSignals are the signals a command ends on (DESIGN A129).
var exitSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// exitBySignal ends the process by sig's default action, as it would have
// ended without a handler.
func exitBySignal(sig os.Signal) {
	signal.Reset(sig)
	_ = syscall.Kill(os.Getpid(), sig.(syscall.Signal))
	time.Sleep(time.Second)
	os.Exit(128 + int(sig.(syscall.Signal)))
}
