//go:build linux

// Tests for the ~/.claude.json key-scoped RMW (unknown keys
// preserved), the oauthAccount splice (null org fields kept null), raw
// credentials-file round-trip, and CLAUDE_CONFIG_DIR honoring.
package ccfile_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/testutil"
)

// setHome gives the test a fresh, isolated home (testutil.IsolateHome).
func setHome(t *testing.T) string {
	t.Helper()
	return testutil.IsolateHome(t)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadGlobalConfig(t *testing.T) {
	tests := []struct {
		name    string
		content string // "" means: do not create the file
		write   bool
		wantNil bool
		wantErr bool
		check   func(t *testing.T, m map[string]any)
	}{
		{name: "absent", write: false, wantNil: true},
		{
			name: "valid object", write: true,
			content: `{"a": 1, "nested": {"x": "y"}}`,
			check: func(t *testing.T, m map[string]any) {
				if m["a"].(float64) != 1 {
					t.Errorf("a = %v", m["a"])
				}
				if m["nested"].(map[string]any)["x"] != "y" {
					t.Errorf("nested.x = %v", m["nested"])
				}
			},
		},
		{name: "null literal", write: true, content: `null`, wantNil: true},
		{name: "parse error", write: true, content: `{not json`, wantErr: true},
		{name: "non-object array", write: true, content: `[1, 2, 3]`, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := setHome(t)
			if tc.write {
				writeFile(t, filepath.Join(home, ".claude.json"), tc.content)
			}
			m, err := ccfile.ReadGlobalConfig()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got nil (m=%v)", m)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantNil {
				if m != nil {
					t.Fatalf("want nil map, got %v", m)
				}
				return
			}
			if tc.check != nil {
				tc.check(t, m)
			}
		})
	}
}

// TestUpdateGlobalConfig_PreservesUnknownKeys is the core RMW fidelity test: a
// mutate that touches only the managed keys must leave every other key intact,
// including a null-valued nested field.
func TestUpdateGlobalConfig_PreservesUnknownKeys(t *testing.T) {
	home := setHome(t)
	path := filepath.Join(home, ".claude.json")
	original := `{
  "oauthAccount": {
    "emailAddress": "alice@example.com",
    "accountUuid": "",
    "organizationUuid": null,
    "organizationName": null
  },
  "numStartups": 7,
  "projects": {
    "/home/alice/work": {"lastUsed": "2026-01-01"}
  },
  "customApiKeyResponses": {"approved": ["old-tail-1234567890"], "rejected": []}
}`
	writeFile(t, path, original)

	err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) {
		cfg["primaryApiKey"] = "sk-ant-api03-NEWKEY"
		resp := cfg["customApiKeyResponses"].(map[string]any)
		approved := resp["approved"].([]any)
		resp["approved"] = append(approved, "new-tail-abcdefghij")
	})
	if err != nil {
		t.Fatalf("UpdateGlobalConfig: %v", err)
	}

	// Re-read and assert every preexisting key survived unchanged.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("rewritten config is not valid JSON: %v", err)
	}

	oauth, ok := got["oauthAccount"].(map[string]any)
	if !ok {
		t.Fatalf("oauthAccount missing/wrong type: %v", got["oauthAccount"])
	}
	if oauth["emailAddress"] != "alice@example.com" {
		t.Errorf("emailAddress = %v", oauth["emailAddress"])
	}
	// Null fields must remain JSON null (nil), not "" or dropped.
	if v, present := oauth["organizationUuid"]; !present || v != nil {
		t.Errorf("organizationUuid = %v present=%v, want nil present", v, present)
	}
	if v, present := oauth["organizationName"]; !present || v != nil {
		t.Errorf("organizationName = %v present=%v, want nil present", v, present)
	}
	if got["numStartups"].(float64) != 7 {
		t.Errorf("numStartups = %v", got["numStartups"])
	}
	if got["projects"].(map[string]any)["/home/alice/work"].(map[string]any)["lastUsed"] != "2026-01-01" {
		t.Errorf("projects mangled: %v", got["projects"])
	}
	if got["primaryApiKey"] != "sk-ant-api03-NEWKEY" {
		t.Errorf("primaryApiKey = %v", got["primaryApiKey"])
	}
	approved := got["customApiKeyResponses"].(map[string]any)["approved"].([]any)
	if len(approved) != 2 || approved[0] != "old-tail-1234567890" || approved[1] != "new-tail-abcdefghij" {
		t.Errorf("approved = %v", approved)
	}

	// The literal token "null" must be present in the bytes (proves we did not
	// coerce nulls to "").
	if !strings.Contains(string(raw), `"organizationUuid": null`) {
		t.Errorf("expected literal null org field in output:\n%s", raw)
	}
}

// TestUpdateGlobalConfig_CreatesFromEmpty mirrors _read_global_config() or {}:
// a missing config starts from an empty object.
func TestUpdateGlobalConfig_CreatesFromEmpty(t *testing.T) {
	setHome(t)

	if err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) {
		cfg["primaryApiKey"] = "sk-ant-api03-X"
	}); err != nil {
		t.Fatalf("UpdateGlobalConfig: %v", err)
	}
	m, err := ccfile.ReadGlobalConfig()
	if err != nil {
		t.Fatal(err)
	}
	if m["primaryApiKey"] != "sk-ant-api03-X" {
		t.Errorf("primaryApiKey = %v", m["primaryApiKey"])
	}
	if len(m) != 1 {
		t.Errorf("want only the managed key, got %v", m)
	}
}

func TestUpdateGlobalConfig_FileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod is a no-op on Windows")
	}
	home := setHome(t)
	path := filepath.Join(home, ".claude.json")
	if err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) {
		cfg["primaryApiKey"] = "k"
	}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("config file mode = %o, want 600", perm)
	}
}

// TestUpdateGlobalConfig_DoesNotChmodHome guards the deliberate divergence from
// atomicfile: the parent ($HOME) mode must be untouched.
func TestUpdateGlobalConfig_DoesNotChmodHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("perm semantics differ on Windows")
	}
	home := setHome(t)
	if err := os.Chmod(home, 0o755); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) {
		cfg["primaryApiKey"] = "k"
	}); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	if before.Mode().Perm() != after.Mode().Perm() {
		t.Errorf("home mode changed: %o -> %o", before.Mode().Perm(), after.Mode().Perm())
	}
}

func TestSpliceOAuthAccount(t *testing.T) {
	// Preserve local keys; replace oauthAccount; keep null org fields as null.
	configText := `{"projects": {"/a": 1}, "oauthAccount": {"emailAddress": "old@example.com"}}`
	newOauth := map[string]any{
		"emailAddress":     "bob@example.com",
		"accountUuid":      "",
		"organizationUuid": nil,
		"organizationName": nil,
	}
	out, err := ccfile.SpliceOAuthAccount(configText, newOauth)
	if err != nil {
		t.Fatalf("SpliceOAuthAccount: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output not valid JSON: %v\n%s", err, out)
	}
	// Local key preserved.
	if got["projects"].(map[string]any)["/a"].(float64) != 1 {
		t.Errorf("projects not preserved: %v", got["projects"])
	}
	oauth := got["oauthAccount"].(map[string]any)
	if oauth["emailAddress"] != "bob@example.com" {
		t.Errorf("emailAddress = %v", oauth["emailAddress"])
	}
	if v, present := oauth["organizationUuid"]; !present || v != nil {
		t.Errorf("organizationUuid = %v present=%v, want null present", v, present)
	}
	// Two-space indent, no trailing newline (json.dumps(indent=2) parity).
	if strings.HasSuffix(out, "\n") {
		t.Errorf("output has a trailing newline")
	}
	if !strings.Contains(out, "\n  \"") {
		t.Errorf("output is not two-space indented:\n%s", out)
	}
	if !strings.Contains(out, `"organizationUuid": null`) {
		t.Errorf("null org field not emitted as null:\n%s", out)
	}
}

func TestSpliceOAuthAccount_EmptyConfig(t *testing.T) {
	out, err := ccfile.SpliceOAuthAccount("", map[string]any{"emailAddress": "z@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["oauthAccount"].(map[string]any)["emailAddress"] != "z@example.com" {
		t.Errorf("splice into empty config failed: %v", got)
	}
}

func TestSpliceOAuthAccount_InvalidConfig(t *testing.T) {
	if _, err := ccfile.SpliceOAuthAccount(`{bad`, map[string]any{}); err == nil {
		t.Errorf("want error for malformed configText")
	}
}

func TestCredentialsFileRoundTrip(t *testing.T) {
	setHome(t)

	// Absent before any write.
	if _, exists, err := ccfile.ReadCredentialsFile(); err != nil || exists {
		t.Fatalf("absent read = exists %v err %v", exists, err)
	}

	// Raw payloads (including one with meaningful surrounding whitespace and one
	// that is not JSON at all) are stored verbatim.
	for _, raw := range []string{
		`{"claudeAiOauth": {"accessToken": "abc"}}`,
		"  leading and trailing spaces  ",
		"sk-ant-api03-managedkey",
	} {
		if err := ccfile.WriteCredentialsFile(raw); err != nil {
			t.Fatalf("WriteCredentialsFile(%q): %v", raw, err)
		}
		got, exists, err := ccfile.ReadCredentialsFile()
		if err != nil || !exists {
			t.Fatalf("ReadCredentialsFile: exists %v err %v", exists, err)
		}
		if got != raw {
			t.Errorf("round-trip: got %q want %q", got, raw)
		}
	}
}

func TestWriteCredentialsFile_ModeAndLocation(t *testing.T) {
	home := setHome(t)
	if err := ccfile.WriteCredentialsFile("tok"); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".claude", ".credentials.json")
	fi, err := os.Stat(want)
	if err != nil {
		t.Fatalf("credentials file not at %s: %v", want, err)
	}
	if runtime.GOOS != "windows" {
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Errorf("credentials file mode = %o, want 600", perm)
		}
	}
}

func TestReadOAuthIdentity_Fixture(t *testing.T) {
	// The Python-produced dot-claude.json has null org fields; ReadOAuthIdentity
	// must yield the email and an empty org UUID (personal account).
	testutil.BuildFixtureHome(t)
	email, org, ok := ccfile.ReadOAuthIdentity()
	if !ok {
		t.Fatal("ReadOAuthIdentity: ok=false for the fixture home")
	}
	if email != "alice@example.com" {
		t.Errorf("email = %q, want alice@example.com", email)
	}
	if org != "" {
		t.Errorf("org = %q, want empty (null org -> \"\")", org)
	}
}

func TestReadOAuthIdentity_Cases(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		write     bool
		wantOK    bool
		wantEmail string
		wantOrg   string
	}{
		{name: "absent", write: false, wantOK: false},
		{
			name: "personal (null org)", write: true, wantOK: true,
			content:   `{"oauthAccount": {"emailAddress": "p@example.com", "organizationUuid": null}}`,
			wantEmail: "p@example.com", wantOrg: "",
		},
		{
			name: "org account", write: true, wantOK: true,
			content:   `{"oauthAccount": {"emailAddress": "o@example.com", "organizationUuid": "org-123"}}`,
			wantEmail: "o@example.com", wantOrg: "org-123",
		},
		{
			name: "missing org key", write: true, wantOK: true,
			content:   `{"oauthAccount": {"emailAddress": "m@example.com"}}`,
			wantEmail: "m@example.com", wantOrg: "",
		},
		{
			name: "blank email", write: true, wantOK: false,
			content: `{"oauthAccount": {"emailAddress": ""}}`,
		},
		{
			name: "no oauthAccount", write: true, wantOK: false,
			content: `{"projects": {}}`,
		},
		{
			name: "empty object", write: true, wantOK: false,
			content: `{}`,
		},
		{
			name: "malformed json", write: true, wantOK: false,
			content: `{bad`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := setHome(t)
			if tc.write {
				writeFile(t, filepath.Join(home, ".claude.json"), tc.content)
			}
			email, org, ok := ccfile.ReadOAuthIdentity()
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if tc.wantOK {
				if email != tc.wantEmail {
					t.Errorf("email = %q, want %q", email, tc.wantEmail)
				}
				if org != tc.wantOrg {
					t.Errorf("org = %q, want %q", org, tc.wantOrg)
				}
			}
		})
	}
}

func TestCLAUDEConfigDirHonored(t *testing.T) {
	home := testutil.IsolateHome(t)
	ccd := t.TempDir()
	testutil.Setenv(t, "CLAUDE_CONFIG_DIR", ccd)

	// Config write lands at <CCD>/.claude.json, not $HOME/.claude.json.
	if err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) {
		cfg["primaryApiKey"] = "k"
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ccd, ".claude.json")); err != nil {
		t.Errorf("config not written under CLAUDE_CONFIG_DIR: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); err == nil {
		t.Errorf("config leaked to $HOME despite CLAUDE_CONFIG_DIR")
	}

	// Credentials write lands at <CCD>/.credentials.json.
	if err := ccfile.WriteCredentialsFile("tok"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ccd, ".credentials.json")); err != nil {
		t.Errorf("credentials not written under CLAUDE_CONFIG_DIR: %v", err)
	}

	// Identity resolves from the CCD config.
	writeFile(t, filepath.Join(ccd, ".claude.json"),
		`{"oauthAccount": {"emailAddress": "ccd@example.com", "organizationUuid": "org-x"}}`)
	email, org, ok := ccfile.ReadOAuthIdentity()
	if !ok || email != "ccd@example.com" || org != "org-x" {
		t.Errorf("ReadOAuthIdentity under CCD = (%q, %q, %v)", email, org, ok)
	}
}

// TestUpdateGlobalConfig_CorruptIsAnErrorNotEmpty: a config that exists but
// does not parse is never replaced by the few keys mutate sets.
func TestUpdateGlobalConfig_CorruptIsAnErrorNotEmpty(t *testing.T) {
	home := setHome(t)
	path := filepath.Join(home, ".claude.json")
	for _, corrupt := range []string{`{"projects": {"/w": {}}, `, `[1, 2]`, `"text"`} {
		writeFile(t, path, corrupt)
		called := false
		err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) { called = true; cfg["primaryApiKey"] = "k" })
		if err == nil || !errors.Is(err, ccfile.ErrUnusableConfig) {
			t.Fatalf("%q: err = %v, want ErrUnusableConfig", corrupt, err)
		}
		if called {
			t.Errorf("%q: mutate ran on a corrupt config", corrupt)
		}
		if raw, _ := os.ReadFile(path); string(raw) != corrupt {
			t.Errorf("%q: file rewritten to %q", corrupt, raw)
		}
	}
	// Blank and absent start from an empty object.
	for _, blank := range []string{"", "  \n", "null"} {
		writeFile(t, path, blank)
		if err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) { cfg["k"] = "v" }); err != nil {
			t.Fatalf("%q: %v", blank, err)
		}
	}
	_ = os.Remove(path)
	if err := ccfile.UpdateGlobalConfig(func(cfg map[string]any) { cfg["k"] = "v" }); err != nil {
		t.Fatalf("absent: %v", err)
	}
}

// TestWriteCredentialsCreatesPrivateDir: a config home this tool has to create
// is 0700; an existing one keeps its mode.
func TestWriteCredentialsCreatesPrivateDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	home := setHome(t)
	if err := ccfile.WriteCredentialsFile(`{}`); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(home, ".claude"))
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("created dir mode = %v, %v; want 0700", fi.Mode().Perm(), err)
	}
	if err := os.Chmod(filepath.Join(home, ".claude"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := ccfile.WriteCredentialsFile(`{}`); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(filepath.Join(home, ".claude")); fi.Mode().Perm() != 0o750 {
		t.Fatalf("existing dir mode changed to %v", fi.Mode().Perm())
	}
}

// TestSpliceCredentials pins the seat-wide rule for the credentials file: the
// stored account blob is what gets written, with the live seat-wide keys
// (mcpOAuth, mcpOAuthClientConfig, pluginSecrets) carried over it; nothing
// else of the live file survives, and nothing of the stored blob's own copy of those keys does
// either, whether live has one to replace it or not.
func TestSpliceCredentials(t *testing.T) {
	const (
		stored      = `{"claudeAiOauth":{"accessToken":"stored-access","refreshToken":"stored-refresh","expiresAt":4102444800000},"trustedDeviceToken":"device-stored"}`
		storedStale = `{"claudeAiOauth":{"accessToken":"stored-access"},"mcpOAuth":{"srv|aaaa":{"accessToken":"stale"}},"mcpOAuthClientConfig":{"srv|aaaa":{"clientSecret":"stale-secret"}}}`
		liveMCP     = `{"claudeAiOauth":{"accessToken":"live-access"},"mcpOAuth":{"srv|bbbb":{"accessToken":"fresh","expiresAt":1790856000000}},"trustedDeviceToken":"device-live"}`
		liveSecret  = `{"claudeAiOauth":{"accessToken":"live-access"},"mcpOAuthClientConfig":{"srv|bbbb":{"clientSecret":"fresh-secret"}}}`
		liveBoth    = `{"mcpOAuth":{"srv|bbbb":{"accessToken":"fresh","expiresAt":1790856000000}},"mcpOAuthClientConfig":{"srv|bbbb":{"clientSecret":"fresh-secret"}}}`
		stalePlugin = `{"claudeAiOauth":{"accessToken":"stored-access"},"pluginSecrets":{"deployer@acme-tools":{"api_token":"stale-value"}}}`
		livePlugin  = `{"claudeAiOauth":{"accessToken":"live-access"},"pluginSecrets":{"deployer@acme-tools":{"api_token":"fresh-value"}}}`
	)
	freshPlugin := map[string]any{"deployer@acme-tools": map[string]any{"api_token": "fresh-value"}}
	freshMCP := map[string]any{"srv|bbbb": map[string]any{"accessToken": "fresh", "expiresAt": json.Number("1790856000000")}}
	freshSecret := map[string]any{"srv|bbbb": map[string]any{"clientSecret": "fresh-secret"}}
	cases := []struct {
		name         string
		stored, live string
		wantErr      bool
		wantVerbatim bool           // out == stored byte for byte
		wantSeatWide map[string]any // expected seat-wide keys in out (absent: not there)
	}{
		{name: "live mcpOAuth is carried over the stored blob", stored: stored, live: liveMCP, wantSeatWide: map[string]any{"mcpOAuth": freshMCP}},
		{name: "live mcpOAuthClientConfig is carried over the stored blob", stored: stored, live: liveSecret, wantSeatWide: map[string]any{"mcpOAuthClientConfig": freshSecret}},
		{name: "a live file of seat-wide keys alone is carried whole", stored: stored, live: liveBoth, wantSeatWide: map[string]any{"mcpOAuth": freshMCP, "mcpOAuthClientConfig": freshSecret}},
		{name: "stored stale keys lose to live", stored: storedStale, live: liveBoth, wantSeatWide: map[string]any{"mcpOAuth": freshMCP, "mcpOAuthClientConfig": freshSecret}},
		{name: "a stored stale key live does not hold is dropped too", stored: storedStale, live: liveMCP, wantSeatWide: map[string]any{"mcpOAuth": freshMCP}},
		{name: "live pluginSecrets is carried over the stored blob", stored: stored, live: livePlugin, wantSeatWide: map[string]any{"pluginSecrets": freshPlugin}},
		{name: "stored pluginSecrets loses to live", stored: stalePlugin, live: livePlugin, wantSeatWide: map[string]any{"pluginSecrets": freshPlugin}},
		{name: "stored pluginSecrets live does not hold is dropped", stored: stalePlugin, live: liveMCP, wantSeatWide: map[string]any{"mcpOAuth": freshMCP}},
		{name: "live without the keys drops the stored stale ones", stored: storedStale, live: `{"claudeAiOauth":{"accessToken":"x"}}`},
		{name: "no live file drops the stored stale ones", stored: storedStale, live: ""},
		{name: "live without the keys leaves stored verbatim", stored: stored, live: `{"claudeAiOauth":{"accessToken":"x"}}`, wantVerbatim: true},
		{name: "empty live file leaves stored verbatim", stored: stored, live: "", wantVerbatim: true},
		{name: "blank live file leaves stored verbatim", stored: stored, live: " \n", wantVerbatim: true},
		{name: "malformed live falls back to stored and reports", stored: stored, live: `{"mcpOAuth": {`, wantErr: true, wantVerbatim: true},
		{name: "non-object live falls back to stored and reports", stored: stored, live: `[1,2]`, wantErr: true, wantVerbatim: true},
		{name: "malformed live still drops the stored stale keys and reports", stored: storedStale, live: `{"mcpOAuth": {`, wantErr: true},
		{name: "malformed stored falls back verbatim and reports", stored: `{"claudeAiOauth":`, live: liveMCP, wantErr: true, wantVerbatim: true},
		{name: "API-key stored falls back verbatim and reports", stored: "sk-ant-api03-key", live: liveMCP, wantErr: true, wantVerbatim: true},
		{name: "API-key stored with nothing to carry is verbatim", stored: "sk-ant-api03-key", live: `{"claudeAiOauth":{"accessToken":"x"}}`, wantVerbatim: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ccfile.SpliceCredentials(tc.stored, tc.live)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantVerbatim {
				if out != tc.stored {
					t.Fatalf("out = %q, want the stored blob verbatim %q", out, tc.stored)
				}
				return
			}
			dec := json.NewDecoder(strings.NewReader(out))
			dec.UseNumber()
			var got map[string]any
			if err := dec.Decode(&got); err != nil {
				t.Fatalf("out is not JSON: %v\n%s", err, out)
			}
			// The account part is the stored one, untouched.
			var want map[string]any
			wdec := json.NewDecoder(strings.NewReader(tc.stored))
			wdec.UseNumber()
			if err := wdec.Decode(&want); err != nil {
				t.Fatal(err)
			}
			delete(want, "mcpOAuth")
			delete(want, "mcpOAuthClientConfig")
			delete(want, "pluginSecrets")
			for key, v := range tc.wantSeatWide {
				want[key] = v
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("spliced =\n%v\nwant\n%v", got, want)
			}
			if strings.Contains(out, "live-access") || strings.Contains(out, "device-live") || strings.Contains(out, "stale") {
				t.Fatalf("live account material leaked into the write: %s", out)
			}
			if strings.HasSuffix(out, "\n") || strings.Contains(out, "\n") {
				t.Fatalf("out must be compact single-line JSON: %q", out)
			}
		})
	}
}

// TestSpliceCredentials_NumbersSurvive: the re-encode must not turn an
// epoch-millisecond integer into a float (1.7908e+12 would not parse back the
// same for Claude Code's comparisons).
func TestSpliceCredentials_NumbersSurvive(t *testing.T) {
	out, err := ccfile.SpliceCredentials(
		`{"claudeAiOauth":{"expiresAt":4102444800123}}`,
		`{"mcpOAuth":{"s":{"expiresAt":1790856000456}}}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"4102444800123", "1790856000456"} {
		if !strings.Contains(out, n) {
			t.Errorf("integer %s not preserved in %s", n, out)
		}
	}
}

// TestSeatWideOnly: a credential holding nothing but seat-wide keys, the empty
// object included, has no account part and is no login; any
// other key, or any text that is not a JSON object, is not seat-wide only.
func TestSeatWideOnly(t *testing.T) {
	for _, tc := range []struct {
		name, creds string
		want        bool
	}{
		{"MCP server logins alone, as Claude Code writes them on an API-key seat", `{"mcpOAuth":{"srv|1111":{"accessToken":"mcp"}}}`, true},
		{"MCP client secrets alone", `{"mcpOAuthClientConfig":{"srv|1111":{"clientSecret":"cs"}}}`, true},
		{"both seat-wide keys", `{"mcpOAuth":{},"mcpOAuthClientConfig":{}}`, true},
		{"plugin secrets alone", `{"pluginSecrets":{"deployer@acme-tools":{"api_token":"v"}}}`, true},
		{"indented", "{\n  \"mcpOAuth\": {}\n}\n", true},
		{"the empty object", `{}`, true},
		{"a login beside the MCP server logins", `{"claudeAiOauth":{"accessToken":"acc"},"mcpOAuth":{}}`, false},
		{"a login alone", `{"claudeAiOauth":{"accessToken":"acc"}}`, false},
		{"a key not known to be seat-wide", `{"mcpOAuth":{},"trustedDeviceToken":"tdt"}`, false},
		{"a managed API key", "sk-ant-api03-key", false},
		{"empty text", "", false},
		{"null", "null", false},
		{"an array", `[{"mcpOAuth":{}}]`, false},
		{"malformed", `{"mcpOAuth":`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ccfile.SeatWideOnly(tc.creds); got != tc.want {
				t.Errorf("SeatWideOnly(%q) = %v, want %v", tc.creds, got, tc.want)
			}
		})
	}
}

// TestSeatWidePart: what is left of a live credential once its login is
// cleared — its seat-wide keys alone, or nothing.
func TestSeatWidePart(t *testing.T) {
	for _, tc := range []struct {
		name, creds, want string
		ok                bool
	}{
		{"a login beside MCP server logins", `{"claudeAiOauth":{"accessToken":"acc"},"mcpOAuth":{"s":{"expiresAt":1790856000456}},"trustedDeviceToken":"tdt"}`, `{"mcpOAuth":{"s":{"expiresAt":1790856000456}}}`, true},
		{"a login beside MCP client secrets", `{"claudeAiOauth":{"accessToken":"acc"},"mcpOAuthClientConfig":{"s":{"clientSecret":"cs"}}}`, `{"mcpOAuthClientConfig":{"s":{"clientSecret":"cs"}}}`, true},
		{"both seat-wide keys", `{"mcpOAuthClientConfig":{},"mcpOAuth":{}}`, `{"mcpOAuth":{},"mcpOAuthClientConfig":{}}`, true},
		{"a login beside plugin secrets", `{"claudeAiOauth":{"accessToken":"acc"},"pluginSecrets":{"deployer@acme-tools":{"api_token":"v"}}}`, `{"pluginSecrets":{"deployer@acme-tools":{"api_token":"v"}}}`, true},
		{"a login alone", `{"claudeAiOauth":{"accessToken":"acc"}}`, "", false},
		{"the empty object", `{}`, "", false},
		{"empty text", "", "", false},
		{"malformed", `{"mcpOAuth":`, "", false},
		{"a managed API key", "sk-ant-api03-key", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ccfile.SeatWidePart(tc.creds)
			if got != tc.want || ok != tc.ok {
				t.Errorf("SeatWidePart(%q) = (%q, %v), want (%q, %v)", tc.creds, got, ok, tc.want, tc.ok)
			}
		})
	}
}
