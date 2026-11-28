package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/wincred"
)

// refreshUntilSignalled is the child of TestSignalWaitsForARefreshInFlight:
// a command with Main's signal handling and exit that refreshes account 2's
// stored login against TEST_TOKEN_URL.
func refreshUntilSignalled() int {
	installSigint(ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr})
	s, err := store.New(store.Options{Keychain: keychain.NewFake(), WinCred: wincred.NewFake(), Stderr: io.Discard})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	s.Creds = credstore.New(credstore.Config{Platform: platform.Linux, CredentialsDir: s.CredentialsDir}, s.Keychain(), s.Clk, s.Log)
	email := retireEmails["2"]
	held, _ := s.ReadAccountCredentials("2", email)
	c := &oauth.HTTPClient{Client: &http.Client{}, TokenURL: os.Getenv("TEST_TOKEN_URL"),
		RefreshSendTimeout: 2 * time.Second, RefreshReplyTimeout: 10 * time.Second}
	out := s.RefreshBackupGuarded(context.Background(), c, "2", email, held)
	fmt.Fprintf(os.Stdout, "refresh returned: %v\n", out.Credentials != "")
	return awaitExit(0)
}

// waitForSignalWithHandlers is the child of TestIgnoredSignalStaysIgnored:
// Main's signal handling, until its stdin closes.
func waitForSignalWithHandlers() int {
	installSigint(ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr})
	fmt.Fprintln(os.Stdout, "ready")
	_, _ = io.Copy(io.Discard, os.Stdin)
	return awaitExit(0)
}

// A signal tycswap was started with ignored (nohup, trap ” HUP) stays
// ignored: the program-wide handler leaves it alone.
func TestIgnoredSignalStaysIgnored(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no shell trap and no SIGHUP on Windows")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		trap string
		sig  syscall.Signal
	}{{"HUP", syscall.SIGHUP}, {"INT", syscall.SIGINT}} {
		t.Run(tc.trap, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", "trap '' "+tc.trap+"; exec \"$0\"", exe)
			cmd.Env = append(os.Environ(), childRoleEnv+"=signal-ignored")
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
				_ = cmd.Process.Kill()
				t.Fatalf("the child did not start: %q %v", line, err)
			}
			go func() { exited <- cmd.Wait() }()
			if err := cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-exited:
				t.Fatalf("a %s the child was started with ignored ended it: %v", tc.sig, err)
			case <-time.After(time.Second):
			}
			_ = stdin.Close()
			select {
			case err := <-exited:
				if err != nil {
					t.Errorf("the child ended with %v, want 0", err)
				}
			case <-time.After(10 * time.Second):
				_ = cmd.Process.Kill()
				t.Fatal("the child did not end once its stdin closed")
			}
		})
	}
}

// SIGINT, SIGTERM and SIGHUP that arrive while a refresh is in flight wait
// until its successor is stored, then end the command as before: 130 for
// SIGINT, the signal's own default action for the others (DESIGN A129).
func TestSignalWaitsForARefreshInFlight(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows delivers none of these signals to another process")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			sw := retireStore(t, nil)
			arrived := make(chan struct{}, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.ReadAll(r.Body)
				arrived <- struct{}{}
				time.Sleep(time.Second)
				_, _ = io.WriteString(w, `{"access_token": "at-2-next", "refresh_token": "rt-2-next", "expires_in": 3600}`)
			}))
			t.Cleanup(srv.Close)
			cmd := exec.Command(exe)
			cmd.Env = append(os.Environ(), childRoleEnv+"=refresh-signal", "TEST_TOKEN_URL="+srv.URL)
			var output strings.Builder
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-arrived:
			case <-time.After(20 * time.Second):
				_ = cmd.Process.Kill()
				t.Fatalf("the refresh never reached the token endpoint:\n%s", output.String())
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			err := cmd.Wait()
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("the child ended with %v, want the signal's exit:\n%s", err, output.String())
			}
			status, _ := exit.Sys().(syscall.WaitStatus)
			if sig == syscall.SIGINT && exit.ExitCode() != 130 || sig != syscall.SIGINT && (!status.Signaled() || status.Signal() != sig) {
				t.Errorf("the child ended with %v, want what %s did before", err, sig)
			}
			if backup, _ := sw.ReadAccountCredentials("2", retireEmails["2"]); !strings.Contains(backup, "rt-2-next") {
				t.Errorf("%s cut the refresh in flight: account 2's login was not stored\n%s", sig, output.String())
			}
		})
	}
}
