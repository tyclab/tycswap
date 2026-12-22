//go:build linux

package lifecycle

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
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

// configUnreadable leaves ~/.claude.json as a write that broke off does.
func configUnreadable(t *testing.T, s *store.Store) {
	t.Helper()
	put(t, filepath.Join(s.Home, ".claude.json"), "{")
}

// recordedOnly is a session whose record names scope and that has no link.
func recordedOnly(t *testing.T, s *store.Store, id, model, scope string) (pid int) {
	t.Helper()
	pid = unlinked(t, s)
	registered(t, s, pid, id)
	if _, err := reporting.RecordDefaultSessionModel(s.BackupDir(), id, model, scope, s.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	return pid
}

// unlinked is a live process without a launch link.
func unlinked(t *testing.T, s *store.Store) (pid int) {
	t.Helper()
	pid, link := launched(t, s, s.DefaultProfileDir())
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	return pid
}

func ideLock(t *testing.T, s *store.Store, pid int) {
	t.Helper()
	put(t, filepath.Join(s.DefaultProfileDir(), "ide", "41000.lock"), fmt.Sprintf(`{"pid":%d}`, pid))
}

type removalCase struct {
	name, fable, num string
	arrange          func(t *testing.T, s *store.Store) (want []string)
}

func removalsInUse() []removalCase {
	const (
		switchDefault = "First switch the default login to another account (tycswap switch N) or end what uses it."
		switchFable   = "First switch the Fable store to another account (tycswap switch --store fable N) or end what uses it."
		endMythos     = "First end the sessions on its Mythos login or move them (tycswap use)."
	)
	process := func(pid int) string { return fmt.Sprintf("process %d.", pid) }
	unsure := func(pid int) string {
		return fmt.Sprintf("process %d, which has no session record and may use it.", pid)
	}
	fable := func(s *store.Store) string { return paths.FableStoreDir(s.BackupDir()) }
	return []removalCase{
		{"a session on the Mythos login", "1", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, "b@example.com"))
			return []string{"its Mythos login by session " + sessionOne, endMythos}
		}},
		{"a session whose record names the Mythos login and that has no link", "1", "2", func(t *testing.T, s *store.Store) []string {
			recordedOnly(t, s, sessionOne, "mythos", "mythos/"+filepath.Base(mythosDir(t, s, "b@example.com")))
			return []string{"its Mythos login by session " + sessionOne}
		}},
		{"a launch on the Mythos login without a session record", "1", "2", func(t *testing.T, s *store.Store) []string {
			pid, _ := launched(t, s, mythosDir(t, s, "b@example.com"))
			return []string{"its Mythos login by " + process(pid)}
		}},
		{"a session on the Fable store", "2", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "fable", fable(s))
			return []string{"the Fable store, which is on it, by session " + sessionOne, switchFable}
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
			pid := unlinked(t, s)
			put(t, filepath.Join(paths.FableScopeDir(s.BackupDir()), "recovered-readers.json"),
				fmt.Sprintf(`{"identity":%q,"pids":[%d]}`, store.AccountIdentityDigest("b@example.com", ""), pid))
			return []string{"the Fable store, which is on it, by " + process(pid)}
		}},
		{"a process without a session record beside the Fable store", "2", "2", func(t *testing.T, s *store.Store) []string {
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []string{"the Fable store, which is on it, by " + unsure(pid)}
		}},
		{"a process without a session record on the default login", "2", "1", func(t *testing.T, s *store.Store) []string {
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []string{"the default login by " + unsure(pid)}
		}},
		{"a registered launch on the Fable store without a session record", "2", "2", func(t *testing.T, s *store.Store) []string {
			pid, _ := launched(t, s, fable(s))
			registered(t, s, pid, sessionOne)
			return []string{"the Fable store, which is on it, by session " + sessionOne + "."}
		}},
		{"a launch on the default login that no session list has yet", "2", "1", func(t *testing.T, s *store.Store) []string {
			pid, _ := launched(t, s, s.DefaultProfileDir())
			return []string{"the default login by " + process(pid)}
		}},
		{"a session on the default login", "", "1", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			return []string{"the default login by session " + sessionOne, switchDefault}
		}},
		{"a session recorded on the default login that has no link", "2", "1", func(t *testing.T, s *store.Store) []string {
			recordedOnly(t, s, sessionOne, "opus", "")
			return []string{"the default login by session " + sessionOne + "."}
		}},
		{"a session recorded on the Fable store that has no link", "2", "2", func(t *testing.T, s *store.Store) []string {
			recordedOnly(t, s, sessionOne, "fable", "fable")
			return []string{"the Fable store, which is on it, by session " + sessionOne + "."}
		}},
		{"a session on the default login while the config names another account", "2", "1", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			configNames(t, s, "b@example.com")
			return []string{"the default login by session " + sessionOne}
		}},
		{"a client that outlives its session on the Mythos login, the config names the account", "1", "2", func(t *testing.T, s *store.Store) []string {
			mythosDir(t, s, "b@example.com")
			configNames(t, s, "b@example.com")
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []string{"is in use: its Mythos login by " + unsure(pid), endMythos}
		}},
		{"a client that outlives its session on the Mythos login, the config is unreadable", "1", "2", func(t *testing.T, s *store.Store) []string {
			mythosDir(t, s, "b@example.com")
			configUnreadable(t, s)
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []string{"is in use: its Mythos login by " + unsure(pid)}
		}},
		{"a session on a default login that nothing identifies, the config names the account", "1", "2", func(t *testing.T, s *store.Store) []string {
			rotated(t, s)
			configNames(t, s, "b@example.com")
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			return []string{"the default login, whose owner is not known, by session " + sessionOne + ".", switchDefault}
		}},
		{"a session on a default login that nothing identifies, no account is active", "1", "2", func(t *testing.T, s *store.Store) []string {
			rotated(t, s)
			noneActive(t, s)
			configNames(t, s, "b@example.com")
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			return []string{"the default login, whose owner is not known, by session " + sessionOne}
		}},
		{"sessions on two of its logins", "2", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, "b@example.com"))
			running(t, s, sessionTwo, "fable", fable(s))
			return []string{"the Fable store, which is on it, by session " + sessionTwo, "its Mythos login by session " + sessionOne,
				strings.TrimSuffix(switchFable, ".") + "; " + strings.TrimPrefix(endMythos, "First ")}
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
		for _, w := range append(want, "Account-"+num+" ("+emails[num]+") is in use", "Nothing was removed", "Then retry tycswap remove "+num+".") {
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

// The question is not asked for a removal that a live former session profile
// refuses.
func TestRemoveRefusesAFormerSessionProfileBeforeTheQuestion(t *testing.T) {
	s := withFableLogins(t, "1")
	startLiveSession(t, s, "2", "b@example.com")
	asked := &countingPrompter{}
	withPrompter(t, asked)
	if err := RemoveAccount(s, "2", false); errKind(err) != "SessionError" || asked.calls != 0 {
		t.Errorf("RemoveAccount = %v after %d questions, want a SessionError before any", err, asked.calls)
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

// rotated writes a live default login that no saved login matches.
func rotated(t *testing.T, s *store.Store) {
	t.Helper()
	put(t, filepath.Join(s.DefaultProfileDir(), ".credentials.json"), planCreds("at-new", "rt-new", "max"))
}

func activeIs(t *testing.T, s *store.Store, num int) {
	t.Helper()
	data := readSeq(t, s)
	data.ActiveAccountNumber = &num
	if err := s.WriteSequence(data); err != nil {
		t.Fatal(err)
	}
}

func noneActive(t *testing.T, s *store.Store) {
	t.Helper()
	data := readSeq(t, s)
	data.ActiveAccountNumber = nil
	if err := s.WriteSequence(data); err != nil {
		t.Fatal(err)
	}
}

// chainNamesFirst records Account-1 as the owner of the login rotated writes.
func chainNamesFirst(t *testing.T, s *store.Store) {
	t.Helper()
	put(t, filepath.Join(s.BackupDir(), "live_lineage.json"), fmt.Sprintf(`{"schemaVersion":1,"fingerprint":%q,"slot":"1","identity":{"uuid":"uuid-a","email":"a@example.com","orgUuid":""},"seenAt":1}`,
		*oauth.CredentialFingerprint(planCreds("at-new", "rt-new", "max"))))
}

// Whose the default login is that a session runs on, whatever account the
// configuration file names: the switch's answer, else the saved login that
// matches, then the chain record, then the active number.
func TestRemoveKnowsWhoseTheDefaultLoginIs(t *testing.T) {
	for name, arrange := range map[string]func(t *testing.T, s *store.Store){
		"a managed address, and no saved login matches": func(t *testing.T, s *store.Store) {
			rotated(t, s)
			configNames(t, s, "b@example.com")
		},
		"an unmanaged address, the saved login matches": func(t *testing.T, s *store.Store) {
			activeIs(t, s, 3)
			configNames(t, s, "gone@example.com")
		},
		"an unmanaged address, the chain record matches": func(t *testing.T, s *store.Store) {
			rotated(t, s)
			activeIs(t, s, 3)
			configNames(t, s, "gone@example.com")
			chainNamesFirst(t, s)
		},
		"an unmanaged address, only the active number": func(t *testing.T, s *store.Store) {
			rotated(t, s)
			configNames(t, s, "gone@example.com")
		},
		"an unreadable file, the saved login matches": func(t *testing.T, s *store.Store) {
			activeIs(t, s, 3)
			configUnreadable(t, s)
		},
		"an unreadable file, the chain record matches": func(t *testing.T, s *store.Store) {
			rotated(t, s)
			activeIs(t, s, 3)
			configUnreadable(t, s)
			chainNamesFirst(t, s)
		},
		"an unreadable file, only the active number": func(t *testing.T, s *store.Store) {
			rotated(t, s)
			configUnreadable(t, s)
		},
		"the address of an account removed since": func(t *testing.T, s *store.Store) {
			configNames(t, s, "b@example.com") // as a Fable session on it did
			mustRemove(t, s, "2")
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "2")
			arrange(t, s)
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			before := everyFile(t, s)
			if err := RemoveAccount(s, "1", true); err == nil || !strings.Contains(err.Error(), "Account-1 (a@example.com) is in use: the default login by session "+sessionOne) {
				t.Errorf("RemoveAccount = %v", err)
			}
			sameFiles(t, "the refused remove", before, everyFile(t, s))
			mustRemove(t, s, "3")
		})
	}
}

// What the refusal names first frees the login: the session runs on, also
// where the configuration file still names the account.
func TestASwitchFreesTheAccountForItsRemoval(t *testing.T) {
	for name, tc := range map[string]struct {
		num, model string
		dir        func(s *store.Store) string
		free       func(s *store.Store) error
		configured string
	}{
		"tycswap switch N": {"1", "opus", (*store.Store).DefaultProfileDir, func(s *store.Store) error {
			_, err := switching.SwitchToByHand(s, "3", false, false)
			return err
		}, "a@example.com"},
		"tycswap switch --store fable N": {"2", "fable", func(s *store.Store) string { return paths.FableStoreDir(s.BackupDir()) }, func(s *store.Store) error {
			_, err := switching.SwitchFable(s.ForFable(), "1", switching.FableSwitchOptions{})
			return err
		}, "b@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "2")
			_, link := running(t, s, sessionOne, tc.model, tc.dir(s))
			configNames(t, s, tc.configured)
			if err := RemoveAccount(s, tc.num, true); err == nil || !strings.Contains(err.Error(), "("+name+")") {
				t.Fatalf("RemoveAccount = %v, want a refusal that names %s", err, name)
			}
			if err := tc.free(s); err != nil {
				t.Fatal(err)
			}
			mustRemove(t, s, tc.num)
			if target, err := os.Readlink(link); err != nil || target != tc.dir(s) {
				t.Errorf("the session's link: %s, %v", target, err)
			}
		})
	}
}

// The account the configuration file names is removed when nothing uses its
// logins; move, swap and an add into its slot are refused as before.
func TestRemoveOfTheAccountTheConfigNames(t *testing.T) {
	s := withFableLogins(t, "1")
	running(t, s, sessionOne, "mythos", mythosDir(t, s, "c@example.com"))
	configNames(t, s, "b@example.com")
	before := everyFile(t, s)
	for action, act := range map[string]func() error{
		"--move-account":  func() error { _, _, _, err := MoveAccount(s, "2", "7"); return err },
		"--swap-accounts": func() error { _, _, err := SwapAccounts(s, "2", "3"); return err },
		"the operation": func() error {
			_, err := AddAccountFrom(s, loginAs(t, "new@example.com", "", planCreds("at-n", "rt-n", "max")), ip(2), true, nil)
			return err
		},
	} {
		want := "Account-2 (b@example.com) is held by default; release or reconcile that profile before retrying " + action + "."
		if err := act(); errKind(err) != "SessionError" || err.Error() != want {
			t.Errorf("%v, want %q", err, want)
		}
		sameFiles(t, "refused: "+action, before, everyFile(t, s))
	}
	mustRemove(t, s, "2")
}

// Every kind of process of the default profile against an account of each
// kind, while the configuration file names that account or is unreadable:
// remove names the login in use, or removes. Account-1 owns the default login,
// Account-2 the Fable store's, Account-3 neither.
func TestRemoveByWhatRuns(t *testing.T) {
	const byDefault, byFable, byMythos = "the default login by ", "the Fable store, which is on it, by ", "its Mythos login by "
	emails := map[string]string{"1": "a@example.com", "2": "b@example.com", "3": "c@example.com"}
	named := "session " + sessionOne
	type uses map[string][]string // by account number: the logins the refusal names
	for name, tc := range map[string]struct {
		run  func(t *testing.T, s *store.Store, num string) (who string)
		uses uses
	}{
		"a session on the default login": {func(t *testing.T, s *store.Store, _ string) string {
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			return named
		}, uses{"1": {byDefault}}},
		"a session recorded on the default login": {func(t *testing.T, s *store.Store, _ string) string {
			recordedOnly(t, s, sessionOne, "opus", "")
			return named
		}, uses{"1": {byDefault}}},
		"a Fable session": {func(t *testing.T, s *store.Store, _ string) string {
			running(t, s, sessionOne, "fable", paths.FableStoreDir(s.BackupDir()))
			return named
		}, uses{"2": {byFable}}},
		"a session on its Mythos login": {func(t *testing.T, s *store.Store, num string) string {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, emails[num]))
			return named
		}, uses{"1": {byMythos}, "2": {byMythos}, "3": {byMythos}}},
		"a session on another account's Mythos login": {func(t *testing.T, s *store.Store, _ string) string {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, "d@example.com"))
			return named
		}, nil},
		"a process without a record or a link": {func(t *testing.T, s *store.Store, _ string) string {
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return fmt.Sprintf("process %d, which has no session record and may use it", pid)
		}, uses{"1": {byDefault, byMythos}, "2": {byFable, byMythos}, "3": {byMythos}}},
		"an IDE": {func(t *testing.T, s *store.Store, _ string) string {
			ideLock(t, s, unlinked(t, s))
			return ""
		}, nil},
	} {
		for num, email := range emails {
			for file, configure := range map[string]func(*testing.T, *store.Store){
				"names it":      func(t *testing.T, s *store.Store) { configNames(t, s, email) },
				"is unreadable": configUnreadable,
			} {
				t.Run(name+", Account-"+num+", the file "+file, func(t *testing.T) {
					s := withFableLogins(t, "2")
					for _, e := range emails {
						mythosDir(t, s, e)
					}
					who := tc.run(t, s, num)
					configure(t, s)
					if len(tc.uses[num]) == 0 {
						mustRemove(t, s, num)
						if _, ok := recordAt(readSeq(t, s), num); ok {
							t.Error("the account is still in the roster")
						}
						return
					}
					before := everyFile(t, s)
					want := fmt.Sprintf("Account-%s (%s) is in use: %s. Nothing", num, email, strings.Join(tc.uses[num], who+"; ")+who)
					if err := RemoveAccount(s, num, true); err == nil || !strings.HasPrefix(err.Error(), want) {
						t.Errorf("RemoveAccount = %v, want %q", err, want)
					}
					sameFiles(t, "the refused remove", before, everyFile(t, s))
				})
			}
		}
	}
}

// A process without a record speaks for an account's Mythos login only where
// the account has one and the configuration file does not name another.
func TestRemoveBesideAProcessThatMayUseNoLoginOfIt(t *testing.T) {
	for name, arrange := range map[string]func(t *testing.T, s *store.Store){
		"the file names another account": func(t *testing.T, s *store.Store) {
			mythosDir(t, s, "c@example.com")
			configNames(t, s, "b@example.com")
		},
		"the file names its address in another organization": func(t *testing.T, s *store.Store) {
			mythosDir(t, s, "c@example.com")
			put(t, filepath.Join(s.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"c@example.com","organizationUuid":"org-other"}}`)
		},
		"the account has no Mythos login": func(t *testing.T, s *store.Store) { configNames(t, s, "c@example.com") },
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "2")
			registered(t, s, unlinked(t, s), sessionOne)
			arrange(t, s)
			mustRemove(t, s, "3")
		})
	}
}

// A session on a default login that nothing identifies stops the removal of
// the account it is taken for and of the one the configuration file names,
// until a switch has settled whose login is live.
func TestRemoveWhileTheDefaultLoginsOwnerIsNotKnown(t *testing.T) {
	s := withFableLogins(t, "1")
	rotated(t, s)
	configNames(t, s, "b@example.com")
	running(t, s, sessionOne, "opus", s.DefaultProfileDir())
	for num, want := range map[string]string{
		"1": "Account-1 (a@example.com) is in use: the default login by session " + sessionOne,
		"2": "Account-2 (b@example.com) is in use: the default login, whose owner is not known, by session " + sessionOne,
	} {
		if err := RemoveAccount(s, num, true); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("RemoveAccount = %v, want %q", err, want)
		}
	}
	if _, err := switching.SwitchToByHand(s, "3", false, false); err != nil {
		t.Fatal(err)
	}
	mustRemove(t, s, "2")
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
	// The default login is Account-1's, the Fable store Account-2's.
	for name, arrange := range map[string]func(t *testing.T, s *store.Store){
		"a start on another account's Mythos login without a record": func(t *testing.T, s *store.Store) {
			pid, _ := launched(t, s, mythosDir(t, s, "c@example.com"))
			registered(t, s, pid, sessionOne)
		},
		"a session whose link has left the recorded Mythos login": func(t *testing.T, s *store.Store) {
			_, link := running(t, s, sessionOne, "mythos", mythosDir(t, s, "b@example.com"))
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(mythosDir(t, s, "c@example.com"), link); err != nil {
				t.Fatal(err)
			}
		},
		"an open IDE": func(t *testing.T, s *store.Store) { ideLock(t, s, unlinked(t, s)) },
		"an IDE whose session is on another account's Mythos login": func(t *testing.T, s *store.Store) {
			ideLock(t, s, recordedOnly(t, s, sessionOne, "mythos", "mythos/"+filepath.Base(mythosDir(t, s, "c@example.com"))))
		},
	} {
		for _, num := range []string{"1", "2"} {
			t.Run(name+", Account-"+num, func(t *testing.T) {
				s := withFableLogins(t, "2")
				arrange(t, s)
				configNames(t, s, "c@example.com")
				mustRemove(t, s, num)
			})
		}
	}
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
