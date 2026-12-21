//go:build linux

package store

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/slotkey"
)

// SequenceMigrated returns sequence.json after ensuring the org-field backfill
// has run: if any record lacks the organizationUuid key it fires
// migrateOrgFields once and re-reads.
//
// Its read is CLASSIFIED rather than ReadSequence's collapsing one,
// because the backfill is a write to sequence.json: a file that is present but
// is no roster — bytes that do not parse, or bytes that cannot be read at all —
// is corruption, and every operation that begins by running the backfill must
// refuse with the actionable ConfigError rather than surface the raw OS error of
// this read or migrate what it could not read. Absence keeps Python's
// None — no file, nothing to migrate — so the display-only callers that read a
// nil roster as "no accounts yet" are unaffected, as are the callers that
// discard the error entirely.
func (s *Store) SequenceMigrated() (*SequenceData, error) {
	data, err := s.classifiedRoster()
	if err != nil || data == nil {
		return nil, err
	}
	if s.noBackfill || !needsOrgBackfill(data) {
		return data, nil
	}
	var migrated *SequenceData
	err = s.Lock.With(func() error {
		var err error
		migrated, err = s.sequenceMigratedLocked()
		return err
	})
	return migrated, err
}

// WithoutBackfill is the store a display-only read uses (the menu's header):
// SequenceMigrated gives the roster as read, without the backfill, which
// writes sequence.json under the store lock.
func (s *Store) WithoutBackfill() *Store {
	clone := *s
	clone.noBackfill = true
	if clone.group != "" {
		clone.Creds = &profileCredentials{Store: clone.sharedCreds, owner: &clone}
	}
	return &clone
}

// sequenceMigratedLocked re-reads after acquisition; callers own s.Lock.
func (s *Store) sequenceMigratedLocked() (*SequenceData, error) {
	data, err := s.classifiedRoster()
	if err != nil || data == nil || !needsOrgBackfill(data) {
		return data, err
	}
	if err := s.migrateOrgFieldsLocked(); err != nil {
		return nil, err
	}
	return s.classifiedRoster()
}

// Key presence, not value: "" is migrated, the literal null is missing.
func needsOrgBackfill(data *SequenceData) bool {
	for _, raw := range data.Accounts {
		var probe map[string]json.RawMessage
		if json.Unmarshal(raw, &probe) == nil {
			if _, ok := probe["organizationUuid"]; !ok {
				return true
			}
		}
	}
	return false
}

// migrateOrgFields backfills organizationUuid/organizationName on every record
// missing organizationUuid. The active account (email
// matches the live ~/.claude.json) is filled from the live config
// (authoritative); every other slot is filled from its own backup config, with
// both fields defaulting to "" on any absence or parse failure. The migration
// is per-field-presence: a record already carrying organizationUuid (even "")
// is skipped. Writes back only if something changed.
//
// It ends in a WriteSequence, so its own read is classified even
// though SequenceMigrated has already classified once: a roster that goes
// unreadable between the two reads must refuse, not migrate what it could not
// read and not hand back a raw OS error.
func (s *Store) migrateOrgFields() error {
	return s.Lock.With(s.migrateOrgFieldsLocked)
}

func (s *Store) migrateOrgFieldsLocked() error {
	data, err := s.classifiedRoster()
	if err != nil {
		return err
	}
	if data == nil {
		return nil
	}
	updated, err := s.fillOrgFields(data)
	if err != nil {
		return err
	}
	if updated {
		data.LastUpdated = s.timestamp()
		return s.WriteSequence(data)
	}
	return nil
}

// BackfilledSnapshot is the roster as one classified read with the
// organization fields the backfill would write filled in memory only: an
// export reads it and never writes sequence.json. Absence is (nil, nil).
func (s *Store) BackfilledSnapshot() (*SequenceData, error) {
	data, err := s.classifiedRoster()
	if err != nil || data == nil {
		return data, err
	}
	if _, err := s.fillOrgFields(data); err != nil {
		return nil, err
	}
	return data, nil
}

// fillOrgFields fills organizationUuid/organizationName on every record of
// data missing organizationUuid and reports whether it filled any.
func (s *Store) fillOrgFields(data *SequenceData) (bool, error) {
	liveEmail, liveOrgUUID, liveOrgName := s.liveOAuthAccount()

	updated := false
	for num, raw := range data.Accounts {
		var probe map[string]json.RawMessage
		if json.Unmarshal(raw, &probe) == nil {
			if _, ok := probe["organizationUuid"]; ok {
				continue // already migrated (per-presence, not per-value)
			}
		}
		rec := decodeRecord(raw)
		email := strField(rec, "email")

		if email == liveEmail && liveEmail != "" {
			rec["organizationUuid"] = liveOrgUUID
			rec["organizationName"] = liveOrgName
		} else {
			orgUUID, orgName := "", ""
			configText, _ := s.ReadAccountConfig(num, email)
			if configText != "" {
				var cfg map[string]any
				if json.Unmarshal([]byte(configText), &cfg) == nil {
					oauth, _ := cfg["oauthAccount"].(map[string]any)
					orgUUID = strOrEmpty(oauth["organizationUuid"])
					orgName = strOrEmpty(oauth["organizationName"])
				}
			}
			rec["organizationUuid"] = orgUUID
			rec["organizationName"] = orgName
		}

		nb, err := encodeRecord(rec)
		if err != nil {
			return false, err
		}
		data.Accounts[num] = nb
		updated = true
	}
	return updated, nil
}

// liveOAuthAccount reads (email, organizationUuid, organizationName) from the
// live ~/.claude.json oauthAccount, swallowing every failure to blanks (Python
// _migrate_org_fields' try/except: pass). null org fields coerce to "".
func (s *Store) liveOAuthAccount() (email, orgUUID, orgName string) {
	raw, err := os.ReadFile(s.GlobalConfigPath())
	if err != nil {
		return "", "", ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return "", "", ""
	}
	oauth, _ := m["oauthAccount"].(map[string]any)
	return strOrEmpty(oauth["emailAddress"]),
		strOrEmpty(oauth["organizationUuid"]),
		strOrEmpty(oauth["organizationName"])
}

// A record without organizationUuid compares equal to "".
func (s *Store) FindAccountSlot(data *SequenceData, email, orgUUID string) string {
	if data == nil {
		return ""
	}
	for _, num := range sortedSlotKeys(data) {
		rec := decodeRecord(data.Accounts[num])
		if strField(rec, "email") == email && strField(rec, "organizationUuid") == orgUUID {
			return num
		}
	}
	return ""
}

// AccountExists reports whether an account with the composite identity is
// managed.
func (s *Store) AccountExists(email, orgUUID string) bool {
	data, _ := s.ReadSequence()
	return s.FindAccountSlot(data, email, orgUUID) != ""
}

func (s *Store) ResolveAccount(identifier string) (num, email, orgUUID string, err error) {
	data, err := s.SequenceMigrated()
	if err != nil {
		return "", "", "", err
	}
	return s.ResolveAccountFrom(data, identifier)
}

// ResolveAccountFrom resolves against the caller's roster without I/O or locking.
func (s *Store) ResolveAccountFrom(data *SequenceData, identifier string) (num, email, orgUUID string, err error) {
	num, err = resolveIdentifier(data, identifier)
	if err != nil {
		return "", "", "", err
	}
	if num == "" {
		return "", "", "", cerr.AccountNotFound("No account found with identifier: %s", identifier)
	}
	rec, ok := recordFor(data, num)
	if !ok {
		return "", "", "", cerr.AccountNotFound("Account-%s does not exist", num)
	}
	return num, strField(rec, "email"), strField(rec, "organizationUuid"), nil
}

// Precedence number → alias → email: digits always win, even over an alias; several email matches are a ConfigError.
func resolveIdentifier(data *SequenceData, identifier string) (string, error) {
	if isDigits(identifier) {
		return identifier, nil
	}
	if data == nil {
		return "", nil
	}
	if a := findAccountByAlias(data, identifier); a != "" {
		return a, nil
	}
	var matches []string
	for _, num := range sortedSlotKeys(data) {
		if strField(decodeRecord(data.Accounts[num]), "email") == identifier {
			matches = append(matches, num)
		}
	}
	switch len(matches) {
	case 0:
		return "", nil
	case 1:
		return matches[0], nil
	default:
		details := ""
		for i, num := range matches {
			tag := strField(decodeRecord(data.Accounts[num]), "organizationName")
			if tag == "" {
				tag = "personal"
			}
			if i > 0 {
				details += ", "
			}
			details += num + " [" + tag + "]"
		}
		return "", cerr.Config(
			"Email '%s' is ambiguous — matches accounts: %s. Use account number instead (e.g., tycswap --switch-to 1).",
			identifier, details)
	}
}

// findAccountByAlias returns the slot whose alias matches case-insensitively, or
// "". An empty alias never matches (aliasless records store no
// alias key, so an empty query must not match the first one).
func findAccountByAlias(data *SequenceData, alias string) string {
	if alias == "" || data == nil {
		return ""
	}
	want := strings.ToLower(alias)
	for _, num := range sortedSlotKeys(data) {
		if strings.ToLower(strField(decodeRecord(data.Accounts[num]), "alias")) == want {
			return num
		}
	}
	return ""
}

// aliasInUse returns the slot already using alias, other than excludeNum, or "".
func (s *Store) aliasInUse(data *SequenceData, alias, excludeNum string) string {
	num := findAccountByAlias(data, alias)
	if num != "" && num == excludeNum {
		return ""
	}
	return num
}

func (s *Store) AliasInUse(data *SequenceData, alias, excludeNum string) string {
	return s.aliasInUse(data, alias, excludeNum)
}

// GetCurrentAccount is the live config's identity; a Fable scope has none,
// since every session writes its own account to the shared ~/.claude.json.
func (s *Store) GetCurrentAccount() (email, orgUUID string, ok bool) {
	if s.fable {
		return "", "", false
	}
	return s.configIdentity(s.GlobalConfigPath())
}

// HasLiveLogin reports whether ~/.claude.json carries any live identity, or
// on a Fable scope whether the Fable store holds a login.
func (s *Store) HasLiveLogin() bool {
	if s.fable {
		live, err := s.Creds.ReadActive()
		return err == nil && live != ""
	}
	_, _, ok := s.GetCurrentAccount()
	return ok
}

// CurrentAccountNumber is ResolveLiveSlot's slot, or nil when there is no live
// login or it is unmanaged (Python's current_account_number: deliberately no
// fallback to the recorded activeAccountNumber).
func (s *Store) CurrentAccountNumber() *string {
	data, _ := s.ReadSequence()
	ls := s.ResolveLiveSlot(data)
	if ls.Slot == "" {
		return nil
	}
	return &ls.Slot
}

// AccountKindFor returns "api_key" iff the slot's record carries kind ==
// "api_key", else "oauth" (missing record / setup-tokens read as oauth;
// Python's _account_kind).
func (s *Store) AccountKindFor(num string) string {
	if m := s.memo; m != nil && m.roster != nil {
		return kindFrom(m.roster(), num)
	}
	data, _ := s.ReadSequence()
	return kindFrom(data, num)
}

func kindFrom(data *SequenceData, num string) string {
	rec, ok := recordFor(data, num)
	if ok && strField(rec, "kind") == "api_key" {
		return "api_key"
	}
	return "oauth"
}

// AccountBaseURL returns the base URL an API-key account carries,
// "" when the slot has none. Only an api_key record's baseUrl counts: the key
// is sent there instead of to Anthropic. The value is returned as stored; the
// switch validates it before writing it anywhere.
func (s *Store) AccountBaseURL(num string) string {
	data, _ := s.ReadSequence()
	return BaseURLFrom(data, num)
}

// BaseURLFrom is AccountBaseURL over already-loaded sequence data.
func BaseURLFrom(data *SequenceData, num string) string {
	rec, ok := recordFor(data, num)
	if !ok || strField(rec, "kind") != "api_key" {
		return ""
	}
	return strField(rec, "baseUrl")
}

// AccountNameFrom identifies the login in an operator prompt from the same
// roster snapshot used to choose it. A shared email needs its slot as well.
func AccountNameFrom(data *SequenceData, number string) string {
	rec, _ := recordFor(data, number)
	if alias := strField(rec, "alias"); alias != "" {
		return alias
	}
	email := strField(rec, "email")
	if email == "" {
		return "Account-" + number
	}
	if resolved, err := resolveIdentifier(data, email); err != nil || resolved != number {
		return email + " (Account-" + number + ")"
	}
	return email
}

func (s *Store) AccountEmail(num string) string {
	data, _ := s.ReadSequence()
	rec, _ := recordFor(data, num)
	return strField(rec, "email")
}

// AccountIdentity returns {"email", "organizationUuid", "uuid"} for a slot, with
// org and uuid coerced to "" / trimmed.
func (s *Store) AccountIdentity(num string) map[string]string {
	data, _ := s.ReadSequence()
	rec, _ := recordFor(data, num)
	return map[string]string{
		"email":            strField(rec, "email"),
		"organizationUuid": strField(rec, "organizationUuid"),
		"uuid":             strings.TrimSpace(strField(rec, "uuid")),
	}
}

// StartLoginFrom reports the operator's startup mark from an already-loaded roster.
func StartLoginFrom(data *SequenceData, num string) bool {
	rec, ok := recordFor(data, num)
	if !ok {
		return false
	}
	marked, _ := rec["startLogin"].(bool)
	return marked
}

// NoStartKey is the owner's no-start mark on a roster entry: an OAuth account
// carrying it true starts no session.
const NoStartKey = "noStart"

// legacyStartKey is the start mark of earlier versions, read only to convert a
// roster that still carries it.
const legacyStartKey = "startLogin"

// NoStartFrom reports whether an OAuth account carries the no-start mark. A
// mark on an API-key account means nothing.
func NoStartFrom(data *SequenceData, num string) bool {
	rec, ok := recordFor(data, num)
	if !ok || strField(rec, "kind") == "api_key" {
		return false
	}
	marked, _ := rec[NoStartKey].(bool)
	return marked
}

// IsStartAccountFrom is the one answer to "is this a start account": an OAuth
// account in the roster without the no-start mark.
func IsStartAccountFrom(data *SequenceData, num string) bool {
	rec, ok := recordFor(data, num)
	if !ok || strField(rec, "kind") == "api_key" {
		return false
	}
	marked, _ := rec[NoStartKey].(bool)
	return !marked
}

// NoStartNumbers are the marked accounts in sequence order.
func NoStartNumbers(data *SequenceData) []string {
	if data == nil {
		return nil
	}
	var out []string
	for _, n := range data.Sequence {
		if num := strconv.Itoa(n); NoStartFrom(data, num) {
			out = append(out, num)
		}
	}
	return out
}

// convertStartMarks reads a roster of an earlier version in its converted
// form. Marks on API-key accounts are left out first; then, where no OAuth
// account carries a true no-start mark and at least one carries a true start
// mark, every other OAuth account is given the no-start mark, and the accounts
// that carried the start mark are kept for the log line of the next write.
// In every other roster the start mark means nothing.
func convertStartMarks(data *SequenceData) {
	if data == nil {
		return
	}
	data.converted = true
	if !carriesStartMark(data) {
		return
	}
	var started []string
	for num, raw := range data.Accounts {
		rec := decodeRecord(raw)
		if strField(rec, "kind") == "api_key" {
			continue
		}
		if marked, _ := rec[NoStartKey].(bool); marked {
			return
		}
		if allowed, _ := rec[legacyStartKey].(bool); allowed {
			started = append(started, num)
		}
	}
	if len(started) == 0 {
		return
	}
	inverted := false
	for num, raw := range data.Accounts {
		rec := decodeRecord(raw)
		if strField(rec, "kind") == "api_key" {
			continue
		}
		if allowed, _ := rec[legacyStartKey].(bool); !allowed {
			data.Accounts[num] = editRecord(raw, "", NoStartKey)
			inverted = true
		}
	}
	if inverted {
		data.startMarks = slotkey.Sorted(started)
	}
}

// dropStartMarks is the converted roster as the next write writes it: no
// entry keeps a start mark. It returns the accounts that carried one, where
// the conversion turned them round, for the one log line. A roster that was
// read is already converted, and a mark its writer removed stays removed.
func dropStartMarks(data *SequenceData) []string {
	if data == nil {
		return nil
	}
	if !data.converted {
		convertStartMarks(data)
	}
	if carriesStartMark(data) {
		for num, raw := range data.Accounts {
			data.Accounts[num] = editRecord(raw, legacyStartKey, "")
		}
	}
	started := data.startMarks
	data.startMarks = nil
	return started
}

func carriesStartMark(data *SequenceData) bool {
	for _, raw := range data.Accounts {
		if bytes.Contains(raw, []byte(`"`+legacyStartKey+`"`)) {
			return true
		}
	}
	return false
}

// editRecord removes key drop and sets key mark true in one account record,
// keeping the order and bytes of every other key. A record that is no JSON
// object is returned as it is.
func editRecord(raw json.RawMessage, drop, mark string) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return raw
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	put := func(key string, val []byte) {
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		kb, _ := marshalIndent2(key)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(val)
	}
	changed, marked := false, false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return raw
		}
		key, _ := tok.(string)
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return raw
		}
		switch {
		case key == drop:
			changed = true
			continue
		case mark != "" && key == mark:
			marked = true
			if string(val) != "true" {
				val, changed = json.RawMessage("true"), true
			}
		}
		put(key, val)
	}
	if mark != "" && !marked {
		put(mark, []byte("true"))
		changed = true
	}
	if !changed {
		return raw
	}
	buf.WriteByte('}')
	return json.RawMessage(buf.Bytes())
}

// MythosCapable reports whether the account runs Claude Mythos, by the
// operator's mark or by its model catalog.
func (s *Store) MythosCapable(num string) bool {
	data, _ := s.ReadSequence()
	return s.MythosFor(data, num)
}

func (s *Store) IsStartLogin(num string) bool {
	data, _ := s.ReadSequence()
	return StartLoginFrom(data, num)
}

func (s *Store) StartLoginNumbers() []string {
	data, _ := s.ReadSequence()
	if data == nil {
		return nil
	}
	var out []string
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if StartLoginFrom(data, num) {
			out = append(out, num)
		}
	}
	return out
}

// DisabledFrom reports whether a slot is flagged out of rotation in
// already-loaded data.
func DisabledFrom(data *SequenceData, num string) bool {
	rec, ok := recordFor(data, num)
	if !ok {
		return false
	}
	d, _ := rec["disabled"].(bool)
	return d
}

// IsAccountDisabled reports whether a slot is currently held out of rotation.
func (s *Store) IsAccountDisabled(num string) bool {
	data, _ := s.ReadSequence()
	return DisabledFrom(data, num)
}

// DisabledAccountNumbers returns the disabled slots in sequence order.
func (s *Store) DisabledAccountNumbers() []string {
	data, _ := s.ReadSequence()
	if data == nil {
		return nil
	}
	var out []string
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if DisabledFrom(data, num) {
			out = append(out, num)
		}
	}
	return out
}

// AccountIsSwitchable reports whether a slot has both a non-empty stored
// credential backup and a non-empty stored config backup, tolerating stale
// sequence entries that point at a removed record.
func (s *Store) AccountIsSwitchable(num string) bool {
	if slot := s.dashboardSlot(num); slot != nil {
		return slot.switchable()
	}
	data, _ := s.ReadSequence()
	return s.accountIsSwitchable(data, num)
}

func (s *Store) accountIsSwitchable(data *SequenceData, num string) bool {
	rec, ok := recordFor(data, num)
	if !ok {
		return false
	}
	email := strField(rec, "email")
	if creds, _ := s.ReadAccountCredentials(num, email); creds == "" {
		return false
	}
	// A nonempty backup must still be readable to EOF. It can be hundreds
	// of KiB and no part of its contents is needed for this decision.
	cfg, err := os.Open(s.configBackupPath(num, email))
	if err != nil {
		return false
	}
	defer cfg.Close()
	n, err := io.Copy(io.Discard, cfg)
	return err == nil && n > 0
}

// RotationEligible is the sole owner of the automatic-rotation eligibility rule: switchable, not disabled, and not
// an API-key account. The last one is because moving onto an API key
// changes how Claude Code authenticates, which a running session does not pick
// up, so automatic selection never does it; only a person who was asked. Every
// surface that asks "may automatic selection pick this slot" must ask through
// here, so the rule can never drift between them. It does not know
// about the auto-switch engine's transient quarantine (autoswitch_state.json),
// so it is necessary but not sufficient for "the engine could pick this slot
// now".
//
// data, the caller's loaded sequence, is the only source for the disabled half;
// nil carries no disabled information, so it fails closed and returns false: a
// slot the user held out of rotation must never be picked.
func (s *Store) RotationEligible(data *SequenceData, num string) bool {
	if data == nil {
		return false
	}
	if !s.AccountIsSwitchable(num) || DisabledFrom(data, num) || s.AccountKindFor(num) == "api_key" {
		return false
	}
	return s.RotationOwnershipBlockReason(num) == ""
}

// RotationOwnershipBlockReason is "" for an account automatic rotation may
// take: unowned, or held by an idle former profile whose release was not
// already refused for the credential it holds now (RECLAIM-4).
func (s *Store) RotationOwnershipBlockReason(num string) string {
	if slot := s.dashboardSlot(num); slot != nil {
		return slot.block()
	}
	return s.rotationOwnershipBlockReason(num)
}

func (s *Store) rotationOwnershipBlockReason(num string) string {
	if err := s.ensureAccountAvailable(num); err != nil {
		if candidate, releaseErr := s.legacyReleaseCandidate(num); releaseErr == nil && candidate != nil {
			return s.heldReason(num, candidate.Credentials)
		}
		return err.Error()
	}
	return ""
}

func (s *Store) RotationBlockReasons() map[string]string {
	s = s.OneRead()
	data, _ := s.ReadSequence()
	out := map[string]string{}
	if data == nil {
		return out
	}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if DisabledFrom(data, num) || !s.AccountIsSwitchable(num) || s.AccountKindFor(num) == "api_key" {
			continue
		}
		if reason := s.RotationOwnershipBlockReason(num); reason != "" {
			out[num] = reason
		}
	}
	return out
}

// SwitchableAccountNumbers returns the rotation-eligible slots in sequence order.
func (s *Store) SwitchableAccountNumbers() []string {
	s = s.OneRead()
	data, _ := s.ReadSequence()
	if data == nil {
		return nil
	}
	var out []string
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if s.RotationEligible(data, num) {
			out = append(out, num)
		}
	}
	return out
}

// sortedSlotKeys returns the account map keys in the canonical slot-key total
// order (numerics first by value, then non-numerics lexicographically), for
// deterministic iteration where Python relied on dict insertion order.
func sortedSlotKeys(data *SequenceData) []string {
	keys := make([]string, 0, len(data.Accounts))
	for k := range data.Accounts {
		keys = append(keys, k)
	}
	return slotkey.Sorted(keys)
}
