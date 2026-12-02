// opusshare.go — the part of each account's week kept for Fable and Mythos
// (DESIGN A140): what an account keeps, whether other models have used the
// rest of its week, the classes the default rotation ranks by while the rule
// applies, and the words every surface says it in.
package reporting

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// OpusShare is what an account keeps of its week for Fable and Mythos:
// Reserve week points. While its week headroom is greater, other models may
// use Free more points (within its Opus share); otherwise it is Over.
type OpusShare struct {
	Reserve   float64
	Free      float64
	Over      bool
	WeekPct   float64
	Window    string // the Fable or Mythos window the reserve is kept for
	WindowPct float64
}

// OverShareMarker is the one short marker of an account over its share.
const OverShareMarker = "over Opus share"

// opusShareFrom is the rule on one reading, u read as of now: an account
// that runs one of families keeps share × (100 − window %) / 100 of its
// week while that window is below bar. known is false where the rule cannot
// read the account (no week or no window reading); nil with known true is no
// reserve: the rule off, no Fable or Mythos, or the window spent.
func opusShareFrom(u *oauth.Usage, families []string, share, bar float64) (*OpusShare, bool) {
	if share <= 0 || len(families) == 0 {
		return nil, true
	}
	if u == nil || u.SevenDay == nil {
		return nil, false
	}
	window, pct, found := "", 0.0, false
	for _, family := range families {
		// A111's meter; the family's binding window is its fullest.
		meters, name, top := oauth.FamilyWindows(u, family), "", math.Inf(-1)
		for _, w := range u.Scoped {
			if slices.Contains(meters, w.Name) && w.Pct > top {
				name, top = w.Name, w.Pct
			}
		}
		// Of the families, the one with the most room is what is kept for.
		if name != "" && (!found || top < pct) {
			window, pct, found = name, top, true
		}
	}
	if !found {
		return nil, false
	}
	if pct >= bar {
		return nil, true
	}
	reserve := share * (100 - math.Max(pct, 0)) / 100
	o := &OpusShare{Reserve: reserve, WeekPct: u.SevenDay.Pct, Window: window, WindowPct: pct}
	if room := 100 - u.SevenDay.Pct; room > reserve {
		o.Free = room - reserve
	} else {
		o.Over = true
	}
	return o, true
}

// premiumFamilies is "fable" and "mythos" where the account runs them (the
// entitlement of A136 and A138) and no explicit model allocation leaves them
// out (A125). The catalog or a force answers first. Where only the plan
// decides Fable, readLogin reads it from the stored login as the policy's
// reservation does; a surface's refresh does not (A107).
func premiumFamilies(s *store.Store, data *store.SequenceData, num string, readLogin bool) []string {
	models, explicit := store.ModelsFrom(data, num)
	allowed := func(family string) bool { return !explicit || slices.Contains(models, family) }
	var out []string
	if allowed("fable") {
		runs, decided := s.FableFromCatalog(data, num)
		switch {
		case decided:
		case readLogin:
			runs = s.FableEntitlement(data, num)
		default:
			runs = s.FableWithoutLogin(data, num)
		}
		if runs.Capable {
			out = append(out, "fable")
		}
	}
	if allowed("mythos") && s.MythosFor(data, num) {
		out = append(out, "mythos")
	}
	return out
}

// OpusShareFor is the answer for account num on its decision value, read as
// of now, without reading its stored login: list, status and the account
// snapshot take it. known is false where a reading is missing.
func OpusShareFor(s *store.Store, data *store.SequenceData, num string, value any, set settings.AutoSwitchSettings, now time.Time) (*OpusShare, bool) {
	if set.FableReserve <= 0 {
		return nil, true
	}
	m, _ := value.(map[string]any)
	return opusShareFrom(oauth.NewUsage(oauth.AsOf(m, now)), premiumFamilies(s, data, num, false), set.FableReserve, set.ModelThreshold)
}

// AccountShare is one account's OpusShare.
type AccountShare struct {
	Number string
	OpusShare
}

// SharesNow is, in sequence order, every account with a reserve, on cached
// usage only (no request): what auto status prints.
func SharesNow(s *store.Store) []AccountShare {
	s = passStore(s.OneRead(), map[string]bool{})
	set := settings.Load(s.BackupDir())
	data, _ := s.ReadSequence()
	if data == nil || set.FableReserve <= 0 {
		return nil
	}
	entries := CollectUsageEntries(s, BuildAccountsInfo(s), map[string]bool{})
	var out []AccountShare
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if share, _ := OpusShareFor(s, data, num, entries[num].DecisionValue(), set, s.Clk.Now()); share != nil {
			out = append(out, AccountShare{num, *share})
		}
	}
	return out
}

// Fields is the share as JSON carries it (list, the dashboard's rows).
func (o OpusShare) Fields() map[string]any {
	return map[string]any{"reserve": round1(o.Reserve), "free": round1(o.Free), "over": o.Over,
		"weekPct": o.WeekPct, "window": o.Window, "windowPct": o.WindowPct}
}

// Reason is the rule in a few words with its numbers, for the engine's events.
func (o OpusShare) Reason() string {
	state := "within its Opus share"
	if o.Over {
		state = "over its Opus share"
	}
	return fmt.Sprintf("%s: week %.0f%%, %s %.0f%%, %.0f%% kept for Fable and Mythos", state, o.WeekPct, o.Window, o.WindowPct, o.Reserve)
}

// Line is the detail line list and status print under the usage lines.
func (o OpusShare) Line() string {
	rest := fmt.Sprintf("other models: %.0f%% left", o.Free)
	if o.Over {
		rest = "over its Opus share"
	}
	return fmt.Sprintf("%.0f%% of the week kept for Fable and Mythos (week %.0f%%, %s window %.0f%%) · %s", o.Reserve, o.WeekPct, o.Window, o.WindowPct, rest)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// opusClasses is the Opus share's part of a policy result while the rule
// applies: the known answers (nil: no reserve) and the reservation the rule
// leaves in place for an account it cannot read (DESIGN A140).
type opusClasses struct {
	shares map[string]*OpusShare
	base   func(num string) bool
}

// applyOpusShare puts the classes of A140 over r's reservation.
func (r *PolicyResult) applyOpusShare(s *store.Store, view *policyView, set settings.AutoSwitchSettings) {
	data, _ := s.ReadSequence()
	if data == nil {
		return
	}
	shares, mythosLogin := map[string]*OpusShare{}, map[string]bool{}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		u, families := view.serving[num], premiumFamilies(s, data, num, true)
		share, known := opusShareFrom(u, families, set.FableReserve, set.ModelThreshold)
		if known {
			shares[num] = share
		}
		if share != nil && share.Over && slices.Contains(families, "mythos") {
			// Its Mythos login can use what it keeps while Mythos has room.
			room, _ := opusShareFrom(u, []string{"mythos"}, set.FableReserve, set.ModelThreshold)
			_, ready := s.MythosLoginReady(data, num)
			mythosLogin[num] = room != nil && ready
		}
	}
	base := r.Reserved
	r.opus = &opusClasses{shares: shares, base: base}
	ranked := *r
	// The reserved hand-over leaves an account whose kept room a login of its
	// own can use: one the reservation without the rule reserves that still
	// keeps a reserve (its Fable login, a busy Mythos login), and one over its
	// share with a ready Mythos login. Without such a login only a session on
	// the default login reaches that room (A112, A137): the account is not
	// left. Another account within its share is only ranked after the free ones.
	r.Reserved = func(num string) bool {
		rank := ranked.ReservedRank(num)
		return rank > autoswitch.RankFree && base != nil && base(num) || rank == autoswitch.RankOverShare && mythosLogin[num]
	}
}

// ShareApplies reports whether the Opus share orders this result's accounts.
func (r PolicyResult) ShareApplies() bool { return r.opus != nil }

// ShareReason is num's reserve in words while the rule applies, "" otherwise.
func (r PolicyResult) ShareReason(num string) string {
	if r.opus == nil || r.opus.shares[num] == nil {
		return ""
	}
	return r.opus.shares[num].Reason()
}

// StartRank is ReservedRank as an idle Opus start orders by it: without the
// Opus share a reserved account ranks with the free ones (DESIGN A131, A140).
func (r PolicyResult) StartRank(num string) int {
	rank := r.ReservedRank(num)
	if r.opus == nil && rank == autoswitch.RankReserved {
		return autoswitch.RankFree
	}
	return rank
}

// OverShareIn lists in sequence order the accounts over their Opus share.
func (r PolicyResult) OverShareIn(s *store.Store) []string {
	var out []string
	if data, _ := s.ReadSequence(); data != nil && r.opus != nil {
		for _, n := range data.Sequence {
			if num := strconv.Itoa(n); r.ReservedRank(num) == autoswitch.RankOverShare {
				out = append(out, num)
			}
		}
	}
	return out
}

// shareSuffix is the caption's part for the accounts the Opus share keeps
// for Fable and Mythos and those over it.
func shareSuffix(kept, over []string) string {
	var parts []string
	if len(kept) > 0 {
		parts = append(parts, "accounts kept for Fable and Mythos: "+strings.Join(kept, ", "))
	}
	if len(over) > 0 {
		parts = append(parts, "over their Opus share: "+strings.Join(over, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return " — " + strings.Join(parts, "; ")
}
