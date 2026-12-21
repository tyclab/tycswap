package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/trayview"
)

const testRemoteToken = "404142434445464748494a4b4c4d4e4f"

type fakeTray struct {
	mu      sync.Mutex
	title   string
	tooltip string
	menu    []tray.Item
	notes   []string
	icons   []tray.Icon
	quit    bool
}

func (f *fakeTray) SetTitle(s string)     { f.mu.Lock(); f.title = s; f.mu.Unlock() }
func (f *fakeTray) SetTooltip(s string)   { f.mu.Lock(); f.tooltip = s; f.mu.Unlock() }
func (f *fakeTray) SetMenu(m []tray.Item) { f.mu.Lock(); f.menu = m; f.mu.Unlock() }
func (f *fakeTray) SetIcon(ic tray.Icon)  { f.mu.Lock(); f.icons = append(f.icons, ic); f.mu.Unlock() }
func (f *fakeTray) Notify(title, body string) error {
	f.mu.Lock()
	f.notes = append(f.notes, title+" | "+body)
	f.mu.Unlock()
	return nil
}
func (f *fakeTray) Run() error { return nil }
func (f *fakeTray) Quit()      { f.mu.Lock(); f.quit = true; f.mu.Unlock() }

func (f *fakeTray) tooltipNow() string { f.mu.Lock(); defer f.mu.Unlock(); return f.tooltip }

func (f *fakeTray) item(id string) (tray.Item, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return findItem(f.menu, id)
}

func findItem(items []tray.Item, id string) (tray.Item, bool) {
	for _, it := range items {
		if it.ID == id {
			return it, true
		}
	}
	return tray.Item{}, false
}

type panelFakeTray struct {
	fakeTray
	panel tray.Panel
}

func (p *panelFakeTray) SetPanel(panel tray.Panel) {
	p.mu.Lock()
	p.panel = panel
	p.mu.Unlock()
}

func (p *panelFakeTray) panelNow() tray.Panel {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.panel
}

type blockingTray struct {
	fakeTray
	titles    []string
	firstMenu []tray.Item
	done      chan struct{}
	once      sync.Once
}

func (b *blockingTray) SetTitle(s string) {
	b.mu.Lock()
	b.titles = append(b.titles, s)
	b.mu.Unlock()
	b.fakeTray.SetTitle(s)
}

func (b *blockingTray) SetMenu(m []tray.Item) {
	b.mu.Lock()
	if b.firstMenu == nil {
		b.firstMenu = m
	}
	b.mu.Unlock()
	b.fakeTray.SetMenu(m)
}

func (b *blockingTray) Run() error { <-b.done; return nil }
func (b *blockingTray) Quit()      { b.once.Do(func() { close(b.done) }); b.fakeTray.Quit() }

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func tokenFile(t *testing.T, tok string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "remote.token")
	if err := os.WriteFile(p, []byte(tok+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func fastRemote(t *testing.T, stale time.Duration) {
	t.Helper()
	prevMin, prevMax, prevStale := remoteRetryMin, remoteRetryMax, remoteStaleAfter
	remoteRetryMin, remoteRetryMax, remoteStaleAfter = 10*time.Millisecond, 50*time.Millisecond, stale
	t.Cleanup(func() { remoteRetryMin, remoteRetryMax, remoteStaleAfter = prevMin, prevMax, prevStale })
}

type linkRecorder struct {
	mu     sync.Mutex
	events []string
	states chan trayview.State
	autos  chan trayview.AutoEventView
	links  chan bool
}

func newLinkRecorder() *linkRecorder {
	return &linkRecorder{states: make(chan trayview.State, 16), autos: make(chan trayview.AutoEventView, 16), links: make(chan bool, 16)}
}

func (r *linkRecorder) onState(st trayview.State) {
	r.mu.Lock()
	r.events = append(r.events, "state")
	r.mu.Unlock()
	r.states <- st
}

func (r *linkRecorder) onAuto(ev trayview.AutoEventView) {
	r.mu.Lock()
	r.events = append(r.events, "auto:"+ev.Kind)
	r.mu.Unlock()
	r.autos <- ev
}

func (r *linkRecorder) onLink(up bool) {
	r.mu.Lock()
	r.events = append(r.events, "link:"+map[bool]string{true: "up", false: "down"}[up])
	r.mu.Unlock()
	r.links <- up
}

func waitState(t *testing.T, ch <-chan trayview.State) trayview.State {
	t.Helper()
	select {
	case st := <-ch:
		return st
	case <-time.After(5 * time.Second):
		t.Fatal("no state frame")
	}
	return trayview.State{}
}

func waitLink(t *testing.T, ch <-chan bool, want bool) {
	t.Helper()
	select {
	case up := <-ch:
		if up != want {
			t.Fatalf("link = %v, want %v", up, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no link change to %v", want)
	}
}

func startLoop(t *testing.T, rc *remoteClient, rec *linkRecorder) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { rc.run(ctx, rec.onState, rec.onAuto, rec.onLink); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("run did not return after cancel")
		}
	})
}

type sseFake struct {
	srv   *httptest.Server
	conns atomic.Int32
}

func startSSEFake(t *testing.T, after func(w http.ResponseWriter, flush func(), r *http.Request)) *sseFake {
	t.Helper()
	f := &sseFake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			http.NotFound(w, r)
			return
		}
		f.conns.Add(1)
		fl := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: state\ndata: {\"schemaVersion\":2,\"accounts\":[]}\n\n"))
		fl.Flush()
		after(w, fl.Flush, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func newFakeStreamClient(t *testing.T, f *sseFake) *remoteClient {
	t.Helper()
	rc := newRemoteClient(f.srv.URL, tokenFile(t, testRemoteToken))
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	return rc
}

func TestParseAppArgsRemote(t *testing.T) {
	testutil.Unsetenv(t, remoteTokenFileEnv())
	o, err := parseAppArgs([]string{"--remote", "http://localhost:7337/", "--token-file", `\\wsl.localhost\Ubuntu\home\me\remote.token`, "--open", "--no-update-check"})
	if err != nil {
		t.Fatal(err)
	}
	if o.remote != "http://localhost:7337" || o.tokenFile != `\\wsl.localhost\Ubuntu\home\me\remote.token` || !o.open || !o.noUpdates {
		t.Errorf("parsed = %+v", o)
	}
	testutil.Setenv(t, remoteTokenFileEnv(), "/mnt/wsl/remote.token")
	if o, err := parseAppArgs([]string{"--remote=http://127.0.0.1:7337"}); err != nil || o.tokenFile != "/mnt/wsl/remote.token" || o.remote != "http://127.0.0.1:7337" {
		t.Errorf("env token file: %+v, %v", o, err)
	}
	testutil.Unsetenv(t, remoteTokenFileEnv())
	_, err = parseAppArgs([]string{"--remote", "http://127.0.0.1:7337"})
	if err == nil || !strings.Contains(err.Error(), "--token-file") || !strings.Contains(err.Error(), remoteTokenFileEnv()) {
		t.Errorf("no token file: %v", err)
	}
	for _, tc := range []struct {
		argv []string
		name string
	}{
		{[]string{"--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--headless"}, "--headless"},
		{[]string{"--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--port", "0"}, "--port"},
		{[]string{"--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--interval", "5"}, "--interval"},
	} {
		_, err := parseAppArgs(tc.argv)
		if err == nil || !strings.Contains(err.Error(), "not allowed with "+tc.name) {
			t.Errorf("%v: err = %v, want it to name %s", tc.argv, err, tc.name)
		}
	}
	if _, err := parseAppArgs([]string{"--token-file", "/t"}); err == nil || !strings.Contains(err.Error(), "only meaningful with --remote") {
		t.Errorf("--token-file alone: %v", err)
	}
	for _, bad := range []string{"https://127.0.0.1:7337", "http://10.0.0.7:7337", "http://127.0.0.1", "http://127.0.0.1:0", "http://127.0.0.1:70000", "http://localhost:7337/api", "http://localhost:7337/?token=x", "http://me@localhost:7337", "http://[::1]:7337", "127.0.0.1:7337", "http://127.0.0.1.nip.io:7337"} {
		if _, err := parseAppArgs([]string{"--remote", bad, "--token-file", "/t"}); err == nil || !strings.Contains(err.Error(), "argument --remote: expected http://127.0.0.1:<port> or http://localhost:<port>") {
			t.Errorf("--remote %q: err = %v", bad, err)
		}
	}
	if _, err := parseAppArgs([]string{"--remote"}); err == nil {
		t.Error("--remote without a value accepted")
	}
	o, err = parseAppArgs([]string{"--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--autostart", "status"})
	if err != nil || o.autostart != "status" {
		t.Fatalf("autostart with remote: %+v, %v", o, err)
	}
	if got := strings.Join(autostartConfig(o).Args, " "); got != "app --remote http://127.0.0.1:7337 --token-file /t" {
		t.Errorf("autostart args = %q", got)
	}
	if got := autostartConfig(o).Label; got != remoteAutostartLabel() || got != "io.github.tyclab.tycswap.remote" {
		t.Errorf("autostart label = %q, want %q", got, remoteAutostartLabel())
	}
	oNoUpd, err := parseAppArgs([]string{"--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--no-update-check", "--autostart", "on"})
	if err != nil || !oNoUpd.noUpdates {
		t.Fatalf("autostart with --no-update-check: %+v, %v", oNoUpd, err)
	}
	if got := strings.Join(autostartConfig(oNoUpd).Args, " "); got != "app --remote http://127.0.0.1:7337 --token-file /t --no-update-check" {
		t.Errorf("autostart args with --no-update-check = %q", got)
	}
	if c := autostartConfig(appOptions{}); c.Args != nil || c.Label != "" {
		t.Error("a local app's autostart entry stays the default `app` under the default name")
	}
}

func TestRemoteFirstFailureIsNoOutage(t *testing.T) {
	fastRemote(t, remoteStaleAfter)
	rc := newRemoteClient("http://127.0.0.1:1", tokenFile(t, testRemoteToken))
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	rec := newLinkRecorder()
	startLoop(t, rc, rec)
	time.Sleep(150 * time.Millisecond)
	select {
	case up := <-rec.links:
		t.Fatalf("link change %v for an engine that was never there", up)
	default:
	}
	if down, why := rc.Offline(); !down || why != "engine unreachable at http://127.0.0.1:1" {
		t.Errorf("Offline = %v, %q", down, why)
	}
}

func TestRemoteStreamWatchdogEndsASilentStream(t *testing.T) {
	fastRemote(t, 50*time.Millisecond)
	f := startSSEFake(t, func(_ http.ResponseWriter, _ func(), r *http.Request) { <-r.Context().Done() })
	rc := newFakeStreamClient(t, f)
	rec := newLinkRecorder()
	startLoop(t, rc, rec)
	waitState(t, rec.states)
	waitLink(t, rec.links, false)
	waitLink(t, rec.links, true)
	waitState(t, rec.states)
	if n := f.conns.Load(); n < 2 {
		t.Errorf("connections = %d, want a reconnect", n)
	}
}

func TestRemoteStreamPingsKeepItAlive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()
		defer server.Close()
		var dials atomic.Int32
		rc := newRemoteClient("http://127.0.0.1:7337", "")
		rc.stream.Transport.(*http.Transport).DialContext = func(context.Context, string, string) (net.Conn, error) {
			if dials.Add(1) > 1 {
				return nil, errors.New("unexpected reconnect")
			}
			return client, nil
		}
		rec := newLinkRecorder()
		startLoop(t, rc, rec)
		if _, err := http.ReadRequest(bufio.NewReader(server)); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(server, "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\n\r\nevent: state\ndata: {\"schemaVersion\":2}\n\n"); err != nil {
			t.Fatal(err)
		}
		waitState(t, rec.states)

		for range 12 {
			time.Sleep(15 * time.Second)
			if _, err := io.WriteString(server, ": ping\n\n"); err != nil {
				t.Fatalf("write ping: %v", err)
			}
		}
		synctest.Wait()
		select {
		case up := <-rec.links:
			t.Fatalf("link change %v on a pinging stream", up)
		default:
		}
		if n := dials.Load(); n != 1 {
			t.Errorf("connections = %d, want the one", n)
		}
		if down, _ := rc.Offline(); down {
			t.Error("a pinging stream counts as reachable")
		}

		time.Sleep(remoteStaleAfter)
		waitLink(t, rec.links, false)
	})
}

func TestRemoteStreamFrameBound(t *testing.T) {
	prev := remoteMaxFrame
	remoteMaxFrame = 64 << 10
	t.Cleanup(func() { remoteMaxFrame = prev })
	chunk := bytes.Repeat([]byte("x"), 8<<10)
	for name, after := range map[string]func(w http.ResponseWriter, flush func(), r *http.Request){
		"one endless line": func(w http.ResponseWriter, flush func(), r *http.Request) {
			_, _ = w.Write([]byte("event: state\ndata: "))
			for r.Context().Err() == nil {
				if _, err := w.Write(chunk); err != nil {
					return
				}
				flush()
			}
		},
		"endless data lines": func(w http.ResponseWriter, flush func(), r *http.Request) {
			_, _ = w.Write([]byte("event: state\n"))
			for r.Context().Err() == nil {
				if _, err := w.Write(append(append([]byte("data: "), chunk...), '\n')); err != nil {
					return
				}
				flush()
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := startSSEFake(t, after)
			rc := newFakeStreamClient(t, f)
			done := make(chan error, 1)
			go func() {
				got, err := rc.follow(context.Background(), nil, nil, nil)
				if !got {
					err = errors.New("the first frame did not arrive: " + err.Error())
				}
				done <- err
			}()
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "stream frame too large") {
					t.Errorf("follow = %v, want the frame bound", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("follow did not return on an oversized frame")
			}
		})
	}
}

func TestRemoteClientFollowsNoRedirect(t *testing.T) {
	var reached atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(other.Close)
	rogue := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := http.StatusFound
		if r.Method == http.MethodPost {
			code = http.StatusTemporaryRedirect
		}
		http.Redirect(w, r, other.URL+r.URL.Path, code)
	}))
	t.Cleanup(rogue.Close)
	rc := newRemoteClient(rogue.URL, tokenFile(t, testRemoteToken))
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	if _, err := rc.State(); err == nil || !strings.Contains(err.Error(), "engine answered 302") {
		t.Errorf("State over a redirect: %v", err)
	}
	if err := rc.AutoStart(); err == nil || !strings.Contains(err.Error(), "engine answered 307") {
		t.Errorf("AutoStart over a redirect: %v", err)
	}
	if got, err := rc.follow(context.Background(), nil, nil, nil); got || err == nil || !strings.Contains(err.Error(), "engine answered 302") {
		t.Errorf("follow over a redirect: %v, %v", got, err)
	}
	if n := reached.Load(); n != 0 {
		t.Errorf("the redirect's destination saw %d requests, want none", n)
	}
}

func TestRemoteLaunchURLIsChecked(t *testing.T) {
	rogue := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"url":"file:///C:/Windows/System32/calc.exe"}`))
	}))
	t.Cleanup(rogue.Close)
	rc := newRemoteClient(rogue.URL, tokenFile(t, testRemoteToken))
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	if u, err := rc.Launch(); err == nil || u != "" {
		t.Errorf("Launch = %q, %v; want refused", u, err)
	}
}

func TestRemoteCheckUpdatesUsesEngine(t *testing.T) {
	calls := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testRemoteToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		calls <- r.Method + " " + r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	rc := newRemoteClient(server.URL, tokenFile(t, testRemoteToken))
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	if err := rc.CheckUpdates(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("remote update call count %d", len(calls))
	}
	if got := <-calls; got != "POST /api/updates/check" {
		t.Fatalf("remote update call %s", got)
	}
}

// A tray of this version reads schema version 2 and refuses a dashboard of
// an earlier version, whose rows carry startLogin, with the mismatch notice.
func TestRemoteSchemaVersionMismatch(t *testing.T) {
	v1Payload := `{"schemaVersion":1,"accounts":[{"number":1,"email":"a@example.com","isActive":true,"switchable":true,"startLogin":true}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(v1Payload))
	}))
	t.Cleanup(srv.Close)

	rc := newRemoteClient(srv.URL, tokenFile(t, testRemoteToken))
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	if _, err := rc.State(); err == nil || !strings.Contains(err.Error(), "version 1 is not supported") || !strings.Contains(err.Error(), "version 2") {
		t.Fatalf("State() on schemaVersion 1 = %v, want version mismatch error", err)
	}

	pt := &panelFakeTray{}
	sh := newAppShell(pt, shellActions{
		OpenDashboard: func(string) error { return nil },
		CheckUpdates:  func() error { return nil },
		Offline:       rc.Offline,
		Quit:          func() {},
		Current:       "v0.33.0",
	})
	sh.mu.Lock()
	sh.pending = "v0.34.0"
	sh.mu.Unlock()

	// Seed a valid v2 state first to prove mismatch clears previously rendered rows too.
	v2Payload := `{"schemaVersion":2,"accounts":[{"number":1,"email":"a@example.com","isActive":true,"switchable":true,"noStart":true}]}`
	rc.dispatch("state", []byte(v2Payload), sh.update, sh.autoEvent, nil)
	if rows := pt.panelNow().Rows; len(rows) != 1 || !strings.Contains(rows[0].Tag, "no start") {
		t.Fatalf("expected 1 marked row after v2 state, got %+v", rows)
	}

	var notified atomic.Int32
	rc.dispatch("state", []byte(v1Payload), sh.update, sh.autoEvent, func(up bool) {
		if !up && rc.schemaMismatch() {
			notified.Add(1)
		}
	})

	panel := pt.panelNow()
	if len(panel.Rows) != 0 {
		t.Fatalf("schemaVersion 1 rendered %d account rows, want 0", len(panel.Rows))
	}
	if !panel.Offline || !panel.Alert || !strings.Contains(panel.Note, "version 1 is not supported") || !strings.Contains(panel.Note, "version 2") {
		t.Fatalf("panel mismatch state = offline:%v alert:%v note:%q", panel.Offline, panel.Alert, panel.Note)
	}
	if pt.title != "⚠" || !strings.Contains(pt.tooltipNow(), "version 1") {
		t.Fatalf("title=%q tooltip=%q, want mismatch indicator", pt.title, pt.tooltipNow())
	}
	offlineRow, hasOffline := pt.item("offline")
	if !hasOffline || !offlineRow.Disabled || !strings.Contains(offlineRow.Title, "version 1") {
		t.Fatalf("menu offline row = %+v (has=%v), want disabled version-mismatch notice", offlineRow, hasOffline)
	}
	for _, it := range pt.menu {
		if strings.HasPrefix(it.ID, "switch:") {
			t.Fatalf("menu rendered misread account row %q on schemaVersion 1", it.ID)
		}
	}
	for _, id := range []string{"open", "install-update", "update", "quit"} {
		it, ok := pt.item(id)
		if !ok || it.Disabled {
			t.Errorf("menu action %q = %+v (ok=%v), want enabled", id, it, ok)
		}
	}
	for _, id := range []string{"open", "install-update", "quit"} {
		it, ok := findItem(panel.Actions, id)
		if !ok || it.Disabled {
			t.Errorf("panel action %q = %+v (ok=%v), want enabled", id, it, ok)
		}
	}
	if notified.Load() != 1 {
		t.Errorf("mismatch link notifications = %d, want 1", notified.Load())
	}

	// Disconnecting while mismatched updates UI to unreachable without firing a
	// second notification, and reconnecting to the same mismatched version does
	// not repeat the mismatch notification.
	rc.markDown(sh.update, func(up bool) { notified.Add(1) }, errors.New("eof"))
	if p := pt.panelNow(); !p.Offline || !strings.Contains(p.Note, "Engine unreachable") {
		t.Errorf("after markDown from mismatch: panel = offline:%v note:%q, want unreachable", p.Offline, p.Note)
	}
	if notified.Load() != 1 {
		t.Errorf("notifications after disconnect = %d, want 1", notified.Load())
	}
	rc.dispatch("state", []byte(v1Payload), sh.update, sh.autoEvent, func(up bool) {
		if !up && rc.schemaMismatch() {
			notified.Add(1)
		}
	})
	if p := pt.panelNow(); !p.Offline || !strings.Contains(p.Note, "version 1 is not supported") {
		t.Errorf("after v1 reconnect: panel = offline:%v note:%q, want version 1 mismatch", p.Offline, p.Note)
	}
	if notified.Load() != 1 {
		t.Errorf("notifications after v1 reconnect = %d, want 1 (no duplicate)", notified.Load())
	}
}

func TestFormatRemoteRestartCommand(t *testing.T) {
	plain := formatRemoteRestartCommand(appOptions{
		remote:    "http://127.0.0.1:7337",
		tokenFile: `\\wsl.localhost\Ubuntu\home\me\remote.token`,
	})
	if want := `tycswap app --remote http://127.0.0.1:7337 --token-file \\wsl.localhost\Ubuntu\home\me\remote.token`; plain != want {
		t.Errorf("plain = %q, want %q", plain, want)
	}

	specialPath := `C:\Users\A&B $env\O'Brien\O’Connor\remote.token`
	cmd := formatRemoteRestartCommand(appOptions{
		remote:    "http://127.0.0.1:7337",
		tokenFile: specialPath,
		open:      true,
		noUpdates: true,
		debug:     true,
	})
	want := `tycswap app --remote http://127.0.0.1:7337 --token-file 'C:\Users\A&B $env\O''Brien\O’’Connor\remote.token' --open --no-update-check --debug`
	if cmd != want {
		t.Errorf("special = %q, want %q", cmd, want)
	}
	if strings.Contains(cmd, testRemoteToken) {
		t.Errorf("restart command leaked token contents: %q", cmd)
	}
}

// After a failed automatic restart the tray names the command that starts it
// again: for PowerShell on Windows, for a POSIX shell on Linux.
func TestFormatRemoteRestartHint(t *testing.T) {
	o := appOptions{remote: "http://127.0.0.1:7337", tokenFile: "/home/me/O'Brien/remote.token", open: true, noUpdates: true, debug: true}
	got := formatRemoteRestartHint(o)
	want := `start it again: 'tycswap' 'app' '--remote' 'http://127.0.0.1:7337' '--token-file' '/home/me/O'"'"'Brien/remote.token' '--open' '--no-update-check' '--debug'`
	if runtime.GOOS == "windows" {
		want = `start it again in PowerShell: tycswap app --remote http://127.0.0.1:7337 --token-file '/home/me/O''Brien/remote.token' --open --no-update-check --debug`
	}
	if got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}
