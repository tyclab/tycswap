//go:build linux

package reporting

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/testutil"
)

// The no-start mark in list and list --json: "(no start)" and "noStart": true
// on the marked account alone, no startLogin, and schema version 2 on every
// shape of list --json, the empty one included.
func TestNoStartShown(t *testing.T) {
	t.Run("One marked and one unmarked account", func(t *testing.T) {
		s := newStore(t, testutil.FixedClock(t, fixedNow), nil)
		writeSequenceRaw(t, s, `{
  "activeAccountNumber": null, "lastUpdated": "x", "sequence": [1, 2],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": "", "organizationName": ""},
    "2": {"email": "bob@example.com", "organizationUuid": "", "organizationName": "", "noStart": true}
  }
}`)
		infos := BuildAccountsInfo(s)
		var buf bytes.Buffer
		renderAccounts(&buf, s, infos, CollectUsageEntries(s, infos, nil), false)
		out := buf.String()
		if !strings.Contains(out, "2: bob@example.com [personal] (no start)") || strings.Count(out, "(no start)") != 1 {
			t.Fatalf("list:\n%s", out)
		}
		got, err := ListAccounts(s, false, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		payload := got.(map[string]any)
		if payload["schemaVersion"] != 2 {
			t.Fatalf("schemaVersion %v", payload["schemaVersion"])
		}
		for _, row := range payload["accounts"].([]any) {
			r := row.(map[string]any)
			value, marked := r["noStart"]
			if want := r["number"] == 2; marked != want || marked && value != true {
				t.Errorf("row %v noStart = %v (%v)", r["number"], value, marked)
			}
			if _, legacy := r["startLogin"]; legacy {
				t.Errorf("row %v carries startLogin", r["number"])
			}
		}
	})

	t.Run("Empty list emits schema version 2", func(t *testing.T) {
		for name, write := range map[string]func(*testing.T, string){
			"no roster file": func(*testing.T, string) {},
			"a roster without accounts": func(t *testing.T, path string) {
				if err := os.WriteFile(path, []byte(`{"activeAccountNumber": null, "lastUpdated": "x", "sequence": [], "accounts": {}}`), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		} {
			t.Run(name, func(t *testing.T) {
				s := newStore(t, testutil.FixedClock(t, fixedNow), nil)
				write(t, s.SequenceFile)
				got, err := ListAccounts(s, false, true, nil)
				if err != nil {
					t.Fatal(err)
				}
				if payload := got.(map[string]any); payload["schemaVersion"] != 2 || len(payload["accounts"].([]any)) != 0 {
					t.Fatalf("payload %s", mustJSON(t, got))
				}
			})
		}
	})
}

// A list on a roster with start marks of an earlier version and an entry
// without its organization field writes the roster once, filled and in its
// converted form, and logs the accounts that carried the start mark.
func TestListWritesConvertedRoster(t *testing.T) {
	s := newStore(t, testutil.FixedClock(t, fixedNow), nil)
	writeSequenceRaw(t, s, `{
  "activeAccountNumber": null, "lastUpdated": "x", "sequence": [1, 2, 3],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": "", "organizationName": "", "startLogin": true},
    "2": {"email": "bob@example.com"},
    "3": {"email": "key@example.com", "organizationUuid": "", "organizationName": "", "kind": "api_key"}
  }
}`)
	got, err := ListAccounts(s, false, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range got.(map[string]any)["accounts"].([]any) {
		r := row.(map[string]any)
		if _, marked := r["noStart"]; marked != (r["number"] == 2) {
			t.Errorf("row %v noStart %v", r["number"], marked)
		}
	}
	raw, err := os.ReadFile(s.SequenceFile)
	if err != nil {
		t.Fatal(err)
	}
	written := string(raw)
	if strings.Contains(written, `"startLogin"`) || strings.Count(written, `"noStart": true`) != 1 || strings.Count(written, `"organizationUuid"`) != 3 {
		t.Fatalf("written roster:\n%s", written)
	}
	if _, err := ListAccounts(s, false, true, nil); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(s.SequenceFile); string(again) != written {
		t.Fatal("a second list wrote the roster again")
	}
	log, _ := os.ReadFile(filepath.Join(s.BackupDir(), "tycswap.log"))
	if lines := strings.Count(string(log), "Converted the start marks of"); lines != 1 || !strings.Contains(string(log), ": Account-1 carried startLogin") {
		t.Fatalf("log:\n%s", log)
	}
}
