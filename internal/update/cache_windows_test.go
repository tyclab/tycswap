//go:build windows

package update

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLatest_DoesNotWriteCacheOnWindows(t *testing.T) {
	releaseServer(t, "v0.9.0")

	emptyDir := t.TempDir()
	tag, err := (Checker{CacheDir: emptyDir, Clk: fakeAt(1000)}).Latest(context.Background())
	if err != nil || tag != "v0.9.0" {
		t.Fatalf("Latest (empty dir) = %q, %v", tag, err)
	}
	if _, err := os.Stat(filepath.Join(emptyDir, "update_check.json")); !os.IsNotExist(err) {
		t.Fatalf("Latest created update_check.json on Windows: %v", err)
	}

	seededDir := t.TempDir()
	cachePath := filepath.Join(seededDir, "update_check.json")
	seed := []byte(`{"timestamp":100,"data":"v0.1.0"}` + "\n")
	if err := os.WriteFile(cachePath, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	tag, err = (Checker{CacheDir: seededDir, Clk: fakeAt(2000)}).Latest(context.Background())
	if err != nil || tag != "v0.9.0" {
		t.Fatalf("Latest (seeded dir) = %q, %v", tag, err)
	}
	got, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read seeded cache: %v", err)
	}
	if !bytes.Equal(got, seed) {
		t.Fatalf("update_check.json modified on Windows: got %q, want %q", got, seed)
	}
}
