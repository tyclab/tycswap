//go:build linux

package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/store"
)

func enter(t *testing.T, scope *store.Store, num, email, reason string) {
	t.Helper()
	if err := autoswitch.Quarantine(scope.StatePath(), scope.Clk, num, email, reason, planCreds("at-old", "rt-old", "max"), func(autoswitch.Event) {}); err != nil {
		t.Fatal(err)
	}
}

// storePaths are the ways a login is stored for account 2.
func storePaths(t *testing.T) map[string]struct {
	fable bool
	store func(s *store.Store) error
} {
	saveLogin := func(slot *int, email string) func(*store.Store) error {
		return func(s *store.Store) error {
			_, err := SaveLogin(s, signIn(t, email, planCreds("at-new", "rt-new", "max")), slot, true, nil)
			return err
		}
	}
	token := func(slot *string, email string) func(*store.Store) error {
		return func(s *store.Store) error {
			return AddAccountFromToken(s, "sk-ant-oat01-NEW", &email, slot, true)
		}
	}
	return map[string]struct {
		fable bool
		store func(s *store.Store) error
	}{
		"add again":               {store: saveLogin(nil, "b@example.com")},
		"add into the slot":       {store: saveLogin(ip(2), "new@example.com")},
		"add-token again":         {store: token(nil, "b@example.com")},
		"add-token into the slot": {store: token(sp("2"), "new@example.com")},
		"sign the Fable login in": {fable: true, store: storeFable(t, "b@example.com")},
		"add again by its slot":   {store: saveLogin(ip(2), "b@example.com")},
	}
}

func storeFable(t *testing.T, email string) func(*store.Store) error {
	return func(s *store.Store) error {
		_, err := AddFableLogin(s, signIn(t, email, planCreds("at-new", "rt-new", "max")), nil)
		return err
	}
}

// Each path that stores a login removes the slot's rejection entry from the
// state of its own store, and nothing else.
func TestStoringALoginRemovesItsRejection(t *testing.T) {
	for name, tc := range storePaths(t) {
		t.Run(name, func(t *testing.T) {
			s := fableLifecycleStore(t)
			f := s.ForFable()
			if err := f.SetupFableDirectories(); err != nil {
				t.Fatal(err)
			}
			for _, scope := range []*store.Store{s, f} {
				enter(t, scope, "2", "b@example.com", "invalid_grant")
				enter(t, scope, "3", "c@example.com", "invalid_grant")
			}
			if err := tc.store(s); err != nil {
				t.Fatal(err)
			}
			for scope, own := range map[*store.Store]bool{s: !tc.fable, f: tc.fable} {
				entries := autoswitch.ReadQuarantineEntries(scope.StatePath())
				if _, left := entries["2"]; left == own {
					t.Errorf("%s: entry of the account left = %v, want %v", scope.StatePath(), left, !own)
				}
				if _, left := entries["3"]; !left {
					t.Errorf("%s: another account's entry is gone", scope.StatePath())
				}
			}
		})
		t.Run(name+", identity conflict", func(t *testing.T) {
			s := fableLifecycleStore(t)
			scope := s
			if tc.fable {
				scope = s.ForFable()
				if err := scope.SetupFableDirectories(); err != nil {
					t.Fatal(err)
				}
			}
			enter(t, scope, "2", "b@example.com", autoswitch.IdentityConflict)
			before, _ := os.ReadFile(scope.StatePath())
			if err := tc.store(s); err != nil {
				t.Fatal(err)
			}
			if after, _ := os.ReadFile(scope.StatePath()); string(after) != string(before) {
				t.Errorf("state %s, want it unchanged", after)
			}
		})
		t.Run(name+", no state file", func(t *testing.T) {
			s := fableLifecycleStore(t)
			if err := tc.store(s); err != nil {
				t.Fatal(err)
			}
			for _, scope := range []*store.Store{s, s.ForFable()} {
				for _, p := range []string{scope.StatePath(), filepath.Join(filepath.Dir(scope.StatePath()), ".autoswitch_state.lock")} {
					if _, err := os.Lstat(p); !os.IsNotExist(err) {
						t.Errorf("%s exists (%v)", p, err)
					}
				}
			}
		})
	}
}

// A state file that cannot be written leaves the sign-in stored and says so in
// the log.
func TestARejectionThatStaysDoesNotFailTheSignIn(t *testing.T) {
	s := fableLifecycleStore(t)
	enter(t, s, "2", "b@example.com", "invalid_grant")
	lock := filepath.Join(filepath.Dir(s.StatePath()), ".autoswitch_state.lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveLogin(s, signIn(t, "b@example.com", planCreds("at-new", "rt-new", "max")), nil, true, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ReadAccountCredentials("2", "b@example.com"); !strings.Contains(got, "at-new") {
		t.Errorf("stored login %s", got)
	}
	log, _ := os.ReadFile(filepath.Join(s.BackupDir(), "tycswap.log"))
	if !strings.Contains(string(log), "The rejection entry of account 2 stays after its sign-in") {
		t.Errorf("log %s", log)
	}
}

// An auto-switch run holds the state lock and then waits for the roster lock,
// which a path holds that stores a login and has an entry to remove: neither
// blocks the other.
func TestARemovalAndARunDoNotBlockEachOther(t *testing.T) {
	for name, tc := range storePaths(t) {
		t.Run(name, func(t *testing.T) {
			s := fableLifecycleStore(t)
			scope := s
			if tc.fable {
				scope = s.ForFable()
				if err := scope.SetupFableDirectories(); err != nil {
					t.Fatal(err)
				}
			}
			enter(t, scope, "2", "b@example.com", "invalid_grant")
			held, ran := make(chan struct{}), make(chan error, 1)
			go func() {
				ran <- autoswitch.HandSwitch(scope.StatePath(), s.Clk, nil, func() (string, error) {
					close(held)
					for start := time.Now(); !holdsNewLogin(scope); time.Sleep(time.Millisecond) {
						if time.Since(start) > 5*time.Second {
							return "", errors.New("the new login is not stored")
						}
					}
					start := time.Now()
					err := s.Lock.With(func() error { return nil })
					if took := time.Since(start); took > 5*time.Second {
						t.Errorf("the run waited %s for the roster lock", took)
					}
					return "", err
				})
			}()
			<-held
			if err := tc.store(s); err != nil {
				t.Error(err)
			}
			if err := <-ran; err != nil {
				t.Errorf("the run could not take the roster lock: %v", err)
			}
			if _, left := autoswitch.ReadQuarantineEntries(scope.StatePath())["2"]; left {
				t.Error("the entry is still there")
			}
		})
	}
}

func holdsNewLogin(scope *store.Store) bool {
	for _, email := range []string{"b@example.com", "new@example.com"} {
		if got, _ := scope.ReadAccountCredentials("2", email); strings.Contains(got, "at-new") || strings.Contains(got, "oat01-NEW") {
			return true
		}
	}
	return false
}
