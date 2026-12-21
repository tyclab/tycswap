//go:build linux

package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/store"
)

func startTestLaunch(t *testing.T) *int {
	t.Helper()
	cleanHome(t)
	for _, key := range append([]string{"CLAUDE_CONFIG_DIR"}, launch.AuthOverrideEnvVars...) {
		value, exists := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if exists {
				_ = os.Setenv(key, value)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
	previousExec, previousResolve, previousDefault := startExec, startResolve, startResolveDefault
	t.Cleanup(func() { startExec, startResolve, startResolveDefault = previousExec, previousResolve, previousDefault })
	calls := new(int)
	startExec = func(string, []string, []string) (int, error) { *calls++; return 23, nil }
	startResolve = func(string) (string, error) { return "/verified/command", nil }
	startResolveDefault = func() (string, error) { return "/verified/claude", nil }
	return calls
}

func TestStartPassesArgvAndEnvThroughFrontController(t *testing.T) {
	t.Run("pinned", func(t *testing.T) {
		calls := startTestLaunch(t)
		t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(paths.GetBackupRoot(), "sessions", "1-test"))
		t.Setenv("START_TEST_VALUE", "spaces = unicode λ\nretained")
		before := os.Environ()
		want := []string{"custom", "--account", "child-option", "", "space argument", "--", "-x"}
		startExec = func(bin string, args, env []string) (int, error) {
			*calls++
			if bin != "/verified/command" || !reflect.DeepEqual(args, want) || !reflect.DeepEqual(env, before) {
				t.Fatalf("bin=%s args=%q env preserved=%v", bin, args, reflect.DeepEqual(env, before))
			}
			return 23, nil
		}
		code, out, stderr := runCLI(t, append([]string{"start", "--"}, want...), false, false)
		if code != 23 || *calls != 1 || out != "" || stderr != "" {
			t.Fatalf("code=%d calls=%d out=%q stderr=%q", code, *calls, out, stderr)
		}
	})
	// A placed start passes argv and every variable it does not own.
	t.Run("placed", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		t.Setenv("START_TEST_VALUE", "spaces = unicode λ\nretained")
		before := os.Environ()
		want := []string{"claude", "--account", "child-option", "", "space argument", "--", "-x"}
		if code, msg := r.run(t, append([]string{"--"}, want...)...); code != 23 {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
		owned := []string{secureStorageEnv, startAnswerEnv, startFamilyEnv, hookFamilySourceEnv, recoveredFableEnv}
		strip := func(env []string) []string {
			return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
				return slices.ContainsFunc(owned, func(k string) bool { return strings.HasPrefix(kv, k+"=") })
			})
		}
		if !reflect.DeepEqual(r.rec.args, want) || !reflect.DeepEqual(strip(r.rec.env), strip(before)) {
			t.Fatalf("args %q, env kept %v", r.rec.args, reflect.DeepEqual(strip(r.rec.env), strip(before)))
		}
	})
}

func TestStartOverridesDoNotOpenStore(t *testing.T) {
	keys := append([]string{"CLAUDE_CONFIG_DIR"}, launch.AuthOverrideEnvVars...)
	keys = append(keys, "--bare")
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			calls := startTestLaunch(t)
			previous := newSwitcher
			newSwitcher = func(store.Options) (*core.Switcher, error) {
				t.Fatal("override accessed the account store")
				return nil, nil
			}
			t.Cleanup(func() { newSwitcher = previous })
			argv := []string{"start", "--account", "2", "--", "command"}
			if key == "--bare" {
				argv = append(argv, "--bare")
			} else {
				t.Setenv(key, "")
			}
			code, out, stderr := runCLI(t, argv, false, false)
			if code != 23 || *calls != 1 || out != "" || !strings.Contains(stderr, "Skipping the requested") {
				t.Fatalf("code=%d calls=%d out=%q stderr=%q", code, *calls, out, stderr)
			}
		})
	}
}

func TestStartUsageErrorsRunNothing(t *testing.T) {
	calls := startTestLaunch(t)
	for _, args := range [][]string{{"--account"}, {"--allow", "1", "--list"}, {"--allow", "1", "command"}, {"--list", "--"}, {"--account", "1", "--disallow", "2"}, {"--unknown"}} {
		code, _, _ := runCLI(t, append([]string{"start"}, args...), false, false)
		if code != 2 || *calls != 0 {
			t.Fatalf("args=%q code=%d calls=%d", args, code, *calls)
		}
	}
}

func TestStartResolveFailureDoesNotSelect(t *testing.T) {
	calls := startTestLaunch(t)
	previous := newSwitcher
	newSwitcher = func(store.Options) (*core.Switcher, error) {
		t.Fatal("missing executable selected an account")
		return nil, nil
	}
	t.Cleanup(func() { newSwitcher = previous })
	startResolve = func(string) (string, error) { return "", exec.ErrNotFound }
	code, out, stderr := runCLI(t, []string{"start", "missing-command"}, false, false)
	if code != 127 || *calls != 0 || out != "" || strings.Count(stderr, "tycswap start:") != 1 {
		t.Fatalf("code=%d calls=%d out=%q stderr=%q", code, *calls, out, stderr)
	}
}

func TestStartFallsBackAndStillRuns(t *testing.T) {
	// An unknown --account and an unreadable settings.json are refused
	// (TestStartRefused, TestStartRule); only a store start cannot read falls back.
	for _, failure := range []string{"bad-root", "constructor"} {
		t.Run(failure, func(t *testing.T) {
			calls := startTestLaunch(t)
			argv := []string{"start", "command"}
			root := paths.GetBackupRoot()
			if failure == "bad-root" {
				previous := newSwitcher
				newSwitcher = func(store.Options) (*core.Switcher, error) {
					t.Fatal("invalid store root reached switcher construction")
					return nil, nil
				}
				t.Cleanup(func() { newSwitcher = previous })
				if err := os.MkdirAll(filepath.Dir(root), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(root, []byte("not a directory"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				previous := newSwitcher
				newSwitcher = func(store.Options) (*core.Switcher, error) { return nil, errors.New("unavailable") }
				t.Cleanup(func() { newSwitcher = previous })
			}
			code, out, stderr := runCLI(t, argv, false, false)
			if code != 23 || *calls != 1 || out != "" || strings.Count(stderr, "tycswap start:") != 1 {
				t.Fatalf("code=%d calls=%d out=%q stderr=%q", code, *calls, out, stderr)
			}
			if failure == "bad-root" && !strings.Contains(stderr, "not a directory") {
				t.Fatalf("invalid root diagnostic = %q", stderr)
			}
		})
	}
}

func TestStartCannotVerifyCorruptManagedRoster(t *testing.T) {
	calls := startTestLaunch(t)
	root := paths.GetBackupRoot()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sequence.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runCLI(t, []string{"start", "command"}, false, false)
	if code == 0 || *calls != 0 || !strings.Contains(stderr, "sequence.json") {
		t.Fatalf("code=%d calls=%d stderr=%q", code, *calls, stderr)
	}
}

// The empty roster refuses a placed start and names tycswap add --login.
func TestStartOnAnEmptyRosterIsRefused(t *testing.T) {
	calls := startTestLaunch(t)
	startResolve = func(name string) (string, error) { return name, nil }
	code, out, stderr := runCLI(t, []string{"start", "claude"}, false, false)
	if code != 1 || *calls != 0 || out != "" || !strings.Contains(stderr, "tycswap add --login") {
		t.Fatalf("code=%d out=%q stderr=%q", code, out, stderr)
	}
}

func TestStartExecFailureNeverRetries(t *testing.T) {
	r := ruleFixture(t, fableTickFixture{})
	r.sign(t, "2")
	calls := 0
	startExec = func(string, []string, []string) (int, error) { calls++; return 127, os.ErrNotExist }
	code, stderr := r.run(t, "claude")
	if code != 127 || calls != 1 || strings.Count(stderr, "tycswap start:") != 1 || linkCount(t) != 0 {
		t.Fatalf("code=%d calls=%d stderr=%q links=%d", code, calls, stderr, linkCount(t))
	}
}

func TestStartCurrentOwnershipMustBeCached(t *testing.T) {
	startTestLaunch(t)
	sw, err := core.New(store.Options{OAuth: &oauth.FakeClient{
		ProfileFn: func(context.Context, string) *oauth.Identity {
			t.Fatal("cache-only selection requested a profile")
			return nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sw.BackupDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	roster := `{"sequence":[1],"accounts":{"1":{"email":"marked@example.com","organizationUuid":"org-one","startLogin":true}}}`
	if err := os.WriteFile(sw.SequenceFile, []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sw.BackupDir(), "settings.json"), []byte(`{"autoswitch":{"enabled":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sw.GlobalConfigPath(), []byte(`{"oauthAccount":{"emailAddress":"marked@example.com","organizationUuid":"org-one"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sw.WriteAccountCredentials("1", "marked@example.com", `{"claudeAiOauth":{"accessToken":"fake-backup","refreshToken":"fake-backup-refresh","expiresAt":4102444800000}}`); err != nil {
		t.Fatal(err)
	}
	if err := sw.Creds.WriteActive(`{"claudeAiOauth":{"accessToken":"fake-rotated","refreshToken":"fake-rotated-refresh","expiresAt":4102444800000}}`); err != nil {
		t.Fatal(err)
	}
	_, err = readStartSnapshot(sw, "")
	if err == nil || !strings.Contains(err.Error(), "could not be verified") {
		t.Fatalf("ownership uncertainty = %v", err)
	}
	if _, err := os.Stat(filepath.Join(sw.BackupDir(), ".autoswitch_state.lock")); !os.IsNotExist(err) {
		t.Fatalf("uncertain no-op took a state lock: %v", err)
	}
}

func TestStartRefusesWindowsExecutablesAndAllowsVersionedLinuxClaude(t *testing.T) {
	calls := startTestLaunch(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	localBin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o700); err != nil {
		t.Fatal(err)
	}
	winDir := t.TempDir()
	exePath := filepath.Join(winDir, "claude.exe")
	cmdPath := filepath.Join(winDir, "claude.cmd")
	for _, p := range []string{exePath, cmdPath} {
		if err := os.WriteFile(p, []byte("stub"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(localBin, "claude")
	if err := os.Symlink(exePath, alias); err != nil {
		t.Fatal(err)
	}

	startResolve = func(name string) (string, error) { return name, nil }

	for _, tc := range []struct {
		name string
		argv []string
		def  string
	}{
		{name: "direct claude.exe", argv: []string{"start", "--", exePath}},
		{name: "direct claude.cmd", argv: []string{"start", "--", cmdPath}},
		{name: "symlink to claude.exe", argv: []string{"start", "--", alias}},
		{name: "default symlink to claude.exe", argv: []string{"start"}, def: alias},
	} {
		t.Run(tc.name, func(t *testing.T) {
			*calls = 0
			if tc.def != "" {
				startResolveDefault = func() (string, error) { return tc.def, nil }
			}
			code, out, stderr := runCLI(t, tc.argv, false, false)
			if code != 1 || out != "" || !strings.Contains(stderr, "not supported") {
				t.Fatalf("code=%d out=%q stderr=%q", code, out, stderr)
			}
			if *calls != 0 || linkCount(t) != 0 {
				t.Fatalf("execCalls=%d links=%d, want 0/0", *calls, linkCount(t))
			}
		})
	}

	t.Run("versioned Linux Claude executable", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		versioned := filepath.Join(r.sw.Home, ".local", "share", "claude", "versions", "2.1.0")
		if err := os.MkdirAll(filepath.Dir(versioned), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(versioned, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		alias := filepath.Join(r.sw.Home, ".local", "bin", "claude")
		if err := os.MkdirAll(filepath.Dir(alias), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(versioned, alias); err != nil {
			t.Fatal(err)
		}
		startResolve = func(name string) (string, error) { return name, nil }
		if code, msg := r.run(t, "--", versioned); code != 23 || !reflect.DeepEqual(r.rec.args, []string{versioned}) {
			t.Fatalf("plain start: code=%d args=%q msg=%q", code, r.rec.args, msg)
		}
		r.cameUpOn(t, 1, "2")
		// Native Claude also rewrites --model mythos to nativeMythosModel.
		if code, msg := r.run(t, "--", versioned, "--model", "mythos"); code != 23 || !reflect.DeepEqual(r.rec.args, []string{versioned, "--model", nativeMythosModel}) {
			t.Fatalf("mythos alias: code=%d args=%q msg=%q", code, r.rec.args, msg)
		}
	})
}
