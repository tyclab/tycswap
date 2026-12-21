package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autostart"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/tray"
)

func nativeWindowsOnlyLine() string {
	name := brandName()
	return name + " runs in WSL; the Windows build is the tray only (" + name + " app --remote URL --token-file PATH)."
}

func TestNativeWindowsEntry(t *testing.T) {
	testutil.Unsetenv(t, remoteTokenFileEnv())
	home := testutil.IsolateHome(t)
	testutil.Setenv(t, "XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	refused := [][]string{
		{},
		{"list"},
		{"switch", "2"},
		{"add"},
		{"login"},
		{"auto", "status"},
		{"export", "out.json"},
		{"menubar"},
		{"--menubar"},
		{"migrate"},
		{"start", "--", "claude"},
		{"start", "--started"},
		{"start", "--check"},
		{"upgrade"},
		{"help"},
		{"--help"},
		{"-h"},
		{"--version"},
		{"web"},
		{"tui"},
		{"app"},
		{"app", "--help"},
		{"app", "-h"},
		{"app", "--autostart", "on"},
		{"app", "--autostart", "off"},
		{"app", "--autostart", "status"},
		{"app", "--remote="},
		{"app", "--remote", "http://127.0.0.1:7337", "--remote", ""},
		{"app", "--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--help"},
		{"app", "--remote", "http://127.0.0.1:7337", "--bogus", "--help"},
		{"app", "--remote", "-h"},
		{"app", "--token-file", "--remote", "--bogus"},
		{"app", "--port", "--remote", "--bogus"},
		{"app", "--autostart", "--remote"},
	}

	prevTray := newTray
	newTray = func(tray.Icon, tray.Options) (tray.Tray, error) {
		t.Fatal("tray must not be started for refused or usage-error invocations")
		return nil, nil
	}
	t.Cleanup(func() { newTray = prevTray })

	wantLine := nativeWindowsOnlyLine() + "\n"
	for _, argv := range refused {
		var out, errb bytes.Buffer
		code := nativeWindowsMain("tycswap", argv, ioStreams{in: strings.NewReader(""), out: &out, err: &errb})
		if code != 1 || out.Len() != 0 || errb.String() != wantLine {
			t.Errorf("nativeWindowsMain(%q) = code %d out=%q err=%q; want code 1 out=\"\" err=%q",
				argv, code, out.String(), errb.String(), wantLine)
		}
	}

	usageErrs := [][]string{
		{"app", "--remote"},
		{"app", "--remote=", "--remote"},
		{"app", "--remote", "http://127.0.0.1:7337"},
		{"app", "--remote", "https://127.0.0.1:7337", "--token-file", "/t"},
		{"app", "--remote", "http://10.0.0.7:7337", "--token-file", "/t"},
		{"app", "--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--headless"},
		{"app", "--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--port", "0"},
		{"app", "--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--interval", "5"},
		{"app", "--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--bogus"},
		{"app", "--remote", "http://127.0.0.1:7337", "--token-file"},
	}
	for _, argv := range usageErrs {
		var out, errb bytes.Buffer
		code := nativeWindowsMain("tycswap", argv, ioStreams{in: strings.NewReader(""), out: &out, err: &errb})
		if code != 2 || out.Len() != 0 || strings.Contains(errb.String(), nativeWindowsOnlyLine()) || !strings.Contains(errb.String(), "tycswap app: error:") {
			t.Errorf("nativeWindowsMain(%q) = code %d out=%q err=%q; want code 2 usage error",
				argv, code, out.String(), errb.String())
		}
	}

	// Valid remote autostart status dispatches to appAutostart with remote label & args.
	tok := tokenFile(t, testRemoteToken)
	var gotCfg autostart.Config
	prevStatus := autostartStatus
	autostartStatus = func(c autostart.Config) (autostart.Entry, error) {
		gotCfg = c
		return autostart.Entry{Enabled: true}, nil
	}
	t.Cleanup(func() { autostartStatus = prevStatus })
	var out, errb bytes.Buffer
	code := nativeWindowsMain("tycswap", []string{"app", "--remote", "http://127.0.0.1:7337", "--token-file", tok, "--no-update-check", "--autostart", "status"},
		ioStreams{in: strings.NewReader(""), out: &out, err: &errb})
	if code != 0 || !strings.HasPrefix(out.String(), "Start at login:") || errb.Len() != 0 {
		t.Errorf("valid remote --autostart status = code %d out=%q err=%q", code, out.String(), errb.String())
	}
	wantArgs := []string{"app", "--remote", "http://127.0.0.1:7337", "--token-file", tok, "--no-update-check"}
	if gotCfg.Label != remoteAutostartLabel() || !reflect.DeepEqual(gotCfg.Args, wantArgs) {
		t.Errorf("autostart cfg = label %q args %v; want label %q args %v", gotCfg.Label, gotCfg.Args, remoteAutostartLabel(), wantArgs)
	}

	// Valid remote tray invocation dispatches to runRemoteApp.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			http.NotFound(w, r)
			return
		}
		fl := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: state\ndata: {\"schemaVersion\":2,\"accounts\":[]}\n\n"))
		fl.Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)

	ft := &blockingTray{done: make(chan struct{})}
	var opts atomic.Pointer[tray.Options]
	newTray = func(_ tray.Icon, o tray.Options) (tray.Tray, error) { opts.Store(&o); return ft, nil }
	var trayOut, trayErr syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- nativeWindowsMain("tycswap", []string{"app", "--remote", srv.URL, "--token-file", tok, "--no-update-check"},
			ioStreams{in: strings.NewReader(""), out: &trayOut, err: &trayErr})
	}()
	waitUntil(t, "remote tray connected", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		_, off := findItem(ft.menu, "offline")
		return opts.Load() != nil && !off && len(ft.menu) > 0
	})
	opts.Load().OnClick("quit")
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("valid remote tray exit = %d, stderr = %q", code, trayErr.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("valid remote tray did not exit on Quit")
	}
}

func snapshotDirBytes(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func seedWindowsStore(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string]string{
		"sequence.json":                    `{"activeAccountNumber":1,"accounts":{"1":{"email":"a@example.com"}},"sequence":[1]}` + "\n",
		"credentials/1_a@example.com.json": `{"claudeAiOauth":{"accessToken":"tok"}}` + "\n",
		"configs/1_a@example.com.json":     `{"oauthAccount":{"emailAddress":"a@example.com"}}` + "\n",
		"settings.json":                    `{"autoswitch":{"enabled":true}}` + "\n",
		"ui_prefs.json":                    `{"folded":{"updates-card":true}}` + "\n",
		"remote.connection.json":           `{"base":"http://127.0.0.1:7337","tokenFile":"C:\\old\\remote.token"}` + "\n",
		"cache/update_check.json":          `{"timestamp":1000,"data":"v0.32.2"}` + "\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return snapshotDirBytes(t, root)
}

func TestNativeWindowsLeavesTheStore(t *testing.T) {
	testutil.Unsetenv(t, remoteTokenFileEnv())
	home := testutil.IsolateHome(t)
	testutil.Setenv(t, "XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	storeDir := filepath.Join(home, ".tycswap")
	before := seedWindowsStore(t, storeDir)

	for _, argv := range [][]string{
		{},
		{"list"},
		{"switch", "1"},
		{"add"},
		{"login"},
		{"auto", "status"},
		{"export", filepath.Join(home, "out.json")},
		{"start", "--", "claude"},
		{"start", "--started"},
		{"start", "--check"},
		{"upgrade"},
		{"help"},
		{"--version"},
		{"app"},
		{"app", "--autostart", "on"},
		{"app", "--autostart", "off"},
		{"app", "--autostart", "status"},
		{"app", "--remote="},
		{"app", "--remote", "http://127.0.0.1:7337", "--bogus", "--help"},
		{"app", "--token-file", "--remote", "--bogus"},
		{"app", "--remote"},
		{"app", "--remote", "http://127.0.0.1:7337"},
		{"web"},
		{"tui"},
	} {
		var out, errb bytes.Buffer
		_ = nativeWindowsMain("tycswap", argv, ioStreams{in: strings.NewReader(""), out: &out, err: &errb})
	}

	after := snapshotDirBytes(t, storeDir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("store changed after refused Windows invocations:\nbefore keys=%v\nafter keys=%v", before, after)
	}
}
