//go:build linux

package cli

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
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
// one of those could not move, the sessions on its Mythos login.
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

// leaveMythosLogin moves the linked sessions off a disabled account's Mythos
// login, whatever auto-switch and a hold say, and tells what became of them.
func leaveMythosLogin(sw *core.Switcher, account groups.Account, actor string) error {
	root := sw.BackupDir()
	if _, err := os.Lstat(filepath.Join(root, "links")); os.IsNotExist(err) {
		return nil
	}
	dir := store.MythosLoginDir(root, account.Email, account.OrgUUID)
	disabled := func(view *store.Store, data *store.SequenceData) bool {
		return store.DisabledFrom(data, view.FindAccountSlot(data, account.Email, account.OrgUUID))
	}
	// Only a Mythos session's choice reads the settings.
	set := sync.OnceValues(func() (settings.AutoSwitchSettings, error) { return loadStartSettings(root) })
	links, err := reporting.LinkedSessions(root)
	var pending []error
	if err != nil {
		pending = append(pending, fmt.Errorf("their records could not be read: %w", err))
	}
	moved, stayed := map[[2]string]int{}, map[[2]string]int{}
	named := map[string]bool{}
	waitEnd := cclock.RefreshWaitEnd()
	for _, link := range links {
		if link.Target != dir {
			continue
		}
		named[link.Token] = true
		var left sessionLeft
		decide := func(view *store.Store, current *reporting.SessionLink) error {
			left = sessionLeft{}
			data, err := view.SequenceForUpdate()
			if err != nil {
				return err
			}
			if current.Target != dir || !disabled(view, data) {
				return nil
			}
			if wantsMythosLogin(*current) {
				left, err = leaveForMythos(view, current, set)
			} else {
				left, err = leaveForPlacement(view, current)
			}
			return err
		}
		path := filepath.Join(root, "links", link.Token)
		if time.Now().Before(waitEnd) {
			err = reporting.MoveSessionLinkUntil(sw.Store, actor+" (disable)", link.ID, path, waitEnd, decide)
		} else {
			err = reporting.MoveSessionLink(sw.Store, actor+" (disable)", link.ID, path, false, decide)
		}
		switch {
		case err != nil:
			pending = append(pending, fmt.Errorf("session %s: %w", link.ID, err))
		case left.stays != "":
			stayed[[2]string{left.session, left.stays}]++
		case left.to != "":
			moved[[2]string{left.session, left.to}]++
		}
	}
	// The row counts the live links, also one without a usable record.
	tokens, err := reporting.LinksOnLogin(root, dir)
	if err != nil {
		pending = append(pending, err)
	}
	if data, err := sw.SequenceForUpdate(); err == nil && disabled(sw.Store, data) {
		for _, token := range tokens {
			if !named[token] {
				stayed[[2]string{"session", "no usable session record"}]++
			}
		}
	}
	for _, k := range sortedPairs(moved) {
		lifecycle.ReportLeft(plural(moved[k], k[0]) + " moved to the " + k[1])
	}
	for _, k := range sortedPairs(stayed) {
		lifecycle.ReportStillInUse(sw.Store, account.Number, plural(stayed[k], k[0]), k[1], true)
	}
	if err := errors.Join(pending...); err != nil {
		return fmt.Errorf("Account-%s is disabled. Session moves pending: %w", account.Number, err)
	}
	return nil
}

// sessionLeft is what became of a session on a disabled account's Mythos
// login: the login it moved to, or why it stays; neither when it had left.
type sessionLeft struct{ session, to, stays string }

func sortedPairs(m map[[2]string]int) [][2]string {
	return slices.SortedFunc(maps.Keys(m), func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
}

// leaveForMythos moves a Mythos session to the login the Mythos run would
// choose, else to the best one not allocated away from Mythos. It becomes the
// one in use.
func leaveForMythos(view *store.Store, link *reporting.SessionLink, load func() (settings.AutoSwitchSettings, error)) (sessionLeft, error) {
	left := sessionLeft{session: "Mythos session"}
	set, err := load()
	if err != nil {
		return left, err
	}
	selected, err := store.SelectedMythosDigest(view.BackupDir())
	if err != nil {
		return left, err
	}
	next, err := chooseMythosLogin(view, mythosFamily, mythosLoginRequest{source: link.Target, selected: selected}, set)
	if err == nil && next.allocation != "" {
		// The login in use comes first whatever its allocation; another may
		// need no question.
		next, err = chooseMythosLogin(view, mythosFamily, mythosLoginRequest{source: link.Target}, set)
	}
	if errors.Is(err, errNoMythosLogin) || errors.Is(err, errNoMythosQuota) || err == nil && (next.dir == "" || next.allocation != "") {
		left.stays = "no Mythos login has room"
		return left, nil
	}
	if err != nil {
		return left, err
	}
	if err := rememberMythosPlacement(view, next); err != nil {
		return left, err
	}
	link.Target, link.Placed = next.dir, true
	left.to = "Mythos login of Account-" + next.number
	return left, nil
}

// leaveForPlacement moves a session of another model to the login its
// placement names, while that is known to have room. It asks nothing: a login
// allocated to other models keeps the session where it is.
func leaveForPlacement(view *store.Store, link *reporting.SessionLink) (sessionLeft, error) {
	left := sessionLeft{session: "session"}
	if link.Family != "" {
		left.session = strings.ToUpper(link.Family[:1]) + link.Family[1:] + " session"
	}
	wanted, model := reporting.SessionLoginForFamily(link.Family), link.Family
	if link.Wanted != "" && link.Wanted != wanted {
		wanted, model = link.Wanted, link.Wanted
	}
	place := placementFor(view, false)
	place.knownRoom = true
	next, _, err := sessionDestination(place, link, wanted, model, false)
	switch {
	case cerr.TypeName(err) == string(cerr.KindValidation):
		left.stays = "no login can take over: " + err.Error()
		return left, nil
	case err != nil:
		return left, err
	case next.allocation != "":
		left.stays = "no login can take over: Account-" + next.number + " is allocated to " + next.allocation
		return left, nil
	}
	link.Target, link.Placed, link.Question, link.ResumeMythos = next.dir, true, "", ""
	left.to = "default login of Account-" + next.number
	if next.dir == paths.FableStoreDir(view.BackupDir()) {
		left.to = "Fable login of Account-" + next.number
	} else {
		// Placed elsewhere, the launch leaves the recovered Fable login.
		link.FableAdmission = ""
	}
	return left, nil
}
