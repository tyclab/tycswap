// storelogin.go — one pipeline for a browser sign-in of any lineage (DESIGN
// A137): the shared opening (the login's material and identity, the roster,
// the account it must be, the not-a-copy check), then the lineage's own
// writer under its own locks (default A56/A82, Fable A101, Mythos A109).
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
	if req.Lineage == LineageFable {
		if _, err := s.ForFable(); err != nil {
			return AddLoginResult{}, err
		}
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
	case LineageFable:
		login.num, err = fableLoginSlot(s, data, email, org, req.Slot)
	case LineageMythos:
		login.num, err = mythosLoginSlot(s, data, email, org, req.Slot)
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

// errLoginNotStored refuses a second login of an account the roster does
// not hold as an OAuth account.
func errLoginNotStored(email string) error {
	return cerr.Validation("Account %s is not stored yet: add it first with tycswap add --login.", email)
}

// mythosLoginSlot is the OAuth roster account a Mythos sign-in names,
// refused when it is not stored, is not the --slot account, or is disabled
// or does not run Mythos.
func mythosLoginSlot(s *store.Store, data *store.SequenceData, email, org string, slot *int) (string, error) {
	num := s.FindAccountSlot(data, email, org)
	if num == "" || s.AccountKindFor(num) != "oauth" {
		return "", errLoginNotStored(email)
	}
	if slot != nil && strconv.Itoa(*slot) != num {
		return "", errOtherAccount(data, email, strconv.Itoa(*slot))
	}
	if store.DisabledFrom(data, num) || !s.MythosFor(data, num) {
		return "", errMythosNotServed(num)
	}
	return num, nil
}

func errMythosNotServed(num string) error {
	return cerr.Validation("Account-%s must be enabled and run Mythos.", num)
}

// refuseCopiedLogin refuses a login whose refresh-token fingerprint is
// another lineage's login of the same account, stored or live: each login is
// an independent sign-in (DESIGN A100, A101, A137). Another lineage's login
// that cannot be read refuses the sign-in, which could be its copy; an
// absent one is no copy.
func refuseCopiedLogin(s *store.Store, lineage, num, email, org, creds string) error {
	fp := oauth.CredentialFingerprint(creds)
	if fp == nil {
		return nil
	}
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
	for _, other := range []string{LineageDefault, LineageFable, LineageMythos} {
		for _, creds := range others[other] {
			if theirs := oauth.CredentialFingerprint(creds); theirs != nil && *theirs == *fp {
				return cerr.Validation("This is Account-%s's %s, not a second sign-in; sign in again in the browser.", num, lineageLogin(other))
			}
		}
	}
	return readErr
}

// SignInRefusal is a sign-in's refusal before the browser opens: nil when a
// login of lineage may be stored for account num.
func SignInRefusal(s *store.Store, data *store.SequenceData, lineage, num, email string) error {
	kind := s.AccountKindFor(num)
	switch {
	case lineage == LineageFable && kind == "api_key":
		return ErrFableNotStored(email)
	case lineage == LineageFable:
		return FablePlanRefusal(s, data, num)
	case kind != "oauth" && lineage == LineageMythos:
		return errLoginNotStored(email)
	case kind != "oauth":
		return cerr.Validation("Account-%s is an API-key account: tycswap add-token --slot %s renews its key.", num, num)
	case lineage == LineageMythos && (store.DisabledFrom(data, num) || !s.MythosFor(data, num)):
		return errMythosNotServed(num)
	}
	return nil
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
