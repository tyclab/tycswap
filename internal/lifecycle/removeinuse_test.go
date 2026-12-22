//go:build linux

package lifecycle

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

// onOlderRecord is a live process without a link that runs a session an earlier
// run recorded on the default login.
func onOlderRecord(t *testing.T, s *store.Store, id string) (pid int) {
	t.Helper()
	if _, err := reporting.RecordDefaultSessionModel(s.BackupDir(), id, "opus", "", s.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	pid = unlinked(t, s)
	registered(t, s, pid, id)
	return pid
}

// fableRotated writes a Fable store login that no saved login and no
// fingerprint matches; its chain record still names the last install.
func fableRotated(t *testing.T, s *store.Store) {
	t.Helper()
	put(t, filepath.Join(paths.FableStoreDir(s.BackupDir()), ".credentials.json"), planCreds("at-fnew", "rt-fnew", "max"))
}

// fableEmpty takes the login out of the Fable store.
func fableEmpty(t *testing.T, s *store.Store) {
	t.Helper()
	if err := os.Remove(filepath.Join(paths.FableStoreDir(s.BackupDir()), ".credentials.json")); err != nil {
		t.Fatal(err)
	}
}

func fableUnrecorded(t *testing.T, s *store.Store) {
	t.Helper()
	if err := os.Remove(filepath.Join(paths.FableScopeDir(s.BackupDir()), "live_lineage.json")); err != nil {
		t.Fatal(err)
	}
}

// noFable stands for a box without a Fable login, where storeFor's fable
// otherwise is the number of the Fable store's account.
const noFable = "none"

// otherPath stands for a store that reaches the default profile through a
// symlink, as a shell whose CLAUDE_CONFIG_DIR names one does. Account-2 is on
// the Fable store.
const otherPath = "other path"

func storeFor(t *testing.T, fable string) *store.Store {
	t.Helper()
	if fable == otherPath {
		first := withFableLogins(t, "2")
		alias := filepath.Join(first.Home, "dotfiles")
		if err := os.Symlink(filepath.Join(first.Home, ".claude"), alias); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CLAUDE_CONFIG_DIR", alias)
		s, err := store.New(store.Options{Clock: first.Clk, Stderr: io.Discard})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if fable != noFable {
		return withFableLogins(t, fable)
	}
	captureOut(t)
	return fableLifecycleStore(t)
}

type removalCase struct {
	name, fable, num string
	arrange          func(t *testing.T, s *store.Store) (want []string)
}

func removalsInUse() []removalCase {
	const (
		switchDefault = "First switch the default login to another account (tycswap switch N) or end what uses it."
		switchFable   = "First switch the Fable store to another account (tycswap switch --store fable N) or end what uses it."
		endProcess    = "First end what may use it or, if that uses another account, switch the default login (tycswap switch N), so that ~/.claude.json names another account."
		endUser       = " First end what uses it. Then"
		endMythos     = "First end the sessions on its Mythos login or move them (tycswap use)."
	)
	process := func(pid int) string { return fmt.Sprintf("process %d.", pid) }
	unsure := func(pid int) string {
		return fmt.Sprintf("process %d, which has no session record and may use it.", pid)
	}
	noLink := func(pid int) string {
		return fmt.Sprintf("is in use: one of its logins by process %d (session %s), which has no link of its own and may use it.", pid, sessionOne)
	}
	fable := func(s *store.Store) string { return paths.FableStoreDir(s.BackupDir()) }
	byOtherPath := func(config, way string) func(t *testing.T, s *store.Store) []string {
		return func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "opus", filepath.Join(s.Home, ".claude"))
			if config != "" {
				put(t, s.GlobalConfigPath(), `{"oauthAccount":{"emailAddress":"`+config+`","organizationUuid":""}}`)
			}
			return []string{"the default login by session " + sessionOne + ".", way}
		}
	}
	return []removalCase{
		{"a session on the default login, reached by another path without a config", otherPath, "1", byOtherPath("", endUser)},
		{"a session on the default login, reached by another path, the config names the account", otherPath, "1", byOtherPath("a@example.com", switchDefault)},
		{"a session on the default login, reached by another path, the config names another", otherPath, "1", byOtherPath("b@example.com", switchDefault)},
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
		{"a session on the default login, the config is unreadable", "2", "1", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			configUnreadable(t, s)
			return []string{"the default login by session " + sessionOne, endUser}
		}},
		{"a session on a default login that nothing identifies, the config names no account", "2", "3", func(t *testing.T, s *store.Store) []string {
			rotated(t, s)
			put(t, filepath.Join(s.Home, ".claude.json"), "{}")
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			return []string{"the default login, whose owner is not known, by session " + sessionOne, endUser}
		}},
		{"a session on the Fable store, the config is unreadable", "2", "2", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "fable", fable(s))
			configUnreadable(t, s)
			return []string{"the Fable store, which is on it, by session " + sessionOne, switchFable}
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
			return []string{noLink(pid), endProcess}
		}},
		{"a client that outlives its session on the Mythos login, the config is unreadable", "1", "2", func(t *testing.T, s *store.Store) []string {
			mythosDir(t, s, "b@example.com")
			configUnreadable(t, s)
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []string{noLink(pid), " First end what may use it. Then"}
		}},
		{"a client that resumes an earlier run's session and outlives its own on the Mythos login", "2", "3", func(t *testing.T, s *store.Store) []string {
			mythosDir(t, s, "c@example.com")
			configNames(t, s, "c@example.com")
			return []string{noLink(onOlderRecord(t, s, sessionOne))}
		}},
		{"a session resumed by a plain claude beside its linked copy", "2", "1", func(t *testing.T, s *store.Store) []string {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, "c@example.com"))
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []string{noLink(pid)}
		}},
		{"a session on a Fable store another account was installed in last", "2", "1", func(t *testing.T, s *store.Store) []string {
			fableRotated(t, s)
			running(t, s, sessionOne, "fable", fable(s))
			return []string{"the Fable store, whose owner is not known, by session " + sessionOne + ".", switchFable}
		}},
		{"a session on the Fable store the account was installed in last, the config names another", "2", "2", func(t *testing.T, s *store.Store) []string {
			fableRotated(t, s)
			running(t, s, sessionOne, "fable", fable(s))
			return []string{"the Fable store, whose owner is not known, by session " + sessionOne + ".", switchFable}
		}},
		{"a session on a Fable store that nothing identifies", "2", "1", func(t *testing.T, s *store.Store) []string {
			fableRotated(t, s)
			fableUnrecorded(t, s)
			running(t, s, sessionOne, "fable", fable(s))
			return []string{"the Fable store, whose owner is not known, by session " + sessionOne}
		}},
		{"a session on the refreshed default login of the active account, no account has a Fable login", noFable, "1", func(t *testing.T, s *store.Store) []string {
			rotated(t, s)
			configNames(t, s, "b@example.com")
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			return []string{"the default login, whose owner is not known, by session " + sessionOne + ".", switchDefault}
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
	emails := map[string]string{"1": "a@example.com", "2": "b@example.com", "3": "c@example.com"}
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
			s := storeFor(t, tc.fable)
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
			s := storeFor(t, tc.fable)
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

// activeOnBaseURL makes the account the active one, with a base URL: its key is
// in the settings, not in the default profile's login file.
func activeOnBaseURL(t *testing.T, s *store.Store, num string) {
	t.Helper()
	data := readSeq(t, s)
	var rec map[string]any
	if err := json.Unmarshal(data.Accounts[num], &rec); err != nil {
		t.Fatal(err)
	}
	rec["kind"], rec["baseUrl"] = "api_key", "https://gw.example.com/anthropic"
	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	data.Accounts[num] = raw
	slot, _ := parseSlot(num)
	setActive(data, slot)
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
// matches, then the chain record. Else the active number says it, and the
// refusal that the owner is not known.
func TestRemoveKnowsWhoseTheDefaultLoginIs(t *testing.T) {
	const known, unknown = "the default login by ", "the default login, whose owner is not known, by "
	for name, tc := range map[string]struct {
		says    string
		arrange func(t *testing.T, s *store.Store)
	}{
		"a managed address, and no saved login matches": {unknown, func(t *testing.T, s *store.Store) {
			rotated(t, s)
			configNames(t, s, "b@example.com")
		}},
		"an unmanaged address, the saved login matches": {known, func(t *testing.T, s *store.Store) {
			activeIs(t, s, 3)
			configNames(t, s, "gone@example.com")
		}},
		"an unmanaged address, the chain record matches": {known, func(t *testing.T, s *store.Store) {
			rotated(t, s)
			activeIs(t, s, 3)
			configNames(t, s, "gone@example.com")
			chainNamesFirst(t, s)
		}},
		"an unmanaged address, only the active number": {unknown, func(t *testing.T, s *store.Store) {
			rotated(t, s)
			configNames(t, s, "gone@example.com")
		}},
		"an unreadable file, the saved login matches": {known, func(t *testing.T, s *store.Store) {
			activeIs(t, s, 3)
			configUnreadable(t, s)
		}},
		"an unreadable file, the chain record matches": {known, func(t *testing.T, s *store.Store) {
			rotated(t, s)
			activeIs(t, s, 3)
			configUnreadable(t, s)
			chainNamesFirst(t, s)
		}},
		"an unreadable file, only the active number": {unknown, func(t *testing.T, s *store.Store) {
			rotated(t, s)
			configUnreadable(t, s)
		}},
		"the address of an account removed since": {known, func(t *testing.T, s *store.Store) {
			configNames(t, s, "b@example.com") // as a Fable session on it did
			mustRemove(t, s, "2")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "2")
			tc.arrange(t, s)
			running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			before := everyFile(t, s)
			if err := RemoveAccount(s, "1", true); err == nil || !strings.Contains(err.Error(), "Account-1 (a@example.com) is in use: "+tc.says+"session "+sessionOne) {
				t.Errorf("RemoveAccount = %v", err)
			}
			sameFiles(t, "the refused remove", before, everyFile(t, s))
			if name != "an unreadable file, only the active number" { // there it may be any account's
				mustRemove(t, s, "3")
			}
		})
	}
}

// What the refusal names first frees the account while the session runs on,
// also where the configuration file still names it. It names no switch that is
// refused: of the default login where no account can be read from that file or
// no login from the profile, of the Fable store while readers of a recovered
// one are recorded.
func TestASwitchFreesTheAccountForItsRemoval(t *testing.T) {
	const byDefault, byFable = "tycswap switch N", "tycswap switch --store fable N"
	def, fable := (*store.Store).DefaultProfileDir, func(s *store.Store) string { return paths.FableStoreDir(s.BackupDir()) }
	theirs := func(s *store.Store) string { return store.MythosLoginDir(s.BackupDir(), "c@example.com", "") }
	free := map[string]func(s *store.Store) error{
		byDefault: func(s *store.Store) error {
			_, err := switching.SwitchToByHand(s, "3", false, false)
			return err
		},
		byFable: func(s *store.Store) error {
			_, err := switching.SwitchFable(s.ForFable(), "1", switching.FableSwitchOptions{})
			return err
		},
	}
	loggedOut := func(t *testing.T, s *store.Store) {
		if err := os.Remove(filepath.Join(s.DefaultProfileDir(), ".credentials.json")); err != nil {
			t.Fatal(err)
		}
	}
	unreadable := func(t *testing.T, s *store.Store) {
		loggedOut(t, s)
		put(t, filepath.Join(s.DefaultProfileDir(), ".credentials.json", "file"), "")
	}
	baseURL := func(login func(*testing.T, *store.Store)) func(*testing.T, *store.Store) {
		return func(t *testing.T, s *store.Store) {
			login(t, s)
			activeOnBaseURL(t, s, "4")
		}
	}
	readers := func(record func(t *testing.T, s *store.Store) string) func(*testing.T, *store.Store) {
		return func(t *testing.T, s *store.Store) {
			put(t, filepath.Join(paths.FableScopeDir(s.BackupDir()), "recovered-readers.json"), record(t, s))
		}
	}
	reader := func(pid int) string {
		return fmt.Sprintf(`{"identity":%q,"pids":[%d]}`, store.AccountIdentityDigest("b@example.com", ""), pid)
	}
	for name, tc := range map[string]struct {
		num, model string
		dir        func(s *store.Store) string
		way        string
		unlinked   bool
		configured string
		works      bool
		arrange    func(t *testing.T, s *store.Store)
	}{
		"the default login":                             {"1", "opus", def, byDefault, false, "a@example.com", true, nil},
		"the default login, the file is unreadable":     {"1", "opus", def, byDefault, false, "", false, nil},
		"the default login, logged out":                 {"1", "opus", def, byDefault, false, "a@example.com", false, loggedOut},
		"the default login, its file cannot be read":    {"1", "opus", def, byDefault, false, "a@example.com", false, unreadable},
		"a base URL, whose key is in no login":          {"4", "opus", def, byDefault, false, "d@example.com", true, baseURL(loggedOut)},
		"a base URL beside a login that cannot be read": {"4", "opus", def, byDefault, false, "d@example.com", false, baseURL(unreadable)},
		"the Fable store":                               {"2", "fable", fable, byFable, false, "b@example.com", true, nil},
		"the Fable store, the file is unreadable":       {"2", "fable", fable, byFable, false, "", true, nil},
		"a recovered Fable store with a live reader": {"2", "fable", fable, byFable, false, "b@example.com", false,
			readers(func(t *testing.T, s *store.Store) string { return reader(unlinked(t, s)) })},
		"a recovered Fable store whose reader has ended": {"2", "fable", fable, byFable, false, "b@example.com", false,
			readers(func(t *testing.T, _ *store.Store) string {
				ended := exec.CommandContext(t.Context(), "true")
				if err := ended.Run(); err != nil {
					t.Fatal(err)
				}
				return reader(ended.Process.Pid)
			})},
		"a Fable store whose record of readers is damaged": {"3", "fable", fable, byFable, false, "c@example.com", false,
			func(t *testing.T, s *store.Store) {
				fableRotated(t, s)
				readers(func(*testing.T, *store.Store) string { return "{" })(t, s)
			}},
		"a process without a link":                             {"2", "mythos", theirs, byDefault, true, "b@example.com", true, nil},
		"a process without a link, and the file is unreadable": {"2", "mythos", theirs, byDefault, true, "", false, nil},
		"a process without a link, logged out":                 {"2", "mythos", theirs, byDefault, true, "b@example.com", false, loggedOut},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "1")
			if tc.way == byFable {
				s = withFableLogins(t, "2")
			}
			mythosDir(t, s, "c@example.com")
			_, link := running(t, s, sessionOne, tc.model, tc.dir(s))
			if tc.unlinked {
				// On no login of the account by its record, so only the proof is missing.
				mythosDir(t, s, "b@example.com")
				recordedOnly(t, s, sessionTwo, "mythos", "mythos/"+filepath.Base(theirs(s)))
			}
			if tc.configured == "" {
				configUnreadable(t, s)
			} else {
				configNames(t, s, tc.configured)
			}
			if tc.arrange != nil {
				tc.arrange(t, s)
			}
			if err := RemoveAccount(s, tc.num, true); err == nil || strings.Contains(err.Error(), "("+tc.way+")") != tc.works {
				t.Fatalf("RemoveAccount = %v, want a refusal that names %s = %v", err, tc.way, tc.works)
			}
			if err := free[tc.way](s); (err == nil) != tc.works {
				t.Fatalf("%s = %v, want it to work = %v", tc.way, err, tc.works)
			}
			if !tc.works {
				return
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

// what a process of the grid is, as its row has set it up: the login its own
// live link is on, or none.
type gridProcess struct {
	link      string // "default", "fable", an address for its Mythos login, "" without a link
	who, noID string // as the refusal names it, by its session or else by its process
}

// Every kind of process of the default profile against an account of each kind,
// with and without a Mythos login, while the configuration file names that
// account or is unreadable: the states in which the shared guard refused every
// removal. Account-1 is the default login's owner, Account-2 the Fable
// store's, Account-3 neither's.
//
// A removal goes through only where each process is proven on another account's
// login, or has no link and the account has no login it could be on.
func TestRemoveByWhatRuns(t *testing.T) {
	const theirs = "d@example.com"
	emails := map[string]string{"1": "a@example.com", "2": "b@example.com", "3": "c@example.com"}
	linked := func(model, link string) func(*testing.T, *store.Store, string) []gridProcess {
		return func(t *testing.T, s *store.Store, email string) []gridProcess {
			on := link
			if link == "own" {
				on = email
			}
			dir := map[string]string{"default": s.DefaultProfileDir(), "fable": paths.FableStoreDir(s.BackupDir())}[on]
			if dir == "" {
				dir = mythosDir(t, s, on)
			}
			running(t, s, sessionOne, model, dir)
			return []gridProcess{{link: on, who: "session " + sessionOne}}
		}
	}
	bare := func(pid int) gridProcess { return gridProcess{who: "session " + sessionOne, noID: fmt.Sprint(pid)} }
	// shared runs one session in two processes without a link, the record being
	// the other one's.
	shared := func(model string, onMythos, ended bool) func(*testing.T, *store.Store, string) []gridProcess {
		return func(t *testing.T, s *store.Store, email string) []gridProcess {
			scope := ""
			if onMythos {
				scope = "mythos/" + filepath.Base(store.MythosLoginDir(s.BackupDir(), theirs, ""))
			}
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			if ended {
				if _, err := reporting.RecordDefaultSessionModel(s.BackupDir(), sessionOne, model, scope, s.Clk.Now()); err != nil {
					t.Fatal(err)
				}
				return []gridProcess{bare(pid)}
			}
			return []gridProcess{bare(pid), bare(recordedOnly(t, s, sessionOne, model, scope))}
		}
	}
	nothing := func(*testing.T, *store.Store) {}
	for name, tc := range map[string]struct {
		run func(t *testing.T, s *store.Store, email string) []gridProcess
		// login changes whose the two shared logins are; they are proven to be
		// Account-1's and Account-2's before.
		login                  func(t *testing.T, s *store.Store)
		defUnknown, fabUnknown bool
		fable                  string
		// removed are the accounts whose removal goes through with a Mythos login
		// of their own, and without one.
		removed, without string
	}{
		"a session on the default login":              {run: linked("opus", "default"), removed: "23", without: "23"},
		"a session recorded on the default login":     {run: shared("opus", false, true), without: "3"},
		"a Fable session":                             {run: linked("fable", "fable"), removed: "13", without: "13"},
		"a session on its Mythos login":               {run: linked("mythos", "own")},
		"a session on another account's Mythos login": {run: linked("mythos", theirs), removed: "123", without: "123"},
		"a process without a record or a link": {run: func(t *testing.T, s *store.Store, _ string) []gridProcess {
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []gridProcess{bare(pid)}
		}, without: "3"},
		"a session linked to the default profile by another path": {run: func(t *testing.T, s *store.Store, _ string) []gridProcess {
			alias := filepath.Join(s.Home, "dotfiles")
			if err := os.Symlink(s.DefaultProfileDir(), alias); err != nil {
				t.Fatal(err)
			}
			pid, _ := launched(t, s, alias)
			registered(t, s, pid, sessionOne)
			return []gridProcess{bare(pid)}
		}, without: "3"},
		"an IDE": {run: func(t *testing.T, s *store.Store, _ string) []gridProcess {
			ideLock(t, s, unlinked(t, s))
			return nil
		}, removed: "123", without: "123"},
		"a session id recorded by another live process": {run: func(t *testing.T, s *store.Store, _ string) []gridProcess {
			running(t, s, sessionOne, "mythos", mythosDir(t, s, theirs))
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			return []gridProcess{{link: theirs, who: "session " + sessionOne}, bare(pid)}
		}, without: "3"},
		"a nested client on an older record": {run: func(t *testing.T, s *store.Store, _ string) []gridProcess {
			return []gridProcess{bare(onOlderRecord(t, s, sessionOne))}
		}, without: "3"},
		"two processes with one id, the record names the default login":                   {run: shared("opus", false, false), without: "3"},
		"two processes with one id, the record names a Mythos login":                      {run: shared("mythos", true, false), without: "3"},
		"two processes with one id, the one the record names on a Mythos login has ended": {run: shared("mythos", true, true), without: "3"},
		"a session on a Fable store another account was installed in last":                {run: linked("fable", "fable"), login: fableRotated, fabUnknown: true},
		"a session on a Fable store that nothing identifies":                              {run: linked("fable", "fable"), login: func(t *testing.T, s *store.Store) { fableRotated(t, s); fableUnrecorded(t, s) }, fabUnknown: true},
		"a session on a Fable store without a login":                                      {run: linked("fable", "fable"), login: fableEmpty, fabUnknown: true},
		"a session on the default login beside a Fable store without a login":             {run: linked("opus", "default"), login: fableEmpty, fabUnknown: true, removed: "23", without: "23"},
		"a process without a record or a link beside a Fable store without a login":       {run: shared("opus", false, true), login: fableEmpty, fabUnknown: true},
		"a session on a refreshed default login":                                          {run: linked("opus", "default"), login: rotated, defUnknown: true},
		"a session on a refreshed default login, no account has a Fable login":            {run: linked("opus", "default"), login: rotated, defUnknown: true, fabUnknown: true, fable: noFable},
		"a session on the default profile of an account with a base URL": {run: linked("opus", "default"), login: func(t *testing.T, s *store.Store) {
			if err := os.Remove(filepath.Join(s.DefaultProfileDir(), ".credentials.json")); err != nil {
				t.Fatal(err)
			}
			activeOnBaseURL(t, s, "1")
		}, defUnknown: true},
		"a session on another account's Mythos login beside a default login nobody is known of": {run: linked("mythos", theirs), login: rotated, defUnknown: true, removed: "123", without: "123"},
	} {
		for num, email := range emails {
			for _, mythos := range []bool{true, false} {
				for _, readable := range []bool{true, false} {
					t.Run(fmt.Sprintf("%s, Account-%s, Mythos login %v, file readable %v", name, num, mythos, readable), func(t *testing.T) {
						s := storeFor(t, cmp.Or(tc.fable, "2"))
						if mythos {
							mythosDir(t, s, email)
						}
						processes := tc.run(t, s, email)
						if tc.login == nil {
							tc.login = nothing
						}
						tc.login(t, s)
						if readable {
							configNames(t, s, email)
						} else {
							configUnreadable(t, s)
						}
						before := everyFile(t, s)
						err := RemoveAccount(s, num, true)
						wantGone := strings.Contains(map[bool]string{true: tc.removed, false: tc.without}[mythos], num)
						if gone := err == nil; gone != wantGone {
							t.Fatalf("RemoveAccount = %v, want removed = %v", err, wantGone)
						}
						if err == nil {
							if _, ok := recordAt(readSeq(t, s), num); ok {
								t.Error("the account is still in the roster")
							}
							othersDefault, othersFable := !tc.defUnknown && num != "1", !tc.fabUnknown && num != "2"
							for _, p := range processes {
								if ok := map[string]bool{"default": othersDefault, "fable": othersFable, theirs: true, "": othersDefault && othersFable && !mythos}[p.link]; !ok {
									t.Errorf("removed beside %+v, which is not proven to use another account", p)
								}
							}
							return
						}
						sameFiles(t, "the refused remove", before, everyFile(t, s))
						if !strings.HasPrefix(err.Error(), "Account-"+num+" ("+email+") is in use: ") {
							t.Errorf("refusal %q", err)
						}
						for _, p := range processes {
							if p.link != theirs && !strings.Contains(err.Error(), p.who) && !strings.Contains(err.Error(), "process "+p.noID) {
								t.Errorf("refusal %q does not name %+v", err, p)
							}
						}
						unknown := len(processes) > 0 && (tc.defUnknown && processes[0].link == "default" || tc.fabUnknown && processes[0].link == "fable")
						if strings.Contains(err.Error(), "whose owner is not known, by ") != unknown {
							t.Errorf("refusal %q, want it to say that the owner is not known = %v", err, unknown)
						}
					})
				}
			}
		}
	}
}

// Where the configuration file names another address no process without a link
// stops the removal; its organization alone makes no other account of it.
func TestRemoveBesideAProcessWithoutALink(t *testing.T) {
	for name, tc := range map[string]struct {
		config  string
		refused bool
	}{
		"the file names another account":                     {`{"oauthAccount":{"emailAddress":"b@example.com","organizationUuid":""}}`, false},
		"the file names its address in another organization": {`{"oauthAccount":{"emailAddress":"c@example.com","organizationUuid":"org-other"}}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "2")
			registered(t, s, unlinked(t, s), sessionOne)
			mythosDir(t, s, "c@example.com")
			put(t, filepath.Join(s.Home, ".claude.json"), tc.config)
			if err := RemoveAccount(s, "3", true); (err != nil) != tc.refused {
				t.Errorf("RemoveAccount = %v, want refused = %v", err, tc.refused)
			}
		})
	}
}

// A session on a default login that nothing identifies stops the removal of
// the account it is taken for and of the one the configuration file names,
// until a switch has settled whose login is live. The same switch frees the
// account beside a process without a link.
func TestRemoveWhileTheDefaultLoginsOwnerIsNotKnown(t *testing.T) {
	s := withFableLogins(t, "1")
	rotated(t, s)
	configNames(t, s, "b@example.com")
	running(t, s, sessionOne, "opus", s.DefaultProfileDir())
	recordedOnly(t, s, sessionTwo, "opus", "")
	const says = " is in use: the default login, whose owner is not known, by session " + sessionOne
	for num, account := range map[string]string{"1": "Account-1 (a@example.com)", "2": "Account-2 (b@example.com)"} {
		if err := RemoveAccount(s, num, true); err == nil || !strings.HasPrefix(err.Error(), account+says) {
			t.Errorf("RemoveAccount = %v, want %q", err, account+says)
		}
	}
	if _, err := switching.SwitchToByHand(s, "3", false, false); err != nil {
		t.Fatal(err)
	}
	mustRemove(t, s, "2")
}

// A default profile without a login counts for no active account; one whose
// login cannot be read, or that holds an API key, does.
func TestRemoveTheActiveAccountBesideAProcess(t *testing.T) {
	login := func(s *store.Store) string { return filepath.Join(s.DefaultProfileDir(), ".credentials.json") }
	loggedOut := func(t *testing.T, s *store.Store) {
		if err := os.Remove(login(s)); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		active  int
		arrange func(t *testing.T, s *store.Store)
		refused string
	}{
		"logged out": {1, loggedOut, ""},
		"the login cannot be read": {1, func(t *testing.T, s *store.Store) {
			loggedOut(t, s)
			put(t, filepath.Join(login(s), "file"), "")
		}, "Account-1 (a@example.com)"},
		"an API key": {4, func(t *testing.T, s *store.Store) {
			loggedOut(t, s)
			activeIs(t, s, 4)
			put(t, filepath.Join(s.Home, ".claude.json"), `{"primaryApiKey":"sk-ant-api03-key-4","oauthAccount":{"emailAddress":"c@example.com","organizationUuid":""}}`)
		}, "Account-4 (d@example.com)"},
	} {
		t.Run(name, func(t *testing.T) {
			s := withFableLogins(t, "2")
			configNames(t, s, "c@example.com")
			tc.arrange(t, s)
			pid := unlinked(t, s)
			registered(t, s, pid, sessionOne)
			who := fmt.Sprintf(" is in use: the default login, whose owner is not known, by process %d, ", pid)
			if err := RemoveAccount(s, "3", true); err == nil || !strings.HasPrefix(err.Error(), "Account-3 (c@example.com) is in use: ") {
				t.Errorf("RemoveAccount = %v, want the account the file names refused", err)
			}
			err := RemoveAccount(s, fmt.Sprint(tc.active), true)
			if tc.refused == "" && err != nil || tc.refused != "" && (err == nil || !strings.HasPrefix(err.Error(), tc.refused+who)) {
				t.Errorf("RemoveAccount = %v, want a refusal for %q", err, tc.refused)
			}
		})
	}
}

// The active account's sessions run on the default profile also where it has a
// base URL and so keeps no login there, whatever account the file names.
func TestRemoveTheActiveAccountWithABaseURL(t *testing.T) {
	for _, linked := range []bool{true, false} {
		t.Run(fmt.Sprintf("linked %v", linked), func(t *testing.T) {
			s := withFableLogins(t, "2")
			if err := os.Remove(filepath.Join(s.DefaultProfileDir(), ".credentials.json")); err != nil {
				t.Fatal(err)
			}
			activeOnBaseURL(t, s, "4")
			configNames(t, s, "b@example.com")
			who := "session " + sessionOne
			if linked {
				running(t, s, sessionOne, "opus", s.DefaultProfileDir())
			} else {
				pid := unlinked(t, s)
				registered(t, s, pid, sessionOne)
				who = fmt.Sprintf("process %d, which has no session record", pid)
			}
			before := everyFile(t, s)
			want := "Account-4 (d@example.com) is in use: the default login, whose owner is not known, by " + who
			if err := RemoveAccount(s, "4", true); err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("RemoveAccount = %v, want %q", err, want)
			}
			sameFiles(t, "the refused remove", before, everyFile(t, s))
		})
	}
}

// The profile endpoint's answer proves the owner as a saved login does.
func TestRemoveBesideADefaultLoginTheEndpointNames(t *testing.T) {
	s := withFableLogins(t, "1")
	if err := s.BackfillAccountUUID("1", "uuid-a"); err != nil {
		t.Fatal(err)
	}
	rotated(t, s)
	configNames(t, s, "b@example.com")
	s.OAuth = &oauth.FakeClient{ProfileFn: func(context.Context, string) *oauth.Identity {
		return &oauth.Identity{UUID: "uuid-a", Email: "a@example.com"}
	}}
	running(t, s, sessionOne, "opus", s.DefaultProfileDir())
	mustRemove(t, s, "2")
}

// Without a live process no one is asked whose the default login is.
func TestRemoveWithoutAProcessAsksNoEndpoint(t *testing.T) {
	s := withFableLogins(t, "1")
	rotated(t, s)
	s.OAuth = &oauth.FakeClient{ProfileFn: func(context.Context, string) *oauth.Identity {
		t.Error("the profile endpoint was asked")
		return nil
	}}
	mustRemove(t, s, "3")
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
