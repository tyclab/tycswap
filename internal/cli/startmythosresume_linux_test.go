//go:build linux

// Tests that a Claude start names Claude Mythos by its model id, and that a
// Mythos resume of a session recorded on the Fable store starts where a new
// Mythos session does.
package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

func TestClaudeStartNamesMythosByItsModelID(t *testing.T) {
	for _, tc := range []struct {
		name       string
		args, want []string
		native     bool
	}{
		{"--model Mythos", []string{"claude", "--model", "Mythos"}, []string{"claude", "--model", fixtureMythosModel}, true},
		{"--model=mythos[1m]", []string{"claude", "--model=mythos[1m]"}, []string{"claude", "--model=" + fixtureMythosModel + "[1m]"}, true},
		{"another command", []string{"command", "--model", "mythos"}, nil, false},
		{"another model", []string{"claude", "--model", "opus"}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, rec, spent, _ := mythosStartLoginFixture(t, false)
			msg := expectStartCode(t, 23, append([]string{"--"}, tc.args...)...)
			want := tc.want
			if want == nil {
				want = tc.args
			}
			if !slices.Equal(rec.args, want) {
				t.Fatalf("launched %q; want %q", rec.args, want)
			}
			if !tc.native {
				return
			}
			assertNativeStore(t, rec.env, spent)
			log := readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log"))
			if msg != spentStartLoginNotice || envValue(rec.env, startFamilyEnv) != mythosFamily || !strings.Contains(log, "start: session new, family mythos, login ") {
				t.Fatalf("notice %q, family %q; want %q and family mythos in the start line:\n%s", msg, envValue(rec.env, startFamilyEnv), spentStartLoginNotice, log)
			}
		})
	}
}

// offMythosFixture is mythosStartLoginFixture with the Fable store on
// Account-4, a start login with Fable room: Account-2 is a start login whose
// Mythos login is at its limit, Account-3's Mythos login has room and is the
// selected one. It returns both Mythos logins.
func offMythosFixture(t *testing.T, off bool) (*core.Switcher, *startRecord, string, string) {
	t.Helper()
	sw, rec := fableStartLogin(t, fableTickFixture{def: "1", live: "4", logins: []string{"4"}, off: off, usage: map[string][3]float64{
		"1": {5, 15, 25}, "2": {5, 15, 100}, "3": {5, 15, 30}, "4": {1, 1, 1},
	}}, "1", "2", "4")
	spent, room := addMythosTestLogins(t, sw)
	if err := store.SelectMythosLogin(sw.BackupDir(), room); err != nil {
		t.Fatal(err)
	}
	startResolve = func(name string) (string, error) { return filepath.Join("/fixture", name), nil }
	return sw, rec, spent, room
}

// mythosOverResume are the sources whose model Claude Code applies over a
// resumed session's own.
var mythosOverResume = []struct {
	name  string
	args  []string
	apply func(t *testing.T)
}{
	{"--model", []string{"--model", "Mythos"}, nil},
	{"ANTHROPIC_MODEL", nil, func(t *testing.T) { t.Setenv("ANTHROPIC_MODEL", fixtureMythosModel) }},
	{"settings env.ANTHROPIC_MODEL", nil, func(t *testing.T) {
		writeFile(t, filepath.Join(".claude", "settings.json"), `{"env":{"ANTHROPIC_MODEL":"`+fixtureMythosModel+`"}}`)
	}},
}

// The session comes up on the start login a new Mythos session takes, not on
// the Fable store; its hook takes it to the Mythos login with room, and
// neither its status line nor a tick takes it back to the Fable store.
func TestMythosResumeOnTheFableStoreBeginsOnAStartLogin(t *testing.T) {
	for _, source := range mythosOverResume {
		t.Run(source.name, func(t *testing.T) {
			sw, rec, spent, room := offMythosFixture(t, false)
			recordedMythosSession(t, fableStoreDir())
			if source.apply != nil {
				source.apply(t)
			}
			msg := expectStartCode(t, 23, append([]string{"--", "claude", "--resume", startLoginSession}, source.args...)...)
			link := assertNativeStore(t, rec.env, spent)
			if msg != spentStartLoginNotice || !loggedStart(t, sw, spentStartLoginNotice) {
				t.Fatalf("notice %q; want %q", msg, spentStartLoginNotice)
			}
			if envValue(rec.env, startFamilyEnv) != mythosFamily || envValue(rec.env, startHoldEnv) != "" {
				t.Fatalf("family %q, hold %q", envValue(rec.env, startFamilyEnv), envValue(rec.env, startHoldEnv))
			}
			if want := append([]string{"claude", "--resume", startLoginSession}, slices.Repeat([]string{"--model", fixtureMythosModel}, len(source.args)/2)...); !slices.Equal(rec.args, want) {
				t.Fatalf("launched %q; want %q", rec.args, want)
			}
			sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
			requireLinkTarget(t, link, room)
			sessionStatus(t, link, startLoginSession, fixtureMythosModel, false)
			requireLinkTarget(t, link, room)
			if _, out, msg := runCodex(t, "", "auto", "--once", "--json"); tickMovedSession(t, out) {
				t.Fatalf("a tick moved the session: %s %s", out, msg)
			}
			requireLinkTarget(t, link, room)
		})
	}
}

// startOutcome is what a start did: its exit code, notice, the questions it
// asked (its directory written <cwd>) and the login it launched on, relative
// to the home directory.
type startOutcome struct {
	code          int
	notice, login string
	questions     []string
}

// runMythosStart starts the command args with every placement question
// answered Wait.
func runMythosStart(t *testing.T, rec *startRecord, args ...string) startOutcome {
	t.Helper()
	var out startOutcome
	previous := askPlacement
	t.Cleanup(func() { askPlacement = previous })
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	askPlacement = func(_ ioStreams, question, _ string, _ bool) (bool, error) {
		out.questions = append(out.questions, strings.ReplaceAll(question, " in "+filepath.Base(cwd)+"?", " in <cwd>?"))
		return false, nil
	}
	launches := rec.execs
	out.code, _, out.notice = runCLI(t, append([]string{"start", "--"}, args...), false, false)
	if rec.execs != launches {
		out.login = homeRelative(t, envValue(rec.env, secureStorageEnv))
	}
	return out
}

// homeRelative is the login dir, a session link resolved, relative to the
// home directory.
func homeRelative(t *testing.T, dir string) string {
	t.Helper()
	if target, err := os.Readlink(dir); err == nil {
		dir = target
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(home, dir)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

func sameStartOutcome(a, b startOutcome) bool {
	return a.code == b.code && a.notice == b.notice && a.login == b.login && slices.Equal(a.questions, b.questions)
}

// The resume gets a new Mythos session's selection, start-login rule,
// spent-login rule, allocation question and refusals.
func TestMythosResumeOnTheFableStoreIsPlacedAsANewMythosStart(t *testing.T) {
	const noRoom = "tycswap start: Starting on start login Account-2, which is at its limit: " + noRoomReason +
		"; Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4.\n"
	const question = "Use acct3@example.com’s shared quota for this Mythos session in <cwd>? It is allocated to opus."
	for _, state := range []struct {
		name  string
		off   bool
		setup func(t *testing.T, sw *core.Switcher, spent, room string)
		// want is the new session's outcome; its login "spent" or "room".
		want startOutcome
	}{
		{"a start login at its limit", false, nil, startOutcome{code: 23, notice: spentStartLoginNotice, login: "spent"}},
		{"auto-switch off", true, nil, startOutcome{code: 23, login: "room"}},
		{"every Mythos login at its limit", false, func(t *testing.T, sw *core.Switcher, _, _ string) {
			writeMythosTestUsage(t, sw, "2", 100, 100, lateMythosReset, lateMythosReset)
			writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, time.Date(2026, 11, 26, 8, 15, 0, 0, time.Local).UTC().Format(time.RFC3339))
		}, startOutcome{code: 23, notice: noRoom, login: "spent"}},
		{"the only room asks an allocation question", false, func(t *testing.T, sw *core.Switcher, _, _ string) {
			for _, num := range []string{"1", "2", "4"} {
				setRecord(t, sw, num, "startLogin", false)
			}
			setRecord(t, sw, "3", store.ModelsKey, []string{"opus"})
		}, startOutcome{code: 1, notice: "tycswap start: Mythos start deferred. Start again when an eligible placement is available\n", questions: []string{question}}},
		{"no Mythos login is ready", false, func(t *testing.T, _ *core.Switcher, spent, room string) {
			for _, dir := range []string{spent, room} {
				if err := os.Remove(filepath.Join(dir, ".credentials.json")); err != nil {
					t.Fatal(err)
				}
			}
		}, startOutcome{code: 1, notice: "tycswap start: " + errNoMythosLogin.Error() + " for this start; Accounts 3 and 4 have Mythos room but their Mythos logins need a sign-in: tycswap login\n"}},
	} {
		t.Run(state.name, func(t *testing.T) {
			prepare := func(t *testing.T) (*startRecord, map[string]string) {
				sw, rec, spent, room := offMythosFixture(t, state.off)
				if state.setup != nil {
					state.setup(t, sw, spent, room)
				}
				return rec, map[string]string{"spent": homeRelative(t, spent), "room": homeRelative(t, room)}
			}
			var fresh startOutcome
			t.Run("a new session", func(t *testing.T) {
				rec, logins := prepare(t)
				want := state.want
				want.login = logins[want.login]
				if fresh = runMythosStart(t, rec, "claude", "--model", "Mythos"); !sameStartOutcome(fresh, want) {
					t.Fatalf("new session %+v; want %+v", fresh, want)
				}
			})
			t.Run("a resume", func(t *testing.T) {
				rec, _ := prepare(t)
				recordedMythosSession(t, fableStoreDir())
				if got := runMythosStart(t, rec, "claude", "--resume", startLoginSession, "--model", "Mythos"); !sameStartOutcome(got, fresh) {
					t.Fatalf("resume %+v; want the new session's %+v", got, fresh)
				}
			})
		})
	}
}

const previousSessionOfFamilyEnv = "TYCSWAP_TEST_PREVIOUS_SESSION_OF_FAMILY"

// TestPreviousSessionOfFamily is the first run of startLoginSession for
// recordedSessionOf, in a child process; alone it does nothing.
func TestPreviousSessionOfFamily(t *testing.T) {
	family, dir, ok := strings.Cut(os.Getenv(previousSessionOfFamilyEnv), ":")
	if !ok {
		return
	}
	root := paths.GetBackupRoot()
	link, err := reporting.CreateSessionLink(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	scope := ""
	if dir == fableStoreDir() {
		scope = "fable"
	}
	if _, err := reporting.BindSessionLink(root, startLoginSession, link, family, scope, time.Now()); err != nil {
		t.Fatal(err)
	}
}

// recordedSessionOf leaves startLoginSession as a session of family that ran
// on dir, the Fable store or the default login, bound there by a process that
// has ended.
func recordedSessionOf(t *testing.T, family, dir string) {
	t.Helper()
	child := exec.Command(os.Args[0], "-test.run=^TestPreviousSessionOfFamily$")
	child.Env = append(os.Environ(), previousSessionOfFamilyEnv+"="+family+":"+dir)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("previous session: %s %v", out, err)
	}
}

// Only a model the client applies over the session's own makes the resume a
// new Mythos start: a resume whose own record names Mythos, or whose settings
// model does, starts on the Fable store as before.
func TestMythosResumeByItsOwnRecordStaysOnTheFableStore(t *testing.T) {
	t.Run("its record names Mythos", func(t *testing.T) {
		_, rec, _, _ := offMythosFixture(t, true)
		recordedSessionOf(t, mythosFamily, fableStoreDir())
		expectStartCode(t, 23, "--", "claude", "--resume", startLoginSession)
		assertNativeStore(t, rec.env, fableStoreDir())
	})
	t.Run("its settings model is Mythos", func(t *testing.T) {
		_, rec, _, _ := offMythosFixture(t, true)
		recordedMythosSession(t, fableStoreDir())
		writeFile(t, filepath.Join(".claude", "settings.json"), `{"model":"`+fixtureMythosModel+`"}`)
		expectStartCode(t, 23, "--", "claude", "--resume", startLoginSession)
		assertNativeStore(t, rec.env, fableStoreDir())
	})
}
