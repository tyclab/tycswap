//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

const (
	hookSession      = "22222222-3333-4444-8555-000000000001"
	hookOtherSession = "22222222-3333-4444-8555-000000000002"
	hookThirdSession = "22222222-3333-4444-8555-000000000003"
	// hookFamilySourceEnv tells the hook that the family the start read is a
	// settings default and no explicit override.
	hookFamilySourceEnv = "TYCSWAP_START_FAMILY_SOURCE"
)

// hookFixture: accounts 1 to 4, whose plans run Fable, the default login on
// Account-1, auto-switch on unless off; Accounts 2, 3 and 4 run Mythos by a
// force and each holds a signed-in own login, Account-1 a signed-in own login
// that runs no Mythos. It returns the own logins by account.
func hookFixture(t *testing.T, fx fableTickFixture) (*core.Switcher, map[string]string) {
	t.Helper()
	if fx.def == "" {
		fx.def = "1"
	}
	sw, _ := fableStartLogin(t, fx)
	// A late allocation question runs this binary as the detached asker,
	// which finds no broker.
	t.Setenv(childRoleEnv, "session-placement-cli")
	t.Setenv("ASK_DIR", t.TempDir())
	testutil.Unsetenv(t, "TYCSWAP_PLACEMENT_BROKER")
	for _, key := range []string{secureStorageEnv, startFamilyEnv, hookFamilySourceEnv, recoveredFableEnv} {
		testutil.Unsetenv(t, key)
	}
	root := sw.BackupDir()
	writeFile(t, filepath.Join(root, "tycswap.log"), "")
	own := map[string]string{}
	for _, num := range []string{"1", "2", "3", "4"} {
		if num != "1" {
			if err := sw.SetForced(num, "mythos", true); err != nil {
				t.Fatal(err)
			}
		}
		own[num] = store.MythosLoginDir(root, fableEmail(num), "")
		writeFile(t, filepath.Join(own[num], ".credentials.json"), dryCreds("own-"+num, "own-refresh-"+num))
	}
	return sw, own
}

// launchOn makes the session link a start makes for a process that comes up
// on login.
func launchOn(t *testing.T, sw *core.Switcher, login string) string {
	t.Helper()
	link, err := reporting.CreateSessionLink(sw.BackupDir(), login)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

// placedLink records the session on link as placed where it runs, as a hook
// that kept it there does.
func placedLink(t *testing.T, id, link string) {
	t.Helper()
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := reporting.MoveSessionLink(sw.Store, "test", id, link, false, func(_ *store.Store, rec *reporting.SessionLink) error {
		rec.Placed = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// runHook runs the SessionStart hook of the session on link as Claude Code
// reports source, session and model ("" for none), with env as the start
// handed it on. It returns the hook's line in the log.
func runHook(t *testing.T, link, source, session, model string, env map[string]string) string {
	t.Helper()
	root := paths.GetBackupRoot()
	before := readOrAbsent(t, filepath.Join(root, "tycswap.log"))
	t.Setenv(secureStorageEnv, link)
	for key, value := range env {
		t.Setenv(key, value)
	}
	input := fmt.Sprintf(`{"source":%q,"session_id":%q}`, source, session)
	if model != "" {
		input = fmt.Sprintf(`{"source":%q,"session_id":%q,"model":%q}`, source, session, model)
	}
	if code, out, msg := runCodex(t, input, "start", "--started"); code != 0 || out != "" || msg != "" {
		t.Fatalf("SessionStart hook: %d %q %q", code, out, msg)
	}
	for _, key := range []string{secureStorageEnv, startFamilyEnv, hookFamilySourceEnv, recoveredFableEnv} {
		testutil.Unsetenv(t, key)
	}
	after := readOrAbsent(t, filepath.Join(root, "tycswap.log"))
	return strings.TrimPrefix(after, strings.TrimSuffix(before, "<absent>"))
}

// savedRecord is the session's saved record as JSON fields.
func savedRecord(t *testing.T, root, id string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "default_models.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Sessions map[string]map[string]any `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	return file.Sessions[id]
}

// savedLinkField is a field of the session's saved link.
func savedLinkField(t *testing.T, root, id, key string) any {
	t.Helper()
	link, _ := savedRecord(t, root, id)["link"].(map[string]any)
	return link[key]
}

// writeRecords writes default_models.json with the raw session records.
func writeRecords(t *testing.T, root string, records map[string]string) {
	t.Helper()
	var parts []string
	for id, raw := range records {
		parts = append(parts, fmt.Sprintf("%q:%s", id, raw))
	}
	writeFile(t, filepath.Join(root, "default_models.json"), `{"schemaVersion":1,"sessions":{`+strings.Join(parts, ",")+`}}`)
}

// deadToken is a link token whose process has ended.
func deadToken(t *testing.T) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run", "^$")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, childRoleEnv+"=") })
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	return fmt.Sprintf("%d-%s-%032x", pid, "4242", 7), pid
}

// liveToken is a link token this test process owns.
func liveToken(t *testing.T) (string, int, string) {
	t.Helper()
	start, ok := procdetect.ProcStartTime(os.Getpid())
	if !ok {
		t.Fatal("no start time for the test process")
	}
	return fmt.Sprintf("%d-%s-%032x", os.Getpid(), start, 9), os.Getpid(), start
}

func removeAccount(t *testing.T, sw *core.Switcher, num string) {
	t.Helper()
	if err := sw.RemoveAccount(num, true); err != nil {
		t.Fatal(err)
	}
}

func digestOf(dir string) string { return filepath.Base(dir) }

func selectedMythos(t *testing.T, root string) string {
	t.Helper()
	digest, err := store.SelectedMythosDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

// setHookUsage rewrites the cached usage of the accounts named, as {5h, 7d,
// Fable}.
func setHookUsage(t *testing.T, sw *core.Switcher, usage map[string][3]float64) {
	t.Helper()
	path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	var file map[string]any
	if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &file); err != nil {
		t.Fatal(err)
	}
	accounts, _ := file["accounts"].(map[string]any)
	for num, u := range usage {
		row, _ := accounts[num].(map[string]any)
		good, _ := row["lastGood"].(map[string]any)
		good["five_hour"].(map[string]any)["pct"] = u[0]
		good["seven_day"].(map[string]any)["pct"] = u[1]
		good["scoped"].([]any)[0].(map[string]any)["pct"] = u[2]
	}
	raw, _ := json.Marshal(file)
	writeFile(t, path, string(raw))
}

var hookUsage = map[string][3]float64{"1": {5, 5, 5}, "2": {40, 40, 40}, "3": {10, 10, 10}, "4": {60, 60, 60}}

func TestHookHandover(t *testing.T) {
	t.Run("Claude Code names a model", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		link := launchOn(t, sw, own["4"])
		runHook(t, link, "startup", hookSession, "claude-opus-5-5", map[string]string{startFamilyEnv: "fable"})
		if family, _, ok := reporting.RecordedSession(sw.BackupDir(), hookSession); !ok || family != "opus" {
			t.Fatalf("bound family %q (%t), want the model Claude Code names", family, ok)
		}
		checkLinkTarget(t, link, sw.DefaultProfileDir())
	})
	t.Run("Claude Code names no model", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		link := launchOn(t, sw, own["4"])
		runHook(t, link, "startup", hookSession, "", map[string]string{startFamilyEnv: "opus"})
		if family, _, ok := reporting.RecordedSession(sw.BackupDir(), hookSession); !ok || family != "opus" {
			t.Fatalf("bound family %q (%t), want the family the start read", family, ok)
		}
		checkLinkTarget(t, link, sw.DefaultProfileDir())
	})
	t.Run("resume without a session id and a settings default model", func(t *testing.T) {
		for _, family := range []string{"mythos", "fable"} {
			for _, saved := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s saved link %t", family, saved), func(t *testing.T) {
					sw, own := hookFixture(t, fableTickFixture{live: "1", logins: []string{"1"}, usage: hookUsage})
					root := sw.BackupDir()
					recorded, scope := own["3"], "mythos/"+digestOf(own["3"])
					model := fixtureMythosModel
					if family == "fable" {
						recorded, scope, model = paths.FableStoreDir(root), "fable", "claude-fable-5-2"
					}
					rec := fmt.Sprintf(`{"family":%q,"seenAt":1,"store":%q}`, family, scope)
					if saved {
						token, pid := deadToken(t)
						rec = fmt.Sprintf(`{"family":%q,"seenAt":1,"store":%q,"link":{"token":%q,"pid":%d,"procStart":"4242","target":%q}}`, family, scope, token, pid, recorded)
					}
					writeRecords(t, root, map[string]string{hookSession: rec})
					link := launchOn(t, sw, own["2"])
					runHook(t, link, "resume", hookSession, "", map[string]string{startFamilyEnv: "opus", hookFamilySourceEnv: "settings"})
					if got, _, _ := reporting.RecordedSession(root, hookSession); got != family {
						t.Fatalf("bound family %q, want the recorded %q over the settings default", got, family)
					}
					checkLinkTarget(t, link, recorded)
					if line := sessionStatus(t, link, hookSession, model, false); line != "" {
						t.Fatalf("next status line: %q", line)
					}
					checkLinkTarget(t, link, recorded)
					if got, _, _ := reporting.RecordedSession(root, hookSession); got != family {
						t.Fatalf("family after the next status line %q, want %q", got, family)
					}
				})
			}
		}
	})
	t.Run("a hook that is no session start", func(t *testing.T) {
		for _, source := range []string{"clear", "compact"} {
			t.Run(source, func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
				link := launchOn(t, sw, own["4"])
				runHook(t, link, source, hookSession, "claude-opus-5-5", nil)
				if _, ok, _ := reporting.LookupSessionLink(sw.BackupDir(), hookSession); ok {
					t.Fatal("a clear or compact hook bound the link")
				}
				checkLinkTarget(t, link, own["4"])
			})
		}
	})
}

func TestHookPlacesFromTheStartLogin(t *testing.T) {
	t.Run("a resumed session returns to the Mythos login it is recorded on", hookReturnsAResumeToItsRecordedMythosLogin)
	t.Run("physical target, resume identity and admission stay apart", hookKeepsResumeIdentityApartFromTheLaunchLogin)
	t.Run("a marked account serves sessions that started elsewhere", hookPlacesOnMarkedAccounts)
	t.Run("an Opus, Sonnet or Haiku session", func(t *testing.T) {
		for _, model := range []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"} {
			t.Run(model, func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
				link := launchOn(t, sw, own["4"])
				runHook(t, link, "startup", hookSession, model, nil)
				checkLinkTarget(t, link, sw.DefaultProfileDir())
				if placed := savedLinkField(t, sw.BackupDir(), hookSession, "placed"); placed != true {
					t.Fatalf("placed = %v, want true", placed)
				}
			})
		}
	})
	t.Run("a Fable session", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{live: "1", logins: []string{"1"}, usage: hookUsage})
		link := launchOn(t, sw, own["4"])
		runHook(t, link, "startup", hookSession, "claude-fable-5-2", nil)
		checkLinkTarget(t, link, paths.FableStoreDir(sw.BackupDir()))
	})
	t.Run("a Mythos session and a Mythos login in use", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		if err := store.SelectMythosLogin(sw.BackupDir(), own["4"]); err != nil {
			t.Fatal(err)
		}
		link := launchOn(t, sw, own["3"])
		runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("excluded Mythos selection yields to a permitted ready login outside manual hold", func(t *testing.T) {
		for _, hold := range []bool{false, true} {
			t.Run(fmt.Sprint("manual hold ", hold), func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
				root := sw.BackupDir()
				setRecord(t, sw, "3", store.ModelsKey, []string{"opus"})
				if err := store.SelectMythosLogin(root, own["3"]); err != nil {
					t.Fatal(err)
				}
				if hold {
					writeFile(t, autoswitch.MythosStatePath(root), fmt.Sprintf(`{"lastSwitchTo":"3","lastSwitchBy":"hand","lastSwitchAt":%d}`, sw.Clk.Now().Unix()))
				}
				link := launchOn(t, sw, own["1"])
				runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
				if hold {
					checkLinkTarget(t, link, own["1"])
					if q, _ := savedLinkField(t, root, hookSession, "question").(string); q == "" {
						t.Fatal("the held excluded selection asked no allocation question")
					}
					return
				}
				checkLinkTarget(t, link, own["2"])
			})
		}
	})
	t.Run("a Mythos session and no Mythos login in use", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		link := launchOn(t, sw, own["1"])
		if got := selectedMythos(t, sw.BackupDir()); got != "" {
			t.Fatalf("the link chose the Mythos login in use %q", got)
		}
		runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, own["3"])
		if got := selectedMythos(t, sw.BackupDir()); got != digestOf(own["3"]) {
			t.Fatalf("Mythos login in use %q, want the one the session moved to", got)
		}
	})
	t.Run("the best Mythos login is the one it came up on", func(t *testing.T) {
		for _, tc := range []struct{ name, source, record string }{
			{"new", "startup", ""},
			{"resumed without a recorded login", "resume", `{"family":"mythos","seenAt":1}`},
			{"resumed off a lost login of another account", "resume", `{"family":"mythos","seenAt":1,"store":"mythos/` + strings.Repeat("ab", 32) + `"}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
				root := sw.BackupDir()
				if tc.record != "" {
					writeRecords(t, root, map[string]string{hookSession: tc.record})
				}
				link := launchOn(t, sw, own["3"])
				line := runHook(t, link, tc.source, hookSession, fixtureMythosModel, nil)
				checkLinkTarget(t, link, own["3"])
				if placed := savedLinkField(t, root, hookSession, "placed"); placed != true {
					t.Fatalf("placed = %v, want true on the unchanged target", placed)
				}
				if got := selectedMythos(t, root); got != digestOf(own["3"]) {
					t.Fatalf("Mythos login in use %q, want the one it came up on", got)
				}
				if !strings.Contains(line, "(Account-3); placed there") {
					t.Fatalf("the hook's log line does not say where the session was placed: %q", line)
				}
			})
		}
	})
	t.Run("missed hook repaired on the first status line", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{off: true, usage: hookUsage})
		if err := store.SelectMythosLogin(sw.BackupDir(), own["4"]); err != nil {
			t.Fatal(err)
		}
		link := launchOn(t, sw, own["3"])
		if line := sessionStatus(t, link, hookSession, fixtureMythosModel, false); line != "" {
			t.Fatalf("first status line: %q", line)
		}
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("an older record without placed keeps its login after the update", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{off: true, usage: hookUsage})
		root := sw.BackupDir()
		if err := store.SelectMythosLogin(root, own["3"]); err != nil {
			t.Fatal(err)
		}
		link := launchOn(t, sw, own["3"])
		runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, own["3"])
		// The record as v0.32.2 wrote it: a link without placed.
		path := filepath.Join(root, "default_models.json")
		var file map[string]any
		if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &file); err != nil {
			t.Fatal(err)
		}
		delete(file["sessions"].(map[string]any)[hookSession].(map[string]any)["link"].(map[string]any), "placed")
		raw, _ := json.Marshal(file)
		writeFile(t, path, string(raw))
		if err := store.SelectMythosLogin(root, own["4"]); err != nil {
			t.Fatal(err)
		}
		sessionStatus(t, link, hookSession, fixtureMythosModel, false)
		checkLinkTarget(t, link, own["3"])
	})
	t.Run("unreadable settings leave the session where it is", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		writeFile(t, filepath.Join(sw.BackupDir(), "settings.json"), "{not json")
		link := launchOn(t, sw, own["1"])
		line := runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, own["1"])
		if !strings.Contains(line, "settings.json") {
			t.Fatalf("the hook's log line does not name the read error: %q", line)
		}
	})
	t.Run("no model at the hook, learned later, and a later blank status line", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		root := sw.BackupDir()
		setRecord(t, sw, "1", store.ModelsKey, []string{"fable"})
		link := launchOn(t, sw, own["4"])
		runHook(t, link, "startup", hookSession, "", nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if q, _ := savedLinkField(t, root, hookSession, "question").(string); q != "" {
			t.Fatalf("a session without a known model was asked %q", q)
		}
		if line := sessionStatus(t, link, hookSession, fixtureMythosModel, false); line != "" {
			t.Fatalf("status line naming Mythos: %q", line)
		}
		checkLinkTarget(t, link, own["3"])
		if line := sessionStatus(t, link, hookSession, "", false); line != "" {
			t.Fatalf("blank status line: %q", line)
		}
		checkLinkTarget(t, link, own["3"])
		if family, _, _ := reporting.RecordedSession(root, hookSession); family != "mythos" {
			t.Fatalf("a blank status line changed the family to %q", family)
		}
	})
	t.Run("a status line without a model at an unplaced session places nothing", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		link := launchOn(t, sw, own["4"])
		if line := sessionStatus(t, link, hookSession, "", false); line != "" {
			t.Fatalf("blank status line: %q", line)
		}
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("a non-Mythos session chooses no Mythos login in use", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		link := launchOn(t, sw, own["3"])
		runHook(t, link, "startup", hookSession, "claude-opus-5-5", nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if got := selectedMythos(t, sw.BackupDir()); got != "" {
			t.Fatalf("an Opus session chose the Mythos login in use %q", got)
		}
	})
}

func hookReturnsAResumeToItsRecordedMythosLogin(t *testing.T) {
	for _, form := range []string{"store", "binding"} {
		recordOn := func(dir string) string {
			if form == "binding" {
				return fmt.Sprintf(`{"family":"mythos","seenAt":1,"binding":"mythos/%s"}`, digestOf(dir))
			}
			return fmt.Sprintf(`{"family":"mythos","seenAt":1,"store":"mythos/%s"}`, digestOf(dir))
		}
		t.Run(form+" the recorded login can serve", func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
			root := sw.BackupDir()
			if err := store.SelectMythosLogin(root, own["2"]); err != nil {
				t.Fatal(err)
			}
			writeRecords(t, root, map[string]string{hookSession: recordOn(own["4"])})
			link := launchOn(t, sw, own["2"])
			runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
			checkLinkTarget(t, link, own["4"])
		})
		t.Run(form+" the recorded login is the one it came up on", func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
			root := sw.BackupDir()
			if err := store.SelectMythosLogin(root, own["3"]); err != nil {
				t.Fatal(err)
			}
			writeRecords(t, root, map[string]string{hookSession: recordOn(own["2"])})
			link := launchOn(t, sw, own["2"])
			runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
			checkLinkTarget(t, link, own["2"])
		})
		for why, lose := range map[string]func(t *testing.T, sw *core.Switcher, own map[string]string){
			"at its limit": func(t *testing.T, sw *core.Switcher, _ map[string]string) {
				setHookUsage(t, sw, map[string][3]float64{"4": {100, 100, 100}})
			},
			"signed out": func(t *testing.T, _ *core.Switcher, own map[string]string) {
				if err := os.Remove(filepath.Join(own["4"], ".credentials.json")); err != nil {
					t.Fatal(err)
				}
			},
			"disabled": func(t *testing.T, sw *core.Switcher, _ map[string]string) { setRecord(t, sw, "4", "disabled", true) },
			"removed":  func(t *testing.T, sw *core.Switcher, _ map[string]string) { removeAccount(t, sw, "4") },
		} {
			t.Run(form+" the recorded login cannot serve: "+why, func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
				writeRecords(t, sw.BackupDir(), map[string]string{hookSession: recordOn(own["4"])})
				lose(t, sw, own)
				link := launchOn(t, sw, own["2"])
				line := runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
				checkLinkTarget(t, link, own["3"])
				if !strings.Contains(line, "the recorded Mythos login is unavailable") {
					t.Fatalf("the hook's log line does not say why it is placed as new: %q", line)
				}
			})
		}
	}
	t.Run("continue without a session id", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		root := sw.BackupDir()
		writeRecords(t, root, map[string]string{hookSession: fmt.Sprintf(`{"family":"mythos","seenAt":1,"store":"mythos/%s"}`, digestOf(own["4"]))})
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "resume", hookSession, "", map[string]string{startFamilyEnv: "opus", hookFamilySourceEnv: "settings"})
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("continue whose recorded login is unavailable or damaged", func(t *testing.T) {
		for _, why := range []string{"unavailable", "damaged"} {
			t.Run(why, func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
				root := sw.BackupDir()
				rec := fmt.Sprintf(`{"family":"mythos","seenAt":1,"store":"mythos/%s"}`, strings.Repeat("ab", 32))
				if why == "damaged" {
					rec = `{"family":"mythos","seenAt":"damaged"}`
				}
				writeRecords(t, root, map[string]string{hookSession: rec})
				link := launchOn(t, sw, own["2"])
				line := runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
				if line == "" {
					t.Fatal("the hook logged no diagnosis")
				}
				// A damaged record fails the binding: the session stays.
				want := own["3"]
				if why == "damaged" {
					want = own["2"]
				}
				checkLinkTarget(t, link, want)
				if why == "damaged" {
					if got := savedRecord(t, root, hookSession); got["link"] != nil || got["seenAt"] != "damaged" {
						t.Fatalf("a link was bound in the damaged record: %v", got)
					}
					if !strings.Contains(line, `not bound: unreadable session "`+hookSession+`"`) {
						t.Fatalf("the hook's log line does not name the read error: %q", line)
					}
				}
			})
		}
	})
	t.Run("a login chosen with tycswap use", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{live: "1", logins: []string{"1"}, usage: hookUsage})
		root := sw.BackupDir()
		token, pid := deadToken(t)
		writeRecords(t, root, map[string]string{hookSession: fmt.Sprintf(`{"family":"opus","seenAt":1,"store":"fable","link":{"token":%q,"pid":%d,"procStart":"4242","target":%q,"wanted":"fable"}}`,
			token, pid, paths.FableStoreDir(root))})
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "resume", hookSession, "claude-opus-5-5", nil)
		checkLinkTarget(t, link, paths.FableStoreDir(root))
	})
	t.Run("the record of this session is damaged", func(t *testing.T) {
		for _, form := range []string{"malformed", "invalid link"} {
			t.Run(form, func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
				root := sw.BackupDir()
				token, pid := deadToken(t)
				rec := fmt.Sprintf(`{"family":"mythos","seenAt":"damaged","link":{"token":%q,"pid":%d,"procStart":"4242","target":%q}}`, token, pid, own["4"])
				if form == "invalid link" {
					rec = fmt.Sprintf(`{"family":"mythos","seenAt":1,"store":"fable","link":{"token":%q,"pid":%d,"procStart":"4242","target":%q}}`, token, pid, own["4"])
				}
				other := fmt.Sprintf(`{"family":"opus","seenAt":%d}`, time.Now().Unix())
				writeRecords(t, root, map[string]string{hookSession: rec, hookOtherSession: other})
				link := launchOn(t, sw, own["2"])
				line := runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
				checkLinkTarget(t, link, own["2"])
				if line == "" {
					t.Fatal("the hook logged no read error")
				}
				if got := savedRecord(t, root, hookOtherSession); got["family"] != "opus" {
					t.Fatalf("another session's record changed: %v", got)
				}
				if got := savedLinkField(t, root, hookSession, "token"); got == filepath.Base(link) {
					t.Fatal("the damaged record was replaced")
				}
			})
		}
	})
}

func hookKeepsResumeIdentityApartFromTheLaunchLogin(t *testing.T) {
	t.Run("a wait on the launch login keeps the recorded recovered Fable login", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{live: "1", logins: []string{"1"}, usage: hookUsage})
		root := sw.BackupDir()
		recovered := "fable/" + store.AccountIdentityDigest(fableEmail("1"), "")
		writeRecords(t, root, map[string]string{hookSession: fmt.Sprintf(`{"family":"fable","seenAt":1,"store":"fable","binding":%q}`, recovered)})
		if err := sw.SetFableAllocationParked(true); err != nil {
			t.Fatal(err)
		}
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "resume", hookSession, "claude-fable-5-2", nil)
		checkLinkTarget(t, link, own["2"])
		if got, err := reporting.SessionBinding(root, hookSession); err != nil || got != recovered {
			t.Fatalf("resume identity after the wait = %q, %v; want %q", got, err, recovered)
		}
		sessionRegistryEntry(t, hookOtherSession, "")
		runHook(t, link, "resume", hookOtherSession, "claude-opus-5-5", nil)
		if got, err := reporting.SessionBinding(root, hookSession); err != nil || got != recovered {
			t.Fatalf("resume identity after the takeover = %q, %v; want %q", got, err, recovered)
		}
	})
	t.Run("an interrupted Mythos resume keeps its recorded login", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		root := sw.BackupDir()
		setRecord(t, sw, "4", store.ModelsKey, []string{"opus"})
		writeRecords(t, root, map[string]string{hookSession: fmt.Sprintf(`{"family":"mythos","seenAt":1,"store":"mythos/%s"}`, digestOf(own["4"]))})
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "resume", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, own["2"])
		sessionRegistryEntry(t, hookOtherSession, "")
		runHook(t, link, "resume", hookOtherSession, "claude-opus-5-5", nil)
		if got, err := reporting.SessionBinding(root, hookSession); err != nil || got != "mythos/"+digestOf(own["4"]) {
			t.Fatalf("interrupted resume identity = %q, %v; want its recorded login", got, err)
		}
	})
	t.Run("an Opus session waiting on the launch login gets no Mythos binding", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		root := sw.BackupDir()
		setRecord(t, sw, "1", "disabled", true)
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "startup", hookSession, "claude-opus-5-5", nil)
		checkLinkTarget(t, link, own["2"])
		if got, err := reporting.SessionBinding(root, hookSession); err != nil || got != "" {
			t.Fatalf("an Opus session waiting on its launch login is bound to %q, %v", got, err)
		}
	})
}

func hookPlacesOnMarkedAccounts(t *testing.T) {
	t.Run("only marked accounts hold a Fable login", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{live: "1", logins: []string{"1"}, usage: hookUsage})
		setRecord(t, sw, "1", store.NoStartKey, true)
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "startup", hookSession, "claude-fable-5-2", nil)
		checkLinkTarget(t, link, paths.FableStoreDir(sw.BackupDir()))
	})
	t.Run("the Mythos login in use is a marked account's", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
		setRecord(t, sw, "4", store.NoStartKey, true)
		if err := store.SelectMythosLogin(sw.BackupDir(), own["4"]); err != nil {
			t.Fatal(err)
		}
		link := launchOn(t, sw, own["3"])
		runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, own["4"])
	})
}

func TestOneRuleAtThePlacement(t *testing.T) {
	t.Run("a disabled or unverified destination", func(t *testing.T) {
		for _, dest := range []string{"default", "fable"} {
			for why, reason := range map[string]string{"disabled": "is disabled", "unverified": "cannot verify the current " + dest + " login"} {
				t.Run(dest+" "+why, func(t *testing.T) {
					sw, own := hookFixture(t, fableTickFixture{live: "2", logins: []string{"2"}, usage: hookUsage})
					num, model, dir := "1", hookOpus, sw.DefaultProfileDir()
					if dest == "fable" {
						num, model, dir = "2", hookFable, paths.FableStoreDir(sw.BackupDir())
					}
					// One session runs on the destination, one on a Mythos login
					// that is at its limit since: a run would move that one.
					onDest, onMythos := launchOn(t, sw, own["3"]), launchOn(t, sw, own["3"])
					runHook(t, onDest, "startup", hookOtherSession, model, nil)
					checkLinkTarget(t, onDest, dir)
					runHook(t, onMythos, "startup", hookThirdSession, fixtureMythosModel, nil)
					checkLinkTarget(t, onMythos, own["3"])
					setHookUsage(t, sw, map[string][3]float64{"3": {100, 100, 100}})
					if why == "disabled" {
						setRecord(t, sw, num, "disabled", true)
					} else {
						writeFile(t, filepath.Join(dir, ".credentials.json"), dryCreds("unknown", "unknown-refresh"))
						if dest == "default" {
							writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{}`)
						}
					}
					def, fable := defaultLive(t, sw), storeLive(t, sw)
					link := launchOn(t, sw, own["4"])
					line := runHook(t, link, "startup", hookSession, model, nil)
					checkLinkTarget(t, link, own["4"])
					if !strings.Contains(line, "stays there: ") || !strings.Contains(line, reason) {
						t.Fatalf("the hook's log line does not say why: %q", line)
					}
					if defaultLive(t, sw) != def || storeLive(t, sw) != fable {
						t.Fatal("a shared login changed")
					}
					checkLinkTarget(t, onDest, dir)
					checkLinkTarget(t, onMythos, own["3"])
				})
			}
		}
	})
	t.Run("an at-limit shared login is joined and one run follows", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: map[string][3]float64{"1": {100, 100, 100}, "2": {5, 5, 5}, "3": {10, 10, 10}, "4": {60, 60, 60}}})
		link := launchOn(t, sw, own["4"])
		runHook(t, link, "startup", hookSession, "claude-opus-5-5", nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if live := liveSlot(sw); live == "1" {
			t.Fatal("no auto-switch run followed the join of an at-limit default login")
		}
	})
	t.Run("a held state lock leaves the follow-up run inside the hook's time", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: map[string][3]float64{"1": {100, 100, 100}, "2": {5, 5, 5}, "3": {10, 10, 10}, "4": {60, 60, 60}}})
		link := launchOn(t, sw, own["4"])
		holdElsewhere(t, func() (func(), error) {
			lock := filelock.New(filepath.Join(sw.BackupDir(), ".autoswitch_state.lock"), 0)
			if ok, err := lock.Acquire(0); err != nil || !ok {
				return nil, fmt.Errorf("state lock: %v %v", ok, err)
			}
			return func() { _ = lock.Release() }, nil
		})
		prev := hookBudget
		t.Cleanup(func() { hookBudget = prev })
		hookBudget = 2 * time.Second
		began := time.Now()
		runHook(t, link, "startup", hookSession, "claude-opus-5-5", nil)
		if took := time.Since(began); took > hookBudget+time.Second {
			t.Fatalf("the hook took %s, over its %s", took, hookBudget)
		}
		checkLinkTarget(t, link, sw.DefaultProfileDir())
	})
	t.Run("an at-limit Fable store is joined and one run follows", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{live: "2", logins: []string{"2", "3"},
			usage: map[string][3]float64{"1": {10, 10, 100}, "2": {10, 10, 100}, "3": {5, 5, 5}, "4": {60, 60, 60}}})
		link := launchOn(t, sw, own["4"])
		runHook(t, link, "startup", hookSession, "claude-fable-5-2", nil)
		checkLinkTarget(t, link, paths.FableStoreDir(sw.BackupDir()))
		if strings.Contains(storeLive(t, sw), "at-f2") {
			t.Fatal("no auto-switch run followed the join of an at-limit Fable store")
		}
	})
	for _, kind := range []string{"API key", "managed endpoint"} {
		t.Run("a default login that holds an API key: "+kind, func(t *testing.T) { apiKeyDefaultTakesNoSession(t, kind) })
	}
}

// apiKeyDefaultTakesNoSession: the default login is on the API-key
// Account-1, whose key is plain or goes to a managed endpoint.
func apiKeyDefaultTakesNoSession(t *testing.T, kind string) {
	apiKeyDefault := func(t *testing.T) (*core.Switcher, map[string]string) {
		if kind == "API key" {
			sw, own := hookFixture(t, fableTickFixture{live: "2", logins: []string{"2"}, usage: hookUsage})
			setRecord(t, sw, "1", "kind", "api_key")
			return sw, own
		}
		sw, own := hookFixture(t, fableTickFixture{def: "3", live: "2", logins: []string{"2"}, usage: hookUsage})
		setRecord(t, sw, "1", "kind", "api_key", "baseUrl", "https://gateway.invalid")
		if err := sw.WriteAccountCredentials("1", fableEmail("1"), "sk-gw-0123456789"); err != nil {
			t.Fatal(err)
		}
		if code, out, msg := runHuman(t, "switch", "1", "--yes"); code != 0 {
			t.Fatalf("switch to the endpoint: %d %q %q", code, out, msg)
		}
		if shared := readOrAbsent(t, paths.GetClaudeSettingsPath()); !strings.Contains(shared, "https://gateway.invalid") {
			t.Fatal("the endpoint is not active in the shared settings")
		}
		return sw, own
	}
	// stays returns the check that the default login is still on Account-1.
	stays := func(t *testing.T, sw *core.Switcher) func() {
		t.Helper()
		shared := func() string { return defaultLive(t, sw) + readOrAbsent(t, paths.GetClaudeSettingsPath()) }
		before := shared()
		return func() {
			t.Helper()
			if live := liveSlot(sw); live != "1" || shared() != before {
				t.Fatalf("the default login is on Account-%s, want the unchanged API-key Account-1", live)
			}
		}
	}
	refuseDefault := func(t *testing.T, link, target string) {
		t.Helper()
		if code, _, msg := runCLI(t, []string{"use", "default", "--session", hookSession}, false, false); code != 1 || !strings.Contains(msg, "API key") {
			t.Fatalf("use default = %d %q", code, msg)
		}
		checkLinkTarget(t, link, target)
	}
	previews := func(t *testing.T, sw *core.Switcher, want ...string) {
		t.Helper()
		if choices, err := sessionMoveChoices(sw, hookSession); err != nil || !slices.Equal(choices, want) {
			t.Fatalf("move choices %v, %v; want %v", choices, err, want)
		}
	}
	for _, model := range []string{hookOpus, ""} {
		t.Run("blocked "+cmpOr(model, "unknown model"), func(t *testing.T) {
			sw, own := apiKeyDefault(t)
			unchanged := stays(t, sw)
			link := launchOn(t, sw, own["4"])
			line := runHook(t, link, "startup", hookSession, model, nil)
			checkLinkTarget(t, link, own["4"])
			if !strings.Contains(line, "API key") {
				t.Fatalf("the hook's log line does not say why: %q", line)
			}
			unchanged()
			if line := sessionStatus(t, link, hookSession, cmpOr(model, "claude-sonnet-5-5"), false); !strings.Contains(line, "API key") {
				t.Fatalf("status line: %q", line)
			}
			checkLinkTarget(t, link, own["4"])
			previews(t, sw, "mythos", "fable")
			refuseDefault(t, link, own["4"])
			unchanged()
		})
	}
	t.Run("fallback blocked", func(t *testing.T) {
		sw, own := apiKeyDefault(t)
		setHookUsage(t, sw, map[string][3]float64{"2": {100, 100, 100}, "3": {100, 100, 100}, "4": {100, 100, 100}})
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, own["2"])
	})
	for to, other := range map[string]string{"fable": "mythos", "mythos": "fable"} {
		t.Run("valid move to "+to, func(t *testing.T) {
			sw, own := apiKeyDefault(t)
			unchanged := stays(t, sw)
			model, want := hookFable, paths.FableStoreDir(sw.BackupDir())
			if to == "mythos" {
				model, want = fixtureMythosModel, own["3"]
			}
			link := launchOn(t, sw, own["4"])
			runHook(t, link, "startup", hookSession, model, nil)
			checkLinkTarget(t, link, want)
			previews(t, sw, other)
			refuseDefault(t, link, want)
			unchanged()
		})
	}
	t.Run("use default already on the default login", func(t *testing.T) {
		sw, _ := apiKeyDefault(t)
		link := launchOn(t, sw, sw.DefaultProfileDir())
		runHook(t, link, "startup", hookSession, hookOpus, nil)
		previews(t, sw, "mythos", "fable")
		refuseDefault(t, link, sw.DefaultProfileDir())
	})
}

func cmpOr(v, none string) string {
	if v == "" {
		return none
	}
	return v
}

func TestMythosPlacementWithoutRoom(t *testing.T) {
	spent := map[string][3]float64{"1": {5, 5, 5}, "2": {100, 100, 100}, "3": {100, 100, 100}, "4": {100, 100, 100}}
	t.Run("the default login serves and counts the session", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: spent})
		if err := sw.SetForced("1", "mythos", true); err != nil {
			t.Fatal(err)
		}
		// Account-1 runs Mythos on the default login only.
		if err := os.Remove(filepath.Join(own["1"], ".credentials.json")); err != nil {
			t.Fatal(err)
		}
		root := sw.BackupDir()
		link := launchOn(t, sw, own["2"])
		runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if shared := savedLinkField(t, root, hookSession, "sharedMythos"); shared != true {
			t.Fatalf("sharedMythos = %v, want true", shared)
		}
		writeFile(t, filepath.Join(sw.DefaultProfileDir(), "sessions", fmt.Sprint(os.Getpid())+".json"),
			fmt.Sprintf(`{"pid":%d,"sessionId":%q}`, os.Getpid(), hookSession))
		policy := reporting.DefaultSessionPolicyResult(sw.Store, settings.Default(), sw.Clk.Now())
		if !slices.Contains(policy.Sessions, "mythos") {
			t.Fatalf("the default login's Mythos demand is not counted: %v", policy.Sessions)
		}
	})
	for _, off := range []bool{false, true} {
		t.Run(fmt.Sprintf("a session on the default login moves once a Mythos login has room, auto-switch off %t", off), func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{off: off, usage: spent})
			if err := sw.SetForced("1", "mythos", true); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(own["1"], ".credentials.json")); err != nil {
				t.Fatal(err)
			}
			link := launchOn(t, sw, own["2"])
			runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
			checkLinkTarget(t, link, sw.DefaultProfileDir())
			sessionStatus(t, link, hookSession, fixtureMythosModel, false)
			checkLinkTarget(t, link, sw.DefaultProfileDir())
			setHookUsage(t, sw, map[string][3]float64{"3": {10, 10, 10}})
			sessionStatus(t, link, hookSession, fixtureMythosModel, false)
			checkLinkTarget(t, link, own["3"])
		})
	}
	// One row per condition of the default login: each keeps the session on
	// its own login and leaves the default login as it is.
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, sw *core.Switcher)
	}{
		{"disabled", func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "1", "disabled", true) }},
		// The shared config still names Account-1; the credential does not.
		{"unverified", func(t *testing.T, sw *core.Switcher) {
			writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), dryCreds("unknown", "unknown-refresh"))
		}},
		{"does not run Mythos", func(t *testing.T, sw *core.Switcher) {
			if err := sw.SetForced("1", "mythos", false); err != nil {
				t.Fatal(err)
			}
		}},
		{"allocation without Mythos", func(t *testing.T, sw *core.Switcher) { setRecord(t, sw, "1", store.ModelsKey, []string{"opus"}) }},
		{"dead token", func(t *testing.T, sw *core.Switcher) {
			path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
			var file map[string]any
			if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &file); err != nil {
				t.Fatal(err)
			}
			file["accounts"].(map[string]any)["1"].(map[string]any)["authDeadStrikes"] = 1
			raw, _ := json.Marshal(file)
			writeFile(t, path, string(raw))
		}},
		{"an entry names its login", func(t *testing.T, sw *core.Switcher) { enterLogin(t, sw.Store, "1", "invalid_grant") }},
		{"at its limit", func(t *testing.T, sw *core.Switcher) {
			setHookUsage(t, sw, map[string][3]float64{"1": {100, 100, 100}})
		}},
	} {
		t.Run("the default login cannot serve: "+tc.name, func(t *testing.T) {
			sw, own := hookFixture(t, fableTickFixture{usage: spent})
			if err := sw.SetForced("1", "mythos", true); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(own["1"], ".credentials.json")); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, sw)
			before := defaultLive(t, sw)
			link := launchOn(t, sw, own["2"])
			runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
			checkLinkTarget(t, link, own["2"])
			if fallback := savedLinkField(t, sw.BackupDir(), hookSession, "mythosFallback"); fallback != true {
				t.Fatalf("mythosFallback = %v, want true", fallback)
			}
			if defaultLive(t, sw) != before {
				t.Fatal("the default login changed")
			}
		})
	}
	for _, off := range []bool{false, true} {
		for _, by := range []string{"status line", "tick"} {
			t.Run(fmt.Sprintf("own login fallback recovered by %s, auto-switch off %t", by, off), func(t *testing.T) {
				sw, own := hookFixture(t, fableTickFixture{off: off, usage: spent})
				root := sw.BackupDir()
				link := launchOn(t, sw, own["2"])
				runHook(t, link, "startup", hookSession, fixtureMythosModel, nil)
				checkLinkTarget(t, link, own["2"])
				if placed, fallback := savedLinkField(t, root, hookSession, "placed"), savedLinkField(t, root, hookSession, "mythosFallback"); placed != true || fallback != true {
					t.Fatalf("placed %v, mythosFallback %v; want both true", placed, fallback)
				}
				if got := selectedMythos(t, root); got != digestOf(own["2"]) {
					t.Fatalf("Mythos login in use %q, want the own login", got)
				}
				setHookUsage(t, sw, map[string][3]float64{"3": {10, 10, 10}})
				if by == "status line" {
					sessionStatus(t, link, hookSession, fixtureMythosModel, false)
				} else {
					runCodex(t, "", "auto", "--once")
				}
				checkLinkTarget(t, link, own["3"])
				if fallback := savedLinkField(t, root, hookSession, "mythosFallback"); fallback == true {
					t.Fatal("mythosFallback survived the move")
				}
			})
		}
	}
}
