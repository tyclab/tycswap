// Package cvp keeps each account's model catalog answer: the models it is
// offered and its Cyber Verification Program grant, the program badge
// Claude Code shows on its start screen (DESIGN A136). Answers are kept per
// account identity.
package cvp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
)

// A check's status.
const (
	Granted = "granted" // the catalog carries a program badge
	None    = "none"    // the catalog came back without one
	Unknown = "unknown" // no catalog: see Reason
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

func (r Result) offers(prefix string) bool {
	return slices.ContainsFunc(r.Models, func(id string) bool { return strings.HasPrefix(id, prefix) })
}

// OffersMythos and OffersFable report whether the catalog lists a model of
// the family.
func (r Result) OffersMythos() bool { return r.offers("claude-mythos-") }
func (r Result) OffersFable() bool  { return r.offers("claude-fable-") }

// FromCatalog is the answer of a catalog request (err its failure) for an
// account of organization accountOrg ("" when the roster names none).
func FromCatalog(cat *oauth.ModelCatalog, err error, accountOrg string, now time.Time) Result {
	switch {
	case err != nil:
		return UnknownResult(now, "model catalog: "+err.Error())
	case cat == nil:
		return UnknownResult(now, "model catalog: no answer")
	case accountOrg != "" && cat.OrgUUID != "" && cat.OrgUUID != accountOrg:
		return UnknownResult(now, "token belongs to another organization")
	}
	r := Result{Status: None, Models: slices.Clone(cat.Models), CheckedAt: now.UTC()}
	if cat.ProgramBadge != "" {
		r.Status, r.Tier = Granted, strings.TrimSpace(strings.TrimPrefix(cat.ProgramBadge, "CVP:"))
	}
	return r
}

// When a check is due, and how long a known answer outlives failed checks.
const (
	MaxAge       = 24 * time.Hour
	UnknownRetry = time.Hour
	KeepKnown    = 2 * MaxAge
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
// kept. An unknown r does not replace a known answer younger than
// KeepKnown: that one stays, with the failure noted, so what it decides
// holds while the check is retried.
func Record(root, key string, r Result) (Result, error) {
	if key == "" {
		return r, errors.New("no account identity")
	}
	kept := r
	lock := filelock.New(filepath.Join(root, "cache", "cvp.lock"), 0)
	err := lock.With(func() error {
		f := cacheFile{SchemaVersion: SchemaVersion, Accounts: map[string]Result{}}
		if raw, err := os.ReadFile(Path(root)); err == nil {
			var old cacheFile
			if json.Unmarshal(raw, &old) == nil && old.SchemaVersion == SchemaVersion && old.Accounts != nil {
				f.Accounts = old.Accounts
			}
		}
		if old, ok := f.Accounts[key]; ok && !r.Known() && old.Known() && r.CheckedAt.Sub(old.CheckedAt) < KeepKnown {
			at := r.CheckedAt
			old.FailedAt, old.Failure = &at, r.Reason
			kept = old
		}
		f.Accounts[key] = kept
		return atomicfile.WriteJSON(Path(root), f, atomicfile.Opts{})
	})
	return kept, err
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
