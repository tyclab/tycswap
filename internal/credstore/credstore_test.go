//go:build linux

// Tests for the credential store: .enc reads with the corrupt/empty/whitespace
// fall-through matrix, the .prev one-generation lifecycle, the fail-closed
// strict clear, the entry-before-manifest unclaimed stash, and the classifiers.

package credstore

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/testutil"
)

func newStore(t *testing.T, credDir string, clk clock.Clock) *FileKeychainStore {
	t.Helper()
	if clk == nil {
		clk = clock.System{}
	}
	log := logging.New(t.TempDir(), false)
	return New(Config{CredentialsDir: credDir}, clk, log)
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// -- classifiers ---------------------------------------------------------------

func TestLooksLikeAPIKey(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"empty", "", false},
		{"api key", "sk-ant-api03-abc", true},
		{"api key with whitespace", "  sk-ant-api03-abc  ", true},
		{"oauth setup token", "sk-ant-oat01-abc", false},
		{"oauth json", `{"claudeAiOauth": {"accessToken": "x"}}`, false},
		{"json containing key", `{"key":"sk-ant-api03-abc"}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LooksLikeAPIKey(tc.in); got != tc.want {
				t.Fatalf("LooksLikeAPIKey(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestApprovedForm(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"long key last 20", "sk-ant-api03-0123456789ABCDEFGHIJ", "0123456789ABCDEFGHIJ"},
		{"short key whole", "short", "short"},
		{"exactly 20", "01234567890123456789", "01234567890123456789"},
		{"strips whitespace then last 20", "  sk-ant-api03-XXXXXXXXXXXXXXXXXXXX  ", "XXXXXXXXXXXXXXXXXXXX"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ApprovedForm(tc.in); got != tc.want {
				t.Fatalf("ApprovedForm(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestApprovedForm_LastTwenty(t *testing.T) {
	key := "sk-ant-api03-abcdefghijklmnopqrstuvwxyz" // > 20 chars
	got := ApprovedForm(key)
	want := key[len(key)-20:]
	if got != want {
		t.Fatalf("ApprovedForm = %q, want %q", got, want)
	}
	if len(got) != 20 {
		t.Fatalf("approved form length = %d, want 20", len(got))
	}
}

// -- .enc-wins reads + fall-through matrix (Linux) -----------------------------

func TestReadBackup_FixtureDecode(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	credDir := filepath.Join(fh.BackupRoot, "credentials")
	s := newStore(t, credDir, nil)

	cases := []struct {
		num, email, want string
	}{
		{"1", "alice@example.com", `{"claudeAiOauth": {"accessToken": "sk-ant-oat01-AAAAfixture0000000000000000000000000000000000000000", "scopes": ["user:inference"]}}`},
		{"3", "key@example.com", "sk-ant-api03-CCCCfixture000000000000000000000000000000000000000"},
		{"5", "carol@example.com", `{"claudeAiOauth": {"accessToken": "sk-ant-oat01-DDDDfixture0000000000000000000000000000000000000000", "scopes": ["user:inference"]}}`},
	}
	for _, tc := range cases {
		got, err := s.ReadBackup(tc.num, tc.email)
		if err != nil {
			t.Fatalf("ReadBackup(%s): %v", tc.num, err)
		}
		if got != tc.want {
			t.Fatalf("ReadBackup(%s) = %q, want %q", tc.num, got, tc.want)
		}
	}
}

func TestReadBackup_FallThroughMatrix_Linux(t *testing.T) {
	cases := []struct {
		name    string
		content string // raw .enc content; "" means no file
		present bool
		want    string
	}{
		{"valid", b64("hello-creds"), true, "hello-creds"},
		{"corrupt junk falls through", "!!!!", true, ""},
		{"empty falls through", "", true, ""},
		{"whitespace falls through", "   \n\t ", true, ""},
		{"missing", "", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			credDir := t.TempDir()
			s := newStore(t, credDir, nil)
			enc := s.backupEncPath("7", "x@e.com")
			if tc.present {
				writeFile(t, enc, tc.content)
			}
			got, err := s.ReadBackup("7", "x@e.com")
			if err != nil {
				t.Fatalf("ReadBackup: %v", err)
			}
			if got != tc.want {
				t.Fatalf("ReadBackup = %q, want %q", got, tc.want)
			}
		})
	}
}

// -- .prev one-generation lifecycle (file mode) --------------------------------

func TestWriteBackup_PrevLifecycle_FileMode(t *testing.T) {
	const num, email = "2", "bob@e.com"
	credDir := t.TempDir()
	s := newStore(t, credDir, nil)

	// First write: nothing to retain.
	if err := s.WriteBackup(num, email, "gen1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.prevBackupPath(num, email)); err == nil {
		t.Fatal(".prev must not exist after the first write")
	}

	// Second write with a changed value: gen1 retained as .prev.
	if err := s.WriteBackup(num, email, "gen2"); err != nil {
		t.Fatal(err)
	}
	if cur, _ := s.ReadBackup(num, email); cur != "gen2" {
		t.Fatalf("current = %q, want gen2", cur)
	}
	if prev, _ := s.ReadPrev(num, email); prev != "gen1" {
		t.Fatalf("prev = %q, want gen1", prev)
	}

	// Same-value rewrite must not clobber .prev.
	if err := s.WriteBackup(num, email, "gen2"); err != nil {
		t.Fatal(err)
	}
	if prev, _ := s.ReadPrev(num, email); prev != "gen1" {
		t.Fatalf("prev after same-value rewrite = %q, want gen1 (unchanged)", prev)
	}

	// Third distinct write: gen2 becomes the retained generation.
	if err := s.WriteBackup(num, email, "gen3"); err != nil {
		t.Fatal(err)
	}
	if prev, _ := s.ReadPrev(num, email); prev != "gen2" {
		t.Fatalf("prev = %q, want gen2", prev)
	}
}

// -- fail-closed strict clear --------------------------------------------------

func TestDeleteBackupStrict_HappyPath_Linux(t *testing.T) {
	const num, email = "3", "x@e.com"
	credDir := t.TempDir()
	s := newStore(t, credDir, nil)
	writeFile(t, s.backupEncPath(num, email), b64("secret"))

	if err := s.DeleteBackupStrict(num, email); err != nil {
		t.Fatalf("strict clear should succeed: %v", err)
	}
	if _, err := os.Stat(s.backupEncPath(num, email)); err == nil {
		t.Fatal(".enc must be gone after strict clear")
	}
}

func TestDeleteBackupStrict_RemoveFails_Aborts(t *testing.T) {
	const num, email = "3", "x@e.com"
	credDir := t.TempDir()
	s := newStore(t, credDir, nil)
	encPath := s.backupEncPath(num, email)
	if err := os.MkdirAll(filepath.Join(encPath, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}

	err := s.DeleteBackupStrict(num, email)
	if err == nil {
		t.Fatal("DeleteBackupStrict succeeded when backup path cannot be removed")
	}
	if got := cerr.TypeName(err); got != "CredentialError" {
		t.Errorf("error type = %q, want CredentialError (%v)", got, err)
	}
	for _, want := range []string{num, email, "aborting before commit"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want substring %q", err.Error(), want)
		}
	}
}

// -- best-effort delete sweep --------------------------------------------------

func TestDeleteBackup_SweepsLegacyAliasAndPrev(t *testing.T) {
	const email = "sweep@e.com"
	credDir := t.TempDir()
	s := newStore(t, credDir, nil)

	writeFile(t, s.backupEncPath("1", email), b64("c1"))
	writeFile(t, s.prevBackupPath("1", email), b64("p1"))
	writeFile(t, s.backupEncPath("None", email), b64("legacy"))
	writeFile(t, s.prevBackupPath("None", email), b64("legacy-prev"))

	if err := s.DeleteBackup("1", email); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		s.backupEncPath("1", email), s.prevBackupPath("1", email),
		s.backupEncPath("None", email), s.prevBackupPath("None", email),
	} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s should have been swept", filepath.Base(p))
		}
	}
}

// -- unclaimed stash -----------------------------------------------------------

var entryIDRe = regexp.MustCompile(`^\d{8}T\d{6}-[0-9a-f]{12}-[0-9a-f]{6}$`)

func TestWriteUnclaimed_HappyPath(t *testing.T) {
	credDir := t.TempDir()
	clk := testutil.FixedClock(t, "2026-07-17T12:34:56Z")
	s := newStore(t, credDir, clk)

	id, err := s.WriteUnclaimed("live-creds", map[string]any{"reason": "attributed-elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	if !entryIDRe.MatchString(id) {
		t.Fatalf("entry id %q does not match the id schema", id)
	}
	if !strings.HasPrefix(id, "20260717T123456-") {
		t.Fatalf("entry id %q lacks the UTC timestamp prefix", id)
	}

	// Entry file base64-decodes to the raw credentials.
	entry := filepath.Join(credDir, ".unclaimed-"+id+".enc")
	raw, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || string(dec) != "live-creds" {
		t.Fatalf("entry decodes to %q (err=%v), want live-creds", string(dec), err)
	}

	// Manifest carries schemaVersion 1 and the row with createdAt + context.
	mraw, err := os.ReadFile(filepath.Join(credDir, ".unclaimed-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SchemaVersion int                       `json:"schemaVersion"`
		Entries       map[string]map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(mraw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != 1 {
		t.Fatalf("schemaVersion = %d, want 1", doc.SchemaVersion)
	}
	row, ok := doc.Entries[id]
	if !ok {
		t.Fatalf("manifest missing entry %s", id)
	}
	if row["createdAt"] != "2026-07-17T12:34:56Z" {
		t.Fatalf("createdAt = %v, want 2026-07-17T12:34:56Z", row["createdAt"])
	}
	if row["reason"] != "attributed-elsewhere" {
		t.Fatalf("context not merged: %v", row["reason"])
	}

	// A second stash appends without losing the first.
	id2, err := s.WriteUnclaimed("live-creds-2", nil)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListUnclaimed()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := list[id]; !ok {
		t.Fatal("first entry lost after second stash")
	}
	if _, ok := list[id2]; !ok {
		t.Fatal("second entry missing")
	}
}

func TestWriteUnclaimed_EntryWrittenBeforeManifest(t *testing.T) {
	credDir := t.TempDir()
	clk := testutil.FixedClock(t, "2026-07-17T12:34:56Z")
	s := newStore(t, credDir, clk)

	// Make the manifest write fail while entry writes still succeed: the manifest
	// path is a non-empty directory (no rename can replace it), and so is the
	// corrupt-aside target (so the aside move also fails and can't clear it).
	// A regular file there would not do on Windows, where a rename replaces it.
	manifest := filepath.Join(credDir, ".unclaimed-manifest.json")
	aside := manifest + ".corrupt-" + itoa(clk.Now().Unix())
	for _, dir := range []string{manifest, aside} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "blocker"), "blocker")
	}

	_, err := s.WriteUnclaimed("orphan-creds", nil)
	if err == nil {
		t.Fatal("expected the manifest write to fail")
	}

	// The entry bytes were persisted before the manifest attempt (an entry
	// without metadata is recoverable; a manifest row without bytes is not).
	matches, _ := filepath.Glob(filepath.Join(credDir, ".unclaimed-*.enc"))
	if len(matches) != 1 {
		t.Fatalf("want exactly 1 orphan entry file, got %d", len(matches))
	}
	raw, _ := os.ReadFile(matches[0])
	dec, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if string(dec) != "orphan-creds" {
		t.Fatalf("orphan entry decodes to %q, want orphan-creds", string(dec))
	}
}

func TestListUnclaimed_OrphanRecovery(t *testing.T) {
	credDir := t.TempDir()
	clk := testutil.FixedClock(t, "2026-07-17T12:34:56Z")
	s := newStore(t, credDir, clk)

	id, err := s.WriteUnclaimed("creds", map[string]any{"k": "v"})
	if err != nil {
		t.Fatal(err)
	}
	// Lose the manifest; the entry file remains and must still be listed.
	if err := os.Remove(filepath.Join(credDir, ".unclaimed-manifest.json")); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListUnclaimed()
	if err != nil {
		t.Fatal(err)
	}
	row, ok := list[id]
	if !ok {
		t.Fatalf("orphan entry %s not recovered", id)
	}
	if row["createdAt"] != nil {
		t.Fatalf("orphan createdAt = %v, want nil", row["createdAt"])
	}
}

// -- active credential read/write (file mode) ----------------------------------

func TestReadActive_FilePlaintextWins(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	s := newStore(t, t.TempDir(), nil)

	want, err := os.ReadFile(fh.CredentialsFile)
	if err != nil {
		t.Fatal(err)
	}
	val, err := s.ReadActive()
	if err != nil {
		t.Fatal(err)
	}
	if val != string(want) {
		t.Fatalf("ReadActive value mismatch:\n got %q\nwant %q", val, string(want))
	}
}

func TestReadActive_FileReadErrorIsNone(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read 0000-mode files")
	}
	if runtime.GOOS == "windows" {
		t.Skip("chmod 0000 denies no read on Windows; the error path is platform-independent and covered on Linux")
	}
	fh := testutil.BuildFixtureHome(t)
	if err := os.Chmod(fh.CredentialsFile, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(fh.CredentialsFile, 0o600) })

	s := newStore(t, t.TempDir(), nil)
	val, err := s.ReadActive()
	if err == nil {
		t.Fatal("a present-but-unreadable credentials file must surface an error (Python None)")
	}
	if val != "" {
		t.Fatalf("value = %q, want empty on read error", val)
	}
}

func TestReadActive_ManagedKeyFromConfig(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	if err := os.Remove(fh.CredentialsFile); err != nil {
		t.Fatal(err)
	}
	if err := ccfile.UpdateGlobalConfig(func(c map[string]any) { c["primaryApiKey"] = "sk-ant-api03-managed" }); err != nil {
		t.Fatal(err)
	}
	s := newStore(t, t.TempDir(), nil)
	val, err := s.ReadActive()
	if err != nil {
		t.Fatal(err)
	}
	if val != "sk-ant-api03-managed" {
		t.Fatalf("ReadActive = %q, want the managed key", val)
	}
}

func TestWriteActive_OAuthFileMode(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	s := newStore(t, t.TempDir(), nil)

	blob := `{"claudeAiOauth":{"accessToken":"fresh-oauth"}}`
	if err := s.WriteActive(blob); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(fh.CredentialsFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != blob {
		t.Fatalf("credentials file = %q, want %q (raw, verbatim)", string(got), blob)
	}
}

func TestWriteActive_ManagedKeyFileMode(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	s := newStore(t, t.TempDir(), nil)

	key := "sk-ant-api03-ABCDEFGHIJKLMNOPQRSTUVWX" // > 20 chars
	if err := s.WriteActive(key); err != nil {
		t.Fatal(err)
	}
	// primaryApiKey written; approved form recorded; OAuth file cleared.
	cfg, err := ccfile.ReadGlobalConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg["primaryApiKey"] != key {
		t.Fatalf("primaryApiKey = %v, want %q", cfg["primaryApiKey"], key)
	}
	responses, ok := cfg["customApiKeyResponses"].(map[string]any)
	if !ok {
		t.Fatal("customApiKeyResponses missing")
	}
	approved, _ := responses["approved"].([]any)
	if len(approved) != 1 || approved[0] != ApprovedForm(key) {
		t.Fatalf("approved = %v, want [%q]", approved, ApprovedForm(key))
	}
	if _, ok := responses["rejected"]; !ok {
		t.Fatal("rejected list should be present")
	}
	// The OAuth login is cleared; the fixture's MCP server logins are the
	// seat's and stay, alone.
	raw, err := os.ReadFile(fh.CredentialsFile)
	if err != nil {
		t.Fatalf("the seat's MCP server logins went with the OAuth login: %v", err)
	}
	if m := decodeCreds(t, string(raw)); len(m) != 1 || m["mcpOAuth"] == nil {
		t.Fatalf("credentials file = %s, want the MCP server logins alone", raw)
	}
	if got, _ := s.ReadActive(); got != key {
		t.Fatalf("ReadActive = %q, want the managed key", got)
	}
}

// itoa avoids importing strconv just for one call in a test.
func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// -- WriteActiveAccount: the seat-wide mcpOAuth carry-over -----------------------

const (
	storedAcct = `{"claudeAiOauth":{"accessToken":"stored-access","refreshToken":"stored-refresh"},"trustedDeviceToken":"device-stored"}`
	liveAcct   = `{"claudeAiOauth":{"accessToken":"live-access","refreshToken":"live-refresh"},"mcpOAuth":{"srv|1111":{"accessToken":"mcp-live"}},"trustedDeviceToken":"device-live"}`
)

// decodeCreds parses a credential blob for structural assertions.
func decodeCreds(t *testing.T, text string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, text)
	}
	return m
}

// assertSpliced asserts text holds storedAcct's account part with liveAcct's
// mcpOAuth carried over it.
func assertSpliced(t *testing.T, text string) {
	t.Helper()
	m := decodeCreds(t, text)
	if oa, _ := m["claudeAiOauth"].(map[string]any); oa["accessToken"] != "stored-access" {
		t.Errorf("claudeAiOauth = %v, want the stored account", m["claudeAiOauth"])
	}
	if m["trustedDeviceToken"] != "device-stored" {
		t.Errorf("trustedDeviceToken = %v, want the stored one (it travels with the account)", m["trustedDeviceToken"])
	}
	mcp, _ := m["mcpOAuth"].(map[string]any)
	srv, _ := mcp["srv|1111"].(map[string]any)
	if srv["accessToken"] != "mcp-live" {
		t.Errorf("mcpOAuth = %v, want the live MCP login carried over", m["mcpOAuth"])
	}
}

func TestWriteActiveAccount_FileCarriesLiveMCPOAuth(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	writeFile(t, fh.CredentialsFile, liveAcct)
	s := newStore(t, t.TempDir(), nil)

	if err := s.WriteActiveAccount(storedAcct); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(fh.CredentialsFile)
	if err != nil {
		t.Fatal(err)
	}
	assertSpliced(t, string(got))
}

func TestWriteActiveAccount_NoLiveFileWritesVerbatim(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	if err := os.Remove(fh.CredentialsFile); err != nil {
		t.Fatal(err)
	}
	s := newStore(t, t.TempDir(), nil)
	if err := s.WriteActiveAccount(storedAcct); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(fh.CredentialsFile)
	if string(got) != storedAcct {
		t.Fatalf("credentials file = %q, want the stored blob verbatim", got)
	}
}

func TestWriteActiveAccount_LiveWithoutKeyWritesVerbatim(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	writeFile(t, fh.CredentialsFile, `{"claudeAiOauth":{"accessToken":"live-access"}}`)
	s := newStore(t, t.TempDir(), nil)
	if err := s.WriteActiveAccount(storedAcct); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(fh.CredentialsFile)
	if string(got) != storedAcct {
		t.Fatalf("credentials file = %q, want the stored blob verbatim", got)
	}
}

func TestWriteActiveAccount_MalformedLiveWritesVerbatim(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	writeFile(t, fh.CredentialsFile, `{"mcpOAuth": {`)
	s := newStore(t, t.TempDir(), nil)
	if err := s.WriteActiveAccount(storedAcct); err != nil {
		t.Fatalf("a malformed live file must not stop the write: %v", err)
	}
	got, _ := os.ReadFile(fh.CredentialsFile)
	if string(got) != storedAcct {
		t.Fatalf("credentials file = %q, want the stored blob verbatim", got)
	}
}

func TestWriteActiveAccount_APIKeyTakesTheManagedPath(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	writeFile(t, fh.CredentialsFile, liveAcct)
	s := newStore(t, t.TempDir(), nil)
	key := "sk-ant-api03-ABCDEFGHIJKLMNOPQRSTUVWX"
	if err := s.WriteActiveAccount(key); err != nil {
		t.Fatal(err)
	}
	cfg, err := ccfile.ReadGlobalConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg["primaryApiKey"] != key {
		t.Fatalf("primaryApiKey = %v, want %q", cfg["primaryApiKey"], key)
	}
	// The OAuth login is cleared; the live MCP server login stays.
	raw, err := os.ReadFile(fh.CredentialsFile)
	if err != nil {
		t.Fatalf("the seat's MCP server logins went with the OAuth login: %v", err)
	}
	if string(raw) != `{"mcpOAuth":{"srv|1111":{"accessToken":"mcp-live"}}}` {
		t.Fatalf("credentials file = %s, want the live MCP server login alone", raw)
	}
}

// TestWriteActive_StaysVerbatimWithLiveMCPOAuth pins the rollback / refresh
// contract: WriteActive never splices.
func TestWriteActive_StaysVerbatimWithLiveMCPOAuth(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	writeFile(t, fh.CredentialsFile, liveAcct)
	s := newStore(t, t.TempDir(), nil)
	if err := s.WriteActive(storedAcct); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(fh.CredentialsFile)
	if string(got) != storedAcct {
		t.Fatalf("WriteActive wrote %q, want the blob verbatim", got)
	}
}
