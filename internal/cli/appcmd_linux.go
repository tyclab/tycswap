//go:build linux

package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/tyclab/tycswap/internal/autostart"
	"github.com/tyclab/tycswap/internal/ccversion"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/switching"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/update"
	"github.com/tyclab/tycswap/internal/version"
	"github.com/tyclab/tycswap/internal/web"
)

// claudeCodeCheckFirst is when the app first looks at Claude Code: soon,
// but after the start-up work.
var claudeCodeCheckFirst = 30 * time.Second

// appCommand handles `tycswap app [flags]`.
func appCommand(prog string, argv []string, s ioStreams) int {
	aprog := prog + " app"
	o, err := parseAppArgs(argv)
	if errors.Is(err, errHelp) {
		printer.ForceUTF8Output()
		return renderAppHelp(prog, s.out)
	}
	if err != nil {
		return subError(aprog, s.err, err.Error())
	}
	if o.autostart != "" {
		return appAutostart(o.autostart, autostartConfig(o), s)
	}
	if !o.headless {
		s = releaseAppConsole(s)
	}
	if o.remote != "" {
		return runRemoteApp(o, s)
	}

	lock, got, lerr := acquireAppLock()
	switch {
	case lerr != nil:
		fmt.Fprintln(s.err, "could not take the single-instance lock: "+lerr.Error())
	case !got:
		errorTo(s.err, brandName()+" app is already running on this machine (its icon is in the tray). Quit it first.")
		return 1
	default:
		defer func() {
			if lock != nil {
				_ = lock.Release()
			}
		}()
	}

	var sh *appShell
	var t tray.Tray
	if !o.headless {
		t, err = newTray(plainTrayIcon(), tray.Options{
			Tooltip: brandName(),
			OnClick: func(id string) {
				if sh != nil {
					sh.click(id)
				}
			},
			OnPanelAction: func(action tray.PanelAction) {
				if sh != nil {
					sh.panelAction(action)
				}
			},
			OnActivate: func() {
				if sh != nil {
					sh.click("open")
				}
			},
		})
		if err != nil && !errors.Is(err, tray.ErrUnsupported) {
			errorTo(s.err, "Error: "+err.Error())
			return 1
		}
	}
	var updates *updatesFacade
	opts := dashboardOptions{noUpdateSchedule: o.noUpdates}
	if t != nil {
		updates = &updatesFacade{}
		opts.updates = updates
	}
	opts.remoteToken, err = mintRemoteToken(rand.Reader)
	if err != nil {
		errorTo(s.err, "Error: "+err.Error())
		return 1
	}
	rowsCtx, cancelRows := context.WithCancel(context.Background())
	defer cancelRows()
	d, code := newDashboard(rowsCtx, o.interval, o.debug, s, opts)
	if code != 0 {
		return code
	}
	defer d.stopRows(cancelRows)
	ctx, cancel := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	defer claimSignals(os.Interrupt, syscall.SIGTERM)()
	tokenPath := remoteTokenPath(d.sw.BackupDir())
	removeConnection := func() {}
	if err := writeRemoteToken(tokenPath, opts.remoteToken); err != nil {
		fmt.Fprintln(s.err, "remote token: "+err.Error())
		tokenPath = ""
	}
	removeToken := func() {
		removeConnection()
		if tokenPath != "" {
			removeRemoteToken(tokenPath)
			tokenPath = ""
		}
	}
	defer removeToken()
	srv := d.srv
	url, err := srv.Start(net.JoinHostPort("127.0.0.1", strconv.Itoa(o.port)))
	if err != nil {
		errorTo(s.err, "Error: "+err.Error())
		return 1
	}
	reusable := false
	if lock != nil && tokenPath != "" {
		if cleanup, err := publishDashboardConnection(url, tokenPath, false); err != nil {
			fmt.Fprintln(s.err, "dashboard connection: "+err.Error())
		} else {
			removeConnection = cleanup
			reusable = true
		}
	}
	line := "Dashboard: " + url
	if f, ok := s.err.(*os.File); reusable && !(ok && isTTY(f)) {
		base, _, _ := strings.Cut(url, "?")
		line = "Dashboard: " + base + " (open it with " + brandName() + " web --reuse)"
	}
	fmt.Fprintln(s.err, line)

	if t == nil {
		if o.headless {
			fmt.Fprintln(s.err, "Running without a tray (--headless). Press Ctrl-C to stop.")
		} else {
			fmt.Fprintln(s.err, "No system tray is available here; running the dashboard server only. Press Ctrl-C to stop.")
		}
		if tokenPath != "" {
			fmt.Fprintf(s.err, "Remote token: %s (for %s app --remote)\n", tokenPath, brandName())
		}
		if o.open {
			_ = openBrowser(url)
		}
		resumeAutoSwitch(d, s)
		serveErr := srv.Serve(ctx)
		d.auto.stopKeepingChoice()
		if serveErr != nil && !errors.Is(serveErr, context.Canceled) {
			errorTo(s.err, "Error: "+serveErr.Error())
			return 1
		}
		return 0
	}

	openDashboard := func(show string) error { return openTrayDashboard(srv.LaunchURL, s.err, show) }
	var quitOnce sync.Once
	quit := func() { quitOnce.Do(func() { cancel(); t.Quit() }) }
	var restart atomic.Bool
	var restartTag atomic.Pointer[string]
	ccEnv := ccversion.DefaultEnv()
	checkClaudeCode := func() {
		if sh != nil {
			sh.checkClaudeCode(true)
		}
	}
	update.RemoveStaleBinary(exePath())
	buildHint := appUpgradeHint()
	readAutostart, writeAutostart := trayAutostart(autostart.Config{})
	sh = newAppShell(t, shellActions{
		localShellActions: localShellActions{
			AddCurrent:    func() (web.AddLoginResult, error) { return srv.AddCurrentLogin() },
			ApproveAPIKey: d.sw.ApproveAPIKeySwitch,
			RestartNotice: restartNotice,
			EndpointSessionNotice: func() string {
				return switching.EndpointSessionNotice(runningSessions())
			},
			RunClaudeCode: func(c ccversion.Command, in *ccversion.Installed) (string, error) {
				rctx, rcancel := context.WithTimeout(ctx, updateApplyTimeout)
				defer rcancel()
				return ccversion.Run(rctx, ccEnv, c, in)
			},
			CheckClaudeCode: func() ccversion.Status {
				cctx, ccancel := context.WithTimeout(ctx, updateCheckTimeout)
				defer ccancel()
				return ccversion.Check(cctx, ccEnv)
			},
		},
		OpenDashboard: openDashboard,
		CheckUpdates:  updates.Check,
		AccountSetup:  openAccountSetup,
		SwitchTo: func(key string) ([]int, error) {
			return d.switchTo(key)
		},
		AutoRunning: func() bool { return d.auto.View().Running },
		AutoStart: func() error {
			if err := d.auto.Start(); err != nil {
				return err
			}
			d.sw.Log.Action("Set autoswitch.enabled=true", "tray")
			return nil
		},
		AutoStop: func() error {
			if err := d.auto.Stop(); err != nil {
				return err
			}
			d.sw.Log.Action("Set autoswitch.enabled=false", "tray")
			return nil
		},
		Upgrade:        func(tag string) (string, error) { return upgradeForShell(tag) },
		UpgradeHint:    func() string { return buildHint },
		Autostart:      readAutostart,
		SetAutostart:   writeAutostart,
		UpdatesChanged: srv.Refresh,
		Quit:           quit,
		Current:        version.Version,
		LatestVersion:  latestReleaseTag(d.sw.BackupDir()),
		Ask:            askVia(t),
		Restart:        func(tag string) { restartTag.Store(&tag); restart.Store(true); quit() },
		SkipTag:        os.Getenv(justInstalledEnv()),
	})
	updates.sh.Store(sh)
	srv.OnState(sh.update)
	srv.OnAuto(sh.autoEvent)
	resumeAutoSwitch(d, s)
	sh.update(srv.Snapshot())

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ctx) }()
	go func() {
		<-ctx.Done()
		t.Quit()
	}()
	if o.open {
		_ = openDashboard("")
	}
	go func() {
		fctx, fcancel := context.WithTimeout(ctx, 30*time.Second)
		defer fcancel()
		in, _ := ccversion.Find(fctx, ccEnv)
		sh.setClaudeCodeInstalled(in)
	}()
	if !o.noUpdates {
		applyTestHooks(sh)
		go updateCheckLoop(ctx, sh.offerUpdate)
		go checkLoop(ctx, claudeCodeCheckFirst, updateCheckEvery, checkClaudeCode)
	}
	fmt.Fprintln(s.err, "Running in the tray. Quit from its menu or press Ctrl-C.")
	runErr := t.Run()
	cancel()
	if err := <-serveErr; err != nil && !errors.Is(err, context.Canceled) {
		errorTo(s.err, "Error: "+err.Error())
		return 1
	}
	d.auto.stopKeepingChoice()
	if runErr != nil {
		errorTo(s.err, "Error: "+runErr.Error())
		return 1
	}
	if restart.Load() {
		if lock != nil {
			_ = lock.Release()
			lock = nil
		}
		removeToken()
		tag := ""
		if p := restartTag.Load(); p != nil {
			tag = *p
		}
		if err := restartSelf(tag); err != nil {
			errorTo(s.err, "Could not restart automatically ("+err.Error()+"); start "+brandName()+" app again.")
			return 1
		}
		return 0
	}
	return 0
}

func resumeAutoSwitch(d *dashboard, s ioStreams) {
	started, err := d.auto.resume()
	switch {
	case err != nil:
		fmt.Fprintln(s.err, "auto-switch engine could not start: "+err.Error())
	case started && autoSwitchOn(d.sw.BackupDir()):
		fmt.Fprintln(s.err, "Auto-switch resumed: it is on (tycswap auto off turns it off).")
	}
}

func renderAppHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, `usage: %[1]s app [--open] [--headless] [--port N] [--interval SECONDS] [--no-update-check] [--debug]
       %[1]s app --remote URL [--token-file PATH] [--open] [--no-update-check] [--debug]
       %[1]s app [--remote URL --token-file PATH] --autostart on|off|status

Run the dashboard as a tray application. It starts minimized: the
icon shows the active account and its fullest usage window, the menu switches
accounts, toggles auto-switch and checks for updates, and notifications tell
you about switches, quarantines and an account nearing its limit. A badge on the icon means an
update of %[1]s or Claude Code waits; the menu's Updates section installs it.

This command runs in the foreground. In an interactive terminal, plain
"%[1]s" opens the menu. The tray can stay open while you use it.

With --remote the tray drives a dashboard that runs in another process — the
app inside a WSL distro, which has no tray of its own — over its HTTP API.
Nothing is stored or switched on this side; the token comes from the
remote.token the app in the distro writes next to its data.

options:
  --open              also open the dashboard window at start
  --headless          no tray; serve the dashboard only (like "web --no-open")
  --no-update-check   do not look for new releases of %[1]s or Claude Code (default:
                      90 s / 30 s after start, then every 6 h; asks before installing either)
  --port N            fixed dashboard port (default 0 = ephemeral)
  --interval S        live-state poll interval in seconds (1-3600, default 5)
  --debug             log requests and errors to stderr (with --remote: every call's status and
                      every end of the event stream)
  --remote URL        be the tray for the dashboard at URL (http://127.0.0.1:<port> or
                      http://localhost:<port> only); not with --headless, --port, --interval
  --token-file PATH   the remote.token of that dashboard (default $%[2]s)
  --autostart MODE    register (on) / remove (off) / show (status) start at login, then exit;
                      with --remote the entry carries the remote arguments
`, prog, remoteTokenFileEnv())
	return 0
}
