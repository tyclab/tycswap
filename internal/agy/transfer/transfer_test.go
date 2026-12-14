package transfer

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/store"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/platform"
)

func TestExportImportAndPurgeGuard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	agyHome := filepath.Join(home, ".gemini", "antigravity-cli")

	srcRoot := filepath.Join(t.TempDir(), "src-store")
	src := store.New(store.Options{Root: srcRoot, Platform: platform.Linux})
	key := "consumer::one@example.com"
	if _, err := src.UpsertSlot(key, store.Upsert{Email: "one@example.com", Plan: "Google AI Pro", ProjectID: "proj-1"}); err != nil {
		t.Fatal(err)
	}
	_ = src.SetAlias(key, "work")
	if err := src.WriteSnapshot(key, map[string]any{
		"token":          map[string]any{"access_token": "tok", "refresh_token": "rt"},
		"id_token_email": "one@example.com",
	}); err != nil {
		t.Fatal(err)
	}

	bundlePath := filepath.Join(t.TempDir(), "agy-export.json")
	n, err := Export(src, bundlePath, "", nil)
	if err != nil || n != 1 {
		t.Fatalf("Export = %d, %v", n, err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(bundlePath)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("export mode = %o, want 0600", fi.Mode().Perm())
		}
	}

	dst := store.New(store.Options{Root: filepath.Join(t.TempDir(), "dst-store"), Platform: platform.Linux})
	imported, err := Import(dst, bundlePath, false, nil)
	if err != nil || imported != 1 {
		t.Fatalf("Import = %d, %v", imported, err)
	}
	slots := dst.Slots()
	if len(slots) != 1 || slots[0].Alias != "work" || slots[0].ProjectID != "proj-1" {
		t.Fatalf("unexpected imported slots: %#v", slots)
	}

	// An account already in the store keeps its stored login unless --force.
	_ = dst.WriteSnapshot(key, map[string]any{"token": map[string]any{"access_token": "kept", "refresh_token": "rt"}, "id_token_email": "one@example.com"})
	if n, err := Import(dst, bundlePath, false, nil); err != nil || n != 0 || authfile.AccessToken(dst.ReadSnapshot(key)) != "kept" {
		t.Fatalf("re-import without --force = %d, %v, stored token %q", n, err, authfile.AccessToken(dst.ReadSnapshot(key)))
	}
	if n, err := Import(dst, bundlePath, true, nil); err != nil || n != 1 || len(dst.Slots()) != 1 || authfile.AccessToken(dst.ReadSnapshot(key)) != "tok" {
		t.Fatalf("re-import with --force = %d, %v, %d slots, stored token %q", n, err, len(dst.Slots()), authfile.AccessToken(dst.ReadSnapshot(key)))
	}

	codexBundle := `{"version":1,"provider":"codex","accounts":[{"accountKey":"u::a","auth":{}}]}`
	if _, err := Import(dst, "-", false, strings.NewReader(codexBundle)); err == nil {
		t.Fatal("expected non-agy provider export to be rejected")
	}

	badStore := store.New(store.Options{Root: agyHome, Platform: platform.Linux})
	if _, err := Purge(badStore, true, nil, &bytes.Buffer{}); err == nil {
		t.Fatal("expected guardRoot to refuse purging agy home")
	}

	beforeLock, err := os.Stat(filepath.Join(dst.Root(), ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	ran, err := Purge(dst, true, nil, &out)
	if err != nil || !ran {
		t.Fatalf("Purge = %v, %v", ran, err)
	}
	entries, err := os.ReadDir(dst.Root())
	if err != nil || len(entries) != 1 || entries[0].Name() != ".lock" {
		t.Fatalf("expected only .lock in %s, got %v, %v", dst.Root(), entries, err)
	}
	if afterLock, err := os.Stat(filepath.Join(dst.Root(), ".lock")); err != nil || !os.SameFile(beforeLock, afterLock) {
		t.Fatalf(".lock inode changed: %v", err)
	}
	out.Reset()
	ran, err = Purge(dst, false, strings.NewReader("n\n"), &out)
	if err != nil || ran || !strings.Contains(out.String(), "No tycswap Agy data") {
		t.Fatalf("lock-only store: ran=%v err=%v out=%q", ran, err, out.String())
	}
	if err := os.Remove(filepath.Join(dst.Root(), ".lock")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dst.Root(), ".lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	ran, err = Purge(dst, true, nil, &out)
	if err == nil || ran {
		t.Fatalf("dir at .lock: ran=%v err=%v out=%q, want refusal", ran, err, out.String())
	}
	if err := os.Remove(filepath.Join(dst.Root(), ".lock")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dst.Root(), ".lock")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable on Windows: %v", err)
		}
		t.Fatal(err)
	}
	out.Reset()
	ran, err = Purge(dst, true, nil, &out)
	if err == nil || ran {
		t.Fatalf("symlink at .lock: ran=%v err=%v out=%q, want refusal", ran, err, out.String())
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "keep" {
		t.Fatalf("symlink target touched: %q, %v", b, err)
	}
}

func TestPurgeRespectsLockCorruptRegistryAndRemovalErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	t.Run("held lock serializes purge", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "agy-store")
		st := store.New(store.Options{Root: root, Platform: platform.Linux})
		if _, err := st.UpsertSlot("consumer::a@example.com", store.Upsert{Email: "a@example.com"}); err != nil {
			t.Fatal(err)
		}
		lk := st.Lock()
		ok, err := lk.Acquire(time.Second)
		if err != nil || !ok {
			t.Fatalf("acquire lock: ok=%v err=%v", ok, err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := Purge(st, true, nil, &bytes.Buffer{})
			done <- err
		}()
		select {
		case err := <-done:
			lk.Release()
			t.Fatalf("Purge finished (%v) while lock was held", err)
		case <-time.After(300 * time.Millisecond):
		}
		if len(st.Slots()) != 1 {
			lk.Release()
			t.Fatal("locked store lost slots")
		}
		if err := lk.Release(); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Purge after unlock = %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Purge still blocked after lock release")
		}
		if len(st.Slots()) != 0 {
			t.Fatal("store still has slots after purge")
		}
	})

	t.Run("corrupt sequence refuses macOS purge", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "agy-store")
		kc := keychain.NewFake()
		st := store.New(store.Options{Root: root, Keychain: kc, Platform: platform.MacOS})
		const key = "consumer::a@example.com"
		if _, err := st.UpsertSlot(key, store.Upsert{Email: "a@example.com"}); err != nil {
			t.Fatal(err)
		}
		if err := st.WriteSnapshot(key, map[string]any{"fixture": true}); err != nil {
			t.Fatal(err)
		}
		seq := filepath.Join(root, "sequence.json")
		if err := os.WriteFile(seq, []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}
		if ran, err := Purge(st, true, nil, &bytes.Buffer{}); err == nil || ran {
			t.Fatalf("macOS Purge with corrupt sequence.json = (%v, %v), want error", ran, err)
		}
		if !kc.Exists(store.KeychainService, authfile.FileKey(key)) {
			t.Fatal("keychain snapshot was removed despite corrupt sequence.json")
		}
		if _, err := os.Stat(seq); err != nil {
			t.Fatalf("corrupt sequence.json removed before keychain cleanup: %v", err)
		}
	})

	t.Run("unreadable sequence refuses macOS purge", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "agy-store")
		kc := keychain.NewFake()
		st := store.New(store.Options{Root: root, Keychain: kc, Platform: platform.MacOS})
		const key = "consumer::a@example.com"
		if _, err := st.UpsertSlot(key, store.Upsert{Email: "a@example.com"}); err != nil {
			t.Fatal(err)
		}
		if err := st.WriteSnapshot(key, map[string]any{"fixture": true}); err != nil {
			t.Fatal(err)
		}
		seq := filepath.Join(root, "sequence.json")
		if err := os.Remove(seq); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(seq, 0o700); err != nil {
			t.Fatal(err)
		}
		if ran, err := Purge(st, true, nil, &bytes.Buffer{}); err == nil || ran {
			t.Fatalf("macOS Purge with unreadable sequence.json = (%v, %v), want error", ran, err)
		}
		if !kc.Exists(store.KeychainService, authfile.FileKey(key)) {
			t.Fatal("keychain snapshot was removed despite unreadable sequence.json")
		}
		if _, err := os.Stat(seq); err != nil {
			t.Fatalf("unreadable sequence.json removed before keychain cleanup: %v", err)
		}
	})

	t.Run("remove error is propagated", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("chmod read-only test requires non-root POSIX")
		}
		root := filepath.Join(t.TempDir(), "agy-store")
		st := store.New(store.Options{Root: root, Platform: platform.Linux})
		if _, err := st.UpsertSlot("consumer::a@example.com", store.Upsert{Email: "a@example.com"}); err != nil {
			t.Fatal(err)
		}
		roDir := filepath.Join(root, "locked-subdir")
		if err := os.MkdirAll(roDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(roDir, "keep"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(roDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) })
		var out bytes.Buffer
		if ran, err := Purge(st, true, nil, &out); err == nil || ran {
			t.Fatalf("Purge with unremovable subdir = (%v, %v), want error", ran, err)
		}
		if strings.Contains(out.String(), "Removed ") {
			t.Fatalf("reported removal despite error: %q", out.String())
		}
	})
}
