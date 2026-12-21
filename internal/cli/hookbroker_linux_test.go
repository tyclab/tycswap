//go:build linux

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

const hookOpus = "claude-opus-5-5"

// answerFixture: the hook fixture with the default login's Account-1
// allocated to Fable alone, and an Opus session's link on Account-4's own
// login.
func answerFixture(t *testing.T, fx fableTickFixture) (*core.Switcher, map[string]string, string) {
	t.Helper()
	if fx.usage == nil {
		fx.usage = hookUsage
	}
	sw, own := hookFixture(t, fx)
	setRecord(t, sw, "1", store.ModelsKey, []string{"fable"})
	return sw, own, launchOn(t, sw, own["4"])
}

func startAnswerOf(t *testing.T, sw *core.Switcher, link, model string) string {
	t.Helper()
	_, claim, err := startPreview(sw.Store, link, reporting.ClaudeFamily(model))
	if err != nil || claim == "" {
		t.Fatalf("start answer = %q, %v", claim, err)
	}
	return claim
}

func waitFor(t *testing.T, d time.Duration, ready func() bool, why string) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal(why)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func savedQuestion(t *testing.T, root, id string) string {
	t.Helper()
	q, _ := savedLinkField(t, root, id, "question").(string)
	return q
}

func TestStartAnswerHoldsOnlyForWhatWasAsked(t *testing.T) {
	t.Run("use", func(t *testing.T) {
		sw, _, link := answerFixture(t, fableTickFixture{off: true})
		claim := startAnswerOf(t, sw, link, hookOpus)
		b := installAllocationBroker(t)
		runHook(t, link, "startup", hookSession, hookOpus, map[string]string{startAnswerEnv: claim})
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if asked := len(b.requests()); asked != 0 {
			t.Fatalf("the start's answer was asked again %d times", asked)
		}
	})
	t.Run("the destination changed after the launch", func(t *testing.T) {
		sw, own, link := answerFixture(t, fableTickFixture{off: true})
		claim := startAnswerOf(t, sw, link, hookOpus)
		setRecord(t, sw, "1", store.ModelsKey, []string{"mythos"})
		b := installAllocationBroker(t)
		line := b.decide(t, func() string {
			return runHook(t, link, "startup", hookSession, hookOpus, map[string]string{startAnswerEnv: claim})
		}, func(question, _ string) bool {
			if !strings.Contains(question, "mythos") {
				t.Fatalf("question %q does not name the allocation it found", question)
			}
			return false
		})
		if !strings.Contains(line, "Waiting for the allocation decision") {
			t.Fatalf("the hook's log line does not say it waits: %q", line)
		}
		checkLinkTarget(t, link, own["4"])
		sessionStatus(t, link, hookSession, hookOpus, false)
		if asked := len(b.requests()); asked != 1 {
			t.Fatalf("questions = %d, want 1", asked)
		}
	})
	t.Run("the destination now permits the model", func(t *testing.T) {
		sw, _, link := answerFixture(t, fableTickFixture{off: true})
		claim := startAnswerOf(t, sw, link, hookOpus)
		setRecord(t, sw, "1", store.ModelsKey, []string{"fable", "opus"})
		b := installAllocationBroker(t)
		runHook(t, link, "startup", hookSession, hookOpus, map[string]string{startAnswerEnv: claim})
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if asked := len(b.requests()); asked != 0 {
			t.Fatalf("questions = %d, want none", asked)
		}
	})
	t.Run("an open question whose destination now permits the model", func(t *testing.T) {
		sw, _, link := answerFixture(t, fableTickFixture{off: true})
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool {
			setRecord(t, sw, "1", store.ModelsKey, []string{"fable", "opus"})
			return true
		})
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if q := savedQuestion(t, sw.BackupDir(), hookSession); q != "" {
			t.Fatalf("a stale question stayed: %q", q)
		}
	})
	t.Run("Claude Code names another model", func(t *testing.T) {
		sw, own, link := answerFixture(t, fableTickFixture{off: true, live: "2", logins: []string{"2"}})
		claim := startAnswerOf(t, sw, link, hookOpus)
		setRecord(t, sw, "2", store.ModelsKey, []string{"opus"})
		b := installAllocationBroker(t)
		line := b.decide(t, func() string {
			return runHook(t, link, "startup", hookSession, "claude-fable-5-2", map[string]string{startAnswerEnv: claim})
		}, func(string, string) bool { return false })
		if !strings.Contains(line, "Waiting for the allocation decision") {
			t.Fatalf("the hook's log line does not say it waits: %q", line)
		}
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("a model first learned at the hook", func(t *testing.T) {
		_, own, link := answerFixture(t, fableTickFixture{off: true})
		b := installAllocationBroker(t)
		line := b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return false })
		if !strings.Contains(line, "Waiting for the allocation decision") {
			t.Fatalf("the hook's log line does not say it waits: %q", line)
		}
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("delayed broker approval moves the session and follows up at a limit", func(t *testing.T) {
		sw, _, link := atLimitAnswerFixture(t)
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool {
			// A status line between the question and its answer keeps it open.
			if line := sessionStatus(t, link, hookSession, hookOpus, false); !strings.Contains(line, "Waiting for the allocation decision") {
				t.Errorf("intervening status line: %q", line)
			}
			return true
		})
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if live := liveSlot(sw); live == "1" {
			t.Fatal("no auto-switch run followed the approved join of an at-limit default login")
		}
		if asked := len(b.requests()); asked != 1 {
			t.Fatalf("questions = %d, want 1", asked)
		}
	})
	t.Run("broker declines", func(t *testing.T) {
		sw, own, link := answerFixture(t, fableTickFixture{off: true})
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return false })
		for range 2 {
			if line := sessionStatus(t, link, hookSession, hookOpus, false); !strings.Contains(line, "deferred") {
				t.Fatalf("status line after Wait: %q", line)
			}
		}
		checkLinkTarget(t, link, own["4"])
		if asked := len(b.requests()); asked != 1 {
			t.Fatalf("questions = %d, want 1", asked)
		}
		if log := readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")); !strings.Contains(log, "deferred") {
			t.Fatal("the deferral is not logged")
		}
	})
	t.Run("no broker", func(t *testing.T) {
		sw, own, link := answerFixture(t, fableTickFixture{off: true})
		runHook(t, link, "startup", hookSession, hookOpus, nil)
		waitFor(t, 5*time.Second, func() bool { return strings.HasSuffix(savedQuestion(t, sw.BackupDir(), hookSession), "/unanswered") }, "the detached asker recorded no answer")
		question := savedQuestion(t, sw.BackupDir(), hookSession)
		for range 2 {
			if line := sessionStatus(t, link, hookSession, hookOpus, false); !strings.Contains(line, "No allocation decision") {
				t.Fatalf("status line without a broker: %q", line)
			}
		}
		checkLinkTarget(t, link, own["4"])
		if q := savedQuestion(t, sw.BackupDir(), hookSession); q != question {
			t.Fatalf("a status line asked again: %q, then %q", question, q)
		}
		if log := readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")); !strings.Contains(log, "No allocation decision was received for this opus session move.") {
			t.Fatalf("the deferral is not logged: %q", log)
		}
	})
	for _, how := range []string{"resume", "clear"} {
		for _, prior := range []string{"the start's approval", "its declined question", "its approved wait"} {
			t.Run("an in-process "+how+" does not reuse "+prior, func(t *testing.T) {
				inProcessSwitchAsksAnew(t, how, prior)
			})
		}
	}
	t.Run("a refresh lock outlasting the wait keeps the approval pending", func(t *testing.T) {
		sw, own, link := atLimitAnswerFixture(t)
		root := sw.BackupDir()
		b := installAllocationBroker(t)
		done := make(chan string, 1)
		go func() { done <- runHook(t, link, "startup", hookSession, hookOpus, nil) }()
		b.wait(t, func() bool { return len(b.requests()) != 0 }, "the fixture broker received no allocation question")
		<-done
		lock := filepath.Join(own["4"], ".oauth_refresh.lock")
		if err := os.Mkdir(lock, 0o700); err != nil {
			t.Fatal(err)
		}
		b.reply(t, true)
		waitFor(t, 30*time.Second, func() bool {
			_, err := os.Stat(filepath.Join(b.dir, "finished"))
			return err == nil
		}, "the detached asker did not finish")
		checkLinkTarget(t, link, own["4"])
		if q := savedQuestion(t, root, hookSession); !strings.HasSuffix(q, "/approved"+pendingApproval) {
			t.Fatalf("question after the refresh outlasted the wait: %q", q)
		}
		if line := sessionStatus(t, link, hookSession, hookOpus, false); strings.Contains(line, "Waiting for the allocation decision") {
			t.Fatalf("a status line asked again: %q", line)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
		sessionStatus(t, link, hookSession, hookOpus, false)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if live := liveSlot(sw); live == "1" {
			t.Fatal("no auto-switch run followed the recovered join of an at-limit default login")
		}
		if asked := len(b.requests()); asked != 1 {
			t.Fatalf("questions = %d, want 1", asked)
		}
	})
}

// inProcessSwitchAsksAnew: the first session on the link, with prior behind
// it, gives the link to another session in its process, which is asked anew.
func inProcessSwitchAsksAnew(t *testing.T, how, prior string) {
	sw, own, link := answerFixture(t, fableTickFixture{off: true, live: "2", logins: []string{"2"}})
	b := installAllocationBroker(t)
	env, asked := map[string]string{}, 0
	switch prior {
	case "the start's approval":
		// The first session takes the answer and waits on its own login.
		env[startAnswerEnv] = startAnswerOf(t, sw, link, hookOpus)
		if err := sw.SetFableAllocationParked(true); err != nil {
			t.Fatal(err)
		}
		runHook(t, link, "startup", hookSession, hookFable, env)
	case "its approved wait":
		setRecord(t, sw, "1", "disabled", true)
		setRecord(t, sw, "4", store.ModelsKey, []string{"fable"})
		fallthrough
	default:
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return prior == "its approved wait" })
		answer := map[bool]string{true: "/approved", false: "/declined"}[prior == "its approved wait"]
		if q := savedQuestion(t, sw.BackupDir(), hookSession); !strings.HasSuffix(q, answer) {
			t.Fatalf("the first session's question = %q, want it answered %s", q, answer)
		}
		asked = 1
	}
	checkLinkTarget(t, link, own["4"])
	if got := len(b.requests()); got != asked {
		t.Fatalf("questions before the switch = %d, want %d", got, asked)
	}
	sessionRegistryEntry(t, hookOtherSession, "")
	b = installAllocationBroker(t)
	b.decide(t, func() string {
		if how == "resume" {
			return runHook(t, link, "resume", hookOtherSession, hookOpus, env)
		}
		// The hook leaves /clear alone; the next status line repairs the link.
		runHook(t, link, "clear", hookOtherSession, hookOpus, env)
		for key, value := range env {
			t.Setenv(key, value)
		}
		return sessionStatus(t, link, hookOtherSession, hookOpus, false)
	}, func(string, string) bool { return false })
	checkLinkTarget(t, link, own["4"])
	if q := savedQuestion(t, sw.BackupDir(), hookOtherSession); len(b.requests()) != 1 || !strings.HasSuffix(q, "/declined") {
		t.Fatalf("%d questions after the switch, the new session's %q; want its own, declined", len(b.requests()), q)
	}
}

// atLimitAnswerFixture: the answer fixture with auto-switch on, the default
// login's account at its limit and a Sonnet session already on it.
func atLimitAnswerFixture(t *testing.T) (*core.Switcher, map[string]string, string) {
	t.Helper()
	sw, own, link := answerFixture(t, fableTickFixture{usage: map[string][3]float64{"1": {100, 100, 100}, "2": {5, 5, 5}, "3": {10, 10, 10}, "4": {60, 60, 60}}})
	other := launchOn(t, sw, sw.DefaultProfileDir())
	runHook(t, other, "startup", hookThirdSession, "claude-sonnet-5-5", nil)
	realTimeUsage(t, sw)
	return sw, own, link
}

// realTimeUsage dates the cached usage by the wall clock, which a detached
// asker reads instead of the fixture's.
func realTimeUsage(t *testing.T, sw *core.Switcher) {
	t.Helper()
	path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	var file map[string]any
	if err := json.Unmarshal([]byte(readOrAbsent(t, path)), &file); err != nil {
		t.Fatal(err)
	}
	now := float64(time.Now().Unix())
	reset := time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339)
	for _, row := range file["accounts"].(map[string]any) {
		r := row.(map[string]any)
		r["fetchedAt"], r["nextPollAt"] = now-30, now+600
		good := r["lastGood"].(map[string]any)
		good["five_hour"].(map[string]any)["resets_at"] = reset
		good["seven_day"].(map[string]any)["resets_at"] = reset
		good["scoped"].([]any)[0].(map[string]any)["resets_at"] = reset
	}
	raw, _ := json.Marshal(file)
	writeFile(t, path, string(raw))
}
