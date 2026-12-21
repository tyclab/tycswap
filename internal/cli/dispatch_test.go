//go:build linux

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

// cleanHome isolates the home (testutil.IsolateHome) with a fixed non-root
// uid and colors disabled, so switcher construction is deterministic and offline.
func cleanHome(t *testing.T) {
	t.Helper()
	testutil.IsolateHome(t)
	testutil.Setenv(t, "NO_COLOR", "1")
	prev, prevProviders := geteuid, menuProviders
	geteuid = func() int { return 1000 }
	// TestMain's menuProviders offers all three; a test that changes it gets it back.
	t.Cleanup(func() { geteuid, menuProviders = prev, prevProviders })
}

// TestUpgradeDoesNotConstructSwitcher: --upgrade runs self-upgrade before the
// switcher is built (test_upgrade_dispatches_without_constructing).
func TestUpgradeDoesNotConstructSwitcher(t *testing.T) {
	cleanHome(t)
	testutil.Setenv(t, "NO_COLOR", "1")
	constructed := false
	prevNew := newSwitcher
	newSwitcher = func(store.Options) (*core.Switcher, error) {
		constructed = true
		return nil, nil
	}
	t.Cleanup(func() { newSwitcher = prevNew })
	prevExe := exePath
	exePath = func() string { return "" } // force "unknown" install shape (no go install)
	t.Cleanup(func() { exePath = prevExe })

	for _, argv := range [][]string{{"upgrade"}, {"--upgrade"}} {
		constructed = false
		var out, errb bytes.Buffer
		run("tycswap", argv, ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
		if constructed {
			t.Errorf("%v constructed the switcher; --upgrade must not", argv)
		}
	}
}

// TestListJSONEndToEnd: `list --json` over a fresh home returns exactly one JSON
// document (empty account set) on stdout, nothing on stderr.
func TestListJSONEndToEnd(t *testing.T) {
	cleanHome(t)
	var out, errb bytes.Buffer
	code := run("tycswap", []string{"list", "--json"}, ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr=%q)", code, errb.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("stdout is not a single JSON document: %q (err=%v)", out.String(), err)
	}
	if _, ok := payload["schemaVersion"]; !ok {
		t.Errorf("payload missing schemaVersion: %v", payload)
	}
	if _, ok := payload["accounts"]; !ok {
		t.Errorf("payload missing accounts: %v", payload)
	}
	if errb.Len() != 0 {
		t.Errorf("stderr must be empty in JSON mode, got %q", errb.String())
	}
}

// TestStatusJSONEndToEnd: `status --json` with no active account yields
// {"schemaVersion":2,"active":null}.
func TestStatusJSONEndToEnd(t *testing.T) {
	cleanHome(t)
	var out, errb bytes.Buffer
	code := run("tycswap", []string{"status", "--json"}, ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr=%q)", code, errb.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("stdout not JSON: %q", out.String())
	}
	if v, ok := payload["active"]; !ok || v != nil {
		t.Errorf("status payload active = %v (ok=%v), want nil", v, ok)
	}
}

// TestTUIVerbWiredTUI: with RunTUI wired, `tui` hands it the switcher and the
// dashboard start ("").
func TestTUIVerbWiredTUI(t *testing.T) {
	cleanHome(t)
	var gotStart string
	var gotFacade any
	prev := RunTUI
	RunTUI = func(f any, start string) int {
		gotFacade = f
		gotStart = start
		return 7
	}
	t.Cleanup(func() { RunTUI = prev })
	var out, errb bytes.Buffer
	code := run("tycswap", []string{"tui"}, ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, true, true)
	if code != 7 {
		t.Fatalf("exit = %d, want 7 (RunTUI return, stderr=%q)", code, errb.String())
	}
	if gotStart != "" {
		t.Errorf("start = %q, want \"\" (dashboard)", gotStart)
	}
	if _, ok := gotFacade.(*core.Switcher); !ok {
		t.Errorf("RunTUI facade = %T, want *core.Switcher", gotFacade)
	}
}

// TestWatchRoutesToWatchScreen: `watch` opens the TUI on the "watch" screen.
func TestWatchRoutesToWatchScreen(t *testing.T) {
	cleanHome(t)
	var gotStart string
	prev := RunTUI
	RunTUI = func(_ any, start string) int { gotStart = start; return 0 }
	t.Cleanup(func() { RunTUI = prev })
	var out, errb bytes.Buffer
	run("tycswap", []string{"watch"}, ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
	if gotStart != "watch" {
		t.Errorf("start = %q, want \"watch\"", gotStart)
	}
}

func TestMenubarUsageErrors(t *testing.T) {
	for _, argv := range [][]string{{"menubar"}, {"--menubar"}} {
		t.Run(argv[0], func(t *testing.T) {
			cleanHome(t)
			var out, errb bytes.Buffer
			code := run("tycswap", argv, ioStreams{in: strings.NewReader(""), out: &out, err: &errb}, false, false)
			if code != 2 {
				t.Fatalf("argv %v: exit = %d, want 2 (stderr: %q)", argv, code, errb.String())
			}
			if out.Len() != 0 {
				t.Errorf("argv %v: stdout = %q, want empty", argv, out.String())
			}
			if !strings.Contains(errb.String(), "usage:") || !strings.Contains(errb.String(), "error:") {
				t.Errorf("argv %v: stderr = %q, want a usage error", argv, errb.String())
			}
		})
	}
}
