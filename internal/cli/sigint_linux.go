//go:build linux

package cli

import (
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"

	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/printer"
)

var sigintJSON atomic.Bool

var sigintNote atomic.Value

var exitingBySignal atomic.Bool

func setSigintJSON(v bool) { sigintJSON.Store(v) }

func setSigintNote(note string) { sigintNote.Store(note) }

func claimSigint() (release func()) { return claimSignals(os.Interrupt) }

func currentSigintNote() string {
	if v, ok := sigintNote.Load().(string); ok && v != "" {
		return v
	}
	return "Operation cancelled"
}

func installSigint(s ioStreams) {
	for _, sig := range exitSignals {
		if signal.Ignored(sig) {
			continue
		}
		ch := make(chan os.Signal, 1)
		signalChans[sig] = ch
		signal.Notify(ch, sig)
		go func() {
			for got := range ch {
				exitingBySignal.Store(true)
				endTracesBySignal(got)
				oauth.AwaitRefreshes()
				sigintCleanup()
				if got == os.Interrupt {
					writeSigintNote(s)
					os.Exit(130)
				}
				exitBySignal(got)
			}
		}()
	}
}

func awaitExit(code int) int {
	oauth.AwaitRefreshes()
	if exitingBySignal.Load() {
		select {}
	}
	lifecycle.RunCleanups()
	return code
}

func sigintCleanup() {
	lifecycle.RunCleanups()
	cclock.ReleaseAll()
}

func writeSigintNote(s ioStreams) {
	note := "\n" + printer.Dimmed(currentSigintNote())
	if sigintJSON.Load() {
		fmt.Fprintln(s.err, note)
	} else {
		fmt.Fprintln(s.out, note)
	}
}
