//go:build linux

package lifecycle

import (
	"errors"
	"slices"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
)

// withFableAllocationEdit runs edit under the roster lock, then parks the
// Fable store when the edit took its live account out of the Fable
// allocation; it returns FableStoreParked or FableStoreEmptied when it did.
// An answer that was unknown before the edit and stays unknown takes no
// account out.
func withFableAllocationEdit(s *store.Store, identifier string, edit func(*store.SequenceData, string) error) (string, error) {
	var account groups.Account
	unknown := false
	err := s.WithRosterLocked(func(data *store.SequenceData) error {
		num, email, org, err := s.ResolveAccountFrom(data, identifier)
		if err != nil {
			return err
		}
		account = groups.Account{Number: num, Email: email, OrgUUID: org}
		unknown = s.FableEntitlement(data, num).By == store.FableUnknown
		return edit(data, num)
	})
	if err != nil {
		return "", err
	}
	f := s.ForFable()
	if !f.HasLiveLogin() {
		return "", nil
	}
	local := *f
	local.OAuth = nil
	data, err := local.SequenceForUpdate()
	if err != nil || !outsideFableAllocation(&local, data, account, unknown) {
		return "", err
	}
	parking := ""
	err = autoswitch.HandSwitch(local.StatePath(), s.Clk, nil, func() (string, error) {
		current, err := local.SequenceForUpdate()
		if err != nil || !outsideFableAllocation(&local, current, account, unknown) {
			return "", err
		}
		if err := local.SetFableAllocationParked(true); err != nil {
			return "", err
		}
		parking = FableStoreParked
		busy, err := SelectedStoreBusy(&local)
		if err != nil || busy {
			return "", err
		}
		emptied, err := parkChangedFable(&local, account, unknown)
		if emptied {
			parking = FableStoreEmptied
		}
		return "", err
	})
	return parking, err
}

// outsideFableAllocation: the Fable store's live account a is disabled, runs no
// Fable or leaves it out of its models. unknown: its answer was unknown before
// the edit, which then does not count while it stays unknown.
func outsideFableAllocation(f *store.Store, data *store.SequenceData, a groups.Account, unknown bool) bool {
	if data == nil || f.FindAccountSlot(data, a.Email, a.OrgUUID) != a.Number || f.ResolveOwnerSlot(data).Slot != a.Number {
		return false
	}
	set, explicit := store.ModelsFrom(data, a.Number)
	answer := f.FableEntitlement(data, a.Number)
	runsNone := !answer.Capable && !(unknown && answer.By == store.FableUnknown)
	return store.DisabledFrom(data, a.Number) || runsNone || explicit && !slices.Contains(set, "fable")
}

func parkChangedFable(f *store.Store, account groups.Account, unknown bool) (bool, error) {
	changed, err := switching.WithdrawLogin(f, account, "", func(current *store.SequenceData) error {
		if !outsideFableAllocation(f, current, account, unknown) {
			return errWithdrawalSuperseded
		}
		return requireIdleFable(f)
	})
	if errors.Is(err, errWithdrawalSuperseded) {
		return false, nil
	}
	return changed && err == nil, err
}

func requireIdleFable(f *store.Store) error {
	busy, err := SelectedStoreBusy(f)
	if err != nil {
		return err
	}
	if busy {
		return errors.New("the Fable login is still in use; its changed allocation is waiting for an idle store")
	}
	return nil
}

var errNoRefill = errors.New("no eligible independently signed-in Fable startup account has quota for this session")

// PrepareRecoveredFableStart prepares a parked or recovered Fable store for
// the native start of a session bound to the recovered identity bound ("" for
// a new session), as the start's last step, and returns the identity the
// command's process is registered for. Nothing is withdrawn while no account
// can refill the store; the preparation is one hold of the Fable locks,
// rolled back on a failure.
func PrepareRecoveredFableStart(s *store.Store, bound string) (string, error) {
	def := s.WithoutLineageWrites()
	def.OAuth = nil
	f := def.ForFable()
	var identity string
	err := autoswitch.HandSwitch(f.StatePath(), f.Clk, nil, func() (string, error) {
		data, err := def.SequenceForUpdate()
		if err != nil {
			return "", err
		}
		parked, err := store.FableAllocationParked(f.BackupDir())
		if err != nil {
			return "", err
		}
		readers, err := store.ReadFableReaders(f.BackupDir())
		if err != nil {
			return "", err
		}
		if !parked && readers.Identity == "" && bound == "" {
			return "", nil
		}
		live, err := f.Creds.ReadActive()
		if err != nil {
			return "", err
		}
		selected := f.ResolveOwnerSlot(data).Slot
		if live != "" && selected == "" {
			return "", errors.New("cannot verify the recovered Fable login")
		}
		if live == "" && !parked {
			return "", errors.New("the original Fable login is off; the session cannot resume")
		}
		serving := ""
		if live != "" {
			serving = readers.Identity
		}
		target := recoveredCandidate(def, f, data, selected, bound, serving)
		withdraw := target.Number == "" && live != "" && bound == ""
		var old groups.Account
		if withdraw {
			if err := requireIdleFable(f); err != nil {
				return "", err
			}
			if target = recoveredCandidate(def, f, data, "", "", ""); target.Number == "" {
				return "", errNoRefill
			}
			_, email, org, err := def.ResolveAccountFrom(data, selected)
			if err != nil {
				return "", err
			}
			old = groups.Account{Number: selected, Email: email, OrgUUID: org}
		}
		if target.Number == "" {
			return "", errNoRefill
		}
		install := live == "" || withdraw
		check := func(current *store.SequenceData) error {
			if withdraw {
				if recoveredCandidate(def, f, current, selected, bound, serving).Number != "" || f.FindAccountSlot(current, old.Email, old.OrgUUID) != selected || f.ResolveOwnerSlot(current).Slot != selected {
					return errors.New("the selected Fable login changed; retry the start")
				}
				if recoveredCandidate(def, f, current, "", "", "") != target {
					return errors.New("the eligible Fable login changed; retry the start")
				}
				return requireIdleFable(f)
			}
			if recoveredCandidate(def, f, current, selected, bound, serving) != target {
				return errors.New("the eligible Fable login changed; retry the start")
			}
			now, err := f.Creds.ReadActive()
			if err != nil {
				return err
			}
			if (live == "") != (now == "") {
				return errors.New("the selected Fable login changed; retry the start")
			}
			if live == "" {
				if still, err := store.FableAllocationParked(f.BackupDir()); err != nil || !still {
					return errors.Join(errors.New("the Fable store was turned off during recovery"), err)
				}
				return requireIdleFable(f)
			}
			if bound == "" && readers.Identity != "" {
				nowReaders, err := store.ReadFableReaders(f.BackupDir())
				if err != nil {
					return err
				}
				if nowReaders.Identity != readers.Identity {
					return errors.New("the selected Fable login changed; retry the start")
				}
			}
			owner := f.ResolveOwnerSlot(current)
			if owner.Slot != target.Number || owner.Source == store.SourceLastInstall || owner.Source == store.SourceConfig {
				return errors.New("cannot verify the recovered Fable login's owner")
			}
			return nil
		}
		digest := store.AccountIdentityDigest(target.Email, target.OrgUUID)
		if err := switching.PrepareRecoveredFable(f, target.Number, digest, withdraw, install, check); err != nil {
			return "", err
		}
		identity = digest
		if !install {
			return "", nil
		}
		return target.Number, nil
	})
	return identity, err
}

// recoveredCandidate is the account that may refill or serve the recovered
// Fable store, the mark not read: selected and serving, when set, name the
// live login's account and the identity its readers use.
func recoveredCandidate(def, f *store.Store, data *store.SequenceData, selected, bound, serving string) groups.Account {
	return withdrawalTarget(def, f, data, []string{"fable"}, selected, func(num string) bool {
		if selected != "" && selected != num {
			return false
		}
		if bound == "" && serving == "" {
			return true
		}
		_, email, org, err := def.ResolveAccountFrom(data, num)
		if err != nil {
			return false
		}
		digest := store.AccountIdentityDigest(email, org)
		return (bound == "" || bound == digest) && (serving == "" || serving == digest)
	})
}

// UpdateParkedFableReady records the current eligible choice. A scheduled
// tick never installs a grant into an empty store an unregistered native
// client might still hold open. Native startup revalidates the choice.
func UpdateParkedFableReady(s *store.Store) error {
	parked, err := store.FableAllocationParked(s.BackupDir())
	if err != nil || !parked {
		return err
	}
	def := s.WithoutLineageWrites()
	def.OAuth = nil
	f := def.ForFable()
	return autoswitch.HandSwitch(f.StatePath(), s.Clk, nil, func() (string, error) {
		p, err := store.ReadFableParking(s.BackupDir())
		if err != nil || p == nil || !settings.Load(s.BackupDir()).Enabled {
			return "", err
		}
		data, err := def.SequenceForUpdate()
		if err != nil {
			return "", err
		}
		next := store.FableParking{}
		live, err := f.Creds.ReadActive()
		if err != nil {
			return "", err
		}
		busy, err := SelectedStoreBusy(f)
		if err != nil {
			return "", err
		}
		if live == "" && !busy {
			target := recoveredCandidate(def, f, data, "", "", "")
			if target.Number != "" {
				next.ReadyAccount = target.Number
				next.Identity = store.AccountIdentityDigest(target.Email, target.OrgUUID)
			}
		}
		if next == *p {
			return "", nil
		}
		return "", f.WriteFableParking(next)
	})
}
