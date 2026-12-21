//go:build linux

// Package cvp keeps each account's model catalog answer: the models it is
// offered and its Cyber Verification Program grant, the program badge
// Claude Code shows on its start screen. Answers are kept per
// account identity.
package cvp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/trayview"
)

// A check's status.
const (
	Granted = trayview.Granted // the catalog carries a program badge
	None    = "none"           // the catalog came back without one
	Unknown = "unknown"        // no catalog: see Reason
)

// Result is one account's answer. FailedAt and Failure note a later check
// that got no answer while this one is kept (Record).
type Result struct {
	Status    string     `json:"status"`
	Tier      string     `json:"tier,omitempty"`
	Models    []string   `json:"models,omitempty"`
	CheckedAt time.Time  `json:"checkedAt"`
	Reason    string     `json:"reason,omitempty"`
	FailedAt  *time.Time `json:"failedAt,omitempty"`
	Failure   string     `json:"failure,omitempty"`
}

// UnknownResult is an unanswered check at now, and why.
func UnknownResult(now time.Time, reason string) Result {
	return Result{Status: Unknown, CheckedAt: now.UTC(), Reason: reason}
}

// Known reports whether the result is a catalog's answer.
func (r Result) Known() bool { return r.Status == Granted || r.Status == None }

// families are the model families a catalog's ids name.
var families = []string{"fable", "haiku", "mythos", "opus", "sonnet"}

// Family is the family of a catalog model id, claude-<family>-…, "" for
// another id. It is the one matcher of what an account runs and what the
// list shows it is offered.
func Family(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, f := range families {
		if prefix := "claude-" + f + "-"; strings.HasPrefix(id, prefix) && len(id) > len(prefix) {
			return f
		}
	}
	return ""
}

// Families are the families of the catalog's models, sorted, each once.
func (r Result) Families() []string {
	out := []string{}
	for _, id := range r.Models {
		if f := Family(id); f != "" && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out
}

// OffersMythos and OffersFable report whether the catalog lists a model of
// the family.
func (r Result) OffersMythos() bool { return slices.Contains(r.Families(), "mythos") }
func (r Result) OffersFable() bool  { return slices.Contains(r.Families(), "fable") }

// SameAnswer reports whether a and b say the same: status, tier, models,
// reason and the failure noted beside a kept answer.
func SameAnswer(a, b Result) bool {
	return a.Status == b.Status && a.Tier == b.Tier && slices.Equal(a.Models, b.Models) && a.Reason == b.Reason && a.Failure == b.Failure
}

// FromCatalog is the answer of a catalog request (err its failure) for an
// account of organization accountOrg ("" when the roster names none). A
// catalog without models is no answer; only a "CVP:" badge is a grant.
func FromCatalog(cat *oauth.ModelCatalog, err error, accountOrg string, now time.Time) Result {
	switch {
	case errors.Is(err, oauth.ErrNoModels) || err == nil && cat != nil && len(cat.Models) == 0:
		return UnknownResult(now, "model catalog: no models")
	case err != nil:
		return UnknownResult(now, "model catalog: "+err.Error())
	case cat == nil:
		return UnknownResult(now, "model catalog: no answer")
	case accountOrg != "" && cat.OrgUUID != "" && cat.OrgUUID != accountOrg:
		return UnknownResult(now, "token belongs to another organization")
	}
	r := Result{Status: None, Models: slices.Clone(cat.Models), CheckedAt: now.UTC()}
	if oauth.IsCVPBadge(cat.ProgramBadge) {
		r.Status, r.Tier = Granted, strings.TrimSpace(strings.TrimPrefix(cat.ProgramBadge, "CVP:"))
	}
	return r
}

// When a check is due.
const (
	MaxAge       = 24 * time.Hour
	UnknownRetry = time.Hour
)

// Due reports whether an account whose last result is r (ok false: none)
// is checked again at now: a known answer after a day, an unknown one or a
// failed check after an hour. A time more than an hour ahead is due, so a
// clock that went back cannot hold a result forever.
func Due(r Result, ok bool, now time.Time) bool {
	ahead := func(t time.Time) bool { return t.After(now.Add(UnknownRetry)) }
	switch {
	case !ok || ahead(r.CheckedAt):
		return true
	case r.FailedAt != nil:
		return ahead(*r.FailedAt) || now.Sub(*r.FailedAt) >= UnknownRetry
	case !r.Known():
		return now.Sub(r.CheckedAt) >= UnknownRetry
	}
	return now.Sub(r.CheckedAt) >= MaxAge
}

// SchemaVersion is cvp.json's.
const SchemaVersion = 1

type cacheFile struct {
	SchemaVersion int               `json:"schemaVersion"`
	Accounts      map[string]Result `json:"accounts"`
}

// Path is the results file under the store root.
func Path(root string) string { return filepath.Join(root, "cache", "cvp.json") }

var memo struct {
	sync.Mutex
	path    string
	mod     time.Time
	size    int64
	results map[string]Result
}

// read is the file's results, nil when it is absent, unreadable or of
// another schema. It parses again when the file changed, and always while
// its time is too recent to tell two writes apart.
func read(path string) map[string]Result {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	memo.Lock()
	defer memo.Unlock()
	settled := time.Since(info.ModTime()) > 2*time.Second
	if settled && memo.path == path && memo.mod.Equal(info.ModTime()) && memo.size == info.Size() {
		return memo.results
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var f cacheFile
	if json.Unmarshal(raw, &f) != nil || f.SchemaVersion != SchemaVersion {
		f.Accounts = nil
	}
	memo.path, memo.mod, memo.size, memo.results = path, info.ModTime(), info.Size(), f.Accounts
	return f.Accounts
}

// Lookup is the result kept for the account identity key.
func Lookup(root, key string) (Result, bool) {
	r, ok := read(Path(root))[key]
	return r, ok
}

// Record keeps r as key's result under the file's lock and returns what it
// kept. A known answer is replaced only by another known answer: an unknown
// r leaves it, with the failure noted, so what it decides holds while the
// check is retried. A file of a newer schema is left as it is.
func Record(root, key string, r Result) (Result, error) {
	if key == "" {
		return r, errors.New("no account identity")
	}
	kept := r
	err := update(root, func(accounts map[string]Result) bool {
		if old, ok := accounts[key]; ok && !r.Known() && old.Known() {
			at := r.CheckedAt
			old.FailedAt, old.Failure = &at, r.Reason
			kept = old
		}
		accounts[key] = kept
		return true
	})
	return kept, err
}

// Forget drops key's result, for an account removed from the roster.
func Forget(root, key string) error {
	if _, err := os.Stat(Path(root)); err != nil {
		return nil
	}
	return update(root, func(accounts map[string]Result) bool {
		_, had := accounts[key]
		delete(accounts, key)
		return had
	})
}

// update rewrites the results under the file's lock when change reports a
// change. A corrupt file starts afresh; a newer schema's is an error and
// stays.
func update(root string, change func(map[string]Result) bool) error {
	lock := filelock.New(filepath.Join(root, "cache", "cvp.lock"), 0)
	return lock.With(func() error {
		f := cacheFile{SchemaVersion: SchemaVersion, Accounts: map[string]Result{}}
		if raw, err := os.ReadFile(Path(root)); err == nil {
			var old cacheFile
			if json.Unmarshal(raw, &old) == nil {
				if old.SchemaVersion > SchemaVersion {
					return fmt.Errorf("%s has schema version %d, newer than this tycswap's %d; left as it is", Path(root), old.SchemaVersion, SchemaVersion)
				}
				if old.SchemaVersion == SchemaVersion && old.Accounts != nil {
					f.Accounts = old.Accounts
				}
			}
		}
		if !change(f.Accounts) {
			return nil
		}
		return atomicfile.WriteJSON(Path(root), f, atomicfile.Opts{})
	})
}

// CheckLock takes the lock one check at a time holds across the box's
// processes, waiting up to wait; ok is false when another check holds it.
func CheckLock(root string, wait time.Duration) (release func(), ok bool) {
	lock := filelock.New(filepath.Join(root, "cache", "cvp-check.lock"), wait)
	if got, err := lock.Acquire(wait); err != nil || !got {
		return func() {}, false
	}
	return func() { _ = lock.Release() }, true
}
