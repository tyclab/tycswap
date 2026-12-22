//go:build linux

package cli

import (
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
		versioned := versionedClaude(t, r)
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

// versionedClaude is the executable a provisioner's launcher passes to start:
// the native installer's versioned file, which its claude symlink names.
func versionedClaude(t *testing.T, r *ruleStart) string {
	t.Helper()
	versioned := filepath.Join(r.sw.Home, ".local", "share", "claude", "versions", "2.1.0")
	alias := filepath.Join(r.sw.Home, ".local", "bin", "claude")
	if err := os.MkdirAll(filepath.Dir(alias), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, versioned, "#!/bin/sh\n")
	if err := os.Symlink(versioned, alias); err != nil {
		t.Fatal(err)
	}
	startResolve = func(name string) (string, error) { return name, nil }
	return versioned
}

// startsNothing runs start with args, which end in command, over a store with
// a log and checks that bin ran with command and the environment as they came
// in, that its exit code came back, and that tycswap printed nothing and
// changed nothing under the home and the store, also where a signal arrives
// before the launch.
func (r *ruleStart) startsNothing(t *testing.T, bin string, command []string, args ...string) {
	t.Helper()
	r.startsNothingIn(t, os.Environ(), bin, command, args...)
}

// startsNothingIn is startsNothing where bin gets env instead.
func (r *ruleStart) startsNothingIn(t *testing.T, env []string, bin string, command []string, args ...string) {
	t.Helper()
	launches, prev := 0, startExec
	defer func() { startExec = prev }()
	before := storeTree(t)
	startExec = func(ran string, argv, got []string) (int, error) {
		launches++
		endTracesBySignal(os.Interrupt)
		if ran != bin || !slices.Equal(argv, command) || !slices.Equal(got, env) {
			t.Errorf("ran %s with %q, environment as wanted %v; want %s with %q", ran, argv, slices.Equal(got, env), bin, command)
		}
		return 7, nil
	}
	code, out, stderr := runCLI(t, append(append([]string{"start"}, args...), command...), false, false)
	if code != 7 || launches != 1 || out != "" || stderr != "" {
		t.Errorf("exit %d after %d launches, stdout %q, stderr %q; want the command's exit 7 and no output", code, launches, out, stderr)
	}
	if line := startLogLine(t, r.sw.BackupDir()); line != "" {
		t.Errorf("the log got %q", line)
	}
	if storeTree(t) != before {
		t.Error("the home or the store changed")
	}
}

// noStartFixture is a store with a log whose one ready start account is 2,
// and the executable of Claude Code.
func noStartFixture(t *testing.T) (*ruleStart, string) {
	t.Helper()
	r := ruleFixture(t, fableTickFixture{})
	r.sign(t, "2")
	writeFile(t, filepath.Join(r.sw.BackupDir(), "tycswap.log"), "")
	return r, versionedClaude(t, r)
}

func inLinkedSession(t *testing.T, r *ruleStart) {
	t.Setenv(secureStorageEnv, launchOn(t, r.sw, ownOf(r.sw, "2")))
	t.Cleanup(func() { fableSessionProcess, mythosSessionDir, sessionLinkPath, sessionLinkErr = false, "", "", nil })
}

func onCallersLogin(t *testing.T, _ *ruleStart) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/caller/config")
	t.Setenv(secureStorageEnv, "/caller/store")
}

// inheritStart sets the variables a start hands its session and queues a next
// start.
func inheritStart(t *testing.T, r *ruleStart) {
	t.Helper()
	for _, key := range []string{startFamilyEnv, startFamilySourceEnv, startAnswerEnv, recoveredFableEnv} {
		t.Setenv(key, "inherited")
	}
	writeFile(t, filepath.Join(r.sw.BackupDir(), "next-start.json"), `{"model":"mythos","id":"rule-next"}`)
}

// startRefusals are states in which every start is refused, with the refusal
// of an Opus start.
var startRefusals = map[string]struct {
	refusal string
	setup   func(t *testing.T, r *ruleStart)
}{
	"every start account disabled": {`tycswap enable 1`, func(t *testing.T, r *ruleStart) {
		for _, num := range []string{"1", "2", "3", "4"} {
			setRecord(t, r.sw, num, "disabled", true)
		}
	}},
	"the store writable by others": {`could not verify this launch's allocation in the account store`, func(t *testing.T, r *ruleStart) {
		if err := os.Chmod(r.sw.BackupDir(), 0o777); err != nil {
			t.Fatal(err)
		}
		prev := paths.PrivateRootChmod
		paths.PrivateRootChmod = func(string, os.FileMode) error { return nil }
		t.Cleanup(func() { paths.PrivateRootChmod = prev })
	}},
	"the store cannot be opened": {`could not verify the account for launch`, func(t *testing.T, _ *ruleStart) {
		prev := newSwitcher
		newSwitcher = func(store.Options) (*core.Switcher, error) { return nil, errors.New("unavailable") }
		t.Cleanup(func() { newSwitcher = prev })
	}},
	"a settings file that overrides authentication": {`settings\.local\.json sets apiKeyHelper`, func(t *testing.T, _ *ruleStart) {
		writeFile(t, filepath.Join(".claude", "settings.local.json"), `{"apiKeyHelper":"/bin/helper"}`)
	}},
}

// placed checks that claude with args is the launches-th start, placed on
// Account-2's own login with its line in the log.
func (r *ruleStart) placed(t *testing.T, launches int, claude string, args []string) {
	t.Helper()
	command := append([]string{claude}, args...)
	if code, msg := r.run(t, append([]string{"--"}, command...)...); code != 23 || msg != "" || !slices.Equal(r.rec.args, command) {
		t.Fatalf("%q: exit %d %q, ran %q", args, code, msg, r.rec.args)
	}
	r.cameUpOn(t, launches, "2")
	if line := startLogLine(t, r.sw.BackupDir()); !strings.HasSuffix(line, "; launching") {
		t.Fatalf("%q: start's line %q", args, line)
	}
	writeFile(t, filepath.Join(r.sw.BackupDir(), "tycswap.log"), "")
}

func TestStartOfAVersionOrHelpCall(t *testing.T) {
	// Inside a linked session with a next start queued, and with a login of
	// the caller's own.
	environments := map[string]func(t *testing.T, r *ruleStart){
		"in a linked session":         inLinkedSession,
		"with the caller's own login": onCallersLogin,
	}
	for _, arg := range []string{"--version", "-v", "-V", "--help", "-h"} {
		for where, setup := range environments {
			for name, options := range map[string][]string{
				"":                       {"--"},
				", --account":            {"--account", "2", "--"},
				", an unknown --account": {"--account", "99", "--"},
			} {
				t.Run(arg+" "+where+name, func(t *testing.T) {
					r, claude := noStartFixture(t)
					setup(t, r)
					inheritStart(t, r)
					r.startsNothing(t, claude, []string{claude, arg}, options...)
				})
			}
		}
	}

	t.Run("claude by its name", func(t *testing.T) {
		r, claude := noStartFixture(t)
		startResolve = func(string) (string, error) { return claude, nil }
		r.startsNothing(t, claude, []string{"claude", "--version"}, "--")
	})

	t.Run("while every start is refused", func(t *testing.T) {
		for name, tc := range startRefusals {
			t.Run(name, func(t *testing.T) {
				r, claude := noStartFixture(t)
				tc.setup(t, r)
				r.refused(t, tc.refusal, "--", claude, "--model", "opus")
				writeFile(t, filepath.Join(r.sw.BackupDir(), "tycswap.log"), "")
				r.startsNothing(t, claude, []string{claude, "--version"}, "--")
			})
		}
	})

	t.Run("a further or another argument is placed", func(t *testing.T) {
		r, claude := noStartFixture(t)
		for i, args := range [][]string{
			{"--version", "--debug"}, {"-p", "--help"}, {"agents", "--help"}, {"--help", ""}, {"--", "--version"}, {"-v", "--"},
			{"agents"}, {"version"}, {"--VERSION"}, {"--"}, {""},
		} {
			r.placed(t, i+1, claude, args)
		}
	})

	t.Run("another command is refused", func(t *testing.T) {
		r, _ := noStartFixture(t)
		for _, arg := range []string{"--version", "-v", "-V", "--help", "-h"} {
			r.refused(t, `tycswap start starts Claude Code; run other-command directly`, "--", "/fixture/other-command", arg)
		}
	})

	t.Run("--mythos takes no command", func(t *testing.T) {
		r, claude := noStartFixture(t)
		if code, msg := r.run(t, "--mythos", "--", claude, "--version"); code != 2 || r.rec.execs != 0 || !strings.Contains(msg, "--mythos takes only") {
			t.Fatalf("exit %d after %d launches: %q", code, r.rec.execs, msg)
		}
	})

	// A lookup through "." in PATH returns the path together with an error.
	t.Run("a command that is found but not resolved", func(t *testing.T) {
		r, claude := noStartFixture(t)
		startResolve = func(string) (string, error) { return claude, exec.ErrDot }
		code, msg := r.run(t, "--", "claude", "--version")
		if want := "tycswap start: Could not launch command: " + exec.ErrDot.Error() + "\n"; code != 1 || msg != want || r.rec.execs != 0 {
			t.Fatalf("exit %d after %d launches: %q, want 1 with %q", code, r.rec.execs, msg, want)
		}
		if line := startLogLine(t, r.sw.BackupDir()); !strings.HasSuffix(line, "; not launched, exit 1") {
			t.Fatalf("start's line %q", line)
		}
	})

	t.Run("a failed launch", func(t *testing.T) {
		r, claude := noStartFixture(t)
		before := storeTree(t)
		startExec = func(string, []string, []string) (int, error) { return 127, os.ErrNotExist }
		code, msg := r.run(t, "--", claude, "--version")
		if want := "tycswap start: Could not launch command: " + os.ErrNotExist.Error() + "\n"; code != 127 || msg != want || storeTree(t) != before {
			t.Fatalf("exit %d %q, store unchanged %v; want 127 with %q", code, msg, storeTree(t) == before, want)
		}
	})
}

func TestStartOfASubcommandThatOpensNoSession(t *testing.T) {
	t.Run("a login subcommand", func(t *testing.T) {
		for where, setup := range map[string]func(t *testing.T, r *ruleStart){
			"on the default login":        func(*testing.T, *ruleStart) {},
			"with the caller's own login": onCallersLogin,
		} {
			for _, sub := range []string{"status", "login", "logout"} {
				t.Run("auth "+sub+" "+where, func(t *testing.T) {
					r, claude := noStartFixture(t)
					setup(t, r)
					inheritStart(t, r)
					r.startsNothing(t, claude, []string{claude, "auth", sub}, "--")
				})
			}
		}
	})

	t.Run("each listed word", func(t *testing.T) {
		for _, args := range [][]string{
			{"auth"}, {"setup-token"}, {"update"}, {"upgrade"}, {"install", "stable"}, {"doctor"},
			{"mcp"}, {"mcp", "--help"}, {"mcp", "add", "--client-secret", "notes", "https://mcp.example.com"}, {"mcp", "get", "eval"},
			{"plugin"}, {"plugin", "install", "notes"}, {"plugin", "install", "eval-notes"}, {"plugins", "list"},
			{"purge", "--dry-run"}, {"auto-mode", "critique"}, {"accept-program", "/opt/tool"},
			{"gateway", "--config", "gateway.yaml"}, {"self-hosted-agent-proxy", "status"},
			{"logs", "a1b2"}, {"stop", "a1b2"}, {"kill", "a1b2"}, {"rm", "a1b2"},
			{"update", "the", "docs"}, {"doctor", ""}, {"install", "--", "--bare"},
		} {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				r, claude := noStartFixture(t)
				inheritStart(t, r)
				r.startsNothing(t, claude, append([]string{claude}, args...), "--")
			})
		}
	})

	own := [][]string{
		{"mcp", "add", "--transport", "http", "--scope", "user", "srv", "https://example.test/mcp"}, {"plugin", "configure", "notes", "--values-stdin"},
		{"auth", "login", "--console"}, {"auth", "status", "--json"}, {"mcp", "add", "--scope=user", "srv", "https://example.test/mcp"},
	}
	for _, option := range strings.Fields(`
		--accept-command --all --api-url --author --author-email --available --callback-port --check --claudeai --client-id
		--client-secret --config --console --data-size --description --discard --dry-run --email --env --force --header --interactive
		--json --keep-data --key-file --label --marketplace --message --no-browser --profile --prune --push --scope --sparse --sso
		--strict --text --transport --values-stdin --web --with --yes -H -a -e -f -i -m -s -t -y --help -h`) {
		own = append(own, []string{"doctor", option})
	}
	for name, calls := range map[string][][]string{
		"the subcommands' own options": own,
		"behind the bare --": {
			{"mcp", "add", "srv", "--", "npx", "-y", "pkg", "--bg"}, {"mcp", "add", "srv", "--", "npx", "-p", "pkg", "cmd"},
			{"mcp", "add", "--scope", "user", "srv", "--", "cmd", "--background", "--", "x"}, {"update", "--", "--bg"},
			{"mcp", "add", "srv", "--scope=user", "--", "npx", "-y", "pkg"}, {"install", "--force", "--", "stable", "--", "--bg"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, args := range calls {
				t.Run(strings.Join(args, " "), func(t *testing.T) {
					r, claude := noStartFixture(t)
					inheritStart(t, r)
					r.startsNothing(t, claude, append([]string{claude}, args...), "--")
				})
			}
		})
	}

	t.Run("while every start is refused", func(t *testing.T) {
		for name, tc := range startRefusals {
			for _, args := range [][]string{{"update"}, {"doctor"}, {"auth", "login"}} {
				t.Run(strings.Join(args, " ")+", "+name, func(t *testing.T) {
					r, claude := noStartFixture(t)
					tc.setup(t, r)
					r.refused(t, tc.refusal, "--", claude, "--model", "opus")
					writeFile(t, filepath.Join(r.sw.BackupDir(), "tycswap.log"), "")
					r.startsNothing(t, claude, append([]string{claude}, args...), "--")
				})
			}
		}
	})

	t.Run("inside a session", func(t *testing.T) {
		for _, args := range [][]string{{"auth", "status"}, {"mcp", "list"}, {"plugin", "configure", "notes"}, {"logs", "a1b2"}} {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				r, claude := noStartFixture(t)
				inLinkedSession(t, r)
				inheritStart(t, r)
				r.startsNothing(t, claude, append([]string{claude}, args...), "--")
			})
		}
	})

	for name, calls := range map[string][][]string{
		"plugin eval is placed": {
			{"plugin", "eval"}, {"plugin", "eval", "init"}, {"plugins", "eval", "notes"},
			{"plugin", "--verbose", "eval"}, {"plugins", "install", "eval"},
		},
		"a background flag is placed": {
			{"update", "--bg", "the docs"}, {"auth", "status", "--bg"}, {"mcp", "add", "srv", "--background", "x"},
			{"mcp", "add", "--bg", "srv", "--", "cmd"},
		},
		"the print flag is placed": {
			{"doctor", "-p"}, {"update", "--print"}, {"mcp", "--model", "opus", "-p"}, {"purge", "--dry-run", "-p"},
		},
		"an option behind a -- that is an option's value is placed": {
			{"update", "--name", "--", "--bg", "x"}, {"doctor", "-m", "--", "--bg", "x"},
		},
		"another option of Claude Code or an unknown one is placed": {
			{"update", "--model", "opus"}, {"update", "--name", "x"}, {"mcp", "list", "--debug"}, {"update", "--bg=x"}, {"update", "-b", "x"}, {"doctor", "--no-such-option"},
			{"doctor", "--version"}, {"doctor", "--JSON"}, {"mcp", "add", "-s=user", "srv", "cmd"}, {"purge", "-ay"}, {"doctor", "-"},
		},
		"a subcommand that runs or reopens sessions is placed": {
			{"agents"}, {"attach", "a1b2"}, {"respawn", "a1b2"}, {"daemon", "status"}, {"import"},
			{"remote-control"}, {"rc"}, {"self-hosted-runner", "setup"}, {"ultrareview"},
		},
		"a word that is not first or not exact is placed": {
			{"--model", "opus", "mcp", "list"}, {"--verbose", "update"}, {"-p", "update"}, {"--", "mcp"}, {"", "mcp"},
			{"MCP"}, {"Plugin", "list"}, {"mcp list"}, {"mcp "}, {"config"}, {"eval"}, {"help"}, {"help", "mcp"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, args := range calls {
				t.Run(strings.Join(args, " "), func(t *testing.T) {
					r, claude := noStartFixture(t)
					r.placed(t, 1, claude, args)
				})
			}
		})
	}

	t.Run("--account is refused", func(t *testing.T) {
		onDefault := func(*testing.T, *ruleStart) {}
		for name, tc := range map[string]struct {
			account, word, further, signIn string
			setup                          func(t *testing.T, r *ruleStart)
		}{
			"auth login on 2":   {"2", "auth", "login", " tycswap login 2 --lineage mythos signs in that account's own login.", onDefault},
			"auth logout on 99": {"99", "auth", "logout", " tycswap login 99 --lineage mythos signs in that account's own login.", onDefault},
			"mcp list on 2":     {"2", "mcp", "list", "", onDefault},
			"mcp list on 99":    {"99", "mcp", "list", "", onDefault},
			"plugin list on 2":  {"2", "plugin", "list", "", onDefault},
			"mcp list on 2 with the caller's own login": {"2", "mcp", "list", "", onCallersLogin},
		} {
			t.Run(name, func(t *testing.T) {
				r, claude := noStartFixture(t)
				tc.setup(t, r)
				before := storeTree(t)
				code, out, msg := runCLI(t, []string{"start", "--account", tc.account, "--", claude, tc.word, tc.further}, false, false)
				want := "tycswap start: claude " + tc.word + " opens no session and runs on the login the caller is on; run it without --account." + tc.signIn + "\n"
				if code != 2 || r.rec.execs != 0 || out != "" || msg != want || storeTree(t) != before {
					t.Fatalf("exit %d after %d launches, stdout %q, stderr %q, store unchanged %v; want 2 with %q", code, r.rec.execs, out, msg, storeTree(t) == before, want)
				}
			})
		}
	})

	t.Run("a call that an option makes a start keeps --account", func(t *testing.T) {
		r, claude := noStartFixture(t)
		r.sign(t, "3")
		if code, msg := r.run(t, "--account", "3", "--", claude, "update", "--bg", "x"); code != 23 || msg != "" {
			t.Fatalf("exit %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "3")
	})

	t.Run("another command is refused", func(t *testing.T) {
		r, _ := noStartFixture(t)
		for _, args := range [][]string{{"update"}, {"auth", "status"}, {"plugin", "list"}} {
			r.refused(t, `tycswap start starts Claude Code; run other-command directly`, append([]string{"--", "/fixture/other-command"}, args...)...)
		}
	})

	t.Run("a failed launch", func(t *testing.T) {
		r, claude := noStartFixture(t)
		before := storeTree(t)
		startExec = func(string, []string, []string) (int, error) { return 127, os.ErrNotExist }
		code, msg := r.run(t, "--", claude, "mcp", "list")
		if want := "tycswap start: Could not launch command: " + os.ErrNotExist.Error() + "\n"; code != 127 || msg != want || storeTree(t) != before {
			t.Fatalf("exit %d %q, store unchanged %v; want 127 with %q", code, msg, storeTree(t) == before, want)
		}
	})
}

func TestStartOfNoSessionWithADeadLink(t *testing.T) {
	remove := func(t *testing.T, path string) {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		dropped bool
		storage func(t *testing.T, r *ruleStart) string
	}{
		"the link is gone": {true, func(t *testing.T, r *ruleStart) string {
			link := launchOn(t, r.sw, ownOf(r.sw, "2"))
			remove(t, link)
			return link
		}},
		"a folder stands in the link's place": {true, func(t *testing.T, r *ruleStart) string {
			link := launchOn(t, r.sw, ownOf(r.sw, "2"))
			remove(t, link)
			writeFile(t, filepath.Join(link, ".credentials.json"), "{}")
			return link
		}},
		"the link leads nowhere": {true, func(t *testing.T, r *ruleStart) string {
			link := launchOn(t, r.sw, ownOf(r.sw, "2"))
			remove(t, ownOf(r.sw, "2"))
			return link
		}},
		"the link is there": {false, func(t *testing.T, r *ruleStart) string {
			return launchOn(t, r.sw, ownOf(r.sw, "2"))
		}},
		"the link is there in a links folder open to others": {false, func(t *testing.T, r *ruleStart) string {
			link := launchOn(t, r.sw, ownOf(r.sw, "2"))
			if err := os.Chmod(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			return link
		}},
		"a folder of the caller's own": {false, func(t *testing.T, _ *ruleStart) string { return t.TempDir() }},
		"a folder of the caller's own that is missing": {false, func(t *testing.T, _ *ruleStart) string {
			return filepath.Join(t.TempDir(), "missing")
		}},
	} {
		for _, args := range [][]string{{"auth", "status"}, {"mcp", "list"}, {"--version"}} {
			t.Run(name+", "+strings.Join(args, " "), func(t *testing.T) {
				r, claude := noStartFixture(t)
				t.Cleanup(func() { fableSessionProcess, mythosSessionDir, sessionLinkPath, sessionLinkErr = false, "", "", nil })
				t.Setenv(secureStorageEnv, tc.storage(t, r))
				inheritStart(t, r)
				env := os.Environ()
				if tc.dropped {
					env = slices.DeleteFunc(env, func(entry string) bool { return strings.HasPrefix(entry, secureStorageEnv+"=") })
				}
				r.startsNothingIn(t, env, claude, append([]string{claude}, args...), "--")
			})
		}
	}
}
