//go:build linux

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/atomicfile"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/oauth"
)

func MythosLoginRoot(root string) string {
	return filepath.Join(root, "mythos", "accounts")
}

// The identity, including the organization, is stable across slot moves.
// A running Claude keeps this directory for its entire session.
func MythosLoginDir(root, email, org string) string {
	return filepath.Join(MythosLoginRoot(root), AccountIdentityDigest(email, org))
}

func AccountIdentityDigest(email, org string) string {
	hash := sha256.Sum256([]byte(email + "\x00" + org))
	return hex.EncodeToString(hash[:])
}

type MythosLoginInfo struct {
	Dir string
	// Present: the credential file exists; SignedIn: it holds a token.
	Present, SignedIn bool
	Ready             bool // Marked, enabled OAuth account with its own signed-in credential.
	SignInEnds        time.Time
	Ended             bool // SignInEnds has come.
}

// MythosLogin reads the independent login. Marked OAuth accounts without a
// credential still need a sign-in. A filesystem error is reported separately.
func (s *Store) MythosLogin(data *SequenceData, num string) (MythosLoginInfo, error) {
	rec, ok := recordFor(data, num)
	if !ok || kindFrom(data, num) != "oauth" {
		return MythosLoginInfo{}, nil
	}
	email, org := strField(rec, "email"), strField(rec, "organizationUuid")
	login := MythosLoginInfo{Dir: MythosLoginDir(s.BackupDir(), email, org)}
	marked := s.MythosFor(data, num)
	raw, err := os.ReadFile(filepath.Join(login.Dir, ccfile.CredentialsFileName))
	if os.IsNotExist(err) {
		if !marked {
			return MythosLoginInfo{}, nil
		}
		return login, nil
	}
	if err != nil {
		return login, err
	}
	login.Present = true
	login.SignedIn = oauth.ExtractAccessToken(string(raw)) != ""
	login.SignInEnds = oauth.SignInEnds(string(raw))
	login.Ended = oauth.SignInEnded(login.SignInEnds, s.Clk.Now())
	login.Ready = marked && !DisabledFrom(data, num) && login.SignedIn
	return login, nil
}

// HasMythosLogins reports whether some account was ever signed in for
// Mythos on this box: a Mythos login directory exists. A box that never was
// is not reminded of a Mythos sign-in, as a box without Fable
// logins is not; `tycswap login` offers it.
func (s *Store) HasMythosLogins() bool {
	entries, err := os.ReadDir(MythosLoginRoot(s.BackupDir()))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return true
		}
	}
	return false
}

func (s *Store) MythosLoginReady(data *SequenceData, num string) (string, bool) {
	// The ranker never needs to inspect an unmarked or disabled account's login.
	if DisabledFrom(data, num) || !s.MythosFor(data, num) {
		return "", false
	}
	login, _ := s.MythosLogin(data, num)
	if !login.Ready {
		return "", false
	}
	return login.Dir, true
}

// MythosLoginOffered is MythosLoginReady for a choice: a login that has ended
// is offered only while inUse, the identity digests of logins in use, names it.
func (s *Store) MythosLoginOffered(data *SequenceData, num string, inUse ...string) (string, bool) {
	dir, ready := s.MythosLoginReady(data, num)
	return dir, ready && (!s.OwnLoginEnded(data, num) || slices.Contains(inUse, filepath.Base(dir)))
}

// OwnLoginEnded reports whether the sign-in of account num's own login has ended.
func (s *Store) OwnLoginEnded(data *SequenceData, num string) bool {
	login, _ := s.MythosLogin(data, num)
	return login.Ended
}

// OwnLoginSignedIn reports whether account num is an enabled OAuth account
// whose own login holds a token, ended or not, whether or not it runs Mythos.
func (s *Store) OwnLoginSignedIn(data *SequenceData, num string) (string, bool) {
	rec, ok := recordFor(data, num)
	if !ok || DisabledFrom(data, num) || kindFrom(data, num) != "oauth" {
		return "", false
	}
	dir := MythosLoginDir(s.BackupDir(), strField(rec, "email"), strField(rec, "organizationUuid"))
	raw, err := os.ReadFile(filepath.Join(dir, ccfile.CredentialsFileName))
	if err != nil || oauth.ExtractAccessToken(string(raw)) == "" {
		return "", false
	}
	return dir, true
}

// OffersNeitherModel: account num's model list is known and offers neither
// Fable nor Mythos.
func (s *Store) OffersNeitherModel(data *SequenceData, num string) bool {
	r, ok := s.CVPResult(data, num)
	return ok && r.Known() && !r.OffersFable() && !r.OffersMythos()
}

// IsStartAccount is a start account by the mark (IsStartAccountFrom) whose
// model list does not offer neither Fable nor Mythos.
func (s *Store) IsStartAccount(data *SequenceData, num string) bool {
	return IsStartAccountFrom(data, num) && !s.OffersNeitherModel(data, num)
}

// CanTakeStart reports whether account num can take a start: a start account
// (IsStartAccount) whose own login is signed in (OwnLoginSignedIn) and has not
// ended.
func (s *Store) CanTakeStart(data *SequenceData, num string) bool {
	if !s.IsStartAccount(data, num) {
		return false
	}
	_, ok := s.OwnLoginSignedIn(data, num)
	return ok && !s.OwnLoginEnded(data, num)
}

// AnyCanTakeStart reports whether any account of the roster can take a start.
func (s *Store) AnyCanTakeStart(data *SequenceData) bool {
	if data == nil {
		return false
	}
	for _, n := range data.Sequence {
		if s.CanTakeStart(data, strconv.Itoa(n)) {
			return true
		}
	}
	return false
}

// SelectedMythosAccount resolves the identity without guessing through an
// unreadable credential. Empty means it is no longer a ready, eligible login.
func (s *Store) SelectedMythosAccount(data *SequenceData, digest string) (string, error) {
	if data == nil || data.Accounts == nil || data.Sequence == nil {
		return "", fmt.Errorf("the account roster is unavailable or incomplete")
	}
	if digest == "" {
		return "", nil
	}
	var unreadable error
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		rec, ok := recordFor(data, num)
		email, validEmail := rec["email"].(string)
		org, validOrg := rec["organizationUuid"].(string)
		if !ok || !validEmail || email == "" {
			unreadable = fmt.Errorf("cannot verify the identity of Account-%s", num)
			continue
		}
		if AccountIdentityDigest(email, org) != digest {
			if !validOrg {
				unreadable = fmt.Errorf("cannot verify the organization of Account-%s", num)
			}
			continue
		}
		// An absent mark or disabled flag is the normal false representation.
		// A value of another type cannot authorize deleting a saved selection.
		for _, field := range []string{"mythos", "disabled"} {
			if value, present := rec[field]; present {
				if _, ok := value.(bool); !ok {
					return "", fmt.Errorf("cannot verify %s for Account-%s", field, num)
				}
			}
		}
		if DisabledFrom(data, num) {
			return "", nil
		}
		// Only a known catalog says an OAuth account does not serve Mythos;
		// an absent or unknown answer cannot.
		if answer := s.MythosEntitlement(data, num); !answer.Allowed {
			if !answer.Known && kindFrom(data, num) == "oauth" {
				return "", fmt.Errorf("cannot verify Mythos for Account-%s: its model catalog is not known", num)
			}
			return "", nil
		}
		login, err := s.MythosLogin(data, num)
		if err != nil {
			return "", err
		}
		if login.Ready {
			return num, nil
		}
	}
	return "", unreadable
}

// ClearInvalidMythosSelection runs under the root lock with a verified roster.
func (s *Store) ClearInvalidMythosSelection(data *SequenceData) error {
	digest, err := SelectedMythosDigest(s.BackupDir())
	if err != nil || digest == "" {
		return err
	}
	num, err := s.SelectedMythosAccount(data, digest)
	if err != nil || num != "" {
		return err
	}
	return os.Remove(filepath.Join(s.BackupDir(), "mythos", "selected"))
}

func SelectedMythosDigest(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "mythos", "selected"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	digest := strings.TrimSpace(string(raw))
	if bytes, err := hex.DecodeString(digest); err != nil || len(bytes) != sha256.Size {
		return "", fmt.Errorf("the saved Mythos login identity is unreadable")
	}
	return digest, nil
}

// SeedMythosSelection records a box's first linked Mythos login under the
// caller's root lock, unless its sign-in has ended by now: every new session
// would follow it.
func SeedMythosSelection(root, target string, now time.Time) error {
	current, err := SelectedMythosDigest(root)
	if err != nil || current != "" {
		return err
	}
	raw, _ := os.ReadFile(filepath.Join(target, ".credentials.json"))
	if oauth.SignInEnded(oauth.SignInEnds(string(raw)), now) {
		return nil
	}
	return SelectMythosLogin(root, target)
}

func SelectMythosLogin(root, target string) error {
	digest := filepath.Base(target)
	if bytes, err := hex.DecodeString(digest); err != nil || len(bytes) != sha256.Size || filepath.Dir(target) != MythosLoginRoot(root) {
		return fmt.Errorf("invalid Mythos login directory")
	}
	return atomicfile.Write(filepath.Join(root, "mythos", "selected"), []byte(digest+"\n"), atomicfile.Opts{})
}
