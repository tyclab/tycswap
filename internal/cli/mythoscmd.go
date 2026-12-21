//go:build linux

package cli

import (
	"fmt"
	"io"
)

// marksReplaced is what replaces the hand marks, in one line.
const marksReplaced = "tycswap cvp shows what each account is offered, tycswap models ID SET excludes a model, " +
	"tycswap models ID --force mythos|fable|mythos,fable sets what is forced"

// removedMarkCommand answers a removed mark form with exit 2, as the other
// removed commands do.
func removedMarkCommand(prog, form string, stderr io.Writer) int {
	fmt.Fprintf(stderr, "%s: error: %s %s was removed: %s.\n", prog, prog, form, marksReplaced)
	return 2
}

// mythosCommand is the removed `tycswap mythos`, every form.
func mythosCommand(prog string, argv []string, streams ioStreams) int {
	form := "mythos"
	if len(argv) > 0 && (argv[0] == "--allow" || argv[0] == "--disallow" || argv[0] == "--auto" || argv[0] == "--list") {
		form += " " + argv[0]
	}
	return removedMarkCommand(prog, form, streams.err)
}
