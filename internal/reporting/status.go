//go:build linux

// status.go — status: the schema-v1 --status --json payload and the human
// active-account status line.
//
// Implements status and _build_status_payload. The active
// account's usage runs through the same shared collector as list
// (_active_account_usage), so freshness/backoff/claim gating and the shared
// cache/usage.json behave identically. The JSON payload carries the decision-
// grade projection: stale beyond STALE_OK_S reports unavailable, not "ok" with
// old numbers.
package reporting

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"

	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/usage"
)

// Status displays the current account status. In JSON mode it
// returns the schema-v2 payload; in human mode it prints to stdout and returns
// nil.
func Status(s *store.Store, jsonOut bool) (any, error) {
	if err := backfillLockError(s); err != nil {
		return nil, err
	}
	s = s.OneRead()
	if jsonOut {
		payload := buildStatusPayload(s)
		if fable, _, ok := fableStatus(s); ok {
			if nums, _ := fableRoomWithoutLogin(s); nums != nil {
				fable["roomWithoutLogin"] = nums
			}
			payload["fable"] = fable
		}
		data, _ := s.ReadSequence()
		m := readMythosView(s, data)
		if m.object != nil {
			payload["mythos"] = m.object
			if active, ok := payload["active"].(map[string]any); ok {
				if num, ok := active["number"].(int); ok && m.logins[strconv.Itoa(num)] != nil {
					active["mythosLogin"] = m.logins[strconv.Itoa(num)]
				}
			}
		}
		if warning := StartRefusedWarning(s, data); warning != "" {
			payload["startRefusedWarning"] = warning
		}
		return payload, nil
	}
	renderStatus(os.Stdout, s)
	return nil, nil
}

// backfillLockError is the lock error of an org backfill that could not get the
// store lock. The roster reads below discard their error and would read such a
// roster as absent, so status and list report it first.
func backfillLockError(s *store.Store) error {
	if _, err := s.SequenceMigrated(); cerr.TypeName(err) == string(cerr.KindLock) {
		return err
	}
	return nil
}

// buildStatusPayload assembles the --status --json payload: no
// active login → active null; live but unmanaged → active {email, managed:false};
// managed → the full active object plus totalManagedAccounts.
func buildStatusPayload(s *store.Store) map[string]any {
	email, _, ok := s.GetCurrentAccount()
	if !ok {
		return map[string]any{"schemaVersion": jsonout.AccountsSchemaVersion, "active": nil}
	}
	data, _ := s.SequenceMigrated()
	if data == nil {
		return unmanagedStatus(email)
	}
	live := statusSlot(s, data)
	accountNum := live.Slot
	if accountNum == "" {
		return unmanagedStatus(email)
	}

	rec, _ := recordFor(data, accountNum)
	if live.ByLineage {
		email = recStr(rec, "email")
	}
	orgName := recStr(rec, "organizationName")
	recOrgUUID := recStr(rec, "organizationUuid")
	alias := recStr(rec, "alias")

	baseURL := store.BaseURLFrom(data, accountNum)
	entry := activeAccountUsage(s, live, email, recOrgUUID, baseURL)
	status, usageJSON := jsonout.UsageFields(entry.DecisionValue())

	n, _ := strconv.Atoi(accountNum)
	active := map[string]any{
		"number":           n,
		"email":            email,
		"organizationName": orgName,
		"organizationUuid": recOrgUUID,
		"isOrganization":   recOrgUUID != "",
		"managed":          true,
		"usageStatus":      status,
	}
	if usageJSON == nil {
		active["usage"] = nil
	} else {
		active["usage"] = usageJSON
	}
	if alias != "" {
		active["alias"] = alias
	}
	if plan := s.RecordPlan(accountNum, rec); plan != "" {
		active["plan"] = plan
	}
	if baseURL != "" {
		active["baseUrl"] = baseURL
	}
	if recordDisabled(data, accountNum) {
		active["disabled"] = true
	}
	atLimit, limiting := atLimitFor(entry.DecisionValue(), configuredModels(s), s.Clk.Now())
	for k, v := range jsonout.AtLimitFields(atLimit, limiting) {
		active[k] = v
	}
	if usageJSON != nil {
		for k, v := range jsonout.UsageFreshnessFields(entry.FetchedAt, entry.AgeS) {
			active[k] = v
		}
	}
	maps.Copy(active, otherReading(entry))
	if share, _ := OpusShareFor(s, data, accountNum, entry.DecisionValue(), settings.Load(s.BackupDir()), s.Clk.Now()); share != nil {
		active["opusShare"] = share.Fields()
	}
	return map[string]any{
		"schemaVersion":        jsonout.AccountsSchemaVersion,
		"active":               active,
		"totalManagedAccounts": len(data.Accounts),
	}
}

// statusSlot is the login in use on the account list shows it on. A login file
// without tokens names none, and a Fable session writes its own account into
// ~/.claude.json: that one is on the account a switch takes it for, if known.
func statusSlot(s *store.Store, data *store.SequenceData) store.LiveSlot {
	if live, err := s.Creds.ReadActive(); err == nil && oauth.TokensWiped(live) {
		if owner := s.ResolveOwnerSlot(data); owner.Slot != "" {
			return owner
		}
	}
	return s.ResolveLiveSlot(data)
}

// unmanagedStatus is the {email, managed:false} active object shared by the
// no-sequence and unmatched-slot cases.
func unmanagedStatus(email string) map[string]any {
	return map[string]any{
		"schemaVersion": jsonout.AccountsSchemaVersion,
		"active":        map[string]any{"email": email, "managed": false},
	}
}

// renderStatus prints the human status view to w, and the
// Fable store's line after it while an account has a Fable login, then the accounts with Fable room but no Fable login or,
// without them, those that need a Fable sign-in; last the warning
// while every start is refused (StartRefusedWarning).
func renderStatus(w io.Writer, s *store.Store) {
	renderActiveStatus(w, s)
	if _, line, ok := fableStatus(s); ok {
		fmt.Fprintln(w, line)
	}
	data, _ := s.ReadSequence()
	fable, mythos := readFableView(s, data), readMythosView(s, data)
	if hint := loginLine(s, data, loginsFrom(s, data, fable, mythos, nil), fable); hint != "" {
		fmt.Fprintln(w, hint)
	}
	if line := MythosLoginLine(mythos.object); line != "" {
		fmt.Fprintln(w, line)
	}
	if warning := StartRefusedWarning(s, data); warning != "" {
		fmt.Fprintln(w, printer.Yellowed(warning))
	}
}

func renderActiveStatus(w io.Writer, s *store.Store) {
	email, orgUUID, ok := s.GetCurrentAccount()
	shown := termsafe.Strip(email) // printed; email itself stays the lookup key
	if !ok {
		fmt.Fprintf(w, "%s %s\n", printer.Bolded("Status:"), printer.Dimmed("No active Claude account"))
		return
	}
	data, _ := s.SequenceMigrated()
	if data == nil {
		fmt.Fprintf(w, "%s %s %s\n", printer.Bolded("Status:"), shown, printer.Dimmed("(not managed)"))
		printEndpointOverride(w, s)
		return
	}
	live := statusSlot(s, data)
	accountNum := live.Slot
	if accountNum == "" {
		fmt.Fprintf(w, "%s %s %s\n", printer.Bolded("Status:"), shown, printer.Dimmed("(not managed)"))
		printEndpointOverride(w, s)
		return
	}

	rec, _ := recordFor(data, accountNum)
	if live.ByLineage {
		email, orgUUID = recStr(rec, "email"), recStr(rec, "organizationUuid")
		shown = termsafe.Strip(email)
	}
	tag := termsafe.Strip(displayTag(recStr(rec, "email"), recStr(rec, "organizationName")))
	total := len(data.Accounts)
	baseURL := store.BaseURLFrom(data, accountNum)
	entry := activeAccountUsage(s, live, email, orgUUID, baseURL)
	marker := DisabledMark(data, accountNum)
	if mk := atLimitMarker(entry.DecisionValue(), configuredModels(s), s.Clk.Now()); mk != "" {
		marker += " " + mk
	}
	share, _ := OpusShareFor(s, data, accountNum, entry.DecisionValue(), settings.Load(s.BackupDir()), s.Clk.Now())
	if share != nil && share.Over {
		marker += " " + printer.Yellowed("("+OverShareMarker+")")
	}
	fmt.Fprintf(w, "%s %s (%s %s)%s\n",
		printer.Bolded("Status:"), printer.Accent("Account-"+accountNum), shown, printer.Muted("["+tag+"]"), marker)
	if baseURL != "" {
		// The host only; status --json carries the full URL.
		fmt.Fprintf(w, "  %s\n", printer.Dimmed("Endpoint: "+termsafe.Strip(ccsettings.Host(baseURL))+" (Claude Code's settings.json)"))
	} else {
		printEndpointOverride(w, s)
	}
	fmt.Fprintf(w, "  %s\n", printer.Dimmed(fmt.Sprintf("Total managed accounts: %d", total)))
	login := loginsFrom(s, data, nil, mythosView{}, nil)[accountNum].Default
	for _, line := range usageEntryLines(entry, accountNum, login) {
		fmt.Fprintf(w, "  %s\n", line)
	}
	if share != nil {
		fmt.Fprintf(w, "  %s %s\n", printer.Dimmed("•"), printer.Muted(share.Line()))
	}
}

// printEndpointOverride says when tycswap's endpoint profile is still in
// Claude Code's settings.json under a login that is not the endpoint
// account's (a /login made while it was active): those two keys take
// precedence over that login. The dashboard's auth-overrides
// notice says the same.
func printEndpointOverride(w io.Writer, s *store.Store) {
	settings := paths.GetClaudeSettingsPath()
	if !ccsettings.RecordsFile(filepath.Join(s.BackupDir(), ccsettings.SidecarName), settings) {
		return
	}
	live := ccsettings.Live(settings)
	if live.BaseURL == "" || live.Token == "" {
		return
	}
	fmt.Fprintf(w, "  %s\n", printer.Yellowed("Claude Code's settings.json still sends its requests to "+
		termsafe.Strip(ccsettings.Host(live.BaseURL))+" (env.ANTHROPIC_BASE_URL, env.ANTHROPIC_AUTH_TOKEN), over this login; "+
		"a switch to any account puts back what it held."))
}

// activeAccountUsage builds a single-account info row for the active slot and
// runs it through the shared collector, so
// freshness/backoff/claim gating matches list exactly.
func activeAccountUsage(s *store.Store, live store.LiveSlot, email, orgUUID, baseURL string) usage.UsageEntry {
	accountNum := live.Slot
	val, err := s.Creds.ReadActive()
	n, _ := strconv.Atoi(accountNum)
	info := AccountInfo{
		Number:   n,
		Email:    email,
		OrgUUID:  orgUUID,
		IsActive: true,
		Creds:    val,
		BaseURL:  baseURL,
		live:     live,
	}
	if err == nil {
		info.liveCreds = val
	}
	entries := CollectUsageEntries(s, []AccountInfo{info}, nil)
	return entries[accountNum]
}
