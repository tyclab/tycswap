//go:build linux

package lifecycle

import (
	"fmt"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// forgetAccount clears a removed account from the files the roster lock does
// not guard, once the removal has let go of it: a tick takes the roster lock
// inside the state lock. Each part holds its own lock only.
func forgetAccount(s *store.Store, num, email, org string) {
	reportLeft(s, num, email, "its usage row", s.Usage.ForgetAccount(usage.Identity{Email: email, OrgUUID: org}))
	emailOf := s.Fresh().AccountEmail
	reportLeft(s, num, email, "its entry in the default login's auto-switch state", autoswitch.ForgetAccount(s.StatePath(), num, email, emailOf))
	reportLeft(s, num, email, "its entry in the Fable store's auto-switch state", autoswitch.ForgetAccount(s.ForFable().StatePath(), num, email, emailOf))
	reportLeft(s, num, email, "its place as the parked Fable store's ready account", unreadyAccount(s, store.AccountIdentityDigest(email, org)))
}

// reportLeft says on the command and in the log what a failed part of the
// cleanup left; the account stays removed and the other parts run.
func reportLeft(s *store.Store, num, email, what string, err error) {
	if err == nil {
		return
	}
	msg := fmt.Sprintf("Account-%s (%s) is removed, but %s stays: %v", num, email, what, err)
	emitWarning("Warning: " + msg)
	logWarningf(s, "%s", msg)
}

// unreadyAccount leaves a parked Fable store parked with no account ready
// when the ready one is identity's.
func unreadyAccount(s *store.Store, identity string) error {
	ready := func() (bool, error) {
		p, err := store.ReadFableParking(s.BackupDir())
		return p != nil && p.Identity == identity, err
	}
	if is, err := ready(); err != nil || !is {
		return err
	}
	return autoswitch.HandSwitch(s.ForFable().StatePath(), s.Clk, nil, func() (string, error) {
		if is, err := ready(); err != nil || !is {
			return "", err
		}
		return "", s.WriteFableParking(store.FableParking{})
	})
}
