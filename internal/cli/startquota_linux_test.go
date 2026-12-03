package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/store"
)

func TestAtLimitModelChoiceKeepsTheNativeConversation(t *testing.T) {
	for _, tc := range []struct {
		name             string
		args, want       []string
		queued, recorded bool
	}{
		{"new session", []string{"--mythos"}, []string{"--model", "opus"}, false, false},
		{"queued", nil, []string{"--model", "opus"}, true, false},
		{"resume", []string{"--", "claude", "--resume", startLoginSession}, []string{"--model", "opus", "--resume", startLoginSession}, false, true},
		{"explicit", []string{"--account", "2", "--", "claude", "-r", startLoginSession, "--model=" + fixtureMythosModel, "--", "--model", "literal"}, []string{"--model", "opus", "-r", startLoginSession, "--", "--model", "literal"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, child, _ := noMythosRoom(t)
			if tc.recorded {
				recordedMythosSession(t, store.MythosLoginDir(sw.BackupDir(), fableEmail("2"), ""))
			}
			if tc.queued {
				expectStartCode(t, 0, "--next", "mythos")
			}
			saved := askQuotaModel
			t.Cleanup(func() { askQuotaModel = saved })
			asked := 0
			askQuotaModel = func(_ ioStreams, question string, _ []string) (bool, error) {
				asked++
				if !strings.Contains(question, "Opus") || !strings.Contains(question, "returns") {
					t.Errorf("model question %q", question)
				}
				return true, nil
			}
			expectStartCode(t, 23, tc.args...)
			if asked != 1 || child.execs != 1 || !slices.Equal(child.args[1:], tc.want) {
				t.Fatalf("asked %d, execs %d, args %q; want %q", asked, child.execs, child.args, tc.want)
			}
			if got, err := store.NextStartModel(sw.BackupDir()); err != nil || got != "" {
				t.Fatalf("queue = %q, %v", got, err)
			}
		})
	}
}

func TestAtLimitChoiceKeepsTheOneShotOnFailure(t *testing.T) {
	for _, action := range []string{"cancel", "expired", "failed exec", "new request"} {
		t.Run(action, func(t *testing.T) {
			sw, child, set := noMythosRoom(t)
			for _, num := range []string{"2", "3", "4"} {
				set(num, "startLogin", false)
			}
			for _, num := range []string{"1", "2", "3", "4"} {
				writeMythosTestUsage(t, sw, num, 100, 100, lateMythosReset, lateMythosReset)
			}
			expectStartCode(t, 0, "--next", "mythos")
			original, err := store.ReadNextStart(sw.BackupDir())
			if err != nil {
				t.Fatal(err)
			}
			expected := original
			saved := askQuotaModel
			t.Cleanup(func() { askQuotaModel = saved })
			askQuotaModel = func(ioStreams, string, []string) (bool, error) {
				switch action {
				case "cancel":
					return false, nil
				case "expired":
					return false, errors.New("question expired")
				case "new request":
					expectStartCode(t, 0, "--next", "mythos")
					expected, err = store.ReadNextStart(sw.BackupDir())
					if err != nil || expected.ID == original.ID {
						t.Fatal("queue not rearmed")
					}
				}
				return true, nil
			}
			code := 1
			if action == "failed exec" {
				startExec = func(string, []string, []string) (int, error) { return 127, os.ErrNotExist }
				code = 127
			}
			if action == "new request" {
				code = 23
			}
			expectStartCode(t, code)
			got, err := store.ReadNextStart(sw.BackupDir())
			if err != nil || got != expected {
				t.Fatalf("request after %s = %+v, want %+v (%v)", action, got, expected, err)
			}
			if (action == "cancel" || action == "expired") && child.execs != 0 {
				t.Fatal("launched without consent")
			}
			holds := holdsIn(t, sw.StatePath())
			if action == "new request" {
				if len(holds) != 1 || envValue(child.env, startHoldEnv) == "" {
					t.Fatal("only the launched child's hold should remain")
				}
			} else if len(holds) != 0 {
				t.Fatal("an unlaunched child left a start hold")
			}
		})
	}
}

func TestAtLimitChoiceOnlyForQuota(t *testing.T) {
	sw, child, dir := menuStartFixture(t)
	saved := askQuotaModel
	t.Cleanup(func() { askQuotaModel = saved })
	askQuotaModel = func(ioStreams, string, []string) (bool, error) { t.Fatal("unexpected quota prompt"); return false, nil }
	expectStartCode(t, 23, "--mythos")
	assertNativeStore(t, child.env, dir)
	setRecord(t, sw, "3", "disabled", true)
	expectStartCode(t, 1, "--mythos")
	if child.execs != 1 {
		t.Fatal("disabled account launched")
	}
}

func TestAtLimitChoiceWithoutALinkResumesTheSameSession(t *testing.T) {
	sw, child, _ := noMythosRoom(t)
	recordedMythosSession(t, store.MythosLoginDir(sw.BackupDir(), fableEmail("2"), ""))
	links := filepath.Join(sw.BackupDir(), "links")
	if err := os.Chmod(links, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(links, 0700) })
	saved := askQuotaModel
	t.Cleanup(func() { askQuotaModel = saved })
	askQuotaModel = func(ioStreams, string, []string) (bool, error) { return true, nil }
	expectStartCode(t, 23, "--", "claude", "--resume", startLoginSession)
	if !slices.Equal(child.args, []string{"claude", "--model", "opus", "--resume", startLoginSession}) {
		t.Fatalf("direct args = %q", child.args)
	}
}
