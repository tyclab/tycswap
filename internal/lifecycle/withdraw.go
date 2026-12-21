//go:build linux

package lifecycle

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/groups"
	_ "github.com/tyclab/tycswap/internal/reporting" // wires store.SessionProcessStores for FableStoreBusy
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
	"github.com/tyclab/tycswap/internal/usage"
)

var errWithdrawalSuperseded = errors.New("the login or account changed before withdrawal")

// Withdrawal is what became of one login that was on a disabled account From:
// it is on To, it was emptied (To is none), or it stays there because of Stays.
type Withdrawal struct {
	Fable    bool
	From, To groups.Account
	Stays    string
}

// RetryDisabledSelections completes an earlier disable of a login that
// stayed. The caller supplies the live auto-switch setting so it
// can be checked again under the native write locks.
func RetryDisabledSelections(s *store.Store, enabled func() bool, report func(Withdrawal)) error {
	data, err := s.SequenceForUpdate()
	if err != nil {
		return err
	}
	for _, n := range data.Sequence {
		if store.DisabledFrom(data, strconv.Itoa(n)) {
			return withdrawDisabled(s, nil, enabled, report)
		}
	}
	return nil
}

func withdrawDisabled(s *store.Store, requested *groups.Account, enabled func() bool, report func(Withdrawal)) error {
	def := s.WithoutLineageWrites()
	def.OAuth = nil
	scopes := []*store.Store{s}
	var result error
	f := s.ForFable()
	if live, err := f.Creds.ReadActive(); err != nil {
		result = fmt.Errorf("cannot verify the secondary login: %w", err)
	} else if live != "" {
		scopes = append(scopes, f)
	}
	for _, scope := range scopes {
		view := scope.WithoutLineageWrites()
		view.OAuth = nil
		data, err := view.SequenceForUpdate()
		if err != nil {
			return err
		}
		// A session may have refreshed the login: the profile endpoint names its
		// owner here, since nothing asks it under the locks.
		num := scope.ResolveOwnerSlot(data).Slot
		if num == "" || !store.DisabledFrom(data, num) {
			continue
		}
		_, email, org, err := view.ResolveAccountFrom(data, num)
		if err != nil {
			return err
		}
		account := groups.Account{Number: num, Email: email, OrgUUID: org}
		if requested != nil && *requested != account {
			continue
		}
		err = autoswitch.HandSwitch(scope.StatePath(), scope.Clk, nil, func() (string, error) {
			data, err := view.SequenceForUpdate()
			if err != nil {
				return "", err
			}
			if !enabled() || !selectedDisabled(view, data, account) {
				return "", nil
			}
			plan, err := planWithdrawal(def, view, data)
			if err != nil {
				return "", err
			}
			if plan.stays != "" {
				report(Withdrawal{Fable: scope.IsFable(), From: account, Stays: plan.stays})
				return "", nil
			}
			check := func(current *store.SequenceData) error {
				if !enabled() || !selectedDisabled(view, current, account) {
					return errWithdrawalSuperseded
				}
				if now, err := planWithdrawal(def, view, current); err != nil {
					return err
				} else if now != plan {
					return errors.New("the eligible replacement changed before withdrawal; retry disable")
				}
				return nil
			}
			local := *scope
			local.OAuth = nil
			changed, err := switching.WithdrawLogin(&local, account, plan.target.Number, check)
			if err != nil {
				if errors.Is(err, errWithdrawalSuperseded) {
					return "", nil
				}
				return "", err
			}
			if !changed {
				return "", nil
			}
			report(Withdrawal{Fable: scope.IsFable(), From: account, To: plan.target})
			return plan.target.Number, nil
		})
		result = errors.Join(result, err)
	}
	return result
}

// withdrawalPlan is where a disabled account's login goes, nowhere to empty
// it, or why it stays.
type withdrawalPlan struct {
	target groups.Account
	stays  string
}

// planWithdrawal gives an idle login to the first account by the placement
// ranking. One that sessions use moves only to an account with known room,
// and one that a recovered session holds does not move.
func planWithdrawal(def, view *store.Store, data *store.SequenceData) (withdrawalPlan, error) {
	held, err := storeHeldBy(view)
	if err != nil {
		return withdrawalPlan{}, err
	}
	switch held {
	case heldByRecovered:
		return withdrawalPlan{stays: "a recovered session holds it"}, nil
	case heldBySessions:
		target := withdrawalTarget(def, view, data, func(string) bool { return true })
		if target.Number == "" {
			return withdrawalPlan{stays: "no account has room"}, nil
		}
		return withdrawalPlan{target: target}, nil
	}
	return withdrawalPlan{target: withdrawalTarget(def, view, data, nil)}, nil
}

// reportWithdrawal prints what a disable did with a login, and logs one that
// stays.
func reportWithdrawal(s *store.Store) func(Withdrawal) {
	return func(w Withdrawal) {
		name, login := "default", "default login"
		if w.Fable {
			name, login = "Fable", "Fable store"
		}
		switch {
		case w.Stays != "":
			ReportStillInUse(s, w.From.Number, "the "+login, w.Stays, true)
		case w.To.Number == "":
			emitLine(fmt.Sprintf("  No eligible %s login is available. Account-%s is saved.", name, w.From.Number))
		default:
			emitLine(fmt.Sprintf("  The %s login is now Account-%s.", name, w.To.Number))
		}
	}
}

// ReportStillInUse prints and logs that disabled account num is still in use
// by user, and why. retry: a later disable may move it, which is the only way
// with auto-switch off.
func ReportStillInUse(s *store.Store, num, user, why string, retry bool) {
	logInfof(s, "Account %s is disabled and still in use by %s: %s", num, user, why)
	line := fmt.Sprintf("  Account-%s is still in use by %s: %s.", num, user, why)
	if retry && !settings.Load(s.BackupDir()).Enabled {
		line += " Run tycswap disable " + num + " again to retry."
	}
	emitLine(line)
}

// ReportLeft prints what left a disabled account.
func ReportLeft(what string) { emitLine("  " + what + ".") }

func selectedDisabled(s *store.Store, data *store.SequenceData, a groups.Account) bool {
	return data != nil && store.DisabledFrom(data, a.Number) && s.FindAccountSlot(data, a.Email, a.OrgUUID) == a.Number && s.ResolveOwnerSlot(data).Slot == a.Number
}

// storeHold is what depends on a store's live login.
type storeHold int

const (
	heldByNothing storeHold = iota
	heldBySessions
	heldByRecovered
)

// storeHeldBy reads who may depend on this store. A reader record of a
// recovered login counts while a session uses the store, though its processes
// have ended: a switch refuses it.
func storeHeldBy(s *store.Store) (storeHold, error) {
	if !s.IsFable() {
		pids, err := store.LiveProfilePIDs(s.DefaultProfileDir())
		if err != nil || len(pids) == 0 {
			return heldByNothing, err
		}
		return heldBySessions, nil
	}
	readers, err := store.ReadFableReaders(s.BackupDir())
	if err != nil || readers.InUse() {
		return heldByRecovered, err
	}
	busy, err := s.FableStoreBusy()
	switch {
	case err != nil || busy && readers.Identity == "":
		return heldBySessions, err
	case busy:
		return heldByRecovered, nil
	}
	return heldByNothing, nil
}

// SelectedStoreBusy reports whether a registered reader or a live client may
// depend on this store. Callers recheck under the native write locks.
func SelectedStoreBusy(s *store.Store) (bool, error) {
	held, err := storeHeldBy(s)
	return held != heldByNothing, err
}

func withdrawalTarget(def, scope *store.Store, data *store.SequenceData, accepts func(string) bool) groups.Account {
	family := "opus"
	if scope.IsFable() {
		family = "fable"
	}
	var candidates []string
	ids := map[string]usage.Identity{}
	held := autoswitch.ReadQuarantine(scope.StatePath())

	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if accepts != nil && !accepts(num) {
			continue
		}
		if _, bad := held[num]; bad || !def.RotationEligible(data, num) || def.EnsureAccountAvailable(num) != nil {
			continue
		}
		if scope.IsFable() && (!def.FableEntitlement(data, num).Capable || !def.HasFableLogin(num)) {
			continue
		}
		if families, set := store.ModelsFrom(data, num); set && !slices.Contains(families, family) {
			continue
		}
		_, email, org, err := def.ResolveAccountFrom(data, num)
		if err != nil {
			continue
		}
		ids[num] = usage.Identity{Email: email, OrgUUID: org}
		candidates = append(candidates, num)
	}
	rank := autoswitch.InitialPlacementTargets
	if accepts != nil {
		rank = autoswitch.KnownRoomTargets
	}
	ordered := rank(candidates, def.Usage.Entries(ids), settings.Load(def.BackupDir()), family, def.Clk.Now())
	if len(ordered) == 0 {
		return groups.Account{}
	}
	id := ids[ordered[0]]
	return groups.Account{Number: ordered[0], Email: id.Email, OrgUUID: id.OrgUUID}
}
