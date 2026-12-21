//go:build linux

package store

import (
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/trayview"
)

// FableMarkKey is the roster key whose true value forces an account to run
// Fable (`tycswap models ID --force fable`); stores of earlier
// versions wrote it as a mark. A false value is ignored.
const FableMarkKey = "fableContinue"

// What decides whether an account runs Fable.
const (
	FableByPlan    = "plan"                // the plan: Max or Ultra runs it, Pro and Free do not
	FableByForced  = "forced"              // FableMarkKey true, where it changes the answer
	FableByCatalog = "catalog"             // the account's model catalog
	FableUnknown   = trayview.FableUnknown // neither: no known catalog, no recorded plan with an answer, nothing forced
	FableAPIKey    = "api-key"             // an API-key account never runs Fable here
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

// UnknownLine says why account num's answer is FableUnknown, with its repair.
func (a FableAnswer) UnknownLine(num string) string {
	why := " and no recorded plan"
	if a.Plan != "" {
		why = ", and its plan " + termsafe.Strip(a.Plan) + " does not say whether it runs Fable"
	}
	return "Account-" + num + " has no known model list" + why + "; tycswap cvp --check " + num + " reads its list"
}

// FableEntitlement is FableCapable with its reason, from a loaded roster, in
// one order: an API-key account never runs Fable; a known model list that
// offers Fable, or without one a plan that runs it, decides before a force; a
// force overrides a list or a plan that says no. The plan is the recorded one
// (RecordPlan); no stored login is read.
func (s *Store) FableEntitlement(data *SequenceData, number string) FableAnswer {
	rec, ok := recordFor(data, number)
	if !ok {
		return FableAnswer{By: FableUnknown}
	}
	if strField(rec, "kind") == "api_key" {
		return FableAnswer{By: FableAPIKey}
	}
	answer := FableAnswer{By: FableUnknown, Plan: s.RecordPlan(number, rec)}
	if r, ok := s.CVPResult(data, number); ok && r.Known() {
		answer.By, answer.Capable = FableByCatalog, r.OffersFable()
	} else if byPlan := groups.Entitlement(groups.Fable, groups.Continue, answer.Plan, nil, nil); byPlan.Known {
		answer.By, answer.Capable = FableByPlan, byPlan.Allowed
	}
	if !answer.Capable && FableForced(data, number) {
		answer.By, answer.Capable = FableByForced, true
	}
	return answer
}
