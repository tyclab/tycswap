package store

import (
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
)

// FableMarkKey is the roster key whose true value forces an account to run
// Fable (`tycswap models ID --force fable`, DESIGN A138); stores of earlier
// versions wrote it as a mark. A false value is ignored.
const FableMarkKey = "fableContinue"

// What decides whether an account runs Fable.
const (
	FableByPlan    = "plan"    // the plan: Max or Ultra runs it, Pro and Free do not
	FableByForced  = "forced"  // FableMarkKey true, where it changes the answer
	FableByCatalog = "catalog" // the account's model catalog (DESIGN A136)
	FableUnknown   = "unknown" // neither: no known catalog, the plan names no answer, nothing forced
	FableAPIKey    = "api-key" // an API-key account never runs Fable here
)

// FableAnswer is FableCapable's answer, what decided it, and the plan read.
type FableAnswer struct {
	Capable bool
	By      string
	Plan    string
}

// FableForced: the account is forced to run Fable.
func FableForced(data *SequenceData, number string) bool {
	rec, ok := recordFor(data, number)
	value, set := rec[FableMarkKey].(bool)
	return ok && set && value
}

// FableEntitlement is FableCapable with its reason, from a loaded roster, in
// one order (DESIGN A138): an API-key account never runs Fable; a known
// model catalog decides; without one the plan decides as before (A107); a
// force wins over both and is named only where it changes the answer.
func (s *Store) FableEntitlement(data *SequenceData, number string) FableAnswer {
	return s.fableAnswer(data, number, true)
}

// FableWithoutLogin is FableEntitlement without reading the stored login
// (DESIGN A107): where only the plan decides, a plan the roster records
// answers, and an account without one is unknown.
func (s *Store) FableWithoutLogin(data *SequenceData, number string) FableAnswer {
	return s.fableAnswer(data, number, false)
}

func (s *Store) fableAnswer(data *SequenceData, number string, readLogin bool) FableAnswer {
	rec, ok := recordFor(data, number)
	if !ok {
		return FableAnswer{By: FableUnknown}
	}
	if strField(rec, "kind") == "api_key" {
		return FableAnswer{By: FableAPIKey}
	}
	plan := strField(rec, "subscriptionType")
	if readLogin {
		creds, _ := s.defaultScope().ReadAccountCredentials(number, strField(rec, "email"))
		if value, ok := oauth.ExtractOAuthData(creds)["subscriptionType"].(string); ok {
			plan = value
		}
	}
	if answer, ok := s.fableFromCatalog(data, number); ok {
		answer.Plan = plan
		return answer
	}
	byPlan := groups.Entitlement(groups.Fable, groups.Continue, plan, nil, nil)
	switch {
	case byPlan.Known && byPlan.Allowed:
		return FableAnswer{Capable: true, By: FableByPlan, Plan: plan}
	case FableForced(data, number):
		return FableAnswer{Capable: true, By: FableByForced, Plan: plan}
	case byPlan.Known:
		return FableAnswer{By: FableByPlan, Plan: plan}
	}
	return FableAnswer{By: FableUnknown, Plan: plan}
}

// FableFromCatalog is FableEntitlement's answer where a known model catalog
// or a force decides, as the account snapshot, list and the login model show
// it, read without the credential (DESIGN A107): a force is known without
// the plan, so without a known catalog it reads "forced", over a plan that
// runs Fable too. ok is false where only the plan decides.
func (s *Store) FableFromCatalog(data *SequenceData, number string) (FableAnswer, bool) {
	if answer, ok := s.fableFromCatalog(data, number); ok {
		return answer, true
	}
	rec, ok := recordFor(data, number)
	if !ok || strField(rec, "kind") == "api_key" || !FableForced(data, number) {
		return FableAnswer{}, false
	}
	return FableAnswer{Capable: true, By: FableByForced}, true
}

// fableFromCatalog is the answer of an OAuth account with a known model
// catalog, read without its credential (Plan stays empty).
func (s *Store) fableFromCatalog(data *SequenceData, number string) (FableAnswer, bool) {
	rec, ok := recordFor(data, number)
	if !ok || strField(rec, "kind") == "api_key" {
		return FableAnswer{}, false
	}
	r, ok := s.CVPResult(data, number)
	if !ok || !r.Known() {
		return FableAnswer{}, false
	}
	switch {
	case r.OffersFable():
		return FableAnswer{Capable: true, By: FableByCatalog}, true
	case FableForced(data, number):
		return FableAnswer{Capable: true, By: FableByForced}, true
	}
	return FableAnswer{By: FableByCatalog}, true
}
