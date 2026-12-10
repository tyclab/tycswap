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

var sigintNote atomic.Value // string

// exitingBySignal is set once a signal in exitSignals arrived.
var exitingBySignal atomic.Bool

// setSigintJSON records JSON mode, which sends the cancel note to stderr.
func setSigintJSON(v bool) { sigintJSON.Store(v) }

func setSigintNote(note string) { sigintNote.Store(note) }

// signalChans holds the program-wide notifier's channel of each signal in
// exitSignals; installSigint fills it before any command runs.
var signalChans = map[os.Signal]chan os.Signal{}

// claimSigint stops the notifier; the caller must already have its own signal context, or a Ctrl-C in between takes the default action.
func claimSigint() (release func()) { return claimSignals(os.Interrupt) }

// claimSignals is claimSigint for each of sigs.
func claimSignals(sigs ...os.Signal) (release func()) {
	var claimed []os.Signal
	for _, sig := range sigs {
		if ch := signalChans[sig]; ch != nil {
			signal.Stop(ch)
			claimed = append(claimed, sig)
		}
	}
	return func() {
		for _, sig := range claimed {
			signal.Notify(signalChans[sig], sig)
		}
	}
}

func currentSigintNote() string {
	if v, ok := sigintNote.Load().(string); ok && v != "" {
		return v
	}
	return "Operation cancelled"
}

// Default SIGINT kills before the cancel note runs, so cli reproduces
// Python's note and exit 130. Each of exitSignals not ignored at
// start (nohup) waits for a token refresh in flight, then exits as before:
// SIGINT with the note and 130, the others by their default action.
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

// awaitExit returns code once no token refresh is in flight, so one running
// in another goroutine is not cut; a signal that arrived meanwhile ends the
// process instead. The registered cleanups run as on a signal: an Agy quota
// read that outlasted its command's wait still holds a staged login.
func awaitExit(code int) int {
	oauth.AwaitRefreshes()
	if exitingBySignal.Load() {
		select {}
	}
	lifecycle.RunCleanups()
	return code
}

// sigintCleanup runs what exiting from the SIGINT goroutine skips. The
// registered cleanups restore any terminal state a live prompt left off (echo
// disabled by a no-echo Secret prompt), whose deferred restore never runs. Then, last, the Claude Code locks the process holds are
// released, whose deferred releases never run either.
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
