//go:build linux

package autoswitch

import (
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/filelock"
)

// MythosStatePath is the state file with the last Mythos choice made by hand.
func MythosStatePath(root string) string { return StatePath(filepath.Join(root, "mythos")) }

// ForgetAccount drops what the state file at statePath holds of a removed
// account: its entries, of any reason and under whatever number an earlier
// move left them, and a failure count under a number no account has. emailOf
// reads the roster as it is now: an account that has the number since keeps
// its own. With shared, an account left has the same address: an entry under
// another number may be that one's and stays. Where nothing names the account it takes no lock and writes
// nothing. The caller holds no lock: a tick takes the roster lock inside the
// state lock.
func ForgetAccount(statePath, number, email string, shared bool, emailOf func(number string) string) error {
	drop := func(state map[string]any) bool {
		dropped := false
		if active, _ := state["active"].(map[string]any); unassigned(active["number"], emailOf) {
			clearActiveMemory(state)
			dropped = true
		}
		q, _ := state["quarantine"].(map[string]any)
		for num, raw := range q {
			entry, _ := raw.(map[string]any)
			if entry["email"] == email && emailOf(num) != email && (num == number || !shared) || num == number && emailOf(num) == "" {
				delete(q, num)
				dropped = true
			}
		}
		return dropped
	}
	if state, err := loadStateFile(statePath); err != nil || !drop(state) {
		return err
	}
	return filelock.New(stateLockPath(statePath), 0).With(func() error {
		state, err := loadStateFile(statePath)
		if err != nil || !drop(state) {
			return err
		}
		return atomicfile.WriteJSON(statePath, state, atomicfile.Opts{})
	})
}

// unassigned: number is one the roster gives to no account.
func unassigned(number any, emailOf func(number string) string) bool {
	num, _ := number.(string)
	return num != "" && emailOf(num) == ""
}

// ForgetHandChoice ends the Mythos choice made by hand when it names a number
// no account has. The file holds nothing else, and one without a choice reads
// as damaged. The caller holds the roster lock, as a Mythos switch by hand does.
func ForgetHandChoice(root string, emailOf func(number string) string) error {
	path := MythosStatePath(root)
	stale := func() bool { return unassigned(readStateFile(path)["lastSwitchTo"], emailOf) }
	if !stale() {
		return nil
	}
	return filelock.New(stateLockPath(path), 0).With(func() error {
		if !stale() {
			return nil
		}
		return os.Remove(path)
	})
}
