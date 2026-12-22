//go:build linux

package lifecycle

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// refuseLoginsInUse refuses a removal while a session uses the account's
// default login, the Fable store on it or its Mythos login, naming each and
// what frees it. It is remove's own: a session on a Mythos login, which
// follows the identity, stops no move or swap. remove asks it before the
// shared guard, which takes a Fable session for one of the default profile.
func refuseLoginsInUse(s *store.Store, data *store.SequenceData, num, email, org string) error {
	root := s.BackupDir()
	linked, err := reporting.LinkedProcesses(root)
	if err != nil {
		return err
	}
	// users are who uses the login in dir: the processes linked to it, the
	// known ones, and of the listed ones those without a link of their own. An
	// IDE is no session.
	users := func(dir string, known, listed []store.LoginClient) ([]store.LoginClient, error) {
		clients, err := reporting.SessionsOnLogin(root, dir)
		clients = addClients(clients, known)
		for _, c := range listed {
			if !c.IDE && (!linked[c.PID] || indexPID(clients, c.PID) >= 0) {
				clients = addClients(clients, []store.LoginClient{c})
			}
		}
		return clients, err
	}
	var used, ways []string
	note := func(login string, clients []store.LoginClient, way string) {
		if len(clients) > 0 {
			used, ways = append(used, login+" by "+clientNames(clients)), append(ways, way)
		}
	}

	listed, err := s.LoginClients()
	if err != nil {
		return err
	}
	clients, err := users(s.DefaultProfileDir(), nil, listed)
	if err != nil {
		return err
	}
	if len(clients) > 0 && defaultLoginOwner(s, data) == num {
		note("the default login", clients, "switch the default login to another account (tycswap switch N) or end what uses it")
	}
	if ownsFableLogin(s, num) {
		if listed, err = s.ForFable().LoginClients(); err != nil {
			return err
		}
		readers, err := fableReaders(root)
		if err != nil {
			return err
		}
		if clients, err = users(paths.FableStoreDir(root), readers, listed); err != nil {
			return err
		}
		note("the Fable store, which is on it,", clients, "switch the Fable store to another account (tycswap switch --store fable N) or end what uses it")
	}
	dir := store.MythosLoginDir(root, email, org)
	if listed, err = recordedClients(s, "mythos/"+filepath.Base(dir)); err != nil {
		return err
	}
	if clients, err = users(dir, nil, listed); err != nil {
		return err
	}
	note("its Mythos login", clients, "end the sessions on its Mythos login or move them (tycswap use)")
	if len(used) == 0 {
		return nil
	}
	return cerr.Session("Account-%s (%s) is in use: %s. Nothing was removed. First %s. Then retry tycswap remove %s.",
		num, email, strings.Join(used, "; "), strings.Join(ways, "; "), num)
}

// defaultLoginOwner is the account a switch backs the live default login up
// for. Where ~/.claude.json names no managed account a switch knows none; the
// login is then the account's whose saved login or chain record matches it,
// else the active one's.
func defaultLoginOwner(s *store.Store, data *store.SequenceData) string {
	if slot := s.ResolveOwnerSlot(data).Slot; slot != "" {
		return slot
	}
	if live, err := s.Creds.ReadActive(); err == nil {
		if slot := s.LocalCredentialSlot(data, live).Slot; slot != "" {
			return slot
		}
	}
	if data.ActiveAccountNumber == nil {
		return ""
	}
	return strconv.Itoa(*data.ActiveAccountNumber)
}

// recordedClients are the live sessions of the default profile whose session
// record names scope.
func recordedClients(s *store.Store, scope string) ([]store.LoginClient, error) {
	sessions, err := procdetect.ListSessionsErr(s.DefaultProfileDir())
	storeOf := reporting.SessionProcessStores(s.BackupDir())
	var clients []store.LoginClient
	for _, session := range sessions {
		if on, _, ok := storeOf(session.SessionID, session.PID); ok && on == scope {
			clients = append(clients, store.LoginClient{PID: session.PID, SessionID: session.SessionID})
		}
	}
	return clients, err
}

// fableReaders are the live readers of a recovered Fable login.
func fableReaders(root string) ([]store.LoginClient, error) {
	readers, err := store.ReadFableReaders(root)
	var clients []store.LoginClient
	for _, pid := range readers.PIDs {
		if procdetect.IsPIDAlive(pid) {
			clients = append(clients, store.LoginClient{PID: pid})
		}
	}
	return clients, err
}

func indexPID(clients []store.LoginClient, pid int) int {
	return slices.IndexFunc(clients, func(c store.LoginClient) bool { return c.PID == pid })
}

// addClients adds the processes clients lacks; of one it has it takes the
// session's id only.
func addClients(clients, more []store.LoginClient) []store.LoginClient {
	for _, c := range more {
		if i := indexPID(clients, c.PID); i < 0 {
			clients = append(clients, c)
		} else if clients[i].SessionID == "" {
			clients[i].SessionID = c.SessionID
		}
	}
	return clients
}

// clientNames names each process, last those that only may use the login.
func clientNames(clients []store.LoginClient) string {
	var known, unsure []string
	slices.SortFunc(clients, func(a, b store.LoginClient) int { return cmp.Compare(a.PID, b.PID) })
	for _, c := range clients {
		switch {
		case c.Unrecorded:
			unsure = append(unsure, fmt.Sprintf("process %d, which has no session record and may use it", c.PID))
		case c.SessionID == "":
			known = append(known, fmt.Sprintf("process %d", c.PID))
		default:
			known = append(known, "session "+c.SessionID)
		}
	}
	return strings.Join(append(known, unsure...), ", ")
}
