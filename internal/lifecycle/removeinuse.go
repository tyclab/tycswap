//go:build linux

package lifecycle

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// refuseLoginsInUse refuses a removal while a session uses the account's
// default login, the Fable store on it or its Mythos login, naming each. It is
// remove's own: a session on a Mythos login, which follows the identity, stops
// no move or swap. remove asks it before the shared guard, which takes a Fable
// session for one of the default profile.
func refuseLoginsInUse(s *store.Store, data *store.SequenceData, num, email, org string) error {
	var used []string
	note := func(login string, clients []store.LoginClient) {
		if len(clients) > 0 {
			used = append(used, login+" by "+clientNames(clients))
		}
	}
	clients, err := storeClients(s, s.DefaultProfileDir())
	if err != nil {
		return err
	}
	if len(clients) > 0 && s.ResolveOwnerSlot(data).Slot == num {
		note("the default login", clients)
	}
	if ownsFableLogin(s, num) {
		if clients, err = fableClients(s); err != nil {
			return err
		}
		note("the Fable store, which is on it,", clients)
	}
	if clients, err = reporting.SessionsOnLogin(s.BackupDir(), store.MythosLoginDir(s.BackupDir(), email, org)); err != nil {
		return err
	}
	note("its Mythos login", clients)
	if len(used) == 0 {
		return nil
	}
	return cerr.Session("Account-%s (%s) is in use: %s. Nothing was removed. End what uses it first, then retry --remove-account.",
		num, email, strings.Join(used, "; "))
}

// storeClients are the processes that may use scope's login, which is in dir:
// those of the default profile, and the launches on it that have not
// registered there yet.
func storeClients(scope *store.Store, dir string) ([]store.LoginClient, error) {
	clients, err := scope.LoginClients()
	if err != nil {
		return nil, err
	}
	linked, err := reporting.SessionsOnLogin(scope.BackupDir(), dir)
	return addClients(clients, linked), err
}

// fableClients adds the live readers of a recovered login.
func fableClients(s *store.Store) ([]store.LoginClient, error) {
	clients, err := storeClients(s.ForFable(), paths.FableStoreDir(s.BackupDir()))
	if err != nil {
		return nil, err
	}
	readers, err := store.ReadFableReaders(s.BackupDir())
	for _, pid := range readers.PIDs {
		if procdetect.IsPIDAlive(pid) {
			clients = addClients(clients, []store.LoginClient{{PID: pid}})
		}
	}
	return clients, err
}

func addClients(clients, more []store.LoginClient) []store.LoginClient {
	for _, c := range more {
		if !slices.ContainsFunc(clients, func(known store.LoginClient) bool { return known.PID == c.PID }) {
			clients = append(clients, c)
		}
	}
	return clients
}

func clientNames(clients []store.LoginClient) string {
	slices.SortFunc(clients, func(a, b store.LoginClient) int { return cmp.Compare(a.PID, b.PID) })
	names := make([]string, len(clients))
	for i, c := range clients {
		if names[i] = "session " + c.SessionID; c.SessionID == "" {
			names[i] = fmt.Sprintf("process %d", c.PID)
		}
	}
	return strings.Join(names, ", ")
}
