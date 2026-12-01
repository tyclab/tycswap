package lifecycle

import (
	"slices"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/store"
)

// The families an account can be forced to serve (DESIGN A138).
const (
	ForceMythos = "mythos"
	ForceFable  = "fable"
)

var forceKeys = map[string]string{ForceMythos: store.MythosMarkKey, ForceFable: store.FableMarkKey}

// SetForce forces account identifier to serve exactly families (none
// clears), under the roster lock, as `tycswap models ID --force` does. A
// force is the roster's true value under the key earlier versions wrote as a
// mark; a false value there is dropped. An unchanged record is not written.
// When the account's Mythos selection no longer runs Mythos on a known
// answer, the selection goes; an unknown answer deletes nothing.
func SetForce(s *store.Store, identifier string, families []string) error {
	return withFableAllocationEdit(s, identifier, func(data *store.SequenceData, num string) error {
		if s.AccountKindFor(num) == "api_key" {
			return cerr.Validation("Account-%s is an API-key account; it runs neither Mythos nor Fable.", num)
		}
		rec, _ := recordAt(data, num)
		changed := false
		for family, key := range forceKeys {
			current, set := rec.vals[key].(bool)
			switch want := slices.Contains(families, family); {
			case want && !(set && current):
				rec.set(key, true)
				changed = true
			case !want && rec.has(key):
				rec.del(key)
				changed = true
			}
		}
		if changed {
			if err := putRecord(data, num, rec); err != nil {
				return err
			}
			data.LastUpdated = timestamp(s)
			if err := s.WriteSequence(data); err != nil {
				return err
			}
		}
		return dropForcedMythosSelection(s, data, num)
	})
}

// SetForced turns one family's force on or off and keeps the other's.
func SetForced(s *store.Store, identifier, family string, on bool) error {
	data, err := s.ReadSequence()
	if err != nil {
		return err
	}
	num, _, _, err := s.ResolveAccountFrom(data, identifier)
	if err != nil {
		return err
	}
	var families []string
	for f := range forceKeys {
		forced := f == ForceMythos && store.MythosForced(data, num) || f == ForceFable && store.FableForced(data, num)
		if f == family && on || f != family && forced {
			families = append(families, f)
		}
	}
	return SetForce(s, identifier, families)
}

// dropForcedMythosSelection removes the Mythos selection when it is num's
// login and num no longer runs Mythos on a known answer.
func dropForcedMythosSelection(s *store.Store, data *store.SequenceData, num string) error {
	answer := s.MythosEntitlement(data, num)
	selected, err := store.SelectedMythosDigest(s.BackupDir())
	if err != nil || !answer.Known || answer.Allowed || selected == "" || selected != store.CVPKey(data, num) {
		return err
	}
	return s.ClearInvalidMythosSelection(data)
}
