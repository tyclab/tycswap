package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/platform"
)

func TestStoreSlotsSnapshotsAndKeychainFallback(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agy")
	fk := keychain.NewFake()
	st := New(Options{Root: root, Keychain: fk, Platform: platform.MacOS})

	s1, err := st.UpsertSlot("consumer::a@example.com", Upsert{Email: "a@example.com", Plan: "Google AI Pro"})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := st.UpsertSlot("consumer::b@example.com", Upsert{Email: "b@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if s1.Number != "1" || s2.Number != "2" {
		t.Fatalf("numbers = %s, %s", s1.Number, s2.Number)
	}

	small := map[string]any{"token": map[string]any{"access_token": "small"}}
	if err := st.WriteSnapshot(s1.AccountKey, small); err != nil {
		t.Fatal(err)
	}
	if got := st.ReadSnapshot(s1.AccountKey); got == nil {
		t.Fatal("expected small snapshot from fake keychain")
	}

	large := map[string]any{"token": map[string]any{"access_token": strings.Repeat("x", 5000)}}
	if err := st.WriteSnapshot(s1.AccountKey, large); err != nil {
		t.Fatal(err)
	}
	if got := st.ReadSnapshot(s1.AccountKey); got == nil {
		t.Fatal("expected large snapshot from file fallback")
	}

	if err := st.SetAlias(s2.AccountKey, "backup"); err != nil {
		t.Fatal(err)
	}
	if got := st.SlotForKey(s2.AccountKey); got == nil || got.Alias != "backup" {
		t.Fatalf("unexpected updated slot: %#v", got)
	}

	removed, err := st.RemoveSlot(s1.AccountKey)
	if err != nil || !removed {
		t.Fatalf("RemoveSlot = %v, %v", removed, err)
	}
	s3, err := st.UpsertSlot("consumer::c@example.com", Upsert{Email: "c@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if s3.Number != "1" {
		t.Fatalf("expected lowest free slot 1 reused, got %s", s3.Number)
	}
}

func TestStoreRefusesCorruptSequence(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agy")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sequence.json"), []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := New(Options{Root: root, Platform: platform.Linux})
	_, err := st.UpsertSlot("consumer::a@example.com", Upsert{Email: "a@example.com"})
	if !errors.Is(err, ErrCorruptRegistry) {
		t.Fatalf("expected ErrCorruptRegistry, got %v", err)
	}
}

func TestPurgeSlotsPropagatesReadErrors(t *testing.T) {
	t.Run("directory at sequence.json returns error", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "agy")
		if err := os.MkdirAll(filepath.Join(root, "sequence.json"), 0o700); err != nil {
			t.Fatal(err)
		}
		st := New(Options{Root: root, Keychain: keychain.NewFake(), Platform: platform.MacOS})
		slots, err := st.PurgeSlots()
		if err == nil {
			t.Fatalf("PurgeSlots() = (%+v, nil), want read error", slots)
		}
	})

	t.Run("unreadable sequence.json returns error", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("chmod 0000 test requires non-root POSIX")
		}
		root := filepath.Join(t.TempDir(), "agy")
		st := New(Options{Root: root, Keychain: keychain.NewFake(), Platform: platform.MacOS})
		if _, err := st.UpsertSlot("consumer::a@example.com", Upsert{Email: "a@example.com"}); err != nil {
			t.Fatal(err)
		}
		seq := filepath.Join(root, "sequence.json")
		if err := os.Chmod(seq, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(seq, 0o600) })
		slots, err := st.PurgeSlots()
		if err == nil {
			t.Fatalf("PurgeSlots() = (%+v, nil), want permission error", slots)
		}
	})

	t.Run("missing and whitespace-only sequence.json return nil", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "agy")
		st := New(Options{Root: root, Keychain: keychain.NewFake(), Platform: platform.MacOS})
		if slots, err := st.PurgeSlots(); err != nil || slots != nil {
			t.Fatalf("missing PurgeSlots() = (%+v, %v), want (nil, nil)", slots, err)
		}
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "sequence.json"), []byte(" \n\t "), 0o600); err != nil {
			t.Fatal(err)
		}
		if slots, err := st.PurgeSlots(); err != nil || slots != nil {
			t.Fatalf("empty PurgeSlots() = (%+v, %v), want (nil, nil)", slots, err)
		}
	})
}
