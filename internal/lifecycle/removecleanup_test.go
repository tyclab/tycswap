//go:build linux

package lifecycle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/storenames"
	"github.com/tyclab/tycswap/internal/usage"
)

var reading = map[string]any{"five_hour": map[string]any{"pct": 10.0}}

func usageID(email string) usage.Identity { return usage.Identity{Email: email} }

func readUsage(t *testing.T, s *store.Store, num, email string) {
	t.Helper()
	if err := s.Usage.Record(map[string]usage.FetchRecord{num: {Usage: reading}}, map[string]usage.Identity{num: usageID(email)}); err != nil {
		t.Fatal(err)
	}
}

func object(t *testing.T, path string) map[string]any {
	t.Helper()
	var out map[string]any
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func usageRows(t *testing.T, s *store.Store) map[string]any {
	t.Helper()
	rows, _ := object(t, filepath.Join(s.BackupDir(), "cache", "usage.json"))["accounts"].(map[string]any)
	return rows
}

func mustRemove(t *testing.T, s *store.Store, num string) {
	t.Helper()
	if err := RemoveAccount(s, num, true); err != nil {
		t.Fatal(err)
	}
}

func logText(t *testing.T, s *store.Store) string {
	t.Helper()
	return readFile(t, filepath.Join(s.BackupDir(), "tycswap.log"))
}

func TestRemoveClearsTheUsageRowAndTheEntries(t *testing.T) {
	for _, on := range []bool{true, false} {
		for _, reason := range []string{oauth.ErrInvalidGrant, autoswitch.IdentityConflict} {
			t.Run(fmt.Sprintf("auto-switch %v, %s", on, reason), func(t *testing.T) {
				s := withFableLogins(t, "1")
				if _, err := settings.SetSetting(s.BackupDir(), "autoswitch.enabled", fmt.Sprint(on)); err != nil {
					t.Fatal(err)
				}
				for num, email := range map[string]string{"2": "b@example.com", "3": "c@example.com"} {
					readUsage(t, s, num, email)
					enter(t, s, num, email, reason)
					enter(t, s.ForFable(), num, email, reason)
				}
				rows, kept := usageRows(t, s), map[*store.Store]string{}
				scopes := []*store.Store{s, s.ForFable()}
				entries := func(scope *store.Store) map[string]any {
					q, _ := object(t, scope.StatePath())["quarantine"].(map[string]any)
					return q
				}
				for _, scope := range scopes {
					kept[scope] = fmt.Sprint(entries(scope)["3"])
				}
				mustRemove(t, s, "2")
				after := usageRows(t, s)
				if _, ok := after["2"]; ok || fmt.Sprint(after["3"]) != fmt.Sprint(rows["3"]) {
					t.Errorf("usage rows %v, want only Account-3's, as it was", after)
				}
				for _, scope := range scopes {
					q := entries(scope)
					if _, ok := q["2"]; ok || fmt.Sprint(q["3"]) != kept[scope] {
						t.Errorf("%s: entries %v, want only Account-3's, as it was", scope.StatePath(), q)
					}
				}
			})
		}
	}
}

// A move leaves the row and the entry under the old number, which another
// account may have by now.
func TestRemoveClearsWhatAMoveLeft(t *testing.T) {
	s := withFableLogins(t, "1")
	readUsage(t, s, "2", "b@example.com")
	enter(t, s, "2", "b@example.com", oauth.ErrInvalidGrant)
	if _, _, _, err := MoveAccount(s, "2", "7"); err != nil {
		t.Fatal(err)
	}
	if usageRows(t, s)["2"] == nil || autoswitch.ReadQuarantineEntries(s.StatePath())["2"].Email == "" {
		t.Fatal("the move left nothing under the old number")
	}
	if _, _, _, err := MoveAccount(s, "3", "2"); err != nil {
		t.Fatal(err)
	}
	mustRemove(t, s, "7")
	if rows, q := usageRows(t, s), autoswitch.ReadQuarantineEntries(s.StatePath()); rows["2"] != nil || len(q) != 0 {
		t.Errorf("rows %v, entries %v still name the removed account", rows, q)
	}
}

// The entry of a second account with the same address in another organization
// stays.
func TestRemoveKeepsTheEntryOfTheSameAddressElsewhere(t *testing.T) {
	s := newStore(t)
	seed(t, s, nil, acct{num: "1", email: "a@example.com", org: "org-1", creds: planCreds("at-1", "rt-1", "max"), config: `{}`},
		acct{num: "2", email: "a@example.com", org: "org-2", creds: planCreds("at-2", "rt-2", "max"), config: `{}`})
	enter(t, s, "1", "a@example.com", oauth.ErrInvalidGrant)
	enter(t, s, "2", "a@example.com", oauth.ErrInvalidGrant)
	mustRemove(t, s, "2")
	if q := autoswitch.ReadQuarantineEntries(s.StatePath()); len(q) != 1 || q["1"].Email == "" {
		t.Errorf("entries %v, want Account-1's only", q)
	}
}

// An entry an earlier holder of the number left goes too: nobody has the
// number any more.
func TestRemoveClearsAnEarlierHoldersEntry(t *testing.T) {
	s := withFableLogins(t, "1")
	enter(t, s, "2", "former@example.com", oauth.ErrInvalidGrant)
	mustRemove(t, s, "2")
	if q := autoswitch.ReadQuarantineEntries(s.StatePath()); len(q) != 0 {
		t.Errorf("entries %v, want none", q)
	}
}

func TestAReadUnderWayWritesNoRowOfARemovedAccount(t *testing.T) {
	s := withFableLogins(t, "1")
	ids := map[string]usage.Identity{"2": usageID("b@example.com")}
	won, claim, err := s.Usage.ReserveClaim([]string{"2"}, ids, false)
	if err != nil || len(won) != 1 {
		t.Fatalf("reserve: %v %v", won, err)
	}
	mustRemove(t, s, "2")
	next := 1.0
	if err := s.Usage.RecordClaim(claim, map[string]usage.FetchRecord{"2": {Usage: reading}}, ids); err != nil {
		t.Fatal(err)
	}
	if err := s.Usage.UpdatePollPlan(map[string]usage.PollPlan{"2": {NextPollAt: &next}}, ids); err != nil {
		t.Fatal(err)
	}
	if rows := usageRows(t, s); rows["2"] != nil {
		t.Errorf("rows %v, want none of Account-2", rows)
	}
}

func TestRemoveAndTheActiveNumber(t *testing.T) {
	for num, want := range map[string]string{"1": "null", "2": "1"} {
		t.Run("Account-"+num, func(t *testing.T) {
			s := withFableLogins(t, "")
			live := filepath.Join(s.DefaultProfileDir(), ".credentials.json")
			before := readFile(t, live)
			mustRemove(t, s, num)
			var roster struct{ ActiveAccountNumber json.RawMessage }
			if err := json.Unmarshal([]byte(readFile(t, s.SequenceFile)), &roster); err != nil {
				t.Fatal(err)
			}
			if string(roster.ActiveAccountNumber) != want {
				t.Errorf("active account %s, want %s", roster.ActiveAccountNumber, want)
			}
			if readFile(t, live) != before {
				t.Error("the live login changed")
			}
		})
	}
}

func TestRemoveEndsTheFailureCount(t *testing.T) {
	s := withFableLogins(t, "1")
	for _, scope := range []*store.Store{s, s.ForFable()} {
		for num, stays := range map[string]bool{"2": false, "3": true} {
			put(t, scope.StatePath(), `{"schemaVersion":1,"lastSwitchTo":"2","lastSwitchAt":5,"active":{"number":"`+num+`","unhealthyTicks":1,"idleHoldSince":null}}`)
			if err := autoswitch.ForgetAccount(scope.StatePath(), "2", "b@example.com", func(n string) string { return map[string]string{"3": "c@example.com"}[n] }); err != nil {
				t.Fatal(err)
			}
			state := object(t, scope.StatePath())
			if _, ok := state["active"]; ok != stays {
				t.Errorf("%s: failure count of Account-%s is there = %v, want %v", scope.StatePath(), num, ok, stays)
			}
			if state["lastSwitchTo"] != "2" || state["lastSwitchAt"] != 5.0 {
				t.Errorf("the switch stamp changed: %v", state)
			}
		}
		put(t, scope.StatePath(), `{"schemaVersion":1,"active":{"number":"2","unhealthyTicks":1,"idleHoldSince":null}}`)
	}
	mustRemove(t, s, "2")
	for _, scope := range []*store.Store{s, s.ForFable()} {
		if _, ok := object(t, scope.StatePath())["active"]; ok {
			t.Errorf("%s still counts the removed account's failures", scope.StatePath())
		}
	}
}

func TestRemoveLeavesAParkedStoreWithoutAReadyAccount(t *testing.T) {
	for num, stays := range map[string]bool{"2": false, "3": true} {
		s := withFableLogins(t, "")
		email := map[string]string{"2": "b@example.com", "3": "c@example.com"}[num]
		p := store.FableParking{ReadyAccount: num, Identity: store.AccountIdentityDigest(email, "")}
		if err := s.WriteFableParking(p); err != nil {
			t.Fatal(err)
		}
		mustRemove(t, s, "2")
		want := store.FableParking{}
		if stays {
			want = p
		}
		if got, err := store.ReadFableParking(s.BackupDir()); err != nil || got == nil || *got != want {
			t.Errorf("Account-%s ready: marker %+v, %v, want %+v", num, got, err, want)
		}
	}
}

func TestRemoveEndsAMythosChoiceByHand(t *testing.T) {
	for num, stays := range map[string]bool{"2": false, "3": true} {
		s := withFableLogins(t, "1")
		path := autoswitch.MythosStatePath(s.BackupDir())
		put(t, path, `{"schemaVersion":1,"lastSwitchTo":"`+num+`","lastSwitchBy":"hand","lastSwitchAt":5}`)
		before := readFile(t, path)
		mustRemove(t, s, "2")
		if got, _ := os.ReadFile(path); stays && string(got) != before || !stays && got != nil {
			t.Errorf("choice of Account-%s after the remove: %q", num, got)
		}
	}
}

func TestRemoveClearsAHeldRelease(t *testing.T) {
	s := withFableLogins(t, "1")
	for _, num := range []string{"2", "3"} {
		if _, err := s.HoldLegacyRelease(num, planCreds("at-l", "rt-l", "max"), "refused", store.HoldRefused); err != nil {
			t.Fatal(err)
		}
	}
	recovery := filepath.Join(s.CredentialsDir, storenames.CredsRecoveredFile("2", "b@example.com"))
	other := filepath.Join(s.CredentialsDir, storenames.CredsRecoveredFile("3", "c@example.com"))
	put(t, recovery, "x")
	put(t, other, "x")
	mustRemove(t, s, "2")
	registry, err := groups.LoadRegistry(s.BackupDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, held := registry.Held["2"]; held || registry.Held["3"].Reason == "" {
		t.Errorf("holds %v, want Account-3's only", registry.Held)
	}
	if exists(recovery) || !exists(other) {
		t.Error("want Account-2's recovery file gone and Account-3's kept")
	}
}

// Nothing to clean up: no state file, usage cache, marker or lock comes up.
func TestRemoveWritesNoFileForNothing(t *testing.T) {
	s := withFableLogins(t, "1")
	locks := []string{filepath.Join(s.BackupDir(), "cache", ".usage.lock")}
	_ = os.RemoveAll(filepath.Dir(locks[0]))
	for _, dir := range []string{s.BackupDir(), s.ForFable().ScopeRoot(), filepath.Join(s.BackupDir(), "mythos")} {
		_ = os.Remove(autoswitch.StatePath(dir))
		locks = append(locks, filepath.Join(dir, ".autoswitch_state.lock"))
		_ = os.Remove(locks[len(locks)-1])
	}
	before := everyFile(t, s)
	mustRemove(t, s, "2")
	for path := range everyFile(t, s) {
		if _, ok := before[path]; !ok && !strings.HasSuffix(path, "statusline.json") {
			t.Errorf("the remove created %s", path)
		}
	}
	for _, lock := range locks {
		if exists(lock) {
			t.Errorf("the remove took %s", lock)
		}
	}
}

// One part of the cleanup that fails is named on the command and in the log;
// the account and the other records are gone.
func TestAFailedCleanupLeavesTheAccountRemoved(t *testing.T) {
	const (
		row       = "its usage row"
		entry     = "its entry in the default login's auto-switch state"
		fable     = "its entry in the Fable store's auto-switch state"
		ready     = "its place as the parked Fable store's ready account"
		choice    = "the Mythos choice made by hand"
		selection = "the record of the Mythos login in use"
		release   = "the record of its held session profile"
	)
	// A directory in a file's place makes the part that needs the file fail.
	block := func(parts ...string) func(t *testing.T, s *store.Store) {
		return func(t *testing.T, s *store.Store) {
			path := filepath.Join(append([]string{s.BackupDir()}, parts...)...)
			_ = os.Remove(path)
			put(t, filepath.Join(path, "x"), "")
		}
	}
	for what, fail := range map[string]func(t *testing.T, s *store.Store){
		row:    block("cache", ".usage.lock"),
		entry:  block(".autoswitch_state.lock"),
		fable:  block("fable", ".autoswitch_state.lock"),
		ready:  block("fable", "allocation-parked"),
		choice: block("mythos", ".autoswitch_state.lock"),
		selection: func(t *testing.T, s *store.Store) {
			put(t, filepath.Join(s.BackupDir(), "mythos", "selected"), "damaged")
		},
		release: block("credentials", storenames.CredsRecoveredFile("2", "b@example.com")),
	} {
		t.Run(what, func(t *testing.T) {
			s := withFableLogins(t, "1")
			out := captureOut(t)
			readUsage(t, s, "2", "b@example.com")
			enter(t, s, "2", "b@example.com", oauth.ErrInvalidGrant)
			enter(t, s.ForFable(), "2", "b@example.com", oauth.ErrInvalidGrant)
			handChoice := autoswitch.MythosStatePath(s.BackupDir())
			put(t, handChoice, `{"lastSwitchTo":"2","lastSwitchBy":"hand","lastSwitchAt":5}`)
			fail(t, s)
			mustRemove(t, s, "2")
			if _, ok := recordAt(readSeq(t, s), "2"); ok {
				t.Error("Account-2 is still in the roster")
			}
			said := "Account-2 (b@example.com) is removed, but " + what + " stays: "
			if !strings.Contains(out.String(), said) || !strings.Contains(logText(t, s), said) {
				t.Errorf("command %q and log do not both say %q", out, said)
			}
			if n := strings.Count(out.String(), "is removed, but"); n != 1 {
				t.Errorf("%d parts are reported: %s", n, out)
			}
			for part, stays := range map[string]bool{
				row:    usageRows(t, s)["2"] != nil,
				entry:  len(autoswitch.ReadQuarantineEntries(s.StatePath())) != 0,
				fable:  len(autoswitch.ReadQuarantineEntries(s.ForFable().StatePath())) != 0,
				choice: exists(handChoice),
			} {
				if stays != (part == what) {
					t.Errorf("%s stays = %v", part, stays)
				}
			}
		})
	}
}

// A removal and a run of either store at once: both finish.
func TestRemoveBesideAnAutoSwitchRun(t *testing.T) {
	for range 5 {
		s := withFableLogins(t, "2")
		syncOutput(t)
		s2 := secondStore(t, s)
		for num, email := range map[string]string{"1": "a@example.com", "2": "b@example.com", "3": "c@example.com"} {
			readUsage(t, s, num, email)
		}
		enter(t, s, "2", "b@example.com", oauth.ErrInvalidGrant)
		enter(t, s.ForFable(), "2", "b@example.com", oauth.ErrInvalidGrant)
		put(t, autoswitch.MythosStatePath(s.BackupDir()), `{"lastSwitchTo":"2","lastSwitchBy":"hand","lastSwitchAt":5}`)
		// A run takes the roster lock inside the state lock.
		run := func(scope *store.Store) error {
			for range 20 {
				if err := autoswitch.HandSwitch(scope.StatePath(), scope.Clk, nil, func() (string, error) {
					return "", s2.WithRosterLocked(func(*store.SequenceData) error { return nil })
				}); err != nil {
					return err
				}
			}
			return nil
		}
		errRemove, errRun := runBoth(t, 30*time.Second,
			func() error { return RemoveAccount(s, "2", true) },
			func() error {
				if err := run(s2); err != nil {
					return err
				}
				return run(s2.ForFable())
			})
		if errRemove != nil || errRun != nil {
			t.Fatalf("remove %v, run %v", errRemove, errRun)
		}
		if q := autoswitch.ReadQuarantineEntries(s.ForFable().StatePath()); len(q) != 0 {
			t.Errorf("entries %v", q)
		}
	}
}
