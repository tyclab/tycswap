//go:build linux

package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckLoginDir(t *testing.T) {
	const (
		oauthCfg   = `{"oauthAccount":{"emailAddress":"b@example.com","organizationUuid":""}}`
		oauthCreds = `{"claudeAiOauth":{"accessToken":"sk-ant-oat01-test-token-1","refreshToken":"refresh-token-1"}}`
		incomplete = "did not complete"
		apiKey     = "made an API key"
	)
	for _, tc := range []struct {
		name, cfg, creds, want string
	}{
		{"subscription login", oauthCfg, oauthCreds, ""},
		{"nothing written", "", "", incomplete},
		{"config only", oauthCfg, "", incomplete},
		{"credentials only", "", oauthCreds, incomplete},
		{"no email", `{"oauthAccount":{}}`, oauthCreds, incomplete},
		{"bare api key", oauthCfg, "sk-ant-api03-test-key-1", apiKey},
		{"credentials without claudeAiOauth", oauthCfg, `{"apiKey":"sk-ant-api03-test-key-1"}`, apiKey},
		{"console key in config", `{"primaryApiKey":"sk-ant-api03-test-key-1"}`, "", apiKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.cfg != "" {
				if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(tc.cfg), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.creds != "" {
				if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(tc.creds), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := CheckLogin(LoginDir(dir))
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("err = %v, want nil", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestLoginDirMaterialStoresTheAccountOnly: a login directory's credential is
// stored without any mcpOAuth it might carry, like the live login's.
func TestLoginDirMaterialStoresTheAccountOnly(t *testing.T) {
	const (
		cfg   = `{"oauthAccount":{"emailAddress":"b@example.com","organizationUuid":""}}`
		creds = `{"claudeAiOauth":{"accessToken":"sk-ant-oat01-test-token-1","refreshToken":"refresh-token-1"},"mcpOAuth":{"srv|1111":{"accessToken":"mcp-login"}}}`
	)
	dir := t.TempDir()
	for name, body := range map[string]string{".claude.json": cfg, ".credentials.json": creds} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, gotCfg, err := LoginDir(dir).material(nil)
	if err != nil {
		t.Fatalf("material: %v", err)
	}
	if strings.Contains(got, "mcpOAuth") {
		t.Errorf("login credential stored with mcpOAuth: %s", got)
	}
	if !strings.Contains(got, "sk-ant-oat01-test-token-1") || !strings.Contains(got, "refresh-token-1") {
		t.Errorf("login credential lost its account part: %s", got)
	}
	if gotCfg != cfg {
		t.Errorf("config = %q, want verbatim", gotCfg)
	}
}

// TestLoginDirAddKeepsActiveOnTheLiveLogin: alice is live in slot 1. An add
// --login that moves alice to slot 3 moves the active slot with her; one that
// puts bob over slot 1 leaves the live login unmanaged, with no active slot.
func TestLoginDirAddKeepsActiveOnTheLiveLogin(t *testing.T) {
	for _, tc := range []struct {
		name, email string
		slot        int
		want        *int
	}{
		{"migrated", "alice@example.com", 3, ip(3)},
		{"displaced", "bob@example.com", 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			seed(t, s, ip(1), switchable("1", "alice@example.com"))
			dir := t.TempDir()
			cfg := `{"oauthAccount":{"emailAddress":"` + tc.email + `","organizationUuid":""}}`
			for name, body := range map[string]string{".claude.json": cfg, ".credentials.json": oauthBlob} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := AddAccountFrom(s, LoginDir(dir), &tc.slot, true, nil); err != nil {
				t.Fatalf("AddAccountFrom: %v", err)
			}
			got := readSeq(t, s).ActiveAccountNumber
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Errorf("activeAccountNumber = %v, want %v", deref(got), deref(tc.want))
			}
		})
	}
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}
