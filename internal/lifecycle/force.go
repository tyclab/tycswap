//go:build linux

package lifecycle

import (
	"slices"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/store"
)

// The families an account can be forced to serve.
const (
	ForceMythos = store.ForceMythos
	ForceFable  = store.ForceFable
)

var forceKeys = map[string]string{ForceMythos: store.MythosMarkKey, ForceFable: store.FableMarkKey}

// What a removed force did beyond the roster (ForceResult).
const (
	FableStoreParked            = "parked"       // parked; num's login stays until its sessions end
	FableStoreEmptied           = "emptied"      // parked, num's Fable login taken out
	MythosSelectionDropped      = "dropped"      // num's Mythos login is no longer selected
	MythosSelectionUnverifiable = "unverifiable" // num's selected Mythos login stays, on no known answer
)

// ForceResult is what `tycswap models ID --force` did: the families num is
// forced to serve now, the forces it removed, and what a removal did to the
// Fable store and to a selected Mythos login of num ("" for nothing).
type ForceResult struct {
	Number          string
	Forced, Removed []string
	FableStore      string
	MythosSelection string
}

// SetForce forces account identifier to serve exactly families (none
// clears), under the roster lock, as `tycswap models ID --force` does. A
// force is the roster's true value under the key earlier versions wrote as a
// mark; a false value there is dropped. An unchanged record is not written.
// When the account's Mythos selection no longer runs Mythos on a known
// answer, the selection goes; an unknown answer deletes nothing.
func SetForce(s *store.Store, identifier string, families []string) (ForceResult, error) {
	var result ForceResult
	parking, err := withFableAllocationEdit(s, identifier, func(data *store.SequenceData, num string) error {
		if s.AccountKindFor(num) == "api_key" {
			return cerr.Validation("Account-%s is an API-key account; it runs neither Mythos nor Fable.", num)
		}
		result.Number = num
		before := store.ForcedFamilies(data, num)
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
		result.Forced = store.ForcedFamilies(data, num)
		for _, family := range before {
			if !slices.Contains(result.Forced, family) {
				result.Removed = append(result.Removed, family)
			}
		}
		selection, err := dropForcedMythosSelection(s, data, num, slices.Contains(result.Removed, ForceMythos))
		result.MythosSelection = selection
		return err
	})
	result.FableStore = parking
	return result, err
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
	families := slices.DeleteFunc(store.ForcedFamilies(data, num), func(f string) bool { return f == family })
	if on {
		families = append(families, family)
	}
	_, err = SetForce(s, identifier, families)
	return err
}

// dropForcedMythosSelection removes the Mythos selection when it is num's
// login and num no longer runs Mythos on a known answer, and says so; a
// removed Mythos force that leaves num's selected login on no known answer
// keeps it, unverifiable.
func dropForcedMythosSelection(s *store.Store, data *store.SequenceData, num string, removed bool) (string, error) {
	answer := s.MythosEntitlement(data, num)
	selected, err := store.SelectedMythosDigest(s.BackupDir())
	switch {
	case err != nil || answer.Allowed || selected == "" || selected != store.CVPKey(data, num):
		return "", err
	case !answer.Known && removed:
		return MythosSelectionUnverifiable, nil
	case !answer.Known:
		return "", nil
	}
	return MythosSelectionDropped, s.ClearInvalidMythosSelection(data)
}
