//go:build linux

// Per-account backups: base64 .enc files with one .prev generation per slot.
// Only DeleteBackupStrict propagates errors.

package credstore

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/storenames"
)

func (s *FileKeychainStore) backupEncPath(num, email string) string {
	return filepath.Join(s.credentialsDir, storenames.CredsFile(num, email))
}

func (s *FileKeychainStore) prevBackupPath(num, email string) string {
	return filepath.Join(s.credentialsDir, storenames.CredsPrevFile(num, email))
}

// atomicB64Write base64-encodes credentials and atomically writes them to target
// under credentialsDir (0600). It mkdirs the parent 0700 when creating it,
// without chmodding an existing one.
func (s *FileKeychainStore) atomicB64Write(target, credentials string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(credentials))
	return atomicRawWrite(s.credentialsDir, target, []byte(encoded))
}

func (s *FileKeychainStore) writeBackupEnc(num, email, creds string) error {
	return s.atomicB64Write(s.backupEncPath(num, email), creds)
}

// decodeEnc reads and strictly base64-decodes an .enc file, returning the
// decoded credential. found is false when the file is absent, unreadable,
// corrupt, or decodes empty.
func (s *FileKeychainStore) decodeEnc(path, logMsg string) (string, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		s.log.Warningf("%s: %v", logMsg, err)
		return "", false
	}
	decoded, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if derr != nil {
		s.log.Warningf("%s: %v", logMsg, derr)
		return "", false
	}
	if len(decoded) == 0 {
		return "", false
	}
	return string(decoded), true
}

// ReadBackup returns a slot's backup credential, "" when missing. It never
// surfaces an error.
//
// It returns the account part only (oauth.AccountOnly): a slot written before
// the seat-wide split may still hold the MCP server logins of the live file it
// was taken from. They are set aside here; the stored bytes stay until the
// slot's next write.
func (s *FileKeychainStore) ReadBackup(num, email string) (string, error) {
	encPath := s.backupEncPath(num, email)
	if s.encPresent(encPath) {
		if decoded, ok := s.decodeEnc(encPath, "Failed to read credentials file"); ok {
			return oauth.AccountOnly(decoded), nil
		}
	}
	return "", nil
}

// WriteBackup stores the account part only; a stored login supersedes the
// slot's recovery file.
func (s *FileKeychainStore) WriteBackup(num, email, creds string) error {
	if err := s.writeBackup(num, email, creds); err != nil {
		return err
	}
	recovered := filepath.Join(s.credentialsDir, storenames.CredsRecoveredFile(num, email))
	if err := os.Remove(recovered); err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.log.Warningf("Could not remove %s: %v", recovered, err)
	}
	return nil
}

func (s *FileKeychainStore) writeBackup(num, email, creds string) error {
	creds = oauth.AccountOnly(creds)
	s.retainPreviousBackup(num, email, creds)
	if err := s.writeBackupEnc(num, email, creds); err != nil {
		s.log.Warningf("Failed to write credentials file: %v", err)
		return err
	}
	return nil
}

func (s *FileKeychainStore) DeleteBackup(num, email string) error {
	nums := []string{num}
	if num != "None" {
		nums = append(nums, "None")
	}
	for _, n := range nums {
		encPath := s.backupEncPath(n, email)
		if exists(encPath) {
			if err := os.Remove(encPath); err != nil {
				s.log.Warningf("Failed to delete credentials file: %v", err)
			}
		}
		s.DeletePrev(n, email)
	}
	return nil
}

// DeleteBackupStrict is the fail-closed transactional clear: after the
// best-effort sweep it unconditionally removes the served .enc (missing_ok),
// propagating any permission/I/O error as a CredentialError that aborts the
// commit; a final read-back that still serves material raises the same.
func (s *FileKeychainStore) DeleteBackupStrict(num, email string) error {
	_ = s.DeleteBackup(num, email)
	if err := removeMissingOK(s.backupEncPath(num, email)); err != nil {
		return cerr.Credential("Could not clear stored credentials for slot %s (%s) — aborting before commit: %v", num, email, err)
	}
	if v, _ := s.ReadBackup(num, email); v != "" {
		return cerr.Credential("Could not clear stored credentials for slot %s (%s) — aborting before commit", num, email)
	}
	return nil
}

// -- previous-generation retention (.prev) -------------------------------------

// retainPreviousBackup copies the slot's current backup to .prev before it is
// replaced. Best-effort; a same-value (or empty) rewrite retains nothing.
func (s *FileKeychainStore) retainPreviousBackup(num, email, newCreds string) {
	current, _ := s.ReadBackup(num, email)
	if current == "" || current == newCreds {
		return
	}
	if err := s.atomicB64Write(s.prevBackupPath(num, email), current); err != nil {
		s.log.Warningf("Failed to retain previous credential generation for account %s: %v", num, err)
	}
}

// ReadPrev returns the retained previous generation, "" when absent/corrupt.
func (s *FileKeychainStore) ReadPrev(num, email string) (string, error) {
	prevPath := s.prevBackupPath(num, email)
	if exists(prevPath) {
		if decoded, ok := s.decodeEnc(prevPath, "Failed to read .prev file"); ok {
			return decoded, nil
		}
	}
	return "", nil
}

// DeletePrev drops a slot's retained .prev generation (best-effort).
func (s *FileKeychainStore) DeletePrev(num, email string) error {
	prevPath := s.prevBackupPath(num, email)
	if exists(prevPath) {
		if err := os.Remove(prevPath); err != nil {
			s.log.Warningf("Failed to delete .prev file: %v", err)
		}
	}
	return nil
}

// encPresent reports whether the .enc exists, normalizing a stat error on an
// unsearchable directory to "missing": a not-exist is silent, any other stat
// error is logged.
func (s *FileKeychainStore) encPresent(path string) bool {
	_, err := os.Stat(path)
	if err == nil {
		return true
	}
	if !errors.Is(err, fs.ErrNotExist) {
		s.log.Warningf("Failed to read credentials file: %v", err)
	}
	return false
}

// exists reports whether path exists (any stat error counts as absent).
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// removeMissingOK removes path, treating a not-exist as success but propagating
// any other error.
func removeMissingOK(path string) error {
	err := os.Remove(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// atomicRawWrite writes data to target (under dir) via a temp sibling + rename,
// then chmods the file to 0600 (skipped on Windows).
func atomicRawWrite(dir, target string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := atomicfile.SyncFile(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	atomicfile.SyncDir(filepath.Dir(target))
	committed = true
	if !platform.IsWindows() {
		if err := os.Chmod(target, 0o600); err != nil {
			return err
		}
	}
	return nil
}
