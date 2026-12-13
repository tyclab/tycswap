//go:build !windows

package cli

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// exitSignals are the signals a command ends on.
var exitSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// exitBySignal restores sig's default action and sends it to this process.
func exitBySignal(sig os.Signal) {
	signal.Reset(sig)
	_ = syscall.Kill(os.Getpid(), sig.(syscall.Signal))
	time.Sleep(time.Second)
	os.Exit(128 + int(sig.(syscall.Signal)))
}
