package cli

import (
	"fmt"
	"io"

	"github.com/tyclab/tycswap/internal/printer"
)

const (
	ansiRed   = "\033[31m"
	ansiReset = "\033[0m"
)

func errorTo(w io.Writer, msg string) {
	if printer.ColorsEnabled() {
		msg = ansiRed + msg + ansiReset
	}
	fmt.Fprintln(w, msg)
}
