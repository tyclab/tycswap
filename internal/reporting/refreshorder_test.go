//go:build linux

// Tests that settle the order of the two writes of the active login's
// refresh: the live store first, then the slot's copy.
package reporting

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
)

// orderStore is refreshingStore with account 1 in the roster and named by
// the live config. The token endpoint grants each refresh token once; the
// profile endpoint names account 1 for the tokens in known, as it does for a
// login that is account 1's.
func orderStore(t *testing.T, known ...string) (*store.Store, string) {
	t.Helper()
	s, creds := refreshingStore(t, nil)
	writeSequenceRaw(t, s, `{"activeAccountNumber":1,"sequence":[1],"accounts":{"1":{"email":"`+skipEmail+`","organizationUuid":""}}}`)
	writeLiveConfig(t, s, skipEmail, "")
	fc := s.OAuth.(*oauth.FakeClient)
	grant, spent := fc.RefreshFn, map[string]bool{}
	fc.RefreshFn = func(ctx context.Context, held string) oauth.RefreshOutcome {
		token := stringOf(oauth.ExtractOAuthData(held)["refreshToken"])
		if spent[token] {
			return oauth.RefreshOutcome{Error: oauth.ErrInvalidGrant}
		}
		spent[token] = true
		return grant(ctx, held)
	}
	fc.ProfileFn = func(_ context.Context, token string) *oauth.Identity {
		for _, k := range known {
			if token == k {
				return &oauth.Identity{Email: skipEmail}
			}
		}
		return nil
	}
	return s, creds
}

type failBackupWrite struct{ credstore.Store }

func (failBackupWrite) WriteBackup(string, string, string) error { return errors.New("disk full") }

func listOnce(s *store.Store) { CollectUsageEntries(s, BuildAccountsInfo(s), nil) }

func holds(t *testing.T, s *store.Store) (live, slot string) {
	t.Helper()
	live, _ = s.Creds.ReadActive()
	slot, _ = s.ReadAccountCredentials("1", skipEmail)
	return live, slot
}

// The slot's copy fails after the live store took the successor: the next
// list stores it in the slot, as it stores any live login the slot lacks.
func TestRefreshWhoseSlotCopyFailedIsStoredByTheNextList(t *testing.T) {
	s, creds := orderStore(t, "new-access")
	real := s.Creds
	s.Creds = failBackupWrite{real}
	if rec := fetchActiveUsage(s, "1", skipEmail, creds); rec.SkipReason != "" || rec.Usage == nil {
		t.Fatalf("record %+v, want the usage of the successor", rec)
	}
	s.Creds = real
	if live, slot := holds(t, s); !strings.Contains(live, "new-refresh") || strings.Contains(slot, "new-refresh") {
		t.Fatalf("fixture: live holds the successor %v, the slot %v", strings.Contains(live, "new-refresh"), strings.Contains(slot, "new-refresh"))
	}
	listOnce(s)
	if _, slot := holds(t, s); !strings.Contains(slot, "new-refresh") {
		t.Errorf("the next list left the successor out of slot 1")
	}
}

// The live store fails to take the successor: nothing else is written, so
// the live login and its slot still agree, a later list changes neither, and
// the row says what to do: sign in again, the refresh token being spent.
func TestRefreshWhoseLiveWriteFailedNamesTheSignIn(t *testing.T) {
	s, creds := orderStore(t, "new-access")
	real := s.Creds
	s.Creds = failActiveWrite{real}
	rec := fetchActiveUsage(s, "1", skipEmail, creds)
	s.Creds = real
	if want := "tycswap login 1 --lineage default"; !strings.Contains(rec.SkipReason, want) {
		t.Errorf("SkipReason = %q, want it to name %s", rec.SkipReason, want)
	}
	listOnce(s)
	if live, slot := holds(t, s); live != creds || !oauth.SameAccountBlock(slot, creds) {
		t.Errorf("the live login or its slot changed: live %v, slot %v", live == creds, oauth.SameAccountBlock(slot, creds))
	}
}

// The other order, slot first, fails in the state below when its live write
// fails or its process dies between the writes: the slot holds the
// successor, the live store the spent login the chain record names. The next
// list stores that live login in the slot, as above, and the successor is
// gone with nothing to say so.
func TestNextListWritesTheLiveLoginOverANewerSlotCopy(t *testing.T) {
	s, _ := orderStore(t, "pred-access")
	future := time.Now().Add(time.Hour).UnixMilli()
	pred := oauthCreds("pred-access", "pred-refresh", future)
	writeActiveCreds(t, s, pred)
	listOnce(s)
	if _, slot := holds(t, s); !strings.Contains(slot, "pred-refresh") {
		t.Fatalf("fixture: the list did not store the live login in slot 1")
	}
	if err := s.Creds.WriteBackup("1", skipEmail, oauthCreds("succ-access", "succ-refresh", future)); err != nil {
		t.Fatal(err)
	}
	listOnce(s)
	if _, slot := holds(t, s); strings.Contains(slot, "succ-refresh") || !strings.Contains(slot, "pred-refresh") {
		t.Errorf("the next list kept the slot's newer copy; the live store first would then not be the only safe order")
	}
}
