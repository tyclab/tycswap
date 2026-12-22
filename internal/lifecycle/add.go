//go:build linux

// add.go — AddAccount: snapshot the live Claude login into a managed slot,
// with refresh-in-place, --slot displacement, same-identity slot migration, and
// alias carry-forward.
//
// Implements add_account: the refresh-in-place fast path,
// the new/slotted add with displace/migrate decisions collected before any
// destructive op, and the alias carry-forward rules (the alias travels with the identity).
//
// The roster is read exactly ONCE, INSIDE the store FileLock, through
// store.WithRosterLocked: an ABSENT sequence.json yields an empty roster (fresh
// install), while a file that exists but does not parse is refused — writing a
// one-account roster over corrupt-but-repairable records would orphan every
// other slot's backups. That one in-memory roster is then threaded through the
// displace, migrate and record-write branches, and is the object every
// WriteSequence below commits. Because the read is under the lock, it is also
// the bytes on disk: no other tycswap can commit between it and this call's
// writes, so the slot this record lands on is free in the file, not merely in a
// copy of it, and a record another tycswap added meanwhile cannot be renamed away
// by this commit.
//
// The login it stores comes from an AddSource: the live login (`tycswap add`) or
// a Claude config directory a fresh `claude auth login` was just run in (`tycswap
// add --login`). Only the source of the bytes differs, plus one rule: a
// login-directory add leaves activeAccountNumber alone, because the live login
// is still the account it was.
//
// The one human pause — "Overwrite slot N?" — is asked BEFORE the lock is taken
// (holding a lock across a question would fail every other tycswap on a 10s
// budget), and the occupancy it was answered against is re-validated inside the
// lock: unchanged proceeds, vanished de-escalates to no displacement, and a
// different occupant aborts with nothing changed.
package lifecycle

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/storenames"
)

func AddAccount(s *store.Store, slot *int, assumeYes bool, alias *string) error {
	_, err := AddAccountFrom(s, LiveLogin, slot, assumeYes, alias)
	return err
}

type AddLoginResult struct {
	Number      string `json:"number"`
	Email       string `json:"email"`
	Refreshed   bool   `json:"refreshed"`
	NoStartHint string `json:"-"`
}

// noStartHint is the line for an OAuth account just added to data: while any
// account carries the no-start mark it names the new account and the command
// that marks it; else it is empty.
func noStartHint(data *store.SequenceData, num string) string {
	if len(store.NoStartNumbers(data)) == 0 {
		return ""
	}
	name := brand.Sanitized().Name
	return fmt.Sprintf("Account-%s may start sessions; to keep it from starting them like the marked accounts, run %s start --disallow %s.", num, name, num)
}

func AddAccountFrom(s *store.Store, src AddSource, slot *int, assumeYes bool, alias *string) (string, error) {
	added, err := SaveLogin(s, src, slot, assumeYes, alias)
	return added.Number, err
}

func SaveLogin(s *store.Store, src AddSource, slot *int, assumeYes bool, alias *string) (AddLoginResult, error) {
	var added AddLoginResult
	err := addAccountFrom(s, src, slot, assumeYes, alias, &added)
	if err == nil && added.Number != "" {
		clearRejection(s, added.Number)
	}
	return added, err
}

// AddAccountInSwitch is AddAccount for a switch by hand, which holds the
// default login's state lock.
func AddAccountInSwitch(s *store.Store) error {
	var added AddLoginResult
	err := addAccountFrom(s, LiveLogin, nil, false, nil, &added)
	if err == nil && added.Number != "" {
		logRejectionStays(s, added.Number, autoswitch.ClearRejectionLocked(s.StatePath(), added.Number))
	}
	return err
}

func addAccountFrom(s *store.Store, src AddSource, slot *int, assumeYes bool, alias *string, added *AddLoginResult) error {
	if err := s.SetupDirectories(); err != nil {
		return err
	}

	var normAlias string
	if alias != nil {
		na, err := normalizeAlias(*alias)
		if err != nil {
			return cerr.Validation("%s", err.Error())
		}
		normAlias = na
	}

	email, orgUUID, ok := src.identity(s)
	if !ok {
		if src.isLoginDir() {
			return errLoginIncomplete()
		}
		return cerr.Config("No active Claude account found. Please log in first.")
	}
	// The email names backup files and comes from a .claude.json not ours to trust.
	if !validateEmail(email) {
		return cerr.Validation("The logged-in account's email cannot name a store file: %s. It needs %s.", strconv.Quote(email), storenames.EmailRule)
	}
	if !src.isLoginDir() {
		if err := refuseFableSessionConfig(s, email, orgUUID); err != nil {
			return err
		}
	}

	// Settled before asking: prompting first would ask to authorize overwriting a slot the command is about to refuse.
	if err := SlotRefusal(slot); err != nil {
		return err
	}

	// A login add cannot store is refused before anything is asked or changed.
	if err := src.refuseUnstorable(s); err != nil {
		return err
	}

	// The confirmation, and only the confirmation, happens here — outside the
	// lock the commit below holds.
	confirmed, cancelled, err := confirmDisplacement(s, slot, assumeYes, email, orgUUID)
	if err != nil || cancelled {
		return err
	}

	var renumbered map[string]string
	if err := withRosterForDisplacing(s, slot, email, orgUUID, func(data *store.SequenceData, emptyFable func(string) error) error {
		if slot == nil {
			if existing := s.FindAccountSlot(data, email, orgUUID); existing != "" {
				if err := refuseGroupHeld(s, existing); err != nil {
					return err
				}
				if err := addRefreshInPlace(s, src, data, existing, email, orgUUID, alias, normAlias); err != nil {
					return err
				}
				*added = AddLoginResult{Number: existing, Email: email, Refreshed: true}
				return nil
			}
		}

		// New/slotted add: collect slot decision + re-validated confirmation
		// before any destructive op (the new account must be verified readable
		// first).
		var (
			accountNum   string
			displaceSlot *displaceInfo
			migrateFrom  string
		)

		if slot != nil {
			accountNum = strconv.Itoa(*slot)

			if old := s.FindAccountSlot(data, email, orgUUID); old != "" && old != accountNum {
				migrateFrom = old
			}
			for _, num := range []string{accountNum, migrateFrom} {
				if num == "" {
					continue
				}
				if err := refuseGroupHeld(s, num); err != nil {
					return err
				}
			}

			d, err := revalidateDisplacement(data, accountNum, email, orgUUID, confirmed, assumeYes)
			if err != nil {
				return err
			}
			displaceSlot = d
		} else {
			// The slot must be free in the roster this record is written into, so
			// it is decided from that roster — read under the lock that commits it,
			// so "free" is a fact about the file and not about a copy another tycswap
			// has since moved on from.
			accountNum = strconv.Itoa(s.NextAccountNumberFrom(data))
		}

		metadata := accountMetadata(s, data, email, orgUUID)

		if alias != nil {
			if conflict := s.AliasInUse(data, normAlias, accountNum); conflict != "" {
				return cerr.Validation("Alias '%s' is already used by account %s", normAlias, conflict)
			}
		}

		// Read the new account material BEFORE any destructive operation.
		creds, configText, err := src.material(s)
		if err != nil {
			return err
		}
		accountUUID, cfgOrgUUID, cfgOrgName, cfgPlan := parseOAuthConfig(configText)

		// Destructive cleanup is now safe (new account data is in memory). Each
		// branch mutates and commits the locked roster: the occupancy it was
		// decided from is the occupancy it is written into.
		if err := refuseLiveSessions(s, data, displaceSlot, migrateFrom); err != nil {
			return err
		}
		if displaceSlot != nil {
			if err := emptyFable(displaceSlot.num); err != nil {
				return err
			}
		}
		displaceFable, followFable, err := reslotFableLogins(s, data, displaceSlot, migrateFrom, accountNum, email)
		if err != nil {
			return err
		}
		if displaceSlot != nil {
			if err := s.DeleteAccountFiles(displaceSlot.num, displaceSlot.email); err != nil {
				return err
			}
			if err := displaceFable(); err != nil {
				return err
			}
			if err := deleteMythosLogin(s, displaceSlot.email, displaceSlot.org); err != nil {
				return err
			}
			if n, ok := parseSlot(displaceSlot.num); ok {
				data.Sequence = removeInt(data.Sequence, n)
			}
			delete(data.Accounts, displaceSlot.num)
			if err := s.WriteSequence(data); err != nil {
				return err
			}
		}

		if migrateFrom != "" {
			rec, _ := recordAt(data, migrateFrom)
			oldEmail := ""
			if rec != nil {
				oldEmail = rec.str("email")
			}
			if err := s.DeleteAccountFiles(migrateFrom, oldEmail); err != nil {
				return err
			}
			if n, ok := parseSlot(migrateFrom); ok {
				data.Sequence = removeInt(data.Sequence, n)
			}
			delete(data.Accounts, migrateFrom)
			if err := s.WriteSequence(data); err != nil {
				return err
			}
		}

		// Store the backups; lift any dead-token quarantine on the slot.
		if err := s.WriteAccountCredentials(accountNum, email, creds); err != nil {
			return err
		}
		if err := s.WriteAccountConfig(accountNum, email, configText); err != nil {
			return err
		}
		clearDeadToken(s, accountNum, email, cfgOrgUUID)

		rec := newRecord()
		rec.set("email", email)
		rec.set("uuid", accountUUID)
		rec.set("organizationUuid", cfgOrgUUID)
		rec.set("organizationName", cfgOrgName)
		rec.set("plan", cfgPlan)
		rec.set("added", timestamp(s))
		carryAccountMetadata(rec, metadata)
		if alias != nil {
			rec.set("alias", normAlias)
		}
		if err := putRecord(data, accountNum, rec); err != nil {
			return err
		}
		slotInt, _ := parseSlot(accountNum)
		if !containsInt(data.Sequence, slotInt) {
			data.Sequence = append(data.Sequence, slotInt)
			sort.Ints(data.Sequence)
		}
		if !src.isLoginDir() {
			setActive(data, slotInt)
		} else {
			keepActive(data, displaceSlot, migrateFrom, slotInt)
		}
		data.LastUpdated = timestamp(s)
		if err := s.WriteSequence(data); err != nil {
			return err
		}
		followFable()
		if migrateFrom != "" {
			renumbered = map[string]string{migrateFrom: accountNum}
		}
		*added = AddLoginResult{Number: accountNum, Email: email, Refreshed: metadata != nil}
		if metadata == nil {
			added.NoStartHint = noStartHint(data, accountNum)
		}

		tag := displayTag(email, cfgOrgName)
		if s.Log != nil {
			org := cfgOrgUUID
			if org == "" {
				org = "personal"
			}
			s.Log.Infof("Added account %s: %s (org: %s)", accountNum, email, org)
		}
		if migrateFrom != "" {
			emitLine(printer.Dimmed(fmt.Sprintf("Moved from slot %s → %s", migrateFrom, accountNum)))
		}
		line := printer.Accent("Added") + " Account " + accountNum + ": " + email + " " + printer.Muted("["+tag+"]")
		if src.isLoginDir() {
			line += " " + printer.Dimmed("(from login)")
		}
		emitLine(line)
		return nil
	}); err != nil {
		return err
	}
	renumberFableState(s, renumbered)
	return nil
}

// keepActive follows the live identity on a migration and clears when a displacement deleted its record.
func keepActive(data *store.SequenceData, displaced *displaceInfo, migrateFrom string, slotInt int) {
	if data.ActiveAccountNumber == nil {
		return
	}
	active := strconv.Itoa(*data.ActiveAccountNumber)
	switch {
	case active == migrateFrom:
		setActive(data, slotInt)
	case displaced != nil && active == displaced.num:
		data.ActiveAccountNumber = nil
	}
}

// confirmDisplacement asks "Overwrite slot N?" when --slot names a slot a
// DIFFERENT identity holds, and returns the occupant the user was shown — the
// premise revalidateDisplacement re-checks under the lock that commits.
//
// It runs BEFORE that lock. A human pause is unbounded; the store lock is not
// (10s cross-process, and every engine tick queues on the same file), so a
// question asked with it held turns every concurrent tycswap into a lock failure.
// The occupancy shown is still read under a lock of its own, so what the user is
// asked about is a classified, backfilled roster and never a file caught
// mid-commit.
//
// assumeYes short-circuits before the read: with no question to ask there is
// nothing to read, and the TUI (which always assumes yes) takes no lock here.
func confirmDisplacement(s *store.Store, slot *int, assumeYes bool, email, orgUUID string) (confirmed *displaceInfo, cancelled bool, err error) {
	if slot == nil || assumeYes {
		return nil, false, nil
	}
	accountNum := strconv.Itoa(*slot)
	var occupant *displaceInfo
	if err := s.WithRosterLocked(func(data *store.SequenceData) error {
		occupant = slotOccupant(data, accountNum, email, orgUUID)
		return nil
	}); err != nil {
		return nil, false, err
	}
	if occupant == nil {
		return nil, false, nil
	}

	emitSlotOccupied(occupant)
	answer, gotInput := ActivePrompter.Prompt(fmt.Sprintf("Overwrite slot %s? [y/N] ", accountNum))
	if !gotInput {
		emitLine("\n" + printer.Dimmed("Cancelled"))
		return nil, true, nil
	}
	if a := trimLower(answer); a != "y" && a != "yes" {
		emitLine(printer.Dimmed("Cancelled"))
		return nil, true, nil
	}
	return occupant, false, nil
}

// revalidateDisplacement re-decides the displacement under the lock that
// commits. confirmed is the occupant the user answered "y" about (nil when no
// question was asked). Each way the premise can have changed has exactly one
// safe answer:
//
//   - free, or already this identity — nothing to destroy, so the add proceeds
//     with NO displacement rather than deleting a record that is not there.
//   - the confirmed occupant is still in the slot — displace it, as answered.
//   - assumeYes — no confirmation was ever required (the TUI, scripts): displace
//     whoever is there, exactly as before.
//   - anyone else — the "y" was about a different account. Nothing is changed
//     and the user re-runs. Aborting after a confirmation is a worse moment;
//     destroying a record the user was never shown is a worse outcome, and it is
//     the one that cannot be undone.
func revalidateDisplacement(data *store.SequenceData, accountNum, email, orgUUID string, confirmed *displaceInfo, assumeYes bool) (*displaceInfo, error) {
	occupant := slotOccupant(data, accountNum, email, orgUUID)
	switch {
	case occupant == nil:
		return nil, nil
	case assumeYes:
		emitSlotOccupied(occupant)
		return occupant, nil
	case confirmed.sameIdentity(occupant):
		return occupant, nil
	case confirmed != nil:
		return nil, cerr.Config(
			"Slot %s changed while the confirmation was open: it now holds %s, not %s. Nothing was changed — re-run the command to decide against what is there now.",
			accountNum, occupant.email, confirmed.email)
	default:
		return nil, cerr.Config(
			"Slot %s was free when the command started and now holds %s. Nothing was changed — re-run the command to confirm overwriting it.",
			accountNum, occupant.email)
	}
}

func slotOccupant(data *store.SequenceData, accountNum, email, orgUUID string) *displaceInfo {
	rec, present := recordAt(data, accountNum)
	if !present {
		return nil
	}
	existingEmail := rec.str("email")
	existingOrg := rec.str("organizationUuid")
	if existingEmail == email && existingOrg == orgUUID {
		return nil
	}
	return &displaceInfo{
		num: accountNum, email: existingEmail,
		org: existingOrg, orgName: rec.str("organizationName"),
	}
}

func emitSlotOccupied(occ *displaceInfo) {
	emitWarning("Slot " + occ.num + " already occupied")
	emitLine(occ.email + " " + printer.Muted("["+displayTag(occ.email, occ.orgName)+"]"))
}

// addRefreshInPlace: the identity is already managed and no slot
// was given, so refresh its stored credential/config in place.
func addRefreshInPlace(s *store.Store, src AddSource, data *store.SequenceData, accountNum, email, orgUUID string, alias *string, normAlias string) error {
	rec, _ := recordAt(data, accountNum)
	matchedOrgName := ""
	if rec != nil {
		matchedOrgName = rec.str("organizationName")
	}

	if alias != nil {
		if conflict := s.AliasInUse(data, normAlias, accountNum); conflict != "" {
			return cerr.Validation("Alias '%s' is already used by account %s", normAlias, conflict)
		}
	}

	creds, configText, err := src.material(s)
	if err != nil {
		return err
	}

	if err := s.WriteAccountCredentials(accountNum, email, creds); err != nil {
		return err
	}
	if err := s.WriteAccountConfig(accountNum, email, configText); err != nil {
		return err
	}
	clearDeadToken(s, accountNum, email, orgUUID)

	if rec != nil {
		if alias != nil {
			rec.set("alias", normAlias)
		}
		_, _, _, plan := parseOAuthConfig(configText)
		rec.set("plan", plan)
		if err := putRecord(data, accountNum, rec); err != nil {
			return err
		}
	}
	if !src.isLoginDir() {
		slotInt, _ := parseSlot(accountNum)
		setActive(data, slotInt)
	}
	data.LastUpdated = timestamp(s)
	if err := s.WriteSequence(data); err != nil {
		return err
	}

	tag := displayTag(email, matchedOrgName)
	if s.Log != nil {
		s.Log.Infof("Updated credentials for account %s: %s", accountNum, email)
	}
	emitLine(printer.Accent("Updated credentials") + " for Account " + accountNum + " (" + email + " " + printer.Muted("["+tag+"]") + ").")
	return nil
}

// SlotRefusal refuses a --slot below 1.
func SlotRefusal(slot *int) error {
	if slot != nil && *slot < 1 {
		return cerr.Config("Slot number must be >= 1")
	}
	return nil
}

// refuseGroupHeld keeps a group-held account's backup on that group's lineage
// until the group's retirement lets the account go.
func refuseGroupHeld(s *store.Store, num string) error {
	registry, err := groups.LoadRegistry(s.BackupDir())
	if err != nil {
		return err
	}
	owner, held := registry.Claims[num]
	if !held {
		return nil
	}
	id, err := groups.Parse(owner.Scope)
	if err != nil {
		return nil
	}
	return cerr.Session("Account-%s (%s) is held by the retired %s group, whose login stays in that group's profile. "+
		"Exit the group's sessions; the next auto-switch tick hands the account back, then add again", num, owner.Account.Email, id.Label())
}

type displaceInfo struct{ num, email, org, orgName string }

// sameIdentity reports whether two occupancy observations describe the same
// record — the premise an overwrite confirmation was given against. The org
// NAME is display material and deliberately not compared: an org rename, or the
// lazy org backfill filling it in, must not read as the slot changing hands.
func (d *displaceInfo) sameIdentity(o *displaceInfo) bool {
	return d != nil && o != nil && d.num == o.num && d.email == o.email && d.org == o.org
}

// parseOAuthConfig reads the login's identity and plan from a .claude.json text.
func parseOAuthConfig(configText string) (uuid, org, orgName, plan string) {
	var m map[string]any
	if json.Unmarshal([]byte(configText), &m) != nil {
		return "", "", "", ""
	}
	oauth, _ := m["oauthAccount"].(map[string]any)
	return strOr(oauth["accountUuid"]), strOr(oauth["organizationUuid"]), strOr(oauth["organizationName"]), ccfile.PlanDisplayName(configText)
}

func strOr(v any) string {
	s, _ := v.(string)
	return s
}
