//go:build linux

package cvp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
)

const accountOrg = "00000000-0000-4000-8000-000000000001"

var now = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func TestFromCatalog(t *testing.T) {
	granted := &oauth.ModelCatalog{Models: []string{"claude-opus-5-5", "claude-mythos-5-2", "claude-fable-5-2"},
		ProgramBadge: "CVP: Defense Access", OrgUUID: accountOrg}
	none := &oauth.ModelCatalog{Models: []string{"claude-opus-5-5", "claude-fable-5-2"}, OrgUUID: accountOrg}
	policy := &oauth.ModelCatalog{Models: []string{"claude-opus-5-5", "claude-sonnet-5-5"}, ProgramBadge: "CVP: Defense Access", OrgUUID: accountOrg}
	otherBadge := &oauth.ModelCatalog{Models: []string{"Claude-Mythos-5-2", "claude-fable-5-2"}, ProgramBadge: "New", OrgUUID: accountOrg}
	noModels := fmt.Errorf("model catalog: %w", oauth.ErrNoModels)
	for _, tc := range []struct {
		name          string
		cat           *oauth.ModelCatalog
		err           error
		org           string
		want          Result
		mythos, fable bool
	}{
		{"a grant", granted, nil, accountOrg, Result{Status: Granted, Tier: "Defense Access", Models: granted.Models, CheckedAt: now}, true, true},
		{"no grant", none, nil, accountOrg, Result{Status: None, Models: none.Models, CheckedAt: now}, false, true},
		{"a policy organization with a grant", policy, nil, accountOrg, Result{Status: Granted, Tier: "Defense Access", Models: policy.Models, CheckedAt: now}, false, false},
		{"a roster without the organization", none, nil, "", Result{Status: None, Models: none.Models, CheckedAt: now}, false, true},
		{"another organization", granted, nil, "00000000-0000-4000-8000-00000000000f", UnknownResult(now, "token belongs to another organization"), false, false},
		{"a failed request", nil, &oauth.HTTPError{Code: 401}, accountOrg, UnknownResult(now, "model catalog: HTTP 401"), false, false},
		{"no answer", nil, nil, accountOrg, UnknownResult(now, "model catalog: no answer"), false, false},
		{"another badge than CVP", otherBadge, nil, accountOrg, Result{Status: None, Models: otherBadge.Models, CheckedAt: now}, true, true},
		{"an empty model list", &oauth.ModelCatalog{Models: []string{}, ProgramBadge: "CVP: Defense Access"}, nil, accountOrg, UnknownResult(now, "model catalog: no models"), false, false},
		{"a body without models", nil, noModels, accountOrg, UnknownResult(now, "model catalog: no models"), false, false},
	} {
		got := FromCatalog(tc.cat, tc.err, tc.org, now)
		if !reflect.DeepEqual(got, tc.want) || got.OffersMythos() != tc.mythos || got.OffersFable() != tc.fable {
			t.Errorf("%s: %+v (mythos %v, fable %v)", tc.name, got, got.OffersMythos(), got.OffersFable())
		}
	}
}

func TestDue(t *testing.T) {
	at := func(status string, age time.Duration) Result { return Result{Status: status, CheckedAt: now.Add(-age)} }
	failed := func(age time.Duration) Result {
		r, when := at(Granted, 25*time.Hour), now.Add(-age)
		r.FailedAt = &when
		return r
	}
	for _, tc := range []struct {
		name string
		r    Result
		ok   bool
		due  bool
	}{
		{"no result", Result{}, false, true},
		{"granted, 23h", at(Granted, 23*time.Hour), true, false},
		{"granted, 24h", at(Granted, 24*time.Hour), true, true},
		{"none, 2h", at(None, 2*time.Hour), true, false},
		{"none, 25h", at(None, 25*time.Hour), true, true},
		{"unknown, 59m", at(Unknown, 59*time.Minute), true, false},
		{"unknown, 1h", at(Unknown, time.Hour), true, true},
		{"a known answer kept, failed 30m ago", failed(30 * time.Minute), true, false},
		{"a known answer kept, failed 1h ago", failed(time.Hour), true, true},
		{"dated two hours ahead", at(Granted, -2*time.Hour), true, true},
		{"dated ten minutes ahead", at(Granted, -10*time.Minute), true, false},
	} {
		if got := Due(tc.r, tc.ok, now); got != tc.due {
			t.Errorf("%s: due %v, want %v", tc.name, got, tc.due)
		}
	}
}

// Answers are kept per identity. A known answer is replaced only by another
// known answer: a failed check notes its failure beside it at any age, and a
// new answer drops the note.
func TestRecordKeepsAKnownAnswerThroughFailures(t *testing.T) {
	root := t.TempDir()
	if _, ok := Lookup(root, "a"); ok {
		t.Fatal("a result without a file")
	}
	a := Result{Status: Granted, Tier: "Defense Access", Models: []string{"claude-mythos-5-2"}, CheckedAt: now}
	b := UnknownResult(now, "no credentials")
	for key, r := range map[string]Result{"a": a, "b": b} {
		if kept, err := Record(root, key, r); err != nil || !reflect.DeepEqual(kept, r) {
			t.Fatalf("%s: kept %+v, %v", key, kept, err)
		}
	}
	if got, ok := Lookup(root, "b"); !ok || !reflect.DeepEqual(got, b) {
		t.Errorf("b = %+v, %v", got, ok)
	}
	for _, age := range []time.Duration{25 * time.Hour, 49 * time.Hour, 400 * 24 * time.Hour} {
		later := now.Add(age)
		kept, err := Record(root, "a", UnknownResult(later, "model catalog: HTTP 503"))
		if err != nil || kept.Status != Granted || !kept.CheckedAt.Equal(now) || !kept.OffersMythos() || kept.FailedAt == nil || !kept.FailedAt.Equal(later) || kept.Failure != "model catalog: HTTP 503" {
			t.Fatalf("a failure %v later: %+v, %v", age, kept, err)
		}
		if got, _ := Lookup(root, "a"); !reflect.DeepEqual(got, kept) {
			t.Errorf("kept %+v, file %+v", kept, got)
		}
	}
	other := UnknownResult(now.Add(time.Hour), "model catalog: HTTP 401")
	if kept, _ := Record(root, "b", other); !reflect.DeepEqual(kept, other) {
		t.Errorf("an unknown answer over an unknown one: %+v", kept)
	}
	fresh := Result{Status: None, Models: []string{"claude-opus-5-5"}, CheckedAt: now.Add(500 * 24 * time.Hour)}
	if kept, _ := Record(root, "a", fresh); !reflect.DeepEqual(kept, fresh) {
		t.Errorf("a new answer: %+v", kept)
	}
	raw, err := os.ReadFile(Path(root))
	if err != nil || !strings.Contains(string(raw), `"schemaVersion": 1`) {
		t.Errorf("cvp.json: %s %v", raw, err)
	}
	if _, err := Record(root, "", fresh); err == nil {
		t.Error("kept a result without an identity")
	}
}

// A file of a newer schema is left as it is and the write is an error; a
// corrupt one is replaced. Forget drops one key and writes nothing without it.
func TestRecordLeavesANewerSchema(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(root)), 0o700); err != nil {
		t.Fatal(err)
	}
	newer := `{"schemaVersion": 2, "accounts": {"a": {"status": "granted"}}}`
	if err := os.WriteFile(Path(root), []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Result{Status: None, Models: []string{"claude-opus-5-5"}, CheckedAt: now}
	if _, err := Record(root, "a", r); err == nil || !strings.Contains(err.Error(), "schema version 2") {
		t.Fatalf("a newer schema: %v", err)
	}
	if raw, _ := os.ReadFile(Path(root)); string(raw) != newer {
		t.Fatalf("the newer file was rewritten: %s", raw)
	}
	if err := os.WriteFile(Path(root), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if kept, err := Record(root, "a", r); err != nil || !reflect.DeepEqual(kept, r) {
		t.Fatalf("a corrupt file: %+v, %v", kept, err)
	}
	if _, err := Record(root, "b", r); err != nil {
		t.Fatal(err)
	}
	if err := Forget(root, "a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := Lookup(root, "a"); ok {
		t.Error("Forget left the key")
	}
	if _, ok := Lookup(root, "b"); !ok {
		t.Error("Forget dropped another key")
	}
	before, _ := os.Stat(Path(root))
	if err := Forget(root, "a"); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(Path(root)); !after.ModTime().Equal(before.ModTime()) {
		t.Error("Forget of an absent key wrote the file")
	}
	if err := Forget(t.TempDir(), "a"); err != nil {
		t.Errorf("Forget without a file: %v", err)
	}
}

// A read of a file that settled is the memo; a changed file is parsed again,
// and so is one too recent to tell two writes apart.
func TestLookupParsesAgainOnlyAfterAChange(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(root)), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(status string, mod time.Time) {
		t.Helper()
		body := `{"schemaVersion": 1, "accounts": {"a": {"status": "` + status + `", "checkedAt": "2026-11-30T12:00:00Z"}}}`
		if err := os.WriteFile(Path(root), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(Path(root), mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	status := func() string {
		r, _ := Lookup(root, "a")
		return r.Status
	}
	settled := time.Now().Add(-time.Minute)
	write("none", settled)
	if got := status(); got != "none" {
		t.Fatalf("first read %q", got)
	}
	write("nnnn", settled)
	if got := status(); got != "none" {
		t.Fatalf("a settled file of the same time and size was parsed again: %q", got)
	}
	write("nnnn", settled.Add(time.Second))
	if got := status(); got != "nnnn" {
		t.Fatalf("a changed time was not parsed again: %q", got)
	}
	recent := time.Now()
	write("none", recent)
	write("xxxx", recent)
	if got := status(); got != "xxxx" {
		t.Fatalf("a recent file was not parsed again: %q", got)
	}
}

// Writers in parallel lose no key.
func TestRecordUnderConcurrentWritersLosesNoKey(t *testing.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Record(root, fmt.Sprint("k", i), Result{Status: None, Models: []string{"claude-opus-5-5"}, CheckedAt: now}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for i := range 16 {
		if _, ok := Lookup(root, fmt.Sprint("k", i)); !ok {
			t.Errorf("key k%d lost", i)
		}
	}
}

func TestFamilies(t *testing.T) {
	r := Result{Models: []string{"claude-opus-5-5", "CLAUDE-MYTHOS-5-2", "claude-mythos-", "us.anthropic.claude-fable-5-2-v1:0", "claude-sonnet-5-5", "claude-opus-4-1", "gpt-5"}}
	if got := r.Families(); !reflect.DeepEqual(got, []string{"mythos", "opus", "sonnet"}) || !r.OffersMythos() || r.OffersFable() {
		t.Fatalf("families %v, mythos %v, fable %v", got, r.OffersMythos(), r.OffersFable())
	}
	if got := (Result{}).Families(); got == nil || len(got) != 0 {
		t.Fatalf("no models: %#v", got)
	}
}

func TestCheckLockIsExclusive(t *testing.T) {
	root := t.TempDir()
	held, done, released := make(chan bool), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(released)
		release, ok := CheckLock(root, time.Second)
		held <- ok
		<-done
		release()
	}()
	if !<-held {
		t.Fatal("first lock")
	}
	if _, ok := CheckLock(root, time.Millisecond); ok {
		t.Error("a second holder got the lock")
	}
	close(done)
	<-released
	release, ok := CheckLock(root, time.Second)
	if !ok {
		t.Fatal(errors.New("lock not free after release"))
	}
	release()
}
