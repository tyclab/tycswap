// storelogin.go — one pipeline for a browser sign-in of any lineage: the shared opening (the login's material and identity, the roster,
// the account it must be, the not-a-copy check), then the lineage's own
// writer under its own locks (default, Fable, Mythos).
package lifecycle

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
)

// The lineages a sign-in stores.
const (
	LineageDefault = "default"
	LineageFable   = "fable"
	LineageMythos  = "mythos"
)

// LoginRequest is one sign-in to store. Slot: for a Fable or Mythos login
// the account it must be; for a default login add's --slot, which may
// displace another account. Renew: the account whose default login the
// sign-in renews; another identity is refused and nothing displaced.
type LoginRequest struct {
	Lineage   string
	Src       AddSource
	Slot      *int
	Renew     string
	AssumeYes bool
	Alias     *string
	// Switch: add's --switch, which a Fable sign-in's decision weighs.
	Switch bool
}

// openedLogin is what the shared opening read: the login's credential and
// identity, the roster, and the account it is ("" for a new default login).
type openedLogin struct {
	creds, email, org, num string
	data                   *store.SequenceData
}

// StoreLogin stores a sign-in of req's lineage. A default login from the
// live store (tycswap add) has no opening: add's own rules apply.
func StoreLogin(s *store.Store, req LoginRequest) (AddLoginResult, error) {
	if err := lineageRefusal(s, req.Lineage); err != nil {
		return AddLoginResult{}, err
	}
	if !req.Src.isLoginDir() {
		if req.Lineage != LineageDefault {
			return AddLoginResult{}, errLoginIncomplete()
		}
		return SaveLogin(s, req.Src, req.Slot, req.AssumeYes, req.Alias)
	}
	login, err := openLogin(s, req)
	if err != nil {
		return AddLoginResult{}, err
	}
	switch req.Lineage {
	case LineageFable:
		num, err := writeFableLogin(s, login)
		return AddLoginResult{Number: num, Email: login.email}, err
	case LineageMythos:
		num, err := writeMythosLogin(s, login, req.Slot)
		return AddLoginResult{Number: num, Email: login.email}, err
	}
	return SaveLogin(s, req.Src, req.Slot, req.AssumeYes, req.Alias)
}

// openLogin reads the sign-in's material and identity and the roster, and
// refuses, storing nothing, a login of an account it may not be stored for
// and a copy of another lineage's login of its account.
func openLogin(s *store.Store, req LoginRequest) (openedLogin, error) {
	var login openedLogin
	creds, _, err := req.Src.material(s)
	email, org, ok := req.Src.identity(s)
	if req.Lineage == LineageDefault && (err != nil || !ok) {
		// add's own checks name what is wrong with a default login, as before.
		return login, nil
	}
	if err != nil {
		return login, err
	}
	if !ok || req.Lineage == LineageMythos && oauth.CredentialFingerprint(creds) == nil {
		return login, errLoginIncomplete()
	}
	data, err := s.ReadSequence()
	if err != nil {
		return login, err
	}
	login = openedLogin{creds: creds, email: email, org: org, data: data}
	switch req.Lineage {
	case LineageFable, LineageMythos:
		login.num, err = loginSlot(s, data, req.Lineage, email, org, req.Slot, req.Switch)
	default:
		login.num = s.FindAccountSlot(data, email, org)
		switch {
		case req.Renew != "" && data == nil:
			err = errLoginNotStored(email)
		case req.Renew != "" && login.num != req.Renew:
			err = errOtherAccount(data, email, req.Renew)
		}
	}
	if err != nil || login.num == "" {
		return login, err
	}
	return login, refuseCopiedLogin(s, req.Lineage, login.num, email, org, creds)
}

// errOtherAccount refuses a sign-in that came back as another account than
// Account-want.
func errOtherAccount(data *store.SequenceData, email, want string) error {
	other := ""
	if rec, ok := recordAt(data, want); ok {
		other = " (" + rec.str("email") + ")"
	}
	return cerr.Validation("This sign-in is %s, not Account-%s%s; nothing stored.", email, want, other)
}

// errLoginNotStored refuses a login of an identity the roster does not hold
// as an OAuth account: not stored, or an API-key account.
func errLoginNotStored(email string) error {
	return cerr.Validation("Account %s is not stored yet: add it first with tycswap add --login.", email)
}

// loginSlot is the roster account a Fable or Mythos sign-in came back as,
// refused when it is not stored, is not the --slot account, or the
// account's rules of DecideSignIn refuse it (signInRules).
func loginSlot(s *store.Store, data *store.SequenceData, lineage, email, org string, slot *int, switchAfter bool) (string, error) {
	num := s.FindAccountSlot(data, email, org)
	if num == "" {
		return "", errLoginNotStored(email)
	}
	if slot != nil && strconv.Itoa(*slot) != num {
		return "", errOtherAccount(data, email, strconv.Itoa(*slot))
	}
	if err := signInRules(s, data, lineage, num, email, switchAfter); err != nil {
		return "", err
	}
	return num, nil
}

func errMythosNotServed(num string) error {
	return cerr.Validation("Account-%s must be enabled and run Mythos.", num)
}

// refuseCopiedLogin refuses a login whose refresh-token fingerprint is
// another lineage's login of the same account, stored or live: each login is
// an independent sign-in. Another lineage's login
// that cannot be read refuses the sign-in, which could be its copy; an
// absent one is no copy.
func refuseCopiedLogin(s *store.Store, lineage, num, email, org, creds string) error {
	fp := oauth.CredentialFingerprint(creds)
	if fp == nil {
		return nil
	}
	others, readErr := otherLogins(s, lineage, num, email, org)
	for _, other := range []string{LineageDefault, LineageFable, LineageMythos} {
		for _, creds := range others[other] {
			if theirs := oauth.CredentialFingerprint(creds); theirs != nil && *theirs == *fp {
				return cerr.Validation("This is Account-%s's %s, not a second sign-in; sign in again in the browser.", num, lineageLogin(other))
			}
		}
	}
	return readErr
}

// otherLogins is account num's logins of the other lineages, stored or live,
// by lineage; the error names one that is there but cannot be read.
func otherLogins(s *store.Store, lineage, num, email, org string) (map[string][]string, error) {
	others := map[string][]string{}
	var readErr error
	read := func(other, what, value string, err error) {
		if err != nil && !errors.Is(err, fs.ErrNotExist) && readErr == nil {
			readErr = cerr.CredentialRead("Could not read %s to tell this sign-in from a copy of it: %v; nothing stored.", what, err)
		}
		others[other] = append(others[other], value)
	}
	if lineage != LineageDefault {
		backup, err := s.ReadAccountCredentials(num, email)
		read(LineageDefault, "Account-"+num+"'s default login", backup, err)
		live, _, err := s.Creds.ReadActive()
		read(LineageDefault, "the live default login", live, err)
	}
	if f, err := s.ForFable(); err == nil && lineage != LineageFable {
		stored, err := f.ReadAccountCredentials(num, email)
		read(LineageFable, "Account-"+num+"'s Fable login", stored, err)
		live, _, err := f.Creds.ReadActive()
		read(LineageFable, "the Fable store's live login", live, err)
	}
	if lineage != LineageMythos {
		raw, err := os.ReadFile(filepath.Join(store.MythosLoginDir(s.BackupDir(), email, org), ccfile.CredentialsFileName))
		read(LineageMythos, "Account-"+num+"'s Mythos login", string(raw), err)
	}
	return others, readErr
}

// SignIn is what a sign-in does once its login is stored. Activate: the
// Fable store is switched to the login by a switch by hand. Note: the line
// said once the login is stored, "" for none.
type SignIn struct {
	Activate bool
	Note     string
}

// DecideSignIn refuses, before the browser opens, a sign-in of account num's
// login of lineage that cannot be stored, or whose --switch (switchAfter)
// cannot happen. A sign-in without an account learns it from the browser:
// there loginSlot asks signInRules, the copy check reads the other logins
// again, and the writer checks the roster again under its lock. What the
// stored Fable login does to the store is asked once it is stored
// (FableActivation), on the store as it is then.
func DecideSignIn(s *store.Store, data *store.SequenceData, lineage, num string, switchAfter bool) error {
	if err := lineageRefusal(s, lineage); err != nil {
		return err
	}
	rec, ok := recordAt(data, num)
	if !ok {
		return cerr.AccountNotFound("Account-%s does not exist", num)
	}
	email := rec.str("email")
	if err := signInRules(s, data, lineage, num, email, switchAfter); err != nil {
		return err
	}
	if lineage == LineageDefault {
		if err := refuseGroupHeld(s, num); err != nil {
			return err
		}
	}
	_, err := otherLogins(s, lineage, num, email, rec.str("organizationUuid"))
	return err
}

// lineageRefusal refuses a Fable or Mythos login where no Fable scope can
// be: macOS keeps Claude Code's login in the Keychain.
func lineageRefusal(s *store.Store, lineage string) error {
	if lineage == LineageDefault {
		return nil
	}
	_, err := s.ForFable()
	return err
}

// signInRules are the account's own rules for a login of lineage: its kind;
// for Fable the plan, catalog or force, and FableActivation's refusal; for
// Mythos enabled and running Mythos.
func signInRules(s *store.Store, data *store.SequenceData, lineage, num, email string, switchAfter bool) error {
	kind := s.AccountKindFor(num)
	switch {
	case kind != "oauth" && lineage != LineageDefault:
		return errLoginNotStored(email)
	case kind != "oauth":
		return cerr.Validation("Account-%s is an API-key account: tycswap add-token --slot %s renews its key.", num, num)
	case lineage == LineageFable:
		if err := FablePlanRefusal(s, data, num); err != nil {
			return err
		}
		_, err := FableActivation(s, data, num, switchAfter)
		return err
	case lineage == LineageMythos && (store.DisabledFrom(data, num) || !s.MythosFor(data, num)):
		return errMythosNotServed(num)
	}
	return nil
}

// FableActivation is what storing account num's Fable login does to the
// Fable store as it is now: a switch by hand to it while the store holds no
// login, or with switchAfter. A disabled account is not switched to: its
// login is stored and the note says so; switchAfter for it is refused.
func FableActivation(s *store.Store, data *store.SequenceData, num string, switchAfter bool) (SignIn, error) {
	f, err := s.ForFable()
	if err != nil {
		return SignIn{}, err
	}
	empty := !f.HasLiveLogin()
	switch {
	case !store.DisabledFrom(data, num):
		return SignIn{Activate: switchAfter || empty}, nil
	case switchAfter:
		return SignIn{}, switching.RefuseDisabled(data, num)
	case empty:
		return SignIn{Note: "Account-" + num + " is disabled: the Fable store was not switched to it."}, nil
	}
	return SignIn{}, nil
}

func lineageLogin(lineage string) string {
	switch lineage {
	case LineageFable:
		return "Fable login"
	case LineageMythos:
		return "Mythos login"
	}
	return "default login"
}
