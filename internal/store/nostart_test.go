//go:build linux

package store

import (
	"os"
	"reflect"
	"testing"
)

// TestNoStartConversionRead: a roster with start marks of an earlier version is
// read in its converted form, counting only OAuth entries, and reading it
// writes nothing.
func TestNoStartConversionRead(t *testing.T) {
	for _, tc := range []struct {
		name     string
		accounts string
		want     []string
	}{
		{"Some OAuth accounts carry a start mark", `
			"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": true},
			"2": {"email": "b@example.com", "organizationUuid": ""},
			"3": {"email": "c@example.com", "organizationUuid": ""},
			"4": {"email": "d@example.com", "organizationUuid": "", "kind": "api_key"}`, []string{"2", "3"}},
		{"Every OAuth account carries a start mark", `
			"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": true},
			"2": {"email": "b@example.com", "organizationUuid": "", "startLogin": true},
			"3": {"email": "c@example.com", "organizationUuid": "", "kind": "api_key"}`, nil},
		{"Only an API-key account carries a start mark", `
			"1": {"email": "a@example.com", "organizationUuid": ""},
			"2": {"email": "b@example.com", "organizationUuid": ""},
			"3": {"email": "c@example.com", "organizationUuid": "", "kind": "api_key", "startLogin": true}`, nil},
		{"A stray no-start mark on an API-key account beside OAuth start marks", `
			"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": true},
			"2": {"email": "b@example.com", "organizationUuid": ""},
			"3": {"email": "c@example.com", "organizationUuid": "", "kind": "api_key", "noStart": true}`, []string{"2"}},
		{"Start marks that are false", `
			"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": false},
			"2": {"email": "b@example.com", "organizationUuid": ""}`, nil},
		{"Both kinds of mark", `
			"1": {"email": "a@example.com", "organizationUuid": "", "noStart": true},
			"2": {"email": "b@example.com", "organizationUuid": "", "startLogin": true},
			"3": {"email": "c@example.com", "organizationUuid": ""}`, []string{"1"}},
		{"A false no-start mark beside start marks", `
			"1": {"email": "a@example.com", "organizationUuid": "", "noStart": false},
			"2": {"email": "b@example.com", "organizationUuid": "", "startLogin": true},
			"3": {"email": "c@example.com", "organizationUuid": ""}`, []string{"1", "3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := freshStore(t)
			body := `{"activeAccountNumber": 1, "lastUpdated": "2026-07-17T08:00:00Z", "sequence": [1, 2, 3, 4], "accounts": {` + tc.accounts + `}}`
			writeSequenceRaw(t, s, body)
			data, err := s.SequenceMigrated()
			if err != nil {
				t.Fatal(err)
			}
			if got := NoStartNumbers(data); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("marked %v, want %v", got, tc.want)
			}
			for num := range data.Accounts {
				marked := false
				for _, w := range tc.want {
					marked = marked || w == num
				}
				if want := kindFrom(data, num) == "oauth" && !marked; IsStartAccountFrom(data, num) != want {
					t.Errorf("IsStartAccountFrom(%s) = %v, want %v", num, !want, want)
				}
			}
			if after, _ := os.ReadFile(s.SequenceFile); string(after) != body {
				t.Fatalf("a read rewrote the roster:\n%s", after)
			}
			// The log line names the start marks only where the conversion
			// marked an account.
			if (data.startMarks != nil) != (tc.want != nil && tc.name != "Both kinds of mark") {
				t.Errorf("startMarks %v for marked %v", data.startMarks, tc.want)
			}
		})
	}
	if NoStartFrom(nil, "1") || IsStartAccountFrom(nil, "1") || IsStartAccountFrom(&SequenceData{}, "1") {
		t.Fatal("an account outside the roster read as marked or as a start account")
	}
}
