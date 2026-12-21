//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

const hookFable = "claude-fable-5-2"

// recoveredFixture: the hook fixture with the Fable store on Account-1's
// login, recovered for that identity, and a Fable session's link on
// Account-4's own login. It returns the recovered identity.
func recoveredFixture(t *testing.T) (*core.Switcher, map[string]string, string, string) {
	t.Helper()
	sw, own := hookFixture(t, fableTickFixture{live: "1", logins: []string{"1", "2"}, usage: hookUsage})
	return sw, own, launchOn(t, sw, own["4"]), store.AccountIdentityDigest(fableEmail("1"), "")
}

func writeFableReaders(t *testing.T, root, identity string, pids ...int) string {
	t.Helper()
	raw, err := json.Marshal(store.FableReaders{Identity: identity, PIDs: pids})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(paths.FableScopeDir(root), "recovered-readers.json")
	writeFile(t, path, string(raw))
	return path
}

// liveReader is a process that lives while the test runs.
func liveReader(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd.Process.Pid
}

// childHook runs the SessionStart hook in a process of its own, as Claude
// Code runs it: its pid is not the launch's.
func childHook(t *testing.T, link, session, model string, env map[string]string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "start", "--started")
	cmd.Env = append(os.Environ(), childRoleEnv+"=session-placement-cli", secureStorageEnv+"="+link)
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	cmd.Stdin = strings.NewReader(fmt.Sprintf(`{"source":"startup","session_id":%q,"model":%q}`, session, model))
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("hook in its own process: %q %v", out, err)
	}
}

func readersOf(t *testing.T, root string) (store.FableReaders, bool) {
	t.Helper()
	r, err := store.ReadFableReaders(root)
	if err != nil {
		t.Fatal(err)
	}
	return r, r.Identity != ""
}

func TestRegisteredFableSessionEnters(t *testing.T) {
	t.Run("the launch's first session enters the store", func(t *testing.T) {
		sw, _, link, digest := recoveredFixture(t)
		root := sw.BackupDir()
		writeFableReaders(t, root, digest, os.Getpid())
		runHook(t, link, "startup", hookSession, hookFable, map[string]string{recoveredFableEnv: digest})
		checkLinkTarget(t, link, paths.FableStoreDir(root))
		if got, err := reporting.SessionBinding(root, hookSession); err != nil || got != "fable/"+digest {
			t.Fatalf("binding = %q, %v", got, err)
		}
		if r, ok := readersOf(t, root); !ok || !slices.Contains(r.PIDs, os.Getpid()) {
			t.Fatalf("the reader registration went: %+v", r)
		}
		if admission := savedLinkField(t, root, hookSession, "fableAdmission"); admission != nil {
			t.Fatalf("the admission was not used up: %v", admission)
		}
	})
	t.Run("a replaced reservation is refused", func(t *testing.T) {
		sw, own, link, _ := recoveredFixture(t)
		root := sw.BackupDir()
		other := store.AccountIdentityDigest(fableEmail("2"), "")
		writeFableReaders(t, root, other, os.Getpid())
		line := runHook(t, link, "startup", hookSession, hookFable, map[string]string{recoveredFableEnv: store.AccountIdentityDigest(fableEmail("1"), "")})
		checkLinkTarget(t, link, own["4"])
		if !strings.Contains(line, "reserved") {
			t.Fatalf("the hook's log line: %q", line)
		}
	})
	t.Run("a store whose login was replaced before the commit is refused", func(t *testing.T) {
		sw, own, link, digest := recoveredFixture(t)
		root := sw.BackupDir()
		writeFableReaders(t, root, digest, os.Getpid())
		writeFile(t, filepath.Join(paths.FableStoreDir(root), ".credentials.json"), fableLoginOf("2", farExpiry))
		runHook(t, link, "startup", hookSession, hookFable, map[string]string{recoveredFableEnv: digest})
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("an unrelated reader and an inherited environment are refused", func(t *testing.T) {
		sw, own, link, digest := recoveredFixture(t)
		root := sw.BackupDir()
		writeFableReaders(t, root, digest, liveReader(t))
		runHook(t, link, "startup", hookSession, hookFable, map[string]string{recoveredFableEnv: digest})
		checkLinkTarget(t, link, own["4"])
		if got, _ := reporting.SessionBinding(root, hookSession); got != "" {
			t.Fatalf("a refused session is bound to %q", got)
		}
	})
	for _, others := range []bool{true, false} {
		t.Run(fmt.Sprintf("the unused registration is released by the hook's own process, other readers %t", others), func(t *testing.T) {
			sw, _, link, digest := recoveredFixture(t)
			root := sw.BackupDir()
			pids := []int{os.Getpid()}
			other := 0
			if others {
				other = liveReader(t)
				pids = append(pids, other)
			}
			path := writeFableReaders(t, root, digest, pids...)
			childHook(t, link, hookSession, hookOpus, map[string]string{recoveredFableEnv: digest})
			checkLinkTarget(t, link, sw.DefaultProfileDir())
			r, ok := readersOf(t, root)
			if others && (!ok || !slices.Equal(r.PIDs, []int{other})) {
				t.Fatalf("readers after the release: %+v", r)
			}
			if !others {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("the empty readers record stayed: %v", err)
				}
			}
		})
	}
	for _, how := range []string{"resume", "clear"} {
		t.Run("an in-process "+how+" does not inherit the admission", func(t *testing.T) {
			sw, _, link, digest := recoveredFixture(t)
			root := sw.BackupDir()
			other := liveReader(t)
			writeFableReaders(t, root, digest, os.Getpid(), other)
			runHook(t, link, "startup", hookSession, hookFable, map[string]string{recoveredFableEnv: digest})
			checkLinkTarget(t, link, paths.FableStoreDir(root))
			sessionRegistryEntry(t, hookOtherSession, "")
			if how == "resume" {
				runHook(t, link, "resume", hookOtherSession, hookFable, map[string]string{recoveredFableEnv: digest})
			} else {
				runHook(t, link, "clear", hookOtherSession, hookFable, map[string]string{recoveredFableEnv: digest})
				checkLinkTarget(t, link, paths.FableStoreDir(root))
				t.Setenv(recoveredFableEnv, digest)
				sessionStatus(t, link, hookOtherSession, hookFable, false)
			}
			if target, _ := os.Readlink(link); target == paths.FableStoreDir(root) {
				t.Fatal("the new session stayed on the reserved recovered login")
			}
			if got, err := reporting.SessionBinding(root, hookSession); err != nil || got != "fable/"+digest {
				t.Fatalf("the old session's resume identity = %q, %v", got, err)
			}
			if got, _ := reporting.SessionBinding(root, hookOtherSession); strings.HasPrefix(got, "fable/") {
				t.Fatalf("the new session inherited the recovered login: %q", got)
			}
			if r, ok := readersOf(t, root); !ok || !slices.Equal(r.PIDs, []int{other}) {
				t.Fatalf("readers after the move off: %+v", r)
			}
		})
	}
}

func TestFableSessionWaitsOutsideTheStore(t *testing.T) {
	parkedFixture := func(t *testing.T) (*core.Switcher, map[string]string, string) {
		sw, own, link, _ := recoveredFixture(t)
		if err := sw.SetFableAllocationParked(true); err != nil {
			t.Fatal(err)
		}
		return sw, own, link
	}
	t.Run("waits at the hook and the status line", func(t *testing.T) {
		_, own, link := parkedFixture(t)
		if line := runHook(t, link, "startup", hookSession, hookFable, nil); !strings.Contains(line, "reserved") {
			t.Fatalf("the hook's log line: %q", line)
		}
		if line := sessionStatus(t, link, hookSession, hookFable, false); !strings.Contains(line, "reserved") {
			t.Fatalf("status line: %q", line)
		}
		checkLinkTarget(t, link, own["4"])
	})
	t.Run("an approved wait on the own login is asked once", func(t *testing.T) {
		sw, own, link := parkedFixture(t)
		setRecord(t, sw, "4", store.ModelsKey, []string{"opus"})
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookFable, nil) }, func(question, _ string) bool {
			if !strings.Contains(question, "own login") {
				t.Errorf("question %q", question)
			}
			return true
		})
		for range 2 {
			if line := sessionStatus(t, link, hookSession, hookFable, false); !strings.Contains(line, "reserved") {
				t.Fatalf("status line: %q", line)
			}
		}
		checkLinkTarget(t, link, own["4"])
		if asked := len(b.requests()); asked != 1 {
			t.Fatalf("questions = %d, want 1", asked)
		}
	})
	t.Run("the start's approved answer holds", func(t *testing.T) {
		sw, own, link := parkedFixture(t)
		setRecord(t, sw, "4", store.ModelsKey, []string{"opus"})
		claim := startAnswerOf(t, sw, link, hookFable)
		b := installAllocationBroker(t)
		runHook(t, link, "startup", hookSession, hookFable, map[string]string{startAnswerEnv: claim})
		sessionStatus(t, link, hookSession, hookFable, false)
		checkLinkTarget(t, link, own["4"])
		if asked := len(b.requests()); asked != 0 {
			t.Fatalf("questions = %d, want none", asked)
		}
	})
	t.Run("a declined wait is not asked again", func(t *testing.T) {
		sw, own, link := parkedFixture(t)
		setRecord(t, sw, "4", store.ModelsKey, []string{"opus"})
		b := installAllocationBroker(t)
		b.decide(t, func() string { return runHook(t, link, "startup", hookSession, hookFable, nil) }, func(string, string) bool { return false })
		for range 2 {
			sessionStatus(t, link, hookSession, hookFable, false)
		}
		checkLinkTarget(t, link, own["4"])
		if asked := len(b.requests()); asked != 1 {
			t.Fatalf("questions = %d, want 1", asked)
		}
	})
	t.Run("the store is free again", func(t *testing.T) {
		sw, _, link := parkedFixture(t)
		runHook(t, link, "startup", hookSession, hookFable, nil)
		if err := sw.SetFableAllocationParked(false); err != nil {
			t.Fatal(err)
		}
		sessionStatus(t, link, hookSession, hookFable, false)
		checkLinkTarget(t, link, paths.FableStoreDir(sw.BackupDir()))
	})
	t.Run("an Opus resume drops the recovered binding", func(t *testing.T) {
		sw, _, link, digest := recoveredFixture(t)
		root := sw.BackupDir()
		writeRecords(t, root, map[string]string{hookSession: fmt.Sprintf(`{"family":"fable","seenAt":1,"store":"fable","binding":"fable/%s"}`, digest)})
		runHook(t, link, "resume", hookSession, hookOpus, nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if got, err := reporting.SessionBinding(root, hookSession); err != nil || got != "" {
			t.Fatalf("binding after an Opus resume = %q, %v", got, err)
		}
	})
}
