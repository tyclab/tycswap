//go:build linux

package switching

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/store"
)

// TestConfigReadErrorNotFoundOnlyForENOENT: a non-ENOENT read error on
// ~/.claude.json (here: a directory at the path) must NOT be misreported as
// "Claude config file not found" — it surfaces with the real cause. Only a
// genuine absence maps to "not found" (FINDING 10).
func TestConfigReadErrorNotFoundOnlyForENOENT(t *testing.T) {
	// A real EISDIR-class error: reading a directory as a file, matching how
	// readConfigText would fail if ~/.claude.json were a directory.
	dir := t.TempDir()
	_, dirErr := os.ReadFile(dir)
	if dirErr == nil {
		t.Fatal("reading a directory should have errored")
	}
	err := configReadError(dirErr)
	if err == nil {
		t.Fatal("configReadError(dir read error) = nil")
	}
	if strings.Contains(err.Error(), "not found") {
		t.Fatalf("directory read error misreported as not-found: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "Failed to read Claude config") {
		t.Fatalf("error should carry the real cause, got %q", err.Error())
	}
	// The underlying cause is preserved on the chain.
	if !errorsIsCause(err, dirErr) {
		t.Fatalf("underlying cause not wrapped: %v", err)
	}

	// A genuine absence still maps to the "not found" message.
	missing := os.ErrNotExist
	nf := configReadError(missing)
	if !strings.Contains(nf.Error(), "Claude config file not found") {
		t.Fatalf("ENOENT should map to not-found, got %q", nf.Error())
	}
	if cerr.TypeName(nf) != "ConfigError" {
		t.Fatalf("want ConfigError kind, got %q", cerr.TypeName(nf))
	}
}

// errorsIsCause reports whether target is somewhere in err's Unwrap chain.
func errorsIsCause(err, target error) bool {
	for e := err; e != nil; {
		if e == target {
			return true
		}
		u, ok := e.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		e = u.Unwrap()
	}
	return false
}

// TestSwitchEmptyCurrentCredsGuard: an empty active-credential read must NOT
// overwrite the departing slot's backup — the switch fails with a
// CredentialReadError.
func TestSwitchEmptyCurrentCredsGuard(t *testing.T) {
	s := newTestStore(t, nil)
	ca := oauthCreds("acc-a", "ref-a")
	cb := oauthCreds("acc-b", "ref-b")
	writeSeq(t, s, seqData(ptrInt(1), []int{1, 2}, map[string]json.RawMessage{
		"1": record(map[string]any{"email": "a@x.com", "organizationUuid": ""}),
		"2": record(map[string]any{"email": "b@x.com", "organizationUuid": ""}),
	}))
	seedBackup(t, s, "1", "a@x.com", ca, "")
	seedBackup(t, s, "2", "b@x.com", cb, "")
	seedLive(t, s, "a@x.com", "", "") // empty live credential

	_, err := SwitchTo(s, "2", true, false)
	if err == nil || !strings.Contains(err.Error(), "Current account credential is empty") {
		t.Fatalf("err = %v, want CredentialReadError(empty)", err)
	}
	// The outgoing slot's backup is intact.
	if got, _ := s.ReadAccountCredentials("1", "a@x.com"); got != ca {
		t.Fatalf("outgoing backup was clobbered by an empty-read switch")
	}
}

// TestSwitchUnreadableActiveCredentialsGuard: an unreadable active credentials
// file prevents the switch and leaves live bytes, backup, roster, and settings
// intact across normal switches, missing-config direct activation, and
// endpoint switches.
func TestSwitchUnreadableActiveCredentialsGuard(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod 0000 requires non-root POSIX")
	}
	assertCredUnchanged := func(t *testing.T, credPath, want string) {
		t.Helper()
		if err := os.Chmod(credPath, 0o600); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(credPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != want {
			t.Fatalf("live credentials changed: got %q, want %q", string(raw), want)
		}
	}

	t.Run("normal switch", func(t *testing.T) {
		s := newTestStore(t, nil)
		ca := oauthCreds("acc-a", "ref-a")
		cb := oauthCreds("acc-b", "ref-b")
		liveNewer := oauthCreds("acc-a-newer", "ref-a-newer")
		writeSeq(t, s, seqData(ptrInt(1), []int{1, 2}, map[string]json.RawMessage{
			"1": record(map[string]any{"email": "a@x.com", "organizationUuid": ""}),
			"2": record(map[string]any{"email": "b@x.com", "organizationUuid": ""}),
		}))
		seedBackup(t, s, "1", "a@x.com", ca, "")
		seedBackup(t, s, "2", "b@x.com", cb, "")
		seedLive(t, s, "a@x.com", "", liveNewer)

		credPath := paths.GetCredentialsPath()
		if err := os.Chmod(credPath, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(credPath, 0o600) })

		_, err := SwitchTo(s, "2", true, false)
		if err == nil || cerr.TypeName(err) != "CredentialReadError" {
			t.Fatalf("err = %v, want CredentialReadError", err)
		}
		assertCredUnchanged(t, credPath, liveNewer)
		if got, _ := s.ReadAccountCredentials("1", "a@x.com"); got != ca {
			t.Fatalf("outgoing backup was clobbered by an unreadable-credentials switch")
		}
		data, rerr := s.ReadSequence()
		if rerr != nil || data == nil || data.ActiveAccountNumber == nil || *data.ActiveAccountNumber != 1 {
			t.Fatalf("activeAccountNumber = %v (err=%v), want 1", data, rerr)
		}
	})

	t.Run("missing config direct activation", func(t *testing.T) {
		s := newTestStore(t, nil)
		ca := oauthCreds("acc-a", "ref-a")
		cb := oauthCreds("acc-b", "ref-b")
		liveNewer := oauthCreds("acc-a-newer", "ref-a-newer")
		writeSeq(t, s, seqData(ptrInt(1), []int{1, 2}, map[string]json.RawMessage{
			"1": record(map[string]any{"email": "a@x.com", "organizationUuid": ""}),
			"2": record(map[string]any{"email": "b@x.com", "organizationUuid": ""}),
		}))
		seedBackup(t, s, "1", "a@x.com", ca, "")
		seedBackup(t, s, "2", "b@x.com", cb, "")
		seedLive(t, s, "a@x.com", "", liveNewer)
		if err := os.Remove(paths.GetGlobalConfigPath()); err != nil {
			t.Fatal(err)
		}

		credPath := paths.GetCredentialsPath()
		if err := os.Chmod(credPath, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(credPath, 0o600) })

		_, err := SwitchTo(s, "2", true, false)
		if err == nil || cerr.TypeName(err) != "CredentialReadError" {
			t.Fatalf("err = %v, want CredentialReadError", err)
		}
		assertCredUnchanged(t, credPath, liveNewer)
		if got, _ := s.ReadAccountCredentials("1", "a@x.com"); got != ca {
			t.Fatalf("backup 1 changed")
		}
		data, rerr := s.ReadSequence()
		if rerr != nil || data == nil || data.ActiveAccountNumber == nil || *data.ActiveAccountNumber != 1 {
			t.Fatalf("activeAccountNumber = %v (err=%v), want 1", data, rerr)
		}
	})

	// A readable live login the config names no account for: the activation
	// stashes it, and refuses without --force when the stash cannot be written.
	t.Run("missing config direct activation with a readable live login", func(t *testing.T) {
		setup := func(t *testing.T) (*store.Store, string, string) {
			s := newTestStore(t, nil)
			cb := oauthCreds("acc-b", "ref-b")
			live := oauthCreds("acc-other", "ref-other")
			writeSeq(t, s, seqData(ptrInt(1), []int{1, 2}, map[string]json.RawMessage{
				"1": record(map[string]any{"email": "a@x.com", "organizationUuid": ""}),
				"2": record(map[string]any{"email": "b@x.com", "organizationUuid": ""}),
			}))
			seedBackup(t, s, "1", "a@x.com", oauthCreds("acc-a", "ref-a"), "")
			seedBackup(t, s, "2", "b@x.com", cb, "")
			seedLive(t, s, "a@x.com", "", live)
			if err := os.WriteFile(paths.GetGlobalConfigPath(), []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}
			return s, cb, live
		}

		t.Run("stashes the replaced login", func(t *testing.T) {
			s, cb, _ := setup(t)
			if _, err := SwitchTo(s, "2", true, false); err != nil {
				t.Fatalf("SwitchTo: %v", err)
			}
			if got := readActiveCreds(t, s); oauth.ExtractAccessToken(got) != oauth.ExtractAccessToken(cb) {
				t.Fatalf("live = %q, want account 2", got)
			}
			entries := unclaimedEntries(t, s)
			if len(entries) != 1 || oauth.ExtractAccessToken(entries[0]) != "acc-other" {
				t.Fatalf("stash = %v, want one entry holding the replaced login", entries)
			}
		})

		t.Run("refuses when the stash cannot be written", func(t *testing.T) {
			s, _, live := setup(t)
			if err := os.Chmod(s.CredentialsDir, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(s.CredentialsDir, 0o700) })

			_, err := SwitchTo(s, "2", true, false)
			if err == nil || cerr.TypeName(err) != "SwitchError" || !strings.Contains(err.Error(), "Could not preserve the live credential") {
				t.Fatalf("err = %v, want the SwitchError of a failed safety copy", err)
			}
			assertCredUnchanged(t, paths.GetCredentialsPath(), live)
		})
	})

	t.Run("switch away from endpoint", func(t *testing.T) {
		s := newTestStore(t, nil)
		endpointSeat(t, s)
		ApproveAPIKeySwitch("3")
		switchTo(t, s, "3", false)
		credPath := paths.GetCredentialsPath()
		seatOnly := `{"mcpOAuth":{"srv":{"accessToken":"seat-tok"}}}`
		if err := os.MkdirAll(filepath.Dir(credPath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(credPath, []byte(seatOnly), 0o600); err != nil {
			t.Fatal(err)
		}
		before := seatFiles(t, s)
		if err := os.Chmod(credPath, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(credPath, 0o600) })

		_, err := SwitchTo(s, "1", true, false)
		if err == nil || cerr.TypeName(err) != "CredentialReadError" {
			t.Fatalf("err = %v, want CredentialReadError", err)
		}
		assertCredUnchanged(t, credPath, seatOnly)
		for p, b := range before {
			if got := seatFiles(t, s)[p]; got != b {
				t.Errorf("%s changed: %s", filepath.Base(p), got)
			}
		}
		if got := activeNum(t, s); got != 3 {
			t.Errorf("active = %d, want 3", got)
		}
	})
}

// TestSwitchForeignCredentialPreserved: when the live credential resolves
// (via the profile endpoint) to a DIFFERENT managed slot than the config
// names, that slot is the live one: a rotation landing on it
// repairs the config, the credential is backed into its own slot, and the
// config's slot's backup stays intact (issue #117).
func TestSwitchForeignCredentialPreserved(t *testing.T) {
	fake := &oauth.FakeClient{
		ProfileFn: func(_ context.Context, accessToken string) *oauth.Identity {
			if accessToken == "live-access" {
				return &oauth.Identity{UUID: "uuid-2", Email: "b@x.com", OrgUUID: ""}
			}
			return nil
		},
	}
	s := newTestStore(t, fake)

	backup1 := oauthCreds("a1", "ref1")
	backup2 := oauthCreds("b2", "ref2")
	liveCreds := oauthCreds("live-access", "ref-live") // belongs to account 2 by identity
	recs := map[string]json.RawMessage{
		"1": record(map[string]any{"email": "a@x.com", "organizationUuid": "", "uuid": "uuid-1"}),
		"2": record(map[string]any{"email": "b@x.com", "organizationUuid": "", "uuid": "uuid-2"}),
	}
	writeSeq(t, s, seqData(ptrInt(1), []int{1, 2}, recs))
	seedBackup(t, s, "1", "a@x.com", backup1, "")
	seedBackup(t, s, "2", "b@x.com", backup2, "")
	// Live login says account 1 (email a@x.com) but the live bytes are foreign.
	seedLive(t, s, "a@x.com", "", liveCreds)

	out, err := Switch(s, nil, true)
	if err != nil {
		t.Fatalf("Switch: %v", err)
	}
	m := asMap(t, out)
	if m["reason"] != "config-repaired" || refField(t, m, "from") != 2 || refField(t, m, "to") != 2 {
		t.Fatalf("reason %v from %v to %v, want the config repaired for the credential's slot 2", m["reason"], m["from"], m["to"])
	}
	if acct, _ := liveConfig(t, s)["oauthAccount"].(map[string]any); acct["emailAddress"] != "b@x.com" {
		t.Fatalf("live config names %v, want b@x.com", acct)
	}
	// Slot 1's backup was never written with slot 2's credential.
	if got, _ := s.ReadAccountCredentials("1", "a@x.com"); got != backup1 {
		t.Fatalf("Account-1 backup was poisoned with the foreign credential")
	}
	// The credential was preserved in its own slot, so nothing is stashed.
	if got, _ := s.ReadAccountCredentials("2", "b@x.com"); got != liveCreds {
		t.Fatalf("Account-2 backup = %s, want the live credential", got)
	}
	if stashed, _ := s.Creds.ListUnclaimed(); len(stashed) != 0 {
		t.Fatalf("stashed %v, want nothing", stashed)
	}
	if got := readActiveCreds(t, s); got != liveCreds {
		t.Fatalf("the live credential changed: %s", got)
	}
}

// mcpSwitchFixture seeds two managed accounts, slot 1 live, with the seat's MCP
// server login in the live credentials file (not in any backup).
func mcpSwitchFixture(t *testing.T) (s *store.Store, backup1, backup2, live string) {
	t.Helper()
	s = newTestStore(t, nil)
	backup1 = oauthCreds("a1", "ref1")
	backup2 = oauthCreds("b2", "ref2")
	live = withMCPOAuth(t, backup1, "srv|1111", "mcp-live")
	recs := map[string]json.RawMessage{
		"1": record(map[string]any{"email": "a@x.com", "organizationUuid": "", "uuid": "uuid-1"}),
		"2": record(map[string]any{"email": "b@x.com", "organizationUuid": "", "uuid": "uuid-2"}),
	}
	writeSeq(t, s, seqData(ptrInt(1), []int{1, 2}, recs))
	seedBackup(t, s, "1", "a@x.com", backup1, "")
	seedBackup(t, s, "2", "b@x.com", backup2, "")
	seedLive(t, s, "a@x.com", "", live)
	return s, backup1, backup2, live
}

// TestSwitchKeepsLiveMCPOAuth: a normal switch writes the target's account
// blob with the live mcpOAuth carried over it, so the seat's MCP server logins
// survive the change of Claude account.
func TestSwitchKeepsLiveMCPOAuth(t *testing.T) {
	s, backup1, _, _ := mcpSwitchFixture(t)
	if _, err := SwitchTo(s, "2", true, false); err != nil {
		t.Fatalf("SwitchTo: %v", err)
	}
	got := readActiveCreds(t, s)
	if oauth.ExtractAccessToken(got) != "b2" {
		t.Fatalf("live account after the switch = %q, want account 2", got)
	}
	if mcpTokenOf(t, got, "srv|1111") != "mcp-live" {
		t.Fatalf("the live mcpOAuth did not survive the switch: %s", got)
	}
	// The outgoing slot's backup holds the account only — the live file only
	// gained mcpOAuth, so the classifier saw own-bytes and left the stored
	// bytes alone.
	stored, _ := s.ReadAccountCredentials("1", "a@x.com")
	if stored != backup1 {
		t.Fatalf("outgoing backup = %q, want the untouched %q", stored, backup1)
	}
	if hasMCPOAuth(t, stored) {
		t.Fatalf("outgoing backup carries the seat's mcpOAuth: %s", stored)
	}
}

// TestSwitchBacksUpTheAccountOnly: when the outgoing credential does need a
// backup (its access token rotated), the backup still carries no mcpOAuth.
func TestSwitchBacksUpTheAccountOnly(t *testing.T) {
	s, _, _, _ := mcpSwitchFixture(t)
	rotated := withMCPOAuth(t, oauthCreds("a1-rotated", "ref1"), "srv|1111", "mcp-live")
	seedLive(t, s, "a@x.com", "", rotated)
	if _, err := SwitchTo(s, "2", true, false); err != nil {
		t.Fatalf("SwitchTo: %v", err)
	}
	stored, _ := s.ReadAccountCredentials("1", "a@x.com")
	if oauth.ExtractAccessToken(stored) != "a1-rotated" {
		t.Fatalf("outgoing backup = %q, want the rotated account", stored)
	}
	if hasMCPOAuth(t, stored) {
		t.Fatalf("outgoing backup carries the seat's mcpOAuth: %s", stored)
	}
	if mcpTokenOf(t, readActiveCreds(t, s), "srv|1111") != "mcp-live" {
		t.Fatal("the live mcpOAuth did not survive the switch")
	}
}

// TestDirectActivateKeepsLiveMCPOAuth: the direct-activation path (--force,
// also what `add --login --switch` takes) carries the live mcpOAuth too.
func TestDirectActivateKeepsLiveMCPOAuth(t *testing.T) {
	s, _, _, _ := mcpSwitchFixture(t)
	if _, err := SwitchTo(s, "2", true, true); err != nil {
		t.Fatalf("SwitchTo --force: %v", err)
	}
	got := readActiveCreds(t, s)
	if oauth.ExtractAccessToken(got) != "b2" {
		t.Fatalf("live account after the activation = %q, want account 2", got)
	}
	if mcpTokenOf(t, got, "srv|1111") != "mcp-live" {
		t.Fatalf("the live mcpOAuth did not survive the activation: %s", got)
	}
	// The displaced live login is stashed account-only.
	for _, entry := range unclaimedEntries(t, s) {
		if hasMCPOAuth(t, entry) {
			t.Fatalf("the unclaimed stash carries the seat's mcpOAuth: %s", entry)
		}
		if oauth.ExtractAccessToken(entry) != "a1" {
			t.Fatalf("stash = %q, want the displaced account", entry)
		}
	}
	if len(unclaimedEntries(t, s)) != 1 {
		t.Fatalf("want one stash entry for the displaced login")
	}
}

// TestDirectActivateSameAccountWithMCPOAuthStashesNothing: forcing the active
// account back on when the live file differs from its backup only by mcpOAuth
// displaces nothing, so nothing is stashed.
func TestDirectActivateSameAccountWithMCPOAuthStashesNothing(t *testing.T) {
	s, _, _, _ := mcpSwitchFixture(t)
	if _, err := SwitchTo(s, "1", true, true); err != nil {
		t.Fatalf("SwitchTo --force: %v", err)
	}
	if n := len(unclaimedEntries(t, s)); n != 0 {
		t.Fatalf("%d stash entries, want none: only mcpOAuth differed", n)
	}
	if mcpTokenOf(t, readActiveCreds(t, s), "srv|1111") != "mcp-live" {
		t.Fatal("the live mcpOAuth did not survive the re-activation")
	}
}

// unclaimedEntries decodes every stash entry file under the credentials dir.
func unclaimedEntries(t *testing.T, s *store.Store) []string {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(s.CredentialsDir, ".unclaimed-*.enc"))
	var out []string
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil {
			t.Fatalf("stash entry %s: %v", p, err)
		}
		out = append(out, string(dec))
	}
	return out
}

// TestSwitchRollbackRestoresLiveBytesVerbatim: a failure after the credential
// write rolls the live file back to the exact pre-switch bytes — WriteActive,
// not the splice.
func TestSwitchRollbackRestoresLiveBytesVerbatim(t *testing.T) {
	s, _, _, live := mcpSwitchFixture(t)
	// Step 4 fails after credentials_written: the target's stored config has no
	// oauthAccount to splice into the live ~/.claude.json.
	if err := s.WriteAccountConfig("2", "b@x.com", `{"other": 1}`); err != nil {
		t.Fatal(err)
	}
	_, err := SwitchTo(s, "2", true, false)
	if err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("err = %v, want a rolled-back switch failure", err)
	}
	if got := readActiveCreds(t, s); got != live {
		t.Fatalf("rollback wrote\n%s\nwant the original live bytes verbatim\n%s", got, live)
	}
}

// The stored login of a later sign-in stays, and the live one is stashed
// instead of dropped, also where the profile endpoint names it the account's
// own: a sign-in days after another can name an earlier end.
func TestSwitchKeepsALaterStoredSignIn(t *testing.T) {
	ending := func(name string, ms string) string {
		return strings.Replace(oauthCreds("at-"+name, "rt-"+name), `"claudeAiOauth":{`, `"claudeAiOauth":{"refreshTokenExpiresAt":`+ms+`,`, 1)
	}
	for name, client := range map[string]*oauth.FakeClient{
		"offline": {},
		"the profile endpoint names the account": {ProfileFn: func(_ context.Context, token string) *oauth.Identity {
			if token != "at-in-use" {
				return nil
			}
			return &oauth.Identity{Email: "one@example.com", OrgUUID: "org-one"}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestStore(t, client)
			inUse, stored := ending("in-use", "1799913600000"), ending("stored", "1800000000000")
			seedBackup(t, s, "1", "one@example.com", stored, "org-one")
			seedBackup(t, s, "2", "two@example.com", oauthCreds("at-2", "rt-2"), "org-two")
			seedLive(t, s, "one@example.com", "org-one", inUse)
			writeSeq(t, s, seqData(ptrInt(1), []int{1, 2}, map[string]json.RawMessage{
				"1": record(map[string]any{"email": "one@example.com", "organizationUuid": "org-one"}),
				"2": record(map[string]any{"email": "two@example.com", "organizationUuid": "org-two"}),
			}))
			if _, err := SwitchTo(s, "2", true, false); err != nil {
				t.Fatal(err)
			}
			if live := readActiveCreds(t, s); !strings.Contains(live, "rt-2") {
				t.Fatalf("live login %s", live)
			}
			if got, _ := s.ReadAccountCredentials("1", "one@example.com"); !oauth.SameAccountBlock(got, stored) {
				t.Errorf("stored login %s, want the later sign-in's", got)
			}
			if entries := unclaimedEntries(t, s); len(entries) != 1 || !strings.Contains(entries[0], "rt-in-use") {
				t.Errorf("stash %q, want the login that was in use", entries)
			}
		})
	}
}
