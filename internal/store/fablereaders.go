//go:build linux

package store

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
)

// SessionProcessStores resolves each live session's recorded store scope for
// Fable idleness checks; reporting wires it in init. Unwired, every live
// process counts as unidentified so the Fable store fails closed.
var SessionProcessStores func(root string) func(id string, pid int) (scope string, displaced, found bool)

// FableReaders identifies consumers of an automatically recovered login. A
// Unix native launch replaces its launcher PID; on Windows the launcher
// waits for the child. A reused PID conservatively keeps the login in place.
type FableReaders struct {
	Identity string `json:"identity"`
	PIDs     []int  `json:"pids"`
}

func (r FableReaders) InUse() bool { return slices.ContainsFunc(r.PIDs, procdetect.IsPIDAlive) }

func readerPath(root string) string {
	return filepath.Join(paths.FableScopeDir(root), "recovered-readers.json")
}

func ReadFableReaders(root string) (FableReaders, error) {
	var r FableReaders
	raw, err := os.ReadFile(readerPath(root))
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return r, err
	}
	hash, err := hex.DecodeString(r.Identity)
	if err != nil || len(hash) != 32 || len(r.PIDs) == 0 || slices.ContainsFunc(r.PIDs, func(pid int) bool { return pid <= 1 }) {
		return r, errors.New("invalid recovered Fable session record")
	}
	return r, nil
}

// PinFableReader is called under the native store and credential locks, before
// a new process can receive the selected identity.
func (s *Store) PinFableReader(identity string) error {
	r, err := ReadFableReaders(s.BackupDir())
	if err != nil {
		return err
	}
	if r.Identity != "" && r.Identity != identity {
		return errors.New("the recovered Fable login identity changed")
	}
	r.Identity = identity
	r.PIDs = slices.DeleteFunc(r.PIDs, func(pid int) bool { return !procdetect.IsPIDAlive(pid) })
	if !slices.Contains(r.PIDs, os.Getpid()) {
		r.PIDs = append(r.PIDs, os.Getpid())
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return atomicfile.Write(readerPath(s.BackupDir()), raw, atomicfile.Opts{})
}

// ReleaseFableReader drops pid from the readers of the recovered login
// identity ("" for whichever it is), keeping every other reader, and removes
// the record once no reader is left. Called under the native store and
// credential locks, for a session process that is placed outside the store.
func (s *Store) ReleaseFableReader(pid int, identity string) error {
	r, err := ReadFableReaders(s.BackupDir())
	if err != nil || r.Identity == "" || identity != "" && r.Identity != identity || !slices.Contains(r.PIDs, pid) {
		return err
	}
	r.PIDs = slices.DeleteFunc(r.PIDs, func(p int) bool { return p == pid })
	if len(r.PIDs) == 0 {
		return os.Remove(readerPath(s.BackupDir()))
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return atomicfile.Write(readerPath(s.BackupDir()), raw, atomicfile.Opts{})
}

// ReleaseIdleFableReaders precedes every shared identity change or removal,
// under the native write lock. Unknown registered clients also keep the login.
func (s *Store) ReleaseIdleFableReaders() error {
	r, err := ReadFableReaders(s.BackupDir())
	if err != nil || r.Identity == "" {
		return err
	}
	if r.InUse() {
		return errors.New("the recovered Fable login is in use")
	}
	if err := s.CheckFableIdle(); err != nil {
		return err
	}
	return os.Remove(readerPath(s.BackupDir()))
}

// FableStoreBusy reports whether a live process that may use the Fable store
// is active. Callers check registered readers separately.
func (s *Store) FableStoreBusy() (bool, error) {
	clients, err := s.ForFable().LoginClients()
	return len(clients) > 0, err
}

// LoginClient is a live process that uses a login, with its session's id, ""
// when none is known.
type LoginClient struct {
	PID       int
	SessionID string
	// Unrecorded: no session record says which login the process uses.
	Unrecorded bool
	// IDE: only an IDE lock names the process here.
	IDE bool
}

// LoginClients lists the live processes of the default profile that may use
// s's own login, the Fable store's or the default one: all but those whose
// session record names another login.
func (s *Store) LoginClients() ([]LoginClient, error) {
	pids, err := LiveProfilePIDs(s.DefaultProfileDir())
	if err != nil || len(pids) == 0 {
		return nil, err
	}
	sessions, ides, err := procdetect.GetRunningInstancesErr(s.DefaultProfileDir())
	if err != nil {
		return nil, err
	}
	recorded := func(string, int) (here, elsewhere bool) { return false, false }
	if SessionProcessStores != nil {
		storeFor := SessionProcessStores(s.BackupDir())
		recorded = func(id string, pid int) (here, elsewhere bool) {
			scope, _, ok := storeFor(id, pid)
			digest, independent := strings.CutPrefix(scope, "mythos/")
			here = ok && (s.fable && scope == "fable" || !s.fable && scope == "")
			return here, ok && (independent && len(digest) == 64 || s.fable && scope == "" || !s.fable && scope == "fable")
		}
	}
	var clients []LoginClient
	for _, p := range pids {
		client, uses := LoginClient{PID: p, Unrecorded: true}, true
		for _, session := range sessions {
			if session.PID != p {
				continue
			}
			here, elsewhere := recorded(session.SessionID, p)
			if uses = !elsewhere; uses {
				client.SessionID, client.Unrecorded = session.SessionID, !here
				break
			}
		}
		ide := slices.ContainsFunc(ides, func(ide procdetect.IdeInstance) bool { return ide.PID == p })
		client.IDE = ide && client.SessionID == ""
		if uses || ide {
			clients = append(clients, client)
		}
	}
	return clients, nil
}

func (s *Store) CheckFableIdle() error {
	busy, err := s.FableStoreBusy()
	if err != nil {
		return err
	}
	if busy {
		return errors.New("a Claude process or launch may still use the recovered Fable login")
	}
	return nil
}
