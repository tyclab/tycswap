//go:build linux

// Tests for `app --remote`: the flag grammar and its conflicts,
// the token file the headless app writes and takes away, the client against
// a real web.Server with fakes of its own (the web package's fakes stay
// unexported) and against bare httptest servers for what a real one never
// does (redirects, an endless line, silence), the event loop with its
// reconnect, watchdog and token re-read, the autostart arguments and the
// whole command over a fake tray.
// Everything is offline and under a temp HOME.
package cli

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/web"
)

func stopViaNotifyContext(t *testing.T) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	prev := notifyContext
	notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
		return context.WithCancel(ctx)
	}
	t.Cleanup(func() { notifyContext = prev; cancel() })
	return cancel
}

// -- the token file ----------------------------------------------------------

func TestRemoteTokenFile(t *testing.T) {
	tok, err := mintRemoteToken(strings.NewReader(strings.Repeat("ab", 16)))
	if _, decErr := hex.DecodeString(tok); err != nil || len(tok) != 32 || decErr != nil {
		t.Fatalf("mint = %q, %v", tok, err)
	}
	if _, err := mintRemoteToken(strings.NewReader("short")); err == nil {
		t.Error("a short read must fail, not yield a weak token")
	}
	root := filepath.Join(t.TempDir(), "tycswap")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	path := remoteTokenPath(root)
	if path != filepath.Join(root, "remote.token") {
		t.Errorf("path = %q", path)
	}
	if err := writeRemoteToken(path, tok); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(raw)) != tok {
		t.Fatalf("file = %q, %v", raw, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o, want 600", fi.Mode().Perm())
		}
	}
	// No temp file is left beside it.
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want the token only", len(entries))
	}
	// A second start overwrites, and removal is idempotent.
	if err := writeRemoteToken(path, "second"); err != nil {
		t.Fatal(err)
	}
	removeRemoteToken(path)
	removeRemoteToken(path)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("token file still there after remove: %v", err)
	}
}

// The headless app — the distro side of the remote tray — mints a token, hands it to its
// server, writes it where stderr says and takes it away when it is stopped.
// Driven through the command, not the helpers: this is the seam the whole
// feature hangs on.
func TestHeadlessAppWritesTheRemoteToken(t *testing.T) {
	home := appTestHome(t)
	stop := stopViaNotifyContext(t)
	var out, errb syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- run("tycswap", []string{"app", "--headless", "--port", "0", "--no-update-check"},
			ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
	}()
	var path, url string
	waitUntil(t, "the Dashboard and Remote token lines", func() bool {
		for _, line := range strings.Split(errb.String(), "\n") {
			if rest, ok := strings.CutPrefix(line, "Remote token: "); ok {
				path = strings.TrimSuffix(rest, " (for tycswap app --remote)")
			}
			if rest, ok := strings.CutPrefix(line, "Dashboard: "); ok {
				url = rest
			}
		}
		return path != "" && url != ""
	})
	if !strings.HasPrefix(path, home) || filepath.Base(path) != "remote.token" || filepath.Dir(path) != filepath.Dir(appLockPath()) {
		t.Errorf("token path %q, want remote.token beside app.lock under %q", path, home)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if tok := strings.TrimSpace(string(raw)); len(tok) != 2*remoteTokenBytes || strings.Trim(tok, "0123456789abcdef") != "" {
		t.Fatalf("token file holds %q", raw)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o, want 600", fi.Mode().Perm())
		}
	}
	// stderr is no terminal here, so the line leaves the launch token out.
	if strings.Contains(url, "token=") || !strings.HasSuffix(url, "/ (open it with tycswap web --reuse)") {
		t.Errorf("Dashboard line %q", url)
	}
	// The server honours exactly that token: the client reads the file
	// and gets the state, and a wrong token is refused.
	base := url[:strings.Index(url, "/ (")]
	rc := newRemoteClient(base, path)
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	if _, err := rc.State(); err != nil {
		t.Fatalf("GET /api/state with the token from the file: %v", err)
	}
	wrong := newRemoteClient(base, tokenFile(t, strings.Repeat("0", 32)))
	_ = wrong.loadToken()
	if _, err := wrong.State(); err == nil || !strings.Contains(err.Error(), "refused the token") {
		t.Errorf("a wrong token: %v", err)
	}
	// Ctrl-C / SIGTERM: the app ends with 0 and the token is gone.
	stop()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit = %d, stderr = %q", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("app --headless did not stop")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("token file still there after the app stopped: %v", err)
	}
}

// -- a dashboard with fakes --------------------------------------------------

// fakeFacade is the least web.Facade a dashboard server needs, for the
// remote tray's server and the updates end to end: a roster (none unless
// given), SwitchTo recorded and failing with switchErr, the backup
// directory, and nothing else.
type fakeFacade struct {
	mu        sync.Mutex
	calls     []string
	switchErr error
	accounts  []reporting.AccountSnapshot
	dir       string
}

func (f *fakeFacade) record(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
}

func (f *fakeFacade) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeFacade) AccountsSnapshot(map[string]bool) *reporting.AccountsSnapshot {
	snap := &reporting.AccountsSnapshot{Accounts: f.accounts}
	for _, a := range f.accounts {
		if a.IsActive {
			snap.ActiveNumber = a.Number
		}
	}
	return snap
}

func (f *fakeFacade) SwitchTo(id string, jsonOut bool) (map[string]any, error) {
	f.record("SwitchTo(" + id + ")")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.switchErr != nil {
		return nil, f.switchErr
	}
	return map[string]any{"switched": true}, nil
}

func (f *fakeFacade) Switch(*string, bool) (map[string]any, error) {
	return nil, errors.New("not in this test")
}
func (f *fakeFacade) SetAccountDisabled(string, bool) error                    { return nil }
func (f *fakeFacade) RemoveAccount(string, bool) error                         { return nil }
func (f *fakeFacade) AddAccount(*int, bool, *string) error                     { return nil }
func (f *fakeFacade) AddAccountFromToken(string, *string, *string, bool) error { return nil }
func (f *fakeFacade) BackupDir() string                                        { return f.dir }
func (f *fakeFacade) SetPollPolicyInputs(float64, []string)                    {}
func (f *fakeFacade) ClearPollPolicyInputs()                                   {}

// remoteFakeAuto records engine calls and reports a settable running flag.
type remoteFakeAuto struct {
	mu      sync.Mutex
	calls   []string
	running bool
}

func (a *remoteFakeAuto) record(s string) {
	a.mu.Lock()
	a.calls = append(a.calls, s)
	a.mu.Unlock()
}

func (a *remoteFakeAuto) Calls() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls...)
}

func (a *remoteFakeAuto) View() web.AutoView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return web.AutoView{Available: true, Running: a.running, Hosted: a.running, Threshold: 97}
}

func (a *remoteFakeAuto) Start() error {
	a.record("Start(real)")
	a.mu.Lock()
	a.running = true
	a.mu.Unlock()
	return nil
}

func (a *remoteFakeAuto) Stop() error {
	a.record("Stop")
	a.mu.Lock()
	a.running = false
	a.mu.Unlock()
	return nil
}

type remoteFakeSettings struct {
	mu    sync.Mutex
	calls []string
}

func (s *remoteFakeSettings) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

func (s *remoteFakeSettings) Effective() []web.SettingView {
	return []web.SettingView{{Key: "autoswitch.sevenDayThreshold", Value: 97.0}}
}

func (s *remoteFakeSettings) Set(dotted, raw string) (any, error) {
	s.mu.Lock()
	s.calls = append(s.calls, "Set("+dotted+","+raw+")")
	s.mu.Unlock()
	return raw, nil
}

func (s *remoteFakeSettings) Unset(dotted string) (bool, error) {
	s.mu.Lock()
	s.calls = append(s.calls, "Unset("+dotted+")")
	s.mu.Unlock()
	return true, nil
}

// remoteFakeCodex is the dashboard's Codex façade: a recorded switch
// that reports codex pid 4242 still running.
type remoteFakeCodex struct {
	mu    sync.Mutex
	calls []string
}

func (c *remoteFakeCodex) record(s string) {
	c.mu.Lock()
	c.calls = append(c.calls, s)
	c.mu.Unlock()
}

func (c *remoteFakeCodex) Calls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.calls...)
}

func (c *remoteFakeCodex) SwitchTo(id string) (map[string]any, error) {
	c.record("SwitchTo(" + id + ")")
	return map[string]any{"number": id, "email": "dana@example.com", "runningPids": []int{4242}, "alreadyActive": false}, nil
}
func (c *remoteFakeCodex) SetAccountDisabled(string, bool) error { return nil }
func (c *remoteFakeCodex) RemoveAccount(string) error            { return nil }
func (c *remoteFakeCodex) AddCurrent() (map[string]any, error)   { return nil, nil }

// remoteFixture is a real web.Server over the fakes, serving on loopback with
// the remote token, exactly what the app in the distro runs.
type remoteFixture struct {
	srv    *web.Server
	base   string
	fa     *fakeFacade
	codex  *remoteFakeCodex
	auto   *remoteFakeAuto
	set    *remoteFakeSettings
	autoEv chan web.AutoEventView
	cancel context.CancelFunc
	served chan error
}

// startRemoteServer binds addr ("127.0.0.1:0" for any port) and serves until
// stop. The poll ticker never fires: every state the client sees is the
// initial SSE frame or one a mutation broadcast.
func startRemoteServer(t *testing.T, token, addr string, configure ...func(*web.Deps)) *remoteFixture {
	t.Helper()
	fx := &remoteFixture{
		fa: &fakeFacade{dir: "/tmp/backups", accounts: []reporting.AccountSnapshot{
			{Number: "1", Email: "alice@example.com", Alias: "work", Kind: "oauth", IsActive: true, Switchable: true},
			{Number: "2", Email: "bob@example.com", Kind: "oauth", Switchable: true},
		}},
		codex:  &remoteFakeCodex{},
		auto:   &remoteFakeAuto{},
		set:    &remoteFakeSettings{},
		autoEv: make(chan web.AutoEventView),
		served: make(chan error, 1),
	}
	deps := web.Deps{
		Facade:     fx.fa,
		Codex:      fx.codex,
		Auto:       fx.auto,
		AutoEvents: fx.autoEv,
		Settings:   fx.set,
		Sessions:   func() web.SessionsView { return web.SessionsView{} },
		// Not this process's environment and ~/.claude/settings.json.
		AuthOverrides: func() web.AuthOverridesView { return web.AuthOverridesView{} },
		Kill:          func(int, int64) error { return nil },
		Interval:      time.Hour,
		Ticker:        func(time.Duration) (<-chan time.Time, func()) { return make(chan time.Time), func() {} },
		RemoteToken:   token,
	}
	for _, apply := range configure {
		apply(&deps)
	}
	srv, err := web.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	url, err := srv.Start(addr)
	if err != nil {
		t.Fatal(err)
	}
	fx.srv = srv
	fx.base = url[:strings.Index(url, "/?token=")]
	ctx, cancel := context.WithCancel(context.Background())
	fx.cancel = cancel
	go func() { fx.served <- srv.Serve(ctx) }()
	t.Cleanup(fx.stop)
	return fx
}

// stop ends the server and waits for Serve to return; a second call is a
// no-op.
func (fx *remoteFixture) stop() {
	fx.cancel()
	select {
	case <-fx.served:
	case <-time.After(5 * time.Second):
	}
	fx.served <- nil
}

// fireAuto pushes one engine event through the server's AutoEvents seam.
func (fx *remoteFixture) fireAuto(t *testing.T, ev web.AutoEventView) {
	t.Helper()
	select {
	case fx.autoEv <- ev:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve loop did not accept an auto event")
	}
}

func newTestRemoteClient(t *testing.T, fx *remoteFixture, tok string) *remoteClient {
	t.Helper()
	rc := newRemoteClient(fx.base, tokenFile(t, tok))
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	return rc
}

// -- the client --------------------------------------------------------------

func TestRemoteClientCalls(t *testing.T) {
	fx := startRemoteServer(t, testRemoteToken, "127.0.0.1:0")
	rc := newTestRemoteClient(t, fx, testRemoteToken)

	st, err := rc.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Accounts) != 2 || rowNumber(st.Accounts[0]) != "1" || !boolOf(st.Accounts[0]["isActive"]) || st.Auto == nil || st.Auto.Running {
		t.Errorf("state = %+v", st)
	}
	if rc.AutoRunning() {
		t.Error("AutoRunning before the engine started")
	}
	if _, err := rc.Switch("claude:2"); err != nil {
		t.Fatal(err)
	}
	if calls := fx.fa.Calls(); len(calls) != 1 || calls[0] != "SwitchTo(2)" {
		t.Errorf("facade calls = %v", calls)
	}
	// A mutation refreshes the cache at once: the shell repaints from it
	// right after the click, before the stream's broadcast arrives.
	if err := rc.AutoStart(); err != nil {
		t.Fatal(err)
	}
	if !rc.AutoRunning() {
		t.Error("AutoRunning should be true right after AutoStart, without a State()")
	}
	if err := rc.AutoStop(); err != nil {
		t.Fatal(err)
	}
	if rc.AutoRunning() {
		t.Error("AutoRunning should be false right after AutoStop")
	}
	if got := strings.Join(fx.auto.Calls(), ","); got != "Start(real),Stop" {
		t.Errorf("auto calls = %s", got)
	}
	// Launch hands back the server's own one-time URL, rebuilt from its
	// checked parts.
	u, err := rc.Launch()
	if err != nil || u != fx.srv.URL() {
		t.Errorf("Launch = %q, %v; want %q", u, err, fx.srv.URL())
	}
	// A refused call carries the server's own message.
	fx.fa.mu.Lock()
	fx.fa.switchErr = cerr.AccountNotFound("Account 9 not found")
	fx.fa.mu.Unlock()
	if _, err := rc.Switch("claude:9"); err == nil || err.Error() != "Account 9 not found" {
		t.Errorf("Switch(9) = %v, want the server's message", err)
	}
}

func TestRemoteClientReReadsTokenOn401(t *testing.T) {
	fx := startRemoteServer(t, testRemoteToken, "127.0.0.1:0")
	// The file held yesterday's token when the tray started…
	path := tokenFile(t, strings.Repeat("0", 32))
	rc := newRemoteClient(fx.base, path)
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	// …and the engine has since written today's.
	if err := os.WriteFile(path, []byte(testRemoteToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := rc.State(); err != nil {
		t.Fatalf("State after the token changed: %v", err)
	}
	if rc.currentToken() != testRemoteToken {
		t.Error("the client should hold the re-read token")
	}
	// A file that stays wrong is reported as such, once, not retried forever.
	if err := os.WriteFile(path, []byte("ffffffffffffffffffffffffffffffff\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	if _, err := rc.State(); err == nil || !strings.Contains(err.Error(), "refused the token in "+path) {
		t.Errorf("State with a wrong token: %v", err)
	}
	// An engine that is not there is a connection error, named with its URL.
	gone := newRemoteClient("http://127.0.0.1:1", path)
	if _, err := gone.State(); err == nil || !strings.Contains(err.Error(), "engine at http://127.0.0.1:1") {
		t.Errorf("unreachable engine: %v", err)
	}
}

// The event loop delivers state and auto frames, reports an outage once when
// the engine goes away, and reconnects — reporting the link back once — when
// an engine answers on the same address again.
func TestRemoteEventsLoopDeliversAndReconnects(t *testing.T) {
	fastRemote(t, remoteStaleAfter)
	fx := startRemoteServer(t, testRemoteToken, "127.0.0.1:0")
	rc := newTestRemoteClient(t, fx, testRemoteToken)
	rec := newLinkRecorder()
	if down, _ := rc.Offline(); !down {
		t.Fatal("before the first frame the engine counts as unreachable")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { rc.run(ctx, rec.onState, rec.onAuto, rec.onLink); close(done) }()

	// The initial frame.
	if st := waitState(t, rec.states); len(st.Accounts) != 2 {
		t.Errorf("first state = %+v", st)
	}
	if down, _ := rc.Offline(); down {
		t.Error("reachable after the first frame")
	}
	// An engine event arrives as an auto frame, followed by a fresh state.
	fx.fireAuto(t, web.AutoEventView{Kind: "switch", Account: "2", Message: "switched"})
	select {
	case ev := <-rec.autos:
		if ev.Kind != "switch" || ev.Account != "2" {
			t.Errorf("auto frame = %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no auto frame")
	}
	waitState(t, rec.states)
	// A mutation's broadcast reaches the stream and the client's cache too.
	if err := rc.AutoStart(); err != nil {
		t.Fatal(err)
	}
	if st := waitState(t, rec.states); st.Auto == nil || !st.Auto.Running || !rc.AutoRunning() {
		t.Errorf("state after AutoStart = %+v, AutoRunning = %v", st.Auto, rc.AutoRunning())
	}

	// The engine goes away: one outage notice, the link down.
	fx.stop()
	waitLink(t, rec.links, false)
	if down, why := rc.Offline(); !down || why != "engine unreachable at "+fx.base {
		t.Errorf("Offline = %v, %q", down, why)
	}
	// The loop keeps retrying without announcing the same outage again.
	time.Sleep(150 * time.Millisecond)
	select {
	case up := <-rec.links:
		t.Fatalf("unexpected link change %v during the outage", up)
	default:
	}

	// A new engine on the same address (the app in the distro came back,
	// with a new token in the same file): the link comes back once. The
	// file changes first, so the reconnect finds the new token in place;
	// the 401-driven re-read on the stream has its own test below.
	port := fx.base[strings.LastIndex(fx.base, ":")+1:]
	if err := os.WriteFile(rc.tokenFile, []byte("505152535455565758595a5b5c5d5e5f\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	startRemoteServer(t, "505152535455565758595a5b5c5d5e5f", "127.0.0.1:"+port)
	waitLink(t, rec.links, true)
	if st := waitState(t, rec.states); st.Auto == nil || st.Auto.Running {
		t.Errorf("state from the new engine = %+v", st.Auto)
	}
	if down, _ := rc.Offline(); down {
		t.Error("reachable again")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return after cancel")
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	joined := strings.Join(rec.events, ",")
	if strings.Count(joined, "link:down") != 1 || strings.Count(joined, "link:up") != 1 {
		t.Errorf("events = %s, want exactly one link:down and one link:up", joined)
	}
}

// A stream the engine refuses with 401 is a token problem, not an outage:
// Offline names the file, and once the file holds the right token the next
// attempt's re-read gets in — the stream-side counterpart of
// TestRemoteClientReReadsTokenOn401. The server is up with token B from
// the start while the file holds A, so the 401 is certain, not a matter
// of scheduling.
func TestRemoteStreamRefusedTokenNamesTheFile(t *testing.T) {
	fastRemote(t, remoteStaleAfter)
	const current = "505152535455565758595a5b5c5d5e5f"
	fx := startRemoteServer(t, current, "127.0.0.1:0")
	path := tokenFile(t, testRemoteToken) // yesterday's
	rc := newRemoteClient(fx.base, path)
	if err := rc.loadToken(); err != nil {
		t.Fatal(err)
	}
	rec := newLinkRecorder()
	startLoop(t, rc, rec)
	want := "engine at " + fx.base + " refused the token in " + path
	waitUntil(t, "the refused-token reason", func() bool {
		down, why := rc.Offline()
		return down && why == want
	})
	// The engine was never reached with a good token: nothing to announce.
	select {
	case up := <-rec.links:
		t.Fatalf("link change %v before the link ever worked", up)
	default:
	}
	if err := os.WriteFile(path, []byte(current+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitState(t, rec.states)
	if down, why := rc.Offline(); down {
		t.Errorf("Offline after the re-read = %v, %q", down, why)
	}
	select {
	case up := <-rec.links:
		t.Fatalf("link change %v: the first success is silent", up)
	default:
	}
}

// -- the command -------------------------------------------------------------

// Two remote trays cannot run: the second says so like the local app does.
func TestRemoteModeIsSingleInstance(t *testing.T) {
	appLockHome(t)
	lock, held, err := heldElsewhere(acquireRemoteLock)
	if err != nil || !held {
		t.Fatalf("first lock: %v, %v", held, err)
	}
	t.Cleanup(func() { _ = lock.Release() })
	prev := newTray
	newTray = func(tray.Icon, tray.Options) (tray.Tray, error) { t.Fatal("no tray should be built"); return nil, nil }
	t.Cleanup(func() { newTray = prev })
	code, _, errStr := runCLI(t, []string{"app", "--remote", "http://127.0.0.1:1", "--token-file", tokenFile(t, testRemoteToken)}, false, false)
	if code != 1 || !strings.Contains(errStr, "already running") {
		t.Errorf("exit = %d, stderr = %q", code, errStr)
	}
	// The local app's lock is a different one: a remote tray does not block
	// it (one instance per side).
	if appIsRunning() {
		t.Error("a remote tray must not count as the local app")
	}
}

// Usage errors from the remote flags exit 2 through the command.
func TestRemoteModeUsageErrors(t *testing.T) {
	cleanHome(t)
	testutil.Unsetenv(t, remoteTokenFileEnv())
	code, _, errStr := runCLI(t, []string{"app", "--remote", "http://127.0.0.1:7337"}, false, false)
	if code != 2 || !strings.Contains(errStr, "--token-file") {
		t.Errorf("exit = %d, stderr = %q", code, errStr)
	}
	code, _, errStr = runCLI(t, []string{"app", "--remote", "http://127.0.0.1:7337", "--token-file", "/t", "--headless"}, false, false)
	if code != 2 || !strings.Contains(errStr, "not allowed with --headless") {
		t.Errorf("exit = %d, stderr = %q", code, errStr)
	}
}

// The whole command over a fake tray: the first paint says unreachable
// before the stream connects, the engine's state follows, a click reaches
// the engine, "Open dashboard" opens the checked launch URL, Quit exits 0
// and frees remote.lock — and an engine that was there from the start is
// not announced as an outage.
func TestRemoteModeRunsTheTray(t *testing.T) {
	appLockHome(t)
	checks := &remoteUpdateChecks{}
	fx := startRemoteServer(t, testRemoteToken, "127.0.0.1:0", func(d *web.Deps) {
		d.Updates = checks
		d.UpdatesOwnSchedule = true
	})
	ft := &blockingTray{done: make(chan struct{})}
	var opts atomic.Pointer[tray.Options]
	prev := newTray
	newTray = func(_ tray.Icon, o tray.Options) (tray.Tray, error) { opts.Store(&o); return ft, nil }
	t.Cleanup(func() { newTray = prev })
	opened := stubOpener(t, "windows")
	path := tokenFile(t, testRemoteToken)
	var out, errb syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- run("tycswap", []string{"app", "--remote", fx.base, "--token-file", path, "--no-update-check"},
			ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
	}()
	// The shell sets the title before the menu: wait for both to show the
	// engine, so the menu checked below is not the unreachable one.
	waitUntil(t, "the engine's state in the title and the menu", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		_, offline := findItem(ft.menu, "offline")
		return strings.HasPrefix(ft.title, "#1") && len(ft.menu) > 0 && !offline
	})
	ft.mu.Lock()
	titles := append([]string(nil), ft.titles...)
	first := ft.firstMenu
	ft.mu.Unlock()
	if len(titles) == 0 || titles[0] != "⚠" {
		t.Errorf("titles = %q, want the first to be the unreachable glyph", titles)
	}
	var offline bool
	for _, it := range first {
		offline = offline || it.ID == "offline"
	}
	if !offline {
		t.Error("the first menu should lead with the unreachable row")
	}
	if _, has := ft.item("offline"); has {
		t.Error("the row should be gone once the state arrived")
	}
	// A click goes through the shell to the engine in the distro.
	o := opts.Load()
	if o == nil || o.OnClick == nil {
		t.Fatal("the tray was built without a click handler")
	}
	o.OnClick("switch:claude:2")
	if calls := fx.fa.Calls(); len(calls) != 1 || calls[0] != "SwitchTo(2)" {
		t.Errorf("facade calls = %v", calls)
	}
	o.OnClick("open")
	if len(*opened) != 1 || (*opened)[0] != fx.srv.URL() {
		t.Errorf("browser got %q, want the engine's launch URL %q", *opened, fx.srv.URL())
	}
	if checks.count.Load() != 0 {
		t.Fatal("update schedule ran with --no-update-check")
	}
	o.OnClick("updates-open")
	if checks.count.Load() != 1 || len(*opened) != 2 || (*opened)[1] != fx.srv.URL()+"&show=updates" {
		t.Fatalf("manual dashboard check: %d, opened %q", checks.count.Load(), *opened)
	}
	if item, ok := ft.item("sessions-open"); ok && item.Title == "Sessions…" && item.Clickable() {
		o.OnPanelAction(tray.PanelAction{Kind: "command", Key: item.Choice()})
		if len(*opened) != 3 || (*opened)[2] != fx.srv.URL()+"&show=sessions" || checks.count.Load() != 1 {
			t.Error("Sessions… did not open the remote engine's sessions launch URL independently of update checks")
		}
	} else {
		t.Error("remote tray has no Sessions… command")
	}
	ft.mu.Lock()
	notes := append([]string(nil), ft.notes...)
	ft.mu.Unlock()
	for _, n := range notes {
		if strings.Contains(n, "unreachable") {
			t.Errorf("an engine up from the start was announced as an outage: %q", n)
		}
	}
	o.OnClick("quit")
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit = %d, stderr = %q", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("app --remote did not exit on Quit")
	}
	if !strings.Contains(errb.String(), "Remote engine: "+fx.base+" (token from "+path+")") {
		t.Errorf("stderr = %q", errb.String())
	}
	lock, held, err := acquireRemoteLock()
	if err != nil || !held {
		t.Fatalf("remote lock after the exit: %v, %v", held, err)
	}
	_ = lock.Release()
}

// The remote tray posts the row key it was given, verbatim: a Codex key
// reaches the engine's Codex façade, whose running PIDs come back for the
// notification, and a Claude key the Claude one, which has none.
func TestRemoteSwitchPostsRowKey(t *testing.T) {
	fx := startRemoteServer(t, testRemoteToken, "127.0.0.1:0")
	rc := newTestRemoteClient(t, fx, testRemoteToken)
	pids, err := rc.Switch("codex:2")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pids, []int{4242}) || !reflect.DeepEqual(fx.codex.Calls(), []string{"SwitchTo(2)"}) || len(fx.fa.Calls()) != 0 {
		t.Errorf("codex switch: pids %v, codex calls %v, claude calls %v", pids, fx.codex.Calls(), fx.fa.Calls())
	}
	pids, err = rc.Switch("claude:2")
	if err != nil {
		t.Fatal(err)
	}
	if pids != nil || !reflect.DeepEqual(fx.fa.Calls(), []string{"SwitchTo(2)"}) || len(fx.codex.Calls()) != 1 {
		t.Errorf("claude switch: pids %v, claude calls %v, codex calls %v", pids, fx.fa.Calls(), fx.codex.Calls())
	}
	if _, err := rc.Switch("2"); err == nil {
		t.Error("a bare slot was taken for a key")
	}
}

func TestRemoteModePublishesAndRemovesConnectionOnLinux(t *testing.T) {
	appLockHome(t)
	fx := startRemoteServer(t, testRemoteToken, "127.0.0.1:0")
	ft := &blockingTray{done: make(chan struct{})}
	var opts atomic.Pointer[tray.Options]
	prev := newTray
	newTray = func(_ tray.Icon, o tray.Options) (tray.Tray, error) { opts.Store(&o); return ft, nil }
	t.Cleanup(func() { newTray = prev })
	path := tokenFile(t, testRemoteToken)
	var out, errb syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- run("tycswap", []string{"app", "--remote", fx.base, "--token-file", path, "--no-update-check"},
			ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
	}()
	connPath := dashboardConnectionPath(true)
	waitUntil(t, "remote.connection.json written", func() bool {
		_, err := os.Stat(connPath)
		return err == nil
	})
	raw, err := os.ReadFile(connPath)
	if err != nil {
		t.Fatal(err)
	}
	var conn dashboardConnection
	if err := json.Unmarshal(raw, &conn); err != nil || conn.Base != fx.base || conn.TokenFile != path {
		t.Fatalf("remote.connection.json = %s, want base=%q tokenFile=%q", raw, fx.base, path)
	}
	opts.Load().OnClick("quit")
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %q", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("app --remote did not exit on Quit")
	}
	if _, err := os.Stat(connPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("remote.connection.json still exists after quit: %v", err)
	}
}

type remoteUpdateChecks struct{ count atomic.Int32 }

func (c *remoteUpdateChecks) View() web.UpdatesView { return web.UpdatesView{} }
func (c *remoteUpdateChecks) Check() error {
	c.count.Add(1)
	return nil
}
func (c *remoteUpdateChecks) Apply(string) (web.UpdateResult, error) {
	return web.UpdateResult{}, errors.New("unexpected install")
}
