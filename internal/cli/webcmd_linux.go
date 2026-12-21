//go:build linux

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/cerr"
	codexswitcher "github.com/tyclab/tycswap/internal/codex/switcher"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/web"
)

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
	rowsCtx, cancelRows := context.WithCancel(context.Background())
	defer cancelRows()
	d, code := newDashboard(rowsCtx, interval, debug, s, webOptions)
	if code != 0 {
		return code
	}
	defer d.stopRows(cancelRows)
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
	return 0
}

type dashboard struct {
	sw    *core.Switcher
	srv   *web.Server
	auto  *autoFacade
	codex web.CodexOps
	agy   web.CodexOps
	agySw *agyswitcher.Switcher
}

const agyStopWait = 5 * time.Second

func (d *dashboard) stopRows(cancel context.CancelFunc) {
	cancel()
	if d.agySw != nil {
		d.agySw.WaitBackground(agyStopWait)
	}
}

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

var webOptions dashboardOptions

type dashboardOptions struct {
	remoteToken      string
	updates          web.UpdatesFacade
	noUpdateSchedule bool
}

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
	if host != nil {
		host.onChange = srv.Refresh
	}
	d.srv = srv
	return d, 0
}

func dashboardDeps(ctx context.Context, d *dashboard, codexSw *codexswitcher.Switcher, agySw *agyswitcher.Switcher, interval float64, debug bool, s ioStreams) web.Deps {
	sw := d.sw
	return web.Deps{
		Facade:       disablingFacade{sw, "dashboard"},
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
