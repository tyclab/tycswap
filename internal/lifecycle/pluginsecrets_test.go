//go:build linux

// Plugin secrets are the machine's: a capture and a sign-in store none, and a
// sign-in into a login directory in use keeps that directory's own.
package lifecycle

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
)

func withPluginSecret(creds, value string) string {
	return strings.TrimSuffix(creds, "}") + `,"pluginSecrets":{"deployer@acme-tools":{"api_token":"` + value + `"}}}`
}

func TestAddStoresNoPluginSecrets(t *testing.T) {
	s := newStore(t)
	login := planCreds("at-1", "rt-1", "max")
	live := withPluginSecret(login, "live-value")
	seedLiveLogin(t, s, "alice@example.com", "", "", "uuid-a", live)
	for _, step := range []string{"a new account", "a refresh in place"} {
		if err := AddAccount(s, nil, false, nil); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if stored, _ := s.ReadAccountCredentials("1", "alice@example.com"); !strings.Contains(stored, "at-1") || strings.Contains(stored, "pluginSecrets") {
			t.Errorf("%s: stored login = %s, want the login alone", step, stored)
		}
	}
	if got := readFile(t, filepath.Join(s.Home, ".claude", ".credentials.json")); got != live {
		t.Errorf("add changed the live credentials file: %s", got)
	}
}

func TestLoginDirMaterialHoldsNoPluginSecrets(t *testing.T) {
	src := signIn(t, "b@example.com", withPluginSecret(planCreds("at-2", "rt-2", "max"), "sign-in-value"))
	got, _, err := src.material(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "at-2") || strings.Contains(got, "pluginSecrets") {
		t.Errorf("material = %s, want the login alone", got)
	}
}

// A second sign-in to an own login keeps the plugin secrets a session set in
// that login's directory.
func TestOwnLoginSignInKeepsThePluginSecrets(t *testing.T) {
	s := fableMarkStore(t)
	if _, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-own", "rt-own", "max")), ip(2)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.MythosLoginDir(s.BackupDir(), "b@example.com", ""), ccfile.CredentialsFileName)
	if err := os.WriteFile(path, []byte(withPluginSecret(readFile(t, path), "own-value")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-own2", "rt-own2", "max")), ip(2)); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); !strings.Contains(got, "at-own2") || !strings.Contains(got, "own-value") {
		t.Errorf("own login = %s, want the new login beside the directory's plugin secrets", got)
	}
}

func TestFableSignInKeepsTheStoresPluginSecrets(t *testing.T) {
	s := fableLifecycleStore(t)
	if _, err := AddFableLogin(s, signIn(t, "a@example.com", planCreds("at-f1", "rt-f1", "max")), nil); err != nil {
		t.Fatal(err)
	}
	f := s.ForFable()
	if _, err := switching.SwitchFable(f, "1", switching.FableSwitchOptions{}); err != nil {
		t.Fatal(err)
	}
	live, _ := f.Creds.ReadActive()
	writeFableLive(t, s, withPluginSecret(live, "store-value"))
	fresh := planCreds("at-f1b", "rt-f1b", "max")
	if _, err := AddFableLogin(s, signIn(t, "a@example.com", fresh), ip(1)); err != nil {
		t.Fatal(err)
	}
	live, _ = f.Creds.ReadActive()
	if oauth.ExtractAccessToken(live) != "at-f1b" || !strings.Contains(live, "store-value") {
		t.Errorf("Fable store = %s, want the new login beside the store's plugin secrets", live)
	}
	if got := fableLoginOf(t, s, "1", "a@example.com"); got != fresh {
		t.Errorf("Fable login = %s, want the sign-in alone", got)
	}
}

// The store's login is of its last install only, so the sign-in keeps a copy.
func TestFableSignInStashesTheLoginAlone(t *testing.T) {
	s := withFableLogins(t, "2")
	s.OAuth = &oauth.FakeClient{ProfileFn: func(context.Context, string) *oauth.Identity { return nil }}
	rotated := planCreds("at-f2-rotated", "rt-f2-rotated", "max")
	withMCP := strings.TrimSuffix(rotated, "}") + `,"mcpOAuth":{"srv":{"accessToken":"live-mcp"}},"mcpOAuthClientConfig":{"srv":{"clientSecret":"live-client"}}}`
	putFableStore(t, s, withPluginSecret(withMCP, "store-value"))
	if _, err := AddFableLogin(s, signIn(t, "b@example.com", planCreds("at-f2-new", "rt-f2-new", "max")), nil); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(s.ForFable().CredentialsDir, ".unclaimed-*.enc"))
	if len(files) != 1 {
		t.Fatalf("stash files %v, want one", files)
	}
	entry, err := base64.StdEncoding.DecodeString(readFile(t, files[0]))
	if err != nil {
		t.Fatal(err)
	}
	if !oauth.SameAccountBlock(string(entry), rotated) {
		t.Errorf("stash entry = %s, want the login %s", entry, rotated)
	}
	for _, key := range []string{"mcpOAuth", "mcpOAuthClientConfig", "pluginSecrets"} {
		if strings.Contains(string(entry), `"`+key+`"`) {
			t.Errorf("stash entry holds %s: %s", key, entry)
		}
	}
}
