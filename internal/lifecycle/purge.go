package lifecycle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	agyauth "github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/cerr"
	codexauth "github.com/tyclab/tycswap/internal/codex/authfile"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/storenames"
)

const securityService = keychain.BackupService

func Purge(s *store.Store) error {
	backupDir := s.BackupDir()
	profiles, err := purgeProfiles(backupDir)
	if err != nil {
		return err
	}
	if err := purgeFableSessions(s); err != nil {
		return err
	}
	if _, _, err := purgeRoster(s); err != nil {
		return err
	}

	emitWarning("This will remove ALL tycswap data from your system:")
	emitLine("  - Backup directory contents: " + backupDir)
	if s.Platform == platform.MacOS {
		emitLine("  - All stored account credentials (macOS Keychain and/or files)")
	} else {
		emitLine("  - All stored account credential files")
	}
	if len(profiles) > 0 {
		emitLine("  - All session profiles and their Keychain entries")
	}
	emitLine("")
	emitLine(printer.Dimmed("Note: This does NOT affect your current Claude Code login."))
	emitLine(printer.Dimmed("Empty coordination files remain in the backup directory."))
	if ccsettings.SidecarExists(filepath.Join(backupDir, ccsettings.SidecarName)) {
		emitWarning("Claude Code's settings.json carries an API-key account's endpoint (env.ANTHROPIC_BASE_URL, " +
			"env.ANTHROPIC_AUTH_TOKEN). Purge deletes the record that puts back what the switch changed there " +
			"(env.ANTHROPIC_API_KEY included): switch to another account first, or remove the two keys by hand afterwards.")
	}
	emitLine("")

	confirm, ok := ActivePrompter.Prompt("Are you sure you want to purge all data? [y/N] ")
	if !ok || strings.ToLower(confirm) != "y" {
		emitLine(printer.Dimmed("Cancelled"))
		return nil
	}

	var removed []string
	err = s.Lock.With(func() error {
		var err error
		profiles, err = purgeProfiles(backupDir)
		if err != nil {
			return err
		}
		if err := purgeFableSessions(s); err != nil {
			return err
		}
		data, slots, err := purgeRoster(s)
		if err != nil {
			return err
		}
		for _, num := range slots {
			email := decodeRecord(data.Accounts[num]).str("email")
			nums := []string{num}
			if num != "None" {
				nums = append(nums, "None")
			}
			for _, n := range nums {
				credFile := filepath.Join(s.CredentialsDir, storenames.CredsFile(n, email))
				if pathExists(credFile) {
					if err := os.Remove(credFile); err == nil {
						removed = append(removed, "Credential file: "+filepath.Base(credFile))
					}
				}
			}
			if s.Platform == platform.MacOS {
				kc := s.Keychain()
				for _, n := range nums {
					for _, username := range []string{storenames.KeychainAccount(n, email), storenames.KeychainAccountPrev(n, email)} {
						if err := kc.Delete(securityService, username); err != nil {
							return err
						}
						removed = append(removed, "Credential: "+username)
					}
				}
			}
		}
		if len(profiles) > 0 {
			if s.Platform == platform.MacOS {
				for _, profile := range profiles {
					if err := s.Keychain().Delete(ccfile.KeychainServiceName(profile), keychain.AccountName()); err != nil {
						return err
					}
				}
			}
			removed = append(removed, "Session profiles: "+strings.Join(profiles, ", "))
		}
		_, err = purgeContents(backupDir, func(path string) error {
			removedAny, err := purgeStoreEntry(s, path)
			if err != nil {
				return err
			}
			if removedAny {
				removed = append(removed, "Store entry: "+filepath.Base(path))
			}
			return nil
		})
		return err
	})
	if err != nil {
		return err
	}
	if len(removed) > 0 {
		emitLine("\n" + printer.Accent("Removed:"))
		for _, item := range removed {
			emitLine("  " + printer.Dimmed("-") + " " + item)
		}
	} else {
		emitLine("\n" + printer.Dimmed("No tycswap data found to remove."))
	}
	emitLine("\n" + printer.Accent("Purge complete."))
	return nil
}

// Every writer must keep locking the same file, including during purge.
func purgeContents(dir string, remove func(string) error) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	removedAny := false
	for _, entry := range entries {
		if entry.Name() == ".lock" {
			continue
		}
		if err := remove(filepath.Join(dir, entry.Name())); err != nil {
			return removedAny, err
		}
		removedAny = true
	}
	return removedAny, nil
}

func rejectSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to follow symlink %s", path)
	}
	return nil
}

func purgeStoreEntry(s *store.Store, path string) (bool, error) {
	name := filepath.Base(path)
	if name != "codex" && name != "agy" {
		if err := os.RemoveAll(path); err != nil {
			return false, err
		}
		return true, nil
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("refusing to follow symlink %s", path)
	}
	if !info.IsDir() {
		if err := os.Remove(path); err != nil {
			return false, err
		}
		return true, nil
	}
	service, fileKey := keychain.CodexService, codexauth.FileKey
	if name == "agy" {
		service, fileKey = keychain.AgyService, agyauth.FileKey
	}
	lockPath := filepath.Join(path, ".lock")
	if err := rejectSymlink(lockPath); err != nil {
		return false, err
	}
	seq := filepath.Join(path, "sequence.json")
	var removedAny bool
	// Keep the registry for retry if a read or a Keychain deletion fails.
	// Both providers' listing APIs treat an unreadable registry as empty.
	err = filelock.New(lockPath, 0).With(func() error {
		if s.Platform == platform.MacOS {
			if err := rejectSymlink(seq); err != nil {
				return err
			}
			raw, err := os.ReadFile(seq)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			var roster struct {
				Accounts map[string]struct {
					Key string `json:"account_key"`
				} `json:"accounts"`
			}
			if len(bytes.TrimSpace(raw)) != 0 {
				var top map[string]json.RawMessage
				if err := json.Unmarshal(raw, &top); err != nil || top == nil {
					return fmt.Errorf("read %s: invalid JSON object", seq)
				}
				if err := json.Unmarshal(raw, &roster); err != nil {
					return fmt.Errorf("read %s: %w", seq, err)
				}
			}
			for _, account := range roster.Accounts {
				if account.Key == "" {
					return fmt.Errorf("missing account_key in %s", seq)
				}
				if err := s.Keychain().Delete(service, fileKey(account.Key)); err != nil {
					return fmt.Errorf("delete %s snapshot: %w", name, err)
				}
			}
		}
		removedAny, err = purgeContents(path, os.RemoveAll)
		return err
	})
	return removedAny, err
}

func purgeRoster(s *store.Store) (*store.SequenceData, []string, error) {
	// A corrupt roster must remain purgeable; use it only to enumerate Keychain keys.
	data, _ := s.ReadSequence()
	var slots []string
	if data != nil {
		slots = sortedSlots(data)
	}
	for _, num := range slots {
		if email := decodeRecord(data.Accounts[num]).str("email"); !storenames.ValidEmail(email) {
			return nil, nil, cerr.Validation("Slot %s has an email that cannot name a store file: %s. purge builds credential file names from it and refuses; fix the record in %s or remove %s by hand.", num, strconv.Quote(email), s.SequenceFile, s.BackupDir())
		}
	}
	return data, slots, nil
}

func purgeProfiles(root string) ([]string, error) {
	var profiles []string
	sessionsRoot := filepath.Join(root, "sessions")
	entries, err := os.ReadDir(sessionsRoot)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			profiles = append(profiles, filepath.Join(sessionsRoot, entry.Name()))
		}
	}
	for _, id := range groups.All() {
		profile := groups.ProfileDir(root, id)
		if _, err := os.Lstat(profile); err == nil {
			profiles = append(profiles, profile)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	for _, profile := range profiles {
		if err := groups.SafePath(profile); err != nil {
			return nil, err
		}
		pids, err := store.LiveProfilePIDs(profile)
		if err != nil {
			return nil, cerr.Session("Cannot verify Claude sessions before purge: %s", err)
		}
		if len(pids) > 0 {
			return nil, cerr.Session("Live session-mode Claude instance(s) found: %s (PID %s). Exit them first, then retry --purge.", profile, joinInts(pids, ", "))
		}
	}
	return profiles, nil
}

// purgeFableSessions refuses while the Fable store holds a login and a Claude
// session runs: purge deletes the store, and a session's record does not name
// the store it runs on.
func purgeFableSessions(s *store.Store) error {
	f, err := s.ForFable()
	if err != nil || !f.HasLiveLogin() {
		return nil
	}
	pids, err := store.LiveProfilePIDs(s.DefaultProfileDir())
	if err != nil {
		return cerr.Session("Cannot verify Claude sessions before purge: %s", err)
	}
	if len(pids) > 0 {
		return cerr.Session("Claude session(s) running (PID %s) may use the Fable store, which purge deletes. Exit them first, then retry --purge.", joinInts(pids, ", "))
	}
	return nil
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func joinInts(xs []int, sep string) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.Itoa(x)
	}
	return strings.Join(parts, sep)
}
