//go:build linux

package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// hookIdleOpusFixture: auto-switch on, the default login's Account-1 allocated
// to Fable alone and no other session on it, Accounts 2 to 4 with Opus and
// room, and an Opus session's link on Account-4's own login. It counts the
// refreshes the OAuth client is asked for.
func hookIdleOpusFixture(t *testing.T, refresh func(string) oauth.RefreshOutcome) (*core.Switcher, map[string]string, string, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	fx := fableTickFixture{usage: hookUsage, refresh: func(creds string) oauth.RefreshOutcome {
		asked.Add(1)
		if refresh != nil {
			return refresh(creds)
		}
		return oauth.RefreshOutcome{Error: oauth.ErrTransient}
	}}
	sw, own, link := answerFixture(t, fx)
	return sw, own, link, &asked
}

// holdElsewhere runs acquire on a goroutine of its own, as another process
// would hold the lock, and releases it when the test ends.
func holdElsewhere(t *testing.T, acquire func() (func(), error)) {
	t.Helper()
	release, acquired := make(chan struct{}), make(chan error)
	go func() {
		done, err := acquire()
		acquired <- err
		if err == nil {
			<-release
			done()
		}
	}()
	if err := <-acquired; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { close(release) })
}

// nearExpiryBackups makes the stored logins of nums expire now.
func nearExpiryBackups(t *testing.T, sw *core.Switcher, nums ...string) {
	t.Helper()
	at := sw.Clk.Now().UnixMilli()
	for _, num := range nums {
		creds := `{"claudeAiOauth":{"accessToken":"at-d` + num + `","refreshToken":"rt-d` + num + `","expiresAt":` + strconv.FormatInt(at, 10) + `}}`
		if err := sw.WriteAccountCredentials(num, fableEmail(num), creds); err != nil {
			t.Fatal(err)
		}
	}
}

func otherSessionOnDefault(t *testing.T, sw *core.Switcher) string {
	t.Helper()
	other := launchOn(t, sw, sw.DefaultProfileDir())
	runHook(t, other, "startup", hookThirdSession, "claude-sonnet-5-5", nil)
	return other
}

func TestIdleOpusMoveAtTheHook(t *testing.T) {
	t.Run("the default login is idle and can move", func(t *testing.T) {
		sw, _, link, _ := hookIdleOpusFixture(t, nil)
		b := installAllocationBroker(t)
		line := runHook(t, link, "startup", hookSession, hookOpus, nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if live := liveSlot(sw); live == "1" || live == "" {
			t.Fatalf("the default login stayed on Account-%s", live)
		}
		if asked := len(b.requests()); asked != 0 {
			t.Fatalf("questions = %d, want none", asked)
		}
		if !strings.Contains(line, "moved the idle default login") {
			t.Fatalf("the hook's log line does not name the move: %q", line)
		}
	})
	t.Run("another session joins before the hook", func(t *testing.T) {
		sw, own, link, _ := hookIdleOpusFixture(t, nil)
		otherSessionOnDefault(t, sw)
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return false })
		checkLinkTarget(t, link, own["4"])
		if live := liveSlot(sw); live != "1" {
			t.Fatalf("the default login moved to Account-%s", live)
		}
	})
	t.Run("a session joins after the last read and before the switch writes", func(t *testing.T) {
		sw, own, link, _ := hookIdleOpusFixture(t, nil)
		prev := beforeIdleOpusGuard
		t.Cleanup(func() { beforeIdleOpusGuard = prev })
		beforeIdleOpusGuard = func() {
			if _, err := reporting.CreateSessionLink(sw.BackupDir(), sw.DefaultProfileDir()); err != nil {
				t.Error(err)
			}
		}
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return false })
		checkLinkTarget(t, link, own["4"])
		if live := liveSlot(sw); live != "1" {
			t.Fatalf("the guard let the default login move to Account-%s", live)
		}
	})
	t.Run("the move fails at the hook: no account with Opus has room", func(t *testing.T) {
		sw, own, link, _ := hookIdleOpusFixture(t, nil)
		for _, num := range []string{"2", "3", "4"} {
			setRecord(t, sw, num, store.ModelsKey, []string{"fable"})
		}
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return false })
		checkLinkTarget(t, link, own["4"])
		if live := liveSlot(sw); live != "1" {
			t.Fatalf("the default login moved to Account-%s", live)
		}
	})
	t.Run("the move fails at the hook: no login can be made live in time", func(t *testing.T) {
		sw, own, link, asked := hookIdleOpusFixture(t, nil)
		nearExpiryBackups(t, sw, "2", "3", "4")
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return false })
		checkLinkTarget(t, link, own["4"])
		if live := liveSlot(sw); live != "1" {
			t.Fatalf("the default login moved to Account-%s", live)
		}
		if n := asked.Load(); n != 0 {
			t.Fatalf("%d refreshes started without the time to finish", n)
		}
	})
	t.Run("a marked account is a target", func(t *testing.T) {
		sw, _, link, _ := hookIdleOpusFixture(t, nil)
		setRecord(t, sw, "2", store.NoStartKey, true)
		for _, num := range []string{"3", "4"} {
			setRecord(t, sw, num, store.ModelsKey, []string{"fable"})
		}
		runHook(t, link, "startup", hookSession, hookOpus, nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if live := liveSlot(sw); live != "2" {
			t.Fatalf("the default login is on Account-%s, want the marked Account-2", live)
		}
	})
	t.Run("an entry about a login replaced since holds no target back", func(t *testing.T) {
		sw, _, link, _ := hookIdleOpusFixture(t, nil)
		for _, num := range []string{"3", "4"} {
			setRecord(t, sw, num, store.ModelsKey, []string{"fable"})
		}
		enterLogin(t, sw.Store, "2", oauth.ErrInvalidGrant)
		if err := sw.WriteAccountCredentials("2", fableEmail("2"), dryCreds("at-d2-new", "rt-d2-new")); err != nil {
			t.Fatal(err)
		}
		runHook(t, link, "startup", hookSession, hookOpus, nil)
		if live := liveSlot(sw); live != "2" {
			t.Fatalf("the default login is on Account-%s, want 2", live)
		}
	})
	t.Run("a status line moves nothing", func(t *testing.T) {
		sw, own, link, _ := hookIdleOpusFixture(t, nil)
		b := installAllocationBroker(t)
		b.decide(t, func() string { return sessionStatus(t, link, hookSession, hookOpus, false) }, func(string, string) bool { return false })
		checkLinkTarget(t, link, own["4"])
		if live := liveSlot(sw); live != "1" {
			t.Fatalf("a status line moved the default login to Account-%s", live)
		}
	})
	t.Run("lock contention and a slow refresh stay inside the hook's time", func(t *testing.T) {
		sw, own, link, asked := hookIdleOpusFixture(t, func(string) oauth.RefreshOutcome {
			time.Sleep(2 * time.Second)
			return oauth.RefreshOutcome{Error: oauth.ErrTransient}
		})
		nearExpiryBackups(t, sw, "3")
		prev := hookBudget
		t.Cleanup(func() { hookBudget = prev })
		hookBudget = placementReserve + 2*time.Second
		lock := filelock.New(filepath.Join(filepath.Dir(sw.StatePath()), ".autoswitch_state.lock"), 0)
		if ok, err := lock.Acquire(0); err != nil || !ok {
			t.Fatalf("state lock: %v %v", ok, err)
		}
		t.Cleanup(func() { _ = lock.Release() })
		b := installAllocationBroker(t)
		began := time.Now()
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookOpus, nil) }, func(string, string) bool { return false })
		if took := time.Since(began); took > hookBudget+2*time.Second {
			t.Fatalf("the hook took %s, over its %s", took, hookBudget)
		}
		checkLinkTarget(t, link, own["4"])
		if live := liveSlot(sw); live != "1" {
			t.Fatalf("the default login moved to Account-%s", live)
		}
		if n := asked.Load(); n != 0 {
			t.Fatalf("%d refreshes started without the time to finish", n)
		}
	})
	// What the hook waits for ends with its time: the client's refresh lock
	// on the login the session came up on and the session store's locks.
	for _, held := range []string{"refresh lock", "session locks"} {
		t.Run("a held "+held+" ends with the hook's time", func(t *testing.T) {
			// The default login serves Opus: the session moves there.
			sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
			link := launchOn(t, sw, own["4"])
			root := sw.BackupDir()
			prev := hookBudget
			t.Cleanup(func() { hookBudget = prev })
			hookBudget = 2 * time.Second
			env := map[string]string{}
			switch held {
			case "refresh lock":
				holdElsewhere(t, func() (func(), error) {
					lock, err := cclock.AcquireOAuthRefresh(own["4"], time.Second)
					if err != nil {
						return nil, err
					}
					return lock.Release, nil
				})
			case "session locks":
				for _, name := range []string{".lock", ".default_models.lock"} {
					holdElsewhere(t, func() (func(), error) {
						lock := filelock.New(filepath.Join(root, name), 0)
						if ok, err := lock.Acquire(0); err != nil || !ok {
							return nil, fmt.Errorf("%s: %v %v", name, ok, err)
						}
						return func() { _ = lock.Release() }, nil
					})
				}
			}
			installAllocationBroker(t)
			began := time.Now()
			runHook(t, link, "startup", hookSession, hookOpus, env)
			if took := time.Since(began); took > hookBudget+time.Second {
				t.Fatalf("the hook took %s, over its %s", took, hookBudget)
			}
		})
	}
	t.Run("a slow follow-up run stays inside the hook's time", func(t *testing.T) {
		sw, _, link, asked := hookIdleOpusFixture(t, func(string) oauth.RefreshOutcome {
			time.Sleep(2 * time.Second)
			return oauth.RefreshOutcome{Error: oauth.ErrTransient}
		})
		setRecord(t, sw, "1", store.ModelsKey, []string{"fable", "opus"})
		setHookUsage(t, sw, map[string][3]float64{"1": {100, 100, 100}})
		nearExpiryBackups(t, sw, "2", "3", "4")
		prev := hookBudget
		t.Cleanup(func() { hookBudget = prev })
		hookBudget = 5 * time.Second
		began := time.Now()
		runHook(t, link, "startup", hookSession, hookOpus, nil)
		if took := time.Since(began); took > hookBudget+2*time.Second {
			t.Fatalf("the hook took %s, over its %s", took, hookBudget)
		}
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if n := asked.Load(); n != 0 {
			t.Fatalf("%d refreshes started without the time to finish", n)
		}
	})
	t.Run("auto --once beside the hook", func(t *testing.T) {
		sw, own, link, _ := hookIdleOpusFixture(t, nil)
		cmd := exec.Command(os.Args[0], "auto", "--once")
		cmd.Env = append(os.Environ(), childRoleEnv+"=session-placement-cli")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		// The hook runs beside this goroutine, which alone may fail the test.
		type hookResult struct {
			code      int
			out, errb string
		}
		t.Setenv(secureStorageEnv, link)
		hooked := make(chan hookResult, 1)
		go func() {
			code, out, errb := runCodex(t, fmt.Sprintf(`{"source":"startup","session_id":%q,"model":%q}`, hookSession, hookOpus), "start", "--started")
			hooked <- hookResult{code, out, errb}
		}()
		select {
		case got := <-hooked:
			if got.code != 0 || got.out != "" || got.errb != "" {
				t.Errorf("SessionStart hook beside auto --once: %+v", got)
			}
		case <-time.After(hookBudget + 5*time.Second):
			t.Fatal("the hook did not finish beside auto --once")
		}
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			_ = cmd.Process.Kill()
			t.Fatal("auto --once did not finish beside the hook")
		}
		if target, err := os.Readlink(link); err != nil || target != sw.DefaultProfileDir() && target != own["4"] {
			t.Fatalf("link after both: %q, %v", target, err)
		}
	})
	t.Run("a failed move starts the question detached", func(t *testing.T) {
		sw, own, link, _ := hookIdleOpusFixture(t, nil)
		other := otherSessionOnDefault(t, sw)
		b := installAllocationBroker(t)
		done := make(chan string, 1)
		go func() { done <- runHook(t, link, "startup", hookSession, hookOpus, nil) }()
		<-done
		if err := os.Remove(other); err != nil {
			t.Fatal(err)
		}
		b.wait(t, func() bool { return len(b.requests()) != 0 }, "the detached asker asked nothing")
		b.reply(t, false)
		b.wait(t, func() bool {
			_, err := os.Stat(filepath.Join(b.dir, "finished"))
			return err == nil
		}, "the detached asker did not finish")
		checkLinkTarget(t, link, own["4"])
		if q := savedQuestion(t, sw.BackupDir(), hookSession); !strings.HasSuffix(q, "/declined") {
			t.Fatalf("question after Wait: %q", q)
		}
	})
}

var _ autoswitch.GuardedSwitcher = autoswitchAdapter{}
