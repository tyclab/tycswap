//go:build linux

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	agyapi "github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/codex/api"
	"github.com/tyclab/tycswap/internal/codex/procdetect"
	"github.com/tyclab/tycswap/internal/codex/registryimport"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/testutil"
)

func init() {
	initExtraTestMain = initLinuxTestMain
	runExtraTestChild = runLinuxTestChild
}

func initLinuxTestMain() {
	menuFableRows = func(ioStreams) ([]fableRow, error) {
		return nil, errors.New("menuFableRows is stubbed in tests")
	}
	menuProviders = func() menuPresence { return menuPresence{claude: true, codex: true, agy: true} }
	cvpSideRound = func(context.Context, *core.Switcher) {}
	cvpAfterAdd = func(*core.Switcher, string, io.Writer) {}
	for _, key := range []string{startHoldEnv, startFamilyEnv, startReturnEnv, "ANTHROPIC_MODEL", "TYCSWAP_PLACEMENT_BROKER"} {
		_ = os.Unsetenv(key)
	}
	testutil.ResetWithHome(resetRunState)
}

func resetRunState() {
	agyapi.ReopenStages()
	fableSessionProcess, mythosSessionDir = false, ""
	sessionLinkPath, sessionLinkErr = "", nil
	setSigintJSON(false)
	setSigintNote("")
	promptPending = ""
	started.Store(&startTrace{})
	api.Log, procdetect.Log, registryimport.Log = nil, nil, nil
}

func runLinuxTestChild(role string) int {
	switch role {
	case "session-placement-cli":
		code := Main()
		if len(os.Args) > 1 && os.Args[1] == "_placement-ask" {
			_ = os.WriteFile(filepath.Join(os.Getenv("ASK_DIR"), "finished"), nil, 0o600)
		}
		return code
	case "placement-broker":
		if len(os.Args) != 2 || os.Args[1] != "--ask" {
			return 1
		}
		return fakePlacementBroker(os.Stdin, os.Stdout, func(string) string { return os.Getenv("TEST_PLACEMENT_REPLY") })
	case "detached":
		n, err := os.Stdin.Read(make([]byte, 1))
		fmt.Fprintln(os.Stdout, "stdout ok")
		fmt.Fprintln(os.Stderr, "stderr ok")
		fmt.Fprintf(os.Stdout, "stdin: n=%d err=%v\n", n, err)
		fmt.Fprintf(os.Stdout, "console: %v\n", hasConsole())
		fmt.Fprintf(os.Stdout, "args: %s\n", strings.Join(os.Args[1:], " "))
		return 0
	case "claude-login":
		return fakeClaudeLogin(os.Args[1:])
	case "claude-update":
		return fakeClaudeUpdater(os.Args[1:])
	case "refresh-signal":
		return refreshUntilSignalled()
	case "signal-ignored":
		return waitForSignalWithHandlers()
	case "start-asking":
		return startAskingUntilSignalled()
	case "hook-holding":
		return hookHoldingUntilSignalled()
	case "agy-read-at-exit":
		return agyReadAtExit()
	}
	return 2
}

func installFakeClaude(t *testing.T, dir, role string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(dir, "claude")
	if runtime.GOOS == "windows" {
		claude += ".exe"
		var raw []byte
		if raw, err = os.ReadFile(exe); err == nil {
			err = os.WriteFile(claude, raw, 0o755)
		}
	} else {
		err = os.Symlink(exe, claude)
	}
	if err != nil {
		t.Fatal(err)
	}
	testutil.Setenv(t, childRoleEnv, role)
	return claude
}

func waitExited(t *testing.T, c backgroundApp) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if done, err := c.Exited(); done {
			if err != nil {
				t.Fatalf("child failed: %v", err)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("child did not exit")
}

func TestSpawnDetachedAppRealChild(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(childRoleEnv, "detached")
	logPath := filepath.Join(t.TempDir(), "logs", "app.log")
	child, err := spawnDetachedApp(exe, logPath)
	if err != nil {
		t.Fatal(err)
	}
	waitExited(t, child)
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)
	for _, want := range []string{"stdout ok", "stderr ok", "stdin: n=0 err=EOF", "console: false", "args: app"} {
		if !strings.Contains(log, want) {
			t.Errorf("child log lacks %q:\n%s", want, log)
		}
	}
}
