//go:build linux

// Tests for what the SessionStart hook does where it cannot place a session.
package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// start --started prints nothing and exits 0 whatever happens.
func TestStartedNeverFails(t *testing.T) {
	for _, linked := range []bool{false, true} {
		t.Run(fmt.Sprintf("store missing, linked session %t", linked), func(t *testing.T) {
			cleanHome(t)
			root := paths.GetBackupRoot()
			if linked {
				// The store went away under a launch that still names its link.
				token, _, _ := liveToken(t)
				t.Setenv(secureStorageEnv, filepath.Join(root, "links", token))
			}
			input := fmt.Sprintf(`{"source":"startup","session_id":%q,"model":%q}`, hookSession, hookOpus)
			if code, out, errb := runCodex(t, input, "start", "--started"); code != 0 || out != "" || errb != "" {
				t.Fatalf("code=%d out=%q err=%q", code, out, errb)
			}
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("the hook created the store: %v", err)
			}
		})
	}
	t.Run("the follow-up run panics", func(t *testing.T) {
		sw, own := hookFixture(t, fableTickFixture{usage: map[string][3]float64{"1": {100, 100, 100}, "2": {5, 5, 5}, "3": {10, 10, 10}, "4": {60, 60, 60}}})
		link := launchOn(t, sw, own["4"])
		previous := defaultSessionPolicy
		defaultSessionPolicy = func(*store.Store, settings.AutoSwitchSettings, time.Time) reporting.PolicyResult {
			panic("policy unreadable")
		}
		t.Cleanup(func() { defaultSessionPolicy = previous })
		// runHook checks the exit code and that nothing is printed.
		log := runHook(t, link, "startup", hookSession, hookOpus, nil)
		checkLinkTarget(t, link, sw.DefaultProfileDir())
		if live := liveSlot(sw); live != "1" {
			t.Fatalf("the failed run moved the default login to Account-%s", live)
		}
		if !strings.Contains(log, "WARNING - start --started: policy unreadable") {
			t.Fatalf("the panic is not logged: %q", log)
		}
		if !regexp.MustCompile(`INFO - start --started: session ` + hookSession[:8] + `, .*; done`).MatchString(log) {
			t.Fatalf("the hook's own line is missing after the panic: %q", log)
		}
	})
}

// hookPlacingUntilSignalled is the child of the test below: the hook of an
// Opus session whose placement waits for the client's refresh lock. It says
// "placing" once that wait has run for a while.
func hookPlacingUntilSignalled() int {
	installSigint(ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr})
	dropFableStoreEnv()
	go func() {
		for {
			if h := currentHook.Load(); h != nil {
				h.mu.Lock()
				waiting := h.phase == "placement" && time.Since(h.since) > 300*time.Millisecond
				h.mu.Unlock()
				if waiting {
					fmt.Fprintln(os.Stdout, "placing")
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	startStarted(strings.NewReader(fmt.Sprintf(`{"source":"startup","session_id":%q,"model":%q}`, tracedSession, hookOpus)))
	return awaitExit(0)
}

// A hook ended while its placement waits writes its line with the wait so far.
func TestHookWaitingInItsPlacementLeavesItsLineOnSIGTERM(t *testing.T) {
	sw, own := hookFixture(t, fableTickFixture{usage: hookUsage})
	link := launchOn(t, sw, own["4"])
	holdElsewhere(t, func() (func(), error) {
		lock, err := cclock.AcquireOAuthRefresh(own["4"], time.Second)
		if err != nil {
			return nil, err
		}
		return lock.Release, nil
	})
	t.Setenv(secureStorageEnv, link)
	signalledChild(t, "hook-placing", func(r *bufio.Reader) bool {
		line, err := r.ReadString('\n')
		return err == nil && strings.TrimSpace(line) == "placing"
	})
	want := regexp.MustCompile(`INFO - start --started: session ` + tracedSession[:8] + `, family opus; waited 0\.0s for the tick, (0\.[1-9]|[1-9]\d*\.\d)s for the placement; ended by terminated`)
	if log := readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log")); !want.MatchString(log) {
		t.Errorf("log lacks %s:\n%s", want, log)
	}
	checkLinkTarget(t, link, own["4"])
}
