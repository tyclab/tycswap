//go:build linux

package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/slotkey"
)

// FableState is whether the Fable store is on: it has Fable logins and holds
// one; usable unless a quarantine entry names that login. Reason says why it
// is not on or not usable.
type FableState struct {
	On     bool
	Live   LiveSlot
	Usable bool
	Reason string
}

// ForFable is s's Fable scope: the accounts' Fable logins as its backups, the
// Fable store as its live credential, and its own state file and chain record
// under <root>/fable. It shares the roster, the usage cache and the store
// lock, and touches no disk.
func (s *Store) ForFable() *Store {
	if s.fable {
		return s
	}
	clone := *s
	clone.defaultCreds = s.Creds
	if s.sharedCreds != nil {
		clone.defaultCreds = s.sharedCreds
	}
	clone.fable, clone.group, clone.sharedCreds = true, "", nil
	clone.CredentialsDir = paths.FableCredentialsDir(s.backupDir)
	clone.Creds = credstore.New(credstore.Config{
		CredentialsDir: clone.CredentialsDir,
		ActivePath:     filepath.Join(paths.FableStoreDir(s.backupDir), ccfile.CredentialsFileName),
		FileOnly:       true,
	}, s.Clk, s.Log)
	return &clone
}

// defaultScope is the default store a Fable scope was made from: the default
// login's resolution reads its backups and chain record, whatever the scope.
func (s *Store) defaultScope() *Store {
	if !s.fable {
		return s
	}
	d := *s
	d.fable, d.Creds, d.defaultCreds = false, s.defaultCreds, nil
	d.CredentialsDir = filepath.Join(s.backupDir, "credentials")
	return &d
}

// IsFable reports whether s is a Fable scope.
func (s *Store) IsFable() bool { return s.fable }

// SetupFableDirectories creates credentials-fable/, fable/ and fable/store/
// with 0700. Only writers call it: no read creates the scope.
func (s *Store) SetupFableDirectories() error {
	for _, dir := range []string{paths.FableCredentialsDir(s.backupDir), paths.FableScopeDir(s.backupDir), paths.FableStoreDir(s.backupDir)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// SnapshotFableStore records the files a Fable start's preparation writes —
// the live login, its chain record, the parking marker and the recovered
// readers — and returns what puts them back as they were. Called under the
// Fable store's locks.
func (s *Store) SnapshotFableStore() (func() error, error) {
	f := s.ForFable()
	files := []string{filepath.Join(paths.FableStoreDir(f.backupDir), ".credentials.json"), f.liveLineagePath(),
		filepath.Join(paths.FableScopeDir(f.backupDir), "allocation-parked"), readerPath(f.backupDir)}
	saved := make(map[string][]byte, len(files))
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err == nil {
			saved[path] = raw
		}
	}
	return func() error {
		var errs []error
		for _, path := range files {
			if raw, ok := saved[path]; ok {
				errs = append(errs, atomicfile.Write(path, raw, atomicfile.Opts{FileMode: 0o600}))
			} else if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				errs = append(errs, err)
			}
		}
		f.PublishStatusline()
		return errors.Join(errs...)
	}, nil
}

// WithFableLocks runs fn under the Fable store's locks, in order: the tycswap
// store lock, then Claude Code's credential-refresh and storage-write locks of
// the Fable store. The default store's Claude Code locks are not taken. The
// store lock keeps the profile endpoint out of fn.
func (s *Store) WithFableLocks(fn func() error) error {
	f := s.ForFable()
	dir := paths.FableStoreDir(f.backupDir)
	return f.Lock.With(func() error {
		cred, err := cclock.AcquireProfileCredentials(dir, 0, f.Clk)
		if err != nil {
			return err
		}
		defer cred.Release()
		storage, err := cclock.AcquireProfileStorageWrite(dir, 0, f.Clk)
		if err != nil {
			return err
		}
		defer storage.Release()
		return fn()
	})
}

// HasFableLogins reports whether a roster account has a readable Fable login.
func (s *Store) HasFableLogins() bool {
	f := s.ForFable()
	if _, err := os.Stat(f.CredentialsDir); err != nil {
		return false
	}
	data, _ := f.ReadSequence()
	if data == nil {
		return false
	}
	for _, num := range sortedSlotKeys(data) {
		if f.hasFableLogin(data, num) {
			return true
		}
	}
	return false
}

// HasFableLogin reports whether account num has a readable Fable login.
func (s *Store) HasFableLogin(num string) bool {
	f := s.ForFable()
	data, _ := f.ReadSequence()
	return f.hasFableLogin(data, num)
}

func (s *Store) hasFableLogin(data *SequenceData, num string) bool {
	rec, ok := recordFor(data, num)
	if !ok {
		return false
	}
	creds, _ := s.ReadAccountCredentials(num, strField(rec, "email"))
	return creds != ""
}

// FableStore is the Fable store's state. Its live slot comes from backup or
// chain only: no network, so start can ask it.
func (s *Store) FableStore() FableState {
	f := s.ForFable()
	if !f.HasFableLogins() {
		return FableState{Reason: "no Fable login"}
	}
	live, err := f.Creds.ReadActive()
	if err != nil || live == "" {
		return FableState{Reason: "the store is empty"}
	}
	data, _ := f.ReadSequence()
	st := FableState{On: true, Live: f.fableLiveSlot(data, live, false)}
	if num, dead := f.deadFableLogin(live); dead {
		st.Reason = "Account-" + num + "'s Fable login: sign in again"
		return st
	}
	st.Usable = true
	return st
}

// deadFableLogin is the slot of a quarantine entry in the Fable state file,
// whatever its reason (invalid_grant, identity-conflict), whose fingerprint
// is the live credential's.
func (s *Store) deadFableLogin(live string) (string, bool) {
	fp := oauth.CredentialFingerprint(live)
	entries := autoswitch.ReadQuarantineEntries(s.StatePath())
	if fp == nil || len(entries) == 0 {
		return "", false
	}
	// ReadQuarantineEntries leaves the fingerprint out; the entry carries it.
	fingerprints, ok := autoswitch.ReadQuarantineFingerprints(s.StatePath())
	if !ok {
		return "", false
	}
	nums := make([]string, 0, len(entries))
	for num := range entries {
		nums = append(nums, num)
	}
	for _, num := range slotkey.Sorted(nums) {
		if got := fingerprints[num]; got != nil && *got == *fp {
			return num, true
		}
	}
	return "", false
}

// ResolveFableLiveSlot maps the Fable store's live login to a slot: a Fable
// login holding its lineage, then the Fable chain record, then the profile
// endpoint, else "". ~/.claude.json is never read: every session writes its
// own account there.
func (s *Store) ResolveFableLiveSlot(data *SequenceData) LiveSlot {
	f := s.ForFable()
	live, err := f.Creds.ReadActive()
	if err != nil || live == "" {
		return LiveSlot{}
	}
	return f.fableLiveSlot(data, live, true)
}

// fableLiveSlot resolves live on the Fable scope f; network allows the
// profile endpoint, which the store lock also keeps out.
func (s *Store) fableLiveSlot(data *SequenceData, live string, network bool) LiveSlot {
	if owner := s.LocalCredentialSlot(data, live); owner.Slot != "" || !network {
		return owner
	}
	if data == nil {
		return LiveSlot{}
	}
	if y, id := s.fableProfileSlot(data, live); y != "" {
		return LiveSlot{Slot: y, Source: SourceProfile, Identity: id}
	}
	return LiveSlot{}
}

// LocalCredentialSlot identifies this store's credential from a unique backup
// or its fingerprinted lineage record. Other sessions can rewrite the shared
// config, so its account number cannot identify a bound session's login.
func (s *Store) LocalCredentialSlot(data *SequenceData, live string) LiveSlot {
	if data == nil || live == "" {
		return LiveSlot{}
	}
	if y, ok := s.uniqueBackupSlot(data, live); ok {
		return LiveSlot{Slot: y, Source: SourceBackup}
	}
	if y, id := s.recordedLoginSlot(data, live); y != "" {
		return LiveSlot{Slot: y, Source: SourceChain, Identity: id}
	}
	return LiveSlot{}
}

// uniqueBackupSlot is the one OAuth slot whose backup holds live's
// lineage; a login copied into two slots is no evidence.
func (s *Store) uniqueBackupSlot(data *SequenceData, live string) (string, bool) {
	match := ""
	for _, num := range sortedSlotKeys(data) {
		if kindFrom(data, num) != "oauth" || !s.holdsLineage(data, num, live) {
			continue
		}
		if match != "" {
			return "", false
		}
		match = num
	}
	return match, match != ""
}

func (s *Store) recordedLoginSlot(data *SequenceData, live string) (string, *oauth.Identity) {
	fp := oauth.CredentialFingerprint(live)
	rec, ok := s.readLiveLineage()
	if fp == nil || !ok || rec.Fingerprint != *fp {
		return "", nil
	}
	id := rec.Identity.oauth()
	if slot := s.oauthIdentitySlot(data, &id); slot != "" && slot == rec.Slot {
		return slot, &id
	}
	return "", nil
}

func (s *Store) fableProfileSlot(data *SequenceData, live string) (string, *oauth.Identity) {
	fp := oauth.CredentialFingerprint(live)
	if fp == nil {
		return "", nil
	}
	id := s.profileIdentity(live)
	if id == nil {
		return "", nil
	}
	slot := s.oauthIdentitySlot(data, id)
	if slot == "" {
		return "", nil
	}
	if s.LineageWrites() {
		if err := s.writeLiveLineage(*fp, slot, id); err != nil && s.Log != nil {
			s.Log.Debugf("Could not record the Fable store's live lineage: %v", err)
		}
	}
	return slot, id
}

func (s *Store) oauthIdentitySlot(data *SequenceData, id *oauth.Identity) string {
	slot := s.SlotForIdentity(data, id)
	if slot == "" || kindFrom(data, slot) != "oauth" {
		return ""
	}
	return slot
}

// RecordFableLive writes the Fable chain record for creds, installed in the
// Fable store for account num, with the roster's identity of num: the Fable
// store's last install.
func (s *Store) RecordFableLive(num, creds string) error {
	f := s.ForFable()
	fp := oauth.CredentialFingerprint(creds)
	data, err := f.ReadSequence()
	rec, ok := recordFor(data, num)
	if fp == nil || err != nil || !ok {
		return err
	}
	id := oauth.Identity{UUID: strField(rec, "uuid"), Email: strField(rec, "email"), OrgUUID: strField(rec, "organizationUuid")}
	return f.writeLiveLineage(*fp, num, &id)
}

// RepointFableLive points the Fable chain record at slot to when it names
// slot from, keeping its fingerprint and identity: a move or swap of the Fable
// store's last install takes the record along, still an assumption for a
// login nothing else names.
func (s *Store) RepointFableLive(from, to string) error {
	f := s.ForFable()
	rec, ok := f.readLiveLineage()
	if !ok || rec.Slot != from {
		return nil
	}
	id := rec.Identity.oauth()
	return f.writeLiveLineage(rec.Fingerprint, to, &id)
}

// ForgetFableLive removes the Fable chain record once the Fable store holds
// no login, so no later login takes an emptied store's last install as its
// account.
func (s *Store) ForgetFableLive() error {
	return s.ForFable().forgetLiveLineage()
}

// RefreshFableBackupGuarded is RefreshBackupGuarded on account num's Fable
// login: under the store lock, with the lineage re-checked there, it
// refreshes and writes that login's file only. The login of the account the
// Fable store is on, its last install included (ResolveOwnerSlot), is Claude
// Code's to refresh. invalid_grant comes back in the outcome.
func (s *Store) RefreshFableBackupGuarded(ctx context.Context, c oauth.Client, num, email, held string) oauth.RefreshOutcome {
	f := s.ForFable()
	return f.refreshStoredLogin(ctx, c, num, email, held, func() bool {
		if _, err := f.Creds.ReadActive(); err != nil {
			return true
		}
		data, _ := f.ReadSequence()
		return f.ResolveOwnerSlot(data).Slot == num
	}, storedLoginWords{subject: "account " + num + "'s Fable login",
		unstored: "Refreshed the Fable login of account %s but could not store it: %v",
		skipped:  "Skipped the Fable login refresh for account %s: %v"})
}

// RefreshFableLiveGuarded refreshes the Fable store's live login, account
// num's, under the Fable store's locks: Claude Code's credential-refresh lock
// keeps its own refresh out, so a rejected grant is the login's verdict, not
// a lost race. A login rotated since held was read comes back as it is. The
// refreshed login goes into the store, with its seat-wide keys, and into num's
// Fable login file. invalid_grant comes back in the outcome.
func (s *Store) RefreshFableLiveGuarded(ctx context.Context, c oauth.Client, num, email, held string) oauth.RefreshOutcome {
	out := oauth.RefreshOutcome{Error: RefreshDeclined}
	f := s.ForFable()
	err := f.WithFableLocks(func() error {
		live, err := f.Creds.ReadActive()
		if err != nil || live == "" {
			return nil
		}
		if live != held {
			out = oauth.RefreshOutcome{Credentials: live}
			return nil
		}
		data, _ := f.ReadSequence()
		if f.fableLiveSlot(data, live, false).Slot != num {
			return nil
		}
		var stored func()
		out, stored = f.SendRefresh(ctx, c, "the Fable store's login of account "+num, live)
		defer stored()
		if out.Credentials == "" {
			return nil
		}
		err = f.Creds.WriteActiveAccount(out.Credentials)
		if err == nil {
			// Beside a stored login of a later sign-in only the chain names the owner.
			if err := f.RecordFableLive(num, out.Credentials); err != nil && f.Log != nil {
				f.Log.Warningf("Could not record account %s as the owner of the Fable store's refreshed login: %v", num, err)
			}
			_, err = f.BackUpLiveLogin(num, email, out.Credentials)
		}
		if err != nil {
			if f.Log != nil {
				f.Log.Warningf("Refreshed the Fable store's login of account %s but could not store it: %v", num, err)
			}
			out = oauth.RefreshOutcome{Error: oauth.ErrRefreshFailed}
		}
		return nil
	})
	if err != nil && f.Log != nil {
		f.Log.Debugf("Skipped the Fable store's login refresh for account %s: %v", num, err)
	}
	return out
}

// HarvestFableLive stores a Fable login Claude Code rotated in the Fable store
// in the Fable login file of the slot the chain record or the profile named,
// under the Fable store's locks and re-checked there. The live credential is
// never written. A WithoutLineageWrites view never harvests.
func (s *Store) HarvestFableLive() bool {
	f := s.ForFable()
	if !f.LineageWrites() {
		return false
	}
	live, err := f.Creds.ReadActive()
	if err != nil || live == "" {
		return false
	}
	data, _ := f.ReadSequence()
	return f.HarvestRotatedLogin(data, f.fableLiveSlot(data, live, true), live, nil, f.WithFableLocks, HarvestWords{
		Skipped:   "Skipped harvesting the Fable store's rotated login into Account-%s: %v",
		Harvested: "Harvested the Fable store's rotated login into Account-%s's Fable login",
	})
}

// HarvestWords are a harvest's two log lines, each taking the account.
type HarvestWords struct{ Skipped, Harvested string }

// HarvestRotatedLogin stores live, a login Claude Code rotated in st's live
// store, in st's stored login of the slot ls names when the chain record or
// the profile named it, unless that login already holds live's lineage, is of
// a later sign-in (live is then stashed) or owned says the slot's login is not
// st's to write. Under
// locks the live login and the slot are re-checked; the live credential is
// never written.
// It is the harvest of both stores (reporting's default harvest,
// HarvestFableLive).
func (st *Store) HarvestRotatedLogin(data *SequenceData, ls LiveSlot, live string, owned func() bool, locks func(func() error) error, words HarvestWords) bool {
	if ls.Source != SourceChain && ls.Source != SourceProfile || live == "" {
		return false
	}
	rec, _ := recordFor(data, ls.Slot)
	email := strField(rec, "email")
	if backup, _ := st.ReadAccountCredentials(ls.Slot, email); fingerprintsEqual(backup, live) || st.keepsStored(ls.Slot, backup, live) && st.stashed(live) {
		return false
	}
	if owned != nil && !owned() {
		return false
	}
	harvested := false
	err := locks(func() error {
		now, err := st.Creds.ReadActive()
		current, _ := st.ReadSequence()
		if rec, ok := recordFor(current, ls.Slot); err != nil || now != live || !ok || strField(rec, "email") != email {
			return nil
		}
		harvested, err = st.BackUpLiveLogin(ls.Slot, email, live)
		return err
	})
	switch {
	case st.Log == nil:
	case err != nil:
		st.Log.Debugf(words.Skipped, ls.Slot, err)
	case harvested:
		st.Log.Infof(words.Harvested, ls.Slot)
	}
	return harvested
}
