// Package store is tycswap's Agy slot registry and credential snapshot store.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/platform"
)

const KeychainService = keychain.AgyService

const defaultAuthMode = authfile.AuthMethodConsumer

var ErrUnknownAccount = errors.New("unknown account_key")

var ErrCorruptRegistry = errors.New("agy sequence.json is unreadable; refusing to overwrite it")

var fileOpts = atomicfile.Opts{FileMode: 0o600, DirMode: 0o700}

type Slot struct {
	Number, AccountKey, Email, Plan, WorkspaceName, ProjectID, Alias, Added string
	Disabled                                                                bool
	AuthMode                                                                string
}

func (s Slot) DisplayLabel() string {
	tag := s.WorkspaceName
	if tag == "" {
		tag = "personal"
	}
	return s.Email + " [" + tag + "]"
}

type Options struct {
	Root     string
	Keychain keychain.KeychainClient
	Clock    clock.Clock
	Platform platform.Platform
}

type Store struct {
	root     string
	kc       keychain.KeychainClient
	clk      clock.Clock
	platform platform.Platform
	tx       *StoreLock
}

func New(o Options) *Store {
	s := &Store{root: o.Root, kc: o.Keychain, clk: o.Clock, platform: o.Platform}
	if s.root == "" {
		s.root = authfile.StoreRoot()
	}
	if s.platform == platform.MacOS && o.Keychain == nil {
		s.platform = platform.Detect()
	}
	if s.kc == nil {
		s.kc = keychain.Security{}
	}
	if s.clk == nil {
		s.clk = clock.System{}
	}
	return s
}

func (s *Store) Root() string     { return s.root }
func (s *Store) CacheDir() string { return s.under(authfile.CacheDir()) }
func (s *Store) lockPath() string { return s.under(authfile.LockPath()) }

type StoreLock struct {
	fl       *filelock.FileLock
	store    *Store
	mu       sync.Mutex
	acquired bool
	used     bool
}

var ErrTransactionClosed = errors.New("agy store transaction is not active")

func (s *Store) Lock() *StoreLock {
	return &StoreLock{fl: filelock.New(s.lockPath(), 0), store: s}
}

func (l *StoreLock) Acquire(timeout time.Duration) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used {
		return false, ErrTransactionClosed
	}
	ok, err := l.fl.Acquire(timeout)
	if ok && err == nil {
		l.acquired, l.used = true, true
	}
	return ok, err
}

func (l *StoreLock) Store() *Store {
	view := *l.store
	view.tx = l
	return &view
}

func (l *StoreLock) Release() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.acquired {
		return nil
	}
	l.acquired = false
	return l.fl.Release()
}

func (l *StoreLock) With(fn func(*Store) error) error {
	ok, err := l.Acquire(0)
	if err != nil {
		return err
	}
	if !ok {
		return cerr.Lock("Failed to acquire lock - another instance may be running")
	}
	defer l.Release()
	return fn(l.Store())
}

func (s *Store) WithLock(fn func(*Store) error) error {
	if s.tx != nil {
		s.tx.mu.Lock()
		active := s.tx.acquired
		s.tx.mu.Unlock()
		if !active {
			return ErrTransactionClosed
		}
		return fn(s)
	}
	return s.Lock().With(fn)
}

func (s *Store) withWrite(fn func() error) error {
	if s.tx != nil {
		s.tx.mu.Lock()
		defer s.tx.mu.Unlock()
		if !s.tx.acquired {
			return ErrTransactionClosed
		}
		return fn()
	}
	return filelock.New(s.lockPath(), 0).With(fn)
}

func (s *Store) update(fn func(d *seqDoc) error) error {
	return s.withWrite(func() error {
		d, err := s.readDoc()
		if err != nil {
			return err
		}
		return fn(d)
	})
}

func (s *Store) under(p string) string {
	rel, err := filepath.Rel(authfile.StoreRoot(), p)
	if err != nil {
		rel = filepath.Base(p)
	}
	return filepath.Join(s.root, rel)
}

func (s *Store) sequencePath() string   { return s.under(authfile.SequencePath()) }
func (s *Store) credentialsDir() string { return s.under(authfile.CredentialsDir()) }

func (s *Store) timestamp() string {
	return s.clk.Now().UTC().Format("2006-01-02T15:04:05Z")
}

type seqDoc struct {
	top      object
	accounts object
}

func freshDoc() *seqDoc {
	d := &seqDoc{}
	d.top.set("accounts", json.RawMessage("{}"))
	d.top.set("activeAccountKey", json.RawMessage("null"))
	return d
}

func (s *Store) read() *seqDoc {
	d, err := s.readDoc()
	if err != nil {
		return freshDoc()
	}
	return d
}

func (s *Store) readDoc() (*seqDoc, error) {
	b, err := os.ReadFile(s.sequencePath())
	if errors.Is(err, os.ErrNotExist) {
		return freshDoc(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read agy sequence.json: %w", err)
	}
	if strings.TrimSpace(string(b)) == "" {
		return freshDoc(), nil
	}
	top, ok := parseObject(b)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrCorruptRegistry, s.sequencePath())
	}
	d := &seqDoc{top: top}
	if raw, has := top.get("accounts"); has {
		if acc, ok := parseObject(raw); ok {
			d.accounts = acc
		}
	}
	d.top.set("accounts", json.RawMessage("{}"))
	if _, has := d.top.get("activeAccountKey"); !has {
		d.top.set("activeAccountKey", json.RawMessage("null"))
	}
	return d, nil
}

func (s *Store) write(d *seqDoc) error {
	acc, err := d.accounts.MarshalJSON()
	if err != nil {
		return err
	}
	d.top.set("accounts", json.RawMessage(acc))
	d.top.set("lastUpdated", s.timestamp())
	if err := atomicfile.WriteJSON(s.sequencePath(), d.top, fileOpts); err != nil {
		return fmt.Errorf("write agy sequence.json: %w", err)
	}
	return nil
}

func isSlotNumber(n string) bool {
	if n == "" {
		return false
	}
	for i := 0; i < len(n); i++ {
		if n[i] < '0' || n[i] > '9' {
			return false
		}
	}
	return true
}

func rowKey(raw json.RawMessage) (object, string, bool) {
	row, ok := parseObject(raw)
	if !ok {
		return nil, "", false
	}
	v, has := row.get("account_key")
	if !has {
		return row, "", false
	}
	var k string
	if json.Unmarshal(v, &k) != nil {
		return row, "", false
	}
	return row, k, true
}

func slotFromRow(number string, row object) Slot {
	str := func(k string) string {
		v, _ := row.get(k)
		var out string
		_ = json.Unmarshal(v, &out)
		return out
	}
	sl := Slot{
		Number:        number,
		AccountKey:    str("account_key"),
		Email:         str("email"),
		Plan:          str("plan"),
		WorkspaceName: str("workspaceName"),
		ProjectID:     str("projectId"),
		Alias:         str("alias"),
		Added:         str("added"),
		AuthMode:      str("authMode"),
	}
	if v, has := row.get("disabled"); has {
		sl.Disabled = truthy(v)
	}
	if sl.AuthMode == "" {
		sl.AuthMode = defaultAuthMode
	}
	return sl
}

func truthy(raw json.RawMessage) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return false
}

func rowFromSlot(sl Slot) object {
	var o object
	o.set("account_key", sl.AccountKey)
	o.set("email", sl.Email)
	o.set("plan", sl.Plan)
	o.set("workspaceName", sl.WorkspaceName)
	o.set("projectId", sl.ProjectID)
	o.set("alias", sl.Alias)
	o.set("added", sl.Added)
	o.set("disabled", sl.Disabled)
	o.set("authMode", sl.AuthMode)
	return o
}

// UsesKeychain reports whether snapshots live in the macOS Keychain.
func (s *Store) UsesKeychain() bool { return s.useKeychain() }

// PurgeSlots reads sequence.json strictly so purge never removes the registry
// before every stored Keychain snapshot is accounted for.
func (s *Store) PurgeSlots() ([]Slot, error) {
	seq := s.sequencePath()
	info, err := os.Lstat(seq)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing to follow symlink %s", seq)
	}
	raw, err := os.ReadFile(seq)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return nil, fmt.Errorf("read %s: %w", seq, ErrCorruptRegistry)
	}
	var roster struct {
		Accounts map[string]struct {
			Key string `json:"account_key"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &roster); err != nil {
		return nil, fmt.Errorf("read %s: %w", seq, err)
	}
	slots := make([]Slot, 0, len(roster.Accounts))
	for num, acct := range roster.Accounts {
		if acct.Key == "" {
			return nil, fmt.Errorf("missing account_key in %s", seq)
		}
		slots = append(slots, Slot{Number: num, AccountKey: acct.Key})
	}
	return slots, nil
}

func (s *Store) Slots() []Slot {
	d := s.read()
	out := []Slot{}
	for _, f := range d.accounts {
		if !isSlotNumber(f.key) {
			continue
		}
		row, ok := parseObject(f.val)
		if !ok {
			continue
		}
		out = append(out, slotFromRow(f.key, row))
	}
	sort.SliceStable(out, func(i, j int) bool {
		return numLess(out[i].Number, out[j].Number)
	})
	return out
}

func numLess(a, b string) bool {
	a, b = trimZeros(a), trimZeros(b)
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

func trimZeros(n string) string {
	for len(n) > 1 && n[0] == '0' {
		n = n[1:]
	}
	return n
}

func (s *Store) SlotForKey(accountKey string) *Slot {
	for _, sl := range s.Slots() {
		if sl.AccountKey == accountKey {
			sl := sl
			return &sl
		}
	}
	return nil
}

func nextFreeNumber(accounts object) string {
	taken := map[int]bool{}
	for _, f := range accounts {
		if isSlotNumber(f.key) {
			if n, err := strconv.Atoi(f.key); err == nil {
				taken[n] = true
			}
		}
	}
	n := 1
	for taken[n] {
		n++
	}
	return strconv.Itoa(n)
}

type Upsert struct{ Email, Plan, WorkspaceName, ProjectID, AuthMode string }

func (s *Store) UpsertSlot(accountKey string, u Upsert) (Slot, error) {
	if u.AuthMode == "" {
		u.AuthMode = defaultAuthMode
	}
	var out Slot
	err := s.update(func(d *seqDoc) error {
		sl, err := s.upsertIn(d, accountKey, u)
		out = sl
		return err
	})
	return out, err
}

func (s *Store) upsertIn(d *seqDoc, accountKey string, u Upsert) (Slot, error) {
	for i, f := range d.accounts {
		row, k, ok := rowKey(f.val)
		if !ok || k != accountKey {
			continue
		}
		if u.Email != "" {
			row.set("email", u.Email)
		} else if _, has := row.get("email"); !has {
			row.set("email", "")
		}
		if u.Plan != "" {
			row.set("plan", u.Plan)
		} else if _, has := row.get("plan"); !has {
			row.set("plan", "")
		}
		if u.WorkspaceName != "" {
			row.set("workspaceName", u.WorkspaceName)
		}
		if u.ProjectID != "" {
			row.set("projectId", u.ProjectID)
		}
		row.set("authMode", u.AuthMode)
		raw, err := row.MarshalJSON()
		if err != nil {
			return Slot{}, err
		}
		d.accounts[i].val = raw
		if err := s.write(d); err != nil {
			return Slot{}, err
		}
		return slotFromRow(f.key, row), nil
	}

	sl := Slot{
		Number:        nextFreeNumber(d.accounts),
		AccountKey:    accountKey,
		Email:         u.Email,
		Plan:          u.Plan,
		WorkspaceName: u.WorkspaceName,
		ProjectID:     u.ProjectID,
		Added:         s.timestamp(),
		AuthMode:      u.AuthMode,
	}
	d.accounts.set(sl.Number, rowFromSlot(sl))
	if err := s.write(d); err != nil {
		return Slot{}, err
	}
	return sl, nil
}

func (s *Store) RemoveSlot(accountKey string) (bool, error) {
	removed := false
	err := s.update(func(d *seqDoc) error {
		target := -1
		for i, f := range d.accounts {
			if _, k, ok := rowKey(f.val); ok && k == accountKey {
				target = i
				break
			}
		}
		if target < 0 {
			return nil
		}
		d.accounts = append(d.accounts[:target:target], d.accounts[target+1:]...)
		if activeKey(d) == accountKey {
			d.top.set("activeAccountKey", json.RawMessage("null"))
		}
		if err := s.write(d); err != nil {
			return err
		}
		removed = true
		return s.deleteSnapshot(accountKey)
	})
	return removed, err
}

func (s *Store) Renumber(mapping map[string]string) error {
	if len(mapping) == 0 {
		return nil
	}
	return s.update(func(d *seqDoc) error {
		type located struct {
			number string
			raw    json.RawMessage
		}
		rows := map[string]located{}
		for _, f := range d.accounts {
			if _, k, ok := rowKey(f.val); ok {
				rows[k] = located{f.key, f.val}
			}
		}
		keys := make([]string, 0, len(mapping))
		seen := map[string]string{}
		for key, num := range mapping {
			if _, ok := rows[key]; !ok {
				return fmt.Errorf("%w: %s", ErrUnknownAccount, key)
			}
			if !isSlotNumber(num) {
				return fmt.Errorf("invalid slot number %q for account_key %s", num, key)
			}
			n := trimZeros(num)
			if other, dup := seen[n]; dup {
				return fmt.Errorf("slot number %s assigned to both %s and %s", num, other, key)
			}
			seen[n] = key
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool { return numLess(mapping[keys[i]], mapping[keys[j]]) })
		for _, key := range keys {
			d.accounts.del(rows[key].number)
		}
		for _, key := range keys {
			d.accounts.set(mapping[key], rows[key].raw)
		}
		return s.write(d)
	})
}

func activeKey(d *seqDoc) string {
	v, _ := d.top.get("activeAccountKey")
	var k string
	_ = json.Unmarshal(v, &k)
	return k
}

func (s *Store) SetActive(accountKey string) error {
	return s.update(func(d *seqDoc) error {
		if accountKey == "" {
			d.top.set("activeAccountKey", json.RawMessage("null"))
		} else {
			d.top.set("activeAccountKey", accountKey)
		}
		return s.write(d)
	})
}

func (s *Store) ActiveKey() string { return activeKey(s.read()) }

func (s *Store) ActiveNumber() string {
	key := s.ActiveKey()
	if key == "" {
		return ""
	}
	if sl := s.SlotForKey(key); sl != nil {
		return sl.Number
	}
	return ""
}

func (s *Store) SetAlias(accountKey, alias string) error {
	return s.mutate(accountKey, "alias", alias)
}

func (s *Store) SetDisabled(accountKey string, disabled bool) error {
	return s.mutate(accountKey, "disabled", disabled)
}

func (s *Store) mutate(accountKey, field string, value any) error {
	return s.update(func(d *seqDoc) error {
		for i, f := range d.accounts {
			row, k, ok := rowKey(f.val)
			if !ok || k != accountKey {
				continue
			}
			row.set(field, value)
			raw, err := row.MarshalJSON()
			if err != nil {
				return err
			}
			d.accounts[i].val = raw
			return s.write(d)
		}
		return nil
	})
}

var aliasRE = regexp.MustCompile(`^[a-z0-9_.-]+$`)

func ValidAlias(name string) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || isSlotNumber(n) || strings.HasPrefix(n, "-") || !aliasRE.MatchString(n) {
		return "", false
	}
	return n, true
}

func (s *Store) useKeychain() bool { return s.platform == platform.MacOS }

func (s *Store) snapshotPath(accountKey string) string {
	return filepath.Join(s.credentialsDir(), authfile.FileKey(accountKey)+".json")
}

func (s *Store) WriteSnapshot(accountKey string, payload map[string]any) error {
	return s.withWrite(func() error { return s.writeSnapshot(accountKey, payload) })
}

func (s *Store) writeSnapshot(accountKey string, payload map[string]any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return fmt.Errorf("encode agy snapshot: %w", err)
	}
	blob := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if s.useKeychain() {
		account := authfile.FileKey(accountKey)
		if keychain.FitsStdin(KeychainService, account, string(blob)) {
			if err := s.kc.Set(KeychainService, account, string(blob)); err != nil {
				return fmt.Errorf("write agy snapshot to keychain: %w", err)
			}
			if err := os.Remove(s.snapshotPath(accountKey)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove superseded agy snapshot file: %w", err)
			}
			return nil
		}
		if err := atomicfile.Write(s.snapshotPath(accountKey), blob, fileOpts); err != nil {
			return fmt.Errorf("write agy snapshot: %w", err)
		}
		_ = s.kc.Delete(KeychainService, account)
		return nil
	}
	if err := atomicfile.Write(s.snapshotPath(accountKey), blob, fileOpts); err != nil {
		return fmt.Errorf("write agy snapshot: %w", err)
	}
	return nil
}

func (s *Store) ReadSnapshot(accountKey string) map[string]any {
	if b, err := os.ReadFile(s.snapshotPath(accountKey)); err == nil {
		if data := decodeSnapshot(string(b)); data != nil || !s.useKeychain() {
			return data
		}
	} else if !s.useKeychain() {
		return nil
	}
	v, found, err := s.kc.Get(KeychainService, authfile.FileKey(accountKey))
	if err != nil || !found {
		return nil
	}
	return decodeSnapshot(v)
}

func decodeSnapshot(blob string) map[string]any {
	if blob == "" {
		return nil
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(blob), &data); err != nil {
		return nil
	}
	return data
}

func (s *Store) DeleteSnapshot(accountKey string) error {
	return s.withWrite(func() error { return s.deleteSnapshot(accountKey) })
}

func (s *Store) deleteSnapshot(accountKey string) error {
	_ = os.Remove(s.snapshotPath(accountKey))
	if s.useKeychain() {
		if err := s.kc.Delete(KeychainService, authfile.FileKey(accountKey)); err != nil {
			return fmt.Errorf("delete agy snapshot from keychain: %w", err)
		}
	}
	return nil
}

type field struct {
	key string
	val json.RawMessage
}

type object []field

func parseObject(b []byte) (object, bool) {
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false
	}
	o := object{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		k, ok := tok.(string)
		if !ok {
			return nil, false
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, false
		}
		o.set(k, v)
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, false
	}
	if _, err := dec.Token(); err == nil {
		return nil, false
	}
	return o, true
}

func (o object) get(k string) (json.RawMessage, bool) {
	for _, f := range o {
		if f.key == k {
			return f.val, true
		}
	}
	return nil, false
}

func (o *object) set(k string, v any) {
	raw, ok := v.(json.RawMessage)
	if !ok {
		var err error
		raw, err = marshalCompact(v)
		if err != nil {
			raw = json.RawMessage("null")
		}
	}
	for i := range *o {
		if (*o)[i].key == k {
			(*o)[i].val = raw
			return
		}
	}
	*o = append(*o, field{k, raw})
}

func (o *object) del(k string) {
	for i := range *o {
		if (*o)[i].key == k {
			*o = append((*o)[:i:i], (*o)[i+1:]...)
			return
		}
	}
}

func (o object) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, err := marshalCompact(f.key)
		if err != nil {
			return nil, err
		}
		buf.Write(k)
		buf.WriteByte(':')
		if len(f.val) == 0 {
			buf.WriteString("null")
		} else {
			buf.Write(f.val)
		}
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func marshalCompact(v any) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return json.RawMessage(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}
