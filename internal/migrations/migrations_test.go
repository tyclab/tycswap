// Tests for internal/migrations: the write-verify-delete relocation safety
// shape (happy path plus write-failure and read-back-mismatch, both leaving
// the legacy entry untouched), the account-None disambiguation three-way
// outcome, the runner-level idempotent short-circuit, and honoring a
// pre-existing .migrations.json this binary did not itself write.
package migrations

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/wincred"
)

// -- test double ----------------------------------------------------------

type fakeHost struct {
	backupDir      string
	credentialsDir string
	stateFilePath  string
	plat           platform.Platform
	clk            clock.Clock
	log            *logging.Logger
	creds          credstore.Store
	kc             keychain.KeychainClient
	wc             wincred.Client
	accounts       map[string]string
	accountsOK     bool

	sequenceCalls int
}

func (h *fakeHost) BackupDir() string                 { return h.backupDir }
func (h *fakeHost) CredentialsDir() string            { return h.credentialsDir }
func (h *fakeHost) StateFilePath() string             { return h.stateFilePath }
func (h *fakeHost) Platform() platform.Platform       { return h.plat }
func (h *fakeHost) Clock() clock.Clock                { return h.clk }
func (h *fakeHost) Logger() *logging.Logger           { return h.log }
func (h *fakeHost) Creds() credstore.Store            { return h.creds }
func (h *fakeHost) Keychain() keychain.KeychainClient { return h.kc }
func (h *fakeHost) WinCred() wincred.Client           { return h.wc }
func (h *fakeHost) SequenceAccounts() (map[string]string, bool) {
	h.sequenceCalls++
	return h.accounts, h.accountsOK
}

var _ Host = (*fakeHost)(nil)

func newTestHost(t *testing.T, plat platform.Platform, wc wincred.Client, accounts map[string]string, accountsOK bool) *fakeHost {
	t.Helper()
	backupDir := t.TempDir()
	credDir := filepath.Join(backupDir, "credentials")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	log := logging.New(t.TempDir(), false)
	store := credstore.New(credstore.Config{Platform: plat, CredentialsDir: credDir}, nil, clk, log)
	return &fakeHost{
		backupDir:      backupDir,
		credentialsDir: credDir,
		stateFilePath:  filepath.Join(backupDir, StateFilename),
		plat:           plat,
		clk:            clk,
		log:            log,
		creds:          store,
		wc:             wc,
		accounts:       accounts,
		accountsOK:     accountsOK,
	}
}

type corruptingCredStore struct{ credstore.Store }

func (c corruptingCredStore) WriteBackup(num, email, creds string) error {
	return c.Store.WriteBackup(num, email, creds+"-corrupted")
}

type failingCredStore struct{ credstore.Store }

func (f failingCredStore) WriteBackup(num, email, creds string) error {
	return errors.New("boom")
}

// -- write-verify-delete relocation (write+verify step) ----------------------

func TestWindowsRelocation_HappyPath(t *testing.T) {
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", "SECRET-1")

	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)

	notices := Run(host)

	got, err := host.creds.ReadBackup("1", "alice@x.com")
	if err != nil || got != "SECRET-1" {
		t.Fatalf("ReadBackup(1, alice) = (%q, %v), want (SECRET-1, nil)", got, err)
	}
	if _, found, _ := wc.Get(legacyKeyringService, "account-1-alice@x.com"); found {
		t.Fatal("legacy Credential Manager entry survived a successful relocation")
	}
	wantNotice := "tycswap: migrated 1 Windows credential(s) from Credential Manager to files"
	if !containsString(notices, wantNotice) {
		t.Fatalf("notices = %v, want to contain %q", notices, wantNotice)
	}

	info, err := os.Stat(host.credentialsDir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o700 { // no POSIX modes on Windows
		t.Fatalf("credentials dir mode = %o, want 0700", perm)
	}
}

func TestWindowsRelocation_ReadBackMismatchLeavesLegacyIntact(t *testing.T) {
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", "SECRET-1")

	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)
	host.creds = corruptingCredStore{host.creds}

	completed, notices, err := migrateWindowsKeyringToFiles(host)
	if completed {
		t.Fatal("completed = true, want false on a read-back mismatch")
	}
	if len(notices) != 0 {
		t.Fatalf("notices = %v, want none (nothing migrated)", notices)
	}
	if err == nil {
		t.Fatal("err = nil, want MigrationIncomplete")
	}
	if cerr.TypeName(err) != "MigrationIncomplete" {
		t.Fatalf("cerr.TypeName(err) = %q, want MigrationIncomplete", cerr.TypeName(err))
	}

	if v, found, _ := wc.Get(legacyKeyringService, "account-1-alice@x.com"); !found || v != "SECRET-1" {
		t.Fatalf("legacy entry after mismatch = (%q, %v), want (SECRET-1, true) — must not be deleted", v, found)
	}
	if got, err := host.creds.ReadBackup("1", "alice@x.com"); err != nil || got != "" {
		t.Fatalf("bad backup after mismatch = (%q, %v), want discarded", got, err)
	}
}

func TestWindowsRelocation_WriteFailureLeavesLegacyIntact(t *testing.T) {
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", "SECRET-1")

	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)
	host.creds = failingCredStore{host.creds}

	completed, notices, err := migrateWindowsKeyringToFiles(host)
	if completed || len(notices) != 0 || err == nil {
		t.Fatalf("got (completed=%v, notices=%v, err=%v), want (false, nil, non-nil)", completed, notices, err)
	}
	if v, found, _ := wc.Get(legacyKeyringService, "account-1-alice@x.com"); !found || v != "SECRET-1" {
		t.Fatalf("legacy entry after write failure = (%q, %v), want (SECRET-1, true)", v, found)
	}
}

// TestRelocationStoresTheAccountPartOnly: the old tool captured the live
// credentials file whole, so a legacy item may carry the seat's MCP server
// logins and client secrets. The relocated slot holds the account
// part, verified against what was written, and the legacy entry goes.
func TestRelocationStoresTheAccountPartOnly(t *testing.T) {
	const legacy = `{"claudeAiOauth":{"accessToken":"acc","refreshToken":"ref"},"mcpOAuth":{"srv|1111":{"accessToken":"mcp"}},"mcpOAuthClientConfig":{"srv|1111":{"clientSecret":"secret"}}}`
	const want = `{"claudeAiOauth":{"accessToken":"acc","refreshToken":"ref"}}`
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", legacy)
	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)

	Run(host)

	if got, err := host.creds.ReadBackup("1", "alice@x.com"); err != nil || got != want {
		t.Fatalf("ReadBackup(1, alice) = (%q, %v), want the account part %q", got, err, want)
	}
	if _, found, _ := wc.Get(legacyKeyringService, "account-1-alice@x.com"); found {
		t.Fatal("legacy Credential Manager entry survived a successful relocation")
	}
}

// -- account-None disambiguation -------------------

func TestAccountNoneDisambiguation(t *testing.T) {
	t.Run("unique email falls back to account-None and cleans it up", func(t *testing.T) {
		wc := wincred.NewFake()
		wc.Set(legacyKeyringService, "account-None-alice@x.com", "SECRET-NONE")

		host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)

		completed, notices, err := migrateWindowsKeyringToFiles(host)
		if err != nil || !completed {
			t.Fatalf("migrate = (%v, %v, %v), want (true, _, nil)", completed, notices, err)
		}
		if got, err := host.creds.ReadBackup("1", "alice@x.com"); err != nil || got != "SECRET-NONE" {
			t.Fatalf("ReadBackup(1, alice) = (%q, %v), want SECRET-NONE (via account-None fallback)", got, err)
		}
		if _, found, _ := wc.Get(legacyKeyringService, "account-None-alice@x.com"); found {
			t.Fatal("account-None entry survived a successful unique-email fallback relocation")
		}
	})

	t.Run("ambiguous shared email leaves account-None untouched in neither slot", func(t *testing.T) {
		wc := wincred.NewFake()
		wc.Set(legacyKeyringService, "account-None-shared@x.com", "SECRET-AMBIGUOUS")
		accounts := map[string]string{"1": "shared@x.com", "2": "shared@x.com"}

		host := newTestHost(t, platform.Windows, wc, accounts, true)

		completed, notices, err := migrateWindowsKeyringToFiles(host)
		if err != nil || !completed {
			t.Fatalf("migrate = (%v, %v, %v), want (true, _, nil) — a benign skip is not a failure", completed, notices, err)
		}
		if len(notices) != 0 {
			t.Fatalf("notices = %v, want none (nothing was attributable, so nothing migrated)", notices)
		}
		if v, _ := host.creds.ReadBackup("1", "shared@x.com"); v != "" {
			t.Fatalf("slot 1 unexpectedly received the ambiguous account-None credential: %q", v)
		}
		if v, _ := host.creds.ReadBackup("2", "shared@x.com"); v != "" {
			t.Fatalf("slot 2 unexpectedly received the ambiguous account-None credential: %q", v)
		}
		v, found, _ := wc.Get(legacyKeyringService, "account-None-shared@x.com")
		if !found || v != "SECRET-AMBIGUOUS" {
			t.Fatalf("ambiguous account-None entry = (%q, %v), want (SECRET-AMBIGUOUS, true) — must not be deleted or attributed", v, found)
		}
	})
}

// -- idempotent runner short-circuit -----------------------------

func TestIdempotentRunnerShortCircuit(t *testing.T) {
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", "SECRET-1")
	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)

	first := Run(host)
	if len(first) != 1 {
		t.Fatalf("first Run() notices = %v, want exactly one migrated-credential notice", first)
	}
	if host.sequenceCalls != 1 {
		t.Fatalf("SequenceAccounts calls after first Run = %d, want 1", host.sequenceCalls)
	}

	second := Run(host)
	if len(second) != 0 {
		t.Fatalf("second Run() notices = %v, want none", second)
	}
	if host.sequenceCalls != 1 {
		t.Fatalf("SequenceAccounts calls after second Run = %d, want still 1 (migration function never re-entered)", host.sequenceCalls)
	}
}

// TestRunIgnoresUnknownAppliedIDs: an id in .migrations.json that no registry
// entry carries is left in the ledger and stops nothing; the registered
// migrations still run and are recorded beside it.
func TestRunIgnoresUnknownAppliedIDs(t *testing.T) {
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", "SECRET-1")
	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)
	if err := markApplied(host.StateFilePath(), host.Clock(), "some_former_migration"); err != nil {
		t.Fatal(err)
	}
	if notices := Run(host); len(notices) != 1 {
		t.Fatalf("Run() notices = %v, want exactly one migrated-credential notice", notices)
	}
	applied := loadApplied(host.StateFilePath())
	for _, id := range []string{"some_former_migration", "windows_keyring_to_files"} {
		if _, ok := applied[id]; !ok {
			t.Errorf("%s missing from the ledger: %v", id, applied)
		}
	}
}

func TestRun_NoOpWhenBackupDirMissing(t *testing.T) {
	wc := wincred.NewFake()
	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)
	if err := os.RemoveAll(host.backupDir); err != nil {
		t.Fatal(err)
	}

	notices := Run(host)

	if len(notices) != 0 {
		t.Fatalf("notices = %v, want none", notices)
	}
	if host.sequenceCalls != 0 {
		t.Fatalf("SequenceAccounts calls = %d, want 0 (Run must not even read sequence.json)", host.sequenceCalls)
	}
	if _, err := os.Stat(host.stateFilePath); !os.IsNotExist(err) {
		t.Fatalf(".migrations.json stat = %v, want ErrNotExist — a no-op run must not materialize it", err)
	}
}

func TestHonorsExistingPythonMigrationsState(t *testing.T) {
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", "SECRET-1")

	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)

	preexisting := `{"version": 1, "applied": {"windows_keyring_to_files": "2024-06-01T12:00:00Z"}}`
	if err := os.WriteFile(host.stateFilePath, []byte(preexisting), 0o600); err != nil {
		t.Fatal(err)
	}

	notices := Run(host)

	if len(notices) != 0 {
		t.Fatalf("notices = %v, want none — windows_keyring_to_files must be skipped entirely", notices)
	}
	if _, found, _ := wc.Get(legacyKeyringService, "account-1-alice@x.com"); !found {
		t.Fatal("legacy Credential Manager entry was relocated even though .migrations.json already recorded this migration as applied")
	}

	raw, err := os.ReadFile(host.stateFilePath)
	if err != nil {
		t.Fatal(err)
	}
	var doc stateFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var ts string
	if err := json.Unmarshal(doc.Applied["windows_keyring_to_files"], &ts); err != nil {
		t.Fatal(err)
	}
	if ts != "2024-06-01T12:00:00Z" {
		t.Fatalf("windows_keyring_to_files timestamp = %q, want the original 2024-06-01T12:00:00Z preserved verbatim", ts)
	}
}

func TestHonorsExistingState_OtherMigrationStillRuns(t *testing.T) {
	wc := wincred.NewFake()
	wc.Set(legacyKeyringService, "account-1-alice@x.com", "SECRET-1")
	host := newTestHost(t, platform.Windows, wc, map[string]string{"1": "alice@x.com"}, true)

	preexisting := `{"version": 1, "applied": {"some_prior_migration": "2024-06-01T12:00:00Z"}}`
	if err := os.WriteFile(host.stateFilePath, []byte(preexisting), 0o600); err != nil {
		t.Fatal(err)
	}

	notices := Run(host)
	if len(notices) != 1 {
		t.Fatalf("notices = %v, want the Windows migration to still run and report one migrated credential", notices)
	}

	applied := loadApplied(host.stateFilePath)
	if _, ok := applied["some_prior_migration"]; !ok {
		t.Fatal("pre-existing some_prior_migration entry was lost")
	}
	if _, ok := applied["windows_keyring_to_files"]; !ok {
		t.Fatal("windows_keyring_to_files was not recorded after completing")
	}
}

// -- state file self-guard -------------------------------------

func TestLoadApplied_MissingOrCorruptFileIsEmptyNeverError(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "does-not-exist.json")
	if got := loadApplied(missing); len(got) != 0 {
		t.Fatalf("loadApplied(missing) = %v, want empty", got)
	}

	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadApplied(corrupt); len(got) != 0 {
		t.Fatalf("loadApplied(corrupt) = %v, want empty", got)
	}

	notAnObject := filepath.Join(dir, "not-object.json")
	if err := os.WriteFile(notAnObject, []byte(`"applied": "oops"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadApplied(notAnObject); len(got) != 0 {
		t.Fatalf("loadApplied(not-an-object applied) = %v, want empty", got)
	}
}

func TestLoadApplied_NonIntegerVersionKeepsAppliedMap(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name    string
		version string
	}{
		{"float", "1.0"},
		{"string", `"1"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".json")
			content := `{"version": ` + tc.version + `, "applied": {` +
				`"windows_keyring_to_files": "2026-01-01T00:00:00Z", ` +
				`"some_prior_migration": "2026-01-01T00:00:00Z"}}`
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			applied := loadApplied(path)
			if len(applied) != 2 {
				t.Fatalf("loadApplied(version %s) = %v, want both entries preserved", tc.version, applied)
			}
			for _, id := range []string{"windows_keyring_to_files", "some_prior_migration"} {
				var ts string
				raw, ok := applied[id]
				if !ok {
					t.Fatalf("missing applied entry %q", id)
				}
				if err := json.Unmarshal(raw, &ts); err != nil {
					t.Fatal(err)
				}
				if ts != "2026-01-01T00:00:00Z" {
					t.Fatalf("entry %q = %q, want 2026-01-01T00:00:00Z", id, ts)
				}
			}
		})
	}
}

func TestMarkApplied_PreservesUnknownPriorEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, StateFilename)
	seed := `{"version": 1, "applied": {"some_future_migration": "2020-01-01T00:00:00Z"}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	clk := clock.NewFake(time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC))
	if err := markApplied(path, clk, "windows_keyring_to_files"); err != nil {
		t.Fatal(err)
	}

	applied := loadApplied(path)
	if _, ok := applied["some_future_migration"]; !ok {
		t.Fatal("markApplied dropped an entry it didn't itself write")
	}
	var ts string
	if err := json.Unmarshal(applied["windows_keyring_to_files"], &ts); err != nil {
		t.Fatal(err)
	}
	if ts != "2026-03-04T05:06:07Z" {
		t.Fatalf("recorded timestamp = %q, want 2026-03-04T05:06:07Z", ts)
	}
}

// -- helpers ------------------------------------------------------------------

func containsString(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
