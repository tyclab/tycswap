package lifecycle

import "github.com/tyclab/tycswap/internal/store"

func SetStartLogin(s *store.Store, identifier string, allowed bool) error {
	return setMark(s, identifier, "startLogin", allowed)
}

// SetMythos records the operator's explicit word that an account runs Claude
// Mythos or does not (DESIGN A106, A136), under the roster lock like the
// start login's mark; it decides over the model catalog.
func SetMythos(s *store.Store, identifier string, allowed bool) error {
	return writeMark(s, identifier, store.MythosMarkKey, &allowed, func(rec *record) bool {
		current, set := rec.vals[store.MythosMarkKey].(bool)
		return set && current == allowed
	})
}

// ClearMythosMark removes the explicit word, so the model catalog decides
// again (DESIGN A136).
func ClearMythosMark(s *store.Store, identifier string) error {
	return writeMark(s, identifier, store.MythosMarkKey, nil, func(rec *record) bool { return !rec.has(store.MythosMarkKey) })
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
// record already holds it; a Mythos mark taken away drops a Mythos selection it
// invalidated either way.
func writeMark(s *store.Store, identifier, key string, value *bool, unchanged func(*record) bool) error {
	return s.WithRosterLocked(func(data *store.SequenceData) error {
		num, _, _, err := s.ResolveAccountFrom(data, identifier)
		if err != nil {
			return err
		}
		rec, _ := recordAt(data, num)
		if unchanged(rec) {
			if key == store.MythosMarkKey && (value == nil || !*value) {
				return s.ClearInvalidMythosSelection(data)
			}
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
		if err := s.WriteSequence(data); err != nil {
			return err
		}
		if key == store.MythosMarkKey && (value == nil || !*value) {
			return s.ClearInvalidMythosSelection(data)
		}
		return nil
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
