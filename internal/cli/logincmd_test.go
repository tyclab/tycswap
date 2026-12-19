// Tests for `tycswap login`: one walk over every login that
// needs a browser sign-in, of every lineage, and its list.
package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

// loginRun runs `tycswap login` with stdin's answers, on a terminal or not.
func (f *loginFixture) loginRun(t *testing.T, stdin string, terminal bool, argv ...string) (int, string, string) {
	t.Helper()
	testutil.Setenv(t, "NO_COLOR", "1")
	f.out.Reset()
	var out, errb bytes.Buffer
	code := run("tycswap", append([]string{"login"}, argv...), ioStreams{in: strings.NewReader(stdin), out: &out, err: &errb}, terminal, terminal)
	return code, f.out.String() + out.String(), errb.String()
}

// newLoginWalkFixture is newFableWalkFixture with Accounts 3 and 4 running
// Mythos, Account-4 signed in for Mythos (a box that uses Mythos logins), and
// Account-2's default login dead: the engine quarantined its stored login.
// Needed: 1 Fable; 2 default and Fable; 3 Fable and Mythos.
func newLoginWalkFixture(t *testing.T) *loginFixture {
	t.Helper()
	f := newFableWalkFixture(t)
	for _, num := range []string{"3", "4"} {
		if code, _, errb := f.run(t, "models", num, "--force", "mythos"); code != 0 {
			t.Fatalf("models %s --force mythos: exit %d %s", num, code, errb)
		}
	}
	signInAs(t, "d@example.com", "mythos-4")
	if code, _, errb := f.run(t, "add", "--login", "--lineage", "mythos", "--slot", "4"); code != 0 {
		t.Fatalf("Mythos sign-in of Account-4: exit %d %s", code, errb)
	}
	sw, err := newSwitcher(store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	creds, err := sw.Store.ReadAccountCredentials("2", "b@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := autoswitch.Quarantine(sw.StatePath(), clock.System{}, "2", "b@example.com", "invalid_grant", creds, func(autoswitch.Event) {}); err != nil {
		t.Fatal(err)
	}
	return f
}

type loginListDoc struct {
	Accounts []struct {
		Number int
		Email  string
		Logins map[string]struct {
			Status string
			Needed bool
		}
	}
	Needed int
}

func (f *loginFixture) loginList(t *testing.T) loginListDoc {
	t.Helper()
	code, out, errb := f.loginRun(t, "", false, "--list", "--json")
	var doc loginListDoc
	if code != 0 || json.Unmarshal([]byte(out), &doc) != nil {
		t.Fatalf("login --list --json: exit %d %s %s", code, out, errb)
	}
	return doc
}

// The walk names what is needed, then signs in every login that needs it,
// account by account and default, Fable, Mythos within one, each through the
// sign-in of its lineage for that account: a dead default login renewed in
// place, a Fable and a Mythos login stored.
func TestLoginWalkSignsInEveryLineageInTurn(t *testing.T) {
	f := newLoginWalkFixture(t)
	code, out, _ := f.loginRun(t, "", false, "--list")
	for _, want := range []string{
		"1  a@example.com  default: in use         Fable: none (needed)",
		"2  b@example.com  default: sign in again (needed)  Fable: none (needed)",
		"3  c@example.com  default: ok             Fable: none (needed)  Mythos: none (needed)",
		"5 sign-ins needed: tycswap login\n",
	} {
		if code != 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), strings.Join(strings.Fields(want), " ")) {
			t.Fatalf("login --list lacks %q:\n%s", want, out)
		}
	}
	logins := walkSignIns(t, nil)
	code, out, errb := f.loginRun(t, "\n\n\n\n\n", true)
	if code != 0 || strings.Contains(errb, "Error") {
		t.Fatalf("exit %d, stderr %q, out:\n%s", code, errb, out)
	}
	want := []string{"a@example.com", "b@example.com", "b@example.com", "c@example.com", "c@example.com"}
	if !reflect.DeepEqual(logins.emails, want) {
		t.Fatalf("signed in as %q, want %q", logins.emails, want)
	}
	inOrder(t, out,
		"5 sign-ins needed:\n  Account-1 (a@example.com): no Fable login\n  Account-2 (b@example.com): default login: sign in again\n"+
			"  Account-2 (b@example.com): no Fable login\n  Account-3 (c@example.com): no Fable login\n  Account-3 (c@example.com): no Mythos login\n",
		"Sign-in 1 of 5: Fable login of a@example.com (Account-1).\n"+walkPrompt, "Sign in as a@example.com",
		"Sign-in 2 of 5: default login of b@example.com (Account-2).\n"+walkPrompt, "Sign in as b@example.com",
		"Sign-in 3 of 5: Fable login of b@example.com (Account-2).\n"+walkPrompt, "Sign in as b@example.com",
		"Sign-in 4 of 5: Fable login of c@example.com (Account-3).\n"+walkPrompt, "Sign in as c@example.com",
		"Sign-in 5 of 5: Mythos login of c@example.com (Account-3).\n"+walkPrompt, "Sign in as c@example.com",
		walkDone)
	for i, args := range logins.args {
		if strings.Join(args[len(args)-2:], " ") != "--email "+want[i] {
			t.Fatalf("sign-in %d ran claude %q", i+1, args)
		}
	}
	doc := f.loginList(t)
	if doc.Needed != 0 {
		t.Fatalf("after the walk %d sign-ins are needed: %+v", doc.Needed, doc)
	}
	for _, a := range doc.Accounts {
		if a.Number == 2 && a.Logins["default"].Status != "ok" || a.Number == 3 && a.Logins["mythos"].Status != "ok" || a.Number == 1 && a.Logins["fable"].Status != "ok" {
			t.Fatalf("Account-%d logins after the walk %+v", a.Number, a.Logins)
		}
	}
	assertNoScratch(t)
}

// On a box without any Mythos login the walk offers the Mythos sign-in of an
// account that runs Mythos, and the list says so without calling it needed.
func TestLoginWalkOffersTheFirstMythosLogin(t *testing.T) {
	f := newFableWalkFixture(t)
	if code, _, errb := f.run(t, "models", "3", "--force", "mythos"); code != 0 {
		t.Fatalf("models 3 --force mythos: exit %d %s", code, errb)
	}
	code, out, _ := f.loginRun(t, "", false, "--list")
	for _, want := range []string{"Mythos: none (offered)", "1 Mythos sign-in offered, none on this box yet: tycswap login\n"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("login --list lacks %q:\n%s", want, out)
		}
	}
	if doc := f.loginList(t); doc.Accounts[2].Logins["mythos"].Needed {
		t.Fatalf("an offered Mythos login reads as needed: %+v", doc.Accounts[2].Logins)
	}
	logins := walkSignIns(t, nil)
	code, out, errb := f.loginRun(t, "\n", true, "--lineage", "mythos")
	if code != 0 || !reflect.DeepEqual(logins.emails, []string{"c@example.com"}) {
		t.Fatalf("login --lineage mythos: exit %d, signed in as %q, stderr %q\n%s", code, logins.emails, errb, out)
	}
	inOrder(t, out, "Sign-in 1 of 1: Mythos login of c@example.com (Account-3).", walkDone)
	if got := f.loginList(t).Accounts[2].Logins["mythos"].Status; got != "ok" {
		t.Fatalf("Account-3's Mythos login after the walk: %q", got)
	}
}

// login N walks only Account-N's logins; with --lineage that login, also a
// healthy one; with nothing needed it says so and how to sign in anyway.
func TestLoginOneAccount(t *testing.T) {
	f := newLoginWalkFixture(t)
	logins := walkSignIns(t, nil)
	code, out, _ := f.loginRun(t, "s\nq\n", true, "2")
	if code != 0 || len(logins.emails) != 0 {
		t.Fatalf("login 2: exit %d, signed in as %q", code, logins.emails)
	}
	if got := walkHeader.FindAllString(out, -1); !reflect.DeepEqual(got, []string{"Sign-in 1 of 2: default login of b@example.com (Account-2).", "Sign-in 2 of 2: Fable login of b@example.com (Account-2)."}) {
		t.Fatalf("login 2 asked %q:\n%s", got, out)
	}
	inOrder(t, out, "Skipped: default login of b@example.com (Account-2), Fable login of b@example.com (Account-2).\n"+
		"Still missing: 2 sign-ins. Run tycswap login 2 again for the rest.\n")

	code, out, errb := f.loginRun(t, "\n", true, "4", "--lineage", "default")
	if code != 0 || !reflect.DeepEqual(logins.emails, []string{"d@example.com"}) {
		t.Fatalf("login 4 --lineage default: exit %d, signed in as %q, stderr %q", code, logins.emails, errb)
	}
	inOrder(t, out, "1 sign-in needed:\n  Account-4 (d@example.com): default login\n", "Sign-in 1 of 1: default login of d@example.com (Account-4).", walkDone)

	if code, out, _ := f.loginRun(t, "", true, "4"); code != 0 ||
		out != "No login of Account-4 needs a sign-in. To sign one in anyway: tycswap login 4 --lineage default|fable|mythos\n" {
		t.Fatalf("login 4: exit %d out %q", code, out)
	}
	if code, _, errb := f.loginRun(t, "", true, "9"); code != 1 || !strings.Contains(errb, "Error: ") {
		t.Fatalf("login 9: exit %d stderr %q", code, errb)
	}
}

// A working login whose sign-in ends within a week is listed with its end and
// asked by the walk; the new sign-in's later end settles it.
func TestLoginWalkRenewsASignInThatEndsSoon(t *testing.T) {
	f := newLoginWalkFixture(t)
	sw, err := newSwitcher(store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	creds, err := sw.Store.ReadAccountCredentials("4", "d@example.com")
	if err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(48 * time.Hour)
	creds = strings.Replace(creds, `"claudeAiOauth":{`, fmt.Sprintf(`"claudeAiOauth":{"refreshTokenExpiresAt":%d,`, end.UnixMilli()), 1)
	if err := sw.Store.WriteAccountCredentials("4", "d@example.com", creds); err != nil {
		t.Fatal(err)
	}
	ends := "sign-in ends " + end.Local().Format("Jan 2 15:04")
	if code, out, _ := f.loginRun(t, "", false, "--list", "4"); code != 0 || !strings.Contains(out, "default: ok, "+ends+" (needed)") {
		t.Fatalf("login --list 4: exit %d\n%s", code, out)
	}
	logins := walkSignIns(t, nil)
	code, out, errb := f.loginRun(t, "\n", true, "4")
	if code != 0 || !reflect.DeepEqual(logins.emails, []string{"d@example.com"}) {
		t.Fatalf("login 4: exit %d, signed in as %q, stderr %q", code, logins.emails, errb)
	}
	inOrder(t, out, "1 sign-in needed:\n  Account-4 (d@example.com): default login: "+ends+"\n", walkDone)
	if got := f.loginList(t).Accounts[3].Logins["default"]; got.Needed {
		t.Fatalf("Account-4's default login after the renewal: %+v", got)
	}
}

// A renewal that comes back as another account is refused and offered
// again; the account's default login is not touched.
func TestLoginRefusesAnotherAccountForTheDefaultLogin(t *testing.T) {
	f := newLoginWalkFixture(t)
	logins := walkSignIns(t, map[string]string{"b@example.com": "a@example.com"})
	code, out, errb := f.loginRun(t, "\ns\nq\n", true, "2")
	reason := "This sign-in is a@example.com, not Account-2 (b@example.com); nothing stored."
	if code != 1 || !strings.Contains(errb, "Error: "+reason) || !reflect.DeepEqual(logins.emails, []string{"a@example.com"}) {
		t.Fatalf("exit %d, signed in as %q, stderr %q", code, logins.emails, errb)
	}
	inOrder(t, out, walkRetry, "Failed: default login of b@example.com (Account-2): "+reason+"\n")
	for _, a := range f.loginList(t).Accounts {
		if a.Number == 2 && a.Logins["default"].Status != "sign in again" {
			t.Fatalf("Account-2's default login after a refused renewal: %+v", a.Logins)
		}
	}
}

// cannotSignIn is the walk's line on stderr for a login the sign-in decision
// refuses.
func cannotSignIn(name, reason string) string {
	return "Error: " + name + " cannot be signed in: " + reason + "\n"
}

// A login the sign-in decision refuses is named on stderr with its reason and
// never asked for: no browser and no "try again", and the walk fails, with or
// without a terminal.
func TestLoginWalkNamesARefusedSignIn(t *testing.T) {
	f := newFableLoginFixture(t)
	testutil.Setenv(t, "FAKE_CLAUDE_SUBSCRIPTION", "pro")
	addByLogin(t, f, "p@example.com", "default-3")
	for _, argv := range [][]string{{"models", "2", "--force", "mythos"}, {"disable", "2"}} {
		if code, _, errb := f.run(t, argv...); code != 0 {
			t.Fatalf("%v: exit %d %s", argv, code, errb)
		}
	}
	t.Cleanup(func() { setSigintNote("") })
	started := countLogins(t, f)
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"2", "--lineage", "mythos"}, cannotSignIn("Mythos login of b@example.com (Account-2)", "Account-2 must be enabled and run Mythos.")},
		{[]string{"3", "--lineage", "fable"}, cannotSignIn("Fable login of p@example.com (Account-3)", "Account-3's plan does not offer Fable. If it runs Fable, force it first: tycswap models 3 --force fable")},
	} {
		for _, terminal := range []bool{true, false} {
			code, out, errb := f.loginRun(t, "\n\nq\n", terminal, tc.argv...)
			if code != 1 || out != "" || errb != tc.want || len(*started) != 0 {
				t.Fatalf("login %v (terminal %v): exit %d, %d logins started, stdout %q, stderr:\n%s", tc.argv, terminal, code, len(*started), out, errb)
			}
		}
	}
}

// holdAccount makes the retired Fable group hold num's login.
func holdAccount(t *testing.T, num, email string) {
	t.Helper()
	root := paths.GetBackupRoot()
	reg := &groups.Registry{Version: 1, Claims: map[string]groups.Owner{num: {
		Scope:      string(groups.Fable),
		ProfileDir: groups.ProfileDir(root, groups.Fable),
		Account:    groups.Account{Number: num, Email: email},
	}}}
	if err := reg.Save(root); err != nil {
		t.Fatal(err)
	}
}

// A walk with logins it may sign in and one it may not signs in the others,
// names the refused one before and after them, leaves it out of "Still
// missing" and fails.
func TestLoginWalkWithAllowedAndRefusedLogins(t *testing.T) {
	f := newLoginWalkFixture(t)
	holdAccount(t, "2", "b@example.com")
	refusal := "Error: default login of b@example.com (Account-2) cannot be signed in: Account-2 (b@example.com) is held by the retired"
	logins := walkSignIns(t, nil)
	code, out, errb := f.loginRun(t, "\n\ns\n", true)
	if code != 1 || strings.Count(errb, refusal) != 2 || len(logins.emails) != 2 {
		t.Fatalf("exit %d, signed in as %q, stderr %q, out:\n%s", code, logins.emails, errb, out)
	}
	inOrder(t, out, "3 sign-ins needed:\n", "Signed in: ", "Skipped: Mythos login of c@example.com (Account-3).\n",
		"Still missing: 1 sign-in. Run tycswap login 3 again for the rest.\n")
	if strings.Contains(out, "default login of b@example.com") {
		t.Fatalf("the refused login is asked for or counted:\n%s", out)
	}

	code, out, errb = f.loginRun(t, "\n", true)
	if code != 1 || strings.Count(errb, refusal) != 2 || len(logins.emails) != 3 {
		t.Fatalf("the rest: exit %d, signed in as %q, stderr %q, out:\n%s", code, logins.emails, errb, out)
	}
	inOrder(t, out, "1 sign-in needed:\n", "Signed in: Mythos login of c@example.com (Account-3).\n")
	if strings.Contains(out, "Still missing") || strings.Contains(out, walkDone) {
		t.Fatalf("the rest: a refused login reads as missing or done:\n%s", out)
	}
}

// A group-held account's default renewal and a sign-in beside another
// lineage's login that cannot be read open no browser, asked for through the
// sign-in itself or through the walk.
func TestSignInRefusalsOpenNoBrowser(t *testing.T) {
	f := newFableLoginFixture(t)
	t.Cleanup(func() { setSigintNote("") })
	started := countLogins(t, f)
	holdAccount(t, "2", "b@example.com")
	var errb bytes.Buffer
	renewal := loginPair{num: "2", email: "b@example.com", login: reporting.LoginState{Lineage: reporting.LineageDefault}}
	if code := loginSignIn("tycswap", renewal, ioStreams{in: strings.NewReader(""), out: &bytes.Buffer{}, err: &errb}); code != 1 || !strings.Contains(errb.String(), "held by the retired") || len(*started) != 0 {
		t.Fatalf("a group-held renewal: exit %d stderr %q, %d logins started", code, errb.String(), len(*started))
	}
	if code, _, stderr := f.loginRun(t, "\n", true, "2", "--lineage", "default"); code != 1 || !strings.Contains(stderr, "held by the retired") || len(*started) != 0 {
		t.Fatalf("a group-held renewal in the walk: exit %d stderr %q, %d logins started", code, stderr, len(*started))
	}

	mythos := filepath.Join(store.MythosLoginDir(paths.GetBackupRoot(), "a@example.com", ""), ".credentials.json")
	if err := os.MkdirAll(mythos, 0o700); err != nil {
		t.Fatal(err)
	}
	unreadable := "Could not read Account-1's Mythos login to tell this sign-in from a copy of it"
	if code, _, stderr := f.run(t, "add", "--login", "--lineage", "fable", "--slot", "1"); code != 1 || !strings.Contains(stderr, unreadable) || len(*started) != 0 {
		t.Fatalf("an unreadable login: exit %d stderr %q, %d logins started", code, stderr, len(*started))
	}
	if code, _, stderr := f.loginRun(t, "\n", true, "1", "--lineage", "fable"); code != 1 || !strings.Contains(stderr, unreadable) || len(*started) != 0 {
		t.Fatalf("an unreadable login in the walk: exit %d stderr %q, %d logins started", code, stderr, len(*started))
	}
}

// When the decision's answer changes after the walk listed a login, the
// failed sign-in is named as refused and not offered again.
func TestLoginWalkOffersNoRetryForARefusalAfterTheListing(t *testing.T) {
	f := newFableLoginFixture(t)
	if code, _, errb := f.run(t, "models", "2", "--force", "mythos"); code != 0 {
		t.Fatalf("models 2 --force mythos: exit %d %s", code, errb)
	}
	t.Cleanup(func() { setSigintNote("") })
	started := countLogins(t, f)
	prev, calls := loginSignIn, 0
	t.Cleanup(func() { loginSignIn = prev })
	loginSignIn = func(prog string, p loginPair, s ioStreams) int {
		calls++
		quiet := ioStreams{in: strings.NewReader(""), out: &bytes.Buffer{}, err: &bytes.Buffer{}}
		if code := run("tycswap", []string{"disable", "2"}, quiet, false, false); code != 0 {
			t.Fatalf("disable 2: exit %d", code)
		}
		return prev(prog, p, s)
	}
	code, out, errb := f.loginRun(t, "\n\n\nq\n", true, "2", "--lineage", "mythos")
	refusal := cannotSignIn("Mythos login of b@example.com (Account-2)", "Account-2 must be enabled and run Mythos.")
	if code != 1 || calls != 1 || len(*started) != 0 || strings.Contains(out, walkRetry) || strings.Count(errb, refusal) != 2 {
		t.Fatalf("exit %d, %d sign-ins, %d logins started, stderr %q, out:\n%s", code, calls, len(*started), errb, out)
	}
	if strings.Contains(out, "Still missing") || strings.Contains(out, "Failed: ") {
		t.Fatalf("the refused login reads as failed or missing:\n%s", out)
	}
}

// A disabled account's Fable login, asked for by name, is signed in and
// stored; the Fable store is not switched to it and the walk is done.
func TestLoginWalkSignsInADisabledAccountsFableLogin(t *testing.T) {
	f := newFableLoginFixture(t)
	if code, _, errb := f.run(t, "disable", "2"); code != 0 {
		t.Fatalf("disable 2: exit %d %s", code, errb)
	}
	t.Cleanup(func() { setSigintNote("") })
	logins := walkSignIns(t, nil)
	code, out, errb := f.loginRun(t, "\n", true, "2", "--lineage", "fable")
	if code != 0 || errb != "" || !reflect.DeepEqual(logins.emails, []string{"b@example.com"}) || strings.Contains(out, walkRetry) {
		t.Fatalf("exit %d, signed in as %q, stderr %q, out:\n%s", code, logins.emails, errb, out)
	}
	inOrder(t, out, "Sign-in 1 of 1: Fable login of b@example.com (Account-2).\n"+walkPrompt,
		"Account-2 is disabled: the Fable store was not switched to it.\n",
		"Signed in: Fable login of b@example.com (Account-2).\n"+walkDone)
	if st := fableState(t); st.On {
		t.Fatalf("the Fable store was switched to a disabled account: %+v", st)
	}
}

// With nothing to sign in for an account, the walk offers --lineage only for
// the logins that account may sign in.
func TestLoginNothingNeededOffersOnlyWhatMayBeSignedIn(t *testing.T) {
	f := newFableLoginFixture(t)
	testutil.Setenv(t, "FAKE_CLAUDE_SUBSCRIPTION", "pro")
	addByLogin(t, f, "p@example.com", "default-3")
	if code, _, errb := f.run(t, "add-token", "sk-ant-api03-test-key-4", "--email", "k@example.com", "--slot", "4"); code != 0 {
		t.Fatalf("add-token: exit %d %s", code, errb)
	}
	for num, want := range map[string]string{
		"2": "No login of Account-2 needs a sign-in. To sign one in anyway: tycswap login 2 --lineage default|fable\n",
		"3": "No login of Account-3 needs a sign-in. To sign one in anyway: tycswap login 3 --lineage default\n",
		"4": "No login of Account-4 needs a sign-in.\n",
	} {
		if code, out, _ := f.loginRun(t, "", true, num); code != 0 || out != want {
			t.Errorf("login %s: exit %d out %q, want %q", num, code, out, want)
		}
	}
	// macOS holds no Fable or Mythos login.
	onPlatform(t, platform.MacOS)
	want := "No login of Account-2 needs a sign-in. To sign one in anyway: tycswap login 2 --lineage default\n"
	if code, out, _ := f.loginRun(t, "", true, "2"); code != 0 || out != want {
		t.Errorf("login 2 on macOS: exit %d out %q, want %q", code, out, want)
	}
}

func TestLoginArguments(t *testing.T) {
	f := newFableWalkFixture(t)
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"--json"}, "--json goes with --list"},
		{[]string{"--lineage", "codex"}, "unknown lineage: codex (default, fable or mythos)"},
		{[]string{"--lineage"}, "argument --lineage: expected one argument"},
		{[]string{"1", "2"}, "unrecognized arguments: 2"},
		{[]string{"--all"}, "unrecognized option: --all"},
	} {
		code, out, errb := f.loginRun(t, "", true, tc.argv...)
		if code != 2 || out != "" || !strings.HasSuffix(strings.TrimSpace(errb), "tycswap login: error: "+tc.want) {
			t.Errorf("%v: exit %d out %q stderr %q", tc.argv, code, out, errb)
		}
	}
	if code, out, _ := f.loginRun(t, "", true, "--help"); code != 0 || !strings.HasPrefix(out, "usage: tycswap login [ID] [--lineage default|fable|mythos] [--list [--json]]") {
		t.Fatalf("help: exit %d\n%s", code, out)
	}
}
