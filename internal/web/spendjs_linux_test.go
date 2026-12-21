//go:build linux

package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestSpendJS runs the embedded spend.js against a fake DOM with counting
// spies on its requests and timers (testdata/spend.cjs).
func TestSpendJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; spend.js test skipped")
	}
	dir := t.TempDir()
	for _, name := range []string{"spend.js", "index.html"} {
		src, err := staticFS.ReadFile("static/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(node, "testdata/spend.cjs", filepath.Join(dir, "spend.js"), filepath.Join(dir, "index.html")).CombinedOutput()
	if err != nil {
		t.Fatalf("spend.js failed: %v\n%s", err, out)
	}
}
