package reporting

import (
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
)

// ReservedIn lists, in sequence order, the accounts r leaves to Fable work;
// while the Opus share applies, those within their share (DESIGN A140).
func (r PolicyResult) ReservedIn(s *store.Store) []string {
	out := []string{}
	if r.Reserved == nil {
		return out
	}
	if data, _ := s.ReadSequence(); data != nil {
		for _, n := range data.Sequence {
			num := strconv.Itoa(n)
			if rank := r.ReservedRank(num); r.opus == nil && r.Reserved(num) || r.opus != nil && rank > autoswitch.RankFree && rank != autoswitch.RankOverShare {
				out = append(out, num)
			}
		}
	}
	return out
}

// CountingCaption is the one line the dashboard, the tray and a switch by
// strategy show for what is counted, e.g. "counting 5h + 7d + Fable (live
// Fable sessions)" (DESIGN A91, A98); hosted is an engine the dashboard runs
// itself, which follows no session. mythos is the accounts marked for Mythos
// while a Mythos session runs; Mythos in unservable means they have no room,
// or there are none (A106). fableOnDefault is the live Fable sessions on the
// default login the policy does not follow (A108).
func CountingCaption(hosted bool, models, sessions, unservable, reserved, mythos []string, fableOnDefault int) string {
	return CountingCaptionShare(hosted, models, sessions, unservable, reserved, mythos, fableOnDefault, 0, nil)
}

// CountingCaptionShare is CountingCaption while the Opus share applies
// (share above 0, DESIGN A140): reserved names the accounts kept for Fable and
// Mythos within their share, over those over it.
func CountingCaptionShare(hosted bool, models, sessions, unservable, reserved, mythos []string, fableOnDefault int, share float64, over []string) string {
	suffix := reservedSuffix(reserved)
	if share > 0 {
		suffix = shareSuffix(reserved, over)
	}
	line := "counting 5h + 7d"
	for _, m := range models {
		line += " + " + m
	}
	if hosted {
		return line + " (the engine hosted here does not follow sessions)"
	}
	if len(models) > 0 && !containsFold(sessions, "mythos") {
		line += " (live " + strings.Join(models, ", ") + " sessions)"
	}
	var windows []string
	for _, name := range unservable {
		if name != MythosModel {
			windows = append(windows, name)
		}
	}
	if len(windows) > 0 {
		line += "; " + strings.Join(windows, ", ") + " not counted: no usable account can serve it"
	}
	switch {
	case len(windows) < len(unservable) && len(mythos) == 0:
		line += "; " + MythosModel + " not served: no account runs it (its model catalog or a force decides)"
	case len(windows) < len(unservable):
		line += "; " + MythosModel + " not served: accounts " + strings.Join(mythos, ", ") + ", which run it, have no room"
	case len(mythos) > 0:
		line += "; live " + MythosModel + " session: only accounts " + strings.Join(mythos, ", ")
	}
	switch {
	case fableOnDefault > 0:
		line += "; " + strconv.Itoa(fableOnDefault) + " Fable session"
		if fableOnDefault > 1 {
			line += "s"
		}
		line += " on the default login not followed (start --check names it)" + suffix
	case len(sessions) == 0:
		line += "; no live session has reported its model"
	case !containsFold(sessions, "fable"):
		line += "; no live Fable session" + suffix
	}
	return line
}

func reservedSuffix(reserved []string) string {
	if len(reserved) == 0 {
		return ""
	}
	return " — accounts with Fable room reserved: " + strings.Join(reserved, ", ")
}

func containsFold(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}

// CountedForSwitch is what a switch by strategy counts and ranks on: the
// model windows the default-session policy counts, with its caption (DESIGN
// A98), the saved settings, the policy's reservation and the quarantined
// accounts (DESIGN A99).
func CountedForSwitch(s *store.Store) switching.Counting {
	set := settings.Load(s.BackupDir())
	r := runDefaultPolicy(s, set, s.Clk.Now())
	models := settings.ParseModelNames(r.Settings.Model)
	quarantined := map[string]bool{}
	for num := range autoswitch.ReadQuarantineEntries(autoswitch.StatePath(s.BackupDir())) {
		quarantined[num] = true
	}
	share := 0.0
	if r.ShareApplies() {
		share = set.FableReserve
	}
	caption := CountingCaptionShare(false, r.CountedWindows, r.Sessions, r.Unservable, r.ReservedIn(s), r.Mythos, r.FableOnDefault, share, r.OverShareIn(s))
	return switching.Counting{Models: models, Caption: caption,
		Settings: set, Reserved: r.Reserved, Rank: r.ReservedRank, Quarantined: quarantined, Serves: r.Serves}
}
