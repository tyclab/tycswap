package lifecycle

import (
	"errors"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/oauth"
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

// Each login of an account is a sign-in of its own (DESIGN A137): a sign-in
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
	err = SignInRefusal(s, readSeq(t, s), LineageDefault, "4", "d@example.com")
	wantValidation(t, "an API key's default sign-in", err, "Account-4 is an API-key account: tycswap add-token --slot 4 renews its key.")
}

// readFableLogin is num's stored Fable login.
func readFableLogin(s *store.Store, num, email string) (string, error) {
	f, err := s.ForFable()
	if err != nil {
		return "", err
	}
	return f.ReadAccountCredentials(num, email)
}
