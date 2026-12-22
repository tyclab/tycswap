//go:build linux

// Plugin secrets stay with the machine: a switch carries the live file's
// pluginSecrets over, and no stored or stashed login keeps or brings one.
package switching

import (
	"context"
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

// pluginSecrets is the value `claude plugin configure` writes for the
// sensitive options of two plugins.
func pluginSecrets(value string) string {
	return `{"deployer@acme-tools":{"api_token":"` + value + `","signing_key":"` + value + `-key"},"notifier@acme-tools":{"webhook":"` + value + `-hook"}}`
}

func withPluginSecrets(creds, value string) string {
	return strings.TrimSuffix(creds, "}") + `,"pluginSecrets":` + pluginSecrets(value) + `}`
}

// withMachineKeys returns creds with every key that is the machine's.
func withMachineKeys(creds string) string {
	return withPluginSecrets(strings.TrimSuffix(creds, "}")+`,"mcpOAuth":{"srv":{"accessToken":"live-mcp"}},"mcpOAuthClientConfig":{"srv":{"clientSecret":"live-client"}}}`, "live-value")
}

// pluginSecretsIn returns the whole pluginSecrets of creds, "" without any.
func pluginSecretsIn(t *testing.T, creds string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(creds), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, creds)
	}
	secrets, present := m["pluginSecrets"]
	if !present {
		return ""
	}
	text, err := json.Marshal(secrets)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// assertStashed: the store's stash is one entry, login and nothing beside it.
func assertStashed(t *testing.T, s *store.Store, login string) {
	t.Helper()
	entries := unclaimedEntries(t, s)
	if len(entries) != 1 {
		t.Fatalf("stash = %v, want one entry", entries)
	}
	if !sameJSON(entries[0], login) {
		t.Errorf("stash entry = %s, want the login alone %s", entries[0], login)
	}
}

// assertLive: access is live beside the plugin secrets set with value, or beside
// none when value is "".
func assertLive(t *testing.T, s *store.Store, access, value string) {
	t.Helper()
	live := readActiveCreds(t, s)
	if got := oauth.ExtractAccessToken(live); got != access {
		t.Errorf("live login = %q, want %q", got, access)
	}
	want := ""
	if value != "" {
		want = pluginSecrets(value)
	}
	if got := pluginSecretsIn(t, live); got != want {
		t.Errorf("live plugin secrets = %q, want %q: %s", got, want, live)
	}
}

func TestSwitchKeepsPluginSecrets(t *testing.T) {
	for name, force := range map[string]bool{"a switch": false, "a forced activation": true} {
		t.Run(name, func(t *testing.T) {
			s, backup1, _, live := mcpSwitchFixture(t)
			seedLive(t, s, "a@x.com", "", withPluginSecrets(live, "live-value"))
			if _, err := SwitchTo(s, "2", true, force); err != nil {
				t.Fatalf("SwitchTo: %v", err)
			}
			assertLive(t, s, "b2", "live-value")
			if mcpTokenOf(t, readActiveCreds(t, s), "srv|1111") != "mcp-live" {
				t.Error("the live mcpOAuth did not survive beside the plugin secrets")
			}
			if force {
				assertStashed(t, s, backup1)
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
					seedLive(t, s, "a@x.com", "", withPluginSecrets(live, tc.live))
				}
				stored := base64.StdEncoding.EncodeToString([]byte(withPluginSecrets(backup2, "stored-value")))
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
	seedLive(t, s, "a@x.com", "", withPluginSecrets(oauthCreds("a1-rotated", "ref1"), "live-value"))
	if _, err := SwitchTo(s, "2", true, false); err != nil {
		t.Fatalf("SwitchTo: %v", err)
	}
	stored, _ := s.ReadAccountCredentials("1", "a@x.com")
	if oauth.ExtractAccessToken(stored) != "a1-rotated" {
		t.Fatalf("outgoing backup = %q, want the rotated account", stored)
	}
	if got := pluginSecretsIn(t, stored); got != "" {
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
	if kind, _ := classifyOutgoing(s, "1", "a@x.com", withPluginSecrets(backup1, "live-value"), nil, data); kind != "own-bytes" {
		t.Fatalf("kind = %q, want own-bytes", kind)
	}
}

func TestSwitchFableKeepsTheStoresPluginSecrets(t *testing.T) {
	s, f := fableSwitchStore(t)
	rotated := planCreds("at-f1b", "rt-f1b", "max")
	setFableLive(t, s, withPluginSecrets(rotated, "store-value"))
	if err := s.RecordFableLive("1", rotated); err != nil {
		t.Fatal(err)
	}
	if _, err := SwitchFable(f, "2", FableSwitchOptions{Actor: "hand"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(fableStorePath(s))
	if want := withPluginSecrets(planCreds("at-f2", "rt-f2", "max"), "store-value"); !sameJSON(string(raw), want) {
		t.Errorf("store = %s, want %s", raw, want)
	}
	if got, _ := f.ReadAccountCredentials("1", fableEmails["1"]); !sameJSON(got, rotated) {
		t.Errorf("1's Fable login = %s, want the rotated login alone", got)
	}
}

func TestRetireLeavesThePluginSecretsInTheProfile(t *testing.T) {
	s := groupFixture(t)
	opus := seedGroupHolding(t, s, groups.Opus, "1", withPluginSecrets(groupCreds("max", "a1-new", "r1"), "group-value"))
	if _, err := RetireGroup(opus); err != nil {
		t.Fatal(err)
	}
	backup, _ := s.ReadAccountCredentials("1", "one@x.com")
	if oauth.ExtractAccessToken(backup) != "a1-new" || pluginSecretsIn(t, backup) != "" {
		t.Errorf("backup = %s, want the group's login alone", backup)
	}
	left, _ := opus.Creds.ReadActive()
	if want := `{"pluginSecrets":` + pluginSecrets("group-value") + `}`; left != want {
		t.Errorf("profile holds %s, want the plugin secrets alone", left)
	}
}

func TestSwitchFableStashesTheLoginAlone(t *testing.T) {
	t.Run("an unknown login", func(t *testing.T) {
		s, f := fableSwitchStore(t)
		stranger := planCreds("at-x", "rt-x", "max")
		setFableLive(t, s, withMachineKeys(stranger))
		if _, err := SwitchFable(f, "2", FableSwitchOptions{}); err != nil {
			t.Fatal(err)
		}
		assertStashed(t, f, stranger)
	})
	t.Run("the last install's login", func(t *testing.T) {
		s, f := fableSwitchStore(t)
		if _, err := SwitchFable(f, "1", FableSwitchOptions{}); err != nil {
			t.Fatal(err)
		}
		f.OAuth = &oauth.FakeClient{ProfileFn: func(context.Context, string) *oauth.Identity { return nil }}
		rotated := planCreds("at-f1-rotated", "rt-f1-rotated", "max")
		setFableLive(t, s, withMachineKeys(rotated))
		if _, err := SwitchFable(f, "2", FableSwitchOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, _ := f.ReadAccountCredentials("1", fableEmails["1"]); !sameJSON(got, rotated) {
			t.Fatalf("precondition: 1's Fable login = %s, want the rotated one", got)
		}
		assertStashed(t, f, rotated)
	})
}

func TestDefaultSwitchStashesTheLastInstallAlone(t *testing.T) {
	s, rotated := fableSessionConfig(t, true, true)
	seedLive(t, s, fableEmails["2"], "org-2", withMachineKeys(rotated))
	if _, err := SwitchTo(s, "5", true, false); err != nil {
		t.Fatal(err)
	}
	assertStashed(t, s, rotated)
}

// Without a refresh token the fingerprint is taken over the whole text: the
// entry of a displaced setup token is found by the token alone.
func TestStashedSetupTokenIsNamedByTheLoginAlone(t *testing.T) {
	s, _, _, _ := mcpSwitchFixture(t)
	login := `{"claudeAiOauth":{"accessToken":"setup-token"}}`
	if _, err := stashLiveCredential(s, withMachineKeys(login), "test", "1", nil); err != nil {
		t.Fatal(err)
	}
	if !s.Creds.HasUnclaimed(*oauth.CredentialFingerprint(login)) {
		t.Error("no stash entry is named by the login's fingerprint")
	}
}
