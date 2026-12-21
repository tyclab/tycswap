//go:build linux

package lifecycle

import (
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/store"
)

func AddMythosLogin(s *store.Store, src AddSource, slot *int) (string, error) {
	added, err := StoreLogin(s, LoginRequest{Lineage: LineageMythos, Src: src, Slot: slot})
	return added.Number, err
}

// writeMythosLogin is the Mythos lineage's writer, after StoreLogin's
// opening: under the store lock, with the account checked again on the
// roster read there, it writes the login into the account's Mythos login
// directory under that directory's Claude Code locks.
func writeMythosLogin(s *store.Store, login openedLogin, slot *int) (string, error) {
	var num string
	err := s.WithRosterLocked(func(data *store.SequenceData) error {
		var err error
		if num, err = loginSlot(s, data, LineageMythos, login.email, login.org, slot, false); err != nil {
			return err
		}
		dir := store.MythosLoginDir(s.BackupDir(), login.email, login.org)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return withMythosCredential(s, dir, func(path string) error {
			previous, err := os.ReadFile(path)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			updated, err := ccfile.SpliceCredentials(login.creds, string(previous))
			if err != nil {
				return err
			}
			return atomicfile.Write(path, []byte(updated), atomicfile.Opts{})
		})
	})
	if err == nil {
		// A new login writes no roster; statusline.json names it now.
		s.PublishStatusline()
	}
	return num, err
}

func withMythosCredential(s *store.Store, dir string, change func(string) error) error {
	refresh, err := cclock.AcquireProfileCredentials(dir, 0, s.Clk)
	if err != nil {
		return err
	}
	defer refresh.Release()
	write, err := cclock.AcquireProfileStorageWrite(dir, 0, s.Clk)
	if err != nil {
		return err
	}
	defer write.Release()
	return change(filepath.Join(dir, ccfile.CredentialsFileName))
}

func deleteMythosLogin(s *store.Store, email, org string) error {
	dir := store.MythosLoginDir(s.BackupDir(), email, org)
	if _, err := os.Stat(filepath.Join(dir, ccfile.CredentialsFileName)); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return withMythosCredential(s, dir, os.Remove)
}
