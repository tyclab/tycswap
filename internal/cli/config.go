package cli

import (
	"fmt"
	"io"
)

func subError(prog string, stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "usage: %s ...\n", prog)
	fmt.Fprintf(stderr, "%s: error: %s\n", prog, msg)
	return 2
}
