//go:build linux

package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// disablingFacade is the switcher the dashboard and the TUI drive: its
// disable is the command's, the sessions on the Mythos login included.
type disablingFacade struct {
	*core.Switcher
	actor string
}

func (f disablingFacade) SetAccountDisabled(id string, disabled bool) error {
	return setAccountDisabled(f.Switcher, id, disabled, f.actor)
}

// setAccountDisabled is every surface's disable and enable of account id. A
// disable moves its logins (lifecycle.SetAccountDisabled) and then, also when
// one of those could not move, the Mythos sessions on its Mythos login.
func setAccountDisabled(sw *core.Switcher, id string, disabled bool, actor string) error {
	var account groups.Account
	if data, err := sw.SequenceForUpdate(); disabled && err == nil {
		if num, email, org, err := sw.ResolveAccountFrom(data, id); err == nil {
			account = groups.Account{Number: num, Email: email, OrgUUID: org}
		}
	}
	err := sw.SetAccountDisabled(id, disabled)
	if account.Number == "" || !sw.IsAccountDisabled(account.Number) {
		return err
	}
	return errors.Join(err, leaveMythosLogin(sw, account, actor))
}

// leaveMythosLogin moves the linked Mythos sessions off a disabled account's
// Mythos login to the one the Mythos run would choose, whatever auto-switch
// and a hold say, and tells what became of the sessions on it.
func leaveMythosLogin(sw *core.Switcher, account groups.Account, actor string) error {
	root := sw.BackupDir()
	if _, err := os.Lstat(filepath.Join(root, "links")); os.IsNotExist(err) {
		return nil
	}
	links, err := reporting.LinkedSessions(root)
	if err != nil {
		return fmt.Errorf("Account-%s is disabled, but its sessions could not be read: %w", account.Number, err)
	}
	set, err := loadStartSettings(root)
	if err != nil {
		return err
	}
	dir := store.MythosLoginDir(root, account.Email, account.OrgUUID)
	var pending []error
	var stay, others int
	moved, targets := map[string]int{}, []string{}
	for _, link := range links {
		if link.Target != dir {
			continue
		}
		if !wantsMythosLogin(link) {
			others++
			continue
		}
		target, stays := "", false
		err := reporting.MoveSessionLink(sw.Store, actor+" (disable)", link.ID, filepath.Join(root, "links", link.Token), true, func(view *store.Store, current *reporting.SessionLink) error {
			target, stays = "", false
			data, err := view.SequenceForUpdate()
			if err != nil {
				return err
			}
			if current.Target != dir || !wantsMythosLogin(*current) || !store.DisabledFrom(data, view.FindAccountSlot(data, account.Email, account.OrgUUID)) {
				return nil
			}
			selected, err := store.SelectedMythosDigest(root)
			if err != nil {
				return err
			}
			next, err := chooseMythosLogin(view, mythosFamily, mythosLoginRequest{source: dir, selected: selected}, set)
			if errors.Is(err, errNoMythosLogin) || errors.Is(err, errNoMythosQuota) || err == nil && (next.dir == "" || next.allocation != "") {
				stays = true
				return nil
			}
			if err != nil {
				return err
			}
			if err := rememberMythosPlacement(view, next); err != nil {
				return err
			}
			target, current.Target, current.Placed = next.number, next.dir, true
			return nil
		})
		switch {
		case err != nil:
			pending = append(pending, fmt.Errorf("session %s: %w", link.ID, err))
		case stays:
			stay++
		case target != "":
			if moved[target] == 0 {
				targets = append(targets, target)
			}
			moved[target]++
		}
	}
	for _, num := range targets {
		lifecycle.ReportLeft(fmt.Sprintf("%s moved to the Mythos login of Account-%s", plural(moved[num], "Mythos session"), num))
	}
	if stay > 0 {
		lifecycle.ReportStillInUse(sw.Store, account.Number, plural(stay, "Mythos session"), "no Mythos login has room", true)
	}
	if others > 0 {
		lifecycle.ReportStillInUse(sw.Store, account.Number, plural(others, "other session")+" on its Mythos login", "only Mythos sessions move off it", false)
	}
	if err := errors.Join(pending...); err != nil {
		return fmt.Errorf("Account-%s is disabled. Session moves pending: %w", account.Number, err)
	}
	return nil
}
