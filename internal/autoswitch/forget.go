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
// account: its failure count and its entries, one of any reason and under
// whatever number an earlier move left it. emailOf reads the roster as it is
// now: an account that has the number since keeps its own. Where nothing names
// the account it takes no lock and writes nothing. The caller holds no lock: a
// tick takes the roster lock inside the state lock.
func ForgetAccount(statePath, number, email string, emailOf func(number string) string) error {
	drop := func(state map[string]any) bool {
		gone := emailOf(number) != email
		dropped := false
		if active, _ := state["active"].(map[string]any); gone && active["number"] == number {
			clearActiveMemory(state)
			dropped = true
		}
		q, _ := state["quarantine"].(map[string]any)
		for num, raw := range q {
			entry, _ := raw.(map[string]any)
			if entry["email"] == email && emailOf(num) != email || num == number && emailOf(num) == "" {
				delete(q, num)
				dropped = true
			}
		}
		return dropped
	}
	if !drop(readStateFile(statePath)) {
		return nil
	}
	return filelock.New(stateLockPath(statePath), 0).With(func() error {
		state := readStateFile(statePath)
		if !drop(state) {
			return nil
		}
		return atomicfile.WriteJSON(statePath, state, atomicfile.Opts{})
	})
}

// ForgetHandChoice ends the Mythos choice made by hand when it names number.
// The file holds nothing else, and one without a choice reads as damaged. The
// caller holds the roster lock, as a Mythos switch by hand does.
func ForgetHandChoice(root, number string) error {
	path := MythosStatePath(root)
	names := func() bool { return readStateFile(path)["lastSwitchTo"] == number }
	if !names() {
		return nil
	}
	return filelock.New(stateLockPath(path), 0).With(func() error {
		if !names() {
			return nil
		}
		return os.Remove(path)
	})
}
