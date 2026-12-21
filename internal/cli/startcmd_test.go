//go:build linux

package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/store"
)

func TestOpusStartPrefersSpentPremiumOnlyForIdleDefaultLogin(t *testing.T) {
	for _, tc := range []struct {
		name, session, current, command, want string
		allocated                             []string
	}{
		{name: "idle", current: "1", command: "claude", want: "3"},
		{name: "versioned native executable", current: "1", command: "versioned", want: "3"},
		{name: "custom command", current: "1", command: "another-program", want: "2"},
		{name: "allocated elsewhere", current: "1", command: "claude", want: "2", allocated: []string{"fable"}},
		{name: "live session", session: "live", current: "1", command: "claude", want: "2"},
		{name: "unreadable session", session: "unknown", current: "1", command: "claude", want: "1"},
		{name: "already on start login", current: "2", command: "claude", want: "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := fableTickFixture{def: tc.current, usage: map[string][3]float64{
				"2": {10, 50, 92}, "3": {10, 80, 100},
			}}
			sw, child := fableStartLogin(t, fx, "2", "3")
			if tc.allocated != nil {
				setRecord(t, sw, "3", store.ModelsKey, tc.allocated)
			}
			command := tc.command
			startResolve = func(name string) (string, error) { return name, nil }
			if command == "versioned" {
				command = filepath.Join(sw.Home, ".local", "share", "claude", "versions", "1.2.3")
				writeFile(t, command, "synthetic native executable")
				dir := filepath.Join(sw.Home, ".local", "bin")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Link(command, filepath.Join(dir, "claude")); err != nil {
					t.Fatal(err)
				}
			}
			if tc.session != "" {
				pid := strconv.Itoa(os.Getpid())
				record := "invalid registry entry"
				if tc.session == "live" {
					record = `{"pid":` + pid + `,"sessionId":"another-session"}`
				}
				writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", pid+".json"), record)
			}
			code, _, stderr := runCLI(t, []string{"start", "--", command, "--model", "opus"}, false, false)
			if code != 23 || child.execs != 1 {
				t.Fatalf("start code=%d launches=%d stderr=%q", code, child.execs, stderr)
			}
			login, _, ok := sw.GetCurrentAccount()
			if !ok || login != fableEmail(tc.want) {
				t.Fatalf("login %q, want %q; stderr=%q", login, fableEmail(tc.want), stderr)
			}
		})
	}
}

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
	for _, pinned := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "pinned"}[pinned], func(t *testing.T) {
			calls := startTestLaunch(t)
			if pinned {
				t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(paths.GetBackupRoot(), "sessions", "1-test"))
			}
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
	}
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
	for _, failure := range []string{"bad-root", "unknown-account", "corrupt-settings", "constructor"} {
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
			} else if failure == "unknown-account" {
				argv = []string{"start", "--account", "unknown", "command"}
			} else if failure == "constructor" {
				previous := newSwitcher
				newSwitcher = func(store.Options) (*core.Switcher, error) { return nil, errors.New("unavailable") }
				t.Cleanup(func() { newSwitcher = previous })
			} else {
				if err := os.MkdirAll(root, 0o700); err != nil {
					t.Fatal(err)
				}
				name := "sequence.json"
				if failure == "corrupt-settings" {
					name = "settings.json"
				}
				if err := os.WriteFile(filepath.Join(root, name), []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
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

func TestStartRefusesDisabledLoginWithAutomaticSwitchingOff(t *testing.T) {
	for _, model := range []string{"opus", "fable"} {
		t.Run(model, func(t *testing.T) {
			sw, rec := fableStart(t, "on")
			pid := strconv.Itoa(os.Getpid())
			writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", pid+".json"), `{"pid":`+pid+`,"sessionId":"existing"}`)
			if err := sw.SetAccountDisabled("1", true); err != nil {
				t.Fatal(err)
			}
			code, _, stderr := runCLI(t, []string{"start", "command", "--model", model}, false, false)
			if code != 1 || rec.execs != 0 || !strings.Contains(stderr, "Account-1 is disabled") {
				t.Fatalf("code=%d execs=%d stderr=%q", code, rec.execs, stderr)
			}
		})
	}
}

func TestStartCannotPlaceUnknownFableLoginAlongsideDisabledAccounts(t *testing.T) {
	_, rec := fableStart(t, "unknown")
	code, _, stderr := runCLI(t, []string{"start", "command", "--model", "fable"}, false, false)
	if code != 1 || rec.execs != 0 || !strings.Contains(stderr, "could not verify the current login") {
		t.Fatalf("code=%d execs=%d stderr=%q", code, rec.execs, stderr)
	}
}

func TestStartNoMarksLeavesNoStore(t *testing.T) {
	calls := startTestLaunch(t)
	code, out, stderr := runCLI(t, []string{"start", "command"}, false, false)
	if code != 23 || *calls != 1 || out != "" || stderr != "" {
		t.Fatalf("code=%d out=%q stderr=%q", code, out, stderr)
	}
	if _, err := os.Stat(paths.GetBackupRoot()); !os.IsNotExist(err) {
		t.Fatalf("no-op created store: %v", err)
	}
}

func TestStartExecFailureNeverRetries(t *testing.T) {
	calls := startTestLaunch(t)
	startExec = func(string, []string, []string) (int, error) { *calls++; return 127, os.ErrNotExist }
	code, _, stderr := runCLI(t, []string{"start", "command"}, false, false)
	if code != 127 || *calls != 1 || strings.Count(stderr, "tycswap start:") != 1 {
		t.Fatalf("code=%d calls=%d stderr=%q", code, *calls, stderr)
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

	var selectCalls int
	prevSelect := startSelect
	t.Cleanup(func() { startSelect = prevSelect })
	startSelect = func(string, string, io.Writer) string {
		selectCalls++
		return ""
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
			selectCalls = 0
			if tc.def != "" {
				startResolveDefault = func() (string, error) { return tc.def, nil }
			}
			code, out, stderr := runCLI(t, tc.argv, false, false)
			if code != 1 || out != "" || !strings.Contains(stderr, "not supported") {
				t.Fatalf("code=%d out=%q stderr=%q", code, out, stderr)
			}
			if selectCalls != 0 || *calls != 0 {
				t.Fatalf("selectCalls=%d execCalls=%d, want 0/0", selectCalls, *calls)
			}
		})
	}

	t.Run("versioned Linux Claude executable", func(t *testing.T) {
		if err := os.Remove(alias); err != nil {
			t.Fatal(err)
		}
		versionedDir := filepath.Join(home, ".local", "share", "claude", "versions")
		if err := os.MkdirAll(versionedDir, 0o700); err != nil {
			t.Fatal(err)
		}
		versioned := filepath.Join(versionedDir, "2.1.0")
		if err := os.WriteFile(versioned, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(versioned, alias); err != nil {
			t.Fatal(err)
		}
		*calls = 0
		selectCalls = 0
		var execBin string
		var execArgs []string
		startExec = func(bin string, args, _ []string) (int, error) {
			*calls++
			execBin = bin
			execArgs = args
			return 23, nil
		}
		code, _, stderr := runCLI(t, []string{"start", "--", versioned}, false, false)
		if code != 23 || *calls != 1 || selectCalls != 1 || stderr != "" {
			t.Fatalf("plain start: code=%d execs=%d selects=%d stderr=%q", code, *calls, selectCalls, stderr)
		}
		if execBin != versioned || !reflect.DeepEqual(execArgs, []string{versioned}) {
			t.Fatalf("plain start: execBin=%q execArgs=%q", execBin, execArgs)
		}

		// Native Claude also rewrites --model mythos to nativeMythosModel.
		*calls = 0
		code, _, _ = runCLI(t, []string{"start", "--", versioned, "--model", "mythos"}, false, false)
		if code != 23 || *calls != 1 || execBin != versioned || !reflect.DeepEqual(execArgs, []string{versioned, "--model", nativeMythosModel}) {
			t.Fatalf("mythos alias: code=%d execs=%d execBin=%q execArgs=%q", code, *calls, execBin, execArgs)
		}
	})
}
