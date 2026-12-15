package store_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/store/ownertest"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/wincred"
)

func viewFixture(t *testing.T) *ownertest.Fixture {
	t.Helper()
	testutil.IsolateHome(t)
	s, err := store.New(store.Options{Clock: testutil.FixedClock(t, "2026-11-25T09:00:00Z"), Keychain: keychain.NewFake(), WinCred: wincred.NewFake(), Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetupDirectories(); err != nil {
		t.Fatal(err)
	}
	return ownertest.Build(t, s, ownertest.Options{Accounts: 8, Journal: true, Disagree: true, Fable: true})
}

type ownerAnswers struct {
	Owner       any
	OwnerErr    string
	Available   string
	BlockReason string
	Eligible    bool
	Release     any
	ReleaseErr  string
	Owned       string
	OwnedErr    string
}

func answersOf(s *store.Store, num, email string) ownerAnswers {
	data, _ := s.ReadSequence()
	var a ownerAnswers
	owner, err := s.CredentialOwner(num)
	a.Owner, a.OwnerErr = owner, text(err)
	a.Available = text(s.EnsureAccountAvailable(num))
	a.BlockReason = s.RotationOwnershipBlockReason(num)
	a.Eligible = s.RotationEligible(data, num)
	release, err := s.LegacyReleaseCandidate(num)
	a.Release, a.ReleaseErr = release, text(err)
	a.Owned, err = s.ReadOwnedCredentials(num, email)
	a.OwnedErr = text(err)
	return a
}

func text(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// One read operation answers every ownership question as reading afresh does, and reads each identity file and profile once doing so.
func TestOneReadAnswersAsFreshReads(t *testing.T) {
	f := viewFixture(t)
	s := f.Store
	view := s.OneRead()
	counts := ownertest.CountReads(t)
	for num, email := range f.Emails {
		got, want := answersOf(view, num, email), answersOf(s, num, email)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("account %s in one read: %+v\nread afresh: %+v", num, got, want)
		}
	}
	if got, want := view.SwitchableAccountNumbers(), s.SwitchableAccountNumbers(); !reflect.DeepEqual(got, want) {
		t.Errorf("SwitchableAccountNumbers in one read %v, afresh %v", got, want)
	}
	if got, want := view.RotationBlockReasons(), s.RotationBlockReasons(); !reflect.DeepEqual(got, want) {
		t.Errorf("RotationBlockReasons in one read %v, afresh %v", got, want)
	}
	counts.Reset()
	for num, email := range f.Emails {
		answersOf(s.OneRead(), num, email)
	}
	if identity, _ := counts.Most(); identity <= 1 {
		t.Errorf("separate read operations shared their reads:\n%s", counts)
	}
	counts.Reset()
	view = s.OneRead()
	for num := range f.Emails {
		_ = view.RotationOwnershipBlockReason(num)
		_, _ = view.CredentialOwner(num)
	}
	counts.AtMostOnce(t, "one read over every account")
}

func TestDashboardReadReusesSlotChecks(t *testing.T) {
	f := viewFixture(t)
	view := f.Store.DashboardRead()
	data, _ := f.Store.ReadSequence()
	for num, email := range f.Emails {
		if !reflect.DeepEqual(answersOf(view, num, email), answersOf(f.Store, num, email)) {
			t.Errorf("dashboard ownership answers differ from fresh reads for account %s", num)
		}
		_ = view.AccountKindFor(num)
	}
	counts := ownertest.CountReads(t)
	for num := range f.Emails {
		_ = view.OneRead().AccountKindFor(num)
		_ = view.AccountIsSwitchable(num)
		_ = view.RotationEligible(data, num)
		_ = view.RotationOwnershipBlockReason(num)
		_, _ = view.CredentialOwner(num)
	}
	if identities, pids, roster := counts.Totals(); identities != 0 || pids != 0 || roster != 0 {
		t.Errorf("repeated dashboard checks read %d identities, %d profiles and %d rosters", identities, pids, roster)
	}
	if !view.AccountIsSwitchable("4") || view.RotationEligible(nil, "4") {
		t.Fatal("account 4 should be switchable but ineligible without a roster")
	}
	if fable, err := view.ForFable(); err == nil && fable.AccountIsSwitchable("4") {
		t.Fatal("account 4 has only a default backup")
	}
	if err := f.Store.WriteAccountConfig("4", f.Emails["4"], ""); err != nil {
		t.Fatal(err)
	}
	if !view.AccountIsSwitchable("4") || view.Fresh().AccountIsSwitchable("4") || view.DashboardRead().AccountIsSwitchable("4") {
		t.Error("only the original build should still see a nonempty backup")
	}
}

func TestDashboardOwnerDoesNotAuthorizeCredentialRead(t *testing.T) {
	f := viewFixture(t)
	view := f.Store.DashboardRead()
	owner, err := view.CredentialOwner("2")
	if err != nil || owner.Uncertain || len(owner.PIDs) == 0 {
		t.Fatal("expected a running owner for account 2")
	}
	owner.PIDs[0] = -1
	if again, _ := view.CredentialOwner("2"); again.PIDs[0] == -1 {
		t.Fatal("caller changed the dashboard's copy of owner PIDs")
	}
	registry, err := groups.LoadRegistry(view.BackupDir())
	if err != nil {
		t.Fatal(err)
	}
	claim := registry.Claims["2"]
	claim.Uncertain = true
	registry.Claims["2"] = claim
	if err := registry.Save(view.BackupDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := view.ReadOwnedCredentials("2", f.Emails["2"]); err == nil || !strings.Contains(err.Error(), "uncertain") {
		t.Error("credential read ignored a new ownership conflict")
	}
}

// What one read operation read never decides a write.
func TestWriteGuardsReadAfreshInOneRead(t *testing.T) {
	t.Run("one read", func(t *testing.T) { testFreshGuards(t, (*store.Store).OneRead) })
	t.Run("dashboard", func(t *testing.T) { testFreshGuards(t, (*store.Store).DashboardRead) })
}

func testFreshGuards(t *testing.T, read func(*store.Store) *store.Store) {
	f := viewFixture(t)
	s := f.Store
	view := read(s)
	for num := range f.Emails {
		_, _ = view.CredentialOwner(num)
		_ = view.RotationOwnershipBlockReason(num)
	}
	// Account 2's profile, still running its session, signs in as account 4.
	if err := os.WriteFile(filepath.Join(f.Legacy["2"], ".claude.json"), []byte(ownertest.Identity(f.Emails["4"], "", 0)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := view.EnsureAccountAvailable("4"); err == nil || !strings.Contains(err.Error(), "Account-4 has a running session profile") {
		t.Errorf("EnsureAccountAvailable(4) = %v, want the running profile that signed in as it", err)
	}
	if _, err := view.LegacyReleaseCandidate("4"); err == nil || !strings.Contains(err.Error(), "running session profile") {
		t.Errorf("LegacyReleaseCandidate(4) = %v, want the running profile", err)
	}
	refreshed := false
	client := &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
		refreshed = true
		return oauth.RefreshOutcome{Credentials: ownertest.Creds("4-new")}
	}}
	if out := view.RefreshBackupGuarded(context.Background(), client, "4", f.Emails["4"], ownertest.Creds("4")); refreshed || out.Error != store.RefreshDeclined {
		t.Errorf("RefreshBackupGuarded(4) = %+v, refreshed %v; want declined for the new owner", out, refreshed)
	}
	if err := view.PersistBackupCredentials("4", f.Emails["4"], ownertest.Creds("4-new")); err == nil {
		t.Error("PersistBackupCredentials(4) wrote over a login a running profile holds")
	}
	if backup, _ := s.ReadAccountCredentials("4", f.Emails["4"]); backup != ownertest.Creds("4") {
		t.Errorf("account 4's backup changed: %s", backup)
	}

	// Account 3's session ends: its idle profile is a release candidate now.
	ownertest.EndSessions(t, f.Legacy["3"])
	if candidate, err := view.LegacyReleaseCandidate("3"); err != nil || candidate == nil {
		t.Errorf("LegacyReleaseCandidate(3) = %+v, %v; want the idle profile", candidate, err)
	}
}
