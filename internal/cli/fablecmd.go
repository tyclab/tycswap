package cli

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// fableRow is one account the menu's Fable sign-in offers (DESIGN A107).
// Missing: a walk asks its Fable sign-in (DESIGN A114, A137).
type fableRow struct {
	Number, Email  string
	Answer         store.FableAnswer
	Login, Missing bool
}

// fableCommand handles `tycswap fable ...`; argv excludes "fable". Only
// `--login`, `tycswap login --lineage fable`, is left: the marks and their
// list were removed (DESIGN A138). terminal: stdin and stdout are terminals,
// which --login needs.
func fableCommand(prog string, argv []string, s ioStreams, terminal bool) int {
	login, help := false, false
	for _, tok := range argv {
		switch tok {
		case "--allow", "--disallow", "--list":
			return removedMarkCommand(prog, "fable "+tok, s.err)
		case "--login":
			login = true
		case "-h", "--help":
			help = true
		default:
			if strings.HasPrefix(tok, "-") {
				return subError(prog+" fable", s.err, "unrecognized option: "+tok)
			}
			return subError(prog+" fable", s.err, "unrecognized arguments: "+tok)
		}
	}
	if help {
		return renderFableHelp(prog, s.out)
	}
	if !login {
		return subError(prog+" fable", s.err, "expected --login")
	}
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		return renderDomainError(err, false, s.out, s.err)
	}
	if code, blocked := guardRoot(s.err); blocked {
		return code
	}
	setSigintJSON(false)
	return loginWalk(prog, sw, loginArguments{lineage: reporting.LineageFable}, s, terminal)
}

// fableRows is every roster account in order, with its Fable answer, whether
// it holds a Fable login, and whether a walk asks its Fable sign-in: the
// accounts reporting.FableSignInNeeded names (DESIGN A115, A137).
func fableRows(sw *core.Switcher) ([]fableRow, error) {
	// No roster is an empty list, as mythos --list reads it.
	data, err := sw.SequenceForUpdate()
	if err != nil {
		return nil, err
	}
	needed := reporting.FableSignInNeeded(sw.Store)
	rows := make([]fableRow, 0, len(data.Sequence))
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		_, email, _, err := sw.ResolveAccountFrom(data, num)
		if err != nil {
			continue
		}
		r := fableRow{Number: num, Email: email, Answer: sw.Store.FableEntitlement(data, num), Login: sw.Store.HasFableLogin(num)}
		r.Missing = slices.Contains(needed, num)
		rows = append(rows, r)
	}
	return rows, nil
}

func renderFableHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, "usage: %s fable --login\n", prog)
	fmt.Fprintln(out, "\n--login is tycswap login --lineage fable: it signs in for Fable, one after another, every")
	fmt.Fprintln(out, "account the Fable store could use that has no Fable login or one to sign in again, once some")
	fmt.Fprintln(out, "account has a Fable login; before each browser sign-in it asks: Enter, s to skip, q to stop.")
	fmt.Fprintln(out, "It needs a terminal. Which accounts run Fable: tycswap cvp; to force one: tycswap models ID")
	fmt.Fprintln(out, "--force fable, or --force mythos,fable to keep its Mythos force.")
	return 0
}
