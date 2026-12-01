package lifecycle

import (
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/store"
)

// ErrFableNotStored refuses a Fable sign-in of an identity with no OAuth
// roster account, an API-key account's included.
func ErrFableNotStored(email string) error {
	return cerr.Validation("Account %s is not stored yet: add it first with tycswap add --login.", email)
}

// FablePlanRefusal is the Fable sign-in's refusal of an OAuth account that
// does not run Fable, nil when it does (or for an API key, which the sign-in
// refuses on its own). It names the force, which wins over plan and catalog.
func FablePlanRefusal(s *store.Store, data *store.SequenceData, num string) error {
	a := s.FableEntitlement(data, num)
	switch {
	case a.Capable || a.By == store.FableAPIKey:
		return nil
	case a.By == store.FableByPlan:
		return cerr.Validation("Account-%s's plan does not offer Fable. If it runs Fable, force it first: tycswap models %s --force fable", num, num)
	case a.By == store.FableByCatalog:
		return cerr.Validation("Account-%s's model catalog offers no Fable model. If it runs Fable, force it first: tycswap models %s --force fable", num, num)
	}
	return cerr.Validation("Account-%s's plan does not offer Fable. If it runs Fable, force it first: tycswap models %s --force fable", num, num)
}
