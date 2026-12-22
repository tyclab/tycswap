//go:build linux

package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/reporting"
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

// leftUnder2 records everything the cleanup clears of Account-2, and a
// recovery file of Account-3.
func leftUnder2(t *testing.T, s *store.Store) (recovery, others string) {
	t.Helper()
	readUsage(t, s, "2", "b@example.com")
	for _, scope := range []*store.Store{s, s.ForFable()} {
		enter(t, scope, "2", "b@example.com", oauth.ErrInvalidGrant)
		state := object(t, scope.StatePath())
		state["active"] = map[string]any{"number": "2", "unhealthyTicks": 1, "idleHoldSince": nil}
		raw, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		put(t, scope.StatePath(), string(raw))
	}
	put(t, autoswitch.MythosStatePath(s.BackupDir()), `{"schemaVersion":1,"lastSwitchTo":"2","lastSwitchBy":"hand","lastSwitchAt":5}`)
	if _, err := s.HoldLegacyRelease("2", planCreds("at-l", "rt-l", "max"), "refused", store.HoldRefused); err != nil {
		t.Fatal(err)
	}
	recovery = filepath.Join(s.CredentialsDir, storenames.CredsRecoveredFile("2", "b@example.com"))
	others = filepath.Join(s.CredentialsDir, storenames.CredsRecoveredFile("3", "c@example.com"))
	put(t, recovery, "x")
	put(t, others, "x")
	return recovery, others
}

// under2 says which of the records by number stand under 2.
func under2(t *testing.T, s *store.Store) map[string]bool {
	t.Helper()
	registry, err := groups.LoadRegistry(s.BackupDir())
	if err != nil {
		t.Fatal(err)
	}
	_, held := registry.Held["2"]
	_, count := object(t, s.StatePath())["active"]
	_, fableCount := object(t, s.ForFable().StatePath())["active"]
	return map[string]bool{"hold": held, "failure count": count, "Fable failure count": fableCount,
		"choice by hand": object(t, autoswitch.MythosStatePath(s.BackupDir()))["lastSwitchTo"] == "2"}
}

// A move leaves the records under the old number. What carries the address
// goes with the account; what the number alone names goes too, unless another
// account has the number by now.
func TestRemoveClearsWhatAMoveLeft(t *testing.T) {
	for _, taken := range []bool{false, true} {
		t.Run(fmt.Sprintf("the old number taken %v", taken), func(t *testing.T) {
			s := withFableLogins(t, "1")
			recovery, others := leftUnder2(t, s)
			if _, _, _, err := MoveAccount(s, "2", "7"); err != nil {
				t.Fatal(err)
			}
			if usageRows(t, s)["2"] == nil || autoswitch.ReadQuarantineEntries(s.StatePath())["2"].Email == "" || !exists(recovery) {
				t.Fatal("the move left nothing under the old number")
			}
			if taken {
				if _, _, _, err := MoveAccount(s, "3", "2"); err != nil {
					t.Fatal(err)
				}
			}
			before := under2(t, s)
			mustRemove(t, s, "7")
			if usageRows(t, s)["2"] != nil {
				t.Error("the usage row stays")
			}
			for _, scope := range []*store.Store{s, s.ForFable()} {
				if q := autoswitch.ReadQuarantineEntries(scope.StatePath()); len(q) != 0 {
					t.Errorf("%s: entries %v", scope.StatePath(), q)
				}
			}
			if exists(recovery) || !exists(others) {
				t.Error("want Account-2's recovery file gone and Account-3's kept")
			}
			for what, stands := range under2(t, s) {
				if !before[what] || stands != taken {
					t.Errorf("%s under 2: %v before, %v after, want %v", what, before[what], stands, taken)
				}
			}
		})
	}
}

// An account added under the number of a removed one inherits nothing.
func TestTheNextAccountUnderTheNumberInheritsNothing(t *testing.T) {
	s := withFableLogins(t, "1")
	leftUnder2(t, s)
	mustRemove(t, s, "2")
	if _, err := AddAccountFrom(s, loginAs(t, "n@example.com", "", planCreds("at-n", "rt-n", "max")), ip(2), true, nil); err != nil {
		t.Fatal(err)
	}
	for what, stands := range under2(t, s) {
		if stands {
			t.Errorf("the new Account-2 has the removed one's %s", what)
		}
	}
	row, _ := usageRows(t, s)["2"].(map[string]any)
	if q := autoswitch.ReadQuarantineEntries(s.StatePath()); len(q) != 0 || row["email"] == "b@example.com" || row["lastGood"] != nil {
		t.Errorf("entries %v, usage row %v", q, row)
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

// The account goes while a collecting pass reads its usage.
func TestAReadUnderWayWritesNoRowOfARemovedAccount(t *testing.T) {
	s := withFableLogins(t, "1")
	read := false
	s.OAuth = &oauth.FakeClient{UsageFn: func(context.Context, string) (map[string]any, error) {
		read = true
		if usageRows(t, s)["2"] == nil {
			t.Error("the read reserved no row")
		}
		mustRemove(t, s, "2")
		return map[string]any{"five_hour": map[string]any{"utilization": 10.0}}, nil
	}}
	reporting.CollectUsageEntries(s, reporting.BuildAccountsInfo(s), map[string]bool{"2": true})
	if rows := usageRows(t, s); !read || rows["2"] != nil {
		t.Errorf("read %v, rows %v, want none of Account-2", read, rows)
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

// The removed account's entry goes also where another account has taken its
// number since and a third one has the same address.
func TestForgetTheEntryUnderATakenNumber(t *testing.T) {
	s := withFableLogins(t, "1")
	enter(t, s, "2", "b@example.com", oauth.ErrInvalidGrant)
	if err := autoswitch.ForgetAccount(s.StatePath(), "2", "b@example.com", true, func(n string) string { return map[string]string{"2": "c@example.com"}[n] }); err != nil {
		t.Fatal(err)
	}
	if q := autoswitch.ReadQuarantineEntries(s.StatePath()); len(q) != 0 {
		t.Errorf("entries %v, want none", q)
	}
}

func TestRemoveEndsTheFailureCount(t *testing.T) {
	s := withFableLogins(t, "1")
	for _, scope := range []*store.Store{s, s.ForFable()} {
		for num, stays := range map[string]bool{"2": false, "3": true} {
			put(t, scope.StatePath(), `{"schemaVersion":1,"lastSwitchTo":"2","lastSwitchAt":5,"active":{"number":"`+num+`","unhealthyTicks":1,"idleHoldSince":null}}`)
			if err := autoswitch.ForgetAccount(scope.StatePath(), "2", "b@example.com", false, func(n string) string { return map[string]string{"3": "c@example.com"}[n] }); err != nil {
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

// The recovery file of a second account with the same address stays.
func TestRemoveKeepsTheRecoveryFileOfTheSameAddressElsewhere(t *testing.T) {
	s := newStore(t)
	seed(t, s, nil, acct{num: "1", email: "a@example.com", org: "org-1", creds: planCreds("at-1", "rt-1", "max"), config: `{}`},
		acct{num: "2", email: "a@example.com", org: "org-2", creds: planCreds("at-2", "rt-2", "max"), config: `{}`})
	files := map[string]string{}
	for _, num := range []string{"1", "2"} {
		files[num] = filepath.Join(s.CredentialsDir, storenames.CredsRecoveredFile(num, "a@example.com"))
		put(t, files[num], "x")
	}
	mustRemove(t, s, "2")
	if exists(files["2"]) || !exists(files["1"]) {
		t.Error("want Account-2's recovery file gone and Account-1's kept")
	}
}

// What a move left under the old number of an account stays when another one
// with the same address is removed: nothing there says whose it is.
func TestRemoveKeepsWhatAMoveLeftOfTheSameAddress(t *testing.T) {
	const email = "a@example.com"
	s := newStore(t)
	captureOut(t)
	seed(t, s, nil, acct{num: "2", email: email, org: "org-1", creds: planCreds("at-1", "rt-1", "max"), config: `{}`},
		acct{num: "3", email: email, org: "org-2", creds: planCreds("at-2", "rt-2", "max"), config: `{}`})
	file := func(num string) string {
		return filepath.Join(s.CredentialsDir, storenames.CredsRecoveredFile(num, email))
	}
	for _, num := range []string{"2", "3"} {
		put(t, file(num), "x")
		if _, err := s.HoldLegacyRelease(num, planCreds("at-l"+num, "rt-l"+num, "max"), "refused", store.HoldRefused); err != nil {
			t.Fatal(err)
		}
		for _, scope := range []*store.Store{s, s.ForFable()} {
			enter(t, scope, num, email, oauth.ErrInvalidGrant)
		}
	}
	if _, _, _, err := MoveAccount(s, "2", "7"); err != nil {
		t.Fatal(err)
	}
	stand := func(num string) []bool {
		registry, err := groups.LoadRegistry(s.BackupDir())
		if err != nil {
			t.Fatal(err)
		}
		_, held := registry.Held[num]
		return []bool{exists(file(num)), held, autoswitch.ReadQuarantineEntries(s.StatePath())[num].Email != "",
			autoswitch.ReadQuarantineEntries(s.ForFable().StatePath())[num].Email != ""}
	}
	all := []bool{true, true, true, true}
	if !slices.Equal(stand("2"), all) || !slices.Equal(stand("3"), all) {
		t.Fatalf("before: %v under 2, %v under 3", stand("2"), stand("3"))
	}
	mustRemove(t, s, "3")
	if !slices.Equal(stand("2"), all) {
		t.Errorf("recovery file, hold and entries of the moved account: %v, want all to stay", stand("2"))
	}
	if slices.Contains(stand("3"), true) {
		t.Errorf("recovery file, hold and entries of the removed account: %v, want none", stand("3"))
	}
	mustRemove(t, s, "7")
	if slices.Contains(stand("2"), true) {
		t.Errorf("after the last account with the address: %v, want none", stand("2"))
	}
}

// A usage cache or a state file that is there and cannot be read may still
// name the account: the command and the log say that the record stays.
func TestAnUnreadableRecordIsReported(t *testing.T) {
	for name, spoil := range map[string]func(t *testing.T, path string){
		"damaged": func(t *testing.T, path string) { put(t, path, `{"accounts":`) },
		"unreadable": func(t *testing.T, path string) {
			_ = os.Remove(path)
			put(t, filepath.Join(path, "x"), "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "1")
			out := captureOut(t)
			for _, path := range []string{filepath.Join(s.BackupDir(), "cache", "usage.json"), s.StatePath(), s.ForFable().StatePath()} {
				spoil(t, path)
			}
			mustRemove(t, s, "2")
			for _, what := range []string{"its usage row", "its entry in the default login's auto-switch state", "its entry in the Fable store's auto-switch state"} {
				said := "Account-2 (b@example.com) is removed, but " + what + " stays: "
				if !strings.Contains(out.String(), said) || !strings.Contains(logText(t, s), said) {
					t.Errorf("command %q and log do not both say %q", out, said)
				}
			}
		})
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
				return errors.Join(run(s2), run(s2.ForFable()))
			})
		if errRemove != nil || errRun != nil {
			t.Fatalf("remove %v, run %v", errRemove, errRun)
		}
		if q := autoswitch.ReadQuarantineEntries(s.ForFable().StatePath()); len(q) != 0 {
			t.Errorf("entries %v", q)
		}
	}
}

// A Mythos switch by hand takes its state lock inside the roster lock; a
// removal that took them the other way round would stand in its way.
func TestRemoveBesideAMythosSwitchByHand(t *testing.T) {
	s := withFableLogins(t, "1")
	syncOutput(t)
	s2 := secondStore(t, s)
	path := autoswitch.MythosStatePath(s.BackupDir())
	put(t, path, `{"lastSwitchTo":"2","lastSwitchBy":"hand","lastSwitchAt":5}`)
	switched := make(chan error, 1)
	withPrompter(t, &racingPrompter{t: t, s: s, commit: func() {
		held := make(chan struct{})
		go func() {
			switched <- s2.WithRosterLocked(func(*store.SequenceData) error {
				close(held)
				time.Sleep(200 * time.Millisecond) // the removal goes on to its locks
				return autoswitch.HandSwitch(path, s2.Clk, nil, func() (string, error) { return "", nil })
			})
		}()
		<-held
	}})
	if err := RemoveAccount(s, "2", false); err != nil {
		t.Error(err)
	}
	if err := <-switched; err != nil {
		t.Errorf("the switch by hand: %v", err)
	}
	if exists(path) {
		t.Error("the choice by hand stays")
	}
}
