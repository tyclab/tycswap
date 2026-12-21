//go:build linux

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An export of a roster with start marks of an earlier version and entries
// without their organization field reads one snapshot: through the real
// transfer adapter, bulk and for one named account, the live account's
// credentials go out (its organization known only from the live login),
// every entry carries its organization and the mark it is read with, and
// sequence.json stays byte for byte as it was.
func TestNoStartExportReadsOneSnapshot(t *testing.T) {
	sw := fixtureSwitcher(t)
	useSwitcher(t, sw)
	roster := `{
  "activeAccountNumber": 1,
  "lastUpdated": "2026-07-17T08:46:09Z",
  "sequence": [1, 2, 3, 5],
  "accounts": {
    "1": {"email": "alice@example.com", "uuid": "", "added": "2026-07-17T08:45:45Z", "startLogin": true},
    "2": {"email": "bob@example.com", "uuid": "", "organizationUuid": "", "organizationName": "", "added": "2026-07-17T08:46:08Z", "alias": "dev"},
    "3": {"email": "key@example.com", "uuid": "", "organizationUuid": "", "organizationName": "", "added": "2026-07-17T08:46:08Z", "kind": "api_key"},
    "5": {"email": "carol@example.com", "uuid": "", "added": "2026-07-17T08:46:08Z", "disabled": true}
  }
}`
	writeFile(t, sw.SequenceFile, roster)
	writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"alice@example.com","organizationUuid":"org-a","organizationName":"Org A"}}`)
	writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), `{"claudeAiOauth":{"accessToken":"at-live","refreshToken":"rt-live","expiresAt":4102444800000,"scopes":["user:inference"]}}`)
	if err := sw.Creds.WriteBackup("1", "alice@example.com", `{"claudeAiOauth":{"accessToken":"at-backup","refreshToken":"rt-backup","expiresAt":4102444800000,"scopes":["user:inference"]}}`); err != nil {
		t.Fatal(err)
	}
	if err := sw.WriteAccountConfig("5", "carol@example.com", `{"oauthAccount":{"emailAddress":"carol@example.com","organizationUuid":"org-c","organizationName":"Org C"}}`); err != nil {
		t.Fatal(err)
	}

	export := func(args ...string) map[string]map[string]any {
		t.Helper()
		path := filepath.Join(t.TempDir(), "accounts.tycswap")
		if code, _, errb := runCLI(t, append([]string{"export", path}, args...), false, false); code != 0 {
			t.Fatalf("export %v: exit %d, stderr %q", args, code, errb)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var env struct{ Accounts []map[string]any }
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]any{}
		for _, a := range env.Accounts {
			out[a["email"].(string)] = a
		}
		return out
	}
	wantAlice := func(t *testing.T, a map[string]any) {
		t.Helper()
		creds, _ := json.Marshal(a["credentials"])
		if !strings.Contains(string(creds), "at-live") || a["organizationUuid"] != "org-a" {
			t.Fatalf("live account exported as %v", a)
		}
		if _, marked := a["noStart"]; marked {
			t.Fatalf("the account that carried the start mark is exported marked: %v", a)
		}
	}

	t.Run("bulk", func(t *testing.T) {
		got := export()
		wantAlice(t, got["alice@example.com"])
		for email, want := range map[string]bool{"bob@example.com": true, "key@example.com": false, "carol@example.com": true} {
			if _, marked := got[email]["noStart"]; marked != want {
				t.Errorf("%s exported with noStart %v, want %v", email, marked, want)
			}
		}
		if org := got["carol@example.com"]["organizationUuid"]; org != "org-c" {
			t.Errorf("carol exported with organizationUuid %v", org)
		}
	})
	t.Run("one named account", func(t *testing.T) {
		for _, id := range []string{"alice@example.com", "1"} {
			got := export("--account", id)
			if len(got) != 1 {
				t.Fatalf("export of %s: %v", id, got)
			}
			wantAlice(t, got["alice@example.com"])
		}
		if got := export("--account", "carol@example.com"); got["carol@example.com"]["noStart"] != true || got["carol@example.com"]["organizationUuid"] != "org-c" {
			t.Fatalf("export of carol: %v", got)
		}
	})

	if after, _ := os.ReadFile(sw.SequenceFile); string(after) != roster {
		t.Fatalf("export rewrote the roster:\n%s", after)
	}
}
