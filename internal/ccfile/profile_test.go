//go:build linux

package ccfile_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
)

// --- ReadProfileIdentity ---

func TestReadProfileIdentity_MissingFileReturnsNotOK(t *testing.T) {
	dir := t.TempDir()
	if _, _, ok := ccfile.ReadProfileIdentity(dir); ok {
		t.Error("expected ok=false for missing .claude.json")
	}
}

func TestReadProfileIdentity_CorruptJSONReturnsNotOK(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := ccfile.ReadProfileIdentity(dir); ok {
		t.Error("expected ok=false for corrupt .claude.json")
	}
}

func TestReadProfileIdentity_ReadsEmailAndOrg(t *testing.T) {
	dir := t.TempDir()
	body := `{"oauthAccount": {"emailAddress": "a@x.com", "organizationUuid": "org-1"}}`
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	email, org, ok := ccfile.ReadProfileIdentity(dir)
	if !ok || email != "a@x.com" || org != "org-1" {
		t.Errorf("ReadProfileIdentity = (%q, %q, %v), want (a@x.com, org-1, true)", email, org, ok)
	}
}

func TestReadProfileIdentity_MissingEmailReturnsNotOK(t *testing.T) {
	dir := t.TempDir()
	body := `{"oauthAccount": {"organizationUuid": "org-1"}}`
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := ccfile.ReadProfileIdentity(dir); ok {
		t.Error("expected ok=false when emailAddress is absent")
	}
}
