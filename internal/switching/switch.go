//go:build linux

// switch.go — Switch: plain rotation to the next account, or a
// usage-aware `best` / `next-available` strategy. Returns the switch JSON
// payload (map[string]any) in JSON mode, else nil. The fresh-machine path
// (no live login) ignores strategies; JSON mode never prompts or auto-adds.
package switching

import (
	"os"
	"strings"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/trayview"
)

// Switch rotates to the next account or runs a usage-aware strategy.
// strategy is nil / "best" / "next-available"; a value not in the usage-aware
// set is a plain rotation. The strategies count 5h, 7d and the model windows
// the default-session policy counts.
func Switch(s *store.Store, strategy *string, jsonOut bool) (any, error) {
	strategyStr := ""
	if strategy != nil {
		strategyStr = *strategy
	}
	strategyLabel := "rotation"
	if strategyStr == "best" || strategyStr == "next-available" {
		strategyLabel = strategyStr
	}
	warnings := []string{}

	if _, err := os.Stat(s.SequenceFile); err != nil {
		return nil, cerr.Config("No accounts are managed yet")
	}

	email, orgUUID, haveLive := s.GetCurrentAccount()

	if _, err := s.SequenceMigrated(); err != nil {
		return nil, err
	}

	// Fresh-machine path: no live login, but managed accounts exist.
	if !haveLive {
		return switchFreshMachine(s, strategyLabel, jsonOut, &warnings)
	}

	// Unmanaged live account.
	if !s.AccountExists(email, orgUUID) {
		if jsonOut {
			ref := nilNumRef(email)
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "unmanaged-account",
				fromRef: ref, toRef: ref,
				message: "Active account is not managed; run tycswap --add-account",
			}), nil
		}
		printOut(printer.Accent("Notice:") + " Active account '" + email + "' was not managed.")
		if AutoAddCurrent != nil {
			if _, err := AutoAddCurrent(s); err != nil {
				return nil, err
			}
		}
		data, _ := s.ReadSequence()
		an := ""
		if data != nil && data.ActiveAccountNumber != nil {
			an = itoa(*data.ActiveAccountNumber)
		}
		printOut("It has been automatically added as Account-" + an + ".")
		printOut(printer.Dimmed("Please run the switch command again to switch to the next account."))
		return nil, nil
	}

	data, err := s.ReadSequence()
	if err != nil {
		return nil, err
	}
	if data == nil {
		data = &store.SequenceData{}
	}
	sequence := data.Sequence

	if len(sequence) < 2 {
		if jsonOut {
			num := s.FindAccountSlot(data, email, orgUUID)
			var to map[string]any
			if num != "" {
				to = numRef(num, email)
			}
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "only-one-account",
				toRef:   to,
				message: "Only one account is managed. Add more accounts to switch between.",
			}), nil
		}
		printOut(printer.Dimmed("Only one account is managed. Add more accounts to switch between."))
		return nil, nil
	}

	activeAccount := data.ActiveAccountNumber
	// The current account is the owner switch N takes and the outgoing backup
	// writes.
	live := s.ResolveOwnerSlot(data)
	currentNum := live.Slot
	if live.ByLineage {
		rec, _ := accountRec(data, currentNum)
		email = recStr(rec, "email")
	}
	if currentNum == "" && activeAccount != nil {
		currentNum = itoa(*activeAccount)
	}
	var currentRef map[string]any
	if currentNum != "" {
		currentRef = numRef(currentNum, email)
	}

	var counting Counting
	if strategyLabel != "rotation" {
		counting = countedModels(s)
		if line := countingLine(counting, strategyStr == "best"); line != "" && !jsonOut {
			printOut(printer.Dimmed(line))
		}
	}
	models := counting.Models

	usage := map[string]any{}
	if strategyLabel != "rotation" {
		usage = usageByAccount(s)
	}
	// Read after the usage, whose fetch can find a login rejected.
	signIn := newSignInSkips(s, data, jsonOut, &warnings)
	if strategyLabel != "rotation" {
		for _, n := range sequence {
			if num := itoa(n); num != currentNum && !store.DisabledFrom(data, num) {
				signIn.skip(num)
			}
		}
	}

	// Strategy `best`.
	if strategyStr == "best" {
		target, note := selectBestSwitchable(s, currentNum, counting, usage)
		if target != "" {
			op, err := performSwitch(s, target, !jsonOut, false, nil)
			if err != nil {
				return nil, err
			}
			if jsonOut {
				return switchResultFromOp(op, strategyLabel, warnings), nil
			}
			return nil, nil
		}
		if res := bestNoop(note, strategyLabel, currentNum, currentRef, counting, jsonOut, warnings); res != nil || note != "none" {
			return res, nil
		}
		// note == "none": fall through to rotation.
	}

	// Rotation / next-available.
	anchorOK := false
	anchorVal := 0
	if strategyStr == "next-available" {
		if currentNum != "" {
			if v, err := parseInt(currentNum); err == nil {
				anchorVal, anchorOK = v, true
			}
		}
	} else if activeAccount != nil {
		anchorVal, anchorOK = *activeAccount, true
	}
	currentIndex := -1
	if anchorOK {
		currentIndex = seqIndex(sequence, anchorVal)
	}
	if currentIndex < 0 && activeAccount != nil {
		currentIndex = seqIndex(sequence, *activeAccount)
	}
	if currentIndex < 0 {
		currentIndex = 0
	}

	nextAccount := ""
	var skippedExhausted []string
	n := len(sequence)
	for offset := 1; offset < n; offset++ {
		candidate := itoa(sequence[(currentIndex+offset)%n])
		if store.DisabledFrom(data, candidate) {
			if jsonOut {
				warnings = append(warnings, "Skipped Account-"+candidate+" (disabled)")
			} else {
				printOut(printer.Accent("Skipping") + " Account-" + candidate + " (disabled)")
			}
			continue
		}
		if s.AccountKindFor(candidate) == "api_key" {
			// The rotation never changes the auth mode.
			if jsonOut {
				warnings = append(warnings, "Skipped Account-"+candidate+" (API key: switching to it changes how Claude Code authenticates)")
			} else {
				printOut(printer.Accent("Skipping") + " Account-" + candidate + " (API key — switch to it by hand if you mean to)")
			}
			continue
		}
		if !s.AccountIsSwitchable(candidate) {
			if jsonOut {
				warnings = append(warnings, "Skipped Account-"+candidate+" (no stored credentials/config)")
			} else {
				printOut(printer.Accent("Skipping") + " Account-" + candidate +
					" (no stored credentials/config, re-add with tycswap --add-account --slot " + candidate + ")")
			}
			continue
		}
		if signIn.skip(candidate) {
			continue
		}
		if strategyStr == "next-available" {
			headroom := headroomOf(usage[candidate], models)
			if headroom != nil && *headroom <= 0 {
				skippedExhausted = append(skippedExhausted, candidate)
				label := spentLabel(usage[candidate], models)
				if jsonOut {
					warnings = append(warnings, "Skipped Account-"+candidate+" (at "+label+" limit)")
				} else {
					printOut(printer.Accent("Skipping") + " Account-" + candidate + " (at " + label + " limit)")
				}
				continue
			}
		}
		nextAccount = candidate
		break
	}

	if nextAccount == "" && len(skippedExhausted) > 0 {
		msg := "All other accounts are at their " + limitsLabel(models) + " — staying on " + stayedOn(currentNum) + "."
		if jsonOut {
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "candidates-exhausted",
				toRef: currentRef, message: msg, warnings: warnings,
			}), nil
		}
		printWarning(msg)
		return nil, nil
	}

	if nextAccount == "" {
		message := "No other accounts have valid stored credentials/config."
		lines := message + "\nRe-add a skipped slot with: tycswap --add-account --slot <number>"
		if len(signIn.said) > 0 {
			message = "No other account in rotation has a working login. " + signInRemedy
			lines = message
		}
		if jsonOut {
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "no-valid-target",
				toRef:    currentRef,
				message:  message,
				warnings: warnings,
			}), nil
		}
		printOut(printer.Dimmed(lines))
		return nil, nil
	}

	// Self-switch guard (rotation anchored on a drifted active slot can land on
	// the live slot). A live slot found by its credential falls through to
	// the config repair.
	var prov *Provenance
	if nextAccount == currentNum && !live.ByLineage {
		action, p := selfSwitchAction(s, nextAccount, email)
		prov = p
		if action != "reconcile" {
			if jsonOut {
				return switchNoop(noopArgs{
					strategy: strategyLabel, reason: "already-active",
					fromRef: currentRef, toRef: currentRef, warnings: warnings,
					message: "Already on Account-" + nextAccount + " (" + email + ")",
				}), nil
			}
			printOut(printer.Accent("Already on") + " Account-" + nextAccount + " (" + email + ")")
			return nil, nil
		}
	}

	op, err := performSwitch(s, nextAccount, !jsonOut, false, prov)
	if err != nil {
		return nil, err
	}
	if jsonOut {
		return switchResultFromOp(op, strategyLabel, warnings), nil
	}
	return nil, nil
}

const signInRemedy = "Sign one in again with: tycswap login"

// signInSkips skips the accounts whose default login was rejected or has ended,
// and says so once for each.
type signInSkips struct {
	health   map[string]store.LoginHealth
	jsonOut  bool
	warnings *[]string
	said     map[string]bool
}

func newSignInSkips(s *store.Store, data *store.SequenceData, jsonOut bool, warnings *[]string) signInSkips {
	return signInSkips{health: s.LoginHealth(data, trayview.LineageDefault), jsonOut: jsonOut, warnings: warnings, said: map[string]bool{}}
}

func (k signInSkips) skip(num string) bool {
	if !k.health[num].NoSwitch() {
		return false
	}
	reason := " Account-" + num + " (needs a sign-in: tycswap login " + num + " --lineage default)"
	switch {
	case k.said[num]:
	case k.jsonOut:
		*k.warnings = append(*k.warnings, "Skipped"+reason)
	default:
		printOut(printer.Accent("Skipping") + reason)
	}
	k.said[num] = true
	return true
}

// switchFreshMachine is the no-live-login activation path.
func switchFreshMachine(s *store.Store, strategyLabel string, jsonOut bool, warnings *[]string) (any, error) {
	data, _ := s.ReadSequence()
	if data == nil {
		data = &store.SequenceData{}
	}
	sequence := data.Sequence
	prefInt := 0
	if data.ActiveAccountNumber != nil {
		prefInt = *data.ActiveAccountNumber
	}
	if prefInt == 0 && len(sequence) > 0 {
		prefInt = sequence[0]
	}
	if prefInt == 0 {
		return nil, cerr.Config("No accounts are managed yet")
	}

	target := itoa(prefInt)
	signIn := newSignInSkips(s, data, jsonOut, warnings)
	// Whether the preferred target is skipped is store.RotationEligible's call —
	// the one owner of the rule — while the two halves are still
	// read apart here only to WORD the notice, which says "(disabled)" or names
	// the re-add command. The one exception is for the rotation loop in Switch,
	// which decides on its own inline tests; nothing on this path decides on one.
	targetDisabled := store.DisabledFrom(data, target)
	if eligible := s.RotationEligible(data, target); !eligible || signIn.skip(target) {
		var reason, consoleReason string
		switch {
		case targetDisabled:
			reason, consoleReason = "(disabled)", "(disabled)"
		case s.AccountKindFor(target) == "api_key" && s.AccountIsSwitchable(target):
			// Not eligible because automatic selection never changes the auth
			// mode, as in the rotation loop.
			reason = "(API key: switching to it changes how Claude Code authenticates)"
			consoleReason = "(API key — switch to it by hand if you mean to)"
		default:
			reason = "(no stored credentials/config)"
			consoleReason = "(no stored credentials/config, re-add with tycswap --add-account --slot " + target + ")"
		}
		switch {
		case eligible: // skipped and said so already
		case jsonOut:
			*warnings = append(*warnings, "Skipped Account-"+target+" "+reason)
		default:
			printOut(printer.Accent("Skipping") + " Account-" + target + " " + consoleReason)
		}
		// The fallback is chosen automatically and announced by nothing, so it asks
		// the same owner with no reason to unpack at all.
		fallback := ""
		for _, num := range sequence {
			cand := itoa(num)
			if cand != target && s.RotationEligible(data, cand) && !signIn.skip(cand) {
				fallback = cand
				break
			}
		}
		if fallback == "" && len(signIn.said) > 0 {
			return nil, cerr.Config("No account in rotation has a working login. " + signInRemedy)
		}
		if fallback == "" {
			anySwitchable := false
			for _, num := range sequence {
				if s.AccountIsSwitchable(itoa(num)) {
					anySwitchable = true
					break
				}
			}
			if anySwitchable {
				return nil, cerr.Config("No accounts remain in rotation. Re-enable one with: tycswap enable <num|email>")
			}
			return nil, cerr.Config("No managed accounts have valid stored credentials/config. Re-add a slot with: tycswap --add-account --slot <number>")
		}
		target = fallback
	}

	op, err := performSwitch(s, target, !jsonOut, false, nil)
	if err != nil {
		return nil, err
	}
	if jsonOut {
		return switchResultFromOp(op, strategyLabel, *warnings), nil
	}
	return nil, nil
}

// stayedOn names the current account, the login where the roster records none.
func stayedOn(currentNum string) string {
	if currentNum == "" {
		return "the current login"
	}
	return "Account-" + currentNum
}

// bestNoop maps a selectBestSwitchable note to its no-op result.
// Returns nil only for note "none" (the caller falls through to rotation).
func bestNoop(note, strategyLabel, currentNum string, currentRef map[string]any, c Counting, jsonOut bool, warnings []string) map[string]any {
	models := c.Models
	switch note {
	case "current-unavailable":
		if jsonOut {
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "usage-unavailable", toRef: currentRef, warnings: warnings,
				message: "Current account usage is unavailable — staying on " + stayedOn(currentNum) + ".",
			})
		}
		printOut(printer.Dimmed("Current account usage is unavailable — staying on " + stayedOn(currentNum) + ". Run tycswap --switch to rotate."))
		return nil
	case "no-comparison":
		if jsonOut {
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "usage-unavailable", toRef: currentRef, warnings: warnings,
				message: "No other account has usage data to compare — staying on " + stayedOn(currentNum) + ".",
			})
		}
		printOut(printer.Dimmed("No other account has usage data to compare — staying on " + stayedOn(currentNum) + ". Run tycswap --switch to rotate."))
		return nil
	case "incomplete-comparison":
		if jsonOut {
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "usage-unavailable", toRef: currentRef, warnings: warnings,
				message: "No account with known usage ranks before it; some usage is unavailable — staying on " + stayedOn(currentNum) + ".",
			})
		}
		printOut(printer.Dimmed("No account with known usage ranks before it; some usage is unavailable — staying on " + stayedOn(currentNum) + "."))
		return nil
	case "stay":
		if jsonOut {
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "already-best", toRef: currentRef, warnings: warnings,
				message: "Already on the account the account order (" + c.Settings.Strategy + ") ranks first (Account-" + currentNum + ").",
			})
		}
		printOut(printer.Accent("Already on the account the account order ("+c.Settings.Strategy+") ranks first") + " (Account-" + currentNum + ").")
		return nil
	case "exhausted":
		if jsonOut {
			return switchNoop(noopArgs{
				strategy: strategyLabel, reason: "candidates-exhausted", toRef: currentRef, warnings: warnings,
				message: "All accounts are at their " + limitsLabel(models) + " — staying on " + stayedOn(currentNum) + ".",
			})
		}
		printWarning("All accounts are at their " + limitsLabel(models) + " — staying on " + stayedOn(currentNum) + ".")
		return nil
	}
	return nil // "none"
}

// seqIndex returns the index of v in the int sequence, or -1.
func seqIndex(seq []int, v int) int {
	for i, n := range seq {
		if n == v {
			return i
		}
	}
	return -1
}

// spentLabel names the full windows that put an account at its limit
// ("Fable", "5h/7d"); with no model window counted it reads "5h/7d".
func spentLabel(v any, models []string) string {
	if len(models) == 0 {
		return "5h/7d"
	}
	var at []string
	for _, w := range relevantWindowsOf(v, models) {
		if w.Pct >= 100.0 {
			at = append(at, w.Label)
		}
	}
	if len(at) == 0 {
		return "5h/7d"
	}
	return strings.Join(at, "/")
}

// limitsLabel names the limits the strategies count, for the line that says
// every candidate is at one.
func limitsLabel(models []string) string {
	if len(models) > 0 {
		return "usage limits"
	}
	return "5h/7d limit"
}

// countingLine is the text-mode line before a switch by strategy: the
// caption of the counted set while a model window counts and,
// for best, the account order it ranks by; "" when neither.
func countingLine(c Counting, best bool) string {
	var parts []string
	if len(c.Models) > 0 && c.Caption != "" {
		parts = append(parts, c.Caption)
	}
	if best {
		parts = append(parts, "account order: "+c.Settings.Strategy)
	}
	line := strings.Join(parts, " · ")
	if line == "" {
		return ""
	}
	return strings.ToUpper(line[:1]) + line[1:]
}
