//go:build linux

package lifecycle

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/tyclab/tycswap/internal/store"
)

// Concurrent marks land both; an ambiguous identity and a corrupt roster are
// refused and leave the file as it is.
func TestNoStartConcurrentWritesAndRefusals(t *testing.T) {
	s := newStore(t)
	seed(t, s, nil, acct{num: "1", email: "a@example.com"}, acct{num: "2", email: "a@example.com", org: "org"})
	if err := SetNoStart(s, "a@example.com", true); err == nil {
		t.Fatal("ambiguous identity accepted")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, id := range []string{"1", "2"} {
		wg.Add(1)
		go func(id string) { defer wg.Done(); errs <- SetNoStart(s, id, true) }(id)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := store.NoStartNumbers(readSeq(t, s)); !reflect.DeepEqual(got, []string{"1", "2"}) {
		t.Fatalf("lost write: %v", got)
	}
	if err := os.WriteFile(s.SequenceFile, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SetNoStart(s, "1", false); err == nil {
		t.Fatal("corrupt roster overwritten")
	}
	b, _ := os.ReadFile(s.SequenceFile)
	if string(b) != "{broken" {
		t.Fatal("corrupt roster modified")
	}
}

// The mark follows the identity through every re-add, move and swap, and a
// new identity in the slot does not take it.
func TestNoStartMetadataFollowsIdentity(t *testing.T) {
	for _, name := range []string{"re-add", "re-login", "slot re-add", "migrate", "add-token", "token slot", "token migrate", "move", "swap", "replace", "replace org"} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			a := switchable("1", "a@example.com")
			a.alias, a.disabled, a.noStart = "work", true, true
			seed(t, s, nil, a, switchable("2", "b@example.com"))
			seedLiveLogin(t, s, "a@example.com", "", "", "", `{"claudeAiOauth":{"accessToken":"fake","refreshToken":"fake-refresh"}}`)
			want := "1"
			var err error
			switch name {
			case "re-add":
				err = AddAccount(s, nil, true, nil)
			case "re-login":
				dir := t.TempDir()
				for name, text := range map[string]string{
					".claude.json":      `{"oauthAccount":{"emailAddress":"a@example.com","organizationUuid":""}}`,
					".credentials.json": `{"claudeAiOauth":{"accessToken":"fake","refreshToken":"fake-refresh"}}`,
				} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
						t.Fatal(err)
					}
				}
				_, err = AddAccountFrom(s, LoginDir(dir), nil, true, nil)
			case "slot re-add":
				err = AddAccount(s, ip(1), true, nil)
			case "migrate":
				err = AddAccount(s, ip(3), true, nil)
				want = "3"
			case "add-token":
				email := "a@example.com"
				err = AddAccountFromToken(s, "setup-fake", &email, nil, true)
			case "token slot":
				email, slot := "a@example.com", "1"
				err = AddAccountFromToken(s, "setup-fake", &email, &slot, true)
			case "token migrate":
				email, slot := "a@example.com", "3"
				err = AddAccountFromToken(s, "setup-fake", &email, &slot, true)
				want = "3"
			case "move":
				_, _, _, err = MoveAccount(s, "1", "3")
				want = "3"
			case "swap":
				_, _, err = SwapAccounts(s, "1", "2")
				want = "2"
			case "replace org":
				seedLiveLogin(t, s, "a@example.com", "different-org", "", "", `{"claudeAiOauth":{"accessToken":"fake"}}`)
				err = AddAccount(s, ip(1), true, nil)
			case "replace":
				seedLiveLogin(t, s, "new@example.com", "", "", "", `{"claudeAiOauth":{"accessToken":"fake"}}`)
				err = AddAccount(s, ip(1), true, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			r := rec(t, readSeq(t, s), want)
			if name == "replace" || name == "replace org" {
				if r.boolVal(store.NoStartKey) || r.boolVal("disabled") || r.str("alias") != "" {
					t.Fatalf("metadata leaked: %+v", r.vals)
				}
				return
			}
			if !r.boolVal(store.NoStartKey) || !r.boolVal("disabled") || r.str("alias") != "work" {
				t.Fatalf("metadata lost: %+v", r.vals)
			}
			data := readSeq(t, s)
			for num := range data.Accounts {
				if num != want && store.NoStartFrom(data, num) {
					t.Fatalf("mark leaked to %s", num)
				}
			}
		})
	}
}
