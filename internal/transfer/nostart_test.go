//go:build linux

package transfer

import (
	"encoding/json"
	"strings"
	"testing"
)

// markRecord gives the fake's account num the no-start mark.
func (f *fakeAccounts) markRecord(t *testing.T, num string) {
	t.Helper()
	rec := f.record(t, num)
	rec["noStart"] = true
	f.seq.Accounts[num], _ = json.Marshal(rec)
}

// exportAll is the export of every account of f as JSON text.
func exportAll(t *testing.T, f *fakeAccounts) string {
	t.Helper()
	var err error
	stdout, _ := captureIO(t, func() { err = Export(f, "-", "", false) })
	if err != nil {
		t.Fatal(err)
	}
	return stdout
}

// exportedMarks is each exported account's noStart by email, absent when the
// entry carries no key.
func exportedMarks(t *testing.T, text string) map[string]any {
	t.Helper()
	out := map[string]any{}
	for _, a := range parseExport(t, strings.TrimSpace(text))["accounts"].([]any) {
		entry := a.(map[string]any)
		if v, ok := entry["noStart"]; ok {
			out[entry["email"].(string)] = v
		}
	}
	return out
}

func TestNoStartTravelsWithAnExport(t *testing.T) {
	t.Run("Imported on another box", func(t *testing.T) {
		src := newFakeAccounts(t)
		src.seedAccount("1", "a@example.com", "", recordOpts{creds: oauthCreds, config: bloatConfig})
		src.seedAccount("2", "b@example.com", "", recordOpts{creds: oauthCreds, config: bloatConfig})
		src.seedAccount("3", "k@example.com", "", recordOpts{kind: "api_key", creds: "sk-ant-api03-KEY", config: bloatConfig})
		src.markRecord(t, "1")
		src.markRecord(t, "3")
		text := exportAll(t, src)
		if got := exportedMarks(t, text); len(got) != 1 || got["a@example.com"] != true {
			t.Fatalf("exported marks %v", got)
		}
		dst := newFakeAccounts(t)
		if _, err := importText(t, dst, text, false); err != nil {
			t.Fatal(err)
		}
		for num, want := range map[string]bool{"1": true, "2": false, "3": false} {
			if _, marked := dst.record(t, num)["noStart"]; marked != want {
				t.Errorf("imported Account-%s marked %v, want %v", num, marked, want)
			}
		}
	})

	t.Run("Imported over a marked account", func(t *testing.T) {
		dst := newFakeAccounts(t)
		dst.seedAccount("1", "a@example.com", "", recordOpts{creds: oauthCreds, config: bloatConfig})
		dst.markRecord(t, "1")
		if _, err := importText(t, dst, envelopeJSON(nil, oauthAccount(1, "a@example.com", "")), true); err != nil {
			t.Fatal(err)
		}
		if dst.record(t, "1")["noStart"] != true {
			t.Fatalf("the local mark was lost: %v", dst.record(t, "1"))
		}
	})

	t.Run("Marked export imported with --force over an unmarked account", func(t *testing.T) {
		dst := newFakeAccounts(t)
		dst.seedAccount("1", "a@example.com", "", recordOpts{creds: oauthCreds, config: bloatConfig})
		incoming := oauthAccount(1, "a@example.com", "")
		incoming["noStart"] = true
		if _, err := importText(t, dst, envelopeJSON(nil, incoming), true); err != nil {
			t.Fatal(err)
		}
		if dst.record(t, "1")["noStart"] != true {
			t.Fatalf("the incoming mark was not applied: %v", dst.record(t, "1"))
		}
	})

	t.Run("A roster without marks", func(t *testing.T) {
		src := newFakeAccounts(t)
		src.seedAccount("1", "a@example.com", "", recordOpts{creds: oauthCreds, config: bloatConfig})
		src.seedAccount("2", "b@example.com", "", recordOpts{creds: oauthCreds, config: bloatConfig})
		text := exportAll(t, src)
		if strings.Contains(text, "noStart") {
			t.Fatalf("the export carries noStart:\n%s", text)
		}
		dst := newFakeAccounts(t)
		if _, err := importText(t, dst, text, false); err != nil {
			t.Fatal(err)
		}
		for _, num := range []string{"1", "2"} {
			if _, marked := dst.record(t, num)["noStart"]; marked {
				t.Errorf("imported Account-%s carries the mark", num)
			}
		}
	})

	t.Run("An entry of an API-key account", func(t *testing.T) {
		dst := newFakeAccounts(t)
		incoming := map[string]any{
			"number": 4, "email": "k@example.com", "uuid": "", "organizationUuid": "", "organizationName": "",
			"added": "2026-01-01T00:00:00Z", "credentials": "sk-ant-api03-KEY", "kind": "api_key", "noStart": true,
			"config": map[string]any{"oauthAccount": map[string]any{"emailAddress": "k@example.com"}},
		}
		if _, err := importText(t, dst, envelopeJSON(nil, incoming), false); err != nil {
			t.Fatal(err)
		}
		rec := dst.record(t, "4")
		if _, marked := rec["noStart"]; marked || rec["kind"] != "api_key" {
			t.Fatalf("imported API-key entry %v", rec)
		}
	})
}
