package testutil

import (
	"os"
	"testing"

	"github.com/tyclab/tycswap/internal/paths"
)

func TestBuildFixtureHomeMaterializes(t *testing.T) {
	fh := BuildFixtureHome(t)

	// Dotfiles renamed correctly.
	for _, p := range []string{fh.GlobalConfig, fh.CredentialsFile} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected fixture file %s: %v", p, err)
		}
	}
	// Backup root carries the Python data.
	if _, err := os.Stat(fh.BackupRoot + "/sequence.json"); err != nil {
		t.Errorf("sequence.json not materialized: %v", err)
	}

	// Path resolution lands on the materialized tree (HOME set, XDG/CCD unset).
	if got := paths.GetGlobalConfigPath(); got != fh.GlobalConfig {
		t.Errorf("GetGlobalConfigPath = %q, want %q", got, fh.GlobalConfig)
	}
	if got := paths.GetBackupRoot(); got != fh.BackupRoot {
		t.Errorf("GetBackupRoot = %q, want %q", got, fh.BackupRoot)
	}
	if got := paths.GetCredentialsPath(); got != fh.CredentialsFile {
		t.Errorf("GetCredentialsPath = %q, want %q", got, fh.CredentialsFile)
	}
}

func TestEnvSaveRestore(t *testing.T) {
	Setenv(t, "TYCSWAP_TEST_VAR", "value1")
	if os.Getenv("TYCSWAP_TEST_VAR") != "value1" {
		t.Fatal("Setenv did not set")
	}
	Unsetenv(t, "TYCSWAP_TEST_VAR")
	if _, ok := os.LookupEnv("TYCSWAP_TEST_VAR"); ok {
		t.Error("Unsetenv did not clear the var")
	}
}

// The host's agy storage switches would decide where an isolated home's Agy login lives.
func TestIsolateHomeClearsAgyStorageSwitches(t *testing.T) {
	for _, key := range []string{"AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "AGY_UNIFIED_LOGIN"} {
		Setenv(t, key, "true")
	}
	IsolateHome(t)
	for _, key := range []string{"AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "AGY_UNIFIED_LOGIN"} {
		if v, ok := os.LookupEnv(key); ok {
			t.Errorf("%s=%q survives IsolateHome", key, v)
		}
	}
}

func TestFixedClock(t *testing.T) {
	c := FixedClock(t, "2026-07-17T08:46:09Z")
	if c.Now().Unix() != 1784277969 {
		t.Errorf("FixedClock Now = %d", c.Now().Unix())
	}
}
