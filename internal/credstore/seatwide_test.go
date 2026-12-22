//go:build linux

// Tests for an OAuth credential holding nothing but seat-wide keys: Claude Code
// writes such a file when an MCP server is signed in to or added with a client
// secret, or a plugin gets a sensitive option, while an API key is active. It
// is no OAuth login, so ReadActive reads the managed key behind it.
package credstore

import (
	"os"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/testutil"
)

// seatKey is shaped like a managed key so the store routes it to Claude Code's
// managed-key path, and is nothing more.
const seatKey = "sk-ant-api03-seat-fixture-0123456789"

const (
	mcpOnly        = `{"mcpOAuth":{"srv|1111":{"accessToken":"mcp-live"}}}`
	clientOnly     = `{"mcpOAuthClientConfig":{"srv|1111":{"clientSecret":"cs-fixture"}}}`
	seatWideBoth   = `{"mcpOAuth":{"srv|1111":{"accessToken":"mcp-live"}},"mcpOAuthClientConfig":{"srv|1111":{"clientSecret":"cs-fixture"}}}`
	pluginOnly     = `{"pluginSecrets":{"deployer@acme-tools":{"api_token":"live-value"}}}`
	loginBesideMCP = `{"claudeAiOauth":{"accessToken":"live-access","refreshToken":"live-refresh"},"mcpOAuth":{"srv|1111":{"accessToken":"mcp-live"}}}`
	loginAndPlugin = `{"claudeAiOauth":{"accessToken":"live-access","refreshToken":"live-refresh"},"pluginSecrets":{"deployer@acme-tools":{"api_token":"live-value"}}}`
)

func TestReadActive_SeatWideOnlyFileIsNoLogin(t *testing.T) {
	for _, tc := range []struct {
		name, file, key, want string
	}{
		{"MCP server logins, key behind", mcpOnly, seatKey, seatKey},
		{"MCP client secrets, key behind", clientOnly, seatKey, seatKey},
		{"both, key behind", seatWideBoth, seatKey, seatKey},
		{"plugin secrets, key behind", pluginOnly, seatKey, seatKey},
		{"the empty object, key behind", `{}`, seatKey, seatKey},
		{"MCP server logins, no key", mcpOnly, "", ""},
		{"MCP client secrets, no key", clientOnly, "", ""},
		{"the empty object, no key", `{}`, "", ""},
		{"a login beside the MCP logins is the login", loginBesideMCP, seatKey, loginBesideMCP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fh := testutil.BuildFixtureHome(t)
			writeFile(t, fh.CredentialsFile, tc.file)
			if err := ccfile.UpdateGlobalConfig(func(c map[string]any) {
				delete(c, "primaryApiKey")
				if tc.key != "" {
					c["primaryApiKey"] = tc.key
				}
			}); err != nil {
				t.Fatal(err)
			}
			s := newStore(t, t.TempDir(), nil)

			got, err := s.ReadActive()
			if err != nil {
				t.Fatalf("ReadActive: err=%v", err)
			}
			if got != tc.want {
				t.Fatalf("ReadActive = %q, want %q", got, tc.want)
			}
		})
	}
}

// -- a switch onto an API key keeps the seat-wide part -----------------------

func TestWriteActive_APIKeyKeepsTheSeatWidePart_FileMode(t *testing.T) {
	for _, tc := range []struct{ name, live, want string }{
		{"a login beside MCP server logins", loginBesideMCP, mcpOnly},
		{"a login beside MCP client secrets", `{"claudeAiOauth":{"accessToken":"live-access"},"mcpOAuthClientConfig":{"srv|1111":{"clientSecret":"cs-fixture"}},"trustedDeviceToken":"device-live"}`, clientOnly},
		{"a login beside plugin secrets", loginAndPlugin, pluginOnly},
		{"seat-wide keys only", seatWideBoth, seatWideBoth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fh := testutil.BuildFixtureHome(t)
			writeFile(t, fh.CredentialsFile, tc.live)
			s := newStore(t, t.TempDir(), nil)

			if err := s.WriteActive(seatKey); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(fh.CredentialsFile)
			if err != nil {
				t.Fatalf("the seat-wide keys went with the OAuth login: %v", err)
			}
			if string(raw) != tc.want {
				t.Fatalf("credentials file = %s, want the seat-wide part alone %s", raw, tc.want)
			}
			if got, _ := s.ReadActive(); got != seatKey {
				t.Fatalf("ReadActive = %q, want the managed key", got)
			}
		})
	}
}

func TestWriteActive_APIKeyWithoutASeatWidePartClearsTheFile(t *testing.T) {
	for _, live := range []string{
		storedAcct,     // a login and nothing seat-wide
		`{"mcpOAuth":`, // malformed: nothing can be kept
	} {
		fh := testutil.BuildFixtureHome(t)
		writeFile(t, fh.CredentialsFile, live)
		s := newStore(t, t.TempDir(), nil)

		if err := s.WriteActive(seatKey); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(fh.CredentialsFile); err == nil {
			t.Fatalf("live %q: a credential with no seat-wide part must be cleared whole", live)
		}
	}
}

// -- a slot backup holds the account part only -------------------

func assertAccountOnly(t *testing.T, what, text string) {
	t.Helper()
	if strings.Contains(text, "mcpOAuth") || strings.Contains(text, "pluginSecrets") || !strings.Contains(text, `"refreshToken":"live-refresh"`) {
		t.Fatalf("%s = %s, want the account part without seat-wide keys", what, text)
	}
}

func TestWriteBackup_StoresTheAccountPartOnly(t *testing.T) {
	s := newStore(t, t.TempDir(), nil)
	if err := s.WriteBackup("2", "bob@e.com", loginBesideMCP); err != nil {
		t.Fatal(err)
	}
	raw, ok := s.decodeEnc(s.backupEncPath("2", "bob@e.com"), "read")
	if !ok {
		t.Fatal("no .enc written")
	}
	assertAccountOnly(t, "stored .enc", raw)
}

// TestReadBackup_SetsALegacySlotsSeatWideKeysAside: a slot stored before the
// split reads as its account part from the .enc, and its stored bytes stay
// until the slot's next write.
func TestReadBackup_SetsALegacySlotsSeatWideKeysAside(t *testing.T) {
	s := newStore(t, t.TempDir(), nil)
	path := s.backupEncPath("2", "bob@e.com")
	if err := os.MkdirAll(s.credentialsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, b64(loginBesideMCP))
	got, err := s.ReadBackup("2", "bob@e.com")
	if err != nil {
		t.Fatal(err)
	}
	assertAccountOnly(t, "ReadBackup", got)
	onDisk, _ := os.ReadFile(path)
	if string(onDisk) != b64(loginBesideMCP) {
		t.Fatal("ReadBackup rewrote the slot; it must leave the bytes until the next write")
	}
}

// A slot stored with plugin secrets reads without them, and its next write
// drops them.
func TestBackupHoldsNoPluginSecrets(t *testing.T) {
	s := newStore(t, t.TempDir(), nil)
	path := s.backupEncPath("2", "bob@e.com")
	if err := os.MkdirAll(s.credentialsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, b64(loginAndPlugin))
	got, err := s.ReadBackup("2", "bob@e.com")
	if err != nil {
		t.Fatal(err)
	}
	assertAccountOnly(t, "ReadBackup", got)
	if err := s.WriteBackup("2", "bob@e.com", loginAndPlugin); err != nil {
		t.Fatal(err)
	}
	raw, _ := s.decodeEnc(path, "read")
	assertAccountOnly(t, "stored .enc", raw)
}

// A stash entry holds the account part only, whichever of the seat-wide keys
// the displaced file held.
func TestWriteUnclaimed_StoresTheAccountPartOnly(t *testing.T) {
	const login = `{"claudeAiOauth":{"accessToken":"live-access","refreshToken":"live-refresh"}}`
	loginAndClient := strings.TrimSuffix(login, "}") + "," + strings.TrimPrefix(clientOnly, "{")
	for name, live := range map[string]string{"mcpOAuth": loginBesideMCP, "mcpOAuthClientConfig": loginAndClient, "pluginSecrets": loginAndPlugin} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t, t.TempDir(), nil)
			id, err := s.WriteUnclaimed(live, nil)
			if err != nil {
				t.Fatal(err)
			}
			if entry, _ := s.decodeEnc(s.stashEntryPath(id), "read"); entry != login {
				t.Errorf("stash entry = %s, want the login alone %s", entry, login)
			}
		})
	}
}

// -- WriteActiveAccount: the live plugin secrets win over a stored copy -------

func TestWriteActiveAccount_PluginSecretsAreTheLiveOnes(t *testing.T) {
	stored := strings.Replace(storedAcct, `,"trustedDeviceToken"`, `,"pluginSecrets":{"deployer@acme-tools":{"api_token":"stored-value"}},"trustedDeviceToken"`, 1)
	for _, tc := range []struct{ name, stored, live, want string }{
		{"live over a stored login without any", storedAcct, loginAndPlugin, "live-value"},
		{"live over a stored copy", stored, loginAndPlugin, "live-value"},
		{"none live, a stored copy", stored, loginBesideMCP, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fh := testutil.BuildFixtureHome(t)
			writeFile(t, fh.CredentialsFile, tc.live)
			s := newStore(t, t.TempDir(), nil)
			if err := s.WriteActiveAccount(tc.stored); err != nil {
				t.Fatal(err)
			}
			raw, _ := os.ReadFile(fh.CredentialsFile)
			m := decodeCreds(t, string(raw))
			secrets, _ := m["pluginSecrets"].(map[string]any)
			plugin, _ := secrets["deployer@acme-tools"].(map[string]any)
			if got, _ := plugin["api_token"].(string); got != tc.want {
				t.Errorf("live plugin secret = %q, want %q: %s", got, tc.want, raw)
			}
			if !strings.Contains(string(raw), "stored-access") {
				t.Errorf("the stored login is not live: %s", raw)
			}
		})
	}
}
