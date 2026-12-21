//go:build linux

package store

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/groups"
)

func (s *Store) DefaultProfileDir() string {
	if s.defaultProfileDir != "" {
		return s.defaultProfileDir
	}
	return filepath.Join(s.Home, ".claude")
}

func (s *Store) DefaultProfileUnpinned() bool { return s.defaultUnpinned }

func (s *Store) DefaultConfigPath() string {
	legacy := filepath.Join(s.DefaultProfileDir(), ".config.json")
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	if !s.DefaultProfileUnpinned() {
		return filepath.Join(s.DefaultProfileDir(), ".claude.json")
	}
	return filepath.Join(s.Home, ".claude.json")
}

func (s *Store) ReadDefaultCredentials() (string, error) {
	data, err := os.ReadFile(filepath.Join(s.DefaultProfileDir(), ".credentials.json"))
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(data), err
}

func (s *Store) writeDefaultCredentials(value string) error {
	path := filepath.Join(s.DefaultProfileDir(), ".credentials.json")
	if value == "" {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return atomicfile.Write(path, []byte(value), atomicfile.Opts{})
}

func (s *Store) ClearDefaultForGroup(journal *groups.Journal) error {
	if !journal.DefaultHandoff {
		return nil
	}
	pids, err := profilePIDs(s.DefaultProfileDir())
	if err != nil || len(pids) > 0 {
		return fmt.Errorf("default Claude sessions are running; the default-to-group handoff is held")
	}
	config, err := ccfile.ReadGlobalConfigStrict(s.DefaultConfigPath())
	if err != nil {
		return err
	}
	if config == nil {
		config = map[string]any{}
	}
	moved, err := s.defaultMovedFrom(journal)
	if err != nil {
		return err
	}
	if moved {
		return fmt.Errorf("the default login changed during group handoff; both credential claims remain held")
	}
	current, err := s.ReadDefaultCredentials()
	if err != nil {
		return err
	}
	if current != "" && !ccfile.SeatWideOnly(current) && fingerprintOf(current) != fingerprintOf(journal.DefaultCredential.Text) {
		return fmt.Errorf("the default credential changed during group handoff; both claims remain held")
	}
	remainder, _ := ccfile.SeatWidePart(journal.DefaultCredential.Text)
	if err := s.writeDefaultCredentials(remainder); err != nil {
		return err
	}
	delete(config, "oauthAccount")
	return writeDefaultConfig(s.DefaultConfigPath(), config)
}

func (s *Store) restoreDefaultHandoff(journal *groups.Journal) error {
	if !journal.DefaultHandoff {
		return nil
	}
	pids, err := profilePIDs(s.DefaultProfileDir())
	if err != nil || len(pids) > 0 {
		return fmt.Errorf("default Claude sessions are running; account claims remain held until handoff recovery can be verified")
	}
	moved, err := s.defaultMovedFrom(journal)
	if err != nil {
		return err
	}
	if moved {
		return fmt.Errorf("default identity changed; account claims remain held")
	}
	current, err := s.ReadDefaultCredentials()
	if err != nil {
		return err
	}
	if current != "" && !ccfile.SeatWideOnly(current) && fingerprintOf(current) != fingerprintOf(journal.DefaultCredential.Text) {
		return fmt.Errorf("default credential changed; account claims remain held until its current lineage is verified")
	}
	if err := s.writeDefaultCredentials(journal.DefaultCredential.Text); err != nil {
		return err
	}
	return restoreDefaultConfig(s.DefaultConfigPath(), journal.DefaultConfig)
}

// defaultMovedFrom: the default config names a login that, read with the
// credential the handoff took, is not the target's. A config
// without an identity has moved nowhere.
func (s *Store) defaultMovedFrom(journal *groups.Journal) (bool, error) {
	email, org, ok := ccfile.ReadOAuthIdentityFrom(s.DefaultConfigPath())
	if !ok {
		return false, nil
	}
	data, err := s.classifiedRoster()
	if err != nil {
		return false, err
	}
	creds := journal.DefaultCredential.Text
	return s.liveSlotFor(data, email, org, true, func() string { return creds }).Slot != journal.Target.Number, nil
}

func writeDefaultConfig(path string, value any) error {
	parentMode := os.FileMode(0o700)
	if info, err := os.Stat(filepath.Dir(path)); err == nil {
		parentMode = info.Mode().Perm()
	}
	return atomicfile.WriteJSON(path, value, atomicfile.Opts{DirMode: parentMode})
}

func restoreDefaultConfig(path string, snapshot groups.Snapshot) error {
	if !snapshot.Exists {
		return removeGroupFile(path)
	}
	parentMode := os.FileMode(0o700)
	if info, err := os.Stat(filepath.Dir(path)); err == nil {
		parentMode = info.Mode().Perm()
	}
	return atomicfile.Write(path, []byte(snapshot.Text), atomicfile.Opts{DirMode: parentMode})
}
