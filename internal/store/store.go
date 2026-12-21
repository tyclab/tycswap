//go:build linux

// Package store is the account-store substrate: sequence.json, backup paths, credential/config proxies, identity resolution, locks.
package store

import (
	"io"
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/sessprofile"
	"github.com/tyclab/tycswap/internal/usage"
)

type Store struct {
	Home           string
	SequenceFile   string
	ConfigsDir     string
	CredentialsDir string
	LockFile       string
	Platform       platform.Platform

	Creds credstore.Store
	Usage *usage.Store
	Lock  *filelock.FileLock
	OAuth oauth.Client
	Log   *logging.Logger
	Clk   clock.Clock

	backupDir         string
	group             groups.ID
	sharedCreds       credstore.Store
	defaultProfileDir string
	defaultUnpinned   bool
	lineage           *lineageMemo
	lineageReadOnly   bool
	noBackfill        bool
	fable             bool
	defaultCreds      credstore.Store
	// memo is the read operation's identities and live PIDs.
	memo *readMemo
}

type Options struct {
	Debug             bool
	Clock             clock.Clock
	OAuth             oauth.Client
	Stderr            io.Writer
	DefaultProfileDir string
}

func New(opts Options) (*Store, error) {
	clk := opts.Clock
	if clk == nil {
		clk = clock.System{}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	plat := platform.Detect()

	backupDir := paths.GetBackupRoot()
	defaultProfileDir := opts.DefaultProfileDir
	defaultUnpinned := opts.DefaultProfileDir == "" && os.Getenv("CLAUDE_CONFIG_DIR") == ""
	if defaultProfileDir == "" {
		defaultProfileDir = paths.GetClaudeConfigHome()
		if sessprofile.IsSessionProfileDir(backupDir, defaultProfileDir) {
			defaultProfileDir = os.Getenv("TYCSWAP_DEFAULT_PROFILE_DIR")
			defaultUnpinned = os.Getenv("TYCSWAP_DEFAULT_PROFILE_UNPINNED") == "true" || defaultProfileDir == ""
			if defaultProfileDir == "" || sessprofile.IsSessionProfileDir(backupDir, defaultProfileDir) {
				defaultProfileDir = filepath.Join(home, ".claude")
			}
		}
	}
	if absolute, err := filepath.Abs(defaultProfileDir); err == nil {
		defaultProfileDir = absolute
	}

	// (3) no legacy-dir move any more: an old store
	// is only ever copied, by `tycswap migrate`, and never touched here.

	sequenceFile := filepath.Join(backupDir, "sequence.json")
	configsDir := filepath.Join(backupDir, "configs")
	credentialsDir := filepath.Join(backupDir, "credentials")
	lockFile := filepath.Join(backupDir, ".lock")

	// (5) lazy logging + usage store. logging.NewWithClock does NOT create the
	// directory until the first write, and usage.NewStore does not touch disk —
	// so a no-op run never materializes backupDir.
	log := logging.NewWithClock(backupDir, opts.Debug, clk)
	// Route oauth's paste-safe WARNING/DEBUG lines into this store's log; with two stores the last wins, which is benign (same root).
	oauth.Log = log
	usageStore := usage.NewStore(filepath.Join(backupDir, "cache"), clk)

	// (6) credential store — constructed BEFORE run_migrations because
	// migrations perform storage ops through it.
	creds := credstore.New(credstore.Config{CredentialsDir: credentialsDir}, clk, log)

	s := &Store{
		Home:              home,
		SequenceFile:      sequenceFile,
		ConfigsDir:        configsDir,
		CredentialsDir:    credentialsDir,
		LockFile:          lockFile,
		Platform:          plat,
		Creds:             creds,
		Usage:             usageStore,
		Lock:              filelock.New(lockFile, 0),
		OAuth:             opts.OAuth,
		Log:               log,
		Clk:               clk,
		backupDir:         backupDir,
		defaultProfileDir: defaultProfileDir,
		defaultUnpinned:   defaultUnpinned,
		lineage:           &lineageMemo{},
	}

	usageStore.SetOnChange(s.PublishStatusline)
	return s, nil
}

// BackupDir is the tycswap backup root. It is a method, not a field, so
// *core.Switcher (which embeds *Store) can satisfy the frozen
// autoswitch.Switcher / tui.Facade BackupDir() interfaces.
func (s *Store) BackupDir() string { return s.backupDir }

// UnderLock is s with lock, the store lock a caller that holds it lends
// (filelock.Lend), as its store lock: what takes the store lock on it runs
// under that hold instead of asking for the file again.
func (s *Store) UnderLock(lock *filelock.FileLock) *Store {
	clone := *s
	clone.Lock = lock
	if clone.group != "" {
		clone.Creds = &profileCredentials{Store: clone.sharedCreds, owner: &clone}
	}
	return &clone
}

func (s *Store) timestamp() string {
	return s.Clk.Now().UTC().Format("2006-01-02T15:04:05Z")
}

// SetupDirectories creates the backup, configs, and credentials directories
// (parents included) and chmods each to 0700 on non-Windows. It never creates sessions/ or cache/ (their owners
// create those lazily).
func (s *Store) SetupDirectories() error {
	for _, dir := range []string{s.backupDir, s.ConfigsDir, s.CredentialsDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if !platform.IsWindows() {
			if err := os.Chmod(dir, 0o700); err != nil {
				return err
			}
		}
	}
	return nil
}
