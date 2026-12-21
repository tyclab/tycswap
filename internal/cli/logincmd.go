//go:build linux

// logincmd.go — `tycswap login [ID] [--lineage default|fable|mythos] [--list
// [--json]]`: every login of every account that needs a browser sign-in,
// signed in one after another, or listed. Each sign-in is
// `add --login`'s own, for the account and lineage it names.
package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
)

const (
	loginWalkPrompt = "Enter to open the browser, s to skip, q to stop: "
	loginWalkRetry  = "Enter to try again, s to skip, q to stop: "
)

type loginArguments struct {
	id, lineage      string
	list, json, help bool
}

func parseLoginArguments(argv []string) (loginArguments, error) {
	var parsed loginArguments
	setLineage := func(v string) error {
		switch v {
		case reporting.LineageDefault, reporting.LineageFable, reporting.LineageMythos:
			parsed.lineage = v
			return nil
		}
		return fmt.Errorf("unknown lineage: %s (default, fable or mythos)", v)
	}
	for i := 0; i < len(argv); i++ {
		switch tok := argv[i]; {
		case tok == "--lineage":
			if i+1 == len(argv) || strings.HasPrefix(argv[i+1], "-") {
				return parsed, fmt.Errorf("argument --lineage: expected one argument")
			}
			i++
			if err := setLineage(argv[i]); err != nil {
				return parsed, err
			}
		case strings.HasPrefix(tok, "--lineage="):
			if err := setLineage(strings.TrimPrefix(tok, "--lineage=")); err != nil {
				return parsed, err
			}
		case tok == "--list":
			parsed.list = true
		case tok == "--json":
			parsed.json = true
		case tok == "-h" || tok == "--help":
			parsed.help = true
		case strings.HasPrefix(tok, "-"):
			return parsed, fmt.Errorf("unrecognized option: %s", tok)
		case parsed.id != "":
			return parsed, fmt.Errorf("unrecognized arguments: %s", tok)
		default:
			parsed.id = tok
		}
	}
	if parsed.json && !parsed.list && !parsed.help {
		return parsed, fmt.Errorf("--json goes with --list")
	}
	return parsed, nil
}

// loginCommand handles `tycswap login ...`; argv excludes "login". terminal:
// stdin and stdout are terminals, which a sign-in needs.
func loginCommand(prog string, argv []string, s ioStreams, terminal bool) int {
	parsed, err := parseLoginArguments(argv)
	if err != nil {
		return subError(prog+" login", s.err, err.Error())
	}
	if parsed.help {
		return renderLoginHelp(prog, s.out)
	}
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		return renderDomainError(err, parsed.json, s.out, s.err)
	}
	if code, blocked := guardRoot(s.err); blocked {
		return code
	}
	setSigintJSON(parsed.json)
	if parsed.list {
		return loginList(sw, parsed, s)
	}
	return loginWalk(prog, sw, parsed, s, terminal)
}

// loginAccount is one roster account and its three logins.
type loginAccount struct {
	num, email string
	logins     reporting.AccountLogins
	disabled   bool
}

// loginPair is one login the walk signs in.
type loginPair struct {
	num, email string
	login      reporting.LoginState
}

func (p loginPair) name() string {
	return reporting.LineageName(p.login.Lineage) + " of " + termsafe.Strip(p.email) + " (Account-" + p.num + ")"
}

// loginAccounts is the roster's accounts in order, with their logins, and the
// roster; with an id only that account, an unknown one refused.
func loginAccounts(sw *core.Switcher, id string) ([]loginAccount, *store.SequenceData, error) {
	// No roster is an empty list, as cvp reads it.
	data, err := sw.SequenceForUpdate()
	if err != nil {
		return nil, nil, err
	}
	if id != "" {
		if id, _, _, err = sw.ResolveAccountFrom(data, id); err != nil {
			return nil, nil, err
		}
	}
	logins := reporting.ReadLogins(sw.Store, data)
	var out []loginAccount
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		_, email, _, err := sw.ResolveAccountFrom(data, num)
		if err != nil || id != "" && num != id {
			continue
		}
		out = append(out, loginAccount{num: num, email: email, logins: logins[num], disabled: store.DisabledFrom(data, num)})
	}
	return out, data, nil
}

// loginPairs is what the walk signs in, in roster then lineage order: the
// logins whose sign-in is needed or offered, of lineage when one is named;
// with an account and a lineage that login whatever its state. refused is
// each of them refusal refuses, as refusedLine says it; it is not signed in.
func loginPairs(accounts []loginAccount, parsed loginArguments, refusal func(loginPair) error) (pairs []loginPair, refused []string) {
	for _, a := range accounts {
		for _, l := range a.logins.Each() {
			forced := parsed.id != "" && parsed.lineage == l.Lineage
			if !(l.Needed || l.Offered || forced) || parsed.lineage != "" && parsed.lineage != l.Lineage {
				continue
			}
			p := loginPair{num: a.num, email: a.email, login: l}
			if err := refusal(p); err != nil {
				refused = append(refused, refusedLine(p, err))
				continue
			}
			pairs = append(pairs, p)
		}
	}
	return pairs, refused
}

// refusedLine is a refused sign-in as stderr names it.
func refusedLine(p loginPair, err error) string {
	return "Error: " + p.name() + " cannot be signed in: " + err.Error()
}

// signInRefusal is lifecycle.DecideSignIn's refusal of p's sign-in, on the
// roster as it is when asked.
func signInRefusal(sw *core.Switcher) func(loginPair) error {
	return func(p loginPair) error {
		data, err := sw.SequenceForUpdate()
		if err != nil {
			return err
		}
		return lifecycle.DecideSignIn(sw.Store, data, p.login.Lineage, p.num, false)
	}
}

func loginList(sw *core.Switcher, parsed loginArguments, s ioStreams) int {
	accounts, _, err := loginAccounts(sw, parsed.id)
	if err != nil {
		return renderDomainError(err, parsed.json, s.out, s.err)
	}
	needed, offered := 0, 0
	for _, a := range accounts {
		needed += len(a.logins.Needed())
		for _, l := range a.logins.Each() {
			if l.Offered {
				offered++
			}
		}
	}
	if parsed.json {
		rows := make([]map[string]any, 0, len(accounts))
		for _, a := range accounts {
			n, _ := strconv.Atoi(a.num)
			row := map[string]any{"number": n, "email": a.email, "logins": a.logins}
			if a.disabled {
				row["disabled"] = true
			}
			rows = append(rows, row)
		}
		writeJSONIndent(s.out, map[string]any{"schemaVersion": jsonout.SchemaVersion, "accounts": rows, "needed": needed})
		return 0
	}
	w := tabwriter.NewWriter(s.out, 0, 0, 2, ' ', 0)
	for _, a := range accounts {
		cells := []string{a.num, emailCell(a.email, a.disabled)}
		for _, l := range a.logins.Each() {
			cell := lineageWord(l.Lineage) + ": " + l.Status
			if l.Ending() {
				cell += ", sign-in ends " + l.EndClock()
			}
			switch {
			case l.Needed:
				cell += " (needed)"
			case l.Offered:
				cell += " (offered)"
			}
			cells = append(cells, cell)
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	_ = w.Flush()
	fmt.Fprintln(s.out, loginNeededLine(accounts, needed))
	if offered > 0 {
		fmt.Fprintln(s.out, plural(offered, "Mythos sign-in")+" offered, none on this box yet: tycswap login")
	}
	return 0
}

// emailCell is an account's email in a list, marked while it is disabled.
func emailCell(email string, disabled bool) string {
	cell := termsafe.Strip(email)
	if disabled {
		cell += " (disabled)"
	}
	return cell
}

func lineageWord(lineage string) string {
	switch lineage {
	case reporting.LineageFable:
		return "Fable"
	case reporting.LineageMythos:
		return "Mythos"
	}
	return "default"
}

// loginNeededLine is the count of sign-ins needed and the command for them.
func loginNeededLine(accounts []loginAccount, needed int) string {
	if needed == 0 {
		return "No login needs a sign-in."
	}
	var nums []string
	for _, a := range accounts {
		if len(a.logins.Needed()) > 0 {
			nums = append(nums, a.num)
		}
	}
	return plural(needed, "sign-in") + " needed: " + reporting.LoginRemedy(nums)
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// loginWalk signs in, one after another, each login loginPairs names: it
// says first what is needed and, on stderr, what the sign-in decision
// refuses, then asks before each browser sign-in, offers a failed one again
// unless the decision now refuses it, and sums up what is signed in, still
// missing or refused. A Ctrl-C ends the process after the running sign-in's
// own cleanup (sigint.go).
func loginWalk(prog string, sw *core.Switcher, parsed loginArguments, s ioStreams, terminal bool) int {
	accounts, data, err := loginAccounts(sw, parsed.id)
	if err != nil {
		return renderDomainError(err, false, s.out, s.err)
	}
	refusal := signInRefusal(sw)
	pairs, refused := loginPairs(accounts, parsed, refusal)
	if len(pairs) == 0 && len(refused) == 0 {
		allowed := reporting.Lineages
		if parsed.id != "" && len(accounts) == 1 {
			allowed = signInLineages(sw, data, accounts[0].num)
		}
		fmt.Fprintln(s.out, loginNothingNeeded(parsed, allowed))
		return 0
	}
	for _, r := range refused {
		errorTo(s.err, r)
	}
	if len(pairs) == 0 {
		return 1
	}
	fmt.Fprintln(s.out, plural(len(pairs), "sign-in")+" needed:")
	for _, p := range pairs {
		fmt.Fprintf(s.out, "  Account-%s (%s): %s\n", p.num, termsafe.Strip(p.email), loginReason(p.login))
	}
	if !terminal {
		err := cerr.Validation("%s login needs a terminal on stdin and stdout: it asks before each browser sign-in", prog)
		return renderDomainError(err, false, s.out, s.err)
	}
	again := "Run " + loginContinue(pairs) + " again for the rest."
	setSigintNote("Sign-ins stopped. " + again)
	var signedIn, skipped, failed []string
	var missing []loginPair
	// leave records a pair not signed in: failed with the reason of its last
	// attempt, else skipped.
	leave := func(p loginPair, reason string) {
		if reason != "" {
			failed = append(failed, p.name()+": "+reason)
		} else {
			skipped = append(skipped, p.name())
		}
		missing = append(missing, p)
	}
	stopped := false
	for i, p := range pairs {
		if stopped {
			leave(p, "")
			continue
		}
		fmt.Fprintln(s.out)
		fmt.Fprintf(s.out, "Sign-in %d of %d: %s.\n", i+1, len(pairs), p.name())
		reason, prompt := "", loginWalkPrompt
		for done := false; !done; {
			switch askLoginWalk(s, prompt) {
			case "q":
				stopped, done = true, true
				leave(p, reason)
			case "s":
				done = true
				leave(p, reason)
			default:
				errs := &signInErrors{Writer: s.err}
				if code := loginSignIn(prog, p, ioStreams{in: s.in, out: s.out, err: errs}); code == 0 {
					signedIn, done = append(signedIn, p.name()), true
				} else if err := refusal(p); err != nil {
					// The decision refuses it since the listing: Enter cannot change that.
					refused, done = append(refused, refusedLine(p, err)), true
					errorTo(s.err, refusedLine(p, err))
				} else {
					// The step is offered again: retry, skip or stop.
					reason, prompt = errs.reason(code), loginWalkRetry
				}
			}
		}
	}
	fmt.Fprintln(s.out)
	if len(signedIn) > 0 {
		fmt.Fprintln(s.out, "Signed in: "+strings.Join(signedIn, ", ")+".")
	}
	if len(skipped) > 0 {
		fmt.Fprintln(s.out, "Skipped: "+strings.Join(skipped, ", ")+".")
	}
	for _, f := range failed {
		fmt.Fprintln(s.out, "Failed: "+f)
	}
	for _, r := range refused {
		errorTo(s.err, r)
	}
	switch {
	case len(missing) > 0:
		fmt.Fprintln(s.out, "Still missing: "+plural(len(missing), "sign-in")+". Run "+loginContinue(missing)+" again for the rest.")
	case len(refused) == 0:
		fmt.Fprintln(s.out, "Every login asked for is signed in.")
	}
	if len(failed) > 0 || len(refused) > 0 {
		return 1
	}
	return 0
}

// loginReason is why a login is asked: "no Fable login", "Mythos login: sign
// in again", or for a login signed in anyway its state.
func loginReason(l reporting.LoginState) string {
	if label := l.Label(); label != "" {
		return label
	}
	return reporting.LineageName(l.Lineage) + ": " + l.Status
}

// loginContinue is the command that goes on with pairs: `tycswap login N`
// when they are one account's, else `tycswap login`.
func loginContinue(pairs []loginPair) string {
	nums := make([]string, len(pairs))
	for i, p := range pairs {
		nums[i] = p.num
	}
	return reporting.LoginRemedy(nums)
}

// loginNothingNeeded says that no login needs a sign-in and how to sign one
// in anyway, for the lineages allowed.
func loginNothingNeeded(parsed loginArguments, allowed []string) string {
	subject := "No login"
	if parsed.lineage != "" {
		subject = "No " + reporting.LineageName(parsed.lineage)
	}
	if parsed.id != "" {
		subject += " of Account-" + parsed.id
	}
	id, lineage := parsed.id, parsed.lineage
	if id == "" {
		id = "ID"
	}
	if lineage == "" {
		lineage = strings.Join(allowed, "|")
	}
	if lineage == "" {
		return subject + " needs a sign-in."
	}
	return subject + " needs a sign-in. To sign one in anyway: tycswap login " + id + " --lineage " + lineage
}

// signInLineages are the lineages whose sign-in lifecycle.DecideSignIn allows
// account num.
func signInLineages(sw *core.Switcher, data *store.SequenceData, num string) []string {
	var out []string
	for _, lineage := range reporting.Lineages {
		if lifecycle.DecideSignIn(sw.Store, data, lineage, num, false) == nil {
			out = append(out, lineage)
		}
	}
	return out
}

// loginSignIn is one login's sign-in: `add --login --lineage <lineage>` for
// the account, its address handed to claude's login, a default login renewed
// in place (addArgs.renew).
var loginSignIn = func(prog string, p loginPair, s ioStreams) int {
	argv := []string{"--login", "--lineage", p.login.Lineage}
	if p.login.Lineage != reporting.LineageDefault {
		argv = append(argv, "--slot", p.num)
	}
	a := splitAddArgs(append(argv, "--", "--email", p.email))
	if p.login.Lineage == reporting.LineageDefault {
		a.renew = p.num
	}
	return addLoginCommand(prog, a, s)
}

// askLoginWalk asks until the answer is Enter (""), s or q; the end of input
// is q.
func askLoginWalk(s ioStreams, prompt string) string {
	for {
		fmt.Fprint(s.out, prompt)
		line, ok := readAnswerLine(s.in)
		if !ok {
			fmt.Fprintln(s.out)
			return "q"
		}
		switch answer := strings.ToLower(strings.TrimSpace(line)); answer {
		case "", "s", "q":
			return answer
		}
	}
}

func renderLoginHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, "usage: %s login [ID] [--lineage default|fable|mythos] [--list [--json]]\n", prog)
	fmt.Fprintln(out, "\nSigns in, one after another, every login that needs a browser sign-in: a default login")
	fmt.Fprintln(out, "whose refresh token is dead, a Fable login of an account that runs Fable, a Mythos login of an")
	fmt.Fprintln(out, "account that runs Mythos, and each login whose sign-in ends within 7 days: using a login does")
	fmt.Fprintln(out, "not extend its sign-in. It says first what is needed, then asks before each sign-in:")
	fmt.Fprintln(out, "Enter, s to skip, q to stop. It needs a terminal.")
	fmt.Fprintln(out, "\nWith ID only that account's logins; with --lineage only that login, and with ID and")
	fmt.Fprintln(out, "--lineage that login even when it is healthy. --list shows each account's three logins and")
	fmt.Fprintln(out, "how many need a sign-in; --json gives the same as data.")
	return 0
}
