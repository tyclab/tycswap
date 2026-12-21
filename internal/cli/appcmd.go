// appcmd.go — `tycswap app`: shared tray options, autostart, update loop and
// upgrade wiring used by both Linux and the Windows remote tray.
package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/appicon"
	"github.com/tyclab/tycswap/internal/autostart"
	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/update"
	"github.com/tyclab/tycswap/internal/version"
)

var newTray = tray.New

var releaseAppConsole = releaseOwnConsole

var (
	upgradeForShell = runUpgradeForShell
	appUpgradeHint  = sync.OnceValue(func() string { return upgradeHint(exePath(), platform.Detect()) })
	autostartStatus = autostart.Status
)

type appOptions struct {
	port      int
	interval  float64
	debug     bool
	open      bool
	headless  bool
	autostart string
	noUpdates bool
	remote    string
	tokenFile string
}

func remoteTokenFileEnv() string { return brand.Sanitized().EnvPrefix + "_REMOTE_TOKEN_FILE" }

var appValueFlags = []string{"--port", "--interval", "--autostart", "--remote", "--token-file"}

func matchAppValueFlag(tok string) (name, value string, inline, ok bool) {
	for _, flag := range appValueFlags {
		if tok == flag {
			return flag, "", false, true
		}
		if strings.HasPrefix(tok, flag+"=") {
			return flag, tok[len(flag)+1:], true, true
		}
	}
	return "", "", false, false
}

func parseAppArgs(argv []string) (appOptions, error) {
	o := appOptions{interval: 5}
	var portSet, intervalSet bool
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		if name, inlineVal, hasInline, isVal := matchAppValueFlag(tok); isVal {
			v, ok := inlineVal, hasInline
			if !ok && i+1 < len(argv) {
				i++
				v, ok = argv[i], true
			}
			switch name {
			case "--port":
				if !ok {
					return o, errors.New("argument --port: expected one argument")
				}
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 65535 {
					return o, errors.New("argument --port: invalid int value: '" + v + "' (0-65535)")
				}
				o.port, portSet = n, true
			case "--interval":
				if !ok {
					return o, errors.New("argument --interval: expected one argument")
				}
				f, err := strconv.ParseFloat(v, 64)
				if err != nil || f < 1 || f > 3600 {
					return o, errors.New("argument --interval: invalid number of seconds: '" + v + "' (1-3600)")
				}
				o.interval, intervalSet = f, true
			case "--autostart":
				if !ok || (v != "on" && v != "off" && v != "status") {
					return o, errors.New("argument --autostart: expected on, off or status")
				}
				o.autostart = v
			case "--remote":
				if !ok {
					return o, errors.New("argument --remote: expected one argument")
				}
				o.remote = v
			case "--token-file":
				if !ok {
					return o, errors.New("argument --token-file: expected one argument")
				}
				o.tokenFile = v
			}
			continue
		}
		switch tok {
		case "--open":
			o.open = true
		case "--headless":
			o.headless = true
		case "--no-update-check":
			o.noUpdates = true
		case "--debug":
			o.debug = true
		case "-h", "--help":
			return o, errHelp
		default:
			return o, errors.New("unrecognized arguments: " + tok)
		}
	}
	if o.remote == "" {
		if o.tokenFile != "" {
			return o, errors.New("argument --token-file: only meaningful with --remote")
		}
		return o, nil
	}
	for _, c := range []struct {
		set  bool
		name string
	}{{o.headless, "--headless"}, {portSet, "--port"}, {intervalSet, "--interval"}} {
		if c.set {
			return o, errors.New("argument --remote: not allowed with " + c.name + " (the dashboard runs in the distro, not here)")
		}
	}
	base, err := remoteBaseURL(o.remote)
	if err != nil {
		return o, errors.New("argument --remote: " + err.Error())
	}
	o.remote = base
	if o.tokenFile == "" {
		o.tokenFile = os.Getenv(remoteTokenFileEnv())
	}
	if o.tokenFile == "" {
		return o, errors.New("argument --remote: needs --token-file PATH or " + remoteTokenFileEnv() + " in the environment (the remote.token the app in the distro writes)")
	}
	return o, nil
}

var errHelp = errors.New("help")

func justInstalledEnv() string { return brand.Sanitized().EnvPrefix + "_JUST_INSTALLED" }

func applyTestHooks(sh *appShell) {
	p := brand.Sanitized().EnvPrefix
	if v := os.Getenv(p + "_TEST_UPDATE_FIRST"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			updateCheckFirst = d
		}
	}
	if os.Getenv(p+"_TEST_AUTO_APPROVE") == "1" {
		sh.act.Ask = func(string, string, string, string) (bool, error) { return true, nil }
	}
}

var (
	updateCheckFirst = 90 * time.Second
	updateCheckEvery = 6 * time.Hour
)

func updateCheckLoop(ctx context.Context, check func()) {
	checkLoop(ctx, updateCheckFirst, updateCheckEvery, check)
}

func checkLoop(ctx context.Context, first, every time.Duration, check func()) {
	timer := time.NewTimer(first)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			check()
			timer.Reset(every)
		}
	}
}

func latestReleaseTag(backupDir string) func() (string, error) {
	checker := update.Checker{CacheDir: filepath.Join(backupDir, "cache")}
	return func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return checker.Latest(ctx)
	}
}

func askVia(t tray.Tray) func(title, body, ok, cancel string) (bool, error) {
	asker, has := t.(tray.Asker)
	if !has {
		return nil
	}
	return asker.Ask
}

func appIcon() tray.Icon {
	return tray.Icon{
		PNG:    appicon.PNG(32),
		ARGB32: appicon.ARGB32(22),
		Size:   22,
	}
}

func appIconBadge() tray.Icon {
	return tray.Icon{
		PNG:    appicon.PNGBadge(32),
		ARGB32: appicon.ARGB32Badge(22),
		Size:   22,
	}
}

func runUpgradeForShell(tag string) (string, error) {
	exe := exePath()
	before := modTime(exe)
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), updateApplyTimeout)
	defer cancel()
	run := func(_ context.Context, name string, args []string, o, e io.Writer) (int, error) {
		return update.RunCommand(ctx, name, args, o, e)
	}
	up := update.Upgrader{Stdout: &out, Stderr: &out, Run: run, Version: version.Version, TargetTag: tag}
	code := up.SelfUpgrade(exe, platform.Detect())
	text := strings.TrimSpace(out.String())
	first := strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	if code != 0 {
		if upgradePlan(exe).Method == update.MethodDownload && first != "" {
			return "", errors.New(first)
		}
		return "", errors.New(lastOutputLine(text, "the upgrade did not complete"))
	}
	if after := modTime(exe); !after.IsZero() && !after.Equal(before) {
		if strings.HasPrefix(first, "Updated") {
			return first, nil
		}
		return "Updated " + brandName() + ".", nil
	}
	if strings.Contains(first, "is the latest version") {
		return first, nil
	}
	return "Installed the new " + brandName() + ", but not over " + exe + ". " + restartByHand(), nil
}

func modTime(path string) time.Time {
	if path == "" {
		return time.Time{}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

func autostartConfig(o appOptions) autostart.Config {
	if o.remote == "" {
		return autostart.Config{}
	}
	return autostart.Config{Label: remoteAutostartLabel(), Args: remoteAutostartArgs(o.remote, o.tokenFile, o.noUpdates)}
}

func setAutostart(cfg autostart.Config, on bool) error {
	if on {
		return autostart.Enable(cfg)
	}
	return autostart.Disable(cfg)
}

func trayAutostart(cfg autostart.Config) (func() (bool, error), func(bool) error) {
	return cachedAutostart(
		func() (bool, error) { return autostart.Enabled(cfg) },
		func(on bool) error { return setAutostart(cfg, on) },
		time.Now)
}

func cachedAutostart(read func() (bool, error), set func(bool) error, now func() time.Time) (func() (bool, error), func(bool) error) {
	var (
		mu     sync.Mutex
		on     bool
		err    error
		readAt time.Time
		valid  bool
	)
	get := func() (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		if !valid || now().Sub(readAt) >= 30*time.Second {
			on, err = read()
			readAt, valid = now(), true
		}
		return on, err
	}
	put := func(enable bool) error {
		serr := set(enable)
		mu.Lock()
		valid = false
		mu.Unlock()
		return serr
	}
	return get, put
}

func autostartLine(e autostart.Entry) string {
	line := "Start at login: off"
	if e.Enabled {
		line = "Start at login: on"
	}
	if e.Task != "" {
		line += " (logon task " + e.Task + ")"
	}
	return line
}

func appAutostart(mode string, cfg autostart.Config, s ioStreams) int {
	var err error
	switch mode {
	case "on":
		err = setAutostart(cfg, true)
	case "off":
		err = setAutostart(cfg, false)
	}
	if err != nil {
		errorTo(s.err, "Error: "+err.Error())
		return 1
	}
	e, err := autostartStatus(cfg)
	if err != nil {
		errorTo(s.err, "Error: "+err.Error())
		return 1
	}
	fmt.Fprintln(s.out, autostartLine(e))
	return 0
}
