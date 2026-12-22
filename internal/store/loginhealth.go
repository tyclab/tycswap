//go:build linux

// loginhealth.go — the one answer to "was this account's login rejected, or has it ended".
package store

import (
	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/trayview"
	"github.com/tyclab/tycswap/internal/usage"
)

// LoginHealth is what is known against one login of an account.
type LoginHealth struct {
	// Strike: a usage fetch with the default login was rejected.
	Strike bool
	// Entry is the store's auto-switch entry about this login, nil for none.
	Entry *autoswitch.QuarantineEntry
	// NoToken: the Mythos login's file holds no access token.
	NoToken bool
	// StoreWiped: the store is on this account and its login file holds no
	// tokens, as Claude Code leaves a rejected login. A switch repairs it.
	StoreWiped bool
	// Ended: the sign-in of the account's saved login has ended. The server may
	// still take the login, so one in use is not judged by it.
	Ended bool
}

// Rejected: the account's own signals say that the login was rejected.
func (h LoginHealth) Rejected() bool {
	return h.Strike || h.NoToken || h.Entry != nil && h.Entry.Reason != autoswitch.IdentityConflict
}

// NeedsSignIn is Rejected, or a wiped login file of the store on the account.
func (h LoginHealth) NeedsSignIn() bool { return h.Rejected() || h.StoreWiped }

// Held: no choice takes the login, rejected or in an identity conflict.
func (h LoginHealth) Held() bool { return h.Rejected() || h.Entry != nil }

// NoSwitch: a switch by hand does not take the login.
func (h LoginHealth) NoSwitch() bool { return h.Rejected() || h.Ended }

// NoTarget: no choice of a target takes the login. It is no answer about a
// login in use.
func (h LoginHealth) NoTarget() bool { return h.Held() || h.Ended }

// LoginHealth is what is known against each account's login of lineage; an
// account missing in the map has nothing against it. It asks no network and
// writes nothing.
func (s *Store) LoginHealth(data *SequenceData, lineage string) map[string]LoginHealth {
	out := map[string]LoginHealth{}
	if data == nil {
		return out
	}
	if lineage == trayview.LineageMythos {
		for num := range data.Accounts {
			login, _ := s.MythosLogin(data, num)
			if h := (LoginHealth{NoToken: login.Present && !login.SignedIn, Ended: login.Ended}); h.NoSwitch() {
				out[num] = h
			}
		}
		return out
	}
	ids := map[string]usage.Identity{}
	for num := range data.Accounts {
		if rec, _ := recordFor(data, num); kindFrom(data, num) == "oauth" {
			ids[num] = usage.Identity{Email: strField(rec, "email"), OrgUUID: strField(rec, "organizationUuid")}
		}
	}
	out = s.LoginSignals(ids, lineage)
	scope, now := s.lineageScope(lineage), s.Clk.Now()
	for num, id := range ids {
		if saved, _ := scope.ReadAccountCredentials(num, id.Email); oauth.SignInEnded(oauth.SignInEnds(saved), now) {
			h := out[num]
			h.Ended = true
			out[num] = h
		}
	}
	if num := scope.wipedSlot(data); num != "" {
		h := out[num]
		h.StoreWiped = true
		out[num] = h
	}
	return out
}

// LoginSignals is LoginHealth on the accounts' own signals alone, for a caller
// that has their identities: strikes and entries, not the store's login file nor
// the end of a sign-in.
func (s *Store) LoginSignals(ids map[string]usage.Identity, lineage string) map[string]LoginHealth {
	out := map[string]LoginHealth{}
	if lineage == trayview.LineageDefault {
		for num := range s.struck(ids) {
			out[num] = LoginHealth{Strike: true}
		}
	}
	for num, entry := range s.lineageScope(lineage).standingEntries(ids) {
		h := out[num]
		h.Entry = &entry
		out[num] = h
	}
	return out
}

func (s *Store) lineageScope(lineage string) *Store {
	if lineage == trayview.LineageFable {
		return s.ForFable()
	}
	return s.defaultScope()
}

// struck is the accounts whose usage row carries a rejection strike of the
// default login.
func (s *Store) struck(ids map[string]usage.Identity) map[string]bool {
	out := map[string]bool{}
	if s.Usage == nil {
		return out
	}
	for num, entry := range s.Usage.Entries(ids) {
		if entry.TokenDead() {
			out[num] = true
		}
	}
	return out
}

// standingEntries is the scope's auto-switch entries about ids less those the
// engine's next real run drops: of another account, which a swap or a move put
// under the number, or naming neither the stored login nor the live one, which
// was replaced. An entry that names no login stands.
func (s *Store) standingEntries(ids map[string]usage.Identity) map[string]autoswitch.QuarantineEntry {
	entries, named := s.entries()
	if len(entries) == 0 {
		return entries
	}
	live, _ := s.Creds.ReadActive()
	for num, entry := range entries {
		id, ok := ids[num]
		stored, _ := s.ReadAccountCredentials(num, id.Email)
		if fp := named[num]; !ok || entry.Email != id.Email || fp != nil && !names(fp, stored) && !names(fp, live) {
			delete(entries, num)
		}
	}
	return entries
}

// entriesNaming is the scope's entries whose fingerprint is creds'.
func (s *Store) entriesNaming(creds string) map[string]autoswitch.QuarantineEntry {
	entries, named := s.entries()
	for num := range entries {
		if !names(named[num], creds) {
			delete(entries, num)
		}
	}
	return entries
}

// entries is the scope's auto-switch entries and the login each one names.
func (s *Store) entries() (map[string]autoswitch.QuarantineEntry, map[string]*string) {
	entries := autoswitch.ReadQuarantineEntries(s.StatePath())
	if len(entries) == 0 {
		return entries, nil
	}
	named, _ := autoswitch.ReadQuarantineFingerprints(s.StatePath())
	return entries, named
}

func names(fingerprint *string, creds string) bool {
	got := oauth.CredentialFingerprint(creds)
	return fingerprint != nil && got != nil && *got == *fingerprint
}

// wipedSlot is the OAuth account the scope is on while its login file holds no
// tokens, else "".
func (s *Store) wipedSlot(data *SequenceData) string {
	live, err := s.Creds.ReadActive()
	if err != nil || !oauth.TokensWiped(live) {
		return ""
	}
	view := s.WithoutLineageWrites()
	view.OAuth = nil
	if num := view.ResolveOwnerSlot(data).Slot; num != "" && kindFrom(data, num) == "oauth" {
		return num
	}
	return ""
}
