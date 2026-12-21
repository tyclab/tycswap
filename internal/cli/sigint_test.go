//go:build linux

package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/agy/api"
)

// TestSigintRoutingDefault: in plain (non-JSON) mode the cancel note goes to
// stdout — the behavior every non-env command relies on.
func TestSigintRoutingDefault(t *testing.T) {
	setSigintJSON(false)
	var out, errb bytes.Buffer
	writeSigintNote(ioStreams{out: &out, err: &errb})
	if !strings.Contains(out.String(), "Operation cancelled") {
		t.Errorf("plain-mode note missing from stdout: out=%q err=%q", out.String(), errb.String())
	}
	if errb.Len() != 0 {
		t.Errorf("plain-mode note leaked to stderr: %q", errb.String())
	}
}

// TestSigintRoutingJSON: JSON mode routes the note to stderr,
// unchanged by the new env selector.
func TestSigintRoutingJSON(t *testing.T) {
	setSigintJSON(true)
	t.Cleanup(func() { setSigintJSON(false) })
	var out, errb bytes.Buffer
	writeSigintNote(ioStreams{out: &out, err: &errb})
	if out.Len() != 0 {
		t.Errorf("JSON-mode note leaked to stdout: %q", out.String())
	}
	if !strings.Contains(errb.String(), "Operation cancelled") {
		t.Errorf("JSON-mode note missing from stderr: %q", errb.String())
	}
}

// agyReadAtExit is the child of TestExitRemovesTheStagedLoginOfARunningRead: a
// command that returns while an Agy quota read still runs.
func agyReadAtExit() int {
	started := make(chan string, 1)
	client := &api.CLIClient{
		LookPath: func(string) (string, error) { return "/fake/agy", nil },
		Run: func(ctx context.Context, _ string, _, env []string) ([]byte, []byte, int, error) {
			for _, kv := range env {
				if home, ok := strings.CutPrefix(kv, "HOME="); ok {
					started <- home
				}
			}
			<-ctx.Done()
			return nil, nil, -1, ctx.Err()
		},
	}
	login := map[string]any{"token": map[string]any{"access_token": "at", "refresh_token": "rt"}}
	go client.FetchUsage(context.Background(), login)
	fmt.Fprintln(os.Stdout, <-started)
	return awaitExit(0)
}

// An exit runs the registered cleanups as a signal does: a quota read the
// command's stop did not wait out loses its staged login before the process
// ends. In a child: awaitExit holds the refresh lock for good.
func TestExitRemovesTheStagedLoginOfARunningRead(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), childRoleEnv+"=agy-read-at-exit", "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the child ended with %v: %s", err, out)
	}
	home := strings.TrimSpace(string(out))
	if home == "" || !strings.HasPrefix(home, tmp) {
		t.Fatalf("the child staged at %q, want under %s", home, tmp)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("the staged login outlived the exit: %v", err)
	}
}
