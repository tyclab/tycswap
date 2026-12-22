//go:build linux

package lifecycle

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// refuseLoginsInUse refuses a removal while a session uses one of the
// account's logins, and then while a process may use one: naming each login
// and what frees it. It is remove's own: a session on a Mythos login, which
// follows the identity, stops no move or swap. It stands in for the part of the
// shared guard that asks which account ~/.claude.json names.
func refuseLoginsInUse(s *store.Store, data *store.SequenceData, num, email, org string) error {
	u := loginUse{s: s, num: num, email: email, mythosDir: store.MythosLoginDir(s.BackupDir(), email, org)}
	if err := u.findProcesses(); err != nil {
		return err
	}
	live := len(u.linked)+len(u.unlinked) > 0
	if u.fable = fableLogin(s, data); live {
		u.def = defaultLogin(s, data) // may ask the profile endpoint
	}
	if err := u.findUses(); err != nil {
		return err
	}
	if live && len(u.used) == 0 {
		if err := u.findUnproven(); err != nil {
			return err
		}
	}
	if len(u.used) == 0 {
		return nil
	}
	return cerr.Session("Account-%s (%s) is in use: %s. Nothing was removed. First %s. Then retry tycswap remove %s.",
		num, email, strings.Join(u.used, "; "), strings.Join(u.ways, "; "), num)
}

// sharedLogin is the default login or the Fable store's: whose it is, proven
// by a saved login, a chain record or the profile endpoint, else assumed.
type sharedLogin struct {
	dir, name, way string
	onIt           string // follows the name where the owner is proven
	owners         []string
	proven         bool
	switchable     bool // a switch by hand is not refused for want of a login to save
}

func (l sharedLogin) String() string {
	if l.proven {
		return l.name + l.onIt
	}
	return l.name + ", whose owner is not known,"
}

func (l sharedLogin) isAnothers(num string) bool {
	return l.proven && !slices.Contains(l.owners, num)
}

func (l *sharedLogin) settle(live store.LiveSlot) {
	l.owners = []string{live.Slot}
	l.proven = slices.Contains([]string{store.SourceBackup, store.SourceChain, store.SourceProfile}, live.Source)
}

// defaultLogin is the live default login. Its owner is the account a switch
// backs it up for. Where ~/.claude.json names no managed account a switch knows
// none, and the saved logins and the chain record are asked. An assumed owner
// has the active account beside it, unless the profile holds no login. A switch
// is refused under a session while no account can be read from the file, and
// where the profile holds no readable login. An account with a base URL keeps
// none there: its sessions run on the default profile all the same.
func defaultLogin(s *store.Store, data *store.SequenceData) sharedLogin {
	l := sharedLogin{dir: s.DefaultProfileDir(), name: "the default login", way: "end what uses it"}
	live := s.ResolveOwnerSlot(data)
	creds, err := s.Creds.ReadActive()
	if live.Slot == "" && err == nil {
		live = s.LocalCredentialSlot(data, creds)
	}
	l.settle(live)
	_, _, named := s.GetCurrentAccount()
	l.switchable = named && err == nil && (creds != "" || store.BaseURLFrom(data, live.Slot) != "")
	if l.switchable {
		l.way = "switch the default login to another account (tycswap switch N) or " + l.way
	}
	if !l.proven && data.ActiveAccountNumber != nil {
		active := strconv.Itoa(*data.ActiveAccountNumber)
		if creds != "" || err != nil || store.BaseURLFrom(data, active) != "" {
			l.owners = append(l.owners, active)
		}
	}
	return l
}

// fableLogin is the Fable store's login; a store that holds none has no known
// owner. A switch of a recovered one is refused while its readers are recorded.
func fableLogin(s *store.Store, data *store.SequenceData) sharedLogin {
	l := sharedLogin{dir: paths.FableStoreDir(s.BackupDir()), name: "the Fable store", onIt: ", which is on it,", way: "end what uses it"}
	if readers, err := store.ReadFableReaders(s.BackupDir()); err == nil && readers.Identity == "" {
		l.way = "switch the Fable store to another account (tycswap switch --store fable N) or " + l.way
	}
	l.settle(s.ForFable().ResolveOwnerSlot(data))
	return l
}

// loginUse collects what uses the logins of the account a removal names.
type loginUse struct {
	s                     *store.Store
	num, email, mythosDir string
	def, fable            sharedLogin
	linked                map[int]bool // processes with a live link of their own
	// listed may use the default login by their session records; unlinked are all
	// processes of the default profile without a link of their own.
	listed, unlinked []store.LoginClient
	used, ways       []string
}

func (u *loginUse) findProcesses() error {
	var err error
	if u.linked, err = reporting.LinkedProcesses(u.s.BackupDir(), u.s.DefaultProfileDir()); err != nil {
		return err
	}
	if u.listed, err = u.s.LoginClients(); err != nil {
		return err
	}
	u.listed = slices.DeleteFunc(u.listed, func(c store.LoginClient) bool { return c.IDE })
	sessions, err := procdetect.ListSessionsErr(u.s.DefaultProfileDir())
	for _, session := range sessions {
		u.unlinked = addClients(u.unlinked, []store.LoginClient{{PID: session.PID, SessionID: session.SessionID}})
	}
	u.unlinked = addClients(u.unlinked, u.listed)
	u.unlinked = slices.DeleteFunc(u.unlinked, func(c store.LoginClient) bool { return u.linked[c.PID] })
	return err
}

func (u *loginUse) note(login, who, way string) {
	u.used, u.ways = append(u.used, login+" by "+who), append(u.ways, way)
}

// findUses notes what links, session records and the readers of a recovered
// Fable store say uses a login of the account.
func (u *loginUse) findUses() error {
	// add notes who uses the login in dir: the processes linked to it, the known
	// ones, and of the listed ones those without a link of their own. An IDE is
	// no session.
	add := func(dir, name, way string, known, listed []store.LoginClient) error {
		clients, err := reporting.SessionsOnLogin(u.s.BackupDir(), dir)
		clients = addClients(clients, known)
		for _, c := range listed {
			if !c.IDE && (!u.linked[c.PID] || indexPID(clients, c.PID) >= 0) {
				clients = addClients(clients, []store.LoginClient{c})
			}
		}
		if len(clients) > 0 {
			u.note(name, clientNames(clients), way)
		}
		return err
	}
	if slices.Contains(u.def.owners, u.num) {
		if err := add(u.def.dir, u.def.String(), u.def.way, nil, u.listed); err != nil {
			return err
		}
	}
	if slices.Contains(u.fable.owners, u.num) {
		listed, err := u.s.ForFable().LoginClients()
		if err != nil {
			return err
		}
		readers, err := fableReaders(u.s.BackupDir())
		if err != nil {
			return err
		}
		if err := add(u.fable.dir, u.fable.String(), u.fable.way, readers, listed); err != nil {
			return err
		}
	}
	listed, err := recordedClients(u.s, "mythos/"+filepath.Base(u.mythosDir))
	if err != nil {
		return err
	}
	return add(u.mythosDir, "its Mythos login", "end the sessions on its Mythos login or move them (tycswap use)", nil, listed)
}

// findUnproven notes what may use a login of the account while ~/.claude.json
// names its address or no account can be read from it. Only a live link of its
// own proves which login a process is on: a session record names no process.
func (u *loginUse) findUnproven() error {
	named, _, ok := u.s.GetCurrentAccount()
	if ok && named != u.email {
		return nil
	}
	for _, login := range []sharedLogin{u.def, u.fable} {
		if login.proven {
			continue
		}
		clients, err := reporting.SessionsOnLogin(u.s.BackupDir(), login.dir)
		if err != nil {
			return err
		}
		if len(clients) > 0 {
			u.note(login.String(), clientNames(clients), login.way)
		}
	}
	_, err := os.Stat(filepath.Join(u.mythosDir, ccfile.CredentialsFileName))
	if u.def.isAnothers(u.num) && u.fable.isAnothers(u.num) && os.IsNotExist(err) {
		return nil
	}
	var names []string
	for _, c := range u.unlinked {
		name := fmt.Sprintf("process %d", c.PID)
		if c.SessionID != "" {
			name += " (session " + c.SessionID + ")"
		}
		names = append(names, name+", which has no link of its own and may use it")
	}
	if len(names) > 0 {
		way := "end what may use it"
		if u.def.switchable {
			way += " or, if that uses another account, switch the default login (tycswap switch N), so that ~/.claude.json names another account"
		}
		u.note("one of its logins", strings.Join(names, ", "), way)
	}
	return nil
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
