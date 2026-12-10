package transfer

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/store"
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

	var out bytes.Buffer
	ran, err := Purge(dst, true, nil, &out)
	if err != nil || !ran {
		t.Fatalf("Purge = %v, %v", ran, err)
	}
}
