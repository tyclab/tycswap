//go:build linux

package lifecycle

import (
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/store"
)

// SetNoStart sets (marked) or removes the no-start mark on the OAuth account
// identifier names. The target, its kind and whether the mark already stands
// are decided from the roster as read under the store lock, before the
// organization backfill or any write, so a refused or repeated command leaves
// sequence.json byte for byte as it is.
func SetNoStart(s *store.Store, identifier string, marked bool) error {
	return s.Lock.With(func() error {
		data, err := s.SequenceForUpdate()
		if err != nil {
			return err
		}
		num, _, _, err := s.ResolveAccountFrom(data, identifier)
		if err != nil {
			return err
		}
		if rec, _ := recordAt(data, num); rec.str("kind") == "api_key" {
			return cerr.Validation("Account-%s is an API-key account; an API-key account starts no session and takes no no-start mark.", num)
		}
		if store.NoStartFrom(data, num) == marked {
			return nil
		}
		if data, err = s.MigratedSequenceForUpdateLocked(); err != nil {
			return err
		}
		rec, ok := recordAt(data, num)
		if !ok {
			return cerr.AccountNotFound("Account-%s does not exist", num)
		}
		if marked {
			rec.set(store.NoStartKey, true)
		} else {
			rec.del(store.NoStartKey)
		}
		if err := putRecord(data, num, rec); err != nil {
			return err
		}
		data.LastUpdated = timestamp(s)
		return s.WriteSequence(data)
	})
}

func accountMetadata(s *store.Store, data *store.SequenceData, email, org string) *record {
	num := s.FindAccountSlot(data, email, org)
	rec, _ := recordAt(data, num)
	return rec
}

func carryAccountMetadata(dst, src *record) {
	if src == nil {
		return
	}
	for _, key := range []string{"alias", "disabled", store.NoStartKey, "mythos", store.FableMarkKey, store.ModelsKey} {
		if src.has(key) {
			dst.set(key, src.vals[key])
		}
	}
}
