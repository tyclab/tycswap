// webcmd.go — `tycswap web`: wire the dashboard's façades, bind loopback,
// print the one-time URL, open the browser, serve until SIGINT/SIGTERM.
// `tycswap app` builds the same
// dashboard (newDashboard).
package cli

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	neturl "net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/browser"
	"github.com/tyclab/tycswap/internal/cerr"
	codexswitcher "github.com/tyclab/tycswap/internal/codex/switcher"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/web"
)

// Seams for the opener's tests: which platform's rules apply, what finally
// hands a URL to the browser, and where the user's cache directory is.
var (
	browserGOOS   = runtime.GOOS
	launchBrowser = browser.Open
	userCacheDir  = os.UserCacheDir
)

// redirectFileTTL is how long the redirect page stays on disk: the browser
// must still find it when it gets round to opening it (a cold start, or on
// WSL a hop to the Windows side), and it carries a token, so not longer. The
// timer belongs to the server process, so the page outlives a server that is
// stopped sooner.
const redirectFileTTL = 30 * time.Second

// redirectDir is the per-user directory the redirect page is written to,
// created 0700: $XDG_RUNTIME_DIR/<name> (the runtime directory is 0700 by
// its specification and gone at logout), else <user cache dir>/<name>. Never
// the shared temp directory: it is world-writable, usually a size-limited
// tmpfs with no per-user quota, so another local user could fill it and force
// the write to fail.
func redirectDir(name string) (string, error) {
	if run := os.Getenv("XDG_RUNTIME_DIR"); run != "" {
		dir := filepath.Join(run, name)
		if err := os.MkdirAll(dir, 0o700); err == nil {
			return dir, nil
		}
	}
	base, err := userCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// openBrowser opens the dashboard URL, which carries the one-time launch
// token.
//
// On Unix — WSL included — a browser launcher's argv is readable by every
// local user (/proc, ps), so the token never goes on a command line there: it
// is written into a 0600 HTML page under a private 0700 directory
// (redirectDir) that redirects to the URL, and the launcher gets that page's
// file:// URL. On WSL the launcher chain reaches the Windows browser through
// wslview, or an xdg-open that translates the Linux path. The token is
// single-use on the server side as well, so even a captured URL is dead after
// the first open. If the page cannot be written, the URL is NOT handed to a
// launcher: the error makes `tycswap web` tell the user to open the printed
// URL instead, where only their own terminal shows it.
//
// On Windows the URL goes to the browser directly: a file: page there depends
// on .html being associated with a browser and on file URLs not being blocked
// by policy, while an http link always reaches the default browser; and
// another non-administrator user cannot read a process's command line.
var openBrowser = func(url string) error {
	if browserGOOS == "windows" {
		return launchBrowser(url)
	}
	b := brand.Sanitized()
	dir, err := redirectDir(b.Name)
	if err != nil {
		return fmt.Errorf("cannot create a private directory for the redirect page: %w", err)
	}
	f, err := os.CreateTemp(dir, b.RedirectFilePrefix+"*.html")
	if err != nil {
		return fmt.Errorf("cannot write the redirect page: %w", err)
	}
	name := f.Name()
	_ = f.Chmod(0o600)
	page := "<!doctype html><meta charset=\"utf-8\"><meta http-equiv=\"refresh\" content=\"0;url=" + html.EscapeString(url) + "\"><title>" + b.DisplayName + "</title><p>Opening the " + b.DisplayName + " dashboard…</p>"
	if _, err := f.WriteString(page); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return fmt.Errorf("cannot write the redirect page: %w", err)
	}
	_ = f.Close()
	time.AfterFunc(redirectFileTTL, func() { _ = os.Remove(name) })
	return launchBrowser(fileURL(name))
}

// fileURL is the file: URL of an absolute path, escaped: "file:///tmp/a%20b.html"
// (and "file:///C:/…" for a drive path), never the raw path glued to "file://".
func fileURL(path string) string {
	p := strings.ReplaceAll(filepath.ToSlash(path), `\`, "/")
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&neturl.URL{Scheme: "file", Path: p}).String()
}

// notifyContext is signal.NotifyContext, a seam for tests.
var notifyContext = signal.NotifyContext

// webCommand handles `tycswap web [--port N] [--no-open] [--interval SECONDS] [--debug]`.
func webCommand(prog string, argv []string, s ioStreams) int {
	if len(argv) == 1 && argv[0] == "--reuse" {
		return menuOpenDashboard(prog, s)
	}
	wprog := prog + " web"
	port := 0
	interval := 5.0
	var noOpen, debug bool
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		val := func(name string) (string, bool) {
			if strings.HasPrefix(tok, name+"=") {
				return tok[len(name)+1:], true
			}
			if i+1 >= len(argv) {
				return "", false
			}
			i++
			return argv[i], true
		}
		switch {
		case tok == "--no-open":
			noOpen = true
		case tok == "--debug":
			debug = true
		case tok == "--port" || strings.HasPrefix(tok, "--port="):
			v, ok := val("--port")
			if !ok {
				return subError(wprog, s.err, "argument --port: expected one argument")
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 65535 {
				return subError(wprog, s.err, "argument --port: invalid int value: '"+v+"' (0-65535)")
			}
			port = n
		case tok == "--interval" || strings.HasPrefix(tok, "--interval="):
			v, ok := val("--interval")
			if !ok {
				return subError(wprog, s.err, "argument --interval: expected one argument")
			}
			// At least a second: every tick rebuilds the whole state (a
			// store snapshot, a process scan, the JSON), which is no use
			// faster than that.
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 1 || f > 3600 {
				return subError(wprog, s.err, "argument --interval: invalid number of seconds: '"+v+"' (1-3600)")
			}
			interval = f
		case tok == "-h" || tok == "--help":
			printer.ForceUTF8Output()
			return renderWebHelp(prog, s.out)
		default:
			return subError(wprog, s.err, "unrecognized arguments: "+tok)
		}
	}
	// Bounds the Codex rows' usage requests; they end with the server.
	rowsCtx, cancelRows := context.WithCancel(context.Background())
	defer cancelRows()
	d, code := newDashboard(rowsCtx, interval, debug, s, webOptions)
	if code != 0 {
		return code
	}
	defer d.stopRows(cancelRows)
	// Ctrl-C and SIGTERM end the serve loop through ctx; Ctrl-C is claimed
	// from the program-wide notifier's exit 130 before the server's own
	// first line, so a Ctrl-C after it is always the server's.
	ctx, stop := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer claimSignals(os.Interrupt, syscall.SIGTERM)()
	srv, auto := d.srv, d.auto
	url, err := srv.Start(net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		errorTo(s.err, "Error: "+err.Error())
		return 1
	}
	fmt.Fprintf(s.err, "Dashboard: %s\n", url)
	if !noOpen {
		if err := openBrowser(url); err != nil {
			fmt.Fprintln(s.err, "Could not open a browser; visit the URL above.")
			if debug {
				fmt.Fprintln(s.err, err.Error())
			}
		}
	}
	fmt.Fprintln(s.err, "Press Ctrl-C to stop.")
	serveErr := srv.Serve(ctx)
	auto.stopKeepingChoice()
	if serveErr != nil && !errors.Is(serveErr, context.Canceled) {
		errorTo(s.err, "Error: "+serveErr.Error())
		return 1
	}
	// A stop by Ctrl-C or SIGTERM ends with 0, as `tycswap app` does: it is
	// how the server is asked to end, not a failure.
	return 0
}

// dashboard is what newDashboard builds: the switcher, the unstarted server,
// the auto-switch engine host, and the Codex façade (nil without Codex
// accounts at launch).
type dashboard struct {
	sw    *core.Switcher
	srv   *web.Server
	auto  *autoFacade
	codex web.CodexOps
	agy   web.CodexOps
	agySw *agyswitcher.Switcher
}

// agyStopWait bounds the wait for an Agy quota read a stop has canceled.
const agyStopWait = 5 * time.Second

// stopRows ends the rows' reads with their context and waits for the Agy
// background quota read, so its staged copy of the login is deleted before the
// process exits.
func (d *dashboard) stopRows(cancel context.CancelFunc) {
	cancel()
	if d.agySw != nil {
		d.agySw.WaitBackground(agyStopWait)
	}
}

// switchTo is the tray's switch: a row key's provider decides the
// switcher, as on the dashboard's switch route. A side-provider switch returns
// the sessions still running on the old account.
func (d *dashboard) switchTo(key string) ([]int, error) {
	provider, ref := splitRowKey(key)
	var ops web.CodexOps
	var title string
	switch provider {
	case reporting.ProviderClaude:
		before := markOf(d.sw)
		_, err := d.sw.SwitchTo(ref, false)
		if err == nil {
			logSwitchSince(d.sw, before, "tray")
		}
		return nil, err
	case reporting.ProviderCodex:
		ops, title = d.codex, "Codex"
	case reporting.ProviderAgy:
		ops, title = d.agy, "Agy"
	default:
		return nil, cerr.AccountNotFound("no %s accounts in this app: %s", provider, key)
	}
	if ops == nil {
		return nil, cerr.AccountNotFound("no %s accounts in this app: %s", title, key)
	}
	res, err := ops.SwitchTo(ref)
	if err != nil {
		return nil, err
	}
	if already, _ := res["alreadyActive"].(bool); !already {
		d.sw.Log.Action("Switched to "+title+" account "+ref, "tray")
	}
	pids, _ := res["runningPids"].([]int)
	return pids, nil
}

// webOptions are `tycswap web`'s dashboard options: none. A var so a test can
// keep the server from checking for updates on its own.
var webOptions dashboardOptions

// dashboardOptions are what `tycswap app` adds to the dashboard `tycswap web`
// serves.
type dashboardOptions struct {
	// remoteToken is the bearer a remote tray presents; "" for none.
	remoteToken string
	// updates replaces the updates host with the tray shell's facade,
	// which checks on its own schedule; nil keeps the host.
	updates web.UpdatesFacade
	// noUpdateSchedule: the server never checks by itself, only the page's
	// Check now does (`app --no-update-check`).
	noUpdateSchedule bool
}

// Keep both providers ready so a first account appears without restarting the dashboard.
func newDashboard(ctx context.Context, interval float64, debug bool, s ioStreams, o dashboardOptions) (*dashboard, int) {
	sw, err := constructSwitcher(debug, s.err)
	if err != nil {
		errorTo(s.err, "Error: "+err.Error())
		return nil, 1
	}
	if code, blocked := guardRoot(s.err); blocked {
		return nil, code
	}
	codexSw := newQuietCodexSwitcher()
	agySw := newQuietAgySwitcher()
	auto := newAutoFacade(sw, codexSw, agySw)
	auto.managedBy = strings.TrimSpace(os.Getenv(brand.Sanitized().EnvPrefix + "_AUTO_MANAGED_BY"))
	codex := newCodexOps(codexSw)
	agy := newAgyOps(agySw)
	var host *updatesHost
	updates := o.updates
	if updates == nil {
		host = newUpdatesHost(sw.BackupDir())
		updates = host
	}
	d := &dashboard{sw: sw, auto: auto, codex: codex, agy: agy, agySw: agySw}
	deps := dashboardDeps(ctx, d, codexSw, agySw, interval, debug, s)
	deps.SpendDeps = spendDeps(sw, codexSw, agySw, deps.Logger)
	deps.Updates = updates
	deps.UpdatesOwnSchedule = host == nil || o.noUpdateSchedule
	deps.RemoteToken = o.remoteToken
	srv, err := web.New(deps)
	if err != nil {
		errorTo(s.err, "Error: "+err.Error())
		return nil, 1
	}
	// A check that learns something pushes a fresh state at once.
	if host != nil {
		host.onChange = srv.Refresh
	}
	d.srv = srv
	return d, 0
}

// dashboardDeps is the dashboard's wiring over d's switcher, engine host and
// Codex/Agy façades, which newDashboard serves with its updates and remote token.
func dashboardDeps(ctx context.Context, d *dashboard, codexSw *codexswitcher.Switcher, agySw *agyswitcher.Switcher, interval float64, debug bool, s ioStreams) web.Deps {
	sw := d.sw
	return web.Deps{
		Facade:       sw,
		Snapshot:     providers.NewMultiSnapshotSource(ctx, sw, codexSw, agySw),
		Accounts:     dashboardAccounts{Switcher: sw, dashboard: d},
		Codex:        d.codex,
		Agy:          d.agy,
		AgyPresent:   agyHomePresent,
		Fable:        quietFable{sw},
		Settings:     settingsFacade{root: sw.BackupDir()},
		Auto:         d.auto,
		AutoEvents:   d.auto.Events(),
		AccountSetup: openAccountSetup,
		UIPrefs:      uiPrefs{path: appStatePath(sw.BackupDir())},
		CurrentLogin: func() (string, bool) { return currentLogin(sw) },
		BuildReads:   d.buildReads(ctx, codexSw, agySw),
		Sessions:     web.SessionsIn(sw.BackupDir()),
		Kill:         web.DefaultKill,
		Interval:     time.Duration(interval * float64(time.Second)),
		Logger: func(m string) {
			if debug {
				fmt.Fprintln(s.err, m)
			}
		},
		ActionLog: sw.Log.Action,
	}
}

// currentLogin is the live login's email, for the "Add your current login"
// callout; the store reads it from Claude Code's config file.
func currentLogin(sw *core.Switcher) (string, bool) {
	email, _, ok := sw.GetCurrentAccount()
	return email, ok && email != ""
}

func renderWebHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, `usage: %[1]s web [-h] [--port N] [--no-open] [--interval SECONDS] [--debug]
       %[1]s web --reuse

Serve the local dashboard on 127.0.0.1 and open it in the browser. The URL
carries a one-time token; only the browser that opens it can drive the page.

options:
  --port N          fixed port (default 0 = any free port)
  --reuse           open the running app dashboard; start the app if needed
  --no-open         print the URL only
  --interval S      live-state poll interval in seconds (1-3600, default 5)
  --debug           log errors to stderr
`, prog)
	return 0
}
