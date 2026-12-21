//go:build linux

package reporting

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

const linkSessionID = "64021ad6-58a5-4b99-84e5-b03d89d3047d"

func linkFixture(t *testing.T) (root, link, source, dest string) {
	t.Helper()
	s := newStore(t, nil, nil)
	root, source, dest = s.BackupDir(), s.DefaultProfileDir(), paths.FableStoreDir(s.BackupDir())
	writeActiveCreds(t, s, oauthCreds("original", "source", 0))
	if err := os.MkdirAll(dest, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, ".credentials.json"), []byte(oauthCreds("second", "target", 0)), 0600); err != nil {
		t.Fatal(err)
	}
	link, err := CreateSessionLink(root, source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BindSessionLink(root, linkSessionID, link, "opus", "", SessionBindOptions{}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return
}

func TestClientRefreshAndRacingObserver(t *testing.T) {
	root, link, source, dest := linkFixture(t)
	clientLock := filepath.Join(link, ".oauth_refresh.lock")
	if err := os.Mkdir(clientLock, 0700); err != nil {
		t.Fatal(err)
	}
	// A live client's outer lock and owner file outlast its credential write.
	owner := clientLock + ".owner"
	if err := os.WriteFile(owner, []byte("simulated client"), 0600); err != nil {
		t.Fatal(err)
	}
	first := make(chan error, 1)
	entered := make(chan struct{})
	go func() {
		first <- UpdateSessionLink(root, linkSessionID, link, time.Now(), func(s *SessionLink) error {
			s.Family, s.Target = "fable", dest
			close(entered)
			return nil
		})
	}()
	<-entered
	second := make(chan error, 1)
	go func() {
		second <- UpdateSessionLink(root, linkSessionID, link, time.Now(), func(s *SessionLink) error {
			if s.Target != source || s.Family != "opus" {
				return errors.New("racing observer saw an uncommitted move")
			}
			return nil
		})
	}()
	select {
	case err := <-first:
		if err == nil {
			t.Fatal("observer moved during a client refresh")
		}
	case <-time.After(time.Second):
		// Let both observers finish before the fixture is removed.
		_ = os.Remove(clientLock)
		<-first
		<-second
		t.Fatal("observer waited for the client's refresh lock")
	}
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(link); err != nil || target != source {
		t.Fatalf("client was redirected before write: %q, %v", target, err)
	}
	replacement := oauthCreds("replacement", "rotated", 0)
	if err := os.WriteFile(filepath.Join(link, ".credentials.json"), []byte(replacement), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{owner, clientLock} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := UpdateSessionLink(root, linkSessionID, link, time.Now(), func(s *SessionLink) error {
		s.Family, s.Target = "fable", dest
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(link); err != nil || target != dest {
		t.Fatalf("retry targeted %q: %v", target, err)
	}
	for path, want := range map[string]string{source: replacement, dest: oauthCreds("second", "target", 0)} {
		got, err := os.ReadFile(filepath.Join(path, ".credentials.json"))
		if err != nil || string(got) != want {
			t.Fatalf("refresh wrote the wrong login in %s", path)
		}
		if _, err := os.Stat(filepath.Join(path, ".oauth_refresh.lock")); !os.IsNotExist(err) {
			t.Fatalf("residual refresh lock in %s: %v", path, err)
		}
	}
}

func TestClientArrivingDuringMoveReadsDestination(t *testing.T) {
	_, link, source, dest := linkFixture(t)
	lock := filepath.Join(link, ".oauth_refresh.lock")
	result := make(chan error, 1)
	firstAttempt := make(chan struct{})
	err := withSessionRefreshLock(source, time.Second, func() error {
		go func() {
			if err := os.Mkdir(lock, 0700); !os.IsExist(err) {
				close(firstAttempt)
				result <- errors.New("client did not encounter mover's refresh lock")
				return
			}
			close(firstAttempt)
			for {
				err := os.Mkdir(lock, 0700)
				if !os.IsExist(err) {
					if err == nil {
						buf, readErr := os.ReadFile(filepath.Join(link, ".credentials.json"))
						if readErr != nil || string(buf) != oauthCreds("second", "target", 0) {
							err = errors.New("client reread the wrong login")
						}
						err = errors.Join(err, os.Remove(lock))
					}
					result <- err
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
		<-firstAttempt
		if err := os.Symlink(dest, link+".new"); err != nil {
			return err
		}
		return os.Rename(link+".new", link)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func TestSessionMoveRejectsIncompleteBindingAndForeignTarget(t *testing.T) {
	root, link, source, _ := linkFixture(t)
	bad := t.TempDir()
	mutate := func(rec *SessionLink) error { rec.Target = bad; return nil }
	if err := UpdateSessionLink(root, linkSessionID, link, time.Now(), mutate); err == nil {
		t.Fatal("accepted arbitrary login folder")
	}
	record := filepath.Join(root, defaultModelsFile)
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"target", "token", "pid", "procStart"} {
		var doc struct {
			Sessions map[string]map[string]any `json:"sessions"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		delete(doc.Sessions[linkSessionID]["link"].(map[string]any), key)
		broken, _ := json.Marshal(doc)
		if err := os.WriteFile(record, broken, 0600); err != nil {
			t.Fatal(err)
		}
		if err := UpdateSessionLink(root, linkSessionID, link, time.Now(), func(*SessionLink) error {
			t.Fatal("accepted binding without " + key)
			return nil
		}); err == nil {
			t.Fatal("omission passed: " + key)
		}
		if target, err := os.Readlink(link); err != nil || target != source {
			t.Fatal("moved incomplete binding")
		}
	}
}

func TestSessionPrunePreservesLiveLinkAndResume(t *testing.T) {
	if root := os.Getenv("TYCSWAP_TEST_CREATE_LINK_ROOT"); root != "" {
		link, err := CreateSessionLink(root, paths.GetClaudeConfigHome())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BindSessionLink(root, "6135d791-d1e9-40e7-82d7-b3b819989fcf", link, "opus", "", SessionBindOptions{}, time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, err := CreateSessionLink(root, paths.GetClaudeConfigHome()); err != nil {
			t.Fatal(err)
		}
		return
	}
	root, link, _, _ := linkFixture(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestSessionPrunePreservesLiveLinkAndResume$")
	cmd.Env = append(os.Environ(), "TYCSWAP_TEST_CREATE_LINK_ROOT="+root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %s: %v", out, err)
	}
	if err := PruneSessionLinks(root); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(link))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(link) {
		t.Fatalf("after prune: %v, %v", entries, err)
	}
	saved, ok, err := LookupSessionLink(root, "6135d791-d1e9-40e7-82d7-b3b819989fcf")
	if err != nil || !ok || !strings.HasSuffix(saved.Target, "/.claude") {
		t.Fatalf("lost resume: %+v, %v", saved, err)
	}
	const resumed = "6135d791-d1e9-40e7-82d7-b3b819989fcf"
	news, err := RecordDefaultSessionModel(root, resumed, "haiku", "", time.Now())
	if !news || err != nil {
		t.Fatalf("unlinked resume observation: news=%v, %v", news, err)
	}
	if _, linked, err := LookupSessionLink(root, resumed); linked || err != nil {
		t.Fatalf("unlinked resume retained an ended link: %v", err)
	}

}

func TestSharedMythosStartAndUnplacedSwitchHaveDifferentEffectsOnOtherSessions(t *testing.T) {
	for _, initial := range []string{"mythos", "opus"} {
		t.Run(initial, func(t *testing.T) {
			five := 10.0
			s, now := (incident{live: "3", sessions: map[string]string{linkSessionID: initial}, five11: &five}).store(t)
			markMythos("11")(t, s)
			link, err := CreateSessionLink(s.BackupDir(), s.DefaultProfileDir())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := BindSessionLink(s.BackupDir(), linkSessionID, link, initial, "", SessionBindOptions{}, now); err != nil {
				t.Fatal(err)
			}
			// A Mythos session placed on the default login for want of a
			// Mythos login with room counts as Mythos demand there.
			if err := UpdateSessionLink(s.BackupDir(), linkSessionID, link, now, func(rec *SessionLink) error {
				rec.SharedMythos, rec.Placed = initial == "mythos", true
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := UpdateSessionLink(s.BackupDir(), linkSessionID, link, now, func(rec *SessionLink) error { rec.Family = "mythos"; return nil }); err != nil {
				t.Fatal(err)
			}
			policy := DefaultSessionPolicyResult(s, settings.Default(), now)
			if (policy.Serves != nil) != (initial == "mythos") {
				t.Fatalf("shared login restriction for a %s start: %v", initial, policy.Serves != nil)
			}
		})
	}
}

func TestInterruptedMoveUsesTheRecordForTheVisibleLink(t *testing.T) {
	root, path, source, dest := linkFixture(t)
	records, err := loadDefaultSessionModels(root)
	if err != nil {
		t.Fatal(err)
	}
	before := records[linkSessionID]
	after := before
	link := *before.Link
	link.Target, link.Wanted = dest, "fable"
	after.Link, after.Before, after.Store = &link, &before, "fable"
	records[linkSessionID] = after
	if err := saveSessionModels(root, records); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{source, dest} {
		if want == dest {
			if err := os.Symlink(dest, path+".new"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path+".new", path); err != nil {
				t.Fatal(err)
			}
		}
		got, ok, err := LookupSessionLink(root, linkSessionID)
		if err != nil || !ok || got.Target != want || (got.Wanted == "fable") != (want == dest) {
			t.Fatalf("interrupted move read %+v, %v; want %s", got, err, want)
		}
	}
}

const (
	resumedSessionID = "7a1d0c55-3f0e-4c41-9b0e-2d6f8e1a9c01"
	clearedSessionID = "0c3e9b7a-55d2-4f1e-8a6b-91d0e4c2f7a3"
	nestedSessionID  = "d2b4f6a8-1c3e-4a5b-9d7f-0e2c4a6b8d10"
	endedSessionEnv  = "TYCSWAP_TEST_ENDED_SESSION"
)

// nativeRegistry records this process in Claude Code's session registry as
// running session id.
func nativeRegistry(t *testing.T, id string) {
	t.Helper()
	start, ok := procdetect.ProcStartTime(os.Getpid())
	if !ok {
		t.Fatal("no start time for this process")
	}
	raw, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "sessionId": id, "procStart": start})
	path := filepath.Join(paths.GetClaudeConfigHome(), "sessions", strconv.Itoa(os.Getpid())+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

// endedSession binds id to a link on target in a process that then ends, as
// a session that ran earlier leaves its record.
func endedSession(t *testing.T, id, target, family, scope string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSessionInTheProcessTakesOverItsLink$")
	cmd.Env = append(os.Environ(), endedSessionEnv+"="+strings.Join([]string{id, target, family, scope}, "|"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ended session: %s: %v", out, err)
	}
}

// requireTakenOver: id holds link, the session that held it keeps its record
// without a link, and the log names the take-over.
func requireTakenOver(t *testing.T, root, link, id string, before defaultSessionModel) {
	t.Helper()
	records, err := loadDefaultSessionModels(root)
	if err != nil {
		t.Fatal(err)
	}
	if rec := records[id]; rec.Link == nil || rec.Link.Token != filepath.Base(link) {
		t.Fatalf("session %s holds %+v, want the link %s", id, rec.Link, filepath.Base(link))
	}
	other := records[linkSessionID]
	if other.Link != nil || other.Family != before.Family || other.Store != before.Store || other.SeenAt != before.SeenAt {
		t.Fatalf("the session that held the link: %+v, want %+v without its link", other, before)
	}
	line := "Session " + id[:8] + " took over the link of session " + linkSessionID[:8]
	if log, _ := os.ReadFile(filepath.Join(root, "tycswap.log")); !strings.Contains(string(log), line) {
		t.Fatalf("log %q lacks %q", log, line)
	}
}

func heldRecord(t *testing.T, root string) defaultSessionModel {
	t.Helper()
	records, err := loadDefaultSessionModels(root)
	if err != nil {
		t.Fatal(err)
	}
	return records[linkSessionID]
}

func TestOlderHookRestoringADisplacedBinding(t *testing.T) {
	root, link, _, _ := linkFixture(t)
	nativeRegistry(t, linkSessionID)
	stale := heldRecord(t, root)
	// After the new owner exits, a v0.29.6 hook may write its old link back
	// under the UUID. It preserves the separate displaced row.
	err := saveSessionModels(root, map[string]defaultSessionModel{
		linkSessionID: stale, displacedKey(linkSessionID, os.Getpid()): displacedRecord(stale),
	})
	if err != nil {
		t.Fatal(err)
	}
	if links, err := LinkedSessions(root); err != nil || len(links) != 0 {
		t.Fatalf("tick with a restored stale binding: %+v, %v", links, err)
	}
	if _, err := InspectSessionLink(root, linkSessionID, time.Now()); err == nil {
		t.Fatal("outside session picker revived the old copy")
	}
	if _, err := BindSessionLink(root, linkSessionID, link, "opus", "", SessionBindOptions{}, time.Now()); !errors.Is(err, errDisplaced) {
		t.Fatalf("stale hook: %v", err)
	}
}

func TestSessionLinkInspectorIsolatesRecoveryAndExpiresWithBuild(t *testing.T) {
	root, _, _, _ := linkFixture(t)
	nativeRegistry(t, resumedSessionID)
	preview := SessionLinkInspector(root, time.Now())
	// An in-process resume would take over the original link. Preview must
	// change neither the other row in this build nor its durable record.
	if rec, err := preview(resumedSessionID); err != nil || rec.ID != resumedSessionID {
		t.Fatalf("resume preview: %v", err)
	}
	if rec, err := preview(linkSessionID); err != nil || rec.ID != linkSessionID {
		t.Fatalf("original row after preview: %v", err)
	}
	if _, ok, err := LookupSessionLink(root, resumedSessionID); err != nil || ok {
		t.Fatalf("preview persisted a takeover: %v", err)
	}
	nativeRegistry(t, clearedSessionID)
	if _, err := preview(clearedSessionID); !errors.Is(err, errNoSessionBinding) {
		t.Fatalf("registry changed inside one build: %v", err)
	}
	if rec, err := InspectSessionLink(root, clearedSessionID, time.Now()); err != nil || rec.ID != clearedSessionID {
		t.Fatalf("next build missed new registry: %v", err)
	}
}

// An in-session /resume or /clear runs another session in the process that
// owns the link: the link passes to it once the native registry names it
// for that process, never to a session the registry does not show there.
func TestSessionInTheProcessTakesOverItsLink(t *testing.T) {
	if spec := os.Getenv(endedSessionEnv); spec != "" {
		parts := strings.Split(spec, "|")
		root := paths.GetBackupRoot()
		link, err := CreateSessionLink(root, parts[1])
		if err == nil {
			_, err = BindSessionLink(root, parts[0], link, parts[2], parts[3], SessionBindOptions{}, time.Now())
		}
		if err == nil {
			// The session was placed where it ran.
			err = UpdateSessionLink(root, parts[0], link, time.Now(), func(rec *SessionLink) error { rec.Placed = true; return nil })
		}
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	keep := func(*SessionLink) error { return nil }
	recovery := SessionLinkRecovery{ObservedFamily: "opus"}
	t.Run("the hook of an in-session resume", func(t *testing.T) {
		root, link, source, _ := linkFixture(t)
		endedSession(t, resumedSessionID, source, "opus", "")
		before := heldRecord(t, root)
		nativeRegistry(t, resumedSessionID)
		if _, err := BindSessionLink(root, resumedSessionID, link, "opus", "", SessionBindOptions{}, time.Now()); err != nil {
			t.Fatal(err)
		}
		requireTakenOver(t, root, link, resumedSessionID, before)
	})
	t.Run("the status line after a hook the registry had not caught up with", func(t *testing.T) {
		root, link, source, _ := linkFixture(t)
		endedSession(t, resumedSessionID, source, "opus", "")
		before := heldRecord(t, root)
		nativeRegistry(t, linkSessionID)
		if _, err := BindSessionLink(root, resumedSessionID, link, "opus", "", SessionBindOptions{}, time.Now()); err == nil || !strings.Contains(err.Error(), "already bound to another session") {
			t.Fatalf("hook while the registry names the other session: %v", err)
		}
		nativeRegistry(t, resumedSessionID)
		if err := UpdateSessionLink(root, resumedSessionID, link, time.Now(), keep, recovery); err != nil {
			t.Fatal(err)
		}
		requireTakenOver(t, root, link, resumedSessionID, before)
	})
	t.Run("the status line after /clear", func(t *testing.T) {
		root, link, _, _ := linkFixture(t)
		before := heldRecord(t, root)
		nativeRegistry(t, clearedSessionID)
		if err := UpdateSessionLink(root, clearedSessionID, link, time.Now(), keep, recovery); err != nil {
			t.Fatal(err)
		}
		requireTakenOver(t, root, link, clearedSessionID, before)
	})
	// A resume that had not reached its recorded Mythos login keeps it.
	t.Run("an unreached resume keeps its recorded login", func(t *testing.T) {
		root, _, source, _ := linkFixture(t)
		digest := strings.Repeat("ab", 32)
		mythos := filepath.Join(store.MythosLoginRoot(root), digest)
		if err := os.MkdirAll(mythos, 0700); err != nil {
			t.Fatal(err)
		}
		const resumed = "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b"
		endedSession(t, resumed, mythos, "mythos", "mythos/"+digest)
		held, err := CreateSessionLink(root, source)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BindSessionLink(root, resumed, held, "mythos", "", SessionBindOptions{}, time.Now()); err != nil {
			t.Fatal(err)
		}
		nativeRegistry(t, clearedSessionID)
		if err := UpdateSessionLink(root, clearedSessionID, held, time.Now(), keep, recovery); err != nil {
			t.Fatal(err)
		}
		if scope, err := SessionBinding(root, resumed); err != nil || scope != "mythos/"+digest {
			t.Fatalf("the resume's binding after the take-over: %q, %v", scope, err)
		}
		if _, linked, err := LookupSessionLink(root, resumed); linked || err != nil {
			t.Fatalf("the resume kept a link: %v", err)
		}
	})
	for name, registry := range map[string]string{"the registry names the session that holds it": linkSessionID, "no registry entry": ""} {
		t.Run("a session the registry does not show: "+name, func(t *testing.T) {
			root, link, source, _ := linkFixture(t)
			if registry != "" {
				nativeRegistry(t, registry)
			}
			endedSession(t, resumedSessionID, source, "opus", "")
			for _, id := range []string{nestedSessionID, resumedSessionID} {
				if _, err := BindSessionLink(root, id, link, "opus", "", SessionBindOptions{}, time.Now()); err == nil {
					t.Fatalf("%s bound the link of another session", id)
				}
				if err := UpdateSessionLink(root, id, link, time.Now(), keep, recovery); err == nil {
					t.Fatalf("%s's status line bound the link of another session", id)
				}
			}
			if saved, ok, err := LookupSessionLink(root, linkSessionID); err != nil || !ok || saved.Token != filepath.Base(link) {
				t.Fatalf("the session that holds the link lost it: %+v %v %v", saved, ok, err)
			}
		})
	}
	t.Run("a damaged record keeps its link", func(t *testing.T) {
		root, link, _, _ := linkFixture(t)
		record := filepath.Join(root, defaultModelsFile)
		raw, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		damaged := strings.Replace(string(raw), `"procStart":"`, `"procStart":"9`, 1)
		if err := os.WriteFile(record, []byte(damaged), 0600); err != nil {
			t.Fatal(err)
		}
		nativeRegistry(t, clearedSessionID)
		if _, err := BindSessionLink(root, clearedSessionID, link, "opus", "", SessionBindOptions{}, time.Now()); err == nil {
			t.Fatal("took the link of a damaged record")
		}
	})
	// The link a session's record names is still its own while its process runs.
	t.Run("a live saved link", func(t *testing.T) {
		root, link, source, _ := linkFixture(t)
		own, err := CreateSessionLink(root, source)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BindSessionLink(root, resumedSessionID, own, "opus", "", SessionBindOptions{}, time.Now()); err != nil {
			t.Fatal(err)
		}
		nativeRegistry(t, resumedSessionID)
		if err := UpdateSessionLink(root, resumedSessionID, link, time.Now(), keep, recovery); err == nil || !strings.Contains(err.Error(), "does not own this link") {
			t.Fatalf("status line with another live link: %v", err)
		}
	})
}
