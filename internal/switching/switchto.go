//go:build linux

// switchto.go — SwitchTo: switch to a specific account by
// number / email / alias, with --force to rewrite the live login from the
// stored backup (skipping the already-active guard and the backup-current step).
// Returns the switch JSON payload in JSON mode, else nil. JSON mode never
// prompts (an ambiguous email raises the ConfigError → error envelope).
package switching

import (
	"os"
	"regexp"
	"strings"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/trayview"
)

// Prompt is the interactive prompt seam for the human ambiguous-email path
// (Python's input()). core/cli wires it to a real stdin reader; a nil hook makes
// an ambiguous email fall through to the resolver's ConfigError (never a hang).
var Prompt func(prompt string) (string, bool)

var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)

// SwitchTo switches to a specific account.
func SwitchTo(s *store.Store, identifier string, jsonOut, force bool) (any, error) {
	return switchNamed(s, identifier, jsonOut, force, false)
}

// SwitchToByHand is SwitchTo for a switch by hand, which refuses an account
// whose default login was rejected, with force too.
func SwitchToByHand(s *store.Store, identifier string, jsonOut, force bool) (any, error) {
	return switchNamed(s, identifier, jsonOut, force, true)
}

func switchNamed(s *store.Store, identifier string, jsonOut, force, byHand bool) (any, error) {
	if s.GroupID() != "" {
		return nil, cerr.Session("session groups are retired; the default login switches by itself")
	}
	if _, err := os.Stat(s.SequenceFile); err != nil {
		return nil, cerr.Config("No accounts are managed yet")
	}
	if _, err := s.SequenceMigrated(); err != nil {
		return nil, err
	}
	data, err := s.ReadSequence()
	if err != nil {
		return nil, err
	}

	// Identifier resolution with the human ambiguous-email prompt.
	if !isDigitStr(identifier) {
		isAlias := findByAlias(data, identifier) != ""
		if !isAlias && !emailPattern.MatchString(identifier) {
			return nil, cerr.Validation("Invalid account identifier: %s", identifier)
		}
		if !jsonOut && !isAlias {
			matches := emailMatches(data, identifier)
			if len(matches) > 1 {
				printOut("Multiple accounts found for '" + identifier + "':")
				for _, num := range matches {
					rec, _ := accountRec(data, num)
					tag := displayTag(rec)
					printOut("  " + num + ": " + identifier + " " + printer.Muted("["+tag+"]"))
				}
				if Prompt != nil {
					choice, ok := Prompt("Enter account number to switch to: ")
					choice = strings.TrimSpace(choice)
					if !ok || !isDigitStr(choice) || !containsStr(matches, choice) {
						printOut(printer.Dimmed("Cancelled"))
						return nil, nil
					}
					identifier = choice
				}
			}
		}
	}

	targetAccount, _, _, err := s.ResolveAccount(identifier)
	if err != nil {
		return nil, err
	}
	// Every approval is used up by the switch it was given for, whatever the
	// target turns out to be and whether or not a switch follows: one left
	// behind would let a later switch onto the slot through unasked.
	approved := takeApproval(targetAccount)
	if err := checkSwitchEnabled(data, targetAccount); err != nil {
		return nil, err
	}

	// Already-active short-circuit (issue #79 / #117). --force skips it, and so
	// does a live slot found by its credential: its config needs the repair.
	// The live slot is the owner the switch backs up.
	var prov *Provenance
	var live store.LiveSlot
	if !force && data != nil {
		live = s.ResolveOwnerSlot(data)
	}
	if live.Slot == targetAccount && !live.ByLineage {
		rec, _ := accountRec(data, targetAccount)
		recEmail := recStr(rec, "email")
		var action string
		action, prov = selfSwitchAction(s, targetAccount, recEmail)
		if action != "reconcile" {
			ref := numRef(targetAccount, recEmail)
			signIn := ""
			if why := whyNoSwitch(s.LoginHealth(data, trayview.LineageDefault)[targetAccount]); why != "" {
				signIn = "Its default login " + why + ". Sign it in again: tycswap login " + targetAccount + " --lineage default"
			}
			if !jsonOut {
				printOut(printer.Accent("Already on") + " Account-" + targetAccount + " (" + recEmail + ")")
				next := "To rewrite the live login from the stored backup (e.g. after --import), run: tycswap --switch-to " + targetAccount + " --force"
				if signIn != "" {
					next = signIn
				}
				printOut(printer.Dimmed(next))
				return nil, nil
			}
			message := "Already on Account-" + targetAccount + " (" + recEmail + ")"
			if signIn != "" {
				message += ". " + signIn
			}
			return switchNoop(noopArgs{
				strategy: "direct", reason: "already-active",
				fromRef: ref, toRef: ref,
				message: message,
			}), nil
		}
	}

	// A live slot reaches this without force for its config repair alone.
	if byHand && live.Slot != targetAccount {
		if err := signInRefusal(s, data, targetAccount, trayview.LineageDefault); err != nil {
			return nil, err
		}
	}

	// An API-key target is an auth-mode change: only with the user's approval. Checked after the short-circuit above, which writes
	// nothing, so the API-key account already in use reports "Already on".
	if err := guardAPIKeyTarget(s, targetAccount, approved); err != nil {
		return nil, err
	}

	op, err := performSwitch(s, targetAccount, !jsonOut, force, prov)
	if err != nil {
		return nil, err
	}
	if !jsonOut {
		return nil, nil
	}
	result := switchResultFromOp(op, "direct", nil)
	// A forced self-activation really rewrote the live credentials — report the
	// mutation, not the skipped-backup mechanism. A cross-slot force stays
	// switched:true / reason:switched.
	if force && !result["switched"].(bool) {
		to := result["to"].(map[string]any)
		result["reason"] = "activated"
		result["message"] = "Activated Account-" + refNum(to) + " (" + refEmail(to) + ") from stored backup"
	}
	return result, nil
}

// whyNoSwitch says why a switch by hand does not take the login, "" where it
// does.
func whyNoSwitch(h store.LoginHealth) string {
	switch {
	case !h.NoSwitch():
		return ""
	case h.Rejected():
		return "was rejected"
	}
	return "has ended"
}

// signInRefusal refuses num while its own signals say that its login of
// lineage was rejected, or that login has ended; a wiped login file of the
// store on it does not, since a switch repairs that.
func signInRefusal(s *store.Store, data *store.SequenceData, num, lineage string) error {
	why := whyNoSwitch(s.LoginHealth(data, lineage)[num])
	if why == "" {
		return nil
	}
	name := "default login"
	if lineage == trayview.LineageFable {
		name = "Fable login"
	}
	return cerr.Validation("Account-%s's %s %s; nothing switched. Sign it in again: tycswap login %s --lineage %s", num, name, why, num, lineage)
}

// isDigitStr reports whether s is non-empty and all ASCII digits (str.isdigit).
func isDigitStr(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// findByAlias returns the slot whose alias matches identifier case-insensitively,
// or "". An empty alias never matches.
func findByAlias(data *store.SequenceData, identifier string) string {
	if data == nil || identifier == "" {
		return ""
	}
	want := lower(identifier)
	for _, num := range sortedAccountKeys(data) {
		rec, _ := accountRec(data, num)
		a := recStr(rec, "alias")
		if a != "" && lower(a) == want {
			return num
		}
	}
	return ""
}

// emailMatches returns the slots whose stored email equals identifier, in
// sequence order (the human ambiguous-email prompt list).
func emailMatches(data *store.SequenceData, identifier string) []string {
	if data == nil {
		return nil
	}
	var out []string
	for _, num := range sortedAccountKeys(data) {
		rec, _ := accountRec(data, num)
		if recStr(rec, "email") == identifier {
			out = append(out, num)
		}
	}
	return out
}

// displayTag returns the org name for a record, or "personal" when blank or
// Claude.ai's "<email>'s Organization" placeholder (_get_display_tag; the
// ambiguous-prompt line only needs the fallback form).
func displayTag(rec map[string]any) string {
	if name := ccfile.DisplayOrgName(recStr(rec, "email"), recStr(rec, "organizationName")); name != "" {
		return name
	}
	return "personal"
}

// containsStr reports whether xs contains v.
func containsStr(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
