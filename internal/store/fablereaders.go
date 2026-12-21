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
	"github.com/tyclab/tycswap/internal/autoswitch"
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

// FableStoreBusy reports whether a Fable start hold or a live process that
// may use the Fable store is active. Callers check registered readers separately.
func (s *Store) FableStoreBusy() (bool, error) {
	statePath := filepath.Join(paths.FableScopeDir(s.BackupDir()), "autoswitch_state.json")
	if held, err := autoswitch.StartHeld(statePath, s.Clk.Now()); held || err != nil {
		return held, err
	}
	pids, err := LiveProfilePIDs(s.DefaultProfileDir())
	if err != nil || len(pids) == 0 {
		return false, err
	}
	if SessionProcessStores == nil {
		return true, nil
	}
	sessions, ides, err := procdetect.GetRunningInstancesErr(s.DefaultProfileDir())
	if err != nil || len(ides) != 0 {
		return true, err
	}
	storeFor := SessionProcessStores(s.BackupDir())
	for _, p := range pids {
		identified := false
		for _, session := range sessions {
			if session.PID != p {
				continue
			}
			scope, _, ok := storeFor(session.SessionID, session.PID)
			digest, independent := strings.CutPrefix(scope, "mythos/")
			if !ok || scope != "" && (!independent || len(digest) != 64) {
				return true, nil
			}
			identified = true
		}
		if !identified {
			return true, nil
		}
	}
	return false, nil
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
