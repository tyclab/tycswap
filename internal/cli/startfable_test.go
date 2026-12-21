//go:build linux

// Tests for the store tycswap start gives a session.
package cli

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/store"
)

type startRecord struct {
	args, env []string
	execs     int
}

// fableStart prepares a start run over the fixture store with the Fable store
// in state: "on" (alice's Fable login live), "unknown" (a live login no Fable
// login or chain record names), "off" (empty), "unusable" (alice's live login
// quarantined as dead) or "none" (no Fable login). The profile endpoint fails
// the test.
func fableStart(t *testing.T, state string) (*core.Switcher, *startRecord) {
	t.Helper()
	startTestLaunch(t)
	resetFableSessionProcess(t)
	var sw *core.Switcher
	if state == "none" {
		sw = fixtureSwitcher(t)
		useSwitcher(t, sw)
	} else {
		sw = fableCLISwitcher(t)
	}
	live := filepath.Join(paths.FableStoreDir(sw.BackupDir()), ".credentials.json")
	sw.Store.OAuth = &oauth.FakeClient{ProfileFn: func(context.Context, string) *oauth.Identity {
		t.Fatal("start asked the profile endpoint")
		return nil
	}}
	switch state {
	case "unknown":
		if err := os.WriteFile(live, []byte(fableLogin("elsewhere")), 0o600); err != nil {
			t.Fatal(err)
		}
	case "off":
		if err := os.Remove(live); err != nil {
			t.Fatal(err)
		}
	case "unusable":
		f := sw.Store.ForFable()
		fp := *oauth.CredentialFingerprint(fableLogin("f1"))
		dead := `{"quarantine":{"1":{"email":"alice@example.com","reason":"invalid_grant","at":"t","refreshTokenFingerprint":"` + fp + `"}}}`
		if err := os.WriteFile(f.StatePath(), []byte(dead), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(t.TempDir())
	rec := &startRecord{}
	startExec = func(_ string, args, env []string) (int, error) {
		rec.execs++
		rec.args, rec.env = args, env
		return 23, nil
	}
	return sw, rec
}

func fableStoreDir() string { return filepath.Clean(paths.FableStoreDir(paths.GetBackupRoot())) }

// withoutVar is env without key's entries.
func withoutVar(env []string, key string) []string {
	out := []string{}
	for _, entry := range env {
		if k, _, _ := strings.Cut(entry, "="); k != key {
			out = append(out, entry)
		}
	}
	return out
}

// setVar is env with the entry named old replaced in place by key=value, or
// key=value appended when there is none.
func setVar(env []string, old, key, value string) []string {
	out := append([]string(nil), env...)
	for i, entry := range out {
		if strings.HasPrefix(entry, old+"=") {
			out[i] = key + "=" + value
			return out
		}
	}
	return append(out, key+"="+value)
}

// envDiff names the keys whose entries differ between two environments,
// never a value: an environment carries tokens. The same entries in another
// order read "(order)".
func envDiff(got, want []string) []string {
	values := func(env []string) map[string]string {
		out := map[string]string{}
		for _, entry := range env {
			key, value, _ := strings.Cut(entry, "=")
			out[key] += value + "\x00"
		}
		return out
	}
	g, w := values(got), values(want)
	var keys []string
	for key, value := range g {
		if w[key] != value {
			keys = append(keys, key)
		}
	}
	for key := range w {
		if _, ok := g[key]; !ok {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 && !reflect.DeepEqual(got, want) {
		keys = []string{"(order)"}
	}
	return keys
}

func TestStartOverridesKeepAFableSessionUnchanged(t *testing.T) {
	cases := map[string]func(t *testing.T) []string{
		"--bare": func(*testing.T) []string { return []string{"--bare"} },
		"foreign " + secureStorageVar: func(t *testing.T) []string {
			t.Setenv(secureStorageVar, filepath.Join(t.TempDir(), "mine"))
			return nil
		},
		"empty " + secureStorageVar: func(t *testing.T) []string {
			t.Setenv(secureStorageVar, "")
			return nil
		},
		"CLAUDE_CONFIG_DIR beside the Fable store's value": func(t *testing.T) []string {
			t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
			t.Setenv(secureStorageVar, fableStoreDir())
			return nil
		},
	}
	for _, key := range append([]string{"CLAUDE_CONFIG_DIR"}, launch.AuthOverrideEnvVars...) {
		if key != secureStorageVar {
			cases[key] = func(t *testing.T) []string { t.Setenv(key, "x"); return nil }
		}
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			_, rec := fableStart(t, "on")
			previous := newSwitcher
			newSwitcher = func(store.Options) (*core.Switcher, error) {
				t.Fatal("an override opened the account store")
				return nil, nil
			}
			t.Cleanup(func() { newSwitcher = previous })
			args := append([]string{"--model", "fable"}, set(t)...)
			before := os.Environ()
			code, _, stderr := runCLI(t, append([]string{"start", "--account", "2", "--", "command"}, args...), false, false)
			if code != 23 || !reflect.DeepEqual(rec.env, before) || !strings.Contains(stderr, "Skipping the requested") {
				t.Fatalf("code=%d env preserved=%v stderr=%q", code, reflect.DeepEqual(rec.env, before), stderr)
			}
		})
	}
}

// The launcher documents both the per-session store and its start hold.
func TestStartHelpNamesTheVariablesItChanges(t *testing.T) {
	cleanHome(t)
	code, out, _ := runCLI(t, []string{"start", "--help"}, false, false)
	for _, want := range []string{
		"\nStart Claude Code on the own login of a start account",
		"\nWhere the account store cannot be read, the command launches on the caller's login.\n",
		"CLAUDE_SECURESTORAGE_CONFIG_DIR points to a per-session link",
		"tycswap use mythos",
		"/remote-control",
	} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("help lacks %q:\n%s", want, out)
		}
	}
	for _, gone := range []string{"environment pass unchanged", "TYCSWAP_START_HOLD", "start login", "marked login", "start hold"} {
		if strings.Contains(out, gone) {
			t.Errorf("help still says %q:\n%s", gone, out)
		}
	}
}
