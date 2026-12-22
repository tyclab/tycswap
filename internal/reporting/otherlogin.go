//go:build linux

// otherlogin.go — an account's usage read with its Fable or Mythos login while
// its default login is rejected.
package reporting

import (
	"context"
	"strconv"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/sessprofile"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// otherLogin reads an account's usage in place of its rejected default login.
type otherLogin struct {
	lineage, creds string
	// live: creds is the Fable store's login in use, not the stored one.
	live bool
	// ready: a fetch can use it. A Mythos login is Claude Code's alone to
	// refresh, so an expired one is not.
	ready bool
}

// otherLogins is that login of each of infos whose default login is rejected:
// its Fable login, else its Mythos login.
func otherLogins(s *store.Store, infos []AccountInfo, health map[string]store.LoginHealth) map[string]otherLogin {
	out := map[string]otherLogin{}
	var data *store.SequenceData
	var fable map[string]store.LoginHealth
	for _, info := range infos {
		num := strconv.Itoa(info.Number)
		if !deadDefault(health[num], info) && !(info.IsActive && oauth.TokensWiped(info.Creds)) {
			continue
		}
		if data == nil {
			if data, _ = s.ReadSequence(); data == nil {
				return out
			}
			fable = s.LoginHealth(data, LineageFable)
		}
		if l, ok := fableReader(s, data, fable[num], info); ok {
			out[num] = l
		} else if l, ok := mythosReader(s, data, info); ok {
			out[num] = l
		}
	}
	return out
}

func fableReader(s *store.Store, data *store.SequenceData, health store.LoginHealth, info AccountInfo) (otherLogin, bool) {
	num := strconv.Itoa(info.Number)
	if health.Held() {
		return otherLogin{}, false
	}
	f := s.ForFable()
	l := otherLogin{lineage: LineageFable, ready: true}
	l.creds, _ = f.ReadAccountCredentials(num, info.Email)
	if fableLiveSlot(s, data) == num {
		if live, err := f.Creds.ReadActive(); err == nil && live != "" {
			l.creds, l.live = live, true
		}
	}
	return l, oauth.ExtractAccessToken(l.creds) != ""
}

func mythosReader(s *store.Store, data *store.SequenceData, info AccountInfo) (otherLogin, bool) {
	login, err := s.MythosLogin(data, strconv.Itoa(info.Number))
	if err != nil || !login.SignedIn || sessprofile.SessionIdentityDrifted(login.Dir, info.Email, info.OrgUUID) {
		return otherLogin{}, false
	}
	creds, _ := sessprofile.ReadSessionCredentials(login.Dir)
	_, expired := tokenOf(s, creds)
	return otherLogin{lineage: LineageMythos, creds: creds, ready: !expired}, true
}

// fetchOtherUsage is one usage fetch with info's other login. An expired Fable
// login is refreshed through the Fable run's guarded calls; one the server
// rejects is entered in the Fable store's state. Nothing is recorded against a
// Mythos login, nor against the default login.
func fetchOtherUsage(s *store.Store, info AccountInfo, login otherLogin) usage.FetchRecord {
	num := strconv.Itoa(info.Number)
	var outcome oauth.UsageOutcome
	if login.lineage == LineageMythos {
		outcome = oauth.TryFetchUsageForAccount(backgroundCtx(), s.OAuth, num, info.Email, login.creds)
	} else {
		held, refresh := login.creds, s.RefreshFableBackupGuarded
		if login.live {
			refresh = s.RefreshFableLiveGuarded
		}
		outcome = oauth.TryFetchUsageGuarded(backgroundCtx(), s.OAuth, num, info.Email, login.creds, false,
			func(ctx context.Context, creds string) oauth.RefreshOutcome {
				held = creds
				return refresh(ctx, s.OAuth, num, info.Email, creds)
			})
		if outcome.Error == oauth.ErrInvalidGrant {
			err := autoswitch.Quarantine(s.ForFable().StatePath(), s.Clk, num, info.Email, oauth.ErrInvalidGrant, held, func(autoswitch.Event) {})
			switch {
			case s.Log == nil:
			case err != nil:
				s.Log.Warningf("Rejected Fable login of account %s not recorded: %v", num, err)
			default:
				s.Log.Warningf("The Fable login of account %s was rejected while it read the account's usage: tycswap login %s --lineage fable", num, num)
			}
		}
	}
	rec := recordFromOutcome(outcome)
	rec.OtherLogin = true
	return rec
}

// ReadRejectedAccount reads the usage of the one enabled account due longest
// whose default login is rejected, with its other login. A scheduled run needs
// it: no store's own run polls an account it cannot choose.
func ReadRejectedAccount(s *store.Store) {
	view := s.OneRead()
	data, _ := view.ReadSequence()
	infos := BuildAccountsInfo(view)
	ids := map[string]usage.Identity{}
	for _, info := range infos {
		ids[strconv.Itoa(info.Number)] = usage.Identity{Email: info.Email, OrgUUID: info.OrgUUID}
	}
	entries := view.Usage.Entries(ids)
	var candidates []string
	for num, login := range otherLogins(view, infos, view.LoginSignals(ids, LineageDefault)) {
		if login.ready && !store.DisabledFrom(data, num) {
			candidates = append(candidates, num)
			entries[num] = entries[num].AccountReading()
		}
	}
	if pick := usage.DueCandidate(candidates, entries, clock.Seconds(s.Clk)); pick != "" {
		UsageEntriesByAccount(s, map[string]bool{pick: true})
	}
}

// otherReading is the usage fields of a JSON row whose status is the default
// login's while another login read the usage; nil for any other row.
func otherReading(entry usage.UsageEntry) map[string]any {
	if !entry.ReadWithOtherLogin() {
		return nil
	}
	_, reading := jsonout.UsageFields(entry.AccountReading().DecisionValue())
	if reading == nil {
		return nil
	}
	fields := jsonout.UsageFreshnessFields(entry.FetchedAt, entry.AgeS)
	fields["usage"] = reading
	return fields
}
