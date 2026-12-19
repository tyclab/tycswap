package lifecycle

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/store"
)

// wantValidation fails unless err is a ValidationError whose text is want.
func wantValidation(t *testing.T, what string, err error, want string) {
	t.Helper()
	var typed *cerr.Error
	if !errors.As(err, &typed) || typed.Kind != cerr.KindValidation || err.Error() != want {
		t.Fatalf("%s: %v (%T), want ValidationError %q", what, err, err, want)
	}
}

// Each login of an account is a sign-in of its own: a sign-in
// whose refresh token is another lineage's login of the account, stored or
// live, is refused for every lineage, and nothing is stored.
func TestEachLoginIsASignInOfItsOwn(t *testing.T) {
	s := fableMarkStore(t)
	setRecordKey(t, s, "2", "mythos", true)
	if _, err := AddFableLogin(s, loginAs(t, "b@example.com", "", planCreds("at-f2", "rt-f2", "max")), ip(2)); err != nil {
		t.Fatal(err)
	}
	fable := func(token string) AddSource { return loginAs(t, "b@example.com", "", planCreds("at-x", token, "max")) }
	copyOf := func(lineage string) string {
		return "This is Account-2's " + lineage + ", not a second sign-in; sign in again in the browser."
	}
	_, err := AddMythosLogin(s, fable("rt-f2"), ip(2))
	wantValidation(t, "Mythos as the Fable login", err, copyOf("Fable login"))
	_, err = AddMythosLogin(s, fable("rt-d2"), ip(2))
	wantValidation(t, "Mythos as the default login", err, copyOf("default login"))
	// The Fable store's live login, rotated since it was stored, is the Fable
	// login too.
	writeFableLive(t, s, planCreds("at-f2b", "rt-f2b", "max"))
	_, err = AddMythosLogin(s, fable("rt-f2b"), ip(2))
	wantValidation(t, "Mythos as the Fable store's live login", err, copyOf("Fable login"))
	if login, _ := s.MythosLogin(readSeq(t, s), "2"); login.Present {
		t.Fatal("a refused Mythos sign-in stored a login")
	}
	if _, err := AddMythosLogin(s, fable("rt-m2"), ip(2)); err != nil {
		t.Fatalf("an own Mythos sign-in: %v", err)
	}
	_, err = AddFableLogin(s, fable("rt-m2"), ip(2))
	wantValidation(t, "Fable as the Mythos login", err, copyOf("Mythos login"))
	for token, lineage := range map[string]string{"rt-f2": "Fable login", "rt-m2": "Mythos login"} {
		_, err := StoreLogin(s, LoginRequest{Lineage: LineageDefault, Src: fable(token), Renew: "2"})
		wantValidation(t, "default as the "+lineage, err, copyOf(lineage))
	}
	if backup, _ := s.ReadAccountCredentials("2", "b@example.com"); oauth.ExtractAccessToken(backup) != "at-d2" {
		t.Fatalf("a refused default sign-in replaced the default login: %s", backup)
	}
	if fableLogin, _ := readFableLogin(s, "2", "b@example.com"); !strings.Contains(fableLogin, "rt-f2") {
		t.Fatalf("a refused Fable sign-in replaced the Fable login: %s", fableLogin)
	}
}

// writeFableLive writes the Fable store's live login, as Claude Code's own
// refresh rewrites it.
func writeFableLive(t *testing.T, s *store.Store, creds string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(paths.FableStoreDir(s.BackupDir()), ".credentials.json"), []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Another lineage's login that cannot be read refuses the sign-in with a
// CredentialReadError naming it, and nothing is stored; an absent one is no
// copy.
func TestAnUnreadableLoginRefusesTheSignIn(t *testing.T) {
	s := fableMarkStore(t)
	setRecordKey(t, s, "2", "mythos", true)
	if _, err := AddFableLogin(s, loginAs(t, "b@example.com", "", planCreds("at-f2", "rt-f2", "max")), ip(2)); err != nil {
		t.Fatal(err)
	}
	unreadable := func(path string) func() {
		t.Helper()
		saved, _ := os.ReadFile(path)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return func() {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if saved != nil {
				if err := os.WriteFile(path, saved, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	wantRead := func(what string, err error, name string) {
		t.Helper()
		var typed *cerr.Error
		if !errors.As(err, &typed) || typed.Kind != cerr.KindCredentialRead || !strings.HasPrefix(err.Error(), "Could not read "+name+" to tell this sign-in from a copy of it: ") {
			t.Fatalf("%s: %v (%T), want a CredentialReadError naming %s", what, err, err, name)
		}
	}
	restore := unreadable(filepath.Join(paths.FableStoreDir(s.BackupDir()), ".credentials.json"))
	err := DecideSignIn(s, readSeq(t, s), LineageMythos, "2", false)
	wantRead("an unreadable live Fable login before the browser", err, "the Fable store's live login")
	_, err = AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-m2", "rt-m2", "max")), ip(2))
	wantRead("an unreadable live Fable login", err, "the Fable store's live login")
	if login, _ := s.MythosLogin(readSeq(t, s), "2"); login.Present {
		t.Fatal("a refused Mythos sign-in stored a login")
	}
	restore()
	mythos := filepath.Join(store.MythosLoginDir(s.BackupDir(), "b@example.com", ""), ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(mythos), 0o700); err != nil {
		t.Fatal(err)
	}
	restore = unreadable(mythos)
	_, err = StoreLogin(s, LoginRequest{Lineage: LineageDefault, Src: loginAs(t, "b@example.com", "", planCreds("at-n2", "rt-n2", "max")), Renew: "2"})
	wantRead("an unreadable Mythos login", err, "Account-2's Mythos login")
	if backup, _ := s.ReadAccountCredentials("2", "b@example.com"); oauth.ExtractAccessToken(backup) != "at-d2" {
		t.Fatalf("a refused default sign-in replaced the default login: %s", backup)
	}
	restore()
	if _, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-m2", "rt-m2", "max")), ip(2)); err != nil {
		t.Fatalf("with every login readable or absent: %v", err)
	}
}

// A renewal of Account-N's default login refuses another account's sign-in
// and stores nothing; its own sign-in renews the login in place.
func TestDefaultRenewalIsTheAccountsOwn(t *testing.T) {
	s := fableMarkStore(t)
	other := loginAs(t, "a@example.com", "", planCreds("at-n1", "rt-n1", "max"))
	_, err := StoreLogin(s, LoginRequest{Lineage: LineageDefault, Src: other, Renew: "2"})
	wantValidation(t, "another account", err, "This sign-in is a@example.com, not Account-2 (b@example.com); nothing stored.")
	if backup, _ := s.ReadAccountCredentials("1", "a@example.com"); oauth.ExtractAccessToken(backup) != "at-d1" {
		t.Fatalf("the refused sign-in renewed Account-1: %s", backup)
	}
	added, err := StoreLogin(s, LoginRequest{Lineage: LineageDefault, Src: loginAs(t, "b@example.com", "", planCreds("at-n2", "rt-n2", "max")), Renew: "2"})
	if err != nil || added.Number != "2" || !added.Refreshed {
		t.Fatalf("own renewal: %+v, %v", added, err)
	}
	if backup, _ := s.ReadAccountCredentials("2", "b@example.com"); oauth.ExtractAccessToken(backup) != "at-n2" {
		t.Fatalf("Account-2's default login after its renewal: %s", backup)
	}
	if len(readSeq(t, s).Sequence) != 5 {
		t.Fatal("the renewal changed the roster's accounts")
	}
	// A roster that disappeared holds no account to renew.
	if err := os.Remove(s.SequenceFile); err != nil {
		t.Fatal(err)
	}
	_, err = StoreLogin(s, LoginRequest{Lineage: LineageDefault, Src: loginAs(t, "b@example.com", "", planCreds("at-n3", "rt-n3", "max")), Renew: "2"})
	wantValidation(t, "no roster", err, "Account b@example.com is not stored yet: add it first with tycswap add --login.")
}

// A Mythos sign-in's refusals are typed like the Fable sign-in's.
func TestMythosSignInRefusalsAreTyped(t *testing.T) {
	s := fableMarkStore(t)
	_, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-m", "rt-m", "max")), ip(2))
	wantValidation(t, "no Mythos", err, "Account-2 must be enabled and run Mythos.")
	setRecordKey(t, s, "2", "mythos", true)
	_, err = AddMythosLogin(s, loginAs(t, "z@example.com", "", planCreds("at-m", "rt-m", "max")), nil)
	wantValidation(t, "not stored", err, "Account z@example.com is not stored yet: add it first with tycswap add --login.")
	_, err = AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-m", "rt-m", "max")), ip(1))
	wantValidation(t, "another slot", err, "This sign-in is b@example.com, not Account-1 (a@example.com); nothing stored.")
	err = DecideSignIn(s, readSeq(t, s), LineageDefault, "4", false)
	wantValidation(t, "an API key's default sign-in", err, "Account-4 is an API-key account: tycswap add-token --slot 4 renews its key.")
}

// DecideSignIn refuses before the browser what cannot be stored, or a
// --switch that cannot happen: a disabled account's Fable login may be
// signed in, its --switch not, whatever the Fable store holds; a group hold
// refuses only the default login, as the store would.
func TestDecideSignInBeforeTheBrowser(t *testing.T) {
	s := fableMarkStore(t)
	decide := func(lineage, num string, switchAfter bool) error {
		t.Helper()
		return DecideSignIn(s, readSeq(t, s), lineage, num, switchAfter)
	}
	allowed := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	allowed("an enabled account's Fable login", decide(LineageFable, "2", false))
	wantValidation(t, "a plan without Fable", decide(LineageFable, "3", false), "Account-3's plan does not offer Fable. If it runs Fable, force it first: tycswap models 3 --force fable")
	wantValidation(t, "an API key's Fable sign-in", decide(LineageFable, "4", false), "Account d@example.com is not stored yet: add it first with tycswap add --login.")
	wantValidation(t, "an API key's Mythos sign-in", decide(LineageMythos, "4", false), "Account d@example.com is not stored yet: add it first with tycswap add --login.")
	wantValidation(t, "an enabled account that does not run Mythos", decide(LineageMythos, "1", false), "Account-1 must be enabled and run Mythos.")
	var typed *cerr.Error
	if err := decide(LineageDefault, "9", false); !errors.As(err, &typed) || typed.Kind != cerr.KindAccountNotFound || err.Error() != "Account-9 does not exist" {
		t.Fatalf("a missing account: %v", err)
	}

	setRecordKey(t, s, "2", "disabled", true)
	allowed("a disabled account's Fable login, empty store", decide(LineageFable, "2", false))
	disabled := "Account-2 is disabled. Enable it with tycswap enable 2 before selecting it."
	wantValidation(t, "--switch to a disabled account, empty store", decide(LineageFable, "2", true), disabled)
	setRecordKey(t, s, "2", "mythos", true)
	wantValidation(t, "a disabled account's Mythos sign-in", decide(LineageMythos, "2", false), "Account-2 must be enabled and run Mythos.")
	allowed("a disabled account's default login", decide(LineageDefault, "2", false))

	if _, err := AddFableLogin(s, loginAs(t, "a@example.com", "", planCreds("at-f1", "rt-f1", "max")), ip(1)); err != nil {
		t.Fatal(err)
	}
	writeFableLive(t, s, planCreds("at-f1", "rt-f1", "max"))
	allowed("a disabled account's Fable login, store in use", decide(LineageFable, "2", false))
	wantValidation(t, "--switch to a disabled account, store in use", decide(LineageFable, "2", true), disabled)
	allowed("--switch to an enabled account, store in use", decide(LineageFable, "1", true))

	reg := &groups.Registry{Version: 1, Claims: map[string]groups.Owner{"1": {
		Scope:      string(groups.Fable),
		ProfileDir: groups.ProfileDir(s.BackupDir(), groups.Fable),
		Account:    groups.Account{Number: "1", Email: "a@example.com"},
	}}}
	if err := reg.Save(s.BackupDir()); err != nil {
		t.Fatal(err)
	}
	if err := decide(LineageDefault, "1", false); !errors.As(err, &typed) || typed.Kind != cerr.KindSession || !strings.Contains(err.Error(), "held by the retired") {
		t.Fatalf("a group-held account's default login: %v", err)
	}
	allowed("a group-held account's Fable login", decide(LineageFable, "1", false))

	// macOS holds no Fable or Mythos login; its default login is decided as
	// anywhere.
	s.Platform = platform.MacOS
	for _, lineage := range []string{LineageFable, LineageMythos} {
		if err := decide(lineage, "1", false); !errors.Is(err, store.ErrFableUnsupported) {
			t.Fatalf("macOS, %s: %v", lineage, err)
		}
	}
	allowed("macOS, the default login", decide(LineageDefault, "2", false))
}

// FableActivation is what storing a Fable login does to the Fable store as
// it is then: an enabled account is switched to when the store is empty or
// with --switch; a disabled one never, with a note only where the empty store
// would have been switched.
func TestFableActivation(t *testing.T) {
	s := fableMarkStore(t)
	activation := func(what, num string, switchAfter bool, want SignIn) {
		t.Helper()
		if got, err := FableActivation(s, readSeq(t, s), num, switchAfter); err != nil || got != want {
			t.Fatalf("%s: %+v, %v; want %+v", what, got, err, want)
		}
	}
	activation("an enabled account, empty store", "2", false, SignIn{Activate: true})
	setRecordKey(t, s, "2", "disabled", true)
	activation("a disabled account, empty store", "2", false, SignIn{Note: "Account-2 is disabled: the Fable store was not switched to it."})
	if _, err := FableActivation(s, readSeq(t, s), "2", true); err == nil {
		t.Fatal("--switch to a disabled account was not refused")
	}
	if _, err := AddFableLogin(s, loginAs(t, "a@example.com", "", planCreds("at-f1", "rt-f1", "max")), ip(1)); err != nil {
		t.Fatal(err)
	}
	writeFableLive(t, s, planCreds("at-f1", "rt-f1", "max"))
	activation("a disabled account, store in use", "2", false, SignIn{})
	activation("an enabled account, store in use", "1", false, SignIn{})
	activation("--switch, store in use", "1", true, SignIn{Activate: true})
}

// A direct Mythos sign-in on macOS is refused before anything is read, as
// the Fable one is.
func TestStoreLoginNeedsTheFableScopeForMythos(t *testing.T) {
	s := fableMarkStore(t)
	setRecordKey(t, s, "2", "mythos", true)
	s.Platform = platform.MacOS
	if _, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-m2", "rt-m2", "max")), ip(2)); !errors.Is(err, store.ErrFableUnsupported) {
		t.Fatalf("a Mythos sign-in on macOS: %v", err)
	}
}

// Without --slot the account is known once the sign-in names it: --switch to
// a disabled account is refused there, before anything is stored.
func TestFableSignInSwitchToADisabledAccountStoresNothing(t *testing.T) {
	s := fableMarkStore(t)
	setRecordKey(t, s, "2", "disabled", true)
	_, err := StoreLogin(s, LoginRequest{Lineage: LineageFable, Src: loginAs(t, "b@example.com", "", planCreds("at-f2", "rt-f2", "max")), Switch: true})
	wantValidation(t, "--switch without --slot", err, "Account-2 is disabled. Enable it with tycswap enable 2 before selecting it.")
	if login, err := readFableLogin(s, "2", "b@example.com"); login != "" || err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the refused sign-in stored a Fable login: %q, %v", login, err)
	}
	if _, err := StoreLogin(s, LoginRequest{Lineage: LineageFable, Src: loginAs(t, "b@example.com", "", planCreds("at-f2", "rt-f2", "max"))}); err != nil {
		t.Fatalf("without --switch: %v", err)
	}
}

// readFableLogin is num's stored Fable login.
func readFableLogin(s *store.Store, num, email string) (string, error) {
	f, err := s.ForFable()
	if err != nil {
		return "", err
	}
	return f.ReadAccountCredentials(num, email)
}
