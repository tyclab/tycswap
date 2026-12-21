//go:build linux

// Tests that a Mythos start opens while every Mythos login is at its limit:
// on a start login when one is ready, else on the login it would use.
package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tyclab/tycswap/internal/store"
)

const noRoomReason = "no available Mythos login has quota for mythos; Account-3 returns Nov 26 08:15"

func TestMythosStartWithoutQuotaOpensOnAStartLogin(t *testing.T) {
	const notice = "tycswap start: Starting on start login Account-2, which is at its limit: " + noRoomReason +
		"; Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4.\n"
	resume := []string{"--resume", startLoginSession, "--model", fixtureMythosModel}
	for _, tc := range []struct {
		name, source     string
		args, want       []string
		queued, recorded bool
	}{
		{"new session", "startup", []string{"--mythos"}, []string{"--model", fixtureMythosModel}, false, false},
		{"queued", "startup", nil, []string{"--model", fixtureMythosModel}, true, false},
		{"resume", "resume", append([]string{"--", "claude"}, resume...), resume, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, child, _ := noMythosRoom(t)
			spent := store.MythosLoginDir(sw.BackupDir(), fableEmail("2"), "")
			if tc.recorded {
				recordedMythosSession(t, store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), ""))
			}
			if tc.queued {
				expectStartCode(t, 0, "--next", "mythos")
			}
			msg := expectStartCode(t, 23, tc.args...)
			if msg != notice || !loggedStart(t, sw, notice) {
				t.Fatalf("notice %q, logged %t; want %q", msg, loggedStart(t, sw, notice), notice)
			}
			if child.execs != 1 || !slices.Equal(child.args[1:], tc.want) {
				t.Fatalf("%d launches with %q; want one with %q", child.execs, child.args, tc.want)
			}
			link := assertNativeStore(t, child.env, spent)
			if got, err := store.NextStartModel(sw.BackupDir()); err != nil || got != "" {
				t.Fatalf("next start after the launch = %q, %v", got, err)
			}
			// Its hook finds no login with room and leaves it where it opened.
			sessionStartHook(t, child, link, tc.source, startLoginSession, fixtureMythosModel)
			requireLinkTarget(t, link, spent)
		})
	}
}

func TestMythosStartWithoutQuotaAndWithoutAStartLogin(t *testing.T) {
	sw, child, set := noMythosRoom(t)
	for _, num := range []string{"1", "2", "4"} {
		set(num, "startLogin", false)
	}
	selected := store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), "")
	const notice = "tycswap start: Starting on Account-3's Mythos login, which is at its limit: " + noRoomReason +
		"; Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4.\n"
	if msg := expectStartCode(t, 23, "--mythos"); msg != notice || child.execs != 1 {
		t.Fatalf("notice %q, %d launches; want %q", msg, child.execs, notice)
	}
	assertNativeStore(t, child.env, selected)
}

// A launch without a link stays on the resumed session's recorded login.
func TestMythosResumeWithoutQuotaAndWithoutALink(t *testing.T) {
	sw, child, _ := noMythosRoom(t)
	recorded := store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), "")
	recordedMythosSession(t, recorded)
	links := filepath.Join(sw.BackupDir(), "links")
	if err := os.Chmod(links, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(links, 0700) })
	resume := []string{"claude", "--resume", startLoginSession, "--model", fixtureMythosModel}
	msg := expectStartCode(t, 23, append([]string{"--"}, resume...)...)
	const notice = "tycswap start: Starting on Account-3's Mythos login, which is at its limit: " + noRoomReason + ".\n"
	if !slices.Equal(child.args, resume) || msg[len(msg)-len(notice):] != notice {
		t.Fatalf("launched %q with %q; want %q ending in %q", child.args, msg, resume, notice)
	}
	if got := envValue(child.env, secureStorageEnv); got != recorded {
		t.Fatalf("login %q; want the recorded %q", got, recorded)
	}
}

func TestMythosStartIsStillRefusedWithoutALogin(t *testing.T) {
	sw, child, dir := menuStartFixture(t)
	expectStartCode(t, 23, "--mythos")
	assertNativeStore(t, child.env, dir)
	setRecord(t, sw, "3", "disabled", true)
	expectStartCode(t, 1, "--mythos")
	if child.execs != 1 {
		t.Fatal("disabled account launched")
	}
}

// A start that opens on a Mythos login at its limit whose account is
// allocated away from Mythos asks first, and says that cached usage shows no
// remaining Mythos quota, as the shared login's question does.
func TestSpentMythosStartAsksWithTheExhaustedWording(t *testing.T) {
	for _, use := range []bool{false, true} {
		t.Run(map[bool]string{false: "Wait", true: "Use this time"}[use], func(t *testing.T) {
			sw, child, set := noMythosRoom(t)
			set("2", store.ModelsKey, []string{"opus"})
			set("3", store.ModelsKey, []string{"opus"})
			cwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			saved := askPlacement
			t.Cleanup(func() { askPlacement = saved })
			var questions []string
			askPlacement = func(_ ioStreams, question, _ string, _ bool) (bool, error) {
				questions = append(questions, question)
				return use, nil
			}
			want := []string{"Open this Mythos session in " + filepath.Base(cwd) + " on acct3@example.com’s login? It is allocated to opus. Cached usage shows no remaining Mythos quota."}
			if !use {
				const refusal = "tycswap start: Mythos start deferred. Start again when an eligible placement is available\n"
				if msg := expectStartCode(t, 1, "--mythos"); msg != refusal || child.execs != 0 || !slices.Equal(questions, want) {
					t.Fatalf("questions %q, notice %q, %d launches; want %q, %q and none", questions, msg, child.execs, want, refusal)
				}
				return
			}
			const notice = "tycswap start: Starting on Account-3's Mythos login, which is at its limit: " + noRoomReason +
				"; Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4.\n"
			if msg := expectStartCode(t, 23, "--mythos"); msg != notice || child.execs != 1 || !slices.Equal(questions, want) {
				t.Fatalf("questions %q, notice %q, %d launches; want %q, %q and one", questions, msg, child.execs, want, notice)
			}
			assertNativeStore(t, child.env, store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), ""))
		})
	}
}
