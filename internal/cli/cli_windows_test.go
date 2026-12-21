//go:build windows

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/update"
)

func runProcessMain(t *testing.T, argv []string) (int, string, string) {
	t.Helper()
	oldArgs, oldOut, oldErr := os.Args, os.Stdout, os.Stderr
	outFile, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	errFile, err := os.CreateTemp(t.TempDir(), "stderr-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.Args, os.Stdout, os.Stderr = oldArgs, oldOut, oldErr
		_ = outFile.Close()
		_ = errFile.Close()
	}()
	os.Args = append([]string{"tycswap.exe"}, argv...)
	os.Stdout, os.Stderr = outFile, errFile
	code := Main()
	if _, err := outFile.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := errFile.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	outBytes, err := os.ReadFile(outFile.Name())
	if err != nil {
		t.Fatal(err)
	}
	errBytes, err := os.ReadFile(errFile.Name())
	if err != nil {
		t.Fatal(err)
	}
	return code, string(outBytes), string(errBytes)
}

func TestNativeWindowsProcessEntry(t *testing.T) {
	testutil.Unsetenv(t, remoteTokenFileEnv())
	home := t.TempDir()
	testutil.Setenv(t, "HOME", home)
	testutil.Setenv(t, "USERPROFILE", home)

	want := nativeWindowsOnlyLine() + "\n"
	for _, argv := range [][]string{
		{},
		{"list"},
		{"start", "--", "claude"},
		{"start", "--started"},
		{"start", "--check"},
		{"upgrade"},
		{"help"},
		{"--version"},
		{"app"},
		{"app", "--autostart", "off"},
		{"app", "--remote="},
		{"app", "--remote", "http://127.0.0.1:7337", "--bogus", "--help"},
	} {
		code, out, errStr := runProcessMain(t, argv)
		if code != 1 || out != "" || errStr != want {
			t.Errorf("Main(%q) = %d out=%q err=%q; want 1 \"\" %q", argv, code, out, errStr, want)
		}
	}

	code, out, errStr := runProcessMain(t, []string{"app", "--remote"})
	if code != 2 || out != "" || !strings.Contains(errStr, "tycswap app: error:") {
		t.Errorf("Main(app --remote) = %d out=%q err=%q; want 2 usage error", code, out, errStr)
	}
}

func TestNativeWindowsTrayPreservesStore(t *testing.T) {
	testutil.Unsetenv(t, remoteTokenFileEnv())
	home := t.TempDir()
	testutil.Setenv(t, "HOME", home)
	testutil.Setenv(t, "USERPROFILE", home)

	storeDir := filepath.Join(home, ".tycswap")
	before := seedWindowsStore(t, storeDir)

	dash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			http.NotFound(w, r)
			return
		}
		fl := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: state\ndata: {\"schemaVersion\":1,\"accounts\":[{\"number\":1,\"email\":\"a@example.com\",\"isActive\":true,\"switchable\":true}]}\n\n"))
		fl.Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(dash.Close)

	var releaseHits atomic.Int32
	releases := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/latest" {
			releaseHits.Add(1)
			http.Redirect(w, r, "/releases/tag/v99.0.0", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(releases.Close)
	prevReleases, prevFirst := update.ReleasesURL, updateCheckFirst
	update.ReleasesURL = releases.URL + "/releases"
	updateCheckFirst = 10 * time.Millisecond
	t.Cleanup(func() {
		update.ReleasesURL = prevReleases
		updateCheckFirst = prevFirst
	})

	ft := &blockingTray{done: make(chan struct{})}
	var opts atomic.Pointer[tray.Options]
	prevTray := newTray
	newTray = func(_ tray.Icon, o tray.Options) (tray.Tray, error) { opts.Store(&o); return ft, nil }
	t.Cleanup(func() { newTray = prevTray })

	tok := tokenFile(t, testRemoteToken)
	var out, errb syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- nativeWindowsMain("tycswap", []string{"app", "--remote", dash.URL, "--token-file", tok},
			ioStreams{in: strings.NewReader(""), out: &out, err: &errb})
	}()

	waitUntil(t, "state painted and release check completed", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		_, off := findItem(ft.menu, "offline")
		_, upd := findItem(ft.menu, "install-update")
		return opts.Load() != nil && !off && strings.HasPrefix(ft.title, "#1") && releaseHits.Load() >= 1 && upd
	})

	checkStorePreserved := func(phase string) {
		t.Helper()
		after := snapshotDirBytes(t, storeDir)
		for rel, wantBytes := range before {
			gotBytes, ok := after[rel]
			if !ok {
				t.Fatalf("%s: seeded file %s missing", phase, rel)
			}
			if !bytes.Equal(gotBytes, wantBytes) {
				t.Fatalf("%s: seeded file %s changed: got %q, want %q", phase, rel, gotBytes, wantBytes)
			}
		}
		for rel := range after {
			if _, seeded := before[rel]; seeded {
				continue
			}
			if rel != "remote.lock" && rel != "app.log" && rel != "app.log.1" {
				t.Fatalf("%s: unexpected file written in Windows store: %s", phase, rel)
			}
		}
	}

	checkStorePreserved("while running")
	opts.Load().OnClick("quit")
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %q", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Windows remote tray did not exit on Quit")
	}
	checkStorePreserved("after quit")
}
