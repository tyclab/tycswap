//go:build linux

package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/sessprofile"
)

func (s *Store) accountFrom(data *SequenceData, number string) (groups.Account, error) {
	rec, ok := recordFor(data, number)
	if !ok {
		return groups.Account{}, cerr.AccountNotFound("Account-%s does not exist", number)
	}
	return groups.Account{Number: number, Email: strField(rec, "email"), OrgUUID: strField(rec, "organizationUuid"), UUID: strField(rec, "uuid")}, nil
}

func (s *Store) CredentialOwner(number string) (groups.Owner, error) {
	if slot := s.dashboardSlot(number); slot != nil {
		owner, err := slot.owner()
		owner.PIDs = slices.Clone(owner.PIDs)
		return owner, err
	}
	return s.credentialOwner(number)
}

func (s *Store) credentialOwner(number string) (groups.Owner, error) {
	owners, err := s.credentialOwners(number)
	if err != nil {
		return groups.Owner{}, err
	}
	if len(owners) > 1 {
		return groups.Owner{}, fmt.Errorf("Account-%s has conflicting credential owners; hold switching until its profiles are reconciled", number)
	}
	if len(owners) == 1 {
		return owners[0], nil
	}
	return groups.Owner{}, nil
}

func (s *Store) credentialOwners(number string) ([]groups.Owner, error) {
	data, err := s.classifiedRoster()
	if err != nil {
		return nil, err
	}
	account, err := s.accountFrom(data, number)
	if err != nil {
		registry, registryErr := groups.LoadRegistry(s.backupDir)
		if registryErr != nil {
			return nil, registryErr
		}
		if owner, claimed := registry.Claims[number]; claimed {
			owner.Uncertain = true
			return []groups.Owner{owner}, nil
		}
		return nil, nil
	}
	registry, err := groups.LoadRegistry(s.backupDir)
	if err != nil {
		return nil, err
	}
	backup, _ := s.ReadAccountCredentials(number, account.Email)
	owners := map[string]groups.Owner{}
	add := func(owner groups.Owner) {
		if old, ok := owners[owner.Scope]; ok {
			owner.Uncertain = owner.Uncertain || old.Uncertain
		}
		owners[owner.Scope] = owner
	}
	for slot, owner := range registry.Claims {
		if slot == number || owner.Account.SameIdentity(account) {
			if !owner.Account.SameIdentity(account) {
				return nil, fmt.Errorf("credential claim disagrees with Account-%s's roster identity", number)
			}
			if strings.HasPrefix(owner.Scope, "legacy:") {
				pids, err := s.livePIDs(owner.ProfileDir)
				if err != nil {
					return nil, err
				}
				owner.PIDs = pids
				email, org, ok := s.profileDirIdentity(owner.ProfileDir)
				_, credsOK, err := s.ReadProfileCredentials(owner.ProfileDir)
				if err != nil {
					return nil, err
				}
				owner.Uncertain = owner.Uncertain || !ok || !credsOK || email != owner.Account.Email || org != owner.Account.OrgUUID
			}
			add(owner)
		}
	}
	for _, id := range groups.All() {
		journal, err := groups.LoadJournal(s.backupDir, id)
		if err != nil {
			return nil, err
		}
		if journal != nil {
			for _, candidate := range []*groups.Account{&journal.Target, journal.Previous} {
				if candidate != nil && (candidate.Number == number || candidate.SameIdentity(account)) {
					add(groups.Owner{Scope: string(id), ProfileDir: groups.ProfileDir(s.backupDir, id), Account: *candidate, Uncertain: true})
				}
			}
		}
		active, err := groups.LoadActive(s.backupDir, id)
		if err != nil {
			return nil, err
		}
		dir := groups.ProfileDir(s.backupDir, id)
		profileCreds, _, err := s.ReadProfileCredentials(dir)
		if err != nil {
			return nil, err
		}
		email, org, ok := s.profileDirIdentity(dir)
		if active != nil && (active.Number == number || active.SameIdentity(account)) {
			owner := groups.Owner{Scope: string(id), ProfileDir: dir, Account: *active, Uncertain: !ok || profileCreds == "" || email != active.Email || org != active.OrgUUID}
			if _, present := registry.Claims[active.Number]; !present {
				owner.Uncertain = true
			}
			add(owner)
		}
		if ok && (email == account.Email && org == account.OrgUUID || fingerprintsEqual(profileCreds, backup)) {
			add(groups.Owner{Scope: string(id), ProfileDir: dir, Account: account, Uncertain: active == nil || !active.SameIdentity(account)})
		}
		if !ok && profileCreds != "" && fingerprintsEqual(profileCreds, backup) {
			add(groups.Owner{Scope: string(id), ProfileDir: dir, Account: account, Uncertain: true})
		}
	}
	defaultDir := s.DefaultProfileDir()
	defaultConfig := s.DefaultConfigPath()
	email, org, ok := s.configIdentity(defaultConfig)
	pids, err := s.livePIDs(defaultDir)
	if err != nil {
		return nil, err
	}
	if !ok && len(pids) > 0 {
		return nil, fmt.Errorf("default Claude sessions are running with an unreadable account identity")
	}
	defaultCreds, defaultErr := s.ReadDefaultCredentials()
	if defaultErr != nil && len(pids) > 0 {
		return nil, defaultErr
	}
	certain := ok && email == account.Email && org == account.OrgUUID
	claimed := certain || fingerprintsEqual(defaultCreds, backup)
	// The default login holds the slot its credential's lineage names, not the
	// one its config names.
	if ok {
		if live := s.liveSlotFor(data, email, org, true, func() string { return defaultCreds }); live.ByLineage {
			certain = live.Slot == number
			claimed = certain
		}
	}
	if claimed {
		add(groups.Owner{Scope: "default", ProfileDir: defaultDir, Account: account, PIDs: pids, Uncertain: !certain})
	}
	for _, slot := range sortedSlotKeys(data) {
		legacy, err := s.accountFrom(data, slot)
		if err != nil {
			return nil, err
		}
		dir := s.SessionDir(slot, legacy.Email)
		pids, err := s.livePIDs(dir)
		if err != nil {
			return nil, err
		}
		email, org, ok := s.profileDirIdentity(dir)
		profileCreds, readable, err := s.ReadProfileCredentials(dir)
		if err != nil {
			return nil, err
		}
		if len(pids) == 0 && (!ok || !readable || profileCreds == "" || ccfile.SeatWideOnly(profileCreds) || sessprofile.IsStale(dir)) {
			continue
		}
		if !ok && slot != number && !fingerprintsEqual(profileCreds, backup) {
			return nil, fmt.Errorf("live legacy Claude profile has an unreadable account identity: %s", dir)
		}
		if slot == number || ok && email == account.Email && org == account.OrgUUID || fingerprintsEqual(profileCreds, backup) {
			add(groups.Owner{Scope: "legacy:" + slot, ProfileDir: dir, Account: account, PIDs: pids, Uncertain: !ok || email != legacy.Email || org != legacy.OrgUUID})
		}
	}
	keys := make([]string, 0, len(owners))
	for scope := range owners {
		keys = append(keys, scope)
	}
	sort.Strings(keys)
	out := make([]groups.Owner, 0, len(keys))
	for _, scope := range keys {
		out = append(out, owners[scope])
	}
	return out, nil
}

// ObservePIDScan is a test seam, nil in production: it is told every profile
// directory whose live Claude PIDs ownership scans.
var ObservePIDScan func(dir string)

func profilePIDs(dir string) ([]int, error) {
	return registryPIDs(dir, map[string]string{"sessions": ".json", "ide": ".lock"})
}

func registryPIDs(dir string, registries map[string]string) ([]int, error) {
	if ObservePIDScan != nil {
		ObservePIDScan(dir)
	}
	seen := map[int]bool{}
	for registry, suffix := range registries {
		registryDir := filepath.Join(dir, registry)
		entries, err := os.ReadDir(registryDir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot verify credential ownership in %s: %w", registryDir, err)
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), suffix) {
				continue
			}
			path := filepath.Join(registryDir, entry.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("cannot verify Claude process state at %s: %w", path, err)
			}
			var record struct {
				PID       *int64 `json:"pid"`
				ProcStart any    `json:"procStart"`
				PIDDomain any    `json:"pidDomain"`
			}
			if err := json.Unmarshal(data, &record); err != nil {
				return nil, fmt.Errorf("Claude process state at %s is unreadable; credential ownership is unknown", path)
			}
			if record.PID == nil || *record.PID < 0 {
				return nil, fmt.Errorf("Claude process state at %s has no valid PID; credential ownership is unknown", path)
			}
			pid := *record.PID
			domain, _ := record.PIDDomain.(string)
			if procdetect.RecordAlive(int(pid), record.ProcStart, domain) {
				seen[int(pid)] = true
			}
		}
	}
	pids := make([]int, 0, len(seen))
	for pid := range seen {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	return pids, nil
}

func LiveProfilePIDs(dir string) ([]int, error) { return profilePIDs(dir) }

func LiveIDEProfilePIDs(dir string) ([]int, error) {
	return registryPIDs(dir, map[string]string{"ide": ".lock"})
}

// EnsureAccountAvailable refuses an account another profile holds. It guards
// a switch or a withdrawal, so it reads afresh on any store.
func (s *Store) EnsureAccountAvailable(number string) error {
	return s.Fresh().ensureAccountAvailable(number)
}

func (s *Store) ensureAccountAvailable(number string) error {
	owner, err := s.CredentialOwner(number)
	if err != nil {
		return err
	}
	scope := string(s.group)
	if scope == "" {
		scope = "default"
	}
	if owner.Scope != "" && (owner.Scope != scope || owner.Uncertain) {
		if strings.HasPrefix(owner.Scope, "legacy:") && len(owner.PIDs) > 0 {
			return legacyBusy(number, owner.PIDs)
		}
		return cerr.Session("Account-%s is owned by %s%s; choose another account or reconcile that profile before switching", number, owner.Scope, uncertainSuffix(owner.Uncertain))
	}
	return nil
}

func uncertainSuffix(uncertain bool) string {
	if uncertain {
		return " (ownership uncertain)"
	}
	return ""
}

func (s *Store) ReadOwnedCredentials(number, email string) (string, error) {
	var value string
	err := s.Lock.With(func() error {
		var err error
		value, err = s.ReadOwnedCredentialsLocked(number, email)
		return err
	})
	return value, err
}

func (s *Store) ReadOwnedCredentialsLocked(number, email string) (string, error) {
	// Resolve the owner under the lock even if a dashboard row already did.
	owner, err := s.credentialOwner(number)
	if err != nil {
		return "", err
	}
	if owner.Uncertain {
		return "", fmt.Errorf("Account-%s credential ownership is uncertain", number)
	}
	if owner.Scope == "" {
		return s.ReadAccountCredentials(number, email)
	}
	if owner.Scope == "default" {
		value, err := s.ReadDefaultCredentials()
		if err != nil {
			return "", err
		}
		data, err := s.classifiedRoster()
		if err != nil {
			return "", err
		}
		if s.defaultLiveSlot(data, value).Slot != number {
			return "", fmt.Errorf("default account identity changed while reading its credential")
		}
		return value, nil
	}
	value, ok, err := s.ReadProfileCredentials(owner.ProfileDir)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("Account-%s's owning profile credential is unreadable", number)
	}
	profileEmail, profileOrg, identityOK := s.profileDirIdentity(owner.ProfileDir)
	if !identityOK || profileEmail != owner.Account.Email || profileOrg != owner.Account.OrgUUID {
		return "", fmt.Errorf("owning profile identity changed while reading Account-%s", number)
	}
	return value, nil
}

// FableCapable reports whether the account can continue Fable sessions:
// FableEntitlement's answer, a known model catalog, else its plan, a force
// over both. An API key or an unknown entitlement
// is no capability. The plan is the
// account's as its default login knows it, on every scope: a Fable scope
// answers as the store it was made from.
func (s *Store) FableCapable(number string) bool {
	data, err := s.ReadSequence()
	if err != nil || data == nil {
		return false
	}
	return s.FableEntitlement(data, number).Capable
}
