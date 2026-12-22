//go:build linux

// State file read/mutate, cooldown gate, and the quarantine lifecycle.
//
// Implements autoswitch_state.json + .autoswitch_state.lock,
// read-modify-write under the lock, schemaVersion=1, non-dict → {}, cooldown, and quarantine trigger/clear/persistence. Every mutation
// goes through mutateState under the state lock; mutateState is never called
// while another lock is held.

package autoswitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
)

// StatePath is the persisted cooldown/quarantine state file path under a backup
// dir (<backupDir>/autoswitch_state.json), for the engine and every reader.
func StatePath(backupDir string) string {
	return filepath.Join(backupDir, StateFilename)
}

// readStateFile reads and JSON-parses the state file at statePath, swallowing
// any read/parse error and a non-object top level → {}. Lock-free, as
// the engine's own read at tick start is. Both the engine's readState and
// ReadQuarantineEntries funnel through this one tolerant read.
func readStateFile(statePath string) map[string]any {
	state, err := loadStateFile(statePath)
	if err != nil {
		return map[string]any{}
	}
	return state
}

// loadStateFile is readStateFile that says why it could not read a file there is.
func loadStateFile(statePath string) (map[string]any, error) {
	data, err := os.ReadFile(statePath)
	if os.IsNotExist(err) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", statePath, err)
	}
	state, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s holds no JSON object", statePath)
	}
	return state, nil
}

// readState reads the state file, swallowing any read/parse error and a
// non-object top level → {}.
func (e *Engine) readState() map[string]any {
	return readStateFile(e.statePath)
}

// QuarantineEntry is one quarantined slot as the state file records it
// (quarantine): the email the slot held, the reason, and when, as the RFC3339
// stamp the engine wrote ("" when the entry carries none).
type QuarantineEntry struct {
	Email  string
	Reason string
	At     string
}

// ReadQuarantineEntries returns the quarantined slots recorded in the state
// file at statePath, slot number → entry. Tolerant like readState (missing
// file / parse error / non-object top level → empty map) and lock-free,
// matching the engine's own readState at tick start. Every key of the
// "quarantine" object is reported, mirroring quarantinedSet, so the reader
// and the engine's exclusion set agree; a non-object entry yields a zero
// QuarantineEntry.
func ReadQuarantineEntries(statePath string) map[string]QuarantineEntry {
	out := map[string]QuarantineEntry{}
	q, ok := readStateFile(statePath)["quarantine"].(map[string]any)
	if !ok {
		return out
	}
	for num, raw := range q {
		var e QuarantineEntry
		if entry, ok := raw.(map[string]any); ok {
			e.Email, _ = entry["email"].(string)
			e.Reason, _ = entry["reason"].(string)
			e.At, _ = entry["at"].(string)
		}
		out[num] = e
	}
	return out
}

// ReadQuarantineFingerprints is each quarantine entry's refresh-token
// fingerprint, nil for an entry without one; ok is false when the file cannot
// be read or parsed in the quarantine's shape.
func ReadQuarantineFingerprints(statePath string) (map[string]*string, bool) {
	var state struct {
		Quarantine map[string]struct {
			Fingerprint *string `json:"refreshTokenFingerprint"`
		} `json:"quarantine"`
	}
	raw, err := os.ReadFile(statePath)
	if err != nil || json.Unmarshal(raw, &state) != nil {
		return nil, false
	}
	out := make(map[string]*string, len(state.Quarantine))
	for num, entry := range state.Quarantine {
		out[num] = entry.Fingerprint
	}
	return out, true
}

// writeState atomically writes the state file (indent 2, 0600/0700), matching
// atomic_write_json.
func (e *Engine) writeState(state map[string]any) error {
	return atomicfile.WriteJSON(e.statePath, state, atomicfile.Opts{})
}

// mutateState read-modify-writes the state file under its lock and returns the
// new state. schemaVersion is always stamped before the mutator runs.
func (e *Engine) mutateState(mutator func(state map[string]any)) (map[string]any, error) {
	lock := filelock.New(e.lockPath, 0)
	var result map[string]any
	err := lock.With(func() error {
		state := e.readState()
		state["schemaVersion"] = StateSchemaVersion
		mutator(state)
		if err := e.writeState(state); err != nil {
			return err
		}
		result = state
		return nil
	})
	return result, err
}

// activeMemory is the live slot's failover count and idle-hold start, kept in
// the state file so separate `auto --once` runs count like one loop.
type activeMemory struct {
	Number         string
	UnhealthyTicks int
	IdleHoldSince  *float64
}

// activeMemoryOf reads state["active"] for number; another slot's or a
// malformed object reads as no memory.
func activeMemoryOf(state map[string]any, number string) activeMemory {
	raw, ok := state["active"].(map[string]any)
	if !ok {
		return activeMemory{}
	}
	if n, ok := raw["number"].(string); !ok || n != number {
		return activeMemory{}
	}
	m := activeMemory{Number: number}
	if n, ok := numOfAny(raw["unhealthyTicks"]); ok && n >= 0 && n <= math.MaxInt32 {
		m.UnhealthyTicks = int(n)
	}
	if since, ok := numOfAny(raw["idleHoldSince"]); ok {
		m.IdleHoldSince = &since
	}
	return m
}

// saveActiveMemory applies step to number's persisted memory under the state
// lock, so engines ticking at once each add their own strike. A dry run steps
// a fresh read and writes nothing: it reports what a real tick would do now.
func (e *Engine) saveActiveMemory(number string, step func(m *activeMemory)) (activeMemory, error) {
	next := func(state map[string]any) activeMemory {
		m := activeMemoryOf(state, number)
		m.Number = number
		step(&m)
		return m
	}
	if e.dryRun {
		return next(e.readState()), nil
	}
	var m activeMemory
	_, err := e.mutateState(func(state map[string]any) {
		m = next(state)
		var since any
		if m.IdleHoldSince != nil {
			since = *m.IdleHoldSince
		}
		state["active"] = map[string]any{"number": m.Number, "unhealthyTicks": m.UnhealthyTicks, "idleHoldSince": since}
	})
	return m, err
}

func clearActiveMemory(state map[string]any) { delete(state, "active") }

// inCooldown reports whether the last real switch is within cooldown_seconds. A missing / non-numeric lastSwitchAt is not a cooldown.
func (e *Engine) inCooldown(state map[string]any) bool {
	last, ok := numOfAny(state["lastSwitchAt"])
	if !ok {
		return false
	}
	return (e.nowSeconds() - last) < e.currentSettings().CooldownSeconds
}

// byHand is lastSwitchBy for a switch made by hand.
const byHand = "hand"

// cooldownHold reports whether a recent switch holds back a tick of trigger,
// and the event's detail. A switch by hand holds every trigger and names
// itself; the engine's own and start's switch hold heldByCooldown's.
func (e *Engine) cooldownHold(trigger string, state map[string]any) (detail string, held bool) {
	if !e.inCooldown(state) {
		return "", false
	}
	if by, _ := state["lastSwitchBy"].(string); by != byHand {
		return "", heldByCooldown(trigger)
	}
	to, _ := state["lastSwitchTo"].(string)
	last, _ := numOfAny(state["lastSwitchAt"])
	left := math.Ceil(e.currentSettings().CooldownSeconds - (e.nowSeconds() - last))
	return fmt.Sprintf("switched by hand to account %s; held for another %.0fs", to, left), true
}

// HandSelection returns the account last selected by hand and its current hold.
// An unreadable stamp imposes no hold. The marker records that the warning
// was logged, even when the next observer runs in a different process.
// Pass nil for a read-only preview.
func HandSelection(statePath string, clk clock.Clock, set settings.AutoSwitchSettings, warn func(error)) (number, hold string) {
	number, hold, readErr := readHandSelection(statePath, clk, set)
	if warn == nil {
		return number, hold
	}
	marker := statePath + ".warned"
	_, markerErr := os.Lstat(marker)
	if readErr == nil && os.IsNotExist(markerErr) || readErr != nil && markerErr == nil {
		return number, hold
	}
	// Serialize episode changes with a hand switch. A successful stamp or an
	// observed recovery rearms the warning. Never gate a move on diagnostics.
	_ = filelock.New(stateLockPath(statePath), 0).With(func() error {
		number, hold, readErr = readHandSelection(statePath, clk, set)
		if readErr == nil {
			return os.Remove(marker)
		}
		f, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			warn(readErr)
		}
		return err
	})
	return number, hold
}

func readHandSelection(statePath string, clk clock.Clock, set settings.AutoSwitchSettings) (number, hold string, err error) {
	raw, err := os.ReadFile(statePath)
	if os.IsNotExist(err) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	var state map[string]any
	if err := json.Unmarshal(raw, &state); err != nil {
		return "", "", err
	}
	if state == nil {
		return "", "", fmt.Errorf("expected a JSON object")
	}
	number, _ = state["lastSwitchTo"].(string)
	by, _ := state["lastSwitchBy"].(string)
	if by != byHand || number == "" {
		return "", "", fmt.Errorf("missing hand selection")
	}
	if _, ok := numOfAny(state["lastSwitchAt"]); !ok {
		return "", "", fmt.Errorf("missing hand selection time")
	}
	e := &Engine{clk: clk}
	e.settings.Store(&set)
	hold, _ = e.cooldownHold("failover", state)
	return number, hold, nil
}

// stateLockPath is the state file's lock, beside it.
func stateLockPath(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), ".autoswitch_state.lock")
}

// stampSwitch records a switch onto number at at: the stamp the cooldown
// reads. A switch by hand is marked as one; the engine's own and start's
// clear the mark. The failover memory starts over.
func stampSwitch(state map[string]any, number string, at float64, hand bool) {
	state["schemaVersion"] = StateSchemaVersion
	state["lastSwitchAt"], state["lastSwitchTo"] = at, number
	if hand {
		state["lastSwitchBy"] = byHand
	} else {
		delete(state, "lastSwitchBy")
	}
	clearActiveMemory(state)
}

// HandSwitch runs a switch made by hand, switchFn, which returns the slot it
// made active ("" for none), under the state lock the engine's own switches
// hold, and stamps it as they are stamped, marked as by hand: the engine then
// makes no switch for autoswitch.cooldownSeconds after it, whatever the
// trigger. switchFn's error comes back as is; a stamp that
// cannot be written goes to warn, since the switch stands.
func HandSwitch(statePath string, clk clock.Clock, warn func(error), switchFn func() (string, error)) error {
	_, err := stampedSwitch(statePath, clk, nil, warn, switchFn)
	return err
}

// EngineSwitch is HandSwitch for a switch the engine makes outside a tick,
// off a dead live Fable login: stamped as the engine's own. A
// switch by hand within s's cooldown holds it as it holds a tick:
// switchFn does not run and held names why.
func EngineSwitch(statePath string, clk clock.Clock, s settings.AutoSwitchSettings, warn func(error), switchFn func() (string, error)) (held string, err error) {
	return stampedSwitch(statePath, clk, &s, warn, switchFn)
}

// stampedSwitch runs switchFn under the state lock and stamps the slot it
// made active: by hand without engine settings, as the engine's with them.
func stampedSwitch(statePath string, clk clock.Clock, engine *settings.AutoSwitchSettings, warn func(error), switchFn func() (string, error)) (held string, err error) {
	var switchErr error
	err = filelock.New(stateLockPath(statePath), 0).With(func() error {
		state := readStateFile(statePath)
		if engine != nil {
			e := &Engine{clk: clk}
			e.settings.Store(engine)
			if detail, hold := e.cooldownHold("failover", state); hold {
				held = detail
				return nil
			}
		}
		var slot string
		if slot, switchErr = switchFn(); switchErr != nil || slot == "" {
			return nil
		}
		state = readStateFile(statePath)
		stampSwitch(state, slot, clock.Seconds(clk), engine == nil)
		if err := atomicfile.WriteJSON(statePath, state, atomicfile.Opts{}); err == nil {
			_ = os.Remove(statePath + ".warned")
		} else if warn != nil {
			warn(err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return held, switchErr
}

// quarantinedSet builds the set of quarantined slot numbers from a state map.
func quarantinedSet(state map[string]any) map[string]bool {
	out := map[string]bool{}
	q, ok := state["quarantine"].(map[string]any)
	if !ok {
		return out
	}
	for num := range q {
		out[num] = true
	}
	return out
}

// quarantine records a slot's dead/mismatched credential and emits the event. The fingerprint is the credential's refresh-token hash, or nil.
func (e *Engine) quarantine(number, email, reason string) error {
	return e.recordQuarantine(number, email, reason, e.sw.ReadAccountCredentials(number, email))
}

// Quarantine records number's dead login, creds, in the state file at
// statePath as a tick does and emits the event: for a refresh made outside a
// tick.
func Quarantine(statePath string, clk clock.Clock, number, email, reason, creds string, emit func(Event)) error {
	e := &Engine{statePath: statePath, lockPath: stateLockPath(statePath), clk: clk, onEvent: emit}
	return e.recordQuarantine(number, email, reason, creds)
}

func (e *Engine) recordQuarantine(number, email, reason, creds string) error {
	var fingerprint *string
	if creds != "" {
		fingerprint = oauth.CredentialFingerprint(creds)
	}
	at := e.nowISO()
	_, err := e.mutateState(func(state map[string]any) {
		q, ok := state["quarantine"].(map[string]any)
		if !ok {
			q = map[string]any{}
			state["quarantine"] = q
		}
		entry := map[string]any{
			"email":  email,
			"reason": reason,
			"at":     at,
		}
		if fingerprint != nil {
			entry["refreshTokenFingerprint"] = *fingerprint
		} else {
			entry["refreshTokenFingerprint"] = nil
		}
		q[number] = entry
	})
	if err != nil {
		return err
	}
	e.emit(QuarantineEvent{Ts: e.nowISO(), Number: number, Email: email, Reason: reason})
	return nil
}

// IdentityConflict is the reason of an entry whose login answers as another
// account: a sign-in does not settle it, a real tick does.
const IdentityConflict = "identity-conflict"

// ClearRejection removes number's entry from the state file at statePath once a
// new login of it is stored, an identity conflict excepted. Without such an
// entry it takes no lock and writes nothing. The caller holds no lock: a tick
// takes the roster lock inside the state lock.
func ClearRejection(statePath, number string) error {
	if !holdsRejection(readStateFile(statePath), number) {
		return nil
	}
	return filelock.New(stateLockPath(statePath), 0).With(func() error { return ClearRejectionLocked(statePath, number) })
}

// ClearRejectionLocked is ClearRejection for a caller that holds the state lock.
func ClearRejectionLocked(statePath, number string) error {
	state := readStateFile(statePath)
	if !holdsRejection(state, number) {
		return nil
	}
	delete(state["quarantine"].(map[string]any), number)
	return atomicfile.WriteJSON(statePath, state, atomicfile.Opts{})
}

func holdsRejection(state map[string]any, number string) bool {
	q, _ := state["quarantine"].(map[string]any)
	entry, held := q[number]
	e, _ := entry.(map[string]any)
	return held && e["reason"] != IdentityConflict
}

type releaseRec struct {
	number string
	email  string
	reason string
}

// recoveredQuarantines is the quarantine entries whose credential was replaced
// (email changed / slot re-added → "account-replaced", or a changed
// refresh-token fingerprint → "credentials-replaced").
func (e *Engine) recoveredQuarantines(state map[string]any) []releaseRec {
	q, _ := state["quarantine"].(map[string]any)
	var toRelease []releaseRec
	for _, number := range sortNumeric(mapKeys(q)) {
		entry, _ := q[number].(map[string]any)
		wantEmail, _ := entry["email"].(string)
		emailNow := e.sw.AccountEmail(number)
		if emailNow == "" || emailNow != wantEmail {
			toRelease = append(toRelease, releaseRec{number, wantEmail, "account-replaced"})
			continue
		}
		creds := e.sw.ReadAccountCredentials(number, emailNow)
		var fingerprint *string
		if creds != "" {
			fingerprint = oauth.CredentialFingerprint(creds)
		}
		if !fpEqual(fingerprint, entry["refreshTokenFingerprint"]) {
			toRelease = append(toRelease, releaseRec{number, emailNow, "credentials-replaced"})
		}
	}
	return toRelease
}

// releaseQuarantines drops the entries of toRelease and emits an
// UnquarantineEvent per release. Real ticks only.
func (e *Engine) releaseQuarantines(state map[string]any, toRelease []releaseRec) (map[string]any, error) {
	if len(toRelease) == 0 {
		return state, nil
	}
	newState, err := e.mutateState(func(s map[string]any) {
		sq, ok := s["quarantine"].(map[string]any)
		if !ok {
			return
		}
		for _, r := range toRelease {
			delete(sq, r.number)
		}
	})
	if err != nil {
		return state, err
	}
	for _, r := range toRelease {
		e.emit(UnquarantineEvent{Ts: e.nowISO(), Number: r.number, Email: r.email, Reason: r.reason})
	}
	return newState, nil
}

// numOfAny extracts a float64 from a JSON-decoded numeric value (float64 or
// json.Number), reporting ok=false for anything else (mirrors Python's
// isinstance(x, (int, float)) guards, minus the bool edge case).
func numOfAny(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		if err != nil {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

// fpEqual compares a computed fingerprint (nil = none) against a stored JSON
// value (a string or null), matching Python's `fingerprint != entry.get(...)`.
func fpEqual(fp *string, raw any) bool {
	if fp == nil {
		return raw == nil
	}
	s, ok := raw.(string)
	return ok && s == *fp
}

func mapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
