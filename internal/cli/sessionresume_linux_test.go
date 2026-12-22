//go:build linux

package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

func TestResumeWhileTheOtherTerminalIsOpen(t *testing.T) {
	const oldLoginEnv = "TYCSWAP_TEST_LIVE_RESUME_LOGIN"
	if dir := os.Getenv(oldLoginEnv); dir != "" {
		root := paths.GetBackupRoot()
		link, err := reporting.CreateSessionLink(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		sessionRegistryEntry(t, startLoginSession, "")
		if _, err := reporting.BindSessionLink(root, startLoginSession, link, mythosFamily, "mythos/"+filepath.Base(dir), reporting.SessionBindOptions{}, time.Now()); err != nil {
			t.Fatal(err)
		}
		fmt.Println(link)
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	for _, route := range []string{"resume hook", "registry catches up after hook"} {
		t.Run(route, func(t *testing.T) {
			sw, rec, spent, room := mythosStartLoginFixture(t, false)
			root := sw.BackupDir()
			old := exec.Command(os.Args[0], "-test.run=^TestResumeWhileTheOtherTerminalIsOpen$")
			old.Env = append(os.Environ(), oldLoginEnv+"="+spent)
			old.Stderr = os.Stderr
			input, err := old.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			output, err := old.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := old.Start(); err != nil {
				t.Fatal(err)
			}
			stop := func() {
				if old.ProcessState == nil {
					input.Close()
					if err := old.Wait(); err != nil {
						t.Errorf("old terminal: %v", err)
					}
				}
			}
			t.Cleanup(stop)
			line, err := bufio.NewReader(output).ReadString('\n')
			if err != nil {
				t.Fatalf("old terminal: %q, %v", line, err)
			}
			oldLink := strings.TrimSpace(line)
			rec.env = nil
			link := launchOn(t, sw, spent)
			if route == "resume hook" {
				sessionRegistryEntry(t, startLoginSession, "")
			}
			sessionStartHook(t, rec, link, "resume", startLoginSession, fixtureMythosModel)
			if route != "resume hook" {
				requireLinkTarget(t, link, spent)
				sessionRegistryEntry(t, startLoginSession, "")
				if line := sessionStatus(t, link, startLoginSession, fixtureMythosModel, false); line != "" {
					t.Fatal(line)
				}
			}
			requireLinkTarget(t, link, room)
			sessionStartHook(t, rec, oldLink, "resume", startLoginSession, fixtureMythosModel)
			if line := sessionStatus(t, oldLink, startLoginSession, fixtureMythosModel, false); !strings.Contains(line, "another terminal") {
				t.Fatalf("displaced copy's status: %q", line)
			}
			requireLinkTarget(t, oldLink, spent)
			requireLinkTarget(t, link, room)
			stores := reporting.SessionProcessStores(root)
			for pid, login := range map[int]string{old.Process.Pid: spent, os.Getpid(): room} {
				if scope, _, found := stores(startLoginSession, pid); !found || scope != "mythos/"+filepath.Base(login) {
					t.Fatalf("process %d uses %q (found %v), want %s", pid, scope, found, login)
				}
			}
			policy := reporting.DefaultSessionPolicyResult(sw.Store, settings.Default(), sw.Clk.Now())
			data, err := sw.ReadSequence()
			if err != nil {
				t.Fatal(err)
			}
			for _, login := range []string{spent, room} {
				if num := mythosLoginAccount(sw.Store, data, filepath.Base(login)); num == "" || policy.ReservedRank(num) != autoswitch.RankMythos {
					t.Fatalf("Account-%q of the occupied login %s ranks %d, want %d", num, login, policy.ReservedRank(num), autoswitch.RankMythos)
				}
			}
			if saved, ok, err := reporting.LookupSessionLink(root, startLoginSession); err != nil || !ok || saved.Token != filepath.Base(link) {
				t.Fatalf("resume owner: %+v, %v", saved, err)
			}
			rewriteLegacySessionModels(t, root)
			if line := sessionStatus(t, oldLink, startLoginSession, fixtureMythosModel, false); !strings.Contains(line, "another terminal") {
				t.Fatalf("older writer revived the displaced copy: %q", line)
			}
			if code, _, msg := runCodex(t, "", "use", "mythos", "--session", startLoginSession); code != 0 {
				t.Fatalf("outside use after older writer: %d %s", code, msg)
			}
			requireLinkTarget(t, oldLink, spent)
			requireLinkTarget(t, link, room)
			if route == "resume hook" {
				const cleared = "11111111-2222-4333-8444-000000000121"
				sessionRegistryEntry(t, cleared, "")
				if line := sessionStatus(t, link, cleared, fixtureMythosModel, false); line != "" {
					t.Fatalf("status after /clear: %q", line)
				}
				if saved, ok, err := reporting.LookupSessionLink(root, cleared); err != nil || !ok || saved.Token != filepath.Base(link) {
					t.Fatalf("owner after /clear: %+v, %v", saved, err)
				}
				if line := sessionStatus(t, oldLink, startLoginSession, fixtureMythosModel, false); !strings.Contains(line, "another terminal") {
					t.Fatalf("displaced copy reclaimed the session after /clear: %q", line)
				}
			}
			stop()
			if err := reporting.PruneSessionLinks(root); err != nil {
				t.Fatal(err)
			}
			requireLinkTarget(t, link, room)
			if _, err := os.Lstat(oldLink); !os.IsNotExist(err) {
				t.Fatalf("exited copy's link survived pruning: %v", err)
			}
		})
	}
}

func TestPickerResumeRecoversTheSessionsMythosLogin(t *testing.T) {
	const id = "40124a8b-9862-4a4d-a541-339b87cdbe96"
	if dir := os.Getenv("TYCSWAP_TEST_PREVIOUS_MYTHOS"); dir != "" {
		root := paths.GetBackupRoot()
		link, err := reporting.CreateSessionLink(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reporting.BindSessionLink(root, id, link, "mythos", "mythos/"+filepath.Base(dir), reporting.SessionBindOptions{}, time.Now()); err != nil {
			t.Fatal(err)
		}
		placedLink(t, id, link)
		return
	}
	for _, reason := range []string{"eligible", "at limit", "disabled", "allocation declined", "disabled during approval"} {
		t.Run(reason, func(t *testing.T) {
			spent := 60.0
			if reason == "at limit" {
				spent = 100
			}
			sw, saved, selected := mythosTickFixture(t, spent, 5, true)
			// Account-3's model list offers Mythos: the start comes up on its
			// own login; Account-2 serves Mythos by its force alone.
			recordModelList(t, sw, "2", listFable)
			recordModelList(t, sw, "3", listBoth)
			root := sw.BackupDir()
			if err := store.SeedMythosSelection(root, selected, sw.Clk.Now()); err != nil {
				t.Fatal(err)
			}
			child := exec.Command(os.Args[0], "-test.run=^TestPickerResumeRecoversTheSessionsMythosLogin$")
			child.Env = append(os.Environ(), "TYCSWAP_TEST_PREVIOUS_MYTHOS="+saved)
			if out, err := child.CombinedOutput(); err != nil {
				t.Fatalf("previous session: %s %v", out, err)
			}
			if reason == "disabled" {
				if err := sw.SetAccountDisabled("2", true); err != nil {
					t.Fatal(err)
				}
			}
			ask := reason == "allocation declined" || reason == "disabled during approval"
			if ask {
				setRecord(t, sw, "2", store.ModelsKey, []string{"opus"})
			}
			oldResolve, oldExec, oldAsk := startResolve, startExec, askPlacement
			t.Cleanup(func() { startResolve, startExec, askPlacement = oldResolve, oldExec, oldAsk })
			var link string
			startResolve = func(string) (string, error) { return "/fixture/claude", nil }
			startExec = func(_ string, _ []string, env []string) (int, error) {
				link = assertNativeStore(t, env, selected)
				return 23, nil
			}

			if code, _, msg := runCodex(t, "", "start", "--", "claude", "--model", "mythos", "--resume"); code != 23 {
				t.Fatalf("picker: %d %s", code, msg)
			}
			t.Setenv(secureStorageEnv, link)
			hook := func() string {
				code, out, msg := runCodex(t, `{"source":"resume","session_id":"`+id+`","model":"mythos"}`, "start", "--started")
				if code != 0 || out != "" || msg != "" {
					t.Errorf("resume hook: %d %q %q", code, out, msg)
				}
				return out
			}
			if ask {
				b := installAllocationBroker(t)
				b.decide(t, hook, func(q, _ string) bool {
					if !strings.Contains(q, "opus") {
						t.Fatalf("unexpected question %q", q)
					}
					if reason == "disabled during approval" {
						if err := sw.SetAccountDisabled("2", true); err != nil {
							t.Fatal(err)
						}
						return true
					}
					return false
				})
			} else {
				hook()
			}
			want := selected
			if reason == "eligible" {
				want = saved
			}
			requireLinkTarget(t, link, want)
			if current, err := store.SelectedMythosDigest(root); err != nil || current != filepath.Base(selected) {
				t.Fatalf("resuming switched the global selection: %q %v", current, err)
			}
		})
	}
}
