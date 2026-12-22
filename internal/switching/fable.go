//go:build linux

package switching

import (
	"errors"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/trayview"
)

// FableSwitchOptions configures a switch of the Fable store. Actor names who
// switched in the log line ("hand"); "" writes none: the engine logs its own.
// Withdraw takes the store off a disabled account, also a parked store that
// sessions still use. ByHand refuses a Fable login that was rejected.
type FableSwitchOptions struct {
	Actor        string
	Withdraw     bool
	ByHand       bool
	BeforeChange func(*store.Store, *store.SequenceData) error
}

// fableBeforeInstall is a test seam: it runs under the locks just before the
// incoming login is installed.
var fableBeforeInstall func()

// PrepareRecoveredFable prepares the Fable store for a Fable start in one
// hold of its locks: when withdraw, the idle live login goes back into its
// account's Fable login; when install, account id's Fable login becomes the
// live one; then this process is pinned as reader of identity and the store
// is no longer parked. check runs first, on the roster read under the locks.
// Any failure puts the store's files back as they were and registers no reader.
func PrepareRecoveredFable(fable *store.Store, id, identity string, withdraw, install bool, check func(*store.SequenceData) error) error {
	f := fable.ForFable()
	if err := f.SetupFableDirectories(); err != nil {
		return err
	}
	return f.WithFableLocks(func() error {
		current, err := f.ReadSequence()
		if err != nil {
			return err
		}
		if err := check(current); err != nil {
			return err
		}
		restore, err := f.SnapshotFableStore()
		if err != nil {
			return err
		}
		if err := prepareRecoveredFable(f, current, id, identity, withdraw, install); err != nil {
			return errors.Join(err, restore())
		}
		return nil
	})
}

func prepareRecoveredFable(f *store.Store, current *store.SequenceData, id, identity string, withdraw, install bool) error {
	if withdraw {
		if err := f.ReleaseIdleFableReaders(); err != nil {
			return err
		}
		if _, err := backUpFableOutgoing(f, current, f.ResolveOwnerSlot(current)); err != nil {
			return err
		}
		if err := f.Creds.ClearActive(); err != nil {
			return err
		}
		if err := f.ForgetFableLive(); err != nil {
			return err
		}
	}
	if install {
		num, email, _, err := f.ResolveAccountFrom(current, id)
		if err != nil {
			return err
		}
		if err := fableTargetRefusal(f, current, num); err != nil {
			return err
		}
		if err := f.ReleaseIdleFableReaders(); err != nil {
			return err
		}
		incoming, _ := f.ReadAccountCredentials(num, email)
		if incoming == "" {
			return cerr.Switch("Account-%s's Fable login is gone", num)
		}
		if fableBeforeInstall != nil {
			fableBeforeInstall()
		}
		if err := f.Creds.WriteActiveAccount(incoming); err != nil {
			return err
		}
		if err := f.RecordFableLive(num, incoming); err != nil && f.Log != nil {
			f.Log.Debugf("Could not record the Fable store's live lineage: %v", err)
		}
	}
	if err := f.PinFableReader(identity); err != nil {
		return err
	}
	return f.SetFableAllocationParked(false)
}

// SwitchFable makes account id's Fable login the Fable store's live login. Under the store lock and the Fable store's own Claude Code
// locks, the outgoing login goes back into its account's Fable login (or the
// unclaimed stash), the incoming one is installed with the store's seat-wide
// keys by atomic rename, and the Fable chain record names it. The roster,
// ~/.claude.json, the default credential, credentials/ and configs/ are never
// written.
func SwitchFable(fable *store.Store, id string, opts FableSwitchOptions) (map[string]any, error) {
	f := fable.ForFable()
	data, err := f.ReadSequence()
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, cerr.Config("No accounts are managed yet")
	}
	num, email, org, err := f.ResolveAccountFrom(data, id)
	if err != nil {
		return nil, err
	}
	if err := fableTargetRefusal(f, data, num); err != nil {
		return nil, err
	}
	to := numRef(num, email)
	if f.ResolveOwnerSlot(data).Slot == num {
		return fableResult(false, to, to, "already-active"), nil
	}
	if err := f.SetupFableDirectories(); err != nil {
		return nil, err
	}
	var from map[string]any
	already := false
	err = f.WithFableLocks(func() error {
		current, err := f.ReadSequence()
		if err != nil {
			return err
		}
		if f.FindAccountSlot(current, email, org) != num {
			return cerr.Switch("Account-%s changed while the switch waited for the store lock; nothing switched. Retry the command.", num)
		}
		if err := fableTargetRefusal(f, current, num); err != nil {
			return err
		}
		ls := f.ResolveOwnerSlot(current)
		if already = ls.Slot == num; already {
			return nil
		}
		if opts.ByHand {
			if err := rejectedTarget(f, current, num, trayview.LineageFable); err != nil {
				return err
			}
		}
		incoming, _ := f.ReadAccountCredentials(num, email)
		if incoming == "" {
			return cerr.Switch("Account-%s's Fable login is gone", num)
		}
		parked, err := store.FableAllocationParked(f.BackupDir())
		if err != nil {
			return err
		}
		if parked && !opts.Withdraw {
			if opts.Actor == "" {
				return cerr.Switch("The Fable login is parked for a new native session")
			}
			if err := f.CheckFableIdle(); err != nil {
				return err
			}
		}
		if err := f.ReleaseIdleFableReaders(); err != nil {
			return err
		}
		if opts.BeforeChange != nil {
			if err := opts.BeforeChange(f, current); err != nil {
				return err
			}
		}
		if from, err = backUpFableOutgoing(f, current, ls); err != nil {
			return err
		}
		if fableBeforeInstall != nil {
			fableBeforeInstall()
		}
		if err := f.Creds.WriteActiveAccount(incoming); err != nil {
			return err
		}
		if err := f.RecordFableLive(num, incoming); err != nil && f.Log != nil {
			f.Log.Debugf("Could not record the Fable store's live lineage: %v", err)
		}
		if parked {
			return f.SetFableAllocationParked(false)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if already {
		return fableResult(false, to, to, "already-active"), nil
	}
	if opts.Actor != "" {
		f.Log.Action("Switched the Fable store to account "+num, opts.Actor)
	}
	return fableResult(true, from, to, "switched"), nil
}

// EmptyFable turns the Fable store off: under the same locks the live login
// goes back into its account's Fable login, the store keeps its seat-wide
// keys only, or no file when it has none, and its chain record goes.
func EmptyFable(fable *store.Store) (map[string]any, error) {
	return emptyFableWithin(fable, nil, nil)
}

// EmptyFableWithin runs fn under the Fable store's locks, the store lock
// among them. empty, called by fn at most once and only after fn has read
// what it decides on, empties the store in that same hold.
// With no live login fn runs under the store lock alone and empty does
// nothing. A nil fn empties the store as EmptyFable does. An error of fn's
// after empty emptied the store comes with the result that says so.
func EmptyFableWithin(fable *store.Store, fn func(empty func() error) error) (map[string]any, error) {
	return emptyFableWithin(fable, nil, fn)
}

func emptyFableWhen(fable *store.Store, check func(*store.SequenceData) error) (map[string]any, error) {
	return emptyFableWithin(fable, check, nil)
}

func emptyFableWithin(fable *store.Store, check func(*store.SequenceData) error, fn func(empty func() error) error) (map[string]any, error) {
	f := fable.ForFable()
	live, err := f.Creds.ReadActive()
	if err != nil {
		return nil, err
	}
	if live == "" {
		if fn != nil {
			err = f.Lock.With(func() error { return fn(func() error { return nil }) })
		}
		return fableResult(false, nil, nil, "emptied"), err
	}
	data, _ := f.ReadSequence()
	f.ResolveFableLiveSlot(data) // asks the profile endpoint, if at all, before the locks
	var from map[string]any
	emptied := false
	empty := func() error {
		current, err := f.ReadSequence()
		if err != nil {
			return err
		}
		parked, err := store.FableAllocationParked(f.BackupDir())
		if err != nil {
			return err
		}
		if parked && check == nil {
			if err := f.CheckFableIdle(); err != nil {
				return err
			}
		}
		if err := f.ReleaseIdleFableReaders(); err != nil {
			return err
		}
		if check != nil {
			if err := check(current); err != nil {
				return err
			}
		}
		if from, err = backUpFableOutgoing(f, current, f.ResolveOwnerSlot(current)); err != nil {
			return err
		}
		if err := f.Creds.ClearActive(); err != nil {
			return err
		}
		if err := f.ForgetFableLive(); err != nil {
			return err
		}
		emptied = true
		return nil
	}
	if fn == nil {
		fn = func(empty func() error) error { return empty() }
	}
	if err := f.WithFableLocks(func() error { return fn(empty) }); err != nil {
		if emptied { // fn failed after the store was emptied
			return fableResult(true, from, nil, "emptied"), err
		}
		return nil, err
	}
	return fableResult(emptied, from, nil, "emptied"), nil
}

func fableTargetRefusal(f *store.Store, data *store.SequenceData, num string) error {
	if err := checkSwitchEnabled(data, num); err != nil {
		return err
	}
	switch {
	case f.AccountKindFor(num) == "api_key":
		return cerr.Validation("Account-%s is an API-key account; the Fable store holds OAuth logins only", num)
	case !f.HasFableLogin(num):
		return cerr.Validation("Account-%s has no Fable login: tycswap login %s --lineage fable", num, num)
	case !f.FableEntitlement(data, num).Capable:
		switch a := f.FableEntitlement(data, num); a.By {
		case store.FableByCatalog:
			return cerr.Validation("Account-%s's model catalog offers no Fable", num)
		case store.FableUnknown:
			return cerr.Validation("%s", a.UnknownLine(num))
		}
		return cerr.Validation("Account-%s's plan offers no Fable", num)
	}
	return nil
}

// backUpFableOutgoing runs under the locks with the roster read there and ls,
// the live login's owner resolved from it (backup and chain, a profile answer
// asked before the locks, else the last install: the store lock keeps the
// endpoint out). A login taken for the last install's is stashed as well; a
// wiped login is neither stored nor stashed. It returns the outgoing
// account's ref, nil for an empty store or an unknown login.
func backUpFableOutgoing(f *store.Store, data *store.SequenceData, ls store.LiveSlot) (map[string]any, error) {
	now, err := f.Creds.ReadActive()
	if err != nil || now == "" {
		return nil, err
	}
	if oauth.TokensWiped(now) {
		kept := "it was not stashed"
		if ls.Slot != "" {
			kept = "account " + ls.Slot + "'s Fable login was kept"
		}
		if f.Log != nil {
			f.Log.Warningf("The Fable store's login carries no tokens (Claude Code clears them when a refresh is rejected); %s", kept)
		}
		if ls.Slot == "" {
			return nil, nil
		}
		rec, _ := accountRec(data, ls.Slot)
		return numRef(ls.Slot, recStr(rec, "email")), nil
	}
	if ls.Slot == "" {
		if _, err := f.Creds.WriteUnclaimed(now, map[string]any{"lineage": "fable"}); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if ls.Source == store.SourceLastInstall {
		id, err := f.Creds.WriteUnclaimed(now, map[string]any{"lineage": "fable", "reason": store.SourceLastInstall, "slot": ls.Slot, "fingerprint": fingerprintValue(now)})
		if err != nil {
			return nil, err
		}
		if f.Log != nil {
			f.Log.Infof("Backed up the Fable store's login into account %s's Fable login as its last install (nothing else named its account); a copy is stashed as %s", ls.Slot, id)
		}
	}
	rec, _ := accountRec(data, ls.Slot)
	email := recStr(rec, "email")
	if _, err := f.BackUpLiveLogin(ls.Slot, email, now); err != nil {
		return nil, err
	}
	return numRef(ls.Slot, email), nil
}

func fableResult(switched bool, from, to map[string]any, reason string) map[string]any {
	return map[string]any{
		"schemaVersion": jsonout.SchemaVersion,
		"switched":      switched,
		"from":          from,
		"to":            to,
		"reason":        reason,
		"store":         "fable",
	}
}
