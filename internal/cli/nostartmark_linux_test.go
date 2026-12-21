//go:build linux

package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// signInOwnLogin gives account num of the fixture a signed-in own login.
func signInOwnLogin(t *testing.T, sw *core.Switcher, num string) {
	t.Helper()
	data, err := sw.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(data.Accounts[num], &rec); err != nil {
		t.Fatal(err)
	}
	email, _ := rec["email"].(string)
	org, _ := rec["organizationUuid"].(string)
	dir := store.MythosLoginDir(sw.BackupDir(), email, org)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	creds := `{"claudeAiOauth":{"accessToken":"at-own-` + num + `","refreshToken":"rt-own-` + num + `","expiresAt":4102444800000}}`
	if err := os.WriteFile(filepath.Join(dir, ccfile.CredentialsFileName), []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rosterFile(t *testing.T, sw *core.Switcher) string {
	t.Helper()
	b, err := os.ReadFile(sw.SequenceFile)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The fixture roster: 1 and 2 (alias dev) OAuth, 3 an API key, 5 a disabled
// OAuth account.
func TestStartMarkCommands(t *testing.T) {
	t.Run("Marking by alias", func(t *testing.T) {
		sw := fixtureSwitcher(t)
		useSwitcher(t, sw)
		if code, _, errb := runHuman(t, "start", "--disallow", "dev"); code != 0 {
			t.Fatalf("start --disallow dev: %d %s", code, errb)
		}
		data, _ := sw.ReadSequence()
		var rec map[string]any
		_ = json.Unmarshal(data.Accounts["2"], &rec)
		if rec["noStart"] != true || rec["alias"] != "dev" || rec["email"] != "bob@example.com" {
			t.Fatalf("entry after marking: %v", rec)
		}
		if code, out, _ := runHuman(t, "start", "--list"); code != 0 || out != "2\n" {
			t.Fatalf("start --list = %d %q", code, out)
		}
		if code, _, errb := runHuman(t, "start", "--allow", "2"); code != 0 {
			t.Fatalf("start --allow 2: %d %s", code, errb)
		}
		if code, out, _ := runHuman(t, "start", "--list"); code != 0 || out != "" {
			t.Fatalf("start --list after --allow = %d %q", code, out)
		}
	})

	t.Run("Repeating the command", func(t *testing.T) {
		sw := fixtureSwitcher(t)
		useSwitcher(t, sw)
		if code, _, errb := runHuman(t, "start", "--disallow", "2"); code != 0 {
			t.Fatal(errb)
		}
		before := rosterFile(t, sw)
		for _, argv := range [][]string{{"start", "--disallow", "2"}, {"start", "--allow", "1"}} {
			if code, _, errb := runHuman(t, argv...); code != 0 {
				t.Fatalf("%v: %d %s", argv, code, errb)
			}
		}
		if rosterFile(t, sw) != before {
			t.Fatal("a repeated command rewrote the roster")
		}
	})

	t.Run("An unknown account", func(t *testing.T) {
		sw := fixtureSwitcher(t)
		useSwitcher(t, sw)
		before := rosterFile(t, sw)
		for _, action := range []string{"--disallow", "--allow"} {
			if code, _, _ := runHuman(t, "start", action, "9"); code != 1 {
				t.Fatalf("start %s 9 exit %d", action, code)
			}
		}
		if rosterFile(t, sw) != before {
			t.Fatal("a refused command rewrote the roster")
		}
	})

	t.Run("An API-key account", func(t *testing.T) {
		sw := fixtureSwitcher(t)
		useSwitcher(t, sw)
		before := rosterFile(t, sw)
		for _, action := range []string{"--disallow", "--allow"} {
			code, _, errb := runHuman(t, "start", action, "3")
			if code != 1 || !strings.Contains(errb, "an API-key account starts no session") {
				t.Fatalf("start %s 3 = %d %q", action, code, errb)
			}
		}
		if rosterFile(t, sw) != before {
			t.Fatal("a refused command rewrote the roster")
		}
	})

	t.Run("Another start account can still take a start", func(t *testing.T) {
		sw := fixtureSwitcher(t)
		useSwitcher(t, sw)
		signInOwnLogin(t, sw, "1")
		signInOwnLogin(t, sw, "2")
		code, _, errb := runHuman(t, "start", "--disallow", "1")
		if code != 0 || strings.Contains(errb, noStartAccountLeft) {
			t.Fatalf("start --disallow 1 = %d %q", code, errb)
		}
	})

	t.Run("No start account can take a start afterwards", func(t *testing.T) {
		sw := fixtureSwitcher(t)
		useSwitcher(t, sw)
		// Account 2 stays an enabled start account without a signed-in own
		// login, 5 a disabled one with it.
		signInOwnLogin(t, sw, "1")
		signInOwnLogin(t, sw, "5")
		code, _, errb := runHuman(t, "start", "--disallow", "1")
		if code != 0 || strings.Count(errb, noStartAccountLeft) != 1 {
			t.Fatalf("start --disallow 1 = %d %q", code, errb)
		}
		if code, out, _ := runHuman(t, "start", "--list"); code != 0 || out != "1\n" {
			t.Fatalf("start --list = %d %q", code, out)
		}
	})
}

// The terminal menu: the marker on the marked account only, the account's
// toggle for OAuth accounts only, and the start --allow / --disallow pickers
// of All commands… offer OAuth accounts only.
func TestNoStartShownInTheMenu(t *testing.T) {
	marked := reporting.AccountSnapshot{Number: "1", Email: "a@example.com", Kind: "oauth", NoStart: true}
	plain := reporting.AccountSnapshot{Number: "2", Email: "b@example.com", Kind: "oauth"}
	key := reporting.AccountSnapshot{Number: "3", Email: "k@example.com", Kind: "api_key"}
	if got := menuAccountLabel(marked); !strings.Contains(got, "(no start)") {
		t.Fatalf("marked label %q", got)
	}
	for _, a := range []reporting.AccountSnapshot{plain, key} {
		if got := menuAccountLabel(a); strings.Contains(got, "no start") || strings.Contains(got, "start login") {
			t.Fatalf("label %q", got)
		}
	}
	toggles := func(a reporting.AccountSnapshot) []string {
		var out []string
		for _, item := range menuClaudeActions(a) {
			if strings.HasPrefix(item.hint, "start ") {
				out = append(out, item.label+" | "+item.hint)
			}
		}
		return out
	}
	if got := toggles(marked); !slices.Equal(got, []string{"Let it start sessions | start --allow 1"}) {
		t.Fatalf("marked account toggles %q", got)
	}
	if got := toggles(plain); !slices.Equal(got, []string{"Keep it from starting sessions | start --disallow 2"}) {
		t.Fatalf("unmarked account toggles %q", got)
	}
	if got := toggles(key); len(got) != 0 {
		t.Fatalf("API-key account toggles %q", got)
	}

	for _, command := range []string{"start --allow", "start --disallow"} {
		t.Run(command, func(t *testing.T) {
			manageAccount(t, marked, plain, key)
			commands := workflowCommands(t)
			menuPauses(t)
			offered := menuScript(t, "Run", "claude #2", "Continue")
			i := slices.IndexFunc(menuActions, func(a menuAction) bool { return a.command == command })
			runMenuAction(ioStreams{out: io.Discard, err: io.Discard}, menuActions[i])
			var picker []string
			for title, choices := range offered {
				if strings.HasPrefix(title, "Choose the account") {
					picker = choices
				}
			}
			if len(picker) == 0 || slices.ContainsFunc(picker, func(c string) bool { return strings.Contains(c, "k@example.com") }) ||
				!slices.ContainsFunc(picker, func(c string) bool { return strings.Contains(c, "a@example.com") }) {
				t.Fatalf("picker %q (offered %q)", picker, offered)
			}
			if want := append(strings.Fields(command), "2"); len(*commands) != 1 || !slices.Equal((*commands)[0], want) {
				t.Fatalf("commands %v, want %v (offered %q)", *commands, want, offered)
			}
		})
	}
}

// help says the rule and names the no-start mark; list --json in every
// shape, the empty one included, carries schema version 2, and commands
// whose JSON did not change keep version 1.
func TestNoStartShownInTheTerminal(t *testing.T) {
	cleanHome(t)
	if code, out, _ := runHuman(t, "help"); code != 0 || strings.Contains(strings.ToLower(out), "start login") ||
		strings.Contains(strings.ToLower(out), "marked login") || !strings.Contains(out, "no-start mark") {
		t.Fatalf("help = %d\n%s", code, out)
	}

	sw := fixtureSwitcher(t)
	if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	useSwitcher(t, sw)
	if code, _, errb := runHuman(t, "start", "--disallow", "2"); code != 0 {
		t.Fatal(errb)
	}
	schema := func(argv ...string) map[string]any {
		t.Helper()
		_, out, errb := runHuman(t, argv...)
		var doc map[string]any
		if err := json.NewDecoder(strings.NewReader(out)).Decode(&doc); err != nil {
			t.Fatalf("%v: %v\n%s\n%s", argv, err, out, errb)
		}
		return doc
	}
	list := schema("list", "--json")
	if list["schemaVersion"] != float64(jsonout.AccountsSchemaVersion) || jsonout.AccountsSchemaVersion != 2 {
		t.Fatalf("list --json schemaVersion %v", list["schemaVersion"])
	}
	for _, row := range list["accounts"].([]any) {
		r := row.(map[string]any)
		if _, marked := r["noStart"]; marked != (r["number"] == float64(2)) {
			t.Errorf("row %v noStart %v", r["number"], r["noStart"])
		}
		if _, legacy := r["startLogin"]; legacy {
			t.Errorf("row %v carries startLogin", r["number"])
		}
	}
	_, out, _ := runHuman(t, "list")
	if strings.Count(out, "(no start)") != 1 || !strings.Contains(out, "dev (bob@example.com) [personal] (no start)") {
		t.Fatalf("list:\n%s", out)
	}
	for _, argv := range [][]string{
		{"auto", "--once", "--json", "--dry-run"},
		{"config", "list", "--json"},
		{"login", "--list", "--json"},
		{"switch", "2", "--json"},
	} {
		if got := schema(argv...)["schemaVersion"]; got != float64(1) {
			t.Errorf("%v schemaVersion %v, want 1", argv, got)
		}
	}
	if jsonout.SchemaVersion != 1 {
		t.Fatalf("jsonout.SchemaVersion %d", jsonout.SchemaVersion)
	}

	if err := os.Remove(sw.SequenceFile); err != nil {
		t.Fatal(err)
	}
	if empty := schema("list", "--json"); empty["schemaVersion"] != float64(2) || len(empty["accounts"].([]any)) != 0 {
		t.Fatalf("empty list --json %v", empty)
	}
}
