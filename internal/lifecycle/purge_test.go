package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	agy "github.com/tyclab/tycswap/internal/agy/store"
	codex "github.com/tyclab/tycswap/internal/codex/store"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/storenames"
)

// TestPurgeConfirmed removes data while preserving coordination files.
func TestPurgeConfirmed(t *testing.T) {
	s := newStore(t)
	seed(t, s, ip(1), switchable("1", "a@example.com"))
	answerYes(t)
	if err := Purge(s); err != nil {
		t.Fatalf("Purge: %v", err)
	}
	entries, err := os.ReadDir(s.BackupDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != ".lock" && entry.Name() != "routing.lock" {
			t.Errorf("data survived purge: %s", entry.Name())
		}
	}
}

// TestPurgeCancelled: "n" leaves everything.
func TestPurgeCancelled(t *testing.T) {
	s := newStore(t)
	seed(t, s, ip(1), switchable("1", "a@example.com"))
	withPrompter(t, &fakePrompter{prompts: []promptResp{{val: "n", ok: true}}})
	if err := Purge(s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.BackupDir()); err != nil {
		t.Errorf("backup dir removed despite cancel: %v", err)
	}
}

// TestPurgeSweepsLegacyNone: purge unlinks the legacy account-None credential
// alias and reports it before removing the tree.
func TestPurgeSweepsLegacyNone(t *testing.T) {
	s := newStore(t)
	seed(t, s, ip(3), acct{num: "3", email: "key@example.com", creds: "x", config: "y"})
	noneFile := filepath.Join(s.CredentialsDir, storenames.CredsFile("None", "key@example.com"))
	if err := os.WriteFile(noneFile, []byte("c3RhbGU="), 0o600); err != nil {
		t.Fatal(err)
	}
	out := captureOut(t)
	answerYes(t)
	if err := Purge(s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Credential file: "+storenames.CredsFile("None", "key@example.com")) {
		t.Errorf("legacy account-None sweep not reported:\n%s", out.String())
	}
}

// TestPurgeRefusesTraversalEmail: a roster email a file name cannot carry
// is refused, naming the slot, before any path is built from it: nothing
// inside the store is removed, and a file where the raw name would resolve,
// above the store, is never touched.
func TestPurgeRefusesTraversalEmail(t *testing.T) {
	s := newStore(t)
	seed(t, s, ip(1), switchable("1", "a@example.com"))
	const evil = "a/../../../x"
	outside := filepath.Clean(filepath.Join(s.CredentialsDir, storenames.CredsFile("1", evil)))
	if strings.HasPrefix(outside, s.BackupDir()+string(filepath.Separator)) {
		t.Fatalf("%s does not leave the store", outside)
	}
	if err := os.WriteFile(outside, []byte("not tycswap's"), 0o600); err != nil {
		t.Fatal(err)
	}
	roster := `{"accounts":{"1":{"email":"a@example.com"},"2":{"email":"` + evil + `"}},"sequence":[1,2]}`
	if err := os.WriteFile(s.SequenceFile, []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	out := captureOut(t)
	answerYes(t)
	err := Purge(s)
	if errKind(err) != "ValidationError" || !strings.Contains(err.Error(), "Slot 2 ") {
		t.Fatalf("Purge = %v, want a ValidationError naming slot 2", err)
	}
	if strings.Contains(out.String(), "Are you sure") {
		t.Error("the user was prompted before the roster was refused")
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "not tycswap's" {
		t.Errorf("the file outside the store was touched: %q, %v", b, err)
	}
	if _, err := os.Stat(s.BackupDir()); err != nil {
		t.Errorf("the store was removed despite the refusal: %v", err)
	}
	// Through the store, which reads the backup wherever the platform keeps
	// it: a file, or on macOS a Keychain item.
	if got, _ := s.ReadAccountCredentials("1", "a@example.com"); got != switchable("1", "a@example.com").creds {
		t.Errorf("slot 1's credential was removed: %q", got)
	}
}

// TestPurgeRefusesLiveSession: a live session-mode instance blocks purge.
func TestPurgeRefusesLiveSession(t *testing.T) {
	s := newStore(t)
	seed(t, s, ip(1), switchable("1", "a@example.com"))
	sessionsDir := filepath.Join(s.SessionDir("1", "a@example.com"), "sessions")
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"pid": ` + strconv.Itoa(os.Getpid()) + `}`)
	if err := os.WriteFile(filepath.Join(sessionsDir, "self.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if errKind(Purge(s)) != "SessionError" {
		t.Fatal("want SessionError while a live session is running")
	}
}

// TestPurgeRemovesKeychainBackupsAndTheirPrev: on macOS, purge deletes each
// slot's Keychain backup and its retained .prev generation, for the slot's
// name and the legacy account-None alias, through the store's Keychain
// client, and reports every one; an item of another service stays.
func TestPurgeRemovesKeychainBackupsAndTheirPrev(t *testing.T) {
	kc := keychain.NewFake()
	s := newStoreOpts(t, store.Options{Keychain: kc})
	s.Platform = platform.MacOS
	seed(t, s, ip(1), switchable("1", "a@example.com"))
	const email = "a@example.com"
	ours := []string{
		storenames.KeychainAccount("1", email), storenames.KeychainAccountPrev("1", email),
		storenames.KeychainAccount("None", email), storenames.KeychainAccountPrev("None", email),
	}
	for _, name := range ours {
		kc.Seed(keychain.BackupService, name, "secret "+name)
	}
	kc.Seed("other-tool", "account-1-"+email, "not ours")

	out := captureOut(t)
	answerYes(t)
	if err := Purge(s); err != nil {
		t.Fatalf("Purge: %v", err)
	}
	for _, name := range ours {
		if kc.Exists(keychain.BackupService, name) {
			t.Errorf("Keychain item %s survived purge", name)
		}
		if !strings.Contains(out.String(), "Credential: "+name) {
			t.Errorf("removal of %s not reported:\n%s", name, out.String())
		}
	}
	if !kc.Exists("other-tool", "account-1-"+email) {
		t.Error("purge deleted another service's item")
	}
}

type purgeKeychain struct {
	*keychain.Fake
	failService string
}

func (k *purgeKeychain) Delete(service, account string) error {
	if service == k.failService {
		return os.ErrPermission
	}
	return k.Fake.Delete(service, account)
}

func TestPurgeProviderKeychainSnapshots(t *testing.T) {
	kc := &purgeKeychain{Fake: keychain.NewFake(), failService: keychain.AgyService}
	s := newStoreOpts(t, store.Options{Keychain: kc})
	s.Platform = platform.MacOS
	a := agy.New(agy.Options{Keychain: kc, Platform: s.Platform})
	c := codex.New(codex.Options{Keychain: kc, Platform: s.Platform})
	const ak, ck = "consumer::a@example.com", "user::workspace"
	if _, err := a.UpsertSlot(ak, agy.Upsert{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UpsertSlot(ck, codex.Upsert{Email: "c@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := a.WriteSnapshot(ak, map[string]any{"fixture": true}); err != nil {
		t.Fatal(err)
	}
	if err := c.WriteSnapshot(ck, map[string]any{"fixture": true}); err != nil {
		t.Fatal(err)
	}
	kc.Seed(keychain.AgyService, "unrelated", "untouched")
	answerYes(t)
	if err := Purge(s); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("purge with a failed Keychain delete returned %v", err)
	}
	if len(a.Slots()) != 1 || a.ReadSnapshot(ak) == nil {
		t.Fatal("failed purge lost the Agy snapshot or its registry")
	}
	beforeLocks := map[string]os.FileInfo{}
	for _, dir := range []string{a.Root(), c.Root()} {
		info, err := os.Stat(filepath.Join(dir, ".lock"))
		if err != nil {
			t.Fatal(err)
		}
		beforeLocks[dir] = info
	}
	kc.failService = ""
	answerYes(t)
	if err := Purge(s); err != nil {
		t.Fatal(err)
	}
	if a.ReadSnapshot(ak) != nil || c.ReadSnapshot(ck) != nil {
		t.Fatal("provider snapshot survived purge")
	}
	for _, dir := range []string{a.Root(), c.Root()} {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 || entries[0].Name() != ".lock" {
			t.Fatalf("expected only the provider lock in %s, got %v, %v", dir, entries, err)
		}
		if after, err := os.Stat(filepath.Join(dir, ".lock")); err != nil || !os.SameFile(beforeLocks[dir], after) {
			t.Fatalf("provider lock replaced in %s: %v", dir, err)
		}
	}
	out := captureOut(t)
	answerYes(t)
	if err := Purge(s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No tycswap data found to remove.") {
		t.Fatalf("second purge reported unexpected removals:\n%s", out.String())
	}
	if !kc.Exists(keychain.AgyService, "unrelated") {
		t.Fatal("purge deleted an unrelated Keychain entry")
	}
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable on Windows: %v", err)
		}
		t.Fatal(err)
	}
}

func TestPurgeProviderUnderSymlinkedRootAndGuards(t *testing.T) {
	t.Run("symlinked root", func(t *testing.T) {
		kc := keychain.NewFake()
		s := newStoreOpts(t, store.Options{Keychain: kc})
		realDir := filepath.Join(t.TempDir(), "real-store")
		if err := os.MkdirAll(realDir, 0o700); err != nil {
			t.Fatal(err)
		}
		origDir := s.BackupDir()
		if err := os.RemoveAll(origDir); err != nil {
			t.Fatal(err)
		}
		symlinkOrSkip(t, realDir, origDir)
		s2, err := store.New(store.Options{Keychain: kc})
		if err != nil {
			t.Fatal(err)
		}
		s2.Platform = platform.MacOS
		if err := s2.SetupDirectories(); err != nil {
			t.Fatal(err)
		}
		c := codex.New(codex.Options{Keychain: kc, Platform: platform.MacOS})
		const ck = "user::workspace"
		if _, err := c.UpsertSlot(ck, codex.Upsert{Email: "c@example.com"}); err != nil {
			t.Fatal(err)
		}
		if err := c.WriteSnapshot(ck, map[string]any{"fixture": true}); err != nil {
			t.Fatal(err)
		}
		answerYes(t)
		if err := Purge(s2); err != nil {
			t.Fatalf("purge under symlinked root failed: %v", err)
		}
		if c.ReadSnapshot(ck) != nil {
			t.Fatal("codex snapshot survived purge under symlinked root")
		}
		entries, err := os.ReadDir(c.Root())
		if err != nil || len(entries) != 1 || entries[0].Name() != ".lock" {
			t.Fatalf("expected only the provider lock in %s, got %v, %v", c.Root(), entries, err)
		}
	})

	t.Run("stray regular file removed", func(t *testing.T) {
		kc := keychain.NewFake()
		s := newStoreOpts(t, store.Options{Keychain: kc})
		s.Platform = platform.MacOS
		stray := filepath.Join(s.BackupDir(), "agy")
		if err := os.WriteFile(stray, []byte("stray"), 0o600); err != nil {
			t.Fatal(err)
		}
		answerYes(t)
		if err := Purge(s); err != nil {
			t.Fatalf("purge with stray regular file failed: %v", err)
		}
		if _, err := os.Lstat(stray); !os.IsNotExist(err) {
			t.Fatalf("stray file survived purge: %v", err)
		}
	})

	t.Run("symlinked provider dir refused", func(t *testing.T) {
		kc := keychain.NewFake()
		s := newStoreOpts(t, store.Options{Keychain: kc})
		s.Platform = platform.MacOS
		outside := filepath.Join(t.TempDir(), "outside-codex")
		c := codex.New(codex.Options{Root: outside, Keychain: kc, Platform: platform.MacOS})
		const ck = "user::workspace"
		if _, err := c.UpsertSlot(ck, codex.Upsert{Email: "c@example.com"}); err != nil {
			t.Fatal(err)
		}
		if err := c.WriteSnapshot(ck, map[string]any{"fixture": true}); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(s.BackupDir(), "codex")
		symlinkOrSkip(t, outside, link)
		answerYes(t)
		if err := Purge(s); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("purge with symlinked provider dir = %v, want symlink refusal", err)
		}
		if _, err := os.Lstat(link); err != nil {
			t.Fatalf("refused purge removed the symlink: %v", err)
		}
		if c.ReadSnapshot(ck) == nil {
			t.Fatal("refused purge deleted the outside snapshot")
		}
	})

	t.Run("symlinked sequence rejected", func(t *testing.T) {
		kc := keychain.NewFake()
		s := newStoreOpts(t, store.Options{Keychain: kc})
		s.Platform = platform.MacOS
		outside := filepath.Join(t.TempDir(), "secret.json")
		if err := os.WriteFile(outside, []byte(`{"accounts":{}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		agyDir := filepath.Join(s.BackupDir(), "agy")
		if err := os.MkdirAll(agyDir, 0o700); err != nil {
			t.Fatal(err)
		}
		symlinkOrSkip(t, outside, filepath.Join(agyDir, "sequence.json"))
		answerYes(t)
		if err := Purge(s); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("purge with symlinked sequence.json = %v, want symlink refusal", err)
		}
		if _, err := os.Stat(outside); err != nil {
			t.Fatalf("outside target touched: %v", err)
		}
	})
}

func TestPurgeProviderLocksAndPreservesLockOnLinux(t *testing.T) {
	s := newStore(t)
	s.Platform = platform.Linux
	a := agy.New(agy.Options{Platform: platform.Linux})
	c := codex.New(codex.Options{Platform: platform.Linux})
	if _, err := a.UpsertSlot("consumer::a@example.com", agy.Upsert{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.UpsertSlot("user::workspace", codex.Upsert{Email: "c@example.com"}); err != nil {
		t.Fatal(err)
	}
	beforeLocks := map[string]os.FileInfo{}
	for _, dir := range []string{a.Root(), c.Root()} {
		info, err := os.Stat(filepath.Join(dir, ".lock"))
		if err != nil {
			t.Fatal(err)
		}
		beforeLocks[dir] = info
	}

	// A held provider lock serializes full purge instead of racing unlocked.
	lk := c.Lock()
	ok, err := lk.Acquire(time.Second)
	if err != nil || !ok {
		t.Fatalf("acquire codex lock: ok=%v err=%v", ok, err)
	}
	answerYes(t)
	done := make(chan error, 1)
	go func() { done <- Purge(s) }()
	select {
	case err := <-done:
		lk.Release()
		t.Fatalf("purge finished (%v) while codex lock was held", err)
	case <-time.After(300 * time.Millisecond):
	}
	if len(c.Slots()) != 1 {
		lk.Release()
		t.Fatal("locked codex store lost its slot")
	}
	if err := lk.Release(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Purge on Linux after unlock: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Purge still blocked after codex lock was released")
	}
	for _, dir := range []string{a.Root(), c.Root()} {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 || entries[0].Name() != ".lock" {
			t.Fatalf("expected only .lock in %s, got %v, %v", dir, entries, err)
		}
		if after, err := os.Stat(filepath.Join(dir, ".lock")); err != nil || !os.SameFile(beforeLocks[dir], after) {
			t.Fatalf("provider lock replaced in %s: %v", dir, err)
		}
	}

	// A repeat purge reports nothing left to remove.
	out := captureOut(t)
	answerYes(t)
	if err := Purge(s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No tycswap data found to remove.") {
		t.Fatalf("second purge reported unexpected removals:\n%s", out.String())
	}

	// Symlinked provider directory is refused on Linux too.
	s2 := newStore(t)
	s2.Platform = platform.Linux
	outside := filepath.Join(t.TempDir(), "outside-codex")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, outside, filepath.Join(s2.BackupDir(), "codex"))
	answerYes(t)
	if err := Purge(s2); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Linux purge with symlinked codex dir = %v, want symlink refusal", err)
	}
}
