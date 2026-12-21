//go:build linux

package update

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/platform"
)

func TestLatest_ReportsTagAndRefreshesCache(t *testing.T) {
	srv := releaseServer(t, "v0.9.0")
	dir := t.TempDir()
	c := Checker{CacheDir: dir, Clk: fakeAt(1000)}
	tag, err := c.Latest(context.Background())
	if err != nil || tag != "v0.9.0" {
		t.Fatalf("Latest = %q, %v", tag, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "update_check.json"))
	if err != nil {
		t.Fatalf("cache not written: %v", err)
	}
	var cached struct {
		Data any `json:"data"`
	}
	if json.Unmarshal(raw, &cached) != nil || cached.Data != "v0.9.0" {
		t.Errorf("cache = %s", raw)
	}
	srv.Close()
	if msg := c.CheckForUpdate("", "v0.2.0", platform.Linux); !strings.Contains(msg, "0.9.0") {
		t.Errorf("CheckForUpdate after Latest = %q", msg)
	}
}
