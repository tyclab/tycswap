//go:build linux

package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/ccversion"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/update"
	"github.com/tyclab/tycswap/internal/version"
	"github.com/tyclab/tycswap/internal/web"
)

const updateCheckTimeout = 2 * time.Minute

type updatesHost struct {
	latest     func(ctx context.Context) (string, error)
	check      func(ctx context.Context) ccversion.Status
	upgrade    func(stdout, stderr *bytes.Buffer) int
	runClaude  func(ctx context.Context, c ccversion.Command, in *ccversion.Installed) (string, error)
	hint       func() string
	current    string
	now        func() time.Time
	onChange   func()
	mu         sync.Mutex
	checking   int
	checkedAt  time.Time
	latestTag  string
	releaseErr error
	appDone    string
	cc         ccversion.Status
	ccKnown    bool
}

var _ web.UpdatesFacade = (*updatesHost)(nil)

func newUpdatesHost(backupDir string) *updatesHost {
	checker := update.Checker{CacheDir: filepath.Join(backupDir, "cache")}
	env := ccversion.DefaultEnv()
	plat := platform.Detect()
	return &updatesHost{
		latest: checker.Latest,
		check:  func(ctx context.Context) ccversion.Status { return ccversion.Check(ctx, env) },
		upgrade: func(stdout, stderr *bytes.Buffer) int {
			ctx, cancel := context.WithTimeout(context.Background(), updateApplyTimeout)
			defer cancel()
			run := func(_ context.Context, name string, args []string, o, e io.Writer) (int, error) {
				return update.RunCommand(ctx, name, args, o, e)
			}
			return update.Upgrader{Stdout: stdout, Stderr: stderr, Run: run, Version: version.Version}.SelfUpgrade(exePath(), plat)
		},
		runClaude: func(ctx context.Context, c ccversion.Command, in *ccversion.Installed) (string, error) {
			return ccversion.Run(ctx, env, c, in)
		},
		hint:    func() string { return appUpgradeHint() },
		current: version.Version,
		now:     time.Now,
	}
}

func (h *updatesHost) changed() {
	if h.onChange != nil {
		h.onChange()
	}
}

func (h *updatesHost) Check() error {
	h.mu.Lock()
	h.checking++
	h.mu.Unlock()
	go h.runCheck()
	return nil
}

func (h *updatesHost) runCheck() {
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()
	var wg sync.WaitGroup
	var tag string
	var rerr error
	var st ccversion.Status
	wg.Add(2)
	go func() { defer wg.Done(); tag, rerr = h.latest(ctx) }()
	go func() { defer wg.Done(); st = h.check(ctx) }()
	wg.Wait()

	h.mu.Lock()
	reached := false
	if rerr == nil {
		h.latestTag, h.releaseErr, reached = tag, nil, true
	} else {
		h.releaseErr = rerr
	}
	if st.Latest != "" {
		reached = true
	} else if st.Err != nil && h.ccKnown && h.cc.Latest != "" && sameClaudeCode(h.cc, st) {
		st.Latest = h.cc.Latest
	}
	h.cc, h.ccKnown = st, true
	if reached {
		h.checkedAt = h.now()
	}
	h.checking--
	h.mu.Unlock()
	h.changed()
}

func sameClaudeCode(a, b ccversion.Status) bool {
	x, y := a.Installed, b.Installed
	return x != nil && y != nil && x.Version != "" && x.Path == y.Path && x.Version == y.Version && x.Method == y.Method && x.Channel == y.Channel
}

func (h *updatesHost) View() web.UpdatesView {
	h.mu.Lock()
	defer h.mu.Unlock()
	v := web.UpdatesView{Checking: h.checking > 0}
	if !h.checkedAt.IsZero() {
		t := h.checkedAt
		v.CheckedAt = &t
	}
	app := &web.AppUpdateView{Current: h.current, Latest: h.latestTag}
	if h.latestTag != "" && newerRelease(h.latestTag, h.current) {
		if h.appDone == h.latestTag {
			app.Installed = true
		} else {
			app.Available = true
			app.Hint = h.hint()
		}
	}
	if h.releaseErr != nil {
		app.Error = h.releaseErr.Error()
	}
	v.App = app
	if h.ccKnown {
		v.ClaudeCode = claudeCodeView(h.cc)
	} else {
		v.ClaudeCode = &web.ClaudeCodeUpdateView{State: "checking"}
	}
	v.Available = app.Available || v.ClaudeCode.Available
	return v
}

func newerRelease(latest, current string) bool {
	return ccversion.Newer(strings.TrimPrefix(latest, "v"), strings.TrimPrefix(current, "v"))
}

func claudeCodeView(st ccversion.Status) *web.ClaudeCodeUpdateView {
	v := &web.ClaudeCodeUpdateView{Latest: st.Latest}
	if in := st.Installed; in != nil {
		v.Installed, v.Method = in.Version, in.Method.Label()
	}
	switch st.State() {
	case ccversion.Checking:
		v.State = "checking"
	case ccversion.Missing:
		v.State, v.Command = "missing", ccversion.InstallHint(platformGOOS())
		v.Detail = "Claude Code is not installed on this machine."
	case ccversion.UpdateAvailable:
		v.State, v.Command, v.Available = "update", ccversion.UpgradeCommand(st.Installed).String(), true
		if st.Err != nil {
			v.Error = st.Err.Error()
		}
	case ccversion.UpToDate:
		v.State = "latest"
		if st.Err != nil {
			v.Error = st.Err.Error()
		}
	default:
		v.State = "unknown"
		err := st.Err
		if err == nil {
			err = errors.New("the newest version is not known")
			if st.Installed != nil && st.Installed.Version == "" {
				err = errors.New("the installed version is unknown")
			}
		}
		v.Error = err.Error()
		v.Detail = "Could not check for a newer Claude Code: " + err.Error()
	}
	return v
}

func platformGOOS() string {
	if platform.IsWindows() {
		return "windows"
	}
	return "linux"
}

func (h *updatesHost) Apply(target string) (web.UpdateResult, error) {
	switch target {
	case "app":
		return h.applyApp()
	case "claude-code":
		return h.applyClaudeCode()
	}
	return web.UpdateResult{}, cerr.Validation("unknown update target %q", target)
}

func (h *updatesHost) applyApp() (web.UpdateResult, error) {
	h.mu.Lock()
	latest, current := h.latestTag, h.current
	h.mu.Unlock()
	if latest == "" || !newerRelease(latest, current) {
		return web.UpdateResult{}, cerr.Validation("no newer %s release is known; check for updates first", brandName())
	}
	var stdout, stderr bytes.Buffer
	code := h.upgrade(&stdout, &stderr)
	out := strings.TrimSpace(strings.TrimSpace(stdout.String()) + "\n" + strings.TrimSpace(stderr.String()))
	if code != 0 {
		return web.UpdateResult{Output: out}, cerr.Validation("%s", lastOutputLine(out, "the upgrade did not complete"))
	}
	h.mu.Lock()
	h.appDone = latest
	h.mu.Unlock()
	h.changed()
	return web.UpdateResult{
		Message: brandName() + " " + strings.TrimPrefix(latest, "v") + " is installed. This server still runs " + strings.TrimPrefix(current, "v") + ": stop it and start " + brandName() + " web again to use the new version.",
		Output:  out,
	}, nil
}

func (h *updatesHost) applyClaudeCode() (web.UpdateResult, error) {
	h.mu.Lock()
	st, known := h.cc, h.ccKnown
	h.mu.Unlock()
	if !known || st.State() == ccversion.Checking {
		return web.UpdateResult{}, cerr.Validation("Claude Code has not been checked yet; try again in a moment")
	}
	if st.State() != ccversion.UpdateAvailable {
		return web.UpdateResult{}, cerr.Validation("Claude Code has no update to install")
	}
	ctx, cancel := context.WithTimeout(context.Background(), updateApplyTimeout)
	defer cancel()
	out, err := h.runClaude(ctx, ccversion.UpgradeCommand(st.Installed), st.Installed)
	out = strings.TrimSpace(out)
	after := h.recheckClaudeCode()
	if err != nil {
		return web.UpdateResult{Output: out}, cerr.Validation("%s", lastOutputLine(out, err.Error()))
	}
	if after.Installed == nil || after.Installed.Version == "" {
		return web.UpdateResult{Output: out}, cerr.Validation("the installer finished, but the installed Claude Code version could not be verified")
	}
	if after.Installed.Version != st.Latest && !ccversion.Newer(after.Installed.Version, st.Latest) {
		return web.UpdateResult{Output: out}, cerr.Validation("the installer finished, but Claude Code is still at %s (expected %s or newer)", after.Installed.Version, st.Latest)
	}
	return web.UpdateResult{Message: "Claude Code is updated to " + after.Installed.Version + ". Restart running Claude Code sessions to use the new version.", Output: out}, nil
}

func (h *updatesHost) recheckClaudeCode() ccversion.Status {
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()
	st := h.check(ctx)
	h.mu.Lock()
	if st.Latest == "" && st.Err != nil && h.cc.Latest != "" && sameClaudeCode(h.cc, st) {
		st.Latest = h.cc.Latest
	}
	h.cc, h.ccKnown = st, true
	if st.Latest != "" {
		h.checkedAt = h.now()
	}
	h.mu.Unlock()
	h.changed()
	return st
}
