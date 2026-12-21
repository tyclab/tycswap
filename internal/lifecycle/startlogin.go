//go:build linux

package lifecycle

import "github.com/tyclab/tycswap/internal/store"

func SetStartLogin(s *store.Store, identifier string, allowed bool) error {
	return setMark(s, identifier, "startLogin", allowed)
}

// setMark writes the operator's boolean mark key on the account identifier
// names: true sets it, false removes it, and an unchanged mark writes nothing.
func setMark(s *store.Store, identifier, key string, allowed bool) error {
	var value *bool
	if allowed {
		value = &allowed
	}
	return writeMark(s, identifier, key, value, func(rec *record) bool { return rec.boolVal(key) == allowed })
}

// writeMark writes key as value, nil removing it, unless unchanged says the
// record already holds it.
func writeMark(s *store.Store, identifier, key string, value *bool, unchanged func(*record) bool) error {
	return s.WithRosterLocked(func(data *store.SequenceData) error {
		num, _, _, err := s.ResolveAccountFrom(data, identifier)
		if err != nil {
			return err
		}
		rec, _ := recordAt(data, num)
		if unchanged(rec) {
			return nil
		}
		if value == nil {
			rec.del(key)
		} else {
			rec.set(key, *value)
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
	for _, key := range []string{"alias", "disabled", "startLogin", "mythos", store.FableMarkKey, store.ModelsKey} {
		if src.has(key) {
			dst.set(key, src.vals[key])
		}
	}
}
