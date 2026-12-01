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
// refuses on its own). It names the force, which wins over plan and catalog,
// with the account's Mythos force kept.
func FablePlanRefusal(s *store.Store, data *store.SequenceData, num string) error {
	a := s.FableEntitlement(data, num)
	force := store.ForceCommand(data, num, store.ForceFable)
	switch {
	case a.Capable || a.By == store.FableAPIKey:
		return nil
	case a.By == store.FableByCatalog:
		return cerr.Validation("Account-%s's model catalog offers no Fable model. If it runs Fable, force it first: %s", num, force)
	}
	return cerr.Validation("Account-%s's plan does not offer Fable. If it runs Fable, force it first: %s", num, force)
}
