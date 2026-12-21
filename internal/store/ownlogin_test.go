//go:build linux

package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
)

func TestOwnLoginSignedIn(t *testing.T) {
	s := freshStore(t)
	writeSequenceRaw(t, s, `{
		"sequence": [1, 2, 3, 4, 5, 6, 7],
		"accounts": {
			"1": {"email": "a@example.com", "organizationUuid": "org-a", "mythos": true},
			"2": {"email": "b@example.com", "organizationUuid": "org-b"},
			"3": {"email": "c@example.com", "organizationUuid": "org-c", "disabled": true, "mythos": true},
			"4": {"email": "d@example.com", "organizationUuid": "org-d", "kind": "api_key"},
			"5": {"email": "e@example.com", "organizationUuid": "org-e"},
			"6": {"email": "f@example.com", "organizationUuid": "org-f"},
			"7": {"email": "g@example.com", "organizationUuid": "org-g"}
		}
	}`)
	tokenCreds := `{"claudeAiOauth":{"accessToken":"at-own","refreshToken":"rt-own","expiresAt":4102444800000}}`
	writeOwn := func(email, org, body string) string {
		t.Helper()
		dir := MythosLoginDir(s.BackupDir(), email, org)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ccfile.CredentialsFileName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	dir1 := writeOwn("a@example.com", "org-a", tokenCreds)
	dir2 := writeOwn("b@example.com", "org-b", tokenCreds)
	writeOwn("c@example.com", "org-c", tokenCreds)
	writeOwn("d@example.com", "org-d", tokenCreds)
	writeOwn("f@example.com", "org-f", `{"claudeAiOauth":{}}`)
	// Unreadable credential file: a directory at .credentials.json.
	unreadableDir := MythosLoginDir(s.BackupDir(), "g@example.com", "org-g")
	if err := os.MkdirAll(filepath.Join(unreadableDir, ccfile.CredentialsFileName), 0o700); err != nil {
		t.Fatal(err)
	}

	data, err := s.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.OwnLoginSignedIn(nil, "1"); ok {
		t.Fatal("nil roster reported signed in")
	}

	cases := []struct {
		name      string
		num       string
		wantDir   string
		wantOwn   bool
		wantReady bool
	}{
		{"enabled OAuth running Mythos", "1", dir1, true, true},
		{"enabled OAuth without Mythos", "2", dir2, true, false},
		{"disabled OAuth with token", "3", "", false, false},
		{"API-key account with file", "4", "", false, false},
		{"enabled OAuth without file", "5", "", false, false},
		{"enabled OAuth without token", "6", "", false, false},
		{"enabled OAuth with unreadable file", "7", "", false, false},
		{"unknown account", "9", "", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotDir, gotOwn := s.OwnLoginSignedIn(data, tc.num)
			if gotOwn != tc.wantOwn || gotDir != tc.wantDir {
				t.Fatalf("OwnLoginSignedIn(%s) = (%q, %v), want (%q, %v)", tc.num, gotDir, gotOwn, tc.wantDir, tc.wantOwn)
			}
			_, gotReady := s.MythosLoginReady(data, tc.num)
			if gotReady != tc.wantReady {
				t.Fatalf("MythosLoginReady(%s) = %v, want %v", tc.num, gotReady, tc.wantReady)
			}
		})
	}
}
