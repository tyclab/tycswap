//go:build linux

package lifecycle

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

const (
	sessionOne = "11111111-1111-4111-8111-111111111111"
	sessionTwo = "22222222-2222-4222-8222-222222222222"
)

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// launched is a live process with a launch link on target, as a session is
// before its first hook has recorded it.
func launched(t *testing.T, s *store.Store, target string) (pid int, link string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "cat")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
	pid = cmd.Process.Pid
	start, ok := procdetect.ProcStartTime(pid)
	if !ok {
		t.Fatal("cannot read the process's start time")
	}
	link = filepath.Join(s.BackupDir(), "links", fmt.Sprintf("%d-%s-%032x", pid, fmt.Sprint(start), pid))
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return pid, link
}

// registered enters a live process into the default profile's session list.
func registered(t *testing.T, s *store.Store, pid int, id string) {
	t.Helper()
	put(t, filepath.Join(s.DefaultProfileDir(), "sessions", fmt.Sprintf("%d.json", pid)), fmt.Sprintf(`{"pid":%d,"sessionId":%q,"cwd":"/work"}`, pid, id))
}

// running is a session of model that runs and is recorded on target.
func running(t *testing.T, s *store.Store, id, model, target string) (pid int, link string) {
	t.Helper()
	pid, link = launched(t, s, target)
	registered(t, s, pid, id)
	scope, err := reporting.SessionTargetScope(s.BackupDir(), target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reporting.BindSessionLink(s.BackupDir(), id, link, model, scope, reporting.SessionBindOptions{}, s.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	return pid, link
}

func mythosDir(t *testing.T, s *store.Store, email string) string {
	t.Helper()
	dir := store.MythosLoginDir(s.BackupDir(), email, "")
	put(t, filepath.Join(dir, ".credentials.json"), planCreds("at-mythos", "rt-mythos", "max"))
	return dir
}

// configNames makes ~/.claude.json name another account than the live login's,
// as a Fable session does.
func configNames(t *testing.T, s *store.Store, email string) {
	t.Helper()
	put(t, filepath.Join(s.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"`+email+`","organizationUuid":""}}`)
}

type removalCase struct {
	name, fable, num string
	arrange          func(t *testing.T, s *store.Store) (want []string)
}

func removalsInUse() []removalCase {
	process := func(pid int) string { return fmt.Sprintf("process %d", pid) }
	fable := func(s *store.Store) string { return paths.FableStoreDir(s.BackupDir()) }
	return []removalCase{
		{"a session on the Mythos login", "1", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, "b@example.com"))
			return []string{"its Mythos login by session " + sessionOne}
		}},
		{"a launch on the Mythos login without a session record", "1", "2", func(t *testing.T, s *store.Store) []string {
			pid, _ := launched(t, s, mythosDir(t, s, "b@example.com"))
			return []string{"its Mythos login by " + process(pid)}
		}},
		{"a session on the Fable store", "2", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "fable", fable(s))
			return []string{"the Fable store, which is on it, by session " + sessionOne}
		}},
		{"a session on the Fable store that wrote its account into the config", "2", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "fable", fable(s))
			configNames(t, s, "b@example.com")
			return []string{"the Fable store, which is on it, by session " + sessionOne}
		}},
		{"a launch on the Fable store that no session list has yet", "2", "2", func(t *testing.T, s *store.Store) []string {
			pid, _ := launched(t, s, fable(s))
			return []string{"the Fable store, which is on it, by " + process(pid)}
		}},
		{"a reader of a recovered Fable store", "2", "2", func(t *testing.T, s *store.Store) []string {
			pid, link := launched(t, s, fable(s))
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(paths.FableScopeDir(s.BackupDir()), "recovered-readers.json"),
				fmt.Sprintf(`{"identity":%q,"pids":[%d]}`, store.AccountIdentityDigest("b@example.com", ""), pid))
			return []string{"the Fable store, which is on it, by " + process(pid)}
		}},
		{"a process without a session record beside the Fable store", "2", "2", func(t *testing.T, s *store.Store) []string {
			pid, link := launched(t, s, fable(s))
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(s.DefaultProfileDir(), "ide", "41000.lock"), fmt.Sprintf(`{"pid":%d}`, pid))
			return []string{"the Fable store, which is on it, by " + process(pid)}
		}},
		{"a session on the default login", "", "1", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			return []string{"the default login by session " + sessionOne}
		}},
		{"a session on the default login while the config names another account", "2", "1", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			configNames(t, s, "b@example.com")
			return []string{"the default login by session " + sessionOne}
		}},
		{"sessions on two of its logins", "2", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, "b@example.com"))
			running(t, s, sessionTwo, "fable", fable(s))
			return []string{"the Fable store, which is on it, by session " + sessionTwo, "its Mythos login by session " + sessionOne}
		}},
	}
}

// remove refuses while a session uses one of the account's logins, names each
// login and session, and changes nothing: before the question, and again after
// it for one that comes up while the question is open.
func TestRemoveRefusesWhileALoginIsInUse(t *testing.T) {
	emails := map[string]string{"1": "a@example.com", "2": "b@example.com"}
	check := func(t *testing.T, s *store.Store, num string, want []string, err error) {
		t.Helper()
		if errKind(err) != "SessionError" {
			t.Fatalf("RemoveAccount = %v (%s), want a SessionError", err, errKind(err))
		}
		for _, w := range append(want, "Account-"+num+" ("+emails[num]+") is in use", "Nothing was removed", "--remove-account") {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("refusal %q does not say %q", err, w)
			}
		}
	}
	for _, tc := range removalsInUse() {
		t.Run(tc.name, func(t *testing.T) {
			s := withFableLogins(t, tc.fable)
			want := tc.arrange(t, s)
			links := linkTargets(t, s)
			before := everyFile(t, s)
			asked := &countingPrompter{}
			withPrompter(t, asked)
			check(t, s, tc.num, want, RemoveAccount(s, tc.num, false))
			if asked.calls != 0 {
				t.Error("the question was asked before the refusal")
			}
			sameFiles(t, "the refused remove", before, everyFile(t, s))
			sameFiles(t, "the refused remove", links, linkTargets(t, s))
		})
		t.Run(tc.name+", after the question", func(t *testing.T) {
			s := withFableLogins(t, tc.fable)
			var want []string
			var before, links map[string]string
			withPrompter(t, &racingPrompter{t: t, s: s, commit: func() {
				want = tc.arrange(t, s)
				before, links = everyFile(t, s), linkTargets(t, s)
			}})
			check(t, s, tc.num, want, RemoveAccount(s, tc.num, false))
			sameFiles(t, "the refused remove", before, everyFile(t, s))
			sameFiles(t, "the refused remove", links, linkTargets(t, s))
		})
	}
}

func linkTargets(t *testing.T, s *store.Store) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(s.BackupDir(), "links"))
	for _, e := range entries {
		p := filepath.Join(s.BackupDir(), "links", e.Name())
		target, err := os.Readlink(p)
		if err != nil {
			t.Fatal(err)
		}
		out[p] = target
	}
	return out
}

// Sessions on other accounts' logins stop no removal, and neither does a
// Mythos login in use that no session runs on.
func TestRemoveIgnoresSessionsOnOtherLogins(t *testing.T) {
	s := withFableLogins(t, "1")
	other, own := mythosDir(t, s, "c@example.com"), mythosDir(t, s, "b@example.com")
	running(t, s, sessionOne, "mythos", other)
	running(t, s, sessionTwo, "fable", paths.FableStoreDir(s.BackupDir()))
	running(t, s, "33333333-3333-4333-8333-333333333333", "opus", s.DefaultProfileDir())
	if err := store.SelectMythosLogin(s.BackupDir(), own); err != nil {
		t.Fatal(err)
	}
	if err := RemoveAccount(s, "2", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := recordAt(readSeq(t, s), "2"); ok {
		t.Error("Account-2 is still in the roster")
	}
	for _, p := range []string{fableFile(s, "2", "b@example.com"), filepath.Join(own, ".credentials.json")} {
		if exists(p) {
			t.Errorf("%s survived the remove", p)
		}
	}
	if creds, _ := s.ReadAccountCredentials("2", "b@example.com"); creds != "" {
		t.Error("the saved default login survived the remove")
	}
	if digest, err := store.SelectedMythosDigest(s.BackupDir()); err != nil || digest != "" {
		t.Errorf("Mythos login in use %q, %v, want none", digest, err)
	}
}

// A session on the Fable store uses no default login, and a reader that has
// ended uses no Fable store.
func TestRemoveCountsOnlyWhatUsesTheLogin(t *testing.T) {
	t.Run("a session on another account's Fable store", func(t *testing.T) {
		s := withFableLogins(t, "2")
		running(t, s, sessionOne, "fable", paths.FableStoreDir(s.BackupDir()))
		configNames(t, s, "b@example.com")
		if err := RemoveAccount(s, "1", true); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a reader that has ended", func(t *testing.T) {
		s := withFableLogins(t, "2")
		cmd := exec.CommandContext(t.Context(), "true")
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(paths.FableScopeDir(s.BackupDir()), "recovered-readers.json"),
			fmt.Sprintf(`{"identity":%q,"pids":[%d]}`, store.AccountIdentityDigest("b@example.com", ""), cmd.Process.Pid))
		if err := RemoveAccount(s, "2", true); err != nil {
			t.Fatal(err)
		}
	})
}

// The refusal is remove's own: move, swap and an add into the slot go on under
// a session on the account's Mythos login, and that login stays.
func TestAMythosSessionStopsNoOtherSlotChange(t *testing.T) {
	for name, act := range map[string]func(s *store.Store) error{
		"move": func(s *store.Store) error { _, _, _, err := MoveAccount(s, "2", "7"); return err },
		"swap": func(s *store.Store) error { _, _, err := SwapAccounts(s, "2", "3"); return err },
		"add --slot": func(s *store.Store) error {
			_, err := AddAccountFrom(s, loginAs(t, "b@example.com", "", planCreds("at-n", "rt-n", "max")), ip(7), true, nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "1")
			dir := mythosDir(t, s, "b@example.com")
			running(t, s, sessionOne, "mythos", dir)
			links := linkTargets(t, s)
			if err := act(s); err != nil {
				t.Fatal(err)
			}
			if !exists(filepath.Join(dir, ".credentials.json")) {
				t.Error("the Mythos login went")
			}
			sameFiles(t, name, links, linkTargets(t, s))
		})
	}
}
