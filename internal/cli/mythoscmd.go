// tycswap mythos marks the accounts that run Claude Mythos (DESIGN A106,
// A136).
package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

// mythosCommand is `tycswap mythos --allow ID | --disallow ID | --auto ID |
// --list`, with the forms and exit codes of start's management forms: 0
// done, 1 a store or account error, 2 a usage error.
func mythosCommand(prog string, argv []string, streams ioStreams) int {
	action, id := "", ""
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		switch tok {
		case "-h", "--help":
			return renderMythosHelp(prog, streams.out)
		case "--allow", "--disallow", "--auto":
			if i+1 == len(argv) || argv[i+1] == "" || strings.HasPrefix(argv[i+1], "--") {
				return subError(prog+" mythos", streams.err, tok+" requires an account identifier")
			}
			if action != "" {
				return subError(prog+" mythos", streams.err, "options are exclusive")
			}
			i++
			action, id = tok, argv[i]
		case "--list":
			if action != "" {
				return subError(prog+" mythos", streams.err, "options are exclusive")
			}
			action = tok
		default:
			if strings.HasPrefix(tok, "-") {
				return subError(prog+" mythos", streams.err, "unrecognized option: "+tok)
			}
			return subError(prog+" mythos", streams.err, "unexpected argument: "+tok)
		}
	}
	if action == "" {
		return subError(prog+" mythos", streams.err, "one of --allow ID, --disallow ID, --auto ID or --list is required")
	}
	if code, blocked := guardRoot(streams.err); blocked {
		return code
	}
	sw, err := constructSwitcher(false, streams.err)
	if err != nil {
		mythosNotice(streams.err, err.Error())
		return 1
	}
	if action == "--list" {
		data, err := sw.SequenceForUpdate()
		if err != nil {
			mythosNotice(streams.err, err.Error())
			return 1
		}
		for _, n := range data.Sequence {
			if num := strconv.Itoa(n); sw.Store.MythosFor(data, num) {
				fmt.Fprintln(streams.out, num)
			}
		}
		return 0
	}
	if action == "--auto" {
		err = sw.ClearMythosMark(id)
	} else {
		err = sw.SetMythos(id, action == "--allow")
	}
	if err != nil {
		mythosNotice(streams.err, err.Error())
		return 1
	}
	return 0
}

func mythosNotice(stderr io.Writer, message string) {
	fmt.Fprintln(stderr, "tycswap mythos: "+strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, message))
}

func renderMythosHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, "usage: %s mythos --allow ID | --disallow ID | --auto ID | --list\n", prog)
	fmt.Fprintln(out, "\nAn account runs Claude Mythos when its model catalog offers it (tycswap cvp), unless")
	fmt.Fprintln(out, "you say otherwise: --allow and --disallow decide for it, --auto takes your word back.")
	fmt.Fprintln(out, "--list lists the accounts that run Mythos.")
	fmt.Fprintln(out, "While a session runs Mythos and such an account has room, auto-switch keeps the shared login")
	fmt.Fprintln(out, "on one, and start starts a Mythos session on one. With none, or none with room, nothing is")
	fmt.Fprintln(out, "restricted.")
	return 0
}
