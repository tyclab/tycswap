// Tests for the default login's refresh under the switch's locks and for
// the store lock every refresh is sent under (DESIGN A129).
package store

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/testutil"
)

// lockedOnly answers a refresh with successor, and fails the test when the
// refresh is sent while the store lock at lockFile is not held.
func lockedOnly(t *testing.T, lockFile, successor string) *oauth.FakeClient {
	return &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
		if !testutil.LockHeld(lockFile) {
			t.Error("a refresh was sent without the store lock held")
		}
		return oauth.RefreshOutcome{Credentials: successor}
	}}
}

func refusing(t *testing.T) *oauth.FakeClient {
	return &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
		t.Error("a refresh was sent")
		return oauth.RefreshOutcome{}
	}}
}

func TestRefreshDefaultLiveGuarded(t *testing.T) {
	const email = "user1@example.com"
	held := withMCP(lineageCreds("at-1", "rt-1"))
	successor := lineageCreds("at-1b", "rt-1b")
	t.Run("refreshes under the switch's locks, the live store first", func(t *testing.T) {
		s := twoSlotStore(t)
		writeLiveCreds(t, s, held)
		c := lockedOnly(t, s.LockFile, successor)
		inner := c.RefreshFn
		c.RefreshFn = func(ctx context.Context, creds string) oauth.RefreshOutcome {
			for _, dir := range []string{cclock.CredentialsLockDir(), cclock.ConfigLockDir(), cclock.StorageWriteLockDir()} {
				if info, err := os.Stat(dir); err != nil || !info.IsDir() {
					t.Errorf("%s not held during the refresh: %v", dir, err)
				}
			}
			return inner(ctx, creds)
		}
		out, err := s.RefreshDefaultLiveGuarded(context.Background(), c, "1", email, held)
		if err != nil || out.Credentials != successor {
			t.Fatalf("outcome %+v, %v", out, err)
		}
		if live, _, _ := s.Creds.ReadActive(); !strings.Contains(live, "rt-1b") || !strings.Contains(live, storeMCP) {
			t.Errorf("live = %s, want the successor with the live store's mcpOAuth", live)
		}
		if backup, _ := s.ReadAccountCredentials("1", email); backup != successor {
			t.Errorf("slot 1 = %s, want the successor", backup)
		}
	})
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, s *Store)
		want  error
	}{
		{"a live login changed since it was read", func(t *testing.T, s *Store) {
			writeLiveCreds(t, s, lineageCreds("at-1r", "rt-1r"))
		}, ErrLiveChanged},
		{"a session uses the live login", func(t *testing.T, s *Store) {
			writeLiveCreds(t, s, held)
			makeLiveSession(t, s, "1", email)
		}, ErrLiveInUse},
		{"the live login is not the slot's lineage", func(t *testing.T, s *Store) {
			writeLiveCreds(t, s, held)
			if err := s.Creds.WriteBackup("1", email, lineageCreds("at-x", "rt-x")); err != nil {
				t.Fatal(err)
			}
		}, ErrNotSlotLineage},
		{"the live store is empty", func(t *testing.T, s *Store) {
			if err := os.Remove(s.Home + "/.claude/.credentials.json"); err != nil {
				t.Fatal(err)
			}
		}, ErrNoLiveLogin},
	} {
		t.Run(tc.name+": nothing sent", func(t *testing.T) {
			s := twoSlotStore(t)
			tc.setup(t, s)
			before, _ := s.ReadAccountCredentials("1", email)
			out, err := s.RefreshDefaultLiveGuarded(context.Background(), refusing(t), "1", email, held)
			if !errors.Is(err, tc.want) || out.Error != RefreshDeclined {
				t.Fatalf("outcome %+v, %v; want %v", out, err, tc.want)
			}
			if after, _ := s.ReadAccountCredentials("1", email); after != before {
				t.Errorf("slot 1 changed")
			}
		})
	}
}

// Every refresh the store sends goes out with the store lock held, so its
// successor is written before anyone else may write (DESIGN A129). The
// refreshes sent under a lock their callers take are tested where those
// callers are: the legacy profile's (cli) and the group login's (switching).
func TestStoreRefreshesAreSentUnderTheStoreLock(t *testing.T) {
	t.Run("RefreshBackupGuarded", func(t *testing.T) {
		s := twoSlotStore(t)
		held := lineageCreds("at-2", "rt-2")
		if out := s.RefreshBackupGuarded(context.Background(), lockedOnly(t, s.LockFile, lineageCreds("at-2b", "rt-2b")), "2", "user2@example.com", held); out.Credentials == "" {
			t.Fatalf("outcome %+v", out)
		}
	})
	t.Run("RefreshDefaultLiveGuarded", func(t *testing.T) {
		s := twoSlotStore(t)
		held := lineageCreds("at-1", "rt-1")
		if out, err := s.RefreshDefaultLiveGuarded(context.Background(), lockedOnly(t, s.LockFile, lineageCreds("at-1b", "rt-1b")), "1", "user1@example.com", held); err != nil || out.Credentials == "" {
			t.Fatalf("outcome %+v, %v", out, err)
		}
	})
	t.Run("RefreshFableBackupGuarded", func(t *testing.T) {
		s := fableFixture(t)
		held := fableCreds("at-f2", "rt-f2")
		putFableLogin(t, s, "2", held)
		if out := s.RefreshFableBackupGuarded(context.Background(), lockedOnly(t, s.LockFile, fableCreds("at-f2b", "rt-f2b")), "2", fableEmails["2"], held); out.Credentials == "" {
			t.Fatalf("outcome %+v", out)
		}
	})
	t.Run("RefreshFableLiveGuarded", func(t *testing.T) {
		s := fableFixture(t)
		held := withMCP(fableCreds("at-f2", "rt-f2"))
		putFableLogin(t, s, "2", fableCreds("at-f2", "rt-f2"))
		putFableLive(t, s, held)
		if out := s.RefreshFableLiveGuarded(context.Background(), lockedOnly(t, s.LockFile, fableCreds("at-f2b", "rt-f2b")), "2", fableEmails["2"], held); out.Credentials == "" {
			t.Fatalf("outcome %+v", out)
		}
	})
}

// The check above sees the store lock held by the calling goroutine and by
// another holder, and free otherwise.
func TestLockHeldSeesEveryHolder(t *testing.T) {
	s := freshStore(t)
	if testutil.LockHeld(s.LockFile) {
		t.Fatal("a free lock reads as held")
	}
	if err := s.Lock.With(func() error {
		if !testutil.LockHeld(s.LockFile) {
			t.Error("the lock held by this goroutine reads as free")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	release := testutil.HoldLock(t, s.LockFile)
	defer release()
	if !testutil.LockHeld(s.LockFile) {
		t.Error("the lock another holder holds reads as free")
	}
}
