package cli

import (
	"io"
	"os"

	"github.com/mattn/go-isatty"
)

type ioStreams struct {
	in  io.Reader
	out io.Writer
	err io.Writer
}

func isTTY(f *os.File) bool {
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}
