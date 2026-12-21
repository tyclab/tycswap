//go:build linux

package lifecycle

import (
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/store"
)

// FablePlanRefusal refuses the Fable sign-in of an OAuth account that runs
// no Fable, naming the force (a Mythos force kept); nil otherwise, API keys too.
func FablePlanRefusal(s *store.Store, data *store.SequenceData, num string) error {
	a := s.FableEntitlement(data, num)
	force := store.ForceCommand(data, num, store.ForceFable)
	switch {
	case a.Capable || a.By == store.FableAPIKey:
		return nil
	case a.By == store.FableByCatalog:
		return cerr.Validation("Account-%s's model catalog offers no Fable model. If it runs Fable, force it first: %s", num, force)
	case a.By == store.FableUnknown:
		return cerr.Validation("Account-%s has no known model list and no recorded plan. If it runs Fable, force it first: %s", num, force)
	}
	return cerr.Validation("Account-%s's plan does not offer Fable. If it runs Fable, force it first: %s", num, force)
}
