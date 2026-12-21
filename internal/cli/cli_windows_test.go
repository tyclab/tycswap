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
	_ = testutil.IsolateHome(t)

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
	home := testutil.IsolateHome(t)

	storeDir := filepath.Join(home, ".tycswap")
	before := seedWindowsStore(t, storeDir)

	var switchPosts atomic.Int32
	dash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/events":
			fl := w.(http.Flusher)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("event: state\ndata: {\"schemaVersion\":2,\"accounts\":[{\"number\":1,\"email\":\"a@example.com\",\"kind\":\"oauth\",\"isActive\":true,\"switchable\":true,\"provider\":\"claude\",\"key\":\"claude:1\"},{\"number\":2,\"email\":\"b@example.com\",\"kind\":\"oauth\",\"isActive\":false,\"switchable\":true,\"provider\":\"claude\",\"key\":\"claude:2\"}]}\n\n"))
			fl.Flush()
			<-r.Context().Done()
		case r.Method == http.MethodPost && r.URL.Path == "/api/switch/claude:2":
			switchPosts.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"activeAccountNumber":2}`))
		default:
			http.NotFound(w, r)
		}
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

	checkStorePreserved := func(phase string, expectLock bool) {
		t.Helper()
		present := map[string]bool{}
		err := filepath.WalkDir(storeDir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(storeDir, path)
			if err != nil {
				return err
			}
			present[filepath.ToSlash(rel)] = true
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if expectLock && !present["remote.lock"] {
			t.Fatalf("%s: remote.lock missing while tray is running", phase)
		}
		for rel, wantBytes := range before {
			if !present[rel] {
				t.Fatalf("%s: seeded file %s missing", phase, rel)
			}
			gotBytes, err := os.ReadFile(filepath.Join(storeDir, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("%s: read seeded file %s: %v", phase, rel, err)
			}
			if !bytes.Equal(gotBytes, wantBytes) {
				t.Fatalf("%s: seeded file %s changed: got %q, want %q", phase, rel, gotBytes, wantBytes)
			}
		}
		for rel := range present {
			if _, seeded := before[rel]; seeded {
				continue
			}
			if rel != "remote.lock" && rel != "app.log" && rel != "app.log.1" {
				t.Fatalf("%s: unexpected file written in Windows store: %s", phase, rel)
			}
		}
	}

	checkStorePreserved("while running", true)
	// Trigger a live OAuth switch through the Windows remote tray and verify
	// the POST succeeded while the Windows store remained untouched.
	opts.Load().OnClick("switch:claude:2")
	waitUntil(t, "remote OAuth switch posted", func() bool { return switchPosts.Load() == 1 })
	checkStorePreserved("after OAuth switch", true)
	opts.Load().OnClick("quit")
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %q", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Windows remote tray did not exit on Quit")
	}
	checkStorePreserved("after quit", false)
}
