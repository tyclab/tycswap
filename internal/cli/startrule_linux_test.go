//go:build linux

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

var (
	listBoth  = []string{"claude-opus-5-5", "claude-fable-5-2", fixtureMythosModel}
	listFable = []string{"claude-opus-5-5", "claude-fable-5-2"}
	listMyth  = []string{"claude-opus-5-5", fixtureMythosModel}
	listOpus  = []string{"claude-opus-5-5"}
)

// ruleStart is a start over the fixture store of accounts 1 to 4, whose plans
// run Fable, with no own login signed in and no model list known.
type ruleStart struct {
	sw   *core.Switcher
	rec  *startRecord
	asks []string
}

// ruleFixture builds fx (the default login on Account-1 unless fx.def says
// otherwise) and makes start record its child; an allocation question fails
// the test unless the test answers it.
func ruleFixture(t *testing.T, fx fableTickFixture) *ruleStart {
	t.Helper()
	if fx.def == "" {
		fx.def = "1"
	}
	if fx.usage == nil {
		fx.usage = map[string][3]float64{"1": {5, 5, 5}, "2": {5, 5, 5}, "3": {5, 5, 5}, "4": {5, 5, 5}}
	}
	sw, rec := fableStartLogin(t, fx)
	startResolve = func(name string) (string, error) { return filepath.Join("/fixture", filepath.Base(name)), nil }
	for _, key := range []string{secureStorageEnv, startFamilyEnv, hookFamilySourceEnv, startAnswerEnv, recoveredFableEnv, "TYCSWAP_PLACEMENT_BROKER", "ANTHROPIC_BASE_URL", "ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_FOUNDRY"} {
		testutil.Unsetenv(t, key)
	}
	r := &ruleStart{sw: sw, rec: rec}
	prev := askPlacement
	t.Cleanup(func() { askPlacement = prev })
	askPlacement = func(_ ioStreams, question, _ string, _ bool) (bool, error) {
		t.Errorf("unexpected allocation question: %s", question)
		return false, errors.New("unexpected question")
	}
	return r
}

// answer makes the allocation question answer use (Use or Wait), or fail with
// err, after during runs; it records each question.
func (r *ruleStart) answer(use bool, err error, during func()) {
	askPlacement = func(_ ioStreams, question, _ string, _ bool) (bool, error) {
		r.asks = append(r.asks, question)
		if during != nil {
			during()
		}
		return use, err
	}
}

func (r *ruleStart) list(t *testing.T, num string, models []string) {
	t.Helper()
	recordModelList(t, r.sw, num, models)
}

// recordModelList records account num's known model list.
func recordModelList(t *testing.T, sw *core.Switcher, num string, models []string) {
	t.Helper()
	data, err := sw.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cvp.Record(sw.BackupDir(), store.CVPKey(data, num), cvp.Result{Status: cvp.None, Models: models, CheckedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

func (r *ruleStart) sign(t *testing.T, nums ...string) {
	t.Helper()
	for _, num := range nums {
		signInOwnLogin(t, r.sw, num)
	}
}

func ownOf(sw *core.Switcher, num string) string {
	return store.MythosLoginDir(sw.BackupDir(), fableEmail(num), "")
}

func (r *ruleStart) run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	code, _, msg := runCLI(t, append([]string{"start"}, args...), false, false)
	return code, msg
}

// cameUpOn checks the start launched once more, on num's own login through a
// link of its own, and returns the link.
func (r *ruleStart) cameUpOn(t *testing.T, execs int, num string) string {
	t.Helper()
	if r.rec.execs != execs {
		t.Fatalf("launches = %d, want %d", r.rec.execs, execs)
	}
	return assertNativeStore(t, r.rec.env, ownOf(r.sw, num))
}

// refused checks the start was refused with exit 1, launched nothing, left
// no link and printed one line matching want.
func (r *ruleStart) refused(t *testing.T, want string, args ...string) string {
	t.Helper()
	before := r.rec.execs
	links := linkCount(t)
	code, msg := r.run(t, args...)
	if code != 1 || r.rec.execs != before {
		t.Fatalf("start %v: exit %d, launches %d, want a refusal: %s", args, code, r.rec.execs-before, msg)
	}
	if !regexp.MustCompile(want).MatchString(msg) || strings.Count(strings.TrimSpace(msg), "\n") != 0 {
		t.Fatalf("start %v: line %q, want one line matching %s", args, msg, want)
	}
	if linkCount(t) != links {
		t.Fatalf("start %v left a session link behind", args)
	}
	return msg
}

func linkCount(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(paths.GetBackupRoot(), "links"))
	if err != nil && !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) {
		t.Fatal(err)
	}
	return len(entries)
}

func TestStartRule(t *testing.T) {
	t.Run("the no-start mark passes over the account", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "1", "2")
		setRecord(t, r.sw, "1", store.NoStartKey, true)
		if code, msg := r.run(t); code != 23 || msg != "" {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
	})

	t.Run("a marked account holds every shared login", func(t *testing.T) {
		for _, off := range []bool{false, true} {
			for _, args := range [][]string{nil, {"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "fable"}} {
				r := ruleFixture(t, fableTickFixture{off: off, live: "1", logins: []string{"1"}})
				r.sign(t, "1", "3")
				r.list(t, "1", listFable)
				r.list(t, "3", listFable)
				setRecord(t, r.sw, "1", store.NoStartKey, true)
				def, fable := defaultLive(t, r.sw), storeLive(t, r.sw)
				if code, msg := r.run(t, args...); code != 23 || msg != "" {
					t.Fatalf("off=%t %v: %d %q", off, args, code, msg)
				}
				r.cameUpOn(t, 1, "3")
				if defaultLive(t, r.sw) != def || storeLive(t, r.sw) != fable {
					t.Fatalf("off=%t %v: a shared login moved", off, args)
				}
			}
		}
	})

	t.Run("the shared logins stay on a marked, disabled or at-limit account", func(t *testing.T) {
		for _, why := range []string{"marked", "disabled", "at its limit"} {
			for _, args := range [][]string{nil, {"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "fable"}, {"--", "claude", "--model", "sonnet"}, {"--mythos"}} {
				usage := map[string][3]float64{"1": {5, 5, 5}, "3": {5, 5, 5}}
				if why == "at its limit" {
					usage["1"] = [3]float64{100, 100, 100}
				}
				r := ruleFixture(t, fableTickFixture{live: "1", logins: []string{"1"}, usage: usage})
				r.sign(t, "3")
				r.list(t, "3", listBoth)
				switch why {
				case "marked":
					setRecord(t, r.sw, "1", store.NoStartKey, true)
				case "disabled":
					setRecord(t, r.sw, "1", "disabled", true)
				}
				def, fable := defaultLive(t, r.sw), storeLive(t, r.sw)
				if code, msg := r.run(t, args...); code != 23 {
					t.Fatalf("%s %v: %d %q", why, args, code, msg)
				}
				r.cameUpOn(t, 1, "3")
				if defaultLive(t, r.sw) != def || storeLive(t, r.sw) != fable {
					t.Fatalf("%s %v: a shared login moved", why, args)
				}
				for _, state := range []string{filepath.Join(r.sw.BackupDir(), "autoswitch_state.json"), filepath.Join(paths.FableStoreDir(r.sw.BackupDir()), "autoswitch_state.json")} {
					if strings.Contains(readOrAbsent(t, state), "startHolds") {
						t.Fatalf("%s %v: a start hold exists in %s", why, args, state)
					}
				}
			}
		}
	})

	t.Run("no Mythos login in use is chosen after the launch and the hook", func(t *testing.T) {
		for _, model := range []string{"opus", "sonnet", "fable"} {
			r := ruleFixture(t, fableTickFixture{live: "3", logins: []string{"3"}})
			r.sign(t, "2")
			if code, msg := r.run(t, "--", "claude", "--model", model); code != 23 || msg != "" {
				t.Fatalf("%s start: %d %q", model, code, msg)
			}
			link := r.cameUpOn(t, 1, "2")
			if got := selectedMythos(t, r.sw.BackupDir()); got != "" {
				t.Fatalf("%s: after the launch the Mythos login in use is %q", model, got)
			}
			runHook(t, link, "startup", hookSession, "claude-"+model+"-5-5", nil)
			if target, _ := os.Readlink(link); target == ownOf(r.sw, "2") {
				t.Fatalf("%s: the hook left the session where it came up", model)
			}
			if got := selectedMythos(t, r.sw.BackupDir()); got != "" {
				t.Fatalf("%s: after the hook the Mythos login in use is %q", model, got)
			}
		}
	})

	t.Run("one start account takes every session and nothing shared moves", func(t *testing.T) {
		for _, off := range []bool{false, true} {
			for _, args := range [][]string{nil, {"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "sonnet"}, {"--", "claude", "--resume", startLoginSession}} {
				r := ruleFixture(t, fableTickFixture{off: off, live: "2", logins: []string{"2"}})
				r.sign(t, "3")
				setRecord(t, r.sw, "2", store.NoStartKey, true)
				def, fable, roster := defaultLive(t, r.sw), storeLive(t, r.sw), rosterFile(t, r.sw)
				if code, msg := r.run(t, args...); code != 23 || msg != "" {
					t.Fatalf("off=%t %v: %d %q", off, args, code, msg)
				}
				r.cameUpOn(t, 1, "3")
				if defaultLive(t, r.sw) != def || storeLive(t, r.sw) != fable || rosterFile(t, r.sw) != roster || selectedMythos(t, r.sw.BackupDir()) != "" {
					t.Fatalf("off=%t %v: a shared login, the roster or the Mythos selection changed", off, args)
				}
			}
		}
	})

	t.Run("a start account that cannot take the start is passed over without a line", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "1", "4")
		setRecord(t, r.sw, "1", "disabled", true)
		writeFile(t, filepath.Join(ownOf(r.sw, "2"), ".credentials.json"), `{}`)
		if err := os.MkdirAll(filepath.Join(ownOf(r.sw, "3"), ".credentials.json"), 0o700); err != nil {
			t.Fatal(err)
		}
		if code, msg := r.run(t); code != 23 || msg != "" {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "4")
	})

	t.Run("--account names the own login", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"1": {5, 5, 5}, "2": {100, 100, 100}}})
		r.sign(t, "1", "2")
		r.list(t, "1", listBoth)
		r.list(t, "2", listFable)
		code, msg := r.run(t, "--account", "2", "--", "claude", "--model", "sonnet")
		if code != 23 || !strings.Contains(msg, "at its limit") || strings.Count(msg, "\n") != 1 {
			t.Fatalf("--account 2: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
		// The hook places the session as after a start without --account.
		link := envValue(r.rec.env, secureStorageEnv)
		runHook(t, link, "startup", hookSession, "claude-sonnet-5-5", nil)
		requireLinkTarget(t, link, r.sw.DefaultProfileDir())
		if code, msg := r.run(t, "--", "claude", "--model", "sonnet"); code != 23 || msg != "" {
			t.Fatalf("without --account: %d %q", code, msg)
		}
		plain := r.cameUpOn(t, 2, "1")
		runHook(t, plain, "startup", hookOtherSession, "claude-sonnet-5-5", nil)
		requireLinkTarget(t, plain, r.sw.DefaultProfileDir())
	})

	t.Run("the caller's own login is launched unchanged", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		caller := t.TempDir()
		t.Setenv("CLAUDE_CONFIG_DIR", caller)
		if code, msg := r.run(t, "--", "claude", "--model", "opus"); code != 23 || msg != "" || envValue(r.rec.env, "CLAUDE_CONFIG_DIR") != caller || envValue(r.rec.env, secureStorageEnv) != "" {
			t.Fatalf("without --account: %d %q", code, msg)
		}
		if code, msg := r.run(t, "--account", "2"); code != 23 || msg != "tycswap start: Skipping the requested start login because CLAUDE_CONFIG_DIR is set; launching unchanged.\n" {
			t.Fatalf("with --account: %d %q", code, msg)
		}
		r.refused(t, `Cannot start an independent Mythos session because CLAUDE_CONFIG_DIR is set\.`, "--mythos")
	})

	t.Run("a queued Mythos start leaves the caller's own login alone", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		next := filepath.Join(r.sw.BackupDir(), "next-start.json")
		writeFile(t, next, `{"model":"mythos","id":"rule-next"}`)
		t.Setenv("ANTHROPIC_API_KEY", "fake-key")
		prev := newSwitcher
		newSwitcher = func(store.Options) (*core.Switcher, error) {
			t.Error("the account store was opened")
			return nil, errors.New("not to be opened")
		}
		t.Cleanup(func() { newSwitcher = prev })
		if code, msg := r.run(t); code != 23 || msg != "" || readOrAbsent(t, next) != `{"model":"mythos","id":"rule-next"}` {
			t.Fatalf("queued Mythos with the caller's login: %d %q", code, msg)
		}
		if !reflect.DeepEqual(r.rec.args[1:], []string{}) || envValue(r.rec.env, secureStorageEnv) != "" || envValue(r.rec.env, "ANTHROPIC_API_KEY") != "fake-key" {
			t.Fatalf("not launched unchanged: %q on %q", r.rec.args, envValue(r.rec.env, secureStorageEnv))
		}
	})

	t.Run("inside a linked session", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2", "3")
		setRecord(t, r.sw, "2", store.NoStartKey, true)
		root := r.sw.BackupDir()
		outer := launchOn(t, r.sw, ownOf(r.sw, "2"))
		// The outer session is bound to its link, as its hook binds it.
		target := ownOf(r.sw, "2")
		scope, err := reporting.SessionTargetScope(root, target)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reporting.BindSessionLink(root, hookSession, outer, "opus", scope, reporting.SessionBindOptions{}, time.Now()); err != nil {
			t.Fatal(err)
		}
		// boundToOuter: after a hook of the nested process, the outer session
		// still holds its link, which still points where it did.
		boundToOuter := func(t *testing.T, nested string) {
			t.Helper()
			runHook(t, nested, "startup", hookThirdSession, "claude-opus-5-5", nil)
			if token := savedLinkField(t, root, hookSession, "token"); token != filepath.Base(outer) {
				t.Fatalf("the outer session's link is %v, want %s", token, filepath.Base(outer))
			}
			requireLinkTarget(t, outer, target)
		}
		t.Setenv(secureStorageEnv, outer)
		t.Cleanup(func() { fableSessionProcess, mythosSessionDir, sessionLinkPath, sessionLinkErr = false, "", "", nil })
		if code, msg := r.run(t); code != 23 || msg != "" {
			t.Fatalf("nested start: %d %q", code, msg)
		}
		if link := r.cameUpOn(t, 1, "3"); link == outer {
			t.Fatal("the nested start took the outer session's link")
		}
		boundToOuter(t, envValue(r.rec.env, secureStorageEnv))
		t.Setenv(secureStorageEnv, outer)
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		if code, msg := r.run(t, "--", "claude"); code != 23 || msg != "" || envValue(r.rec.env, secureStorageEnv) != target {
			t.Fatalf("nested caller login: %d %q on %q", code, msg, envValue(r.rec.env, secureStorageEnv))
		}
		boundToOuter(t, envValue(r.rec.env, secureStorageEnv))
	})

	t.Run("a Claude settings file that overrides authentication refuses every placed start", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		local := filepath.Join(".claude", "settings.local.json")
		for _, file := range []string{`{"apiKeyHelper":"/bin/secret-helper"}`, `{"env":{"ANTHROPIC_AUTH_TOKEN":"sk-secret-value"}}`, `{"env":{"ANTHROPIC_BASE_URL":"https://proxy.invalid"}}`} {
			writeFile(t, local, file)
			for _, args := range [][]string{nil, {"--mythos"}, {"--", "claude", "--model", "fable"}} {
				msg := r.refused(t, `settings\.local\.json sets (apiKeyHelper|env\.ANTHROPIC_AUTH_TOKEN|env\.ANTHROPIC_BASE_URL)`, args...)
				if strings.Contains(msg, "secret") || strings.Contains(msg, "proxy.invalid") || readOrAbsent(t, local) != file {
					t.Fatalf("%v: %q printed a value or changed the file", args, msg)
				}
			}
		}
	})

	t.Run("a managed API-key endpoint in the shared settings refuses the start", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		shared := paths.GetClaudeSettingsPath()
		if err := ccsettings.Apply(shared, filepath.Join(r.sw.BackupDir(), ccsettings.SidecarName), ccsettings.Profile{BaseURL: "https://gateway.invalid", Token: "sk-endpoint-secret"}, nil); err != nil {
			t.Fatal(err)
		}
		before := readOrAbsent(t, shared)
		for _, args := range [][]string{nil, {"--mythos"}} {
			msg := r.refused(t, `switch the default login to an OAuth account with tycswap switch, or run claude directly`, args...)
			if strings.Contains(msg, "endpoint-secret") || strings.Contains(msg, "gateway.invalid") || readOrAbsent(t, shared) != before {
				t.Fatalf("%v: %q", args, msg)
			}
		}
	})

	t.Run("a plain API key on the default login lets the start through", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		setRecord(t, r.sw, "1", "kind", "api_key")
		if code, msg := r.run(t); code != 23 || msg != "" {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
	})

	t.Run("a provider variable of the process refuses a Mythos start only", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		t.Setenv("CLAUDE_CODE_USE_VERTEX", "1")
		r.refused(t, `^tycswap start: Cannot start an independent Mythos session because CLAUDE_CODE_USE_VERTEX is set\.\n$`, "--mythos")
		if code, msg := r.run(t, "--", "claude", "--model", "opus"); code != 23 {
			t.Fatalf("Opus start: %d %q", code, msg)
		}
	})

	t.Run("an unreadable Claude settings file refuses a Mythos start", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		for _, file := range []string{`{`, `{"env":"ANTHROPIC_BASE_URL"}`} {
			writeFile(t, filepath.Join(".claude", "settings.json"), file)
			for _, args := range [][]string{{"--mythos"}, {"--", "claude", "--model", "mythos"}} {
				r.refused(t, `^tycswap start: Cannot start an independent Mythos session because the (Claude settings|environment) (at|in) \S*/\.claude/settings\.json could not be verified\.\n$`, args...)
			}
		}
	})

	t.Run("an unreadable Claude settings file sets nothing for a start of another model", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		for _, file := range []string{`{`, `{"env":"ANTHROPIC_BASE_URL"}`} {
			writeFile(t, filepath.Join(".claude", "settings.json"), file)
			for _, args := range [][]string{nil, {"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "fable"}, {"--", "claude", "--model", "sonnet"}} {
				before := r.rec.execs
				if code, msg := r.run(t, args...); code != 23 || msg != "" {
					t.Fatalf("%s %v: %d %q", file, args, code, msg)
				}
				r.cameUpOn(t, before+1, "2")
			}
		}
		writeFile(t, filepath.Join(".claude", "settings.local.json"), `{"apiKeyHelper":"/bin/helper"}`)
		r.refused(t, `settings\.local\.json sets apiKeyHelper`, "--", "claude", "--model", "opus")
		// A file that parses keeps its refusal beside an env that is no object.
		writeFile(t, filepath.Join(".claude", "settings.json"), `{"env":"ANTHROPIC_BASE_URL","apiKeyHelper":"/bin/helper"}`)
		r.refused(t, `/\.claude/settings\.json sets apiKeyHelper`, "--", "claude", "--model", "opus")
	})

	t.Run("an unreadable settings file refuses a Mythos start", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		writeFile(t, settings.SettingsPath(r.sw.BackupDir()), `[]`)
		for _, args := range [][]string{{"--mythos"}, {"--", "claude", "--model", "mythos"}} {
			r.refused(t, `^tycswap start: settings\.json is not a JSON object\n$`, args...)
		}
	})

	t.Run("an unreadable settings file starts another model by the tiers and roster order", func(t *testing.T) {
		limit, room := [3]float64{100, 100, 100}, [3]float64{5, 5, 5}
		r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"1": room, "2": limit, "3": room}})
		r.sign(t, "1", "2", "3")
		r.list(t, "1", listFable)
		r.list(t, "2", listBoth)
		r.list(t, "3", listBoth)
		writeFile(t, settings.SettingsPath(r.sw.BackupDir()), `[]`)
		for i, args := range [][]string{nil, {"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "fable"}} {
			code, msg := r.run(t, args...)
			if code != 23 || msg != "tycswap start: Could not read the settings (settings.json is not a JSON object); starting on Account-2's own login without checking its room.\n" {
				t.Fatalf("%v: %d %q", args, code, msg)
			}
			r.cameUpOn(t, i+1, "2")
		}
	})

	t.Run("an unreadable settings file leaves a Mythos session on its own login at the hook", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"2": {5, 5, 5}, "3": {5, 5, 5}}})
		r.sign(t, "2", "3")
		r.list(t, "2", listBoth)
		r.list(t, "3", listBoth)
		writeFile(t, filepath.Join(r.sw.BackupDir(), "tycswap.log"), "")
		if code, msg := r.run(t, "--mythos"); code != 23 {
			t.Fatalf("start: %d %q", code, msg)
		}
		link := r.cameUpOn(t, 1, "2")
		writeFile(t, settings.SettingsPath(r.sw.BackupDir()), `[]`)
		line := runHook(t, link, "startup", hookSession, fixtureMythosModel, map[string]string{startFamilyEnv: "mythos"})
		requireLinkTarget(t, link, ownOf(r.sw, "2"))
		if !strings.Contains(line, "settings.json") {
			t.Fatalf("the hook's line does not name the read error: %q", line)
		}
	})

	t.Run("an account store that cannot be read", func(t *testing.T) {
		writable := func(t *testing.T, root string) {
			t.Helper()
			if err := os.Chmod(root, 0o777); err != nil {
				t.Fatal(err)
			}
			prev := paths.PrivateRootChmod
			paths.PrivateRootChmod = func(string, os.FileMode) error { return nil }
			t.Cleanup(func() { paths.PrivateRootChmod = prev })
		}
		for _, tc := range []struct {
			name, want string
			code       int
			args       [][]string
			setup      func(t *testing.T, r *ruleStart)
		}{
			{"no roster file", "launching on the current login", 23, [][]string{{"--", "claude", "--model", "opus"}}, func(t *testing.T, r *ruleStart) {
				if err := os.Remove(r.sw.SequenceFile); err != nil {
					t.Fatal(err)
				}
				writable(t, r.sw.BackupDir())
			}},
			{"a roster file and no model to check", "launching on the current login", 23, [][]string{{"--", "claude", "--model", "sonnet"}}, func(t *testing.T, r *ruleStart) { writable(t, r.sw.BackupDir()) }},
			{"a roster file and a model to check", "could not verify this launch's allocation in the account store", 1, [][]string{{"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "fable"}, {"--mythos"}}, func(t *testing.T, r *ruleStart) { writable(t, r.sw.BackupDir()) }},
			{"the store cannot be opened", "could not verify the account for launch", 1, [][]string{nil, {"--mythos"}, {"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "fable"}, {"--", "claude", "--model", "sonnet"}}, func(t *testing.T, r *ruleStart) {
				prev := newSwitcher
				newSwitcher = func(store.Options) (*core.Switcher, error) { return nil, errors.New("unavailable") }
				t.Cleanup(func() { newSwitcher = prev })
			}},
			{"a roster file that cannot be parsed", "sequence.json", -1, [][]string{nil, {"--mythos"}, {"--", "claude", "--model", "opus"}, {"--", "claude", "--model", "fable"}, {"--", "claude", "--model", "sonnet"}}, func(t *testing.T, r *ruleStart) { writeFile(t, r.sw.SequenceFile, `{"sequence":`) }},
		} {
			for _, args := range tc.args {
				t.Run(tc.name+" "+strings.Join(args, " "), func(t *testing.T) {
					r := ruleFixture(t, fableTickFixture{})
					r.sign(t, "2")
					tc.setup(t, r)
					code, msg := r.run(t, args...)
					if tc.code < 0 && (code == 0 || code == 23) || tc.code >= 0 && code != tc.code || !strings.Contains(msg, tc.want) {
						t.Fatalf("exit %d %q, want %d with %q", code, msg, tc.code, tc.want)
					}
					if launched := r.rec.execs == 1; launched != (tc.code == 23) || launched && envValue(r.rec.env, secureStorageEnv) != "" {
						t.Fatalf("launched=%t on %q", launched, envValue(r.rec.env, secureStorageEnv))
					}
				})
			}
		}
	})

	t.Run("a placed start that gets no session link is refused", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "2")
		r.refused(t, `tycswap start starts Claude Code`, "--", "command", "--model", "opus")
		writeFile(t, filepath.Join(r.sw.BackupDir(), "links"), "no directory")
		r.refused(t, `Could not make the session link`)
	})

	t.Run("a legacy roster stays as it is", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "1", "2")
		// A write converts the legacy mark, so the roster is edited as a file.
		var roster map[string]any
		if err := json.Unmarshal([]byte(rosterFile(t, r.sw)), &roster); err != nil {
			t.Fatal(err)
		}
		roster["accounts"].(map[string]any)["2"].(map[string]any)["startLogin"] = true
		raw, _ := json.Marshal(roster)
		writeFile(t, r.sw.SequenceFile, string(raw))
		before := rosterFile(t, r.sw)
		if code, msg := r.run(t); code != 23 {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
		if rosterFile(t, r.sw) != before {
			t.Fatal("the start rewrote the legacy roster")
		}
	})
}

func TestStartOrder(t *testing.T) {
	limit, room := [3]float64{100, 100, 100}, [3]float64{5, 5, 5}
	for _, tc := range []struct {
		name         string
		lists        [2][]string
		usage        map[string][3]float64
		force        bool
		want, notice string
	}{
		{"both models before room", [2][]string{listFable, listBoth}, map[string][3]float64{"1": room, "2": limit}, false, "2", "at its limit"},
		{"no start account offers Mythos", [2][]string{nil, listFable}, map[string][3]float64{"1": room, "2": room}, false, "2", ""},
		{"a force is no offer", [2][]string{listFable, listBoth}, map[string][3]float64{"1": room, "2": room}, true, "2", ""},
		{"the same offer, one with room", [2][]string{listFable, listFable}, map[string][3]float64{"1": limit, "2": room}, false, "2", ""},
		{"the same offer, none with room", [2][]string{listFable, listFable}, map[string][3]float64{"1": limit, "2": limit}, false, "1", "at its limit"},
		{"no cached usage", [2][]string{listFable, listFable}, map[string][3]float64{"1": limit}, false, "2", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := ruleFixture(t, fableTickFixture{usage: tc.usage})
			r.sign(t, "1", "2")
			for i, list := range tc.lists {
				if list != nil {
					r.list(t, []string{"1", "2"}[i], list)
				}
			}
			if tc.force {
				if err := r.sw.SetForced("1", "mythos", true); err != nil {
					t.Fatal(err)
				}
			}
			code, msg := r.run(t, "--", "claude", "--model", "sonnet")
			if code != 23 || tc.notice == "" && msg != "" || tc.notice != "" && (!strings.Contains(msg, tc.notice) || strings.Count(msg, "\n") != 1) {
				t.Fatalf("start: %d %q", code, msg)
			}
			r.cameUpOn(t, 1, tc.want)
		})
	}
}

func TestStartRefused(t *testing.T) {
	t.Run("an empty roster", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		writeFile(t, r.sw.SequenceFile, `{"sequence":[],"accounts":{}}`)
		r.refused(t, `tycswap add --login`)
		r.refused(t, `(?i)no such account`, "--account", "2")
	})

	t.Run("the repair order", func(t *testing.T) {
		for _, tc := range []struct {
			name, want string
			setup      func(t *testing.T, r *ruleStart)
		}{
			{"a sign-in", `tycswap login 1 --lineage mythos`, func(*testing.T, *ruleStart) {}},
			{"no sign-in for an account that offers neither model", `tycswap login 2 --lineage mythos`, func(t *testing.T, r *ruleStart) {
				r.sign(t, "1")
				r.list(t, "1", listOpus)
			}},
			{"every start account disabled", `tycswap enable 1`, func(t *testing.T, r *ruleStart) {
				for _, num := range []string{"1", "2", "3", "4"} {
					setRecord(t, r.sw, num, "disabled", true)
				}
			}},
			{"every OAuth account marked", `tycswap start --allow 1`, func(t *testing.T, r *ruleStart) {
				for _, num := range []string{"1", "2", "3", "4"} {
					setRecord(t, r.sw, num, store.NoStartKey, true)
				}
			}},
			{"no OAuth account", `tycswap add --login`, func(t *testing.T, r *ruleStart) {
				for _, num := range []string{"1", "2", "3", "4"} {
					setRecord(t, r.sw, num, "kind", "api_key")
				}
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r := ruleFixture(t, fableTickFixture{})
				tc.setup(t, r)
				if msg := r.refused(t, tc.want); tc.name == "no sign-in for an account that offers neither model" && regexp.MustCompile(`tycswap [a-z -]+ 1\b`).MatchString(msg) {
					t.Fatalf("the line names a command for Account-1: %q", msg)
				}
			})
		}
	})

	t.Run("the named commands repair it", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{accounts: []string{"1"}, usage: map[string][3]float64{"1": {5, 5, 5}}})
		setRecord(t, r.sw, "1", store.NoStartKey, true, "disabled", true)
		r.refused(t, `tycswap start --allow 1`)
		if code, _, msg := runHuman(t, "start", "--allow", "1"); code != 0 {
			t.Fatal(msg)
		}
		r.refused(t, `tycswap enable 1`)
		if code, _, msg := runHuman(t, "enable", "1"); code != 0 {
			t.Fatal(msg)
		}
		r.refused(t, `tycswap login 1 --lineage mythos`)
		bin := filepath.Join(t.TempDir(), "bin")
		installFakeClaude(t, bin, "claude-login")
		testutil.Setenv(t, "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		for key, value := range map[string]string{"FAKE_CLAUDE_LOG": filepath.Join(t.TempDir(), "claude"), "FAKE_CLAUDE_MODE": "ok", "FAKE_CLAUDE_EMAIL": fableEmail("1"),
			"FAKE_CLAUDE_ORG": "", "FAKE_CLAUDE_ORGNAME": "", "FAKE_CLAUDE_PLAN": "", "FAKE_CLAUDE_TOKEN": "access-own-1", "FAKE_CLAUDE_REFRESH": "refresh-own-1"} {
			testutil.Setenv(t, key, value)
		}
		var out, errb bytes.Buffer
		if code := run("tycswap", []string{"login", "1", "--lineage", "mythos"}, ioStreams{in: strings.NewReader("\n"), out: &out, err: &errb}, true, true); code != 0 {
			t.Fatalf("login 1 --lineage mythos: exit %d %q %q", code, errb.String(), out.String())
		}
		if code, msg := r.run(t); code != 23 {
			t.Fatalf("fourth start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "1")
	})

	t.Run("--account", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{})
		r.sign(t, "1", "2", "3")
		setRecord(t, r.sw, "2", store.NoStartKey, true)
		if msg := r.refused(t, `Account-2 carries the no-start mark`, "--account", "2"); strings.Contains(msg, "switch") || strings.Contains(msg, "tycswap use") {
			t.Fatalf("a marked --account suggests a shared login: %q", msg)
		}
		setRecord(t, r.sw, "3", "disabled", true)
		r.refused(t, `tycswap enable 3`, "--account", "3")
		r.refused(t, `tycswap login 4 --lineage mythos`, "--account", "4")
		r.list(t, "1", listOpus)
		r.refused(t, `model list of Account-1 offers neither Fable nor Mythos`, "--account", "1")
		r.refused(t, `(?i)no such account`, "--account", "9")
		setRecord(t, r.sw, "4", "kind", "api_key")
		r.refused(t, `an API-key account starts no session`, "--account", "4")
	})

	t.Run("Mythos", func(t *testing.T) {
		mythos := func(t *testing.T) *ruleStart {
			r := ruleFixture(t, fableTickFixture{})
			r.sign(t, "1", "2", "3", "4")
			for _, num := range []string{"1", "2", "3", "4"} {
				r.list(t, num, listFable)
			}
			return r
		}
		r := mythos(t)
		r.list(t, "2", listBoth)
		if code, msg := r.run(t, "--mythos"); code != 23 {
			t.Fatalf("Mythos start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")

		r = mythos(t)
		r.list(t, "3", listBoth)
		if err := os.Remove(filepath.Join(ownOf(r.sw, "3"), ".credentials.json")); err != nil {
			t.Fatal(err)
		}
		r.refused(t, `tycswap login 3 --lineage mythos`, "--mythos")

		r = mythos(t)
		r.list(t, "2", listBoth)
		setRecord(t, r.sw, "2", store.NoStartKey, true)
		setRecord(t, r.sw, "1", "disabled", true)
		r.refused(t, `tycswap start --allow 2`, "--mythos")

		r = mythos(t)
		r.refused(t, `(?i)no account's model list offers Mythos.*tycswap add --login`, "--mythos")
		r.refused(t, `model list of Account-2 does not offer Mythos`, "--mythos", "--account", "2")
		if err := r.sw.SetForced("2", "mythos", true); err != nil {
			t.Fatal(err)
		}
		r.refused(t, `Account-2 runs Mythos by a force alone.*model list offers Mythos.*tycswap add --login`, "--mythos")
		r.refused(t, `Account-2 runs Mythos by a force alone.*model list offers Mythos`, "--mythos", "--account", "2")
	})

	t.Run("Fable", func(t *testing.T) {
		fable := func(t *testing.T) *ruleStart {
			r := ruleFixture(t, fableTickFixture{})
			r.sign(t, "1", "2", "3", "4")
			for _, num := range []string{"1", "2", "3", "4"} {
				r.list(t, num, listMyth)
				setRecord(t, r.sw, num, store.FableMarkKey, false)
			}
			return r
		}
		args := []string{"--", "claude", "--model", "fable"}
		r := fable(t)
		r.list(t, "2", listFable)
		if code, msg := r.run(t, args...); code != 23 {
			t.Fatalf("Fable start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")

		r = ruleFixture(t, fableTickFixture{})
		r.sign(t, "3")
		if code, msg := r.run(t, args...); code != 23 {
			t.Fatalf("Fable start on a plan: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "3")

		r = fable(t)
		r.list(t, "3", listFable)
		if err := os.Remove(filepath.Join(ownOf(r.sw, "3"), ".credentials.json")); err != nil {
			t.Fatal(err)
		}
		r.refused(t, `tycswap login 3 --lineage mythos`, args...)

		r = fable(t)
		r.list(t, "2", listFable)
		setRecord(t, r.sw, "2", store.NoStartKey, true)
		setRecord(t, r.sw, "1", "disabled", true)
		r.refused(t, `tycswap start --allow 2`, args...)

		r = fable(t)
		r.refused(t, `(?i)no start account runs Fable without a force.*tycswap add --login`, args...)
		r.refused(t, `model list of Account-2 does not offer Fable`, append([]string{"--account", "2"}, args...)...)
		if err := r.sw.SetForced("2", "fable", true); err != nil {
			t.Fatal(err)
		}
		r.refused(t, `Account-2 runs Fable by a force alone.*force does not stand in for a Fable start.*tycswap add --login`, args...)
		r.refused(t, `Account-2 runs Fable by a force alone.*force does not stand in for a Fable start`, append([]string{"--account", "2"}, args...)...)

		r = ruleFixture(t, fableTickFixture{})
		r.sign(t, "1", "2")
		setRecord(t, r.sw, "2", "plan", "pro", store.FableMarkKey, false)
		r.refused(t, `Account-2's plan does not run Fable`, append([]string{"--account", "2"}, args...)...)
		for plan, says := range map[string]string{"": " and no recorded plan", "Team": ", and its plan Team does not say whether it runs Fable"} {
			setRecord(t, r.sw, "2", "plan", plan)
			r.refused(t, `Account-2 has no known model list`+says+`; tycswap cvp --check 2 reads its list. A Fable session starts only on an account that runs Fable without a force`, append([]string{"--account", "2"}, args...)...)
		}

		// Without --account the line names the first account that can take the
		// start and whose answer is unknown; a force alone is named first.
		r = ruleFixture(t, fableTickFixture{})
		r.sign(t, "2", "3")
		for _, num := range []string{"1", "2", "3", "4"} {
			setRecord(t, r.sw, num, "plan", "", store.FableMarkKey, false)
		}
		r.refused(t, `Account-2 has no known model list and no recorded plan; tycswap cvp --check 2 reads its list. A Fable session starts only on an account that runs Fable without a force`, args...)
		r.list(t, "2", listMyth)
		r.refused(t, `Account-3 has no known model list and no recorded plan; tycswap cvp --check 3 reads its list`, args...)
		if err := r.sw.SetForced("2", "fable", true); err != nil {
			t.Fatal(err)
		}
		r.refused(t, `Account-2 runs Fable by a force alone.*tycswap add --login`, args...)
	})
}

func TestStartMythosAtItsLimit(t *testing.T) {
	spent := map[string][3]float64{"1": {5, 5, 5}, "2": {100, 100, 100}, "3": {100, 100, 100}}
	t.Run("one no-quota line naming the return", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{usage: spent})
		r.sign(t, "2", "3")
		r.list(t, "2", listBoth)
		r.list(t, "3", listBoth)
		for _, args := range [][]string{{"--mythos"}, {"--mythos", "--account", "3"}} {
			code, msg := r.run(t, args...)
			if code != 23 || strings.Count(msg, "\n") != 1 || !strings.Contains(msg, "quota") || !strings.Contains(msg, "returns") || strings.Contains(msg, "at its limit") {
				t.Fatalf("%v: %d %q", args, code, msg)
			}
		}
	})
	t.Run("no reset time is known", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{usage: spent})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		path := filepath.Join(r.sw.BackupDir(), "cache", "usage.json")
		writeFile(t, path, regexp.MustCompile(`"resets_at":"[^"]*"`).ReplaceAllString(readOrAbsent(t, path), `"resets_at":""`))
		code, msg := r.run(t, "--mythos")
		if code != 23 || strings.Count(msg, "\n") != 1 || !strings.Contains(msg, "quota") || strings.Contains(msg, "returns") {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
	})
}

func TestStartAsksForThePlacementsDestination(t *testing.T) {
	realAsk := askPlacement
	opus := []string{"--", "claude", "--model", "opus"}
	// The default login's Account-1 is allocated to Fable alone and auto-switch
	// is off, so an Opus session there needs an answer.
	asking := func(t *testing.T) *ruleStart {
		r := ruleFixture(t, fableTickFixture{off: true})
		r.sign(t, "2")
		setRecord(t, r.sw, "1", store.ModelsKey, []string{"fable"})
		return r
	}
	t.Run("Use", func(t *testing.T) {
		r := asking(t)
		r.answer(true, nil, nil)
		if code, msg := r.run(t, opus...); code != 23 {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "2")
		if len(r.asks) != 1 || !strings.Contains(r.asks[0], "allocated to fable") || !strings.HasSuffix(envValue(r.rec.env, startAnswerEnv), "/approved") {
			t.Fatalf("questions %q, answer %q", r.asks, envValue(r.rec.env, startAnswerEnv))
		}
	})
	t.Run("Wait", func(t *testing.T) {
		r := asking(t)
		r.answer(false, nil, nil)
		r.refused(t, `start deferred`, opus...)
	})
	t.Run("nobody can be asked", func(t *testing.T) {
		// The start's own path: no terminal (the streams are no files) and no
		// placement broker.
		r := asking(t)
		askPlacement = realAsk
		r.refused(t, `operator decision needed: .* Run in a terminal or configure TYCSWAP_PLACEMENT_BROKER`, opus...)
		if links, _ := os.ReadDir(filepath.Join(r.sw.BackupDir(), "links")); len(links) != 0 {
			t.Fatal("a link is left behind")
		}
	})
	t.Run("the destination changed", func(t *testing.T) {
		r := asking(t)
		r.answer(true, nil, func() { setRecord(t, r.sw, "1", store.ModelsKey, []string{"sonnet"}) })
		r.refused(t, `retry the start`, opus...)
	})
	t.Run("the chosen start account changed", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			change func(r *ruleStart)
		}{
			{"marked", func(r *ruleStart) { setRecord(t, r.sw, "2", store.NoStartKey, true) }},
			{"disabled", func(r *ruleStart) { setRecord(t, r.sw, "2", "disabled", true) }},
			{"signed out", func(r *ruleStart) {
				if err := os.Remove(filepath.Join(ownOf(r.sw, "2"), ".credentials.json")); err != nil {
					t.Fatal(err)
				}
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r := asking(t)
				r.answer(true, nil, func() { tc.change(r) })
				r.refused(t, `retry the start`, opus...)
			})
		}
		t.Run("lost its required model", func(t *testing.T) {
			r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"2": {100, 100, 100}}})
			r.sign(t, "2")
			r.list(t, "2", listBoth)
			setRecord(t, r.sw, "2", store.ModelsKey, []string{"opus"})
			r.answer(true, nil, func() { r.list(t, "2", listFable) })
			r.refused(t, `retry the start`, "--mythos")
		})
		t.Run("another account now comes first and the chosen one still can", func(t *testing.T) {
			r := asking(t)
			r.answer(true, nil, func() {
				r.sign(t, "3")
				r.list(t, "3", listBoth)
			})
			if code, msg := r.run(t, opus...); code != 23 {
				t.Fatalf("start: %d %q", code, msg)
			}
			r.cameUpOn(t, 1, "2")
		})
	})
	t.Run("a Mythos session that stays on its own login", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"2": {100, 100, 100}}})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		setRecord(t, r.sw, "2", store.ModelsKey, []string{"opus"})
		r.answer(true, nil, nil)
		if code, msg := r.run(t, "--mythos"); code != 23 {
			t.Fatalf("start: %d %q", code, msg)
		}
		if len(r.asks) != 1 || !strings.Contains(r.asks[0], "no remaining Mythos quota") {
			t.Fatalf("questions %q", r.asks)
		}
	})
	// Neither session has a Fable store: both belong on the default login.
	for model, other := range map[string]string{"opus": "fable", "fable": "opus"} {
		for why, lose := range map[string]func(t *testing.T, r *ruleStart){
			"holds an API key": func(t *testing.T, r *ruleStart) { setRecord(t, r.sw, "1", "kind", "api_key") },
			"is disabled":      func(t *testing.T, r *ruleStart) { setRecord(t, r.sw, "1", "disabled", true) },
			"is unverified": func(t *testing.T, r *ruleStart) {
				writeFile(t, filepath.Join(r.sw.DefaultProfileDir(), ".credentials.json"), dryCreds("unknown", "unknown-refresh"))
			},
		} {
			t.Run(model+" session stays on its own login: the default login "+why, func(t *testing.T) {
				r := ruleFixture(t, fableTickFixture{})
				r.sign(t, "2")
				lose(t, r)
				setRecord(t, r.sw, "2", store.ModelsKey, []string{other})
				r.answer(true, nil, func() {
					if r.rec.execs != 0 {
						t.Error("the question came after the launch")
					}
				})
				if code, msg := r.run(t, "--", "claude", "--model", model); code != 23 {
					t.Fatalf("start: %d %q", code, msg)
				}
				if len(r.asks) != 1 || !strings.Contains(r.asks[0], fableEmail("2")) || !strings.Contains(r.asks[0], "allocated to "+other) {
					t.Fatalf("questions %q", r.asks)
				}
				r.cameUpOn(t, 1, "2")
			})
		}
	}
}

func TestIdleOpusAsksNothing(t *testing.T) {
	var refreshed atomic.Int32
	r := ruleFixture(t, fableTickFixture{refresh: func(string) oauth.RefreshOutcome {
		refreshed.Add(1)
		return oauth.RefreshOutcome{Error: oauth.ErrTransient}
	}})
	r.sign(t, "2")
	setRecord(t, r.sw, "1", store.ModelsKey, []string{"fable"})
	nearExpiryBackups(t, r.sw, "3", "4")
	def := defaultLive(t, r.sw)
	if code, msg := r.run(t, "--", "claude", "--model", "opus"); code != 23 {
		t.Fatalf("start: %d %q", code, msg)
	}
	r.cameUpOn(t, 1, "2")
	if defaultLive(t, r.sw) != def || envValue(r.rec.env, startAnswerEnv) != "" {
		t.Fatal("the start switched the default login or handed on an answer")
	}
	if refreshed.Load() == 0 {
		t.Fatal("the near-expiry candidates were not freshened")
	}
}

func TestOpusAsksWhereTheDefaultLoginCannotMove(t *testing.T) {
	for _, tc := range []struct {
		why   string
		fx    fableTickFixture
		setup func(t *testing.T, r *ruleStart)
	}{
		{"another session uses it", fableTickFixture{}, func(t *testing.T, r *ruleStart) { otherSessionOnDefault(t, r.sw) }},
		{"auto-switch is off", fableTickFixture{off: true}, nil},
		// Account-2 has room and leaves Opus out of its allocation.
		{"no account that holds Opus has room", fableTickFixture{usage: map[string][3]float64{"1": {5, 5, 5}, "2": {5, 5, 5}, "3": {100, 100, 100}, "4": {100, 100, 100}}},
			func(t *testing.T, r *ruleStart) { setRecord(t, r.sw, "2", store.ModelsKey, []string{"fable"}) }},
	} {
		t.Run(tc.why, func(t *testing.T) {
			r := ruleFixture(t, tc.fx)
			r.sign(t, "2")
			setRecord(t, r.sw, "1", store.ModelsKey, []string{"fable"})
			if tc.setup != nil {
				tc.setup(t, r)
			}
			def := defaultLive(t, r.sw)
			r.answer(true, nil, func() {
				if r.rec.execs != 0 {
					t.Error("the question came after the launch")
				}
			})
			if code, msg := r.run(t, "--", "claude", "--model", "opus"); code != 23 {
				t.Fatalf("start: %d %q", code, msg)
			}
			if len(r.asks) != 1 || !strings.Contains(r.asks[0], fableEmail("1")) {
				t.Fatalf("questions %q, want one for the default login's account", r.asks)
			}
			r.cameUpOn(t, 1, "2")
			if defaultLive(t, r.sw) != def || liveSlot(r.sw) != "1" {
				t.Fatal("the start moved the default login")
			}
		})
	}
}

// parkedFixture: the default login on Account-4, Fable logins of accounts 1
// to 3, the store parked by Account-1's allocation; Account-4 can take a
// start, Account-2 can refill the store.
func parkedFixture(t *testing.T) *ruleStart {
	t.Helper()
	r := ruleFixture(t, fableTickFixture{def: "4", live: "1", logins: []string{"1", "2", "3"}, off: true,
		usage: map[string][3]float64{"1": {10, 10, 10}, "2": {10, 10, 10}, "3": {10, 10, 100}, "4": {5, 5, 5}}})
	r.sign(t, "4")
	if code, _, msg := runHuman(t, "models", "1", "opus"); code != 0 {
		t.Fatal(msg)
	}
	if parked, err := store.FableAllocationParked(r.sw.BackupDir()); err != nil || !parked {
		t.Fatalf("parked = %t, %v", parked, err)
	}
	return r
}

// fableFiles is the content of every file of the Fable scope but its locks.
func fableFiles(t *testing.T, sw *core.Switcher) map[string]string {
	t.Helper()
	files := map[string]string{}
	root := paths.FableScopeDir(sw.BackupDir())
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasSuffix(path, ".lock") {
			files[path] = readOrAbsent(t, path)
		}
		return nil
	})
	return files
}

func sameFableFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestParkedFableStart(t *testing.T) {
	fable := []string{"--", "claude", "--model", "fable"}
	t.Run("a parked store is refilled and the start comes up on its own login", func(t *testing.T) {
		r := parkedFixture(t)
		setRecord(t, r.sw, "2", store.NoStartKey, true)
		if code, msg := r.run(t, fable...); code != 23 {
			t.Fatalf("start: %d %q", code, msg)
		}
		r.cameUpOn(t, 1, "4")
		digest := envValue(r.rec.env, recoveredFableEnv)
		readers, err := store.ReadFableReaders(r.sw.BackupDir())
		if !validMythosDigest(digest) || err != nil || readers.Identity != digest || len(readers.PIDs) != 1 || readers.PIDs[0] != os.Getpid() || !strings.Contains(storeLive(t, r.sw), "at-f2") {
			t.Fatalf("refill: digest %q, readers %+v %v", digest, readers, err)
		}
		if parked, _ := store.FableAllocationParked(r.sw.BackupDir()); parked {
			t.Fatal("the refilled store stays parked")
		}
	})
	t.Run("a failed launch leaves no reader", func(t *testing.T) {
		r := parkedFixture(t)
		startExec = func(string, []string, []string) (int, error) { return 127, os.ErrNotExist }
		if code, _ := r.run(t, fable...); code != 127 {
			t.Fatalf("exit %d", code)
		}
		if readers, err := store.ReadFableReaders(r.sw.BackupDir()); err != nil || len(readers.PIDs) != 0 {
			t.Fatalf("readers after a failed launch: %+v %v", readers, err)
		}
	})
	for _, tc := range []struct {
		name, want string
		args       []string
		setup      func(t *testing.T, r *ruleStart)
	}{
		{"no account can refill it", `no eligible independently signed-in Fable startup account has quota`, fable, func(t *testing.T, r *ruleStart) {
			setHookUsage(t, r.sw, map[string][3]float64{"2": {10, 10, 100}})
		}},
		{"a resume without a verified original login", `this resume has no verified original login`, append(fable, "--continue"), nil},
		{"the store cannot be verified", `^tycswap start: unexpected end of JSON input\n?$`, fable, func(t *testing.T, r *ruleStart) {
			writeFile(t, filepath.Join(paths.FableScopeDir(r.sw.BackupDir()), "recovered-readers.json"), `{`)
		}},
		// Account-3 has room and could refill the store for a new session.
		{"the recorded login's account cannot serve", `no eligible independently signed-in Fable startup account has quota for this session`, append(slices.Clone(fable), "--resume", hookSession), func(t *testing.T, r *ruleStart) {
			setHookUsage(t, r.sw, map[string][3]float64{"2": {10, 10, 100}, "3": {10, 10, 10}})
			writeRecords(t, r.sw.BackupDir(), map[string]string{hookSession: `{"family":"fable","seenAt":1,"binding":"fable/` + store.AccountIdentityDigest(fableEmail("2"), "") + `"}`})
		}},
		{"a recovered session resumed with another model", `the recovered Fable session must resume on its original Fable login`, []string{"--", "claude", "--model", "opus", "--resume", hookSession}, func(t *testing.T, r *ruleStart) {
			writeRecords(t, r.sw.BackupDir(), map[string]string{hookSession: `{"family":"fable","seenAt":1,"binding":"fable/` + store.AccountIdentityDigest(fableEmail("1"), "") + `"}`})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := parkedFixture(t)
			if tc.setup != nil {
				tc.setup(t, r)
			}
			before := fableFiles(t, r.sw)
			r.refused(t, tc.want, tc.args...)
			if !sameFableFiles(before, fableFiles(t, r.sw)) {
				t.Fatal("a refused start changed the Fable store's files")
			}
		})
	}
	t.Run("the store's login is in use", func(t *testing.T) {
		r := ruleFixture(t, fableTickFixture{def: "4", live: "1", logins: []string{"1", "2"}, off: true,
			usage: map[string][3]float64{"1": {10, 10, 10}, "2": {10, 10, 10}, "4": {5, 5, 5}}})
		r.sign(t, "4")
		writeFableReaders(t, r.sw.BackupDir(), store.AccountIdentityDigest(fableEmail("1"), ""), liveReader(t))
		setRecord(t, r.sw, "1", store.ModelsKey, []string{"opus"})
		before := fableFiles(t, r.sw)
		r.refused(t, `the Fable login is still in use`, fable...)
		if after := fableFiles(t, r.sw); !sameFableFiles(before, after) {
			for k, v := range after {
				if b, ok := before[k]; !ok || b != v {
					t.Errorf("%s: %q -> %q", k, b, v)
				}
			}
			for k := range before {
				if _, ok := after[k]; !ok {
					t.Errorf("%s removed", k)
				}
			}
			t.Fatal("a refused start changed the Fable store's files")
		}
	})
}

func TestStartByResume(t *testing.T) {
	r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"2": {5, 5, 5}, "3": {100, 100, 100}}})
	r.sign(t, "2", "3")
	r.list(t, "2", listBoth)
	r.list(t, "3", listBoth)
	recorded := store.AccountIdentityDigest(fableEmail("3"), "")
	writeRecords(t, r.sw.BackupDir(), map[string]string{hookSession: `{"family":"mythos","seenAt":1,"binding":"mythos/` + recorded + `"}`})
	t.Run("a resume whose recorded login is at its limit says so", func(t *testing.T) {
		code, msg := r.run(t, "--", "claude", "--resume", hookSession, "--model", "mythos")
		if code != 23 || !strings.Contains(msg, "Account-3's Mythos login") || !strings.Contains(msg, "at its limit") {
			t.Fatalf("resume: %d %q", code, msg)
		}
		r.cameUpOn(t, r.rec.execs, "2")
	})
	for _, tc := range []struct {
		why, want string
		lose      func(t *testing.T, r *ruleStart)
	}{
		{"signed out", "Account-3's Mythos login, where this session last ran, is unavailable; ", func(t *testing.T, r *ruleStart) {
			if err := os.Remove(filepath.Join(ownOf(r.sw, "3"), ".credentials.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"disabled", "Account-3's Mythos login, where this session last ran, is unavailable; ", func(t *testing.T, r *ruleStart) { setRecord(t, r.sw, "3", "disabled", true) }},
		{"removed", "The Mythos login this session last ran on is unavailable; ", func(t *testing.T, r *ruleStart) { removeAccount(t, r.sw, "3") }},
	} {
		t.Run("a resume whose recorded login is "+tc.why+" says so", func(t *testing.T) {
			r := ruleFixture(t, fableTickFixture{})
			r.sign(t, "2", "3")
			r.list(t, "2", listBoth)
			r.list(t, "3", listBoth)
			writeRecords(t, r.sw.BackupDir(), map[string]string{hookSession: `{"family":"mythos","seenAt":1,"binding":"mythos/` + recorded + `"}`})
			tc.lose(t, r)
			if code, msg := r.run(t, "--", "claude", "--resume", hookSession, "--model", "mythos"); code != 23 || msg != "tycswap start: "+tc.want+"the session is placed as a new Mythos session.\n" {
				t.Fatalf("resume: %d %q", code, msg)
			}
			r.cameUpOn(t, 1, "2")
		})
	}
	for _, room := range []bool{true, false} {
		t.Run(fmt.Sprintf("a resume whose recorded login has ended, with room %v", room), func(t *testing.T) {
			usage := map[string][3]float64{"2": {5, 5, 100}, "3": {5, 5, 5}}
			if !room {
				usage["3"] = [3]float64{5, 5, 100}
			}
			r := ruleFixture(t, fableTickFixture{usage: usage})
			r.sign(t, "2", "3")
			r.list(t, "2", listBoth)
			r.list(t, "3", listBoth)
			endStored(t, r.sw, "3", reporting.LineageMythos, r.sw.Clk.Now())
			writeRecords(t, r.sw.BackupDir(), map[string]string{hookSession: `{"family":"mythos","seenAt":1,"binding":"mythos/` + recorded + `"}`})
			code, msg := r.run(t, "--account", "2", "--", "claude", "--resume", hookSession, "--model", "mythos")
			if code != 23 || room && msg != "" || !room && (!strings.Contains(msg, "at its limit") || !strings.Contains(msg, "No available Mythos login has quota")) {
				t.Fatalf("resume: %d %q", code, msg)
			}
			r.cameUpOn(t, 1, "2")
		})
	}
	t.Run("--continue prints no recorded-login line", func(t *testing.T) {
		if code, msg := r.run(t, "--", "claude", "--continue"); code != 23 || msg != "" {
			t.Fatalf("continue: %d %q", code, msg)
		}
	})
	t.Run("an unknown model and a model reported late", func(t *testing.T) {
		if code, msg := r.run(t, "--", "claude", "--resume", hookOtherSession); code != 23 || msg != "" || envValue(r.rec.env, startFamilyEnv) != "" {
			t.Fatalf("unknown model: %d %q family %q", code, msg, envValue(r.rec.env, startFamilyEnv))
		}
		link := r.cameUpOn(t, r.rec.execs, "2")
		runHook(t, link, "resume", hookOtherSession, "claude-opus-5-5", nil)
		requireLinkTarget(t, link, r.sw.DefaultProfileDir())
	})
	t.Run("a damaged record of this session is refused", func(t *testing.T) {
		writeRecords(t, r.sw.BackupDir(), map[string]string{hookSession: `{"link":{"token":"../x"}}`})
		r.refused(t, `default_models\.json|unreadable session`, "--", "claude", "--resume", hookSession)
	})
	t.Run("a records file that is no valid file is refused", func(t *testing.T) {
		records := filepath.Join(r.sw.BackupDir(), "default_models.json")
		writeFile(t, records, `{`)
		for _, args := range [][]string{nil, {"--mythos"}, {"--", "claude", "--model", "opus", "--resume", "rule-resumed"}, {"--", "claude", "--model", "fable", "--continue"}} {
			r.refused(t, regexp.QuoteMeta("the session records in "+records+" cannot be read"), args...)
		}
	})
}

func TestClaudeStartNamesMythosByItsModelID(t *testing.T) {
	for _, tc := range []struct {
		name       string
		args, want []string
		family     string
	}{
		{"--model Mythos", []string{"claude", "--model", "Mythos"}, []string{"claude", "--model", fixtureMythosModel}, mythosFamily},
		{"--model=mythos[1m]", []string{"claude", "--model=mythos[1m]"}, []string{"claude", "--model=" + fixtureMythosModel + "[1m]"}, mythosFamily},
		{"another model", []string{"claude", "--model", "opus"}, []string{"claude", "--model", "opus"}, "opus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := ruleFixture(t, fableTickFixture{})
			r.sign(t, "2")
			r.list(t, "2", listBoth)
			if code, msg := r.run(t, append([]string{"--"}, tc.args...)...); code != 23 {
				t.Fatalf("start: %d %q", code, msg)
			}
			r.cameUpOn(t, 1, "2")
			if !slices.Equal(r.rec.args, tc.want) || envValue(r.rec.env, startFamilyEnv) != tc.family {
				t.Fatalf("launched %q with family %q; want %q, %s", r.rec.args, envValue(r.rec.env, startFamilyEnv), tc.want, tc.family)
			}
		})
	}
}
