//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
)

func defaultGeteuid() int { return os.Geteuid() }

func warningTo(w io.Writer, msg string) {
	fmt.Fprintln(w, printer.Yellowed(msg))
}

var RunTUI func(f any, start string) int

var geteuid = defaultGeteuid

var newSwitcher = func(opts store.Options) (*core.Switcher, error) {
	return core.New(opts)
}

func constructSwitcher(debug bool, stderr io.Writer) (*core.Switcher, error) {
	return newSwitcher(store.Options{
		Debug:  debug,
		OAuth:  oauth.NewHTTPClient(),
		Stderr: stderr,
	})
}

func guardRoot(stderr io.Writer) (int, bool) {
	if platform.IsWindows() {
		return 0, false
	}
	if geteuid() == 0 && !platform.RunningInContainer() {
		errorTo(stderr, "Error: Do not run this script as root (unless running in a container)")
		return 1, true
	}
	return 0, false
}

func renderDomainError(err error, jsonMode bool, stdout, stderr io.Writer) int {
	if jsonMode {
		writeJSONIndent(stdout, jsonout.ErrorEnvelope(err))
	} else {
		errorTo(stderr, "Error: "+err.Error())
	}
	return 1
}

func isDomainError(err error) bool { return cerr.IsClaudeSwitchError(err) }

func writeJSONIndent(out io.Writer, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return
	}
	out.Write(b)
	fmt.Fprintln(out)
}

func writeJSONCompact(out io.Writer, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	out.Write(b)
	fmt.Fprintln(out)
}
