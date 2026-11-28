package cli

import (
	"os"
	"syscall"
)

// exitSignals are the signals a command ends on: Go delivers a console's
// close, logoff and shutdown events as SIGTERM (DESIGN A129).
var exitSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// statusControlCExit is STATUS_CONTROL_C_EXIT, 0xC000013A as an int32.
const statusControlCExit = -1073741510

// exitBySignal ends the process with the code the console's default handler
// ends it with.
func exitBySignal(os.Signal) { os.Exit(statusControlCExit) }
