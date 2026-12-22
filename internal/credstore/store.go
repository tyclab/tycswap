//go:build linux

// Package credstore manages file-backed credentials: .enc backups, .prev retention and the unclaimed stash.
package credstore

import (
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/paths"
)

type Store interface {
	ReadActive() (value string, err error)
	// WriteActive persists the active credential on one auth axis, clearing the other.
	WriteActive(creds string) error
	WriteActiveAccount(creds string) error
	// ReadLiveOAuth returns the live OAuth credential text as stored, "" when absent.
	ReadLiveOAuth() string
	ClearActive() error

	// ReadBackup returns a slot's backup credential, "" when missing or unreadable.
	ReadBackup(num, email string) (string, error)
	WriteBackup(num, email, creds string) error
	// DeleteBackup performs best-effort removal (including legacy alias and .prev).
	DeleteBackup(num, email string) error
	// DeleteBackupStrict is the fail-closed transactional clear: it propagates
	// backend errors as a CredentialError "aborting before commit".
	DeleteBackupStrict(num, email string) error

	ReadPrev(num, email string) (string, error)
	DeletePrev(num, email string) error

	// WriteUnclaimed stashes the account part of a credential of unknown
	// provenance (entry file written before the manifest) and returns the entry id.
	WriteUnclaimed(creds string, ctx map[string]any) (id string, err error)
	ListUnclaimed() (map[string]map[string]any, error)
	// HasUnclaimed reports whether a stashed entry names fingerprint in its
	// context and still has its file.
	HasUnclaimed(fingerprint string) bool
	// DeleteUnclaimed removes an entry a newer one replaces.
	DeleteUnclaimed(id string) error
}

type Config struct {
	CredentialsDir string
	// ActivePath replaces ~/.claude/.credentials.json; FileOnly keeps the store off the managed API key and the global config.
	ActivePath string
	FileOnly   bool
}

type FileKeychainStore struct {
	credentialsDir string
	activePath     string
	fileOnly       bool
	clk            clock.Clock
	log            *logging.Logger
}

func New(cfg Config, clk clock.Clock, log *logging.Logger) *FileKeychainStore {
	return &FileKeychainStore{
		credentialsDir: cfg.CredentialsDir,
		activePath:     cfg.ActivePath,
		fileOnly:       cfg.FileOnly,
		clk:            clk,
		log:            log,
	}
}

var _ Store = (*FileKeychainStore)(nil)

func (s *FileKeychainStore) credentialsPath() string {
	if s.activePath != "" {
		return s.activePath
	}
	return paths.GetCredentialsPath()
}
