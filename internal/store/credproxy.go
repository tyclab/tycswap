//go:build linux

package store

import (
	"errors"
	"github.com/tyclab/tycswap/internal/atomicfile"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/sessprofile"
	"github.com/tyclab/tycswap/internal/storenames"
	"github.com/tyclab/tycswap/internal/usage"
)

// The email passed storenames.ValidEmail at the entry points, which keeps the name a single path component.
func (s *Store) configBackupPath(num, email string) string {
	return filepath.Join(s.ConfigsDir, storenames.ConfigFile(num, email))
}

// A seat-wide-only credential reads as missing, so a switch refuses the slot instead of writing no login live.
func (s *Store) ReadAccountCredentials(num, email string) (string, error) {
	creds, err := s.Creds.ReadBackup(num, email)
	if ccfile.SeatWideOnly(creds) {
		return "", err
	}
	return creds, err
}

func (s *Store) ReadAccountConfig(num, email string) (string, error) {
	data, err := os.ReadFile(s.configBackupPath(num, email))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return string(data), nil
}

func (s *Store) WriteAccountConfig(num, email, config string) error {
	// Atomic (temp file, fsync, rename): a crash mid-write must not leave an
	// empty config backup, which would make the slot unswitchable.
	return atomicfile.Write(s.configBackupPath(num, email), []byte(config), atomicfile.Opts{})
}

// DeleteConfigBackup unconditionally unlinks a slot's config backup, treating a
// missing file as success. It is never
// exists()-guarded — that would fail open on an inaccessible dir in the
// required-clear paths — so permission/I/O errors propagate.
func (s *Store) DeleteConfigBackup(num, email string) error {
	err := os.Remove(s.configBackupPath(num, email))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// WriteAccountCredentials writes a slot's backup credential and then invalidates
// the slot's session profile exactly once.
// The store raises on write failure before _post_backup_write runs.
func (s *Store) WriteAccountCredentials(num, email, creds string) error {
	if err := s.Creds.WriteBackup(num, email, creds); err != nil {
		return err
	}
	if s.fable {
		return nil // no session profile holds a Fable login
	}
	return s.postBackupWrite(num, email)
}

// BackUpLiveLogin stores live, account num's login in the live store, as its
// stored login and reports whether it did. A stored login of a later sign-in,
// renewed while live stayed in use, is kept, and live is stashed: the dates
// can name the wrong one of two sign-ins days apart.
func (s *Store) BackUpLiveLogin(num, email, live string) (bool, error) {
	stored, _ := s.ReadAccountCredentials(num, email)
	if s.keepsStored(num, stored, live) {
		return false, s.stashEarlierSignIn(num, live)
	}
	if err := s.WriteAccountCredentials(num, email, oauth.AccountOnly(live)); err != nil {
		return true, err
	}
	if !s.fable && !fingerprintsEqual(stored, live) {
		s.endFormerLogin(num, email)
	}
	return true, nil
}

// endFormerLogin: a strike, and a read under way, are the login's that num's
// stored one replaced. One that is dead too draws the strike at its next read.
func (s *Store) endFormerLogin(num, email string) {
	if s.Usage == nil {
		return
	}
	id := usage.Identity{Email: email, OrgUUID: s.AccountIdentity(num)["organizationUuid"]}
	if err := s.Usage.LoginReplaced(num, id); err != nil && s.Log != nil {
		s.Log.Warningf("Account-%s's usage row still counts for its former login: %v", num, err)
	}
}

// keepsStored: num's stored login is of a later sign-in than live, and the
// engine's quarantine does not name it as rejected by the server. The usage
// store's strikes name no login: the live one can have drawn them.
func (s *Store) keepsStored(num, stored, live string) bool {
	return oauth.SignedInLater(stored, live) && s.entriesNaming(stored)[num].Reason != oauth.ErrInvalidGrant
}

const earlierSignIn = "earlier-sign-in"

// stashEarlierSignIn stashes live once. While it stays in use Claude Code
// rotates it, so the entry of the same sign-in, its token spent, goes.
func (s *Store) stashEarlierSignIn(num, live string) error {
	if s.stashed(live) {
		return nil
	}
	rows, err := s.Creds.ListUnclaimed()
	if err != nil {
		return err
	}
	live = oauth.AccountOnly(live)
	ends := float64(oauth.SignInEnds(live).UnixMilli())
	id, err := s.Creds.WriteUnclaimed(live, map[string]any{
		"reason": earlierSignIn, "slot": num, "fingerprint": *oauth.CredentialFingerprint(live), "signInEnds": ends,
	})
	if err != nil {
		return err
	}
	if s.Log != nil {
		s.Log.Infof("Kept Account-%s's stored login: it was signed in later than the one in use, which is stashed as %s", num, id)
	}
	for old, row := range rows {
		if was, ok := row["signInEnds"].(float64); ok && row["reason"] == earlierSignIn && row["slot"] == num && math.Abs(was-ends) <= float64(time.Minute.Milliseconds()) {
			if err := s.Creds.DeleteUnclaimed(old); err != nil && s.Log != nil {
				s.Log.Warningf("Could not remove the stashed login %s: %v", old, err)
			}
		}
	}
	return nil
}

func (s *Store) stashed(live string) bool {
	fp := oauth.CredentialFingerprint(live)
	return fp != nil && s.Creds.HasUnclaimed(*fp)
}

// postBackupWrite is _post_backup_write: a LIVE session keeps its own
// credential copy but is stale-marked, so its claim is released once it exits;
// a non-live profile has its credential material dropped immediately (history
// preserved).
// The caller holds the store lock; release a claim only after invalidation succeeds.
func (s *Store) postBackupWrite(num, email string) error {
	dir := s.SessionDir(num, email)
	pids, err := profilePIDs(dir)
	if err != nil || len(pids) > 0 {
		sessprofile.MarkStale(dir)
		return err
	}
	registry, err := groups.LoadRegistry(s.backupDir)
	if err != nil {
		return err
	}
	existed, err := sessprofile.InvalidateSessionCredentials(dir)
	if err != nil {
		return err
	}
	if owner, claimed := registry.Claims[num]; claimed && owner.Scope == "legacy:"+num && owner.ProfileDir == dir {
		if creds, _, err := s.ReadProfileCredentials(dir); err != nil {
			return err
		} else if creds != "" {
			return errors.New("session credential invalidation was incomplete; its ownership claim remains held")
		}
		delete(registry.Claims, num)
		if err := registry.Save(s.backupDir); err != nil {
			return err
		}
	}
	if existed && s.Log != nil {
		s.Log.Infof("Invalidated session credentials for account %s", num)
	}
	return nil
}

// DeleteAccountFiles is the single chokepoint for every path that removes or
// displaces a slot: refuse while a live
// session-mode instance holds the slot, then delete the backup credential, the
// config file, and the session profile.
func (s *Store) DeleteAccountFiles(num, email string) error {
	if err := s.EnsureNoLiveSession(num, email, "the operation"); err != nil {
		return err
	}
	return s.deleteAccountFiles(num, email)
}

// DeleteRemovedAccountFiles is DeleteAccountFiles for a removal, behind the
// guard a removal asks.
func (s *Store) DeleteRemovedAccountFiles(num, email string) error {
	if err := s.EnsureNoFormerSession(num, email, "the operation"); err != nil {
		return err
	}
	return s.deleteAccountFiles(num, email)
}

func (s *Store) deleteAccountFiles(num, email string) error {
	_ = s.Creds.DeleteBackup(num, email)
	if err := os.Remove(s.configBackupPath(num, email)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.DeleteSessionProfile(num, email)
	registry, err := groups.LoadRegistry(s.backupDir)
	if err != nil {
		return err
	}
	if owner, claimed := registry.Claims[num]; claimed && owner.Scope == "legacy:"+num {
		if _, err := os.Stat(owner.ProfileDir); !os.IsNotExist(err) {
			return errors.New("the legacy profile could not be fully removed; its credential claim remains held")
		}
		delete(registry.Claims, num)
		if err := registry.Save(s.backupDir); err != nil {
			return err
		}
	}
	return nil
}

// PersistBackupCredentials writes a rotated credential to an inactive slot's
// backup store under the account FileLock (Python's persist_backup_credentials).
// The caller must NOT already hold the FileLock (it is non-reentrant).
func (s *Store) PersistBackupCredentials(num, email, creds string) error {
	s = s.Fresh()
	return s.Lock.With(func() error {
		owner, err := s.CredentialOwner(num)
		if err != nil {
			return err
		}
		if owner.Scope != "" {
			return errors.New("cannot overwrite the credential backup while a profile owns the account")
		}
		return s.WriteAccountCredentials(num, email, creds)
	})
}

// BackfillAccountUUID records a resolved account uuid on a slot that lacks one,
// under the FileLock (Python's backfill_account_uuid). It only ever fills an
// EMPTY uuid — an existing uuid is identity and is never rewritten. An empty
// uuid argument is a no-op. The caller must NOT already hold the FileLock.
func (s *Store) BackfillAccountUUID(num, uuid string) error {
	if uuid == "" {
		return nil
	}
	return s.Lock.With(func() error {
		data, err := s.ReadSequence()
		if err != nil || data == nil {
			return err
		}
		rec, ok := recordFor(data, num)
		if !ok {
			return nil
		}
		if strings.TrimSpace(strField(rec, "uuid")) != "" {
			return nil
		}
		rec["uuid"] = uuid
		nb, err := encodeRecord(rec)
		if err != nil {
			return err
		}
		data.Accounts[num] = nb
		data.LastUpdated = s.timestamp()
		return s.WriteSequence(data)
	})
}
