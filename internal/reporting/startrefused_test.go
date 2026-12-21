//go:build linux

package reporting

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/store"
)

// signInOwn gives the account of email a signed-in own login.
func signInOwn(t *testing.T, s *store.Store, email string) {
	t.Helper()
	dir := store.MythosLoginDir(s.BackupDir(), email, "")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(oauthCreds("own-"+email, "own-refresh", 0)), 0o600); err != nil {
		t.Fatal(err)
	}
}

const refusedPrefix = "No start account can take a start, so every start is refused: run "

// startRefusedSurfaces is the warning as list, status, their JSON forms and
// the dashboard's snapshot show it, with each JSON form's schemaVersion.
type startRefusedSurfaces struct {
	text    map[string]string
	payload map[string]map[string]any
	snap    string
}

func readStartRefused(t *testing.T, s *store.Store) startRefusedSurfaces {
	t.Helper()
	out := startRefusedSurfaces{text: map[string]string{}, payload: map[string]map[string]any{}}
	infos := BuildAccountsInfo(s)
	var list, status bytes.Buffer
	renderAccounts(&list, s, infos, CollectUsageEntries(s, infos, nil), false)
	renderStatus(&status, s)
	out.text["list"], out.text["status"] = list.String(), status.String()
	for name, read := range map[string]func() (any, error){
		"list --json":   func() (any, error) { return ListAccounts(s, false, true, nil) },
		"status --json": func() (any, error) { return Status(s, true) },
	} {
		got, err := read()
		if err != nil {
			t.Fatal(err)
		}
		out.payload[name] = got.(map[string]any)
	}
	out.snap = Snapshot(s, nil).StartRefusedWarning
	return out
}

// check asserts that every surface shows want ("" for none) and that both
// JSON forms carry schema version 2 and no ownStartLoginWarning.
func (r startRefusedSurfaces) check(t *testing.T, want string) {
	t.Helper()
	for name, text := range r.text {
		if want == "" && strings.Contains(text, refusedPrefix) || want != "" && strings.Count(text, want) != 1 {
			t.Errorf("%s shows %q, want %q:\n%s", name, text, want, text)
		}
	}
	for name, payload := range r.payload {
		if payload["schemaVersion"] != 2 {
			t.Errorf("%s schemaVersion %v", name, payload["schemaVersion"])
		}
		if got, present := payload["startRefusedWarning"]; present != (want != "") || present && got != want {
			t.Errorf("%s startRefusedWarning = %v (%v), want %q", name, got, present, want)
		}
		if _, legacy := payload["ownStartLoginWarning"]; legacy {
			t.Errorf("%s carries ownStartLoginWarning", name)
		}
	}
	if r.snap != want {
		t.Errorf("dashboard snapshot warning %q, want %q", r.snap, want)
	}
}

func TestEveryStartRefusedWarning(t *testing.T) {
	roster := func(t *testing.T, accounts string) *store.Store {
		t.Helper()
		s := newStore(t, nil, nil)
		writeLiveConfig(t, s, "alice@example.com", "")
		writeActiveCreds(t, s, oauthCreds("at1", "rt1", 0))
		sequence := "[1, 2, 3]"
		if accounts == "" {
			sequence = "[]"
		}
		writeSequenceRaw(t, s, `{"activeAccountNumber": 1, "lastUpdated": "x", "sequence": `+sequence+`, "accounts": {`+accounts+`}}`)
		return s
	}
	const accounts = `
		"1": {"email": "alice@example.com", "organizationUuid": "", "organizationName": ""},
		"2": {"email": "bob@example.com", "organizationUuid": "", "organizationName": ""},
		"3": {"email": "key@example.com", "organizationUuid": "", "organizationName": "", "kind": "api_key"}`

	t.Run("No start account can take a start", func(t *testing.T) {
		readStartRefused(t, roster(t, accounts)).check(t, refusedPrefix+"tycswap login 1 --lineage mythos.")
	})
	t.Run("One can", func(t *testing.T) {
		s := roster(t, accounts)
		signInOwn(t, s, "bob@example.com")
		readStartRefused(t, s).check(t, "")
	})
	t.Run("Empty roster", func(t *testing.T) {
		s := roster(t, "")
		readStartRefused(t, s).check(t, "")
	})

	// The command the line names follows the repair order.
	for _, tc := range []struct{ name, accounts, want string }{
		{"every start account disabled", `
			"1": {"email": "alice@example.com", "organizationUuid": "", "noStart": true},
			"2": {"email": "bob@example.com", "organizationUuid": "", "disabled": true}`, "tycswap enable 2"},
		{"every OAuth account marked", `
			"1": {"email": "alice@example.com", "organizationUuid": "", "noStart": true},
			"2": {"email": "bob@example.com", "organizationUuid": "", "noStart": true},
			"3": {"email": "key@example.com", "organizationUuid": "", "kind": "api_key"}`, "tycswap start --allow 1"},
		{"no OAuth account", `
			"3": {"email": "key@example.com", "organizationUuid": "", "kind": "api_key"}`, "tycswap add --login"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := roster(t, tc.accounts)
			if got := StartRefusedWarning(s, mustSeq(t, s)); got != refusedPrefix+tc.want+"." {
				t.Fatalf("warning %q", got)
			}
		})
	}

	// An account whose model list offers neither model is no start account:
	// its own login takes no start and the line names no command for it.
	t.Run("an account whose model list offers neither model", func(t *testing.T) {
		s := roster(t, `
			"1": {"email": "alice@example.com", "organizationUuid": "", "noStart": true},
			"2": {"email": "bob@example.com", "organizationUuid": ""}`)
		data := mustSeq(t, s)
		if _, err := cvp.Record(s.BackupDir(), store.CVPKey(data, "2"), cvp.Result{Status: cvp.None, Models: []string{"claude-opus-5-5"}}); err != nil {
			t.Fatal(err)
		}
		signInOwn(t, s, "bob@example.com")
		if s.CanTakeStart(data, "2") {
			t.Fatal("Account-2 takes a start")
		}
		if got := StartRefusedWarning(s, data); got != refusedPrefix+"tycswap start --allow 1." {
			t.Fatalf("warning %q", got)
		}
	})

	// status --json in the inactive and the unmanaged shape.
	t.Run("status --json without an active login", func(t *testing.T) {
		for name, live := range map[string]func(*testing.T, *store.Store){
			"active null": func(t *testing.T, s *store.Store) {
				if err := os.Remove(s.GlobalConfigPath()); err != nil {
					t.Fatal(err)
				}
			},
			"managed false": func(t *testing.T, s *store.Store) { writeLiveConfig(t, s, "stranger@example.com", "") },
		} {
			t.Run(name, func(t *testing.T) {
				s := roster(t, accounts)
				live(t, s)
				got, err := Status(s, true)
				if err != nil {
					t.Fatal(err)
				}
				payload := got.(map[string]any)
				active, _ := payload["active"].(map[string]any)
				if name == "active null" && payload["active"] != nil || name == "managed false" && active["managed"] != false {
					t.Fatalf("status shape %v", payload)
				}
				if payload["schemaVersion"] != 2 || payload["startRefusedWarning"] != refusedPrefix+"tycswap login 1 --lineage mythos." {
					t.Fatalf("status %v", payload)
				}
				if _, legacy := payload["ownStartLoginWarning"]; legacy {
					t.Fatal("status carries ownStartLoginWarning")
				}
			})
		}
	})
}
