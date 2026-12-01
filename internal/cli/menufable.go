package cli

import (
	"fmt"

	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/termsafe"
)

// menuFableStore reports whether this platform can hold a Fable store and
// Mythos logins: on macOS their entries say why they do not apply (DESIGN
// A100, A139).
var menuFableStore = func() bool { return platform.Detect() != platform.MacOS }

// menuFableRows reads the accounts for the Fable sign-in's account question;
// tests replace it.
var menuFableRows = func(s ioStreams) ([]fableRow, error) {
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		return nil, err
	}
	return fableRows(sw)
}

// menuNoFableAccount points at the force entry, which shows the account's
// whole forced set: a one-family force would drop the other family's.
const menuNoFableAccount = "No account runs Fable yet. If one does, force it: Manage an account… → Force a model the provider does not offer…"

func fableSignInArgs(num string) []string {
	return []string{"add", "--login", "--lineage", "fable", "--slot", num}
}

// menuFableSignIn asks for the account to sign in for Fable: those that run
// Fable and hold no Fable login first, then those that hold one, each in
// roster order; with two or more that fable --login asks, all of them first.
func menuFableSignIn(s ioStreams) {
	rows, err := menuFableRows(s)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return
	}
	var fresh, again []fableRow
	missing := 0
	for _, r := range rows {
		if r.Missing {
			missing++
		}
		switch {
		case !r.Answer.Capable:
		case r.Login:
			again = append(again, r)
		default:
			fresh = append(fresh, r)
		}
	}
	accounts := append(fresh, again...)
	if len(accounts) == 0 {
		fmt.Fprintln(s.err, menuNoFableAccount)
		return
	}
	var labels []string
	if missing > 1 {
		labels = append(labels, fmt.Sprintf("All %d accounts without a Fable login, one after another", missing))
	}
	walk := len(labels)
	for _, r := range accounts {
		label := termsafe.Strip("#" + r.Number + "  " + r.Email)
		if r.Login {
			label += " · sign in again"
		}
		labels = append(labels, label)
	}
	i, ok := menuChoose(s, "Sign in for Fable as which account?", labels)
	switch {
	case !ok:
	case i < walk:
		// The walk asks before each browser sign-in (menuConfirms).
		menuRun(s, "fable", "--login")
	default:
		r := accounts[i-walk]
		menuDo(s, "Sign in Account-"+r.Number+" for Fable?", []string{"Account-" + r.Number + ": " + termsafe.Strip(r.Email), "The browser opens for the sign-in."},
			fableSignInArgs(r.Number)...)
	}
}
