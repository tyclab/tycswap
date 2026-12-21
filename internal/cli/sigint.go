package cli

import (
	"os"
	"os/signal"
)

var signalChans = map[os.Signal]chan os.Signal{}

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
