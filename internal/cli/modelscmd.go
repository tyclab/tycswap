//go:build linux

package cli

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/store"
)

// modelsArguments are `tycswap models`' forms: --list [--json], ID SET,
// ID --derived and ID --force FAMILIES.
type modelsArguments struct {
	list, json, derived, help bool
	id                        string
	set                       []string
	hasSet                    bool
	force                     []string
	hasForce                  bool
}

// parseForce reads --force's value: mythos, fable, both comma-separated, or
// none.
func parseForce(value string) ([]string, error) {
	if value == "none" {
		return []string{}, nil
	}
	var families []string
	for _, f := range strings.Split(value, ",") {
		switch f = strings.TrimSpace(f); f {
		case lifecycle.ForceMythos, lifecycle.ForceFable:
			if !slices.Contains(families, f) {
				families = append(families, f)
			}
		default:
			return nil, fmt.Errorf("--force takes mythos, fable, mythos,fable or none, not %q", value)
		}
	}
	return families, nil
}

func parseModelsArguments(argv []string) (modelsArguments, error) {
	var parsed modelsArguments
	var positional []string
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		if value, ok := strings.CutPrefix(tok, "--force="); ok || tok == "--force" {
			if !ok {
				if i+1 == len(argv) || strings.HasPrefix(argv[i+1], "-") {
					return parsed, fmt.Errorf("--force takes mythos, fable, mythos,fable or none")
				}
				i++
				value = argv[i]
			}
			force, err := parseForce(value)
			if err != nil {
				return parsed, err
			}
			parsed.force, parsed.hasForce = force, true
			continue
		}
		switch tok {
		case "--list":
			parsed.list = true
		case "--json":
			parsed.json = true
		case "--derived":
			parsed.derived = true
		case "-h", "--help":
			parsed.help = true
		default:
			if strings.HasPrefix(tok, "-") {
				return parsed, fmt.Errorf("unrecognized option: %s", tok)
			}
			positional = append(positional, tok)
		}
	}
	if parsed.help {
		return parsed, nil
	}
	if len(positional) > 2 {
		return parsed, fmt.Errorf("unrecognized arguments: %s", strings.Join(positional[2:], " "))
	}
	if len(positional) > 0 {
		parsed.id = positional[0]
	}
	if len(positional) == 2 {
		set, err := store.ParseModels(positional[1])
		if err != nil {
			return parsed, err
		}
		parsed.set, parsed.hasSet = set, true
	}
	switch {
	case parsed.list && parsed.id != "":
		return parsed, fmt.Errorf("--list takes no account")
	case parsed.derived && parsed.id == "":
		return parsed, fmt.Errorf("--derived goes with an account")
	case !parsed.list && parsed.id == "":
		return parsed, fmt.Errorf("expected --list, ID SET, ID --derived or ID --force FAMILIES")
	case parsed.hasSet && parsed.derived:
		return parsed, fmt.Errorf("a model set and --derived exclude each other")
	case parsed.hasForce && (parsed.hasSet || parsed.derived || parsed.list):
		return parsed, fmt.Errorf("--force goes with an account alone")
	case parsed.id != "" && !parsed.hasSet && !parsed.derived && !parsed.hasForce:
		return parsed, fmt.Errorf("%s needs a model set (mythos, fable, opus) or --derived", parsed.id)
	case parsed.json && !parsed.list && !parsed.hasForce:
		return parsed, fmt.Errorf("--json goes with --list or --force")
	}
	return parsed, nil
}

// modelsCommand handles `tycswap models ...`; argv excludes "models".
func modelsCommand(prog string, argv []string, s ioStreams) int {
	parsed, err := parseModelsArguments(argv)
	if err != nil {
		return subError(prog+" models", s.err, err.Error())
	}
	if parsed.help {
		return renderModelsHelp(prog, s.out)
	}
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		return renderDomainError(err, parsed.json, s.out, s.err)
	}
	if code, blocked := guardRoot(s.err); blocked {
		return code
	}
	setSigintJSON(parsed.json)
	switch {
	case parsed.hasForce:
		result, err := sw.SetForce(parsed.id, parsed.force)
		if err != nil {
			return renderDomainError(err, parsed.json, s.out, s.err)
		}
		renderForce(result, parsed.json, s.out)
		return 0
	case parsed.derived:
		err = lifecycle.ClearModels(sw.Store, parsed.id)
	case parsed.hasSet:
		err = lifecycle.SetModels(sw.Store, parsed.id, parsed.set)
	default:
		return listModels(sw, parsed.json, s)
	}
	if err != nil {
		return renderDomainError(err, false, s.out, s.err)
	}
	return 0
}

// renderForce says what `models ID --force` did: one line per family the
// account is forced to serve now and per force removed, then what a removal
// did to the Fable store and to a selected Mythos login.
func renderForce(r lifecycle.ForceResult, jsonOut bool, out io.Writer) {
	if jsonOut {
		n, _ := strconv.Atoi(r.Number)
		doc := map[string]any{"schemaVersion": jsonout.SchemaVersion, "number": n, "forced": nonNil(r.Forced), "removed": nonNil(r.Removed)}
		if r.FableStore != "" {
			doc["fableStore"] = r.FableStore
		}
		if r.MythosSelection != "" {
			doc["mythosSelection"] = r.MythosSelection
		}
		writeJSONIndent(out, doc)
		return
	}
	account := "Account-" + r.Number
	if len(r.Forced) == 0 && len(r.Removed) == 0 {
		fmt.Fprintln(out, account+" is forced to serve nothing.")
	}
	for _, family := range store.ForceFamilies {
		switch {
		case slices.Contains(r.Forced, family):
			fmt.Fprintf(out, "%s is forced to serve %s.\n", account, familyTitle(family))
		case slices.Contains(r.Removed, family):
			fmt.Fprintf(out, "%s is no longer forced to serve %s.\n", account, familyTitle(family))
		}
	}
	switch r.FableStore {
	case lifecycle.FableStoreEmptied:
		fmt.Fprintf(out, "The Fable store ran on %s, which no longer runs Fable: its Fable login was taken out and the store is parked.\n", account)
	case lifecycle.FableStoreParked:
		fmt.Fprintf(out, "The Fable store runs on %s, which no longer runs Fable: the store is parked, and its running sessions keep that login.\n", account)
	}
	switch r.MythosSelection {
	case lifecycle.MythosSelectionDropped:
		fmt.Fprintf(out, "%s's Mythos login is no longer selected: the account does not run Mythos.\n", account)
	case lifecycle.MythosSelectionUnverifiable:
		fmt.Fprintf(out, "%s's Mythos login stays selected but cannot be verified until its model catalog is known: tycswap cvp --check %s\n", account, r.Number)
	}
}

func familyTitle(family string) string {
	if family == lifecycle.ForceFable {
		return "Fable"
	}
	return "Mythos"
}

func nonNil(families []string) []string {
	if families == nil {
		return []string{}
	}
	return families
}

type modelsRow struct {
	number, email     string
	set, forced       []string
	explicit, applies bool
	disabled          bool
}

// forcedFamilies is the families a force makes num serve where it changes
// the answer.
func forcedFamilies(s *store.Store, data *store.SequenceData, num string) []string {
	var out []string
	if s.FableEntitlement(data, num).By == store.FableByForced {
		out = append(out, lifecycle.ForceFable)
	}
	if s.MythosEntitlement(data, num).By == store.MythosByForced {
		out = append(out, lifecycle.ForceMythos)
	}
	return out
}

func listModels(sw *core.Switcher, jsonOut bool, s ioStreams) int {
	// No roster is an empty list, as cvp reads it.
	data, err := sw.SequenceForUpdate()
	if err != nil {
		return renderDomainError(err, jsonOut, s.out, s.err)
	}
	var rows []modelsRow
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		_, email, _, err := sw.ResolveAccountFrom(data, num)
		if err != nil {
			continue
		}
		set, explicit := store.ModelsFrom(data, num)
		rows = append(rows, modelsRow{number: num, email: email, set: set, explicit: explicit, applies: explicit, forced: forcedFamilies(sw.Store, data, num), disabled: store.DisabledFrom(data, num)})
	}
	if jsonOut {
		writeJSONIndent(s.out, modelsListJSON(rows))
		return 0
	}
	w := tabwriter.NewWriter(s.out, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		source, note := "default", ""
		if r.explicit {
			source = "explicit"
		}
		if !r.applies {
			note = "(no explicit allocation)"
		}
		if len(r.forced) > 0 {
			note = strings.TrimSpace(note + " forced: " + strings.Join(r.forced, ", "))
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.number, emailCell(r.email, r.disabled), strings.Join(r.set, ", "), source, note)
	}
	_ = w.Flush()
	return 0
}

func modelsListJSON(rows []modelsRow) map[string]any {
	accounts := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		n, _ := strconv.Atoi(r.number)
		source := "default"
		if r.explicit {
			source = "explicit"
		}
		row := map[string]any{"number": n, "email": r.email, "models": r.set, "source": source, "applies": r.applies}
		if r.disabled {
			row["disabled"] = true
		}
		if len(r.forced) > 0 {
			row["forced"] = r.forced
		}
		accounts = append(accounts, row)
	}
	return map[string]any{"schemaVersion": jsonout.SchemaVersion, "accounts": accounts}
}

func renderModelsHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, "usage: %s models --list [--json] | ID SET | ID --derived | ID --force mythos|fable|mythos,fable|none [--json]\n", prog)
	fmt.Fprintln(out, "Choose the preferred model families for this account. Use --derived to clear the allocation.")
	fmt.Fprintln(out, "Native model access is determined by the provider when the session starts.")
	fmt.Fprintln(out, "An account serves Mythos and Fable when its model catalog offers them (tycswap cvp); --force")
	fmt.Fprintln(out, "makes it serve them where the catalog does not say so, --force none clears that. A set excludes.")
	fmt.Fprintln(out, "--force names the whole forced set: --force mythos removes a Fable force, --force mythos,fable keeps")
	fmt.Fprintln(out, "both. It says what it forces and removes; --json gives the same as data.")
	return 0
}
