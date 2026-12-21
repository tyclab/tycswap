//go:build linux

package store

import (
	"path/filepath"
	"slices"
	"sync"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
)

// One read operation remembers identities by path, live PIDs by profile
// and plans by account. Only a dashboard build also keeps display answers.
type readMemo struct {
	mu         sync.Mutex
	identities map[string]identityRead
	pids       map[string]pidScan
	plans      map[string]planRead
	roster     func() *SequenceData
	dashboard  map[slotKey]*dashboardSlot
}

type slotKey struct{ scope, number string }

type dashboardSlot struct {
	switchable func() bool
	owner      func() (groups.Owner, error)
	block      func() string
}

type planRead struct {
	plan string
	ok   bool
}

type identityRead struct {
	email, org string
	ok         bool
}

type pidScan struct {
	pids []int
	err  error
}

func newReadMemo() *readMemo {
	return &readMemo{identities: map[string]identityRead{}, pids: map[string]pidScan{}, plans: map[string]planRead{}}
}

// OneRead is the store one read operation uses: while it is
// used, each identity file, profile's live PIDs and account plan are read
// once. Repeated calls share the same reads, including any from DashboardRead.
// Every guard of a write reads through Fresh.
func (s *Store) OneRead() *Store {
	if s.memo != nil {
		return s
	}
	return s.withMemo(newReadMemo())
}

// DashboardRead shares display answers across the rows, rankings and session
// previews of one state build. Scopes share the roster but can have different
// backups and owners. Keep neither credentials nor config contents.
func (s *Store) DashboardRead() *Store {
	m := newReadMemo()
	m.roster = sync.OnceValue(func() *SequenceData {
		data, _ := s.ReadSequence()
		return data
	})
	m.dashboard = make(map[slotKey]*dashboardSlot)
	return s.withMemo(m)
}

func (s *Store) dashboardSlot(number string) *dashboardSlot {
	m := s.memo
	if m == nil || m.dashboard == nil {
		return nil
	}
	key := slotKey{s.ScopeRoot(), number}
	// Only register the lookups under the lock. Ownership itself may need
	// another memoized lookup, e.g. a profile's identity.
	m.mu.Lock()
	defer m.mu.Unlock()
	slot := m.dashboard[key]
	if slot == nil {
		slot = &dashboardSlot{
			switchable: sync.OnceValue(func() bool { return s.accountIsSwitchable(m.roster(), number) }),
			owner:      sync.OnceValues(func() (groups.Owner, error) { return s.credentialOwner(number) }),
			block:      sync.OnceValue(func() string { return s.rotationOwnershipBlockReason(number) }),
		}
		m.dashboard[key] = slot
	}
	return slot
}

// Fresh is s reading every identity file and profile afresh, what a decision
// that guards a write reads through.
func (s *Store) Fresh() *Store {
	if s.memo == nil {
		return s
	}
	return s.withMemo(nil)
}

func (s *Store) withMemo(m *readMemo) *Store {
	clone := *s
	clone.memo = m
	if clone.group != "" {
		clone.Creds = &profileCredentials{Store: clone.sharedCreds, owner: &clone}
	}
	return &clone
}

// configIdentity is ccfile.ReadOAuthIdentityFrom, once per path in one read.
func (s *Store) configIdentity(path string) (email, org string, ok bool) {
	m := s.memo
	if m == nil {
		return ccfile.ReadOAuthIdentityFrom(path)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, done := m.identities[path]
	if !done {
		r.email, r.org, r.ok = ccfile.ReadOAuthIdentityFrom(path)
		m.identities[path] = r
	}
	return r.email, r.org, r.ok
}

// profileDirIdentity is ccfile.ReadProfileIdentity, once per profile in one read.
func (s *Store) profileDirIdentity(dir string) (email, org string, ok bool) {
	return s.configIdentity(filepath.Join(dir, ".claude.json"))
}

// livePIDs is profilePIDs, once per profile in one read.
func (s *Store) livePIDs(dir string) ([]int, error) {
	m := s.memo
	if m == nil {
		return profilePIDs(dir)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, done := m.pids[dir]
	if !done {
		r.pids, r.err = profilePIDs(dir)
		m.pids[dir] = r
	}
	return slices.Clone(r.pids), r.err
}

// loginPlan is the plan number's stored login names, once per account in one
// read; only the plan is kept, never the credential.
func (s *Store) loginPlan(number, email string) (string, bool) {
	read := func() planRead {
		creds, _ := s.defaultScope().ReadAccountCredentials(number, email)
		plan, ok := oauth.ExtractOAuthData(creds)["subscriptionType"].(string)
		return planRead{plan, ok}
	}
	m := s.memo
	if m == nil {
		r := read()
		return r.plan, r.ok
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, done := m.plans[number]
	if !done {
		r = read()
		m.plans[number] = r
	}
	return r.plan, r.ok
}
