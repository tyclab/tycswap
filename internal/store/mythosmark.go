package store

import (
	"slices"
	"strconv"

	"github.com/tyclab/tycswap/internal/cvp"
)

// MythosMarkKey's true value forces Mythos (DESIGN A138); earlier versions
// wrote it as a mark. A false value is ignored.
const MythosMarkKey = "mythos"

// What decided that an account runs Mythos.
const (
	MythosByCatalog = "catalog"
	MythosByForced  = "forced"
)

// MythosAnswer is whether an account runs Mythos and what decided it. Known:
// a catalog answer or a force decides; an account without either is treated
// as not running Mythos, and nothing that deletes state acts on that.
type MythosAnswer struct {
	Allowed, Known bool
	By             string
}

// MythosMarkFrom is the raw boolean under MythosMarkKey, set when there is one.
func MythosMarkFrom(data *SequenceData, num string) (value, set bool) {
	rec, ok := recordFor(data, num)
	if !ok {
		return false, false
	}
	value, set = rec[MythosMarkKey].(bool)
	return value, set
}

// MythosForced: the account is forced to serve Mythos.
func MythosForced(data *SequenceData, num string) bool {
	value, set := MythosMarkFrom(data, num)
	return set && value
}

// MythosEntitlement is the one answer every reader of Mythos takes (DESIGN
// A136, A138): an OAuth account runs Mythos when its last known model
// catalog lists a Mythos model, or when it is forced. "forced" is named only
// where the force changes the answer.
func (s *Store) MythosEntitlement(data *SequenceData, num string) MythosAnswer {
	if _, ok := recordFor(data, num); !ok {
		return MythosAnswer{}
	}
	var known, offers bool
	if kindFrom(data, num) == "oauth" {
		if r, ok := s.CVPResult(data, num); ok && r.Known() {
			known, offers = true, r.OffersMythos()
		}
	}
	switch {
	case offers:
		return MythosAnswer{Allowed: true, Known: true, By: MythosByCatalog}
	case MythosForced(data, num):
		return MythosAnswer{Allowed: true, Known: true, By: MythosByForced}
	}
	return MythosAnswer{Known: known}
}

func (s *Store) MythosFor(data *SequenceData, num string) bool {
	return s.MythosEntitlement(data, num).Allowed
}

// MythosStartLogin reports whether a Mythos session may come up on the
// account's login (DESIGN A120): the start marks decide while any account
// carries one, else the model catalog, which a force does not stand in for.
func (s *Store) MythosStartLogin(data *SequenceData, num string) bool {
	if data == nil {
		return false
	}
	if slices.ContainsFunc(data.Sequence, func(n int) bool { return StartLoginFrom(data, strconv.Itoa(n)) }) {
		return StartLoginFrom(data, num)
	}
	return s.MythosEntitlement(data, num).By == MythosByCatalog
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
