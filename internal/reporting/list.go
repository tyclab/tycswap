// list.go — list_accounts: the schema-v1 --list --json payload and the human
// account list, including the duplicate/lockstep warnings and the running-
// instances block (spec 02§10.1, 02§11).
//
// Implements spec 02§11 (list_accounts) and 02§10.1 (_build_list_payload). In
// JSON mode ListAccounts returns the payload (the CLI does the single
// json.MarshalIndent); in human mode it prints and returns nil. The empty-list
// payload is returned without prompting; only the human no-accounts path runs
// the first-run setup seam.
package reporting

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/usage"
)

// ListAccounts lists every managed account (spec 02§11). In JSON mode it returns
// the schema-v1 payload (printing nothing); in human mode it renders to stdout
// and returns nil. fetch restricts which accounts may be fetched this pass;
// nil — the CLI default — leaves every stale account eligible.
func ListAccounts(s *store.Store, showTokenStatus, jsonOut bool, fetch map[string]bool) (any, error) {
	if _, err := os.Stat(s.SequenceFile); errors.Is(err, fs.ErrNotExist) {
		// JSON mode must never prompt — emit an empty list instead of the
		// interactive first-run setup.
		if jsonOut {
			return map[string]any{
				"schemaVersion":       jsonout.SchemaVersion,
				"activeAccountNumber": nil,
				"accounts":            []any{},
			}, nil
		}
		fmt.Fprintln(os.Stdout, printer.Dimmed("No accounts are managed yet."))
		if FirstRunSetup != nil {
			_ = FirstRunSetup(s)
		}
		return nil, nil
	}

	if err := backfillLockError(s); err != nil {
		return nil, err
	}
	s = passStore(s.OneRead(), fetch)
	infos := BuildAccountsInfo(s)
	entries := CollectUsageEntries(s, infos, fetch)

	if jsonOut {
		return buildListPayload(s, infos, entries, showTokenStatus), nil
	}

	renderAccounts(os.Stdout, s, infos, entries, showTokenStatus)
	return nil, nil
}

// buildListPayload assembles the --list --json payload (spec 02§10.1). Each row
// carries the decision-grade usage value (last-good only while ≤ STALE_OK_S or
// trust-extended); older reads report unavailable even though the human list
// still shows the numbers with an age note. Additive top-level fields are
// present only when non-empty. With showTokenStatus every row also carries
// "tokenStatus": the line the human --token-status list prints ("" when there
// is none, e.g. no stored credentials).
func buildListPayload(s *store.Store, infos []AccountInfo, entries map[string]usage.UsageEntry, showTokenStatus bool) map[string]any {
	data, _ := s.ReadSequence()
	models := configuredModels(s)
	fable := readFableView(s, data)
	mythos := readMythosView(s, data)
	logins := loginsFrom(s, data, fable, mythos)
	set := settings.Load(s.BackupDir())
	var activeNum any
	accounts := make([]any, 0, len(infos))
	for _, info := range infos {
		num := strconv.Itoa(info.Number)
		if info.IsActive {
			activeNum = info.Number
		}
		entry := entries[num]
		atLimit, limiting := atLimitFor(entry.DecisionValue(), models, s.Clk.Now())
		runsMythos := s.MythosEntitlement(data, num)
		check, offered := cvpFieldsFor(s, data, num)
		runsFable, _ := s.FableFromCatalog(data, num)
		row := jsonout.AccountRow(
			info.Number, info.Email, info.OrgName, info.OrgUUID, info.IsActive,
			entry.DecisionValue(),
			jsonout.RowOpts{
				UsageFetchedAt:  entry.FetchedAt,
				UsageAgeS:       entry.AgeS,
				Alias:           info.Alias,
				Disabled:        recordDisabled(data, num),
				StartLogin:      store.StartLoginFrom(data, num),
				Mythos:          runsMythos.Allowed,
				MythosBy:        runsMythos.By,
				CVP:             check,
				Offered:         offered,
				FableCapable:    runsFable.Capable,
				FableBy:         runsFable.By,
				AtLimit:         atLimit,
				LimitingWindows: limiting,
				BaseURL:         info.BaseURL,
				Plan:            info.Plan,
				SkipReason:      entry.SkipReason,
				SkipAt:          entry.SkipAt,
			},
		)
		if showTokenStatus {
			ts, _ := oauth.BuildTokenStatus(info.Creds, s.Clk.Now())
			row["tokenStatus"] = ts
		}
		if login := fable.login(num); login != nil {
			row["fableLogin"] = *login
		}
		if login := mythos.logins[num]; login != nil {
			row["mythosLogin"] = login
		}
		if l, ok := logins[num]; ok {
			row["logins"] = l
		}
		if share, _ := OpusShareFor(s, data, num, entry.DecisionValue(), set, s.Clk.Now()); share != nil {
			row["opusShare"] = share.Fields()
		}
		accounts = append(accounts, row)
	}
	payload := map[string]any{
		"schemaVersion":       jsonout.SchemaVersion,
		"activeAccountNumber": activeNum,
		"accounts":            accounts,
	}
	if mythos.object != nil {
		payload["mythos"] = mythos.object
	}
	if fable != nil {
		payload["fableAccountNumber"] = fable.accountNumber()
		if nums, _ := fableRoomWithoutLogin(s); nums != nil {
			payload["fableRoomWithoutLogin"] = nums
		}
		if nums := accountNumbers(FableSignInNeeded(s)); nums != nil {
			payload["fableWithoutLogin"] = nums
		}
	}
	if dup := duplicateAccountWarnings(s, infos); len(dup) > 0 {
		payload["duplicateAccountWarnings"] = dup
	}
	if lockstep := lockstepUsageWarnings(infos, entries); len(lockstep) > 0 {
		payload["lockstepUsageWarnings"] = lockstep
	}
	if warning := OwnStartLoginWarning(s, data); warning != "" {
		payload["ownStartLoginWarning"] = warning
	}
	if unclaimed, _ := s.Creds.ListUnclaimed(); len(unclaimed) > 0 {
		keys := make([]string, 0, len(unclaimed))
		for k := range unclaimed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		payload["unclaimedCredentials"] = keys
	}
	return payload
}

// renderAccounts prints the human account list to w (spec 02§11). Rows carry the
// alias-first label, the org tag, and active/disabled markers; usage lines are
// indented 5 spaces; the Fable and Mythos lines and the warning while no start
// login has a login of its own (DESIGN A126), then duplicate/lockstep warnings
// follow (unclaimed credentials are deliberately not shown); then the
// running-instances block.
func renderAccounts(w io.Writer, s *store.Store, infos []AccountInfo, entries map[string]usage.UsageEntry, showTokenStatus bool) {
	data, _ := s.ReadSequence()
	models := configuredModels(s)
	fable := readFableView(s, data)
	mythos := readMythosView(s, data)
	logins := loginsFrom(s, data, fable, mythos)
	set := settings.Load(s.BackupDir())
	fmt.Fprintln(w, printer.Bolded("Accounts:"))
	for i, info := range infos {
		num := strconv.Itoa(info.Number)
		// Display fields come from exports, APIs and other tools' files:
		// never print a terminal control sequence they carry.
		tag := termsafe.Strip(displayTag(info.Email, info.OrgName))
		if plan := termsafe.Strip(info.Plan); plan != "" {
			tag += " · " + plan
		}
		label := termsafe.Strip(info.Email)
		if info.Alias != "" {
			label = printer.Accent(termsafe.Strip(info.Alias)) + " (" + label + ")"
		}
		markers := ""
		if info.BaseURL != "" {
			// The host only: the full URL is in --json (DESIGN A46).
			markers += " " + printer.Muted("→ "+termsafe.Strip(ccsettings.Host(info.BaseURL)))
		}
		if info.IsActive {
			markers += " " + printer.BoldAccent("(active)")
		}
		if store.StartLoginFrom(data, num) {
			markers += " " + printer.Muted("(start login)")
		}
		if runsFable, _ := s.FableFromCatalog(data, num); runsFable.Capable {
			markers += " " + printer.Muted("(Fable)")
		}
		if s.MythosFor(data, num) {
			markers += " " + printer.Muted("(Mythos)")
		}
		if label := CVPLabel(s.CVPResult(data, num)); label != "" {
			markers += " " + printer.Muted("("+termsafe.Strip(label)+")")
		}
		if recordDisabled(data, num) {
			markers += " " + printer.Muted("(disabled)")
		}
		if mk := atLimitMarker(entries[num].DecisionValue(), models, s.Clk.Now()); mk != "" {
			markers += " " + mk
		}
		share, _ := OpusShareFor(s, data, num, entries[num].DecisionValue(), set, s.Clk.Now())
		if share != nil && share.Over {
			markers += " " + printer.Yellowed("("+OverShareMarker+")")
		}
		for _, l := range loginTags(logins[num]) {
			markers += " " + loginTag(l)
		}
		fmt.Fprintf(w, "  %s: %s %s%s\n", num, label, printer.Muted("["+tag+"]"), markers)
		for _, line := range usageEntryLines(entries[num], num, logins[num].Default) {
			fmt.Fprintf(w, "     %s\n", line)
		}
		if share != nil {
			fmt.Fprintf(w, "     %s %s\n", printer.Dimmed("•"), printer.Muted(share.Line()))
		}
		if showTokenStatus {
			if ts, ok := oauth.BuildTokenStatus(info.Creds, s.Clk.Now()); ok && ts != "" {
				fmt.Fprintf(w, "     %s %s\n", printer.Dimmed("•"), printer.Muted(ts))
			}
		}
		if i < len(infos)-1 {
			fmt.Fprintln(w)
		}
	}

	if hint := loginLine(s, data, logins, fable); hint != "" {
		fmt.Fprintln(w, hint)
	}
	if line := MythosLoginLine(mythos.object); line != "" {
		fmt.Fprintln(w, line)
	}
	if warning := OwnStartLoginWarning(s, data); warning != "" {
		fmt.Fprintln(w, printer.Yellowed(warning))
	}
	dup := duplicateAccountWarnings(s, infos)
	lockstep := lockstepUsageWarnings(infos, entries)
	if len(dup) > 0 || len(lockstep) > 0 {
		fmt.Fprintln(w)
		for _, msg := range dup {
			fmt.Fprintln(w, printer.Yellowed(termsafe.Strip(msg)))
		}
		for _, msg := range lockstep {
			fmt.Fprintln(w, printer.Yellowed(termsafe.Strip(msg)))
		}
	}

	renderRunningInstances(w)
}

// renderRunningInstances prints the "Running instances:" block grouped by
// (entrypoint label, cwd) in first-seen order (spec 02§11). procdetect never
// raises, so the Python try/except-and-log around this block is unnecessary.
func renderRunningInstances(w io.Writer) {
	sessions, ides := procdetect.GetRunningInstances(procdetect.GetClaudeDir())
	if len(sessions) == 0 && len(ides) == 0 {
		return
	}
	type group struct {
		label    string
		cwd      string
		sessions int
		ide      int
	}
	var order []*group
	index := map[string]*group{}
	get := func(label, cwd string) *group {
		key := label + "\x00" + cwd
		g, ok := index[key]
		if !ok {
			g = &group{label: label, cwd: cwd}
			index[key] = g
			order = append(order, g)
		}
		return g
	}
	for _, sess := range sessions {
		get(termsafe.Strip(printer.EntrypointLabel(sess.Entrypoint)), termsafe.Strip(printer.AbbreviatePath(sess.CWD))).sessions++
	}
	for _, ide := range ides {
		name := termsafe.Strip(printer.IDEShortName(ide.IDEName))
		for _, folder := range ide.WorkspaceFolders {
			get(name, termsafe.Strip(printer.AbbreviatePath(folder))).ide++
		}
	}

	// An IDE lock without workspace folders contributes no group; with only
	// such locks there is nothing to list, so no heading either.
	if len(order) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, printer.Bolded("Running instances:"))
	for _, g := range order {
		var parts []string
		if g.sessions > 0 {
			plural := ""
			if g.sessions > 1 {
				plural = "s"
			}
			parts = append(parts, fmt.Sprintf("%d session%s", g.sessions, plural))
		}
		if g.ide > 0 {
			parts = append(parts, "IDE")
		}
		fmt.Fprintf(w, "  %s %s   %s  %s\n",
			printer.Dimmed("●"), printer.Muted(g.label), printer.Muted(g.cwd),
			printer.Dimmed("("+strings.Join(parts, ", ")+")"))
	}
}

// displayTag returns an account's org tag for display: the org name, or
// "personal" (spec 02§11 _get_display_tag); Claude.ai's "<email>'s
// Organization" placeholder is personal (DESIGN A79).
func displayTag(email, orgName string) string {
	if name := ccfile.DisplayOrgName(email, orgName); name != "" {
		return name
	}
	return "personal"
}
