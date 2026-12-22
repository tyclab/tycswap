//go:build linux

// Plugin secrets are the machine's: a token refresh keeps them in the live
// file and out of the stored login, and a login taken off a profile leaves
// them there.
package store

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/oauth"
)

func withPluginSecret(creds, value string) string {
	return strings.TrimSuffix(creds, "}") + `,"pluginSecrets":{"deployer@acme-tools":{"api_token":"` + value + `"}}}`
}

// rotating answers a refresh as the token endpoint's client does: the sent
// credential with new tokens, every other key kept.
func rotating(old, renewed string) *oauth.FakeClient {
	return &oauth.FakeClient{RefreshFn: func(_ context.Context, creds string) oauth.RefreshOutcome {
		return oauth.RefreshOutcome{Credentials: strings.NewReplacer("at-"+old, "at-"+renewed, "rt-"+old, "rt-"+renewed).Replace(creds)}
	}}
}

func TestRefreshDefaultLiveKeepsPluginSecretsOutOfTheSlot(t *testing.T) {
	const email = "user1@example.com"
	login := lineageCreds("at-1", "rt-1")
	live := withPluginSecret(login, "live-value")
	for name, held := range map[string]string{"read as it is": live, "read before the plugin was configured": login} {
		t.Run(name, func(t *testing.T) {
			s := twoSlotStore(t)
			writeLiveCreds(t, s, live)
			if _, err := s.RefreshDefaultLiveGuarded(context.Background(), rotating("1", "1b"), "1", email, held); err != nil {
				t.Fatal(err)
			}
			if got, _ := s.Creds.ReadActive(); !strings.Contains(got, "rt-1b") || !strings.Contains(got, "live-value") {
				t.Errorf("live = %s, want the successor beside the plugin secrets", got)
			}
			if got, _ := s.ReadAccountCredentials("1", email); !strings.Contains(got, "rt-1b") || strings.Contains(got, "pluginSecrets") {
				t.Errorf("slot 1 = %s, want the successor alone", got)
			}
		})
	}
}

func TestRefreshFableLiveKeepsPluginSecretsOutOfTheLogin(t *testing.T) {
	s := fableFixture(t)
	putFableLogin(t, s, "2", fableCreds("at-f2", "rt-f2"))
	held := withPluginSecret(fableCreds("at-f2", "rt-f2"), "store-value")
	putFableLive(t, s, held)
	if out := s.RefreshFableLiveGuarded(context.Background(), rotating("f2", "f2b"), "2", fableEmails["2"], held); out.Credentials == "" {
		t.Fatalf("outcome %+v", out)
	}
	if raw, _ := os.ReadFile(fableStoreFile(s)); !strings.Contains(string(raw), "rt-f2b") || !strings.Contains(string(raw), "store-value") {
		t.Errorf("store = %s, want the successor beside the plugin secrets", raw)
	}
	if got, _ := mustFable(t, s).ReadAccountCredentials("2", fableEmails["2"]); !strings.Contains(got, "rt-f2b") || strings.Contains(got, "pluginSecrets") {
		t.Errorf("Fable login = %s, want the successor alone", got)
	}
}

func TestLegacyReleaseKeepsPluginSecretsInTheProfile(t *testing.T) {
	s, dir, _ := releaseFixture(t)
	value := withPluginSecret(`{"claudeAiOauth":{"accessToken":"old-access","refreshToken":"old-refresh"}}`, "profile-value")
	if err := os.WriteFile(filepath.Join(dir, ccfile.CredentialsFileName), []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Lock.With(func() error {
		candidate, err := s.LegacyReleaseCandidate("1")
		if err != nil {
			return err
		}
		return s.ReleaseLegacyAccount(candidate, func(string) error { return nil })
	}); err != nil {
		t.Fatal(err)
	}
	if left, _, err := s.ReadProfileCredentials(dir); err != nil || left != `{"pluginSecrets":{"deployer@acme-tools":{"api_token":"profile-value"}}}` {
		t.Errorf("profile = %q, %v; want the plugin secrets alone", left, err)
	}
}

func TestDefaultHandoffLeavesThePluginSecrets(t *testing.T) {
	s, journal := handoffSeat(t, handoffEmail, "org-six", withPluginSecret(handoffCreds("5"), "live-value"))
	journal.DefaultCredential.Text = withPluginSecret(handoffCreds("5"), "live-value")
	if err := s.ClearDefaultForGroup(journal); err != nil {
		t.Fatal(err)
	}
	if left, _ := defaultState(t, s); left != `{"pluginSecrets":{"deployer@acme-tools":{"api_token":"live-value"}}}` {
		t.Errorf("default store = %q, want the plugin secrets alone", left)
	}
}

// The login in use of an earlier sign-in is stashed. Without a refresh token
// the fingerprint is taken over the whole text: the entry is found by the
// login alone.
func TestStashedEarlierSignInIsTheLoginAlone(t *testing.T) {
	const email = "user1@example.com"
	s := twoSlotStore(t)
	end := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	if err := s.WriteAccountCredentials("1", email, endingCreds("stored", end.AddDate(0, 0, 20))); err != nil {
		t.Fatal(err)
	}
	login := `{"claudeAiOauth":{"accessToken":"at-old","refreshTokenExpiresAt":` + strconv.FormatInt(end.UnixMilli(), 10) + `}}`
	if took, err := s.BackUpLiveLogin("1", email, withPluginSecret(withMCP(login), "live-value")); err != nil || took {
		t.Fatalf("stored the live login: %v, %v", took, err)
	}
	if !s.stashed(login) {
		t.Error("no stash entry is named by the login's fingerprint")
	}
	files, _ := filepath.Glob(filepath.Join(s.CredentialsDir, ".unclaimed-*.enc"))
	if len(files) != 1 {
		t.Fatalf("stash files %v, want one", files)
	}
	raw, _ := os.ReadFile(files[0])
	if entry, err := base64.StdEncoding.DecodeString(string(raw)); err != nil || string(entry) != login {
		t.Errorf("stash entry = %s, %v; want %s", entry, err, login)
	}
}
