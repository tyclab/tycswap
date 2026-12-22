//go:build linux

package lifecycle

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
	"github.com/tyclab/tycswap/internal/usage"
)

var (
	errWithdrawalSuperseded = errors.New("the login or account changed before withdrawal")
	errTargetChanged        = errors.New("the eligible replacement changed before withdrawal; retry disable")
)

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
		if requested != nil {
			logInfof(s, "Account %s is disabled, but whether the Fable store is still on it could not be read: %v", requested.Number, err)
		}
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
		withdraw := func() (string, error) {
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
					return errTargetChanged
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
		}
		err = autoswitch.HandSwitch(scope.StatePath(), scope.Clk, nil, func() (string, error) {
			to, err := withdraw()
			if requested != nil && errors.Is(err, errTargetChanged) {
				to, err = withdraw() // a scheduled run comes by again, disable does not
			}
			return to, err
		})
		if err != nil && requested != nil {
			if data, _ := view.SequenceForUpdate(); selectedDisabled(view, data, account) {
				logStillInUse(s, num, "the "+loginName(scope.IsFable()), err.Error())
			}
		}
		result = errors.Join(result, err)
	}
	return result
}

func loginName(fable bool) string {
	if fable {
		return "Fable store"
	}
	return "default login"
}

// withdrawalPlan is where a disabled account's login goes, nowhere to empty
// it, or why it stays.
type withdrawalPlan struct {
	target groups.Account
	stays  string
}

// planWithdrawal gives an idle login to the first account by the placement
// ranking. One that sessions use moves only when it is verified as its
// account's, which WithdrawLogin demands, and to an account with known room for
// the models they run; one that a recovered session holds does not move.
func planWithdrawal(def, view *store.Store, data *store.SequenceData) (withdrawalPlan, error) {
	held, err := storeHeldBy(view)
	if err != nil {
		return withdrawalPlan{}, err
	}
	switch held {
	case heldByRecovered:
		return withdrawalPlan{stays: "a recovered session holds it"}, nil
	case heldBySessions:
		if owner := view.ResolveOwnerSlot(data); view.AccountKindFor(owner.Slot) == "oauth" && (owner.Source == store.SourceConfig || owner.Source == store.SourceLastInstall) {
			return withdrawalPlan{stays: "whose login it is cannot be verified"}, nil
		}
		families := []string{"fable"}
		why := "no account has room"
		if !view.IsFable() {
			if families = defaultSessionFamilies(def); !slices.Equal(families, []string{"opus"}) {
				why = "no account that may run " + familyNames(families) + " has room"
			}
		}
		target := withdrawalTarget(def, view, data, families, "", nil)
		if target.Number == "" {
			return withdrawalPlan{stays: why}, nil
		}
		return withdrawalPlan{target: target}, nil
	}
	return withdrawalPlan{target: withdrawalTarget(def, view, data, nil, "", nil)}, nil
}

// defaultSessionFamilies are the model families the default login's live
// sessions run, as the scheduled engine's policy collects them; Opus, the
// default login's model, when it knows none.
func defaultSessionFamilies(s *store.Store) []string {
	policy := reporting.DefaultSessionPolicyResult(s, settings.Load(s.BackupDir()), s.Clk.Now())
	families := slices.DeleteFunc(slices.Clone(policy.Sessions), func(family string) bool { return family == "" })
	if policy.FableOnDefault > 0 && !slices.Contains(families, "fable") {
		families = append(families, "fable")
	}
	if len(families) == 0 {
		return []string{"opus"}
	}
	slices.Sort(families)
	return families
}

// familyNames is "Fable, Mythos and Opus".
func familyNames(families []string) string {
	names := make([]string, len(families))
	for i, family := range families {
		names[i] = strings.ToUpper(family[:1]) + family[1:]
	}
	if last := len(names) - 1; last > 0 {
		return strings.Join(names[:last], ", ") + " and " + names[last]
	}
	return names[0]
}

// reportWithdrawal prints what a disable did with a login, and logs one that
// stays.
func reportWithdrawal(s *store.Store) func(Withdrawal) {
	return func(w Withdrawal) {
		name := "default"
		if w.Fable {
			name = "Fable"
		}
		switch {
		case w.Stays != "":
			ReportStillInUse(s, w.From.Number, "the "+loginName(w.Fable), w.Stays)
		case w.To.Number == "":
			emitLine(fmt.Sprintf("  No eligible %s login is available. Account-%s is saved.", name, w.From.Number))
		default:
			emitLine(fmt.Sprintf("  The %s login is now Account-%s.", name, w.To.Number))
		}
	}
}

// ReportStillInUse prints and logs that disabled account num is still in use
// by user, and why. With auto-switch off only a later disable moves it.
func ReportStillInUse(s *store.Store, num, user, why string) {
	logStillInUse(s, num, user, why)
	line := fmt.Sprintf("  Account-%s is still in use by %s: %s.", num, user, why)
	if !settings.Load(s.BackupDir()).Enabled {
		line += " Run tycswap disable " + num + " again to retry."
	}
	emitLine(line)
}

func logStillInUse(s *store.Store, num, user, why string) {
	logInfof(s, "Account %s is disabled and still in use by %s: %s", num, user, why)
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

// withdrawalTarget is the best account for scope's login. running are the
// models of the sessions that use it, nil for an idle login: such a target has
// known room for each, runs it and is not allocated away from it. accepts, when
// set, limits the accounts. inUse is the account asked whether its login may
// stay in use, "" for none: that login may have ended.
func withdrawalTarget(def, scope *store.Store, data *store.SequenceData, running []string, inUse string, accepts func(string) bool) groups.Account {
	families := running
	if scope.IsFable() {
		families = []string{"fable"}
	} else if running == nil {
		families = []string{"opus"}
	}
	var candidates []string
	ids := map[string]usage.Identity{}
	lineage := reporting.LineageDefault
	if scope.IsFable() {
		lineage = reporting.LineageFable
	}
	health := def.LoginHealth(data, lineage)
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if accepts != nil && !accepts(num) {
			continue
		}
		if h := health[num]; h.Held() || h.Ended && num != inUse || !def.RotationEligible(data, num) || def.EnsureAccountAvailable(num) != nil {
			continue
		}
		if scope.IsFable() && (!def.FableEntitlement(data, num).Capable || !def.HasFableLogin(num)) {
			continue
		}
		if slices.ContainsFunc(families, func(family string) bool { return !mayRun(def, data, num, family) }) {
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
	if running != nil {
		rank = autoswitch.KnownRoomTargets
	}
	entries, set := def.Usage.Entries(ids), settings.Load(def.BackupDir())
	if scope.IsFable() {
		for num, entry := range entries {
			entries[num] = entry.AccountReading()
		}
	}
	ordered := candidates
	for i := len(families) - 1; i >= 0; i-- {
		ordered = rank(ordered, entries, set, families[i], def.Clk.Now())
	}
	if len(ordered) == 0 {
		return groups.Account{}
	}
	id := ids[ordered[0]]
	return groups.Account{Number: ordered[0], Email: id.Email, OrgUUID: id.OrgUUID}
}

// mayRun: num is not allocated away from family and, for Fable and Mythos,
// runs it.
func mayRun(s *store.Store, data *store.SequenceData, num, family string) bool {
	models, explicit := store.ModelsFrom(data, num)
	switch family {
	case "fable":
		if !s.FableEntitlement(data, num).Capable {
			return false
		}
	case "mythos":
		if !s.MythosFor(data, num) {
			return false
		}
	case "opus":
	default:
		return true // an allocation names no other model
	}
	return !explicit || slices.Contains(models, family)
}
