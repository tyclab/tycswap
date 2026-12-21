//go:build linux

// tycswap cvp shows and checks each account's model catalog: its Cyber
// Verification Program grant and the models it is offered.
package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/printer"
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

// How long `cvp --check` and add's check wait for another check to end.
const cvpCheckWait = time.Minute

var cvpAddWait = 5 * time.Second

// cvpSkip is why account num is never checked, "" for one that is; a
// disabled account is checked too.
func cvpSkip(s *store.Store, data *store.SequenceData, num string) string {
	switch {
	case s.AccountKindFor(num) == "api_key":
		return "API-key account"
	case store.CVPKey(data, num) == "":
		return "no account identity"
	}
	return ""
}

// dueCVPChecks are the accounts whose check is due, most overdue first: no
// result first, in roster order, then the oldest answer or failed check.
func dueCVPChecks(s *store.Store, now time.Time) []string {
	data, err := s.ReadSequence()
	if err != nil || data == nil {
		return nil
	}
	type due struct {
		num string
		at  time.Time
	}
	var list []due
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
		list = append(list, due{num, at})
	}
	slices.SortStableFunc(list, func(a, b due) int { return a.at.Compare(b.at) })
	nums := make([]string, 0, len(list))
	for _, d := range list {
		nums = append(nums, d.num)
	}
	return nums
}

// cvpRound checks every due account, one after the other. It
// runs in the engines' side rounds, skips while another process checks, and
// stops at the first check the network gave no answer, so an offline box
// sends one request a round.
func cvpRound(ctx context.Context, sw *core.Switcher) {
	if len(dueCVPChecks(sw.Store, sw.Clk.Now())) == 0 {
		return
	}
	release, ok := cvp.CheckLock(sw.BackupDir(), time.Millisecond)
	if !ok {
		return
	}
	defer release()
	for _, num := range dueCVPChecks(sw.Store, sw.Clk.Now()) {
		if ctx.Err() != nil {
			return
		}
		if _, noAnswer := reporting.CheckCVP(ctx, sw.Store, num); noAnswer {
			return
		}
	}
}

// checkAddedAccount checks an account `add` just stored and says what it
// found, or that another check held it off, when out is not nil.
func checkAddedAccount(sw *core.Switcher, num string, out io.Writer) {
	data, err := sw.ReadSequence()
	if err != nil || data == nil || num == "" || cvpSkip(sw.Store, data, num) != "" {
		return
	}
	release, ok := cvp.CheckLock(sw.BackupDir(), cvpAddWait)
	if !ok {
		if out != nil {
			fmt.Fprintf(out, "Model catalog of Account-%s: not checked, another check is running; tycswap cvp --check %s checks it\n", num, num)
		}
		return
	}
	defer release()
	res, _ := reporting.CheckCVP(context.Background(), sw.Store, num)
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
	Disabled      bool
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
			Mythos: sw.Store.MythosEntitlement(data, num), Fable: sw.Store.FableEntitlement(data, num), Disabled: store.DisabledFrom(data, num)})
	}
	return rows
}

func (r cvpRow) text(now time.Time) string {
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
	head += ", checked " + cvpWhen(r.Result.CheckedAt, now)
	if offered := reporting.OfferedFamilies(r.Result); len(offered) > 0 {
		head += ", offers " + strings.Join(offered, " ")
	}
	if r.Result.FailedAt != nil {
		head += "; last check failed " + cvpWhen(*r.Result.FailedAt, now) + ": " + r.Result.Failure
	}
	return head
}

// cvpWhen is a check's time (UTC) and its age.
func cvpWhen(t, now time.Time) string {
	return t.UTC().Format("2006-01-02 15:04 UTC") + " (" + printer.FormatAgeAt(t, now) + ")"
}

// mythosText and fableText say whether the account runs Mythos and Fable and
// what decided: its catalog, a force, the plan (Fable without a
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
	if r.Disabled {
		row["disabled"] = true
	}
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

func writeCVPRows(out io.Writer, rows []cvpRow, asJSON bool, now time.Time) {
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
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Number, emailCell(r.Email, r.Disabled), termsafe.Strip(r.text(now)), r.mythosText(), termsafe.Strip(r.fableText()))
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
	// No roster is an empty list, as mythos --list reads it.
	data, err := sw.SequenceForUpdate()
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
				reporting.CheckCVP(context.Background(), sw.Store, num)
			}
		}
		release()
	}
	writeCVPRows(s.out, cvpRows(sw, data, only), asJSON, sw.Clk.Now())
	return 0
}

func renderCVPHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, "usage: %s cvp [--json] | --check [ID] [--json]\n", prog)
	fmt.Fprintln(out, "\nShows each account's Cyber Verification Program grant and the model families it is")
	fmt.Fprintln(out, "offered, from the model catalog Claude Code reads for its start screen. Auto-switch rounds")
	fmt.Fprintln(out, "check each account once a day; --check checks now, every account or the one named.")
	fmt.Fprintln(out, "An account runs Mythos and Fable when its catalog offers them, or when forced with tycswap")
	fmt.Fprintln(out, "models ID --force mythos|fable|mythos,fable (the set named is the set forced); without a")
	fmt.Fprintln(out, "known catalog the plan decides Fable.")
	return 0
}
