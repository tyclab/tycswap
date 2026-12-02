package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

func idleOpusFixture(t *testing.T) (*core.Switcher, *startRecord, string) {
	t.Helper()
	sw, rec := fableStartLogin(t, fableTickFixture{def: "8", live: "4", accounts: []string{"4", "8"}, logins: []string{"4"},
		usage: map[string][3]float64{"4": {10, 48, 84}, "8": {10, 54, 100}}}, "4", "8")
	own := ownLoginOf(t, sw, "8")
	setRecord(t, sw, "8", store.ModelsKey, []string{"mythos"})
	startResolve = func(string) (string, error) { return "/fixture/claude", nil }
	return sw, rec, own
}

// A start whose model resolves to Opus without --model (the user settings'
// model, ANTHROPIC_MODEL) takes the same idle switch as --model opus.
func TestOpusStartAvoidsExcludedIdleDefaultThroughHook(t *testing.T) {
	for _, route := range []string{"fresh", "print", "resume", "settings model", "ANTHROPIC_MODEL"} {
		t.Run(route, func(t *testing.T) {
			sw, rec, own := idleOpusFixture(t)
			before, _ := sw.SequenceForUpdate()
			ownBefore := readOrAbsent(t, filepath.Join(own, ".credentials.json"))
			fableBefore := storeLive(t, sw)
			args := []string{"start", "--", "claude", "--model", "opus"}
			source := "startup"
			if route == "settings model" {
				writeFile(t, filepath.Join(paths.GetClaudeConfigHome(), "settings.json"), `{"model":"opus"}`)
				args = args[:3]
			} else if route == "ANTHROPIC_MODEL" {
				t.Setenv("ANTHROPIC_MODEL", "claude-opus-4-1")
				args = args[:3]
			} else if route == "print" {
				args = append(args, "-p", "hello")
			} else if route == "resume" {
				if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), startLoginSession, "opus", "", sw.Clk.Now()); err != nil {
					t.Fatal(err)
				}
				args = append(args, "--resume", startLoginSession)
				source = "resume"
			}
			previous := askPlacement
			t.Cleanup(func() { askPlacement = previous })
			questions := 0
			askPlacement = func(ioStreams, string, string, bool) (bool, error) { questions++; return false, nil }
			code, _, stderr := runCLI(t, args, false, false)
			if code != 23 || rec.execs != 1 || questions != 0 {
				t.Fatalf("code=%d launches=%d questions=%d stderr=%q", code, rec.execs, questions, stderr)
			}
			link := assertNativeStore(t, rec.env, paths.GetClaudeConfigHome())
			assertOwner := func() {
				t.Helper()
				data, err := sw.SequenceForUpdate()
				if err != nil || sw.ResolveOwnerSlot(data).Slot != "4" {
					t.Fatalf("default credential is not account 4: %v", err)
				}
			}
			assertOwner()
			startedTick("")
			assertOwner()
			startedHook(t, rec, source, startLoginSession)
			requireLinkTarget(t, link, paths.GetClaudeConfigHome())
			bound, ok, err := reporting.LookupSessionLink(sw.BackupDir(), startLoginSession)
			if err != nil || !ok || bound.Question != "" || bound.Family != "opus" || questions != 0 {
				t.Fatalf("hook binding: %+v, present=%v err=%v questions=%d", bound, ok, err, questions)
			}
			assertOwner()
			sessionRegistryEntry(t, startLoginSession, "")
			sw.Clk.(*clock.Fake).Advance(10 * time.Minute)
			startedTick("")
			assertOwner()
			after, _ := sw.SequenceForUpdate()
			if !reflect.DeepEqual(before.Accounts, after.Accounts) || !reflect.DeepEqual(before.Sequence, after.Sequence) || storeLive(t, sw) != fableBefore || readOrAbsent(t, filepath.Join(own, ".credentials.json")) != ownBefore {
				t.Fatal("start changed allocation, marks, sequence, Fable credentials or own8 credentials")
			}
			_ = os.Remove(link)
		})
	}
}

func TestOpusIdleStartProtectsOtherConsumers(t *testing.T) {
	for _, state := range []string{"native", "IDE", "unreadable native", "unreadable IDE", "unreadable directory", "pending default", "independent", "stale independent", "independent and IDE", "uncounted Fable"} {
		t.Run(state, func(t *testing.T) {
			sw, rec, own := idleOpusFixture(t)
			switch state {
			case "native", "uncounted Fable":
				sessionRegistryEntry(t, tickSessionA, "")
				if state == "uncounted Fable" {
					_, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), tickSessionA, "fable", "", sw.Clk.Now())
					if err != nil {
						t.Fatal(err)
					}
				}
			case "IDE":
				writeFile(t, filepath.Join(paths.GetClaudeConfigHome(), "ide", "123.lock"), fmt.Sprintf(`{"pid":%d}`, os.Getpid()))
			case "unreadable native", "unreadable IDE":
				dir, name := "sessions", "123.json"
				if state == "unreadable IDE" {
					dir, name = "ide", "123.lock"
				}
				writeFile(t, filepath.Join(paths.GetClaudeConfigHome(), dir, name), "broken")
			case "unreadable directory":
				writeFile(t, filepath.Join(paths.GetClaudeConfigHome(), "sessions"), "not a directory")
			case "pending default":
				if _, err := reporting.CreateSessionLink(sw.BackupDir(), paths.GetClaudeConfigHome()); err != nil {
					t.Fatal(err)
				}
			default:
				link := bindTickSession(t, sw, tickSessionA, "mythos", own)
				sessionRegistryEntry(t, tickSessionA, "")
				if state == "stale independent" {
					if err := os.Remove(link); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(paths.GetClaudeConfigHome(), link); err != nil {
						t.Fatal(err)
					}
				} else if state == "independent and IDE" {
					writeFile(t, filepath.Join(paths.GetClaudeConfigHome(), "ide", "unknown-port.lock"), fmt.Sprintf(`{"pid":%d}`, os.Getpid()))
				}
			}
			previous := askPlacement
			t.Cleanup(func() { askPlacement = previous })
			questions := 0
			askPlacement = func(ioStreams, string, string, bool) (bool, error) { questions++; return false, nil }
			code, _, stderr := runCLI(t, []string{"start", "--", "claude", "--model", "opus", "-p", "hello"}, false, false)
			want, launches, asked := "8", 0, 1
			if state == "independent" {
				want, launches, asked = "4", 1, 0
			}
			data, _ := sw.SequenceForUpdate()
			if sw.ResolveOwnerSlot(data).Slot != want || rec.execs != launches || questions != asked || (code == 23) != (launches == 1) {
				t.Fatalf("owner=%s launches=%d questions=%d code=%d: %s", sw.ResolveOwnerSlot(data).Slot, rec.execs, questions, code, stderr)
			}
			// A default login that was never idle is no change of eligibility.
			if log := readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")); strings.Contains(stderr+log, "eligibility changed") {
				t.Fatalf("a busy default login was reported as a change:\n%s\n%s", stderr, log)
			}
		})
	}
}

func recordOpusUsage(t *testing.T, sw *core.Switcher, num string, shared, scoped float64) {
	t.Helper()
	reset := sw.Clk.Now().Add(time.Hour).Format(time.RFC3339)
	u := map[string]any{"seven_day": map[string]any{"pct": shared, "resets_at": reset}, "scoped": []any{map[string]any{"name": "Opus", "pct": scoped, "resets_at": reset}}}
	if err := sw.Usage.Record(map[string]usage.FetchRecord{num: {Usage: u}}, map[string]usage.Identity{num: {Email: fableEmail(num)}}); err != nil {
		t.Fatal(err)
	}
}

// A start whose model reads as another family (settings sonnet, --model
// sonnet) or as none launches on the excluded default without the switch.
func TestOpusIdleStartRequiresOrdinaryVerifiedRoom(t *testing.T) {
	for _, state := range []string{"allowed current", "excluded alternative", "unmarked alternative", "disabled alternative", "missing alternative credential", "unknown room", "stale room", "shared limit", "Opus limit", "exhausted current", "auto off", "explicit account", "failed link", "settings sonnet", "sonnet", "no model"} {
		t.Run(state, func(t *testing.T) {
			sw, rec, _ := idleOpusFixture(t)
			args := []string{"start", "--", "claude", "--model", "opus", "-p", "hello"}
			switch state {
			case "allowed current":
				setRecord(t, sw, "8", store.ModelsKey, []string{"mythos", "opus"})
			case "excluded alternative":
				setRecord(t, sw, "4", store.ModelsKey, []string{"fable"})
			case "unmarked alternative":
				setRecord(t, sw, "4", "startLogin", false)
			case "disabled alternative":
				setRecord(t, sw, "4", "disabled", true)
			case "missing alternative credential":
				if err := sw.WriteAccountCredentials("4", fableEmail("4"), ""); err != nil {
					t.Fatal(err)
				}
			case "unknown room":
				writeFile(t, filepath.Join(sw.BackupDir(), "cache", "usage.json"), `{"schemaVersion":2,"accounts":{}}`)
			case "stale room":
				sw.Clk.(*clock.Fake).Advance(48 * time.Hour)
			case "shared limit":
				recordOpusUsage(t, sw, "4", 100, 10)
			case "Opus limit":
				recordOpusUsage(t, sw, "4", 10, 100)
			case "exhausted current":
				recordOpusUsage(t, sw, "8", 100, 10)
				setRecord(t, sw, "4", "startLogin", false)
			case "auto off":
				if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "false"); err != nil {
					t.Fatal(err)
				}
			case "explicit account":
				args = append([]string{"start", "--account", "8"}, args[1:]...)
			case "failed link":
				writeFile(t, filepath.Join(sw.BackupDir(), "links"), "not a directory")
			case "settings sonnet":
				writeFile(t, filepath.Join(paths.GetClaudeConfigHome(), "settings.json"), `{"model":"sonnet"}`)
				args = []string{"start", "--", "claude", "-p", "hello"}
			case "sonnet":
				args = []string{"start", "--", "claude", "--model", "sonnet", "-p", "hello"}
			case "no model":
				args = []string{"start", "--", "claude", "-p", "hello"}
			}
			previous := askPlacement
			t.Cleanup(func() { askPlacement = previous })
			questions := 0
			askPlacement = func(ioStreams, string, string, bool) (bool, error) { questions++; return false, nil }
			code, _, stderr := runCLI(t, args, false, false)
			launches, asked := 0, 1
			switch state {
			case "allowed current", "settings sonnet", "sonnet", "no model":
				launches, asked = 1, 0
			case "exhausted current":
				asked = 0
			}
			data, _ := sw.SequenceForUpdate()
			if sw.ResolveOwnerSlot(data).Slot != "8" || rec.execs != launches || questions != asked || (code == 23) != (launches == 1) {
				t.Fatalf("owner=%s launches=%d questions=%d code=%d: %s", sw.ResolveOwnerSlot(data).Slot, rec.execs, questions, code, stderr)
			}
		})
	}
}

func TestOpusIdleStartRechecksAfterPreparation(t *testing.T) {
	for _, change := range []string{"native consumer", "pending consumer", "disabled", "unmarked", "allocation", "identity", "UUID", "shared limit", "Opus limit", "auto off", "refresh failure"} {
		t.Run(change, func(t *testing.T) {
			sw, rec, _ := idleOpusFixture(t)
			expired := strings.ReplaceAll(dryCreds("at-d4", "rt-d4"), "4102444800000", "1")
			if err := sw.WriteAccountCredentials("4", fableEmail("4"), expired); err != nil {
				t.Fatal(err)
			}
			prepared := 0
			sw.OAuth = &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
				prepared++
				switch change {
				case "native consumer":
					sessionRegistryEntry(t, tickSessionA, "")
				case "pending consumer":
					if _, err := reporting.CreateSessionLink(sw.BackupDir(), paths.GetClaudeConfigHome()); err != nil {
						t.Fatal(err)
					}
				case "disabled":
					setRecord(t, sw, "4", "disabled", true)
				case "unmarked":
					setRecord(t, sw, "4", "startLogin", false)
				case "allocation":
					setRecord(t, sw, "4", store.ModelsKey, []string{"fable"})
				case "identity":
					setRecord(t, sw, "4", "organizationUuid", "changed-org")
				case "UUID":
					setRecord(t, sw, "4", "uuid", "changed-uuid")
				case "shared limit":
					recordOpusUsage(t, sw, "4", 100, 10)
				case "Opus limit":
					recordOpusUsage(t, sw, "4", 10, 100)
				case "auto off":
					if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "false"); err != nil {
						t.Fatal(err)
					}
				case "refresh failure":
					return oauth.RefreshOutcome{Error: oauth.ErrTransient}
				}
				return oauth.RefreshOutcome{Credentials: dryCreds("refreshed-4", "refresh-4")}
			}}
			previous := askPlacement
			t.Cleanup(func() { askPlacement = previous })
			questions := 0
			askPlacement = func(ioStreams, string, string, bool) (bool, error) { questions++; return false, nil }
			code, _, stderr := runCLI(t, []string{"start", "--", "claude", "--model", "opus", "-p", "hello"}, false, false)
			data, _ := sw.SequenceForUpdate()
			if prepared != 1 || sw.ResolveOwnerSlot(data).Slot != "8" || rec.execs != 0 || questions != 1 || code != 1 {
				t.Fatalf("prepared=%d owner=%s launches=%d questions=%d code=%d: %s", prepared, sw.ResolveOwnerSlot(data).Slot, rec.execs, questions, code, stderr)
			}
			// A consumer that arrives during preparation is a change, and is said.
			if (change == "native consumer" || change == "pending consumer") && !strings.Contains(stderr, "idle Opus start eligibility changed") {
				t.Fatalf("a %s after the first read went unsaid: %s", change, stderr)
			}
		})
	}
}

// An idle Opus start takes a start login within its share and below every
// bar before one without a reserve that is over a bar (DESIGN A140).
func TestIdleOpusStartTakesAStartLoginBelowEveryBarFirst(t *testing.T) {
	for name, account3 := range map[string][3]float64{
		"over the week bar": {10, 98, 100},
		"over the 5h bar":   {99, 30, 100},
	} {
		t.Run(name, func(t *testing.T) {
			// The default login on 1, start logins 2 and 3, the Fable store on 4.
			fx := fableTickFixture{def: "1", live: "4", logins: []string{"4"},
				usage: map[string][3]float64{"1": {10, 30, 100}, "2": {10, 20, 10}, "3": account3, "4": {10, 20, 10}}}
			sw, rec := fableStartLogin(t, fx, "2", "3")
			startResolve = func(string) (string, error) { return "/fixture/claude", nil }
			code, _, stderr := runCLI(t, []string{"start", "--", "claude", "--model", "opus"}, false, false)
			if code != 23 || rec.execs != 1 || liveSlot(sw) != "2" || stderr != "tycswap start: Switched to start login Account-2.\n" {
				t.Fatalf("exit %d, %d launches, default login on Account-%s: %q", code, rec.execs, liveSlot(sw), stderr)
			}
		})
	}
}
