//go:build linux

// Tests for the catalog check's token and what a check keeps.
package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/sessprofile"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/usage"
)

const (
	alice = "alice@example.com"
	bob   = "bob@example.com"
)

// cvpTokenStore has Account-1 (alice) as the live login and Account-2 (bob)
// inactive; refresh answers every refresh and counts them.
type cvpTokenStore struct {
	s         *store.Store
	clk       *clock.Fake
	refreshes int
	refresh   oauth.RefreshOutcome
}

func newCVPTokenStore(t *testing.T) *cvpTokenStore {
	t.Helper()
	f := &cvpTokenStore{clk: testutil.FixedClock(t, fixedNow)}
	f.refresh = oauth.RefreshOutcome{Credentials: oauthCreds("at-new", "rt-new", f.clk.Now().Add(8*time.Hour).UnixMilli())}
	f.s = newStore(t, f.clk, &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
		f.refreshes++
		return f.refresh
	}})
	writeLiveConfig(t, f.s, alice, "")
	writeSequenceRaw(t, f.s, `{"activeAccountNumber": 1, "lastUpdated": "x", "sequence": [1, 2],
  "accounts": {"1": {"email": "alice@example.com", "organizationUuid": ""},
               "2": {"email": "bob@example.com", "organizationUuid": ""}}}`)
	return f
}

func (f *cvpTokenStore) valid(name string) string {
	return oauthCreds("at-"+name, "rt-"+name, f.clk.Now().Add(72*time.Hour).UnixMilli())
}

func (f *cvpTokenStore) expired(name string) string {
	return oauthCreds("at-"+name, "rt-"+name, f.clk.Now().Add(-time.Hour).UnixMilli())
}

// live makes creds the live login and Account-1's backup.
func (f *cvpTokenStore) live(t *testing.T, creds string) {
	t.Helper()
	writeActiveCreds(t, f.s, creds)
	writeBackup(t, f.s, "1", alice, creds, `{"oauthAccount":{"emailAddress":"alice@example.com"}}`)
}

func (f *cvpTokenStore) backup(t *testing.T, creds string) {
	t.Helper()
	writeBackup(t, f.s, "2", bob, creds, `{"oauthAccount":{"emailAddress":"bob@example.com"}}`)
}

// sessionProfile gives Account-2 a former session profile holding creds,
// signed in as email. A stale one (released, its credential kept) owns
// nothing, so the check reads it beside the backup.
func (f *cvpTokenStore) sessionProfile(t *testing.T, creds, email string, stale bool) {
	t.Helper()
	dir := sessprofile.SessionDirFor(f.s.BackupDir(), "2", bob)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	identity, _ := json.Marshal(map[string]any{"oauthAccount": map[string]any{"emailAddress": email, "organizationUuid": ""}})
	files := map[string]string{ccfile.CredentialsFileName: creds, ".claude.json": string(identity)}
	if stale {
		files[filepath.Base(sessprofile.StaleMarkerPath(dir))] = ""
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// clientRunning puts a live Claude Code session on the default profile.
func (f *cvpTokenStore) clientRunning(t *testing.T) {
	t.Helper()
	dir := filepath.Join(f.s.ProfileDir(), "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pid := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(filepath.Join(dir, pid+".json"), []byte(`{"pid": `+pid+`, "sessionId": "s-live"}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// groupOwned lets the opus group profile own account num, holding creds
// and signed in as email (another account's: an owner it cannot be sure of).
func (f *cvpTokenStore) groupOwned(t *testing.T, num, creds, email string) {
	t.Helper()
	account := groups.Account{Number: num, Email: map[string]string{"1": alice, "2": bob}[num]}
	dir := groups.ProfileDir(f.s.BackupDir(), groups.Opus)
	for path, value := range map[string]any{
		groups.ActivePath(f.s.BackupDir(), groups.Opus): account,
		filepath.Join(dir, ".claude.json"):              map[string]any{"oauthAccount": map[string]any{"emailAddress": email, "organizationUuid": ""}},
	} {
		if err := groups.WriteJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	registry := groups.Registry{Version: 1, Claims: map[string]groups.Owner{num: {Scope: "opus", ProfileDir: dir, Account: account}}}
	if err := registry.Save(f.s.BackupDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ccfile.CredentialsFileName), []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Every branch of the token: which credential is read, which may be
// refreshed and through which guard, and why there is none.
func TestCVPTokenBranches(t *testing.T) {
	for _, tc := range []struct {
		name, num, token, reason string
		refreshes                int
		setup                    func(*testing.T, *cvpTokenStore)
	}{
		{"the live login while it holds", "1", "at-a", "", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
		}},
		{"an expired live login, refreshed by its guard", "1", "at-new", "", 1, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.expired("a"))
		}},
		{"an expired live login with no client to refresh it", "1", "", cvpNoRefresh, 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.expired("a"))
			f.s.OAuth = nil
		}},
		{"an expired live login a running client owns", "1", "", skipOwnerExpired, 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.expired("a"))
			f.clientRunning(t)
		}},
		{"a live login a running client owns, while it holds", "1", "at-a", "", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.clientRunning(t)
		}},
		{"a live credential that is no backup's", "1", "", skipBackupMismatch("1"), 0, func(t *testing.T, f *cvpTokenStore) {
			writeActiveCreds(t, f.s, f.valid("x"))
			writeBackup(t, f.s, "1", alice, f.valid("a"), `{"oauthAccount":{"emailAddress":"alice@example.com"}}`)
		}},
		{"a refresh answered invalid_grant", "1", "", cvpNoRefresh + ": invalid_grant", 1, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.expired("a"))
			f.refresh = oauth.RefreshOutcome{Error: oauth.ErrInvalidGrant}
		}},
		{"an inactive backup while it holds", "2", "at-b", "", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.valid("b"))
		}},
		{"an expired backup, refreshed by its guard", "2", "at-new", "", 1, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.expired("b"))
		}},
		{"an expired backup with no client to refresh it", "2", "", cvpNoRefresh, 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.expired("b"))
			f.s.OAuth = nil
		}},
		{"an expired backup the refresh could not renew", "2", "", cvpNoRefresh + ": transient", 1, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.expired("b"))
			f.refresh = oauth.RefreshOutcome{Error: oauth.ErrTransient}
		}},
		{"a fresh session-profile credential before the backup", "2", "at-s", "", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.valid("b"))
			f.sessionProfile(t, f.valid("s"), bob, true)
		}},
		{"a session profile signed in as another account", "2", "at-b", "", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.valid("b"))
			f.sessionProfile(t, f.valid("s"), "carol@example.com", true)
		}},
		{"a dead lineage", "2", "", cvpDeadLogin, 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.expired("b"))
			writeUsageRows(t, f.s, map[string]any{"2": map[string]any{"email": bob, "organizationUuid": "", "authDeadStrikes": 1}})
		}},
		{"a login an auto-switch entry names", "2", "", cvpDeadLogin, 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.valid("b"))
			enterDefault(t, f.s, "2", bob, "invalid_grant", f.valid("b"))
		}},
		{"an owner it cannot be sure of", "1", "", "credential owner unknown", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.groupOwned(t, "1", f.valid("g"), "carol@example.com")
		}},
		{"a credential owned elsewhere, read before a session profile", "2", "at-g", "", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.valid("b"))
			f.sessionProfile(t, f.valid("s"), bob, true)
			f.groupOwned(t, "2", f.valid("g"), bob)
		}},
		{"an expired credential owned elsewhere", "2", "", skipOwnerExpired, 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, f.expired("b"))
			f.groupOwned(t, "2", f.expired("g"), bob)
		}},
		{"an API key", "2", "", "API-key account", 0, func(t *testing.T, f *cvpTokenStore) {
			f.live(t, f.valid("a"))
			f.backup(t, "sk-ant-api03-key")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCVPTokenStore(t)
			tc.setup(t, f)
			auth := CVPToken(context.Background(), f.s, tc.num)
			if auth.Token != tc.token || auth.Reason != tc.reason || f.refreshes != tc.refreshes {
				t.Fatalf("token %q, reason %q, %d refreshes; want %q, %q, %d", auth.Token, auth.Reason, f.refreshes, tc.token, tc.reason, tc.refreshes)
			}
			email := map[string]string{"1": alice, "2": bob}[tc.num]
			if auth.Key != store.AccountIdentityDigest(email, "") {
				t.Fatalf("key %q is not Account-%s's identity", auth.Key, tc.num)
			}
		})
	}
}

// A session that started on the account after its owner was read leaves an
// expired credential to that session: neither the session profile's nor the
// backup's is refreshed (inactiveCVPToken, past the owner read).
func TestInactiveCVPTokenLeavesAnExpiredTokenToItsSession(t *testing.T) {
	for _, tc := range []struct {
		name    string
		profile bool
	}{{"the session profile's credential", true}, {"the backup", false}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCVPTokenStore(t)
			f.live(t, f.valid("a"))
			backup := f.valid("b")
			if tc.profile {
				f.sessionProfile(t, f.expired("s"), bob, false)
			} else {
				backup = f.expired("b")
			}
			f.backup(t, backup)
			makeLiveSession(t, f.s, "2", bob)
			auth := inactiveCVPToken(context.Background(), f.s, AccountInfo{Number: 2, Email: bob, Creds: backup})
			if auth.Token != "" || auth.Reason != cvpLiveRefreshes || f.refreshes != 0 {
				t.Fatalf("token %q, reason %q, %d refreshes", auth.Token, auth.Reason, f.refreshes)
			}
		})
	}
}

// A live login that changed after it was read is not refreshed; the guard's
// reason is the check's (activeCVPToken, past the roster read).
func TestActiveCVPTokenSaysWhyTheGuardDeclined(t *testing.T) {
	f := newCVPTokenStore(t)
	held := f.expired("a")
	f.live(t, held)
	writeActiveCreds(t, f.s, f.valid("x"))
	auth := activeCVPToken(context.Background(), f.s, AccountInfo{Number: 1, Email: alice, IsActive: true, Creds: held})
	if auth.Token != "" || auth.Reason != store.ErrLiveChanged.Error() || f.refreshes != 0 {
		t.Fatalf("token %q, reason %q, %d refreshes", auth.Token, auth.Reason, f.refreshes)
	}
}

// A refresh answered invalid_grant is a strike in the usage store, as the
// usage fetch records it: the next check sends no refresh.
func TestCheckCVPCountsADeadRefresh(t *testing.T) {
	for _, num := range []string{"1", "2"} {
		t.Run("Account-"+num, func(t *testing.T) {
			f := newCVPTokenStore(t)
			f.live(t, f.valid("a"))
			f.backup(t, f.valid("b"))
			if num == "1" {
				f.live(t, f.expired("a"))
			} else {
				f.backup(t, f.expired("b"))
			}
			f.refresh = oauth.RefreshOutcome{Error: oauth.ErrInvalidGrant}
			for range 5 {
				if r, offline := CheckCVP(context.Background(), f.s, num); r.Known() || offline {
					t.Fatalf("a dead login: %+v, no answer %v", r, offline)
				}
				f.clk.Advance(time.Hour)
			}
			if f.refreshes != 1 {
				t.Fatalf("%d refreshes of a dead refresh token, want 1", f.refreshes)
			}
			email := map[string]string{"1": alice, "2": bob}[num]
			if e := f.s.Usage.Entries(map[string]usage.Identity{num: {Email: email}})[num]; !e.TokenDead() {
				t.Fatalf("no strike recorded: %+v", e)
			}
			if r, _ := cvp.Lookup(f.s.BackupDir(), store.AccountIdentityDigest(email, "")); r.Reason != cvpDeadLogin {
				t.Fatalf("kept %+v", r)
			}
		})
	}
}

// The answer is kept under the identity whose credential asked: a slot
// re-assigned between two roster reads cannot put one account's catalog
// under another's key.
func TestCheckCVPKeepsTheAnswerUnderTheAskingIdentity(t *testing.T) {
	f := newCVPTokenStore(t)
	f.live(t, f.valid("a"))
	f.backup(t, f.valid("b"))
	writeBackup(t, f.s, "2", "carol@example.com", f.valid("c"), `{"oauthAccount":{"emailAddress":"carol@example.com"}}`)
	f.s.OAuth = &oauth.FakeClient{ModelCatalogFn: func(_ context.Context, token string) (*oauth.ModelCatalog, error) {
		if token == "at-b" {
			return catalogGrant, nil
		}
		return catalogNone, nil
	}}
	reassigned := strings.Replace(mustRead(t, f.s.SequenceFile), bob, "carol@example.com", 1)
	reads := 0
	store.ObserveRosterRead = func() {
		if reads++; reads == 2 {
			if err := os.WriteFile(f.s.SequenceFile, []byte(reassigned), 0o600); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { store.ObserveRosterRead = nil })
	if _, _ = CheckCVP(context.Background(), f.s, "2"); reads < 2 {
		t.Fatalf("the roster was read %d times; the test needs a re-assignment after the first", reads)
	}
	bobs, bobOK := cvp.Lookup(f.s.BackupDir(), store.AccountIdentityDigest(bob, ""))
	carols, carolOK := cvp.Lookup(f.s.BackupDir(), store.AccountIdentityDigest("carol@example.com", ""))
	if bobOK == carolOK || bobOK && !bobs.OffersMythos() || carolOK && carols.OffersMythos() {
		t.Fatalf("bob %+v (%v), carol %+v (%v): each answer belongs to the account that asked", bobs, bobOK, carols, carolOK)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// A check that keeps the same answer and failure logs at debug; a changed
// answer or a new failure reason logs at info.
func TestCheckCVPLogsOnlyAChangeAtInfo(t *testing.T) {
	f := newCVPTokenStore(t)
	f.live(t, f.valid("a"))
	f.backup(t, f.valid("b"))
	fail := false
	f.s.OAuth = &oauth.FakeClient{ModelCatalogFn: func(context.Context, string) (*oauth.ModelCatalog, error) {
		if fail {
			return nil, &oauth.HTTPError{Code: 503}
		}
		return catalogGrant, nil
	}}
	line := "Model catalog of Account-2: "
	infos := func() int {
		return logCount(t, f.s, logging.LevelInfo, line+"CVP granted (Defense Access)") + logCount(t, f.s, logging.LevelInfo, line+"unknown: model catalog: HTTP 503")
	}
	steps := []struct {
		fail  bool
		infos int
	}{{false, 1}, {false, 1}, {true, 2}, {true, 2}, {false, 3}}
	for i, step := range steps {
		fail = step.fail
		CheckCVP(context.Background(), f.s, "2")
		if got := infos(); got != step.infos {
			t.Fatalf("after check %d: %d info lines, want %d", i+1, got, step.infos)
		}
		f.clk.Advance(time.Hour)
	}
}

// Only a check the network gave no answer is no answer: a transport failure
// or a refresh without a verdict; an HTTP status and a check without a token
// are answers enough to go on.
func TestCheckCVPSaysWhenTheNetworkGaveNoAnswer(t *testing.T) {
	refused := &url.Error{Op: "Get", URL: "https://example.invalid", Err: &net.OpError{Op: "dial", Err: errors.New("connection refused")}}
	for _, tc := range []struct {
		name     string
		err      error
		expired  bool
		refresh  string
		noAnswer bool
	}{
		{"a transport failure", refused, false, "", true},
		{"a timeout", context.DeadlineExceeded, false, "", true},
		{"an HTTP status", &oauth.HTTPError{Code: 503}, false, "", false},
		{"a refresh without a verdict", nil, true, oauth.ErrTransient, true},
		{"a dead refresh token", nil, true, oauth.ErrInvalidGrant, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCVPTokenStore(t)
			f.live(t, f.valid("a"))
			f.backup(t, f.valid("b"))
			if tc.expired {
				f.backup(t, f.expired("b"))
				f.refresh = oauth.RefreshOutcome{Error: tc.refresh}
			}
			client := f.s.OAuth.(*oauth.FakeClient)
			client.ModelCatalogFn = func(context.Context, string) (*oauth.ModelCatalog, error) { return nil, tc.err }
			if _, noAnswer := CheckCVP(context.Background(), f.s, "2"); noAnswer != tc.noAnswer {
				t.Fatalf("no answer %v, want %v", noAnswer, tc.noAnswer)
			}
		})
	}
}

// The families the list shows a catalog offers are the ones that decide
// Mythos and Fable: one matcher.
func TestOfferedFamiliesAreWhatDecides(t *testing.T) {
	for _, models := range [][]string{
		{"CLAUDE-MYTHOS-5-2"},
		{"us.anthropic.claude-fable-5-2-v1:0", "claude-opus-5-5"},
		{"claude-mythos-", "claude-sonnet-5-5"},
	} {
		r := cvp.Result{Status: cvp.None, Models: models}
		offered := OfferedFamilies(r)
		if slices.Contains(offered, "mythos") != r.OffersMythos() || slices.Contains(offered, "fable") != r.OffersFable() {
			t.Errorf("%v: offered %v, Mythos %v, Fable %v", models, offered, r.OffersMythos(), r.OffersFable())
		}
	}
}

// A known answer outlives every check that gets no token: after 49 hours of
// hourly checks while an idle session owns the live login with an expired
// token, the grant still decides Mythos and the Mythos selection stays.
func TestAKnownAnswerOutlivesChecksWithoutAToken(t *testing.T) {
	f := newCVPTokenStore(t)
	f.live(t, oauthCreds("at-a", "rt-a", f.clk.Now().Add(8*time.Hour).UnixMilli()))
	asked := 0
	f.s.OAuth = &oauth.FakeClient{ModelCatalogFn: func(context.Context, string) (*oauth.ModelCatalog, error) {
		asked++
		return catalogGrant, nil
	}}
	if r, _ := CheckCVP(context.Background(), f.s, "1"); r.Status != cvp.Granted {
		t.Fatalf("first check %+v", r)
	}
	login := store.MythosLoginDir(f.s.BackupDir(), alice, "")
	if err := os.MkdirAll(login, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(login, ccfile.CredentialsFileName), []byte(f.valid("m")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SelectMythosLogin(f.s.BackupDir(), login); err != nil {
		t.Fatal(err)
	}
	makeLiveSession(t, f.s, "1", alice)
	for range 49 {
		f.clk.Advance(time.Hour)
		CheckCVP(context.Background(), f.s, "1")
	}
	data, _ := f.s.ReadSequence()
	r, _ := f.s.CVPResult(data, "1")
	if asked != 1 || r.Status != cvp.Granted || r.FailedAt == nil || r.Failure != skipOwnerExpired || !f.s.MythosFor(data, "1") {
		t.Fatalf("after 49 hours: %d requests, %+v, Mythos %v", asked, r, f.s.MythosFor(data, "1"))
	}
	if err := f.s.ClearInvalidMythosSelection(data); err != nil {
		t.Fatal(err)
	}
	if selected, err := store.SelectedMythosDigest(f.s.BackupDir()); err != nil || selected != filepath.Base(login) {
		t.Fatalf("the Mythos selection went: %q, %v", selected, err)
	}
}
