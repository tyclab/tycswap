//go:build linux

// disable.go — SetAccountDisabled: hold a slot out of rotation or return it.
//
// Implements set_account_disabled: the no-op-when-already-in-state
// short-circuit, the disabled=True set / pop-on-enable, and the follow-up hints
// (active-account note, empty-rotation warning, back-in-rotation line).
package lifecycle

import (
	"errors"
	"io/fs"
	"os"
	"strconv"

	"github.com/tyclab/tycswap/internal/groups"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
)

func SetAccountDisabled(s *store.Store, identifier string, disabled bool) error {
	if !sequenceFileExists(s) {
		return cerr.Config("No accounts are managed yet")
	}

	var selected groups.Account
	var selectionErr error
	err := s.WithRosterLocked(func(data *store.SequenceData) error {
		accountNum, email, org, err := s.ResolveAccountFrom(data, identifier)
		if err != nil {
			return err
		}
		selected = groups.Account{Number: accountNum, Email: email, OrgUUID: org}
		rec, ok := recordAt(data, accountNum)
		if !ok {
			return cerr.AccountNotFound("Account-%s does not exist", accountNum)
		}

		verb := "enabled"
		Verb := "Enabled"
		if disabled {
			verb, Verb = "disabled", "Disabled"
		}
		if rec.boolVal("disabled") == disabled {
			emitLine(printer.Dimmed("Account-" + accountNum + " (" + email + ") is already " + verb + "."))
			if disabled {
				selectionErr = s.ClearInvalidMythosSelection(data)
			}
			return nil
		}

		if disabled {
			rec.set("disabled", true)
		} else {
			rec.del("disabled")
		}
		if err := putRecord(data, accountNum, rec); err != nil {
			return err
		}
		data.LastUpdated = timestamp(s)
		if err := s.WriteSequence(data); err != nil {
			return err
		}
		if disabled {
			selectionErr = s.ClearInvalidMythosSelection(data)
		}
		if s.Log != nil {
			s.Log.Infof("%s account %s: %s", Verb, accountNum, email)
		}

		emitLine(printer.Accent(Verb) + " Account-" + accountNum + " (" + email + ").")

		if disabled {
			active := "None"
			if data.ActiveAccountNumber != nil {
				active = strconv.Itoa(*data.ActiveAccountNumber)
			}
			if active == accountNum {
				emitLine(printer.Dimmed("  It is the active account. Existing sessions keep their login. New managed starts cannot use it."))
			}
			// SwitchableAccountNumbers re-reads sequence.json. That read is inside
			// the lock and after the commit above, so it sees the roster this call
			// just wrote — which is exactly the rotation the hint describes.
			if len(s.SwitchableAccountNumbers()) == 0 {
				emitWarning("  No accounts remain in rotation — auto-switch and bare switch have nothing to pick. Re-enable one with tycswap enable <num|email>.")
			}
		} else {
			emitLine(printer.Dimmed("  It is back in the rotation."))
		}
		return nil
	})
	if err != nil || !disabled {
		return err
	}
	return errors.Join(selectionErr, withdrawDisabled(s, &selected, func() bool { return true }, reportWithdrawal))
}

func sequenceFileExists(s *store.Store) bool {
	_, err := os.Stat(s.SequenceFile)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}
