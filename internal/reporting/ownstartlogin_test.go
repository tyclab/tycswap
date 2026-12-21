//go:build linux

// Tests OwnStartLoginHint, which start's own-login notice ends with until
// the start that comes up on a start account's own login replaces it.
package reporting

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tyclab/tycswap/internal/store"
)

// The hint's force keeps the account's Fable force: --force sets the whole
// set.
func TestOwnStartLoginHintKeepsAFableForce(t *testing.T) {
	s := newStore(t, nil, nil)
	writeSequenceRaw(t, s, `{
  "activeAccountNumber": 1, "lastUpdated": "x", "sequence": [1, 2],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": "", "organizationName": ""},
    "2": {"email": "bob@example.com", "organizationUuid": "", "organizationName": "", "fableContinue": true}
  }
}`)
	dir := store.MythosLoginDir(s.BackupDir(), "bob@example.com", "")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(oauthCreds("mythos-2", "refresh-2", 0)), 0o600); err != nil {
		t.Fatal(err)
	}
	data := mustSeq(t, s)
	if got := OwnStartLoginHint(s, data, []string{"2"}); got != "Give Account-2 one with tycswap models 2 --force mythos,fable." {
		t.Fatalf("hint %q", got)
	}
}
