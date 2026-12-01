package store

import "github.com/tyclab/tycswap/internal/cvp"

// MythosMarkKey is the roster key of the operator's explicit Mythos word,
// true or false (DESIGN A106, A136).
const MythosMarkKey = "mythos"

// What decided: the explicit mark either way, or the account's catalog.
const (
	MythosByMark    = "mark"
	MythosByCatalog = "catalog"
)

// MythosAnswer is whether an account runs Mythos and what decided it; By is
// "" when nothing allows it and no mark refuses it.
type MythosAnswer struct {
	Allowed bool
	By      string
}

// MythosMarkFrom is the explicit mark; set is false without a boolean.
func MythosMarkFrom(data *SequenceData, num string) (value, set bool) {
	rec, ok := recordFor(data, num)
	if !ok {
		return false, false
	}
	value, set = rec[MythosMarkKey].(bool)
	return value, set
}

// MythosEntitlement is the one answer every reader of the Mythos mark takes
// (DESIGN A136): a mark decides; without one an OAuth account runs Mythos
// when the last model catalog it was given lists a Mythos model.
func (s *Store) MythosEntitlement(data *SequenceData, num string) MythosAnswer {
	if value, set := MythosMarkFrom(data, num); set {
		return MythosAnswer{Allowed: value, By: MythosByMark}
	}
	if _, ok := recordFor(data, num); !ok || kindFrom(data, num) != "oauth" {
		return MythosAnswer{}
	}
	if r, ok := s.CVPResult(data, num); ok && r.Known() && r.OffersMythos() {
		return MythosAnswer{Allowed: true, By: MythosByCatalog}
	}
	return MythosAnswer{}
}

func (s *Store) MythosFor(data *SequenceData, num string) bool {
	return s.MythosEntitlement(data, num).Allowed
}

// CVPKey keys an account's catalog answers by identity, as its Mythos login
// directory is keyed; "" for a slot without an email.
func CVPKey(data *SequenceData, num string) string {
	rec, ok := recordFor(data, num)
	if !ok || strField(rec, "email") == "" {
		return ""
	}
	return AccountIdentityDigest(strField(rec, "email"), strField(rec, "organizationUuid"))
}

func (s *Store) CVPResult(data *SequenceData, num string) (cvp.Result, bool) {
	key := CVPKey(data, num)
	if key == "" {
		return cvp.Result{}, false
	}
	return cvp.Lookup(s.BackupDir(), key)
}
