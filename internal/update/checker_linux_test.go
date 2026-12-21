//go:build linux

package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/testutil"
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

func TestCheckForUpdate_NewerVersionAvailable(t *testing.T) {
	releaseServer(t, "v0.3.0")

	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
	msg := c.CheckForUpdate("", "v0.2.0", platform.Linux)
	want := "A newer version of tycswap is available (0.3.0). You are using 0.2.0. " +
		"Run `tycswap upgrade` for upgrade instructions."
	if msg != want {
		t.Errorf("CheckForUpdate = %q, want %q", msg, want)
	}
}

func TestCheckForUpdate_UpToDate(t *testing.T) {
	releaseServer(t, "v0.2.0")

	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
	if msg := c.CheckForUpdate("", "v0.2.0", platform.Linux); msg != "" {
		t.Errorf("CheckForUpdate at same version = %q, want \"\"", msg)
	}
}

func TestCheckForUpdate_SemverCompareTable(t *testing.T) {
	cases := []struct {
		name       string
		latest     string
		current    string
		wantNotice bool
	}{
		{"newer patch", "v0.2.1", "v0.2.0", true},
		{"newer minor", "v0.3.0", "v0.2.9", true},
		{"newer major", "v1.0.0", "v0.9.9", true},
		{"same version", "v0.2.0", "v0.2.0", false},
		{"older version", "v0.1.0", "v0.2.0", false},
		{"pre-release current, newer release available", "v0.22.0", "v0.22.0-beta.1", true},
		{"pre-release current, same release not newer", "v0.22.0-beta.1", "v0.22.0-beta.1", false},
		{"pre-release latest newer than release current", "v0.23.0-beta.1", "v0.22.0", true},
		{"invalid latest (no v prefix, e.g. legacy Python data)", "0.21.0", "v0.2.0", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			releaseServer(t, tc.latest)

			c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
			msg := c.CheckForUpdate("", tc.current, platform.Linux)
			if (msg != "") != tc.wantNotice {
				t.Errorf("CheckForUpdate(latest=%s, current=%s) = %q, wantNotice=%v",
					tc.latest, tc.current, msg, tc.wantNotice)
			}
		})
	}
}

func TestCheckForUpdate_FetchFailureNoNotice(t *testing.T) {
	releaseServer(t, "")

	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
	if msg := c.CheckForUpdate("", "v0.1.0", platform.Linux); msg != "" {
		t.Errorf("CheckForUpdate on fetch failure = %q, want \"\"", msg)
	}
}

func TestCheckForUpdate_UnreachableEndpointNoNotice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	withReleasesURL(t, url)

	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
	if msg := c.CheckForUpdate("", "v0.1.0", platform.Linux); msg != "" {
		t.Errorf("CheckForUpdate on unreachable endpoint = %q, want \"\"", msg)
	}
}

func TestCheckForUpdate_TimeoutNoNotice(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(block) })
	withReleasesURL(t, srv.URL)

	prevTimeout := FetchTimeout
	FetchTimeout = 20 * time.Millisecond
	t.Cleanup(func() { FetchTimeout = prevTimeout })

	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
	if msg := c.CheckForUpdate("", "v0.1.0", platform.Linux); msg != "" {
		t.Errorf("CheckForUpdate on timeout = %q, want \"\"", msg)
	}
}

func TestCheckForUpdate_CacheHitSkipsNetwork(t *testing.T) {
	calls := 0
	releasePages(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, releasesPath+"/tag/v0.3.0", http.StatusFound)
	})

	dir := t.TempDir()
	c := Checker{CacheDir: dir, Clk: fakeAt(1000)}
	msg1 := c.CheckForUpdate("", "v0.2.0", platform.Linux)
	if msg1 == "" {
		t.Fatal("first CheckForUpdate should notice v0.3.0")
	}
	if calls != 1 {
		t.Fatalf("expected 1 network call after first check, got %d", calls)
	}

	c2 := Checker{CacheDir: dir, Clk: fakeAt(1000 + 60)}
	msg2 := c2.CheckForUpdate("", "v0.2.0", platform.Linux)
	if msg2 != msg1 {
		t.Errorf("cached CheckForUpdate = %q, want %q", msg2, msg1)
	}
	if calls != 1 {
		t.Errorf("expected still 1 network call after cache hit, got %d", calls)
	}
}

func TestCheckForUpdate_NegativeResultCached(t *testing.T) {
	calls := 0
	releasePages(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	})

	dir := t.TempDir()
	c1 := Checker{CacheDir: dir, Clk: fakeAt(1000)}
	if msg := c1.CheckForUpdate("", "v0.1.0", platform.Linux); msg != "" {
		t.Fatalf("first CheckForUpdate = %q, want \"\" (fetch failed)", msg)
	}
	if calls != 1 {
		t.Fatalf("expected 1 network call, got %d", calls)
	}

	c2 := Checker{CacheDir: dir, Clk: fakeAt(1000 + 60)}
	if msg := c2.CheckForUpdate("", "v0.1.0", platform.Linux); msg != "" {
		t.Errorf("second (cached) CheckForUpdate = %q, want \"\"", msg)
	}
	if calls != 1 {
		t.Errorf("expected still 1 network call (negative result cached), got %d", calls)
	}
}

func TestCheckForUpdate_CacheExpiresRefetches(t *testing.T) {
	calls := 0
	releasePages(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, releasesPath+"/tag/v0.3.0", http.StatusFound)
	})

	dir := t.TempDir()
	c1 := Checker{CacheDir: dir, Clk: fakeAt(1000)}
	c1.CheckForUpdate("", "v0.2.0", platform.Linux)
	if calls != 1 {
		t.Fatalf("expected 1 network call, got %d", calls)
	}

	c2 := Checker{CacheDir: dir, Clk: fakeAt(1000 + 25*3600)}
	c2.CheckForUpdate("", "v0.2.0", platform.Linux)
	if calls != 2 {
		t.Errorf("expected a refetch after TTL expiry, got %d calls", calls)
	}
}

func TestCheckForUpdate_HintByInstallShape(t *testing.T) {
	gobin := filepath.Join(t.TempDir(), "gobin")
	exe := filepath.Join(gobin, "tycswap")

	cases := []struct {
		name     string
		exePath  string
		plat     platform.Platform
		wantHint string
	}{
		{"go-install shape, linux", exe, platform.Linux, "Run `tycswap upgrade` to update."},
		{"unknown shape", filepath.Join(t.TempDir(), "tycswap"), platform.Linux,
			"Run `tycswap upgrade` for upgrade instructions."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			releaseServer(t, "v0.9.0")

			c := Checker{
				CacheDir: t.TempDir(),
				Clk:      fakeAt(1000),
				Getenv: func(k string) string {
					if k == "GOBIN" {
						return gobin
					}
					return ""
				},
				HomeDir: t.TempDir(),
			}
			msg := c.CheckForUpdate(tc.exePath, "v0.1.0", tc.plat)
			if msg == "" {
				t.Fatal("expected a notice")
			}
			want := "A newer version of tycswap is available (0.9.0). You are using 0.1.0. " + tc.wantHint
			if msg != want {
				t.Errorf("CheckForUpdate = %q, want %q", msg, want)
			}
		})
	}
}

func TestCheckForUpdate_ReadsPythonFixtureCacheGracefully(t *testing.T) {
	fixture := filepath.Join(testutil.FixturesDir(t), "claude-swap-data", "cache")
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join(fixture, "update_check.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "update_check.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	c := Checker{CacheDir: dir, Clk: fakeAt(1784277945 + 60)}
	if msg := c.CheckForUpdate("", "v0.2.0", platform.Linux); msg != "" {
		t.Errorf("CheckForUpdate over legacy fixture cache = %q, want \"\"", msg)
	}
}

func TestReleasePageReceivesRequest(t *testing.T) {
	for _, suffix := range []string{"", "/"} {
		var gotPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			http.Redirect(w, r, "/tyclab/tycswap/releases/tag/v9.9.9", http.StatusFound)
		}))
		t.Cleanup(srv.Close)
		withReleasesURL(t, srv.URL+"/tyclab/tycswap/releases"+suffix)

		c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
		if msg := c.CheckForUpdate("", "v0.1.0", platform.Linux); msg == "" {
			t.Fatalf("ReleasesURL with %q: expected a notice", suffix)
		}
		if want := "/tyclab/tycswap/releases/latest"; gotPath != want {
			t.Errorf("ReleasesURL with %q: request path = %q, want %q", suffix, gotPath, want)
		}
	}
}

func TestCheckForUpdate_OffersNewerReleaseWithoutSums(t *testing.T) {
	withRelease(t)
	sums := ""
	asked := releaseWithSums(t, "v0.7.0", &sums)
	if msg := (Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000), Arch: "amd64"}).CheckForUpdate("", "v0.6.0", platform.Linux); !strings.Contains(msg, "(0.7.0)") {
		t.Errorf("CheckForUpdate = %q, want (0.7.0)", msg)
	}
	if asked.Load() != 0 {
		t.Errorf("SHA256SUMS requested %d times, want 0", asked.Load())
	}
}

// A build from source is told about a newer release whatever binaries the
// release has for this system, and SHA256SUMS is never asked.
func TestUpdateCheckForASourceBuildIgnoresBinaries(t *testing.T) {
	sums := ""
	asked := releaseWithSums(t, "v0.7.0", &sums)
	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000), Platform: func() platform.Platform { return platform.Unknown }, Arch: "amd64"}
	if msg := c.CheckForUpdate("", "v0.6.0", platform.Unknown); !strings.Contains(msg, "(0.7.0)") {
		t.Errorf("notice: %q", msg)
	}
	if asked.Load() != 0 {
		t.Error("a source build asked for SHA256SUMS")
	}
}
