//go:build linux

package update

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/platform"
)

func TestNoticeNamesTyclabReleases(t *testing.T) {
	if ReleasesURL != "https://github.com/tyclab/tycswap/releases" {
		t.Errorf("ReleasesURL = %q", ReleasesURL)
	}
	if ModulePath != "github.com/tyclab/tycswap/cmd/tycswap" {
		t.Errorf("ModulePath = %q", ModulePath)
	}

	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		http.Redirect(w, r, "/tyclab/tycswap/releases/tag/v9.0.0", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	withReleasesURL(t, srv.URL+"/tyclab/tycswap/releases")
	msg := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}.CheckForUpdate("", "v0.1.0", platform.Linux)
	if gotPath != "/tyclab/tycswap/releases/latest" {
		t.Errorf("request %q", gotPath)
	}
	if !strings.Contains(msg, "A newer version of tycswap is available (9.0.0)") {
		t.Errorf("notice = %q", msg)
	}

	withBuild(t, checkoutBuild)
	msg = Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}.CheckForUpdate("", "v0.1.0", platform.Linux)
	if !strings.HasSuffix(msg, "This binary was built from a checkout: git pull && make install.") {
		t.Errorf("checkout notice = %q", msg)
	}
}
