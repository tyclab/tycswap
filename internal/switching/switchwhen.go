//go:build linux

package switching

import (
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/store"
)

// SwitchWhen is the engine's switch of the default login to target, made
// only while guard, run under the switch's locks with the roster it read,
// accepts it. It asks the network for no identity: the live login's
// provenance is the one local evidence shows.
func SwitchWhen(s *store.Store, target string, guard func(*store.SequenceData) error) (map[string]any, error) {
	if s.AccountKindFor(target) != "oauth" {
		return nil, cerr.Validation("Account-%s is no OAuth account", target)
	}
	op, err := performSwitchWhen(s, target, false, false, localProvenance(s), guard)
	if err != nil {
		return nil, err
	}
	return switchResultFromOp(op, "direct", nil), nil
}

// localProvenance is prefetchLiveIdentity without the profile endpoint.
func localProvenance(s *store.Store) *Provenance {
	result := &Provenance{}
	live, ok := readActive(s)
	if !ok {
		return result
	}
	result.Live = &live
	if live == "" {
		return result
	}
	data, _ := s.ReadSequence()
	result.Resolved = s.ResolveLiveSlotWith(data, func() string { return live }).Identity
	return result
}
