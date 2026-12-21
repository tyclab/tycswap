//go:build linux

// agy.go — the `tycswap agy` pre-dispatched namespace: the Antigravity CLI (agy) provider's command surface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/agy/procdetect"
	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/agy/transfer"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/usage"
)

const agyProg = "tycswap agy"

var newAgySwitcher = func(s ioStreams) *agyswitcher.Switcher {
	return agyswitcher.New(agyswitcher.Options{Stdout: s.out, Stdin: s.in})
}

var agyLookPath = api.LookPath

var runAgyLogin = func(binary string, args []string, s ioStreams) (int, error) {
	cmd := launch.CLICommand(context.Background(), binary, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, s.out, s.err
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if code := exitErr.ExitCode(); code > 0 {
			return code, nil
		}
		return 1, nil
	}
	if err != nil {
		return 1, err
	}
	return 0, nil
}

// agy's verbs share Codex's grammar.
var agyVerbs = map[string]codexVerb{
	"list":    {usage: "list [-h] [--json] [--skip-api] [--token-status]", bools: []string{"--json", "--skip-api", "--token-status"}},
	"status":  {usage: "status [-h] [--json]", bools: []string{"--json"}},
	"switch":  {usage: "switch [-h] [--strategy {best}] [NUM|EMAIL|ALIAS]", values: []string{"--strategy"}, optional: 1},
	"add":     {usage: "add [-h] [--alias NAME]", values: []string{"--alias"}},
	"login":   {usage: "login [-h] [--no-browser] [--alias NAME]", bools: []string{"--no-browser"}, values: []string{"--alias"}},
	"remove":  {usage: "remove [-h] [-y] NUM|EMAIL|ALIAS", bools: []string{"--yes"}, required: []string{"NUM|EMAIL|ALIAS"}},
	"alias":   {usage: "alias [-h] [--unset] NUM|EMAIL [name]", bools: []string{"--unset"}, required: []string{"NUM|EMAIL"}, optional: 1},
	"disable": {usage: "disable [-h] NUM|EMAIL|ALIAS", required: []string{"NUM|EMAIL|ALIAS"}},
	"enable":  {usage: "enable [-h] NUM|EMAIL|ALIAS", required: []string{"NUM|EMAIL|ALIAS"}},
	"swap":    {usage: "swap [-h] A B", required: []string{"A", "B"}},
	"move":    {usage: "move [-h] NUM|EMAIL|ALIAS SLOT", required: []string{"NUM|EMAIL|ALIAS", "SLOT"}},
	"export":  {usage: "export [-h] [--account NUM|EMAIL] PATH", values: []string{"--account"}, required: []string{"PATH"}},
	"import":  {usage: "import [-h] [--force] PATH", bools: []string{"--force"}, required: []string{"PATH"}},
	"purge":   {usage: "purge [-h] [-y]", bools: []string{"--yes"}},
}

var agyVerbOrder = []string{"list", "status", "switch", "add", "login", "remove", "alias",
	"disable", "enable", "swap", "move", "export", "import", "purge"}

type agyArgs struct {
	verb   string
	pos    []string
	bools  map[string]bool
	values map[string]string
	debug  bool
}

func agyCommand(_ string, argv []string, s ioStreams) int {
	var debug bool
	i := 0
	for ; i < len(argv); i++ {
		tok := argv[i]
		switch {
		case tok == "--debug":
			debug = true
			continue
		case tok == "-h" || tok == "--help":
			renderAgyHelp(s.out)
			return 0
		case strings.HasPrefix(tok, "-"):
			return subError(agyProg, s.err, "unrecognized arguments: "+tok)
		}
		break
	}
	if i >= len(argv) {
		return subError(agyProg, s.err, "the following arguments are required: verb")
	}
	a, code, done := parseAgyVerb(argv[i], argv[i+1:], s)
	if done {
		return code
	}
	a.debug = a.debug || debug

	if a.debug {
		log := logging.New(paths.GetBackupRoot(), true)
		api.Log, procdetect.Log = log, log
	}
	if c, blocked := guardRoot(s.err); blocked {
		return c
	}
	jsonMode := a.bools["--json"]
	setSigintJSON(jsonMode)
	setSigintNote("Operation cancelled")
	return runAgyVerb(a, jsonMode, s)
}

func parseAgyVerb(verb string, argv []string, s ioStreams) (agyArgs, int, bool) {
	spec, ok := agyVerbs[verb]
	if !ok {
		quoted := make([]string, len(agyVerbOrder))
		for i, v := range agyVerbOrder {
			quoted[i] = "'" + v + "'"
		}
		return agyArgs{}, subError(agyProg, s.err, fmt.Sprintf(
			"argument verb: invalid choice: '%s' (choose from %s)", verb, strings.Join(quoted, ", "))), true
	}
	prog := agyProg + " " + verb
	a := agyArgs{verb: verb, bools: map[string]bool{}, values: map[string]string{}}
	isBool := func(f string) bool { return contains(spec.bools, f) }
	isValue := func(f string) bool { return contains(spec.values, f) }

	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		name, inline, hasInline := tok, "", false
		if strings.HasPrefix(tok, "--") {
			if eq := strings.IndexByte(tok, '='); eq > 0 {
				name, inline, hasInline = tok[:eq], tok[eq+1:], true
			}
		}
		if name == "-y" {
			name = "--yes"
		}
		switch {
		case tok == "-h" || tok == "--help":
			fmt.Fprintf(s.out, "usage: %s %s\n", agyProg, spec.usage)
			return a, 0, true
		case tok == "--debug":
			a.debug = true
		case isBool(name) && !hasInline:
			a.bools[name] = true
		case isValue(name):
			v := inline
			if !hasInline {
				if i+1 >= len(argv) {
					return a, subError(prog, s.err, "argument "+name+": expected one argument"), true
				}
				i++
				v = argv[i]
			}
			a.values[name] = v
		case strings.HasPrefix(tok, "-") && tok != "-":
			return a, subError(prog, s.err, "unrecognized arguments: "+tok), true
		default:
			a.pos = append(a.pos, tok)
		}
	}

	if len(a.pos) < len(spec.required) {
		return a, subError(prog, s.err, "the following arguments are required: "+
			strings.Join(spec.required[len(a.pos):], ", ")), true
	}
	if max := len(spec.required) + spec.optional; len(a.pos) > max {
		return a, subError(prog, s.err, "unrecognized arguments: "+strings.Join(a.pos[max:], " ")), true
	}
	if st, ok := a.values["--strategy"]; ok && st != "best" {
		return a, subError(prog, s.err, fmt.Sprintf(
			"argument --strategy: invalid choice: '%s' (choose from 'best')", st)), true
	}
	return a, 0, false
}

func runAgyVerb(a agyArgs, jsonMode bool, s ioStreams) int {
	fail := func(err error) int { return renderDomainError(err, jsonMode, s.out, s.err) }
	sw := newAgySwitcher(s)
	ctx := context.Background()

	switch a.verb {
	case "list":
		return agyList(ctx, sw, a.bools["--skip-api"], a.bools["--token-status"], jsonMode, s)
	case "status":
		st := sw.Status(ctx)
		if jsonMode {
			writeJSONIndent(s.out, st.JSON())
		} else {
			st.Render(s.out)
		}
		return 0
	case "switch":
		var res agyswitcher.SwitchResult
		var err error
		switch {
		case a.values["--strategy"] == "best":
			res, err = sw.SwitchBest(ctx)
		case len(a.pos) == 0:
			res, err = sw.Rotate(ctx)
		default:
			res, err = sw.SwitchTo(ctx, a.pos[0])
		}
		if err != nil {
			return fail(err)
		}
		if res.AlreadyActive {
			fmt.Fprintf(s.out, "Agy account %s is already active: %s\n", res.Number, termsafe.Strip(res.Email))
			return 0
		}
		fmt.Fprintf(s.out, "Switched to Agy account %s: %s\n", res.Number, termsafe.Strip(res.Email))
		if len(res.RunningPIDs) > 0 {
			warningTo(s.out, fmt.Sprintf("agy is running (pid %s) — it keeps its old account and will overwrite antigravity-oauth-token on its next token refresh until restarted.",
				joinPIDs(res.RunningPIDs)))
		}
		return 0
	case "add":
		slot, err := sw.Add(ctx, a.values["--alias"])
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(s.out, "Added Agy account %s: %s\n", slot.Number, termsafe.Strip(slot.DisplayLabel()))
		return 0
	case "login":
		return agyLogin(ctx, sw, a.bools["--no-browser"], a.values["--alias"], s)
	case "remove":
		number, _, _, err := sw.ResolveAccount(a.pos[0])
		if err != nil {
			return fail(err)
		}
		removed, err := sw.Remove(a.pos[0], a.bools["--yes"])
		if err != nil {
			return fail(err)
		}
		if removed {
			fmt.Fprintf(s.out, "Removed Agy account %s\n", number)
		}
		return 0
	case "alias":
		if a.bools["--unset"] || len(a.pos) < 2 || a.pos[1] == "" {
			number, err := sw.UnsetAlias(a.pos[0])
			if err != nil {
				return fail(err)
			}
			fmt.Fprintf(s.out, "Cleared alias for Agy account %s\n", number)
			return 0
		}
		number, alias, err := sw.Alias(a.pos[0], a.pos[1])
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(s.out, "Agy account %s is now '%s'\n", number, alias)
		return 0
	case "disable", "enable":
		number, err := sw.SetAccountDisabled(a.pos[0], a.verb == "disable")
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(s.out, "Agy account %s %sd\n", number, a.verb)
		return 0
	case "swap":
		first, second, err := sw.Swap(a.pos[0], a.pos[1])
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(s.out, "Swapped Agy slots %s and %s\n", first, second)
		return 0
	case "move":
		from, to, swapped, err := sw.Move(a.pos[0], a.pos[1])
		if err != nil {
			return fail(err)
		}
		switch {
		case from == to:
			fmt.Fprintf(s.out, "Agy account is already in slot %s\n", to)
		case swapped:
			fmt.Fprintf(s.out, "Moved Agy account %s to slot %s (swapped with its occupant)\n", from, to)
		default:
			fmt.Fprintf(s.out, "Moved Agy account %s to slot %s\n", from, to)
		}
		return 0
	case "export":
		path := a.pos[0]
		count, err := transfer.Export(sw.Store(), path, a.values["--account"], s.out)
		if err != nil {
			return fail(err)
		}
		if path != "-" {
			fmt.Fprintf(s.out, "Exported %d Agy account(s) to %s\n", count, path)
		}
		return 0
	case "import":
		count, err := transfer.Import(sw.Store(), a.pos[0], a.bools["--force"], s.in)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(s.out, "Imported %d Agy account(s)\n", count)
		return 0
	case "purge":
		if _, err := transfer.Purge(sw.Store(), a.bools["--yes"], s.in, s.out); err != nil {
			return fail(err)
		}
		return 0
	}
	return 0
}

func agyList(ctx context.Context, sw *agyswitcher.Switcher, skipAPI, tokenStatus, jsonMode bool, s ioStreams) int {
	var fetch map[string]bool
	if skipAPI {
		fetch = map[string]bool{}
	}
	snap := sw.AccountsSnapshot(ctx, fetch)

	if jsonMode {
		rows := make([]map[string]any, 0, len(snap.Accounts))
		for _, a := range snap.Accounts {
			rows = append(rows, agyRowJSON(a))
		}
		var active any
		if snap.ActiveNumber != "" {
			active = snap.ActiveNumber
		}
		payload := map[string]any{
			"schemaVersion": jsonout.SchemaVersion,
			"provider":      reporting.ProviderAgy,
			"activeNumber":  active,
			"accounts":      rows,
		}
		if tokenStatus {
			statuses := make([]map[string]any, 0, len(snap.Accounts))
			for _, a := range snap.Accounts {
				st, err := sw.TokenStatus(a.Number)
				if err != nil {
					return renderDomainError(err, true, s.out, s.err)
				}
				statuses = append(statuses, st)
			}
			payload["tokenStatus"] = statuses
		}
		writeJSONIndent(s.out, payload)
		return 0
	}

	if len(snap.Accounts) == 0 {
		fmt.Fprintln(s.out, "No Agy accounts. Run 'tycswap agy add' or 'tycswap agy login'.")
		return 0
	}
	now := time.Now().UTC()
	if snap.TakenAt > 0 {
		now = time.Unix(int64(snap.TakenAt), 0).UTC()
	}
	for _, a := range snap.Accounts {
		marker := " "
		if a.IsActive {
			marker = "*"
		}
		alias := ""
		if a.Alias != "" {
			alias = " (" + termsafe.Strip(a.Alias) + ")"
		}
		state := ""
		if a.Disabled {
			state = " [disabled]"
		}
		summary := agyUsageText(a.Usage, now)
		suffix := ""
		if summary != "" {
			suffix = "  " + summary
		}
		fmt.Fprintf(s.out, "%s %s. %s [%s]%s%s%s\n", marker, a.Number, termsafe.Strip(a.Email), termsafe.Strip(a.DisplayTag()), alias, state, suffix)

		if tokenStatus {
			st, err := sw.TokenStatus(a.Number)
			if err != nil {
				return renderDomainError(err, false, s.out, s.err)
			}
			fmt.Fprintln(s.out, printer.Dimmed(agyTokenLine(st)))
		}
	}
	return 0
}

// agyTokenLine shows a stored login's token; agy refreshes it itself, so there is no refresh state.
func agyTokenLine(st map[string]any) string {
	state, _ := st["state"].(string)
	if state != "oauth" {
		return "      token: " + state
	}
	rt := ""
	if b, _ := st["hasRefreshToken"].(bool); !b {
		rt = ", NO refresh token"
	}
	var in *float64
	if f, ok := codexFloat(st["expiresInSeconds"]); ok {
		in = &f
	}
	return fmt.Sprintf("      token: expires in %s%s", codexRelative(in), rt)
}

func agyRowJSON(a reporting.AccountSnapshot) map[string]any {
	var usageVal, plan, sentinel any
	if a.Plan != "" {
		plan = a.Plan
	}
	if a.Usage.LastGood != nil {
		usageVal = jsonout.UsageToJSON(a.Usage.LastGood)
	}
	if s := agyswitcher.UsageState(a.Usage); s != "" {
		sentinel = s
	}
	var fetchedAt, age any
	if a.Usage.FetchedAt != nil {
		fetchedAt = *a.Usage.FetchedAt
	}
	if a.Usage.AgeS != nil {
		age = *a.Usage.AgeS
	}
	return map[string]any{
		"number":     a.Number,
		"email":      a.Email,
		"workspace":  a.OrgName,
		"alias":      a.Alias,
		"active":     a.IsActive,
		"disabled":   a.Disabled,
		"kind":       a.Kind,
		"usage":      usageVal,
		"sentinel":   sentinel,
		"fetchedAt":  fetchedAt,
		"ageSeconds": age,
		"plan":       plan,
	}
}

func agyUsageText(e usage.UsageEntry, now time.Time) string {
	summary := agyUsageSummary(e.LastGood, now)
	state, age := agyswitcher.UsageState(e), agyswitcher.UsageAge(e)
	switch {
	case state != "" && summary != "" && age != "":
		return state + " · last seen " + summary + " · " + age
	case state != "":
		return state
	case summary != "" && age != "":
		return summary + " · " + age
	}
	return summary
}

func agyUsageSummary(u map[string]any, now time.Time) string {
	formatWin := func(label string, window map[string]any) (string, bool) {
		pct, ok := codexFloat(window["pct"])
		if !ok {
			return "", false
		}
		part := fmt.Sprintf("%s %.0f%%", label, pct)
		if ra, _ := window["resets_at"].(string); ra != "" {
			if cd, _, ok := oauth.FormatReset(ra, now); ok {
				part += " (resets in " + cd + ")"
			}
		}
		return part, true
	}
	var parts []string
	for _, w := range []struct{ key, label string }{{"five_hour", "5h"}, {"seven_day", "7d"}} {
		window, _ := u[w.key].(map[string]any)
		if part, ok := formatWin(w.label, window); ok {
			parts = append(parts, part)
		}
	}
	if scoped, ok := u["scoped"].([]any); ok {
		for _, raw := range scoped {
			window, _ := raw.(map[string]any)
			name, _ := window["name"].(string)
			if name == "" {
				name = "model"
			}
			if part, ok := formatWin(termsafe.Strip(name), window); ok {
				parts = append(parts, part)
			}
		}
	}
	return strings.Join(parts, "  ")
}

func agyLogin(ctx context.Context, sw *agyswitcher.Switcher, noBrowser bool, alias string, s ioStreams) int {
	if alias != "" {
		if _, err := agyswitcher.NormalizeAlias(alias); err != nil {
			return renderDomainError(err, false, s.out, s.err)
		}
	}
	binary, err := agyLookPath("agy")
	if err != nil || binary == "" {
		errorTo(s.err, "The 'agy' CLI is not on PATH. Install it, or run 'tycswap agy add' after logging in another way.")
		return 1
	}
	if abs, aerr := filepath.Abs(binary); aerr == nil {
		binary = abs
	}
	args := []string{"login"}
	if noBrowser {
		args = append(args, "--no-browser")
	}
	if err := sw.CaptureLive(); err != nil {
		errorTo(s.err, "Could not save the current Agy login before 'agy login' replaces it: "+err.Error())
		return 1
	}
	code, err := runAgyLogin(binary, args, s)
	if err != nil || code != 0 {
		errorTo(s.err, "agy login did not complete.")
		if code == 0 {
			code = 1
		}
		return code
	}
	slot, err := sw.Add(ctx, alias)
	if err != nil {
		return renderDomainError(err, false, s.out, s.err)
	}
	fmt.Fprintf(s.out, "Added Agy account %s: %s\n", slot.Number, termsafe.Strip(slot.DisplayLabel()))
	return 0
}

func renderAgyHelp(out io.Writer) {
	fmt.Fprintln(out, "usage: tycswap agy [-h] [--debug] {"+strings.Join(agyVerbOrder, ",")+"} ...")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Multi-account switcher for the Antigravity CLI (agy)")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "options:")
	fmt.Fprintln(out, "  -h, --help            show this help message and exit")
	fmt.Fprintln(out, "  --debug               Enable debug logging")
	fmt.Fprint(out, agyEpilog)
}

const agyEpilog = `
Commands:
  list [--json] [--skip-api] [--token-status]
                          list managed Agy accounts and their usage
  status [--json]         show the account the agy CLI is currently using
  switch                  rotate to the next account
  switch <num|email|alias>
                          activate a specific account
  switch --strategy best  jump to the account with the most quota left
  add [--alias NAME]      store the account you are currently logged in as
  login [--no-browser] [--alias NAME]
                          run 'agy login', then store the result
  remove <num|email> [-y] forget an account and delete its credentials
  alias <num|email> NAME  set a short alias  (--unset to clear)
  disable|enable <target> hold an account out of / return it to auto-rotation
  swap <a> <b>            exchange two accounts' slot numbers
  move <target> <slot>    assign an account to a slot (swaps if taken)
  export <path>           export accounts (with tokens) to a file; '-' = stdout
  import <path>           import accounts from a file; '-' = stdin
  purge                   remove all tycswap Agy data (your login is untouched)

Examples:
  tycswap agy list                      5h / weekly / Claude/GPT usage per account
  tycswap agy list --skip-api           cached only, no network
  tycswap agy list --token-status       token expiry (never prints the token)
  tycswap agy list --json               machine-readable
  tycswap agy switch                    rotate to the next account
  tycswap agy switch work               by alias
  tycswap agy switch --strategy best    most quota left
  tycswap agy status --json             machine-readable status
  tycswap agy disable 2                 keep it out of ` + "`tycswap auto`" + ` rotation
  tycswap agy swap 1 2                  exchange slot numbers
  tycswap agy export ~/agy.json         back up accounts (contains live tokens)

Auto-switching:
  Agy rides along in ` + "`tycswap auto`" + `, which rotates all configured providers. Tune
  it with ` + "`tycswap config set autoswitch.agyThreshold 85`" + ` (0 = inherit
  autoswitch.sevenDayThreshold) or turn it off with ` + "`autoswitch.agyEnabled false`" + `.

Notes:
  Bare ` + "`tycswap list` / `tycswap switch`" + ` still mean Claude — nothing you already
  type changes.

  Quota is read by running ` + "`agy usage --json`" + ` in a private (0700) temporary
  HOME with AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true (roughly 2-3 s per uncached
  call; verified on Linux/WSL, not yet verified on Windows). agy may
  refresh that copy; tycswap never writes it to the live login, only to the
  account's stored login when it expires later. Rotation decisions use
  Gemini's 5h and weekly windows; Claude/GPT is still displayed.

  Switching updates ~/.gemini/antigravity-cli/antigravity-oauth-token (and the
  OS keyring entry when agy uses one; bypassed on WSL, SSH, containers, missing
  D-Bus socket, AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true, or a recent unavailable
  marker; desktop Linux keyring reads and writes require secret-tool: without
  it reads fall back to the file and a switch stops). An agy session that
  is ALREADY RUNNING keeps its old account and will overwrite
  antigravity-oauth-token (including id_token_email) back on its next token
  refresh until you restart it; tycswap warns you and names the running PIDs.
`
