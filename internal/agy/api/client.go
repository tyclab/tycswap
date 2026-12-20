// Package api reads Antigravity CLI quota by invoking "agy usage --json" in an isolated temp HOME.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/logging"
)

const (
	defaultFetchTimeout = 30 * time.Second
	maxOutputBytes      = 1 << 20
	stageDirPattern     = "tycswap-agy-*"
	staleStageAge       = 10 * time.Minute
	stageStopWait       = 2 * time.Second
	outputWaitDelay     = time.Second
)

// Client reads one login's quota. agy may refresh the staged copy; the caller
// decides whether a returned UpdatedPayload is kept.
type Client interface {
	FetchUsage(ctx context.Context, payload map[string]any) UsageFetch
}

type CLIClient struct {
	Binary   string
	LookPath func(string) (string, error)
	Timeout  time.Duration
	Now      func() time.Time
	Run      func(ctx context.Context, binary string, args, env []string) (stdout, stderr []byte, exitCode int, err error)
}

func NewCLIClient() *CLIClient {
	return &CLIClient{
		Binary:   "agy",
		LookPath: LookPath,
		Timeout:  defaultFetchTimeout,
		Now:      time.Now,
		Run:      runCLI,
	}
}

// LookPath resolves agy on PATH first, then under ~/.local/bin so services
// started outside a login shell still find the official install.
func LookPath(file string) (string, error) {
	home, _ := os.UserHomeDir()
	return lookPath(file, runtime.GOOS, home, exec.LookPath)
}

func lookPath(file, goos, home string, pathLookup func(string) (string, error)) (string, error) {
	p, err := pathLookup(file)
	if err == nil && p != "" {
		return p, nil
	}
	if err == nil {
		err = exec.ErrNotFound
	}
	if file == "" || home == "" || strings.ContainsAny(file, `/\`) {
		return "", err
	}
	for _, name := range fallbackNames(file, goos) {
		candidate := filepath.Join(home, ".local", "bin", name)
		if isExecutableFile(candidate, goos) {
			return candidate, nil
		}
	}
	return "", err
}

func fallbackNames(file, goos string) []string {
	if goos == "windows" && filepath.Ext(file) == "" {
		return []string{file + ".exe", file + ".cmd"}
	}
	return []string{file}
}

func isExecutableFile(path, goos string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return goos == "windows" || info.Mode().Perm()&0o111 != 0
}

func (c *CLIClient) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *CLIClient) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return defaultFetchTimeout
}

func (c *CLIClient) lookPath(file string) (string, error) {
	if c.LookPath != nil {
		return c.LookPath(file)
	}
	return LookPath(file)
}

func (c *CLIClient) run(ctx context.Context, binary string, args, env []string) ([]byte, []byte, int, error) {
	if c.Run != nil {
		return c.Run(ctx, binary, args, env)
	}
	return runCLI(ctx, binary, args, env)
}

func (c *CLIClient) FetchUsage(ctx context.Context, payload map[string]any) UsageFetch {
	if payload == nil || (authfile.AccessToken(payload) == "" && authfile.RefreshToken(payload) == "") {
		return UsageFetch{Sentinel: SentinelMissingAuth}
	}
	if ctx.Err() != nil {
		return UsageFetch{Sentinel: SentinelCanceled}
	}

	staged, err := clonePayload(payload)
	if err != nil {
		return UsageFetch{Sentinel: SentinelBadResponse}
	}
	before, err := marshalCompact(staged)
	if err != nil {
		return UsageFetch{Sentinel: SentinelBadResponse}
	}

	bin := c.Binary
	if bin == "" {
		bin = "agy"
	}
	resolved, err := c.lookPath(bin)
	if err != nil || resolved == "" {
		debugf("Agy usage fetch failed: agy not found")
		return UsageFetch{Sentinel: SentinelCLINotFound}
	}

	sweepStaleStages(c.now())
	runCtx, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()
	tmp, release, err := openStage(cancel)
	if errors.Is(err, errStagesClosed) {
		return UsageFetch{Sentinel: SentinelCanceled}
	}
	if err != nil {
		debugf("Agy usage fetch failed: temp dir error")
		return UsageFetch{Sentinel: SentinelCLIError}
	}
	defer release()
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmp, 0o700); err != nil {
			debugf("Agy usage fetch failed: temp dir chmod error")
			return UsageFetch{Sentinel: SentinelCLIError}
		}
	}
	agyDir := filepath.Join(tmp, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(agyDir, 0o700); err != nil {
		debugf("Agy usage fetch failed: create staged agy dir error")
		return UsageFetch{Sentinel: SentinelCLIError}
	}
	tokenPath := filepath.Join(agyDir, "antigravity-oauth-token")
	if err := os.WriteFile(tokenPath, before, 0o600); err != nil {
		debugf("Agy usage fetch failed: write staged token error")
		return UsageFetch{Sentinel: SentinelCLIError}
	}

	env := isolatedEnv(tmp, os.Environ())
	stdout, stderr, exitCode, runErr := c.run(runCtx, resolved, []string{"usage", "--json"}, env)

	updated := readRefreshedPayload(tokenPath, before, payload)

	if errors.Is(runErr, context.DeadlineExceeded) || errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		debugf("Agy usage fetch failed: timeout")
		return UsageFetch{UpdatedPayload: updated, Sentinel: SentinelTimeout}
	}
	if errors.Is(runErr, context.Canceled) || errors.Is(runCtx.Err(), context.Canceled) {
		debugf("Agy usage fetch failed: canceled")
		return UsageFetch{UpdatedPayload: updated, Sentinel: SentinelCanceled}
	}
	if runErr != nil || exitCode != 0 {
		if strings.Contains(strings.ToLower(string(stderr)), "please sign in") {
			debugf("Agy usage fetch failed: relogin required")
			return UsageFetch{UpdatedPayload: updated, Sentinel: SentinelReloginRequired}
		}
		debugf("Agy usage fetch failed: exit %d", exitCode)
		return UsageFetch{UpdatedPayload: updated, Sentinel: SentinelCLIError}
	}

	data, err := decodeJSON(bytes.NewReader(stdout))
	if err != nil {
		debugf("Agy usage fetch failed: bad-response (invalid json)")
		return UsageFetch{UpdatedPayload: updated, Sentinel: SentinelBadResponse}
	}
	usage := buildUsageResult(data, c.now().UTC())
	if usage == nil {
		debugf("Agy usage fetch failed: bad-response (unusable quota payload)")
		return UsageFetch{UpdatedPayload: updated, Sentinel: SentinelBadResponse}
	}
	return UsageFetch{Usage: usage, Meters: Meters(data), UpdatedPayload: updated}
}

var errStagesClosed = errors.New("the process is ending")

// stages are the staged HOMEs of the reads in flight; closed is set once the
// process ends, after which no read stages a login.
var stages = struct {
	sync.Mutex
	open   map[string]*stage
	closed bool
}{open: map[string]*stage{}}

type stage struct {
	stop     context.CancelFunc
	returned chan struct{}
}

// closeStages is registered before any read can stage, so the cleanups a
// signal or an exit runs always end staging.
func init() { lifecycle.RegisterCleanup(closeStages) }

// ReopenStages is for a test that ran the registered cleanups in-process:
// reads stage again and closeStages is registered again.
func ReopenStages() {
	stages.Lock()
	defer stages.Unlock()
	if stages.closed {
		stages.closed = false
		lifecycle.RegisterCleanup(closeStages)
	}
}

// openStage creates a staged HOME that release, deferred by the read,
// removes; closeStages removes it if the process ends first.
func openStage(stop context.CancelFunc) (dir string, release func(), err error) {
	stages.Lock()
	defer stages.Unlock()
	if stages.closed {
		return "", nil, errStagesClosed
	}
	if dir, err = os.MkdirTemp("", stageDirPattern); err != nil {
		return "", nil, err
	}
	st := &stage{stop: stop, returned: make(chan struct{})}
	stages.open[dir] = st
	return dir, func() {
		_ = os.RemoveAll(dir)
		stages.Lock()
		delete(stages.open, dir)
		stages.Unlock()
		close(st.returned)
	}, nil
}

// closeStages stops each read's agy and waits a bounded time for the read to
// return, so agy writes nothing back after its staged HOME is removed.
func closeStages() {
	stages.Lock()
	stages.closed = true
	open := stages.open
	stages.open = map[string]*stage{}
	stages.Unlock()
	for _, st := range open {
		st.stop()
	}
	wait, cancel := context.WithTimeout(context.Background(), stageStopWait)
	defer cancel()
	for dir, st := range open {
		select {
		case <-st.returned:
		case <-wait.Done():
		}
		_ = os.RemoveAll(dir)
	}
}

// sweepStaleStages removes staged HOMEs, each holding a copy of a login, that a
// tycswap killed mid-read left behind; no read outlives its timeout.
func sweepStaleStages(now time.Time) {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), stageDirPattern))
	for _, dir := range dirs {
		if fi, err := os.Lstat(dir); err == nil && fi.IsDir() && now.Sub(fi.ModTime()) > staleStageAge {
			_ = os.RemoveAll(dir)
		}
	}
}

func usageCommand(ctx context.Context, binary string, args, env []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = env
	// The wait for a process agy left holding its output is bounded, so a stopped read returns within closeStages' wait.
	cmd.WaitDelay = outputWaitDelay
	hideWindow(cmd)
	return cmd
}

func runCLI(ctx context.Context, binary string, args, env []string) ([]byte, []byte, int, error) {
	cmd := usageCommand(ctx, binary, args, env)
	var stdout, stderr limitedBuffer
	stdout.limit = maxOutputBytes
	stderr.limit = maxOutputBytes
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // agy succeeded; what still held its output is not its result
	}
	exitCode := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
		} else {
			exitCode = -1
		}
	}
	return stdout.buf.Bytes(), stderr.buf.Bytes(), exitCode, err
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	rem := b.limit - b.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			b.buf.Write(p[:rem])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

var allowedEnvKeys = map[string]bool{
	"PATH":          true,
	"USER":          true,
	"LOGNAME":       true,
	"LANG":          true,
	"TERM":          true,
	"TMPDIR":        true,
	"TEMP":          true,
	"TMP":           true,
	"HTTP_PROXY":    true,
	"HTTPS_PROXY":   true,
	"NO_PROXY":      true,
	"ALL_PROXY":     true,
	"SSL_CERT_FILE": true,
	"SSL_CERT_DIR":  true,
	"AGY_CA_CERT":   true,
	"SYSTEMROOT":    true,
	"COMSPEC":       true,
	"PATHEXT":       true,
	"WINDIR":        true,
}

func isolatedEnv(tmpHome string, base []string) []string {
	out := make([]string, 0, len(base)+8)
	for _, entry := range base {
		k, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		upper := strings.ToUpper(k)
		if allowedEnvKeys[upper] || strings.HasPrefix(upper, "LC_") {
			out = append(out, entry)
		}
	}
	// The staged file, not the OS keyring, holds the login; no background updater outlives the call and rewrites the deleted HOME.
	out = append(out,
		"HOME="+tmpHome,
		"USERPROFILE="+tmpHome,
		"XDG_CONFIG_HOME="+filepath.Join(tmpHome, ".config"),
		"XDG_DATA_HOME="+filepath.Join(tmpHome, ".local", "share"),
		"XDG_CACHE_HOME="+filepath.Join(tmpHome, ".cache"),
		"APPDATA="+filepath.Join(tmpHome, "AppData", "Roaming"),
		"LOCALAPPDATA="+filepath.Join(tmpHome, "AppData", "Local"),
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true",
		"AGY_CLI_DISABLE_AUTO_UPDATE=true",
	)
	return out
}

func clonePayload(payload map[string]any) (map[string]any, error) {
	raw, err := marshalCompact(payload)
	if err != nil {
		return nil, err
	}
	v, err := decodeJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	copied, ok := v.(map[string]any)
	if !ok || copied == nil {
		return nil, errors.New("payload is not an object")
	}
	return copied, nil
}

func readRefreshedPayload(tokenPath string, before []byte, original map[string]any) map[string]any {
	after, err := os.ReadFile(tokenPath)
	if err != nil || len(after) == 0 || bytes.Equal(after, before) {
		return nil
	}
	v, err := decodeJSON(bytes.NewReader(after))
	if err != nil {
		return nil
	}
	updated, ok := v.(map[string]any)
	if !ok || updated == nil || authfile.AccessToken(updated) == "" {
		return nil
	}
	// A copy that lost the refresh token would cost the account its login once stored.
	if authfile.RefreshToken(original) != "" && authfile.RefreshToken(updated) == "" {
		return nil
	}
	if origID := authfile.ParseIdentity(original); origID != nil && origID.Identifiable() {
		newID := authfile.ParseIdentity(updated)
		if newID == nil || !newID.Identifiable() || newID.AccountKey() != origID.AccountKey() {
			return nil
		}
	}
	return updated
}

func marshalCompact(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func decodeJSON(r io.Reader) (any, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data after JSON value")
	}
	return v, nil
}

var Log *logging.Logger

func debugf(format string, a ...any) {
	if Log != nil {
		Log.Debugf(format, a...)
	}
}

type FakeClient struct {
	UsageFn func(ctx context.Context, payload map[string]any) UsageFetch
}

func (f *FakeClient) FetchUsage(ctx context.Context, payload map[string]any) UsageFetch {
	if f.UsageFn != nil {
		return f.UsageFn(ctx, payload)
	}
	return UsageFetch{Sentinel: SentinelCLIError}
}

var (
	_ Client = (*CLIClient)(nil)
	_ Client = (*FakeClient)(nil)
)

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		if err != nil {
			return 0, false
		}
		return f, true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	}
	return 0, false
}
