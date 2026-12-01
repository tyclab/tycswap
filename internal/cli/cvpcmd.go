// tycswap cvp shows and checks each account's model catalog: its Cyber
// Verification Program grant and the models it is offered (DESIGN A136).
package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
)

// Seams: TestMain stubs the side round and the check after add, so no test
// asks a catalog or refreshes a login it did not set up.
var (
	cvpSideRound = cvpRound
	cvpAfterAdd  = checkAddedAccount
)

// cvpCheckWait is how long a check asked for waits for another one to end.
const cvpCheckWait = time.Minute

// cvpSkip is why account num is never checked, "" for one that is; a
// disabled account is checked too (DESIGN A138).
func cvpSkip(s *store.Store, data *store.SequenceData, num string) string {
	switch {
	case s.AccountKindFor(num) == "api_key":
		return "API-key account"
	case store.CVPKey(data, num) == "":
		return "no account identity"
	}
	return ""
}

// nextCVPCheck is the account whose check is most overdue (no result
// first, then the oldest), "" when none is due.
func nextCVPCheck(s *store.Store, now time.Time) string {
	data, err := s.ReadSequence()
	if err != nil || data == nil {
		return ""
	}
	best, bestAt := "", time.Time{}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if cvpSkip(s, data, num) != "" {
			continue
		}
		r, ok := s.CVPResult(data, num)
		if !cvp.Due(r, ok, now) {
			continue
		}
		at := r.CheckedAt
		if r.FailedAt != nil {
			at = *r.FailedAt
		}
		if !ok {
			at = time.Time{}
		}
		if best == "" || at.Before(bestAt) {
			best, bestAt = num, at
		}
	}
	return best
}

// cvpRound checks at most one due account (DESIGN A136). It runs in the
// engines' side rounds and skips while another process checks.
func cvpRound(sw *core.Switcher, dry bool) {
	if dry || nextCVPCheck(sw.Store, sw.Clk.Now()) == "" {
		return
	}
	release, ok := cvp.CheckLock(sw.BackupDir(), time.Millisecond)
	if !ok {
		return
	}
	defer release()
	if num := nextCVPCheck(sw.Store, sw.Clk.Now()); num != "" {
		reporting.CheckCVP(sw.Store, num)
	}
}

// checkAddedAccount checks an account `add` just stored and says what it
// found when out is not nil.
func checkAddedAccount(sw *core.Switcher, num string, out io.Writer) {
	data, err := sw.ReadSequence()
	if err != nil || num == "" || cvpSkip(sw.Store, data, num) != "" {
		return
	}
	release, ok := cvp.CheckLock(sw.BackupDir(), cvpCheckWait)
	if !ok {
		return
	}
	defer release()
	res := reporting.CheckCVP(sw.Store, num)
	if out != nil {
		fmt.Fprintf(out, "Model catalog of Account-%s: %s\n", num, termsafe.Strip(reporting.CVPSummary(res)))
	}
}

// humanOnly is out for human output, nil under --json.
func humanOnly(out io.Writer, asJSON bool) io.Writer {
	if asJSON {
		return nil
	}
	return out
}

// cvpRow is one account of `tycswap cvp`.
type cvpRow struct {
	Number, Email string
	Result        cvp.Result
	Checked       bool
	Skip          string
	Mythos        store.MythosAnswer
	Fable         store.FableAnswer
}

func cvpRows(sw *core.Switcher, data *store.SequenceData, only string) []cvpRow {
	var rows []cvpRow
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if only != "" && num != only {
			continue
		}
		_, email, _, err := sw.ResolveAccountFrom(data, num)
		if err != nil {
			continue
		}
		r, ok := sw.Store.CVPResult(data, num)
		rows = append(rows, cvpRow{Number: num, Email: email, Result: r, Checked: ok, Skip: cvpSkip(sw.Store, data, num),
			Mythos: sw.Store.MythosEntitlement(data, num), Fable: sw.Store.FableEntitlement(data, num)})
	}
	return rows
}

func (r cvpRow) text() string {
	if !r.Checked {
		if r.Skip != "" {
			return "CVP: not checked (" + r.Skip + ")"
		}
		return "CVP: not checked yet"
	}
	head := "CVP: unknown (" + r.Result.Reason + ")"
	switch r.Result.Status {
	case cvp.Granted:
		head = "CVP: " + r.Result.Tier
	case cvp.None:
		head = "CVP: none"
	}
	head += ", checked " + r.Result.CheckedAt.UTC().Format("2006-01-02 15:04 UTC")
	if offered := reporting.OfferedFamilies(r.Result); offered != nil {
		head += ", offers " + strings.Join(offered, " ")
	}
	if r.Result.FailedAt != nil {
		head += "; last check failed: " + r.Result.Failure
	}
	return head
}

// mythosText and fableText say whether the account runs Mythos and Fable and
// what decided (DESIGN A138): its catalog, a force, the plan (Fable without a
// known catalog), or nothing known.
func (r cvpRow) mythosText() string {
	switch {
	case r.Mythos.By == store.MythosByForced:
		return "Mythos: yes, forced"
	case r.Mythos.Allowed:
		return "Mythos: yes, offered"
	case !r.Mythos.Known:
		return "Mythos: unknown"
	}
	return "Mythos: no"
}

func (r cvpRow) fableText() string {
	yes := map[bool]string{true: "yes", false: "no"}[r.Fable.Capable]
	switch r.Fable.By {
	case store.FableByForced:
		return "Fable: yes, forced"
	case store.FableByCatalog:
		return "Fable: " + map[bool]string{true: "yes, offered", false: "no"}[r.Fable.Capable]
	case store.FableByPlan:
		return "Fable: " + yes + ", plan " + r.Fable.Plan
	case store.FableAPIKey:
		return "Fable: no, API key"
	}
	return "Fable: unknown"
}

func (r cvpRow) json() map[string]any {
	n, _ := strconv.Atoi(r.Number)
	row := map[string]any{"number": n, "email": r.Email, "mythos": r.Mythos.Allowed, "fable": r.Fable.Capable, "fableBy": r.Fable.By}
	if r.Mythos.By != "" {
		row["mythosBy"] = r.Mythos.By
	}
	switch {
	case r.Checked:
		row["cvp"] = reporting.CVPFields(r.Result)
		if offered := reporting.OfferedFamilies(r.Result); offered != nil {
			row["offered"] = offered
		}
	case r.Skip != "":
		row["cvp"] = map[string]any{"status": cvp.Unknown, "reason": r.Skip}
	default:
		row["cvp"] = map[string]any{"status": cvp.Unknown, "reason": "not checked yet"}
	}
	return row
}

func writeCVPRows(out io.Writer, rows []cvpRow, asJSON bool) {
	if asJSON {
		accounts := make([]any, 0, len(rows))
		for _, r := range rows {
			accounts = append(accounts, r.json())
		}
		writeJSONIndent(out, map[string]any{"schemaVersion": jsonout.SchemaVersion, "accounts": accounts})
		return
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Number, termsafe.Strip(r.Email), termsafe.Strip(r.text()), r.mythosText(), termsafe.Strip(r.fableText()))
	}
	_ = w.Flush()
}

// cvpCommand is `tycswap cvp [--json]` and `tycswap cvp --check [ID]
// [--json]`: 0 done, 1 a store or account error or another check still
// running, 2 a usage error.
func cvpCommand(prog string, argv []string, s ioStreams) int {
	check, asJSON := false, false
	var ids []string
	for _, tok := range argv {
		switch {
		case tok == "-h" || tok == "--help":
			return renderCVPHelp(prog, s.out)
		case tok == "--check":
			check = true
		case tok == "--json":
			asJSON = true
		case strings.HasPrefix(tok, "-"):
			return subError(prog+" cvp", s.err, "unrecognized option: "+tok)
		default:
			ids = append(ids, tok)
		}
	}
	switch {
	case len(ids) > 1:
		return subError(prog+" cvp", s.err, "unexpected argument: "+ids[1])
	case len(ids) == 1 && !check:
		return subError(prog+" cvp", s.err, "an account goes with --check")
	}
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		return renderDomainError(err, asJSON, s.out, s.err)
	}
	if code, blocked := guardRoot(s.err); blocked {
		return code
	}
	data, err := sw.ReadSequence()
	if err != nil {
		return renderDomainError(err, asJSON, s.out, s.err)
	}
	only := ""
	if len(ids) == 1 {
		if only, _, _, err = sw.ResolveAccountFrom(data, ids[0]); err != nil {
			return renderDomainError(err, asJSON, s.out, s.err)
		}
	}
	if check {
		release, ok := cvp.CheckLock(sw.BackupDir(), cvpCheckWait)
		if !ok {
			fmt.Fprintln(s.err, "tycswap cvp: another check is running; try again in a moment")
			return 1
		}
		for _, n := range data.Sequence {
			if num := strconv.Itoa(n); (only == "" || num == only) && cvpSkip(sw.Store, data, num) == "" {
				reporting.CheckCVP(sw.Store, num)
			}
		}
		release()
	}
	writeCVPRows(s.out, cvpRows(sw, data, only), asJSON)
	return 0
}

func renderCVPHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, "usage: %s cvp [--json] | --check [ID] [--json]\n", prog)
	fmt.Fprintln(out, "\nShows each account's Cyber Verification Program grant and the model families it is")
	fmt.Fprintln(out, "offered, from the model catalog Claude Code reads for its start screen. Auto-switch rounds")
	fmt.Fprintln(out, "check each account once a day; --check checks now, every account or the one named.")
	fmt.Fprintln(out, "An account runs Mythos and Fable when its catalog offers them, or when forced with tycswap")
	fmt.Fprintln(out, "models ID --force mythos|fable; without a known catalog the plan decides Fable.")
	return 0
}
