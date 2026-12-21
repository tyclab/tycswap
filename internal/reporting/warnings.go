//go:build linux

// warnings.go: duplicates are provable offline (same fingerprint, or same uuid+org, issue #117); lockstep is a heuristic for two live
// generations of one account (identical 5h and 7d pct and resets with different fingerprints).

package reporting

import (
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// OwnStartLoginHint names the commands that give an enrolled start login its
// own login back, for the one that needs the fewest: enabling the account,
// forcing Mythos on it, its Mythos sign-in. Start's notice and the standing
// warning end with it. "" without an enrolled start login.
func OwnStartLoginHint(s *store.Store, data *store.SequenceData, enrolled []string) string {
	num, best := "", []string(nil)
	for _, n := range enrolled {
		var steps []string
		if store.DisabledFrom(data, n) {
			steps = append(steps, "tycswap enable "+n)
		}
		if !s.MythosFor(data, n) {
			steps = append(steps, store.ForceCommand(data, n, store.ForceMythos))
		}
		if login, _ := s.MythosLogin(data, n); !login.SignedIn {
			steps = append(steps, LoginRemedy([]string{n}))
		}
		if num == "" || len(steps) < len(best) {
			num, best = n, steps
		}
	}
	if num == "" {
		return ""
	}
	return "Give Account-" + num + " one with " + strings.Join(best, ", then ") + "."
}

// StartRefusedWarning is the standing warning while the roster holds accounts
// and no start account can take a start, so that every start is refused. It
// names the command that repairs it. "" otherwise, also on an empty roster.
func StartRefusedWarning(s *store.Store, data *store.SequenceData) string {
	if data == nil || len(data.Sequence) == 0 || s.AnyCanTakeStart(data) {
		return ""
	}
	return "No start account can take a start, so every start is refused: run " + StartRepair(s, data) + "."
}

// StartRepair is the command that lets an account take a start, in a fixed
// order: the sign-in of an enabled start account's own login, then enabling a
// disabled start account, then allowing a marked account, then adding an
// OAuth account; each for the first such account in roster order. An account
// whose model list offers neither Fable nor Mythos is none of them.
func StartRepair(s *store.Store, data *store.SequenceData) string {
	return StartRepairFor(s, data, nil)
}

// StartRepairFor is StartRepair over the accounts admit takes, every account
// for nil: a Mythos or a Fable session walks only those its model admits.
func StartRepairFor(s *store.Store, data *store.SequenceData, admit func(num string) bool) string {
	var enable, allow string
	if data != nil {
		for _, n := range data.Sequence {
			num := strconv.Itoa(n)
			switch {
			case s.OffersNeitherModel(data, num), admit != nil && !admit(num):
			case store.NoStartFrom(data, num):
				if allow == "" {
					allow = num
				}
			case !store.IsStartAccountFrom(data, num):
			case store.DisabledFrom(data, num):
				if enable == "" {
					enable = num
				}
			default:
				return "tycswap login " + num + " --lineage mythos"
			}
		}
	}
	switch {
	case enable != "":
		return "tycswap enable " + enable
	case allow != "":
		return "tycswap start --allow " + allow
	}
	return "tycswap add --login"
}

// duplicateAccountWarnings returns warnings for slots that provably authenticate
// as the same account. Two offline signals: an identical credential
// fingerprint across two slots, or the same non-empty uuid+org recorded for two
// slots (empty uuids — add-token placeholders — never match each other). The
// messages carry the stored email; the text renderer strips it.
func duplicateAccountWarnings(s *store.Store, infos []AccountInfo) []string {
	data, _ := s.ReadSequence()
	byFP := map[string]string{}
	byIdentity := map[string]string{}
	var out []string
	for _, info := range infos {
		snum := strconv.Itoa(info.Number)
		if info.Creds != "" {
			if fp := oauth.CredentialFingerprint(info.Creds); fp != nil {
				if other, ok := byFP[*fp]; ok {
					out = append(out, "Account-"+other+" and Account-"+snum+
						" hold the same credential ("+info.Email+") — one slot's backup was "+
						"overwritten. Log in with the missing account and re-add it: tycswap add --slot N")
				} else {
					byFP[*fp] = snum
				}
			}
		}
		rec, _ := recordFor(data, snum)
		uuid := strings.TrimSpace(recStr(rec, "uuid"))
		if uuid != "" {
			key := uuid + "\x00" + info.OrgUUID
			other, ok := byIdentity[key]
			if ok && other != snum {
				out = append(out, "Account-"+other+" and Account-"+snum+
					" both authenticate as "+info.Email+" — remove or re-login one of them.")
			} else if !ok {
				byIdentity[key] = snum
			}
		}
	}
	return out
}

// lockstepUsageWarnings returns warnings for slots whose usage moves in perfect
// lockstep — identical 5h AND 7d pct with identical reset timestamps. Only rows where both windows carry a non-null resets_at and pct are
// compared; API-key slots carry sentinel usage and never reach the comparison.
func lockstepUsageWarnings(infos []AccountInfo, entries map[string]usage.UsageEntry) []string {
	seen := map[string]string{}
	var out []string
	for _, info := range infos {
		snum := strconv.Itoa(info.Number)
		entry, ok := entries[snum]
		if !ok {
			continue
		}
		dv := entry.DecisionValue()
		u, ok := dv.(map[string]any)
		if !ok {
			continue
		}
		h5, ok5 := u["five_hour"].(map[string]any)
		d7, ok7 := u["seven_day"].(map[string]any)
		if !ok5 || !ok7 {
			continue
		}
		p5, p5ok := h5["pct"]
		r5, r5ok := h5["resets_at"].(string)
		p7, p7ok := d7["pct"]
		r7, r7ok := d7["resets_at"].(string)
		// Both windows must carry a non-null pct and resets_at; two idle 0% rows
		// with nothing scheduled are indistinguishable and never flagged.
		if !p5ok || p5 == nil || !p7ok || p7 == nil || !r5ok || r5 == "" || !r7ok || r7 == "" {
			continue
		}
		key := lockstepKey(p5) + "|" + r5 + "|" + lockstepKey(p7) + "|" + r7
		if other, exists := seen[key]; exists {
			out = append(out, "Account-"+other+" and Account-"+snum+
				" report identical usage and reset times — they may be the same account "+
				"(issue #117). If it persists, log in with the missing account and re-add it: tycswap add --slot N")
		} else {
			seen[key] = snum
		}
	}
	return out
}

// lockstepKey renders a pct value for the lockstep comparison key. Two windows
// match only when their numeric pct is equal; formatting to a canonical decimal
// makes int 62 and float 62.0 compare equal (as Python's == does).
func lockstepKey(pct any) string {
	if f, ok := asFloat(pct); ok {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return ""
}
