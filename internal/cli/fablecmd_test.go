//go:build linux

// Tests for `tycswap fable`: the removed mark forms,
// the force that replaces them, and the Fable sign-in of an account whose
// plan field is empty.
package cli

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/testutil"
)

// newFableMarkFixture is newFableLoginFixture plus Account-3
// (c@example.com), added by `add --login` with an empty plan field.
func newFableMarkFixture(t *testing.T) *loginFixture {
	t.Helper()
	f := newFableLoginFixture(t)
	testutil.Setenv(t, "FAKE_CLAUDE_PLAN", "")
	signInAs(t, "c@example.com", "default-3")
	if code, _, errb := f.run(t, "add", "--login"); code != 0 {
		t.Fatalf("seeding Account-3: exit %d, stderr %q", code, errb)
	}
	signInAs(t, "c@example.com", "fable-3")
	return f
}

func rosterBytes(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(paths.GetBackupRoot() + "/sequence.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func fableMarkOf(t *testing.T, num string) (any, bool) {
	t.Helper()
	var roster struct {
		Accounts map[string]map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(rosterBytes(t)), &roster); err != nil {
		t.Fatal(err)
	}
	v, ok := roster.Accounts[num]["fableContinue"]
	return v, ok
}

// The removed forms exit 2 with one line naming what replaces them; the
// other usage errors are fable's own. Nothing is written.
func TestFableCommandArguments(t *testing.T) {
	removed := func(form string) string {
		return "tycswap " + form + " was removed: tycswap cvp shows what each account is offered, " +
			"tycswap models ID SET excludes a model, tycswap models ID --force mythos|fable|mythos,fable sets what is forced."
	}
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"fable"}, "expected --login"},
		{[]string{"fable", "--allow", "1"}, removed("fable --allow")},
		{[]string{"fable", "--disallow", "1"}, removed("fable --disallow")},
		{[]string{"fable", "--list"}, removed("fable --list")},
		{[]string{"fable", "--list", "--json"}, removed("fable --list")},
		{[]string{"fable", "--login", "--json"}, "unrecognized option: --json"},
		{[]string{"fable", "3"}, "unrecognized arguments: 3"},
	} {
		t.Run(strings.Join(tc.argv, " "), func(t *testing.T) {
			f := newFableMarkFixture(t)
			before := rosterBytes(t)
			code, out, errb := f.run(t, tc.argv...)
			if code != 2 || out != "" || !strings.HasSuffix(strings.TrimSpace(errb), "error: "+tc.want) || strings.Count(errb, "\n") > 2 {
				t.Fatalf("exit %d out %q stderr %q", code, out, errb)
			}
			if rosterBytes(t) != before {
				t.Error("a refused command wrote the roster")
			}
		})
	}
}

// models --force fable forces an account whose plan names no Fable, cvp
// and models --list say so (forced, where it changes the answer), and
// --force none clears it; what fable --list showed, cvp shows.
func TestModelsForceFable(t *testing.T) {
	f := newFableMarkFixture(t)
	code, out, errb := f.run(t, "cvp")
	if code != 0 || errb != "" || !strings.Contains(out, "Fable: yes, plan Max") || !strings.Contains(out, "Fable: unknown") {
		t.Fatalf("cvp: exit %d stderr %q out\n%s", code, errb, out)
	}
	if code, out, errb := f.run(t, "models", "c@example.com", "--force", "fable"); code != 0 || out != "Account-3 is forced to serve Fable.\n" || errb != "" {
		t.Fatalf("--force fable: exit %d out %q stderr %q", code, out, errb)
	}
	if v, ok := fableMarkOf(t, "3"); !ok || v != true {
		t.Fatalf("fableContinue = %v (present %v)", v, ok)
	}
	code, out, errb = f.run(t, "cvp", "--json")
	var doc struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if code != 0 || errb != "" || json.Unmarshal([]byte(out), &doc) != nil || len(doc.Accounts) != 3 {
		t.Fatalf("cvp --json: exit %d stderr %q out %q", code, errb, out)
	}
	for i, want := range []map[string]any{{"fable": true, "fableBy": "plan"}, {"fable": true, "fableBy": "plan"}, {"fable": true, "fableBy": "forced"}} {
		if got := map[string]any{"fable": doc.Accounts[i]["fable"], "fableBy": doc.Accounts[i]["fableBy"]}; !reflect.DeepEqual(got, want) {
			t.Fatalf("cvp --json account %d: %v, want %v", i+1, got, want)
		}
	}
	if code, out, _ := f.run(t, "models", "--list"); code != 0 || !strings.Contains(out, "forced: fable") || strings.Count(out, "forced") != 1 {
		t.Fatalf("models --list: exit %d\n%s", code, out)
	}
	// The set named is the set forced, and the command says what it removed.
	code, out, errb = f.run(t, "models", "3", "--force", "mythos")
	if code != 0 || out != "Account-3 is forced to serve Mythos.\nAccount-3 is no longer forced to serve Fable.\n" || errb != "" {
		t.Fatalf("--force mythos: exit %d out %q stderr %q", code, out, errb)
	}
	code, out, errb = f.run(t, "models", "3", "--force", "none", "--json")
	var result map[string]any
	if code != 0 || errb != "" || json.Unmarshal([]byte(out), &result) != nil ||
		!reflect.DeepEqual(result, map[string]any{"schemaVersion": float64(1), "number": float64(3), "forced": []any{}, "removed": []any{"mythos"}}) {
		t.Fatalf("--force none --json: exit %d out %q stderr %q", code, out, errb)
	}
	if code, out, _ := f.run(t, "models", "3", "--force", "none"); code != 0 || out != "Account-3 is forced to serve nothing.\n" {
		t.Fatalf("--force none again: exit %d out %q", code, out)
	}
	if v, ok := fableMarkOf(t, "3"); ok {
		t.Fatalf("fableContinue left as %v", v)
	}
	if _, err := os.Stat(paths.FableCredentialsDir(paths.GetBackupRoot())); !os.IsNotExist(err) {
		t.Errorf("the force created credentials-fable/ (%v)", err)
	}
}

func TestModelsForceUnknownAccountAndUsage(t *testing.T) {
	f := newFableMarkFixture(t)
	before := rosterBytes(t)
	for _, argv := range [][]string{{"models", "9", "--force", "fable"}, {"models", "nobody@example.com", "--force", "none"}} {
		code, out, errb := f.run(t, argv...)
		if code != 1 || out != "" || !strings.HasPrefix(errb, "Error: ") {
			t.Errorf("%v: exit %d out %q stderr %q", argv, code, out, errb)
		}
	}
	for argv, want := range map[string]string{
		"models 1 --force opus":            `--force takes mythos, fable, mythos,fable or none, not "opus"`,
		"models 1 --force":                 "--force takes mythos, fable, mythos,fable or none",
		"models 1 opus --force fable":      "--force goes with an account alone",
		"models --list --force none":       "--force goes with an account alone",
		"models 1 --derived --force fable": "--force goes with an account alone",
		"models 1 opus --json":             "--json goes with --list or --force",
	} {
		code, out, errb := f.run(t, strings.Fields(argv)...)
		if code != 2 || out != "" || !strings.HasSuffix(strings.TrimSpace(errb), "tycswap models: error: "+want) {
			t.Errorf("%s: exit %d out %q stderr %q", argv, code, out, errb)
		}
	}
	if rosterBytes(t) != before {
		t.Error("an unknown account or a usage error wrote the roster")
	}
}

// The sign-in of an account whose plan field is empty is refused before
// the browser opens, naming the force; after `models 3 --force fable` it goes
// through.
func TestFableSignInOfAnUnknownPlanAccount(t *testing.T) {
	f := newFableMarkFixture(t)
	started := countLogins(t, f)
	code, out, errb := f.run(t, "add", "--login", "--lineage", "fable", "--slot", "3")
	want := "Error: Account-3 has no known model list and no recorded plan; tycswap cvp --check 3 reads its list. If it runs Fable, force it first: tycswap models 3 --force fable"
	if code != 1 || out != "" || strings.TrimSpace(errb) != want {
		t.Fatalf("exit %d out %q stderr %q", code, out, errb)
	}
	if len(*started) != 0 {
		t.Fatalf("claude's login started %d times before the refusal", len(*started))
	}
	if code, _, errb := f.run(t, "models", "3", "--force", "fable"); code != 0 {
		t.Fatalf("--force fable: exit %d stderr %q", code, errb)
	}
	code, out, errb = f.run(t, "add", "--login", "--lineage", "fable", "--slot", "3")
	if code != 0 || sortedLines(out) != "Sign in as c@example.com in the browser.|Stored the Fable login for Account-3 (c@example.com).|The Fable store now uses Account-3." {
		t.Fatalf("after --force fable: exit %d out %q stderr %q", code, out, errb)
	}
	if len(*started) != 1 {
		t.Fatalf("claude's login started %d times", len(*started))
	}
}

// A Fable sign-in with --slot naming an API-key account is refused before
// Claude starts, with the sign-in's own wording.
func TestFableSignInOfAnAPIKeySlotOpensNoBrowser(t *testing.T) {
	f := newFableMarkFixture(t)
	if code, _, errb := f.run(t, "add-token", "sk-ant-api03-test-key-4", "--email", "k@example.com", "--slot", "4"); code != 0 {
		t.Fatalf("seeding Account-4: exit %d, stderr %q", code, errb)
	}
	started := countLogins(t, f)
	code, out, errb := f.run(t, "add", "--login", "--lineage", "fable", "--slot", "4")
	want := "Error: Account k@example.com is not stored yet: add it first with tycswap add --login."
	if code != 1 || out != "" || strings.TrimSpace(errb) != want {
		t.Fatalf("exit %d out %q stderr %q", code, out, errb)
	}
	if len(*started) != 0 {
		t.Fatalf("claude's login started %d times", len(*started))
	}
}
