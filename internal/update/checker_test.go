// Tests for Checker.CheckForUpdate: httptest release endpoint, semver
// compare table incl. pre-release, cache TTL/negative-result caching.
package update

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/platform"
)

func fakeAt(epoch float64) *clock.Fake {
	sec := int64(epoch)
	nsec := int64((epoch - float64(sec)) * 1e9)
	return clock.NewFake(time.Unix(sec, nsec))
}

// releasesPath is where a test server keeps its release pages, as GitHub
// keeps them under /<owner>/<repo>/releases.
const releasesPath = "/owner/repo/releases"

// releaseServer stands in for GitHub's release pages: <releasesPath>/latest
// redirects to tagName's tag page, or answers 404 when tagName is "".
func releaseServer(t *testing.T, tagName string) *httptest.Server {
	t.Helper()
	return releasePages(t, func(w http.ResponseWriter, r *http.Request) {
		if tagName == "" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, releasesPath+"/tag/"+tagName, http.StatusFound)
	})
}

// releasePages serves latest at <releasesPath>/latest and points ReleasesURL
// at the server. Any other page fails the test: the check reads the tag from
// the redirect and must not follow it.
func releasePages(t *testing.T, latest http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != releasesPath+"/latest" {
			t.Errorf("requested %s: the check followed the redirect", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		latest(w, r)
	}))
	t.Cleanup(srv.Close)
	withReleasesURL(t, srv.URL+releasesPath)
	return srv
}

// latestURL is the page the check asks, for the server releasePages started.
func latestURL(srv *httptest.Server) string {
	return srv.URL + releasesPath + "/latest"
}

func TestDefaultReleasesURLAndCacheTTL(t *testing.T) {
	if ReleasesURL != "https://github.com/tyclab/tycswap/releases" {
		t.Errorf("default ReleasesURL = %q, unexpected", ReleasesURL)
	}
	if fmt.Sprint(CacheTTL) != "24h0m0s" {
		t.Errorf("CacheTTL = %v, want 24h0m0s", CacheTTL)
	}
}

func TestLatest_Errors(t *testing.T) {
	ctx := context.Background()
	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}

	srv := releaseServer(t, "") // 404
	if _, err := c.Latest(ctx); err == nil || err.Error() != "no release found at "+latestURL(srv) {
		t.Errorf("404: %v", err)
	}
	releaseServer(t, "not-a-version")
	if _, err := c.Latest(ctx); err == nil || !strings.Contains(err.Error(), "not a version") {
		t.Errorf("odd tag: %v", err)
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	url := closed.URL
	closed.Close()
	withReleasesURL(t, url)
	if _, err := c.Latest(ctx); err == nil {
		t.Error("closed port: want an error")
	}
	if _, err := os.Stat(filepath.Join(c.CacheDir, "update_check.json")); !os.IsNotExist(err) {
		t.Errorf("a failed Latest wrote the cache: %v", err)
	}
}

// redirectTo answers status with Location set as given: http.Redirect would
// turn a relative one into an absolute path.
func redirectTo(status int, location string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if location != "" {
			w.Header().Set("Location", location)
		}
		w.WriteHeader(status)
	}
}

// TestLatest_ReadsTheTagFromTheRedirect: the tag is the last path segment of
// the tag page every redirect status points at, with a Location that is a
// URL, an absolute path or relative to the page asked, and unescaped. The
// tag page itself is never asked (releasePages fails the test).
func TestLatest_ReadsTheTagFromTheRedirect(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		location string // "{srv}" is the server's URL
		want     string
	}{
		{"302, absolute path", http.StatusFound, releasesPath + "/tag/v1.2.3", "v1.2.3"},
		{"301", http.StatusMovedPermanently, releasesPath + "/tag/v1.2.3", "v1.2.3"},
		{"303", http.StatusSeeOther, releasesPath + "/tag/v1.2.3", "v1.2.3"},
		{"307", http.StatusTemporaryRedirect, releasesPath + "/tag/v1.2.3", "v1.2.3"},
		{"308", http.StatusPermanentRedirect, releasesPath + "/tag/v1.2.3", "v1.2.3"},
		{"302, full URL", http.StatusFound, "{srv}" + releasesPath + "/tag/v1.2.3", "v1.2.3"},
		{"302, relative", http.StatusFound, "tag/v1.2.3", "v1.2.3"},
		{"302, escaped tag", http.StatusFound, releasesPath + "/tag/v1.2.3%2Bbuild", "v1.2.3+build"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var srv *httptest.Server
			srv = releasePages(t, func(w http.ResponseWriter, r *http.Request) {
				redirectTo(tc.status, strings.ReplaceAll(tc.location, "{srv}", srv.URL))(w, r)
			})
			c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
			if tag, err := c.Latest(context.Background()); err != nil || tag != tc.want {
				t.Errorf("Latest = %q, %v; want %q", tag, err, tc.want)
			}
		})
	}
}

// TestLatest_NoReleaseFound: a repository without releases redirects to its
// releases list; neither that, an empty tag nor a missing Location is a tag.
func TestLatest_NoReleaseFound(t *testing.T) {
	for _, tc := range []struct{ name, location string }{
		{"to the releases list", releasesPath},
		{"empty tag", releasesPath + "/tag/"},
		{"no Location", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := releasePages(t, redirectTo(http.StatusFound, tc.location))
			c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
			_, err := c.Latest(context.Background())
			if want := "no release found at " + latestURL(srv); err == nil || err.Error() != want {
				t.Errorf("Latest error = %v, want %q", err, want)
			}
		})
	}
}

// TestLatest_LimitedNetwork: GitHub answers 403 or 429 once a network used up
// its requests. The error says so in the user's words, with the local time
// to try again when the answer carries one (Retry-After first).
func TestLatest_LimitedNetwork(t *testing.T) {
	const limited = "GitHub is limiting requests from this network; try again later"
	const now = 1_800_000_000
	at := func(unix int64) string {
		return limited + " (after " + time.Unix(unix, 0).Local().Format("15:04") + ")"
	}
	for _, tc := range []struct {
		name    string
		status  int
		headers map[string]string
		want    string
	}{
		{"403", http.StatusForbidden, nil, limited},
		{"429", http.StatusTooManyRequests, nil, limited},
		{"429, Retry-After", http.StatusTooManyRequests, map[string]string{"Retry-After": "5400"}, at(now + 5400)},
		{"403, x-ratelimit-reset", http.StatusForbidden, map[string]string{"X-Ratelimit-Reset": "1800003600"}, at(1_800_003_600)},
		{"both: Retry-After wins", http.StatusTooManyRequests,
			map[string]string{"Retry-After": "60", "X-Ratelimit-Reset": "1800009999"}, at(now + 60)},
		{"unreadable headers", http.StatusForbidden,
			map[string]string{"Retry-After": "soon", "X-Ratelimit-Reset": "later"}, limited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			releasePages(t, func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.status)
			})
			c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(now)}
			if _, err := c.Latest(context.Background()); err == nil || err.Error() != tc.want {
				t.Errorf("Latest error = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestLatest_OtherStatuses: 404 is no release; any other status names the
// page and the code.
func TestLatest_OtherStatuses(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   func(url string) string
	}{
		{http.StatusNotFound, func(url string) string { return "no release found at " + url }},
		{http.StatusInternalServerError, func(url string) string { return url + ": HTTP 500" }},
		{http.StatusOK, func(url string) string { return url + ": HTTP 200" }},
	} {
		srv := releasePages(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status) })
		c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000)}
		if _, err := c.Latest(context.Background()); err == nil || err.Error() != tc.want(latestURL(srv)) {
			t.Errorf("HTTP %d: Latest error = %v, want %q", tc.status, err, tc.want(latestURL(srv)))
		}
	}
}

// releaseWithSums serves the latest redirect to tag and tag's SHA256SUMS as
// sums says, "" for none; it counts the SHA256SUMS requests.
func releaseWithSums(t *testing.T, tag string, sums *string) *atomic.Int32 {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case releasesPath + "/latest":
			http.Redirect(w, r, releasesPath+"/tag/"+tag, http.StatusFound)
		case releasesPath + "/download/" + tag + "/SHA256SUMS":
			asked.Add(1)
			if *sums == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = io.WriteString(w, *sums)
		default:
			t.Errorf("requested %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	withReleasesURL(t, srv.URL+releasesPath)
	return &asked
}

// A published release carries every supported build, so an update check
// offers a newer release from its tag alone without requesting SHA256SUMS.
func TestUpdateCheckOffersNewerReleaseWithoutSums(t *testing.T) {
	withRelease(t) // a release build of v0.6.0
	sums := ""
	asked := releaseWithSums(t, "v0.7.0", &sums)
	c := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000), Platform: func() platform.Platform { return platform.Linux }, Arch: "amd64"}

	if tag, err := c.Latest(context.Background()); err != nil || tag != "v0.7.0" {
		t.Errorf("Latest = %q, %v; want v0.7.0, nil", tag, err)
	}
	if asked.Load() != 0 {
		t.Errorf("SHA256SUMS requested %d times, want 0", asked.Load())
	}

	unknown := Checker{CacheDir: t.TempDir(), Clk: fakeAt(1000), Platform: func() platform.Platform { return platform.Unknown }, Arch: "amd64"}
	if _, err := unknown.Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "has no build for this platform") {
		t.Errorf("Latest on unknown platform = %v, want no-build error", err)
	}
}
