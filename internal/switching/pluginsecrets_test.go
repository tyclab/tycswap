//go:build linux

// Plugin secrets stay with the machine: a switch carries the live file's
// pluginSecrets over, and no stored login keeps or brings one.
package switching

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/storenames"
)

// withPluginSecret returns creds with the pluginSecrets `claude plugin
// configure` writes for one sensitive option of one plugin.
func withPluginSecret(creds, value string) string {
	return strings.TrimSuffix(creds, "}") + `,"pluginSecrets":{"deployer@acme-tools":{"api_token":"` + value + `"}}}`
}

// pluginSecretIn returns the option withPluginSecret set, "" without any pluginSecrets.
func pluginSecretIn(t *testing.T, creds string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(creds), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, creds)
	}
	secrets, present := m["pluginSecrets"]
	if !present {
		return ""
	}
	plugin, _ := secrets.(map[string]any)["deployer@acme-tools"].(map[string]any)
	value, _ := plugin["api_token"].(string)
	if value == "" {
		t.Fatalf("pluginSecrets lost its shape: %v", secrets)
	}
	return value
}

func assertLive(t *testing.T, s *store.Store, access, secret string) {
	t.Helper()
	live := readActiveCreds(t, s)
	if got := oauth.ExtractAccessToken(live); got != access {
		t.Errorf("live login = %q, want %q", got, access)
	}
	if got := pluginSecretIn(t, live); got != secret {
		t.Errorf("live plugin secret = %q, want %q: %s", got, secret, live)
	}
}

func TestSwitchKeepsPluginSecrets(t *testing.T) {
	for name, force := range map[string]bool{"a switch": false, "a forced activation": true} {
		t.Run(name, func(t *testing.T) {
			s, _, _, live := mcpSwitchFixture(t)
			seedLive(t, s, "a@x.com", "", withPluginSecret(live, "live-value"))
			if _, err := SwitchTo(s, "2", true, force); err != nil {
				t.Fatalf("SwitchTo: %v", err)
			}
			assertLive(t, s, "b2", "live-value")
			if mcpTokenOf(t, readActiveCreds(t, s), "srv|1111") != "mcp-live" {
				t.Error("the live mcpOAuth did not survive beside the plugin secrets")
			}
			for _, entry := range unclaimedEntries(t, s) {
				if got := pluginSecretIn(t, entry); got != "" {
					t.Errorf("the stash of the displaced login holds the plugin secret %q", got)
				}
			}
		})
	}
}

// The stored file is written as an earlier release's capture left it, not
// through WriteAccountCredentials, which stores the account part only.
func TestStoredPluginSecretsDoNotComeBack(t *testing.T) {
	for _, tc := range []struct{ name, live string }{
		{"the live file holds another one", "live-value"},
		{"the live file holds none", ""},
	} {
		for name, force := range map[string]bool{"a switch": false, "a forced activation": true} {
			t.Run(tc.name+", "+name, func(t *testing.T) {
				s, _, backup2, live := mcpSwitchFixture(t)
				if tc.live != "" {
					seedLive(t, s, "a@x.com", "", withPluginSecret(live, tc.live))
				}
				stored := base64.StdEncoding.EncodeToString([]byte(withPluginSecret(backup2, "stored-value")))
				if err := os.WriteFile(filepath.Join(s.CredentialsDir, storenames.CredsFile("2", "b@x.com")), []byte(stored), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := SwitchTo(s, "2", true, force); err != nil {
					t.Fatalf("SwitchTo: %v", err)
				}
				assertLive(t, s, "b2", tc.live)
			})
		}
	}
}

func TestSwitchBacksUpNoPluginSecrets(t *testing.T) {
	s, _, _, _ := mcpSwitchFixture(t)
	seedLive(t, s, "a@x.com", "", withPluginSecret(oauthCreds("a1-rotated", "ref1"), "live-value"))
	if _, err := SwitchTo(s, "2", true, false); err != nil {
		t.Fatalf("SwitchTo: %v", err)
	}
	stored, _ := s.ReadAccountCredentials("1", "a@x.com")
	if oauth.ExtractAccessToken(stored) != "a1-rotated" {
		t.Fatalf("outgoing backup = %q, want the rotated account", stored)
	}
	if got := pluginSecretIn(t, stored); got != "" {
		t.Fatalf("the outgoing backup holds the plugin secret %q", got)
	}
}

// A plugin configured since the backup was taken is no change of account.
func TestClassifyOutgoingIgnoresPluginSecrets(t *testing.T) {
	s, backup1, _, _ := mcpSwitchFixture(t)
	data, err := s.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	if kind, _ := classifyOutgoing(s, "1", "a@x.com", withPluginSecret(backup1, "live-value"), nil, data); kind != "own-bytes" {
		t.Fatalf("kind = %q, want own-bytes", kind)
	}
}

func TestSwitchFableKeepsTheStoresPluginSecrets(t *testing.T) {
	s, f := fableSwitchStore(t)
	rotated := planCreds("at-f1b", "rt-f1b", "max")
	setFableLive(t, s, withPluginSecret(rotated, "store-value"))
	if err := s.RecordFableLive("1", rotated); err != nil {
		t.Fatal(err)
	}
	if _, err := SwitchFable(f, "2", FableSwitchOptions{Actor: "hand"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(fableStorePath(s))
	if want := withPluginSecret(planCreds("at-f2", "rt-f2", "max"), "store-value"); !sameJSON(string(raw), want) {
		t.Errorf("store = %s, want %s", raw, want)
	}
	if got, _ := f.ReadAccountCredentials("1", fableEmails["1"]); !sameJSON(got, rotated) {
		t.Errorf("1's Fable login = %s, want the rotated login alone", got)
	}
}

func TestRetireLeavesThePluginSecretsInTheProfile(t *testing.T) {
	s := groupFixture(t)
	opus := seedGroupHolding(t, s, groups.Opus, "1", withPluginSecret(groupCreds("max", "a1-new", "r1"), "group-value"))
	if _, err := RetireGroup(opus); err != nil {
		t.Fatal(err)
	}
	backup, _ := s.ReadAccountCredentials("1", "one@x.com")
	if oauth.ExtractAccessToken(backup) != "a1-new" || pluginSecretIn(t, backup) != "" {
		t.Errorf("backup = %s, want the group's login alone", backup)
	}
	left, _ := opus.Creds.ReadActive()
	if want := `{"pluginSecrets":{"deployer@acme-tools":{"api_token":"group-value"}}}`; left != want {
		t.Errorf("profile holds %s, want the plugin secrets alone", left)
	}
}
