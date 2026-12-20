// Package credstore manages file-backed credentials: .enc backups, .prev retention and the unclaimed stash.
package credstore

import (
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
)

type Store interface {
	ReadActive() (value string, keychainUnavailable bool, err error)
	// WriteActive persists the active credential on a single auth axis: an OAuth
	// blob clears any managed key and vice-versa.
	WriteActive(creds string) error
	WriteActiveAccount(creds string) error
	// ReadLiveOAuth returns the live OAuth credential text as stored, "" when
	// there is none. Unlike ReadActive it returns one holding seat-wide keys only.
	ReadLiveOAuth() string
	ClearActive() error

	// ReadBackup returns a slot's backup credential, "" when missing;
	// it never fails (errors are swallowed with a warning log).
	ReadBackup(num, email string) (string, error)
	WriteBackup(num, email, creds string) error
	// DeleteBackup is the best-effort sweep (legacy account-None alias, .prev);
	// it never fails.
	DeleteBackup(num, email string) error
	// DeleteBackupStrict is the fail-closed transactional clear: it propagates
	// backend errors as a CredentialError "aborting before commit".
	DeleteBackupStrict(num, email string) error

	ReadPrev(num, email string) (string, error)
	DeletePrev(num, email string) error

	// WriteUnclaimed stashes credential bytes of unknown provenance (entry file
	// written before the manifest) and returns the entry id.
	WriteUnclaimed(creds string, ctx map[string]any) (id string, err error)
	ListUnclaimed() (map[string]map[string]any, error)
}

type Config struct {
	Platform       platform.Platform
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

func New(cfg Config, _ keychain.KeychainClient, clk clock.Clock, log *logging.Logger) *FileKeychainStore {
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
