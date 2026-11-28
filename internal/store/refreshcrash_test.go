package store

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/wincred"
)

const (
	crashStepEnv  = "TYCSWAP_TEST_REFRESH_CRASH_STEP"
	crashTokenEnv = "TYCSWAP_TEST_REFRESH_CRASH_TOKEN_URL"
	crashEmail    = "user1@example.com"
)

// pausingCreds stops its process at step: it says so on stdout and waits to
// be killed. ReadActive's first call is the re-read under the locks.
type pausingCreds struct {
	credstore.Store
	step string
}

func (p pausingCreds) pause(at string) {
	if p.step == at {
		fmt.Println("at " + at)
		select {}
	}
}

func (p pausingCreds) ReadActive() (string, bool, error) {
	p.pause("locks taken")
	v, kc, err := p.Store.ReadActive()
	p.pause("re-read")
	return v, kc, err
}

func (p pausingCreds) WriteActiveAccount(v string) error {
	p.pause("reply read")
	err := p.Store.WriteActiveAccount(v)
	p.pause("first write")
	return err
}

func (p pausingCreds) WriteBackup(num, email, v string) error {
	err := p.Store.WriteBackup(num, email, v)
	p.pause("second write")
	return err
}

// fileCreds is the store's credential store on files, whatever the
// platform, so a second process reads what the first wrote.
func fileCreds(s *Store) credstore.Store {
	return credstore.New(credstore.Config{Platform: platform.Linux, CredentialsDir: s.CredentialsDir}, s.kc, s.Clk, s.Log)
}

// TestRefreshCrashChild is the process TestRefreshSurvivesAKillAtEveryStep
// kills: it refreshes account 1's live login and stops at crashStepEnv.
func TestRefreshCrashChild(t *testing.T) {
	step := os.Getenv(crashStepEnv)
	if step == "" {
		t.Skip("child process of TestRefreshSurvivesAKillAtEveryStep")
	}
	s, err := New(Options{Keychain: keychain.NewFake(), WinCred: wincred.NewFake(), Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	s.Creds = pausingCreds{fileCreds(s), step}
	held, _, _ := s.Creds.(pausingCreds).Store.ReadActive()
	c := &oauth.HTTPClient{Client: &http.Client{}, TokenURL: os.Getenv(crashTokenEnv)}
	out, err := s.RefreshDefaultLiveGuarded(context.Background(), c, "1", crashEmail, held)
	fmt.Printf("done %v %v\n", out.Credentials != "", err)
}

// A refresh killed after any of its steps leaves its successor on disk, or
// was killed in one of the two intervals no design removes: the request is
// written and its reply not read, or the reply is read and nothing written
// yet (DESIGN A129). The token endpoint counts the grants it spent.
func TestRefreshSurvivesAKillAtEveryStep(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		step           string
		spent          int32
		live, slot     bool
		noDesignAvoids bool
	}{
		{"locks taken", 0, false, false, false},
		{"re-read", 0, false, false, false},
		{"request written", 1, false, false, true},
		{"reply read", 1, false, false, true},
		{"first write", 1, true, false, false},
		{"second write", 1, true, true, false},
	} {
		t.Run(tc.step, func(t *testing.T) {
			s := freshStore(t)
			s.Creds = fileCreds(s)
			writeSequenceRaw(t, s, `{"activeAccountNumber":1,"sequence":[1],"accounts":{"1":{"email":"`+crashEmail+`","organizationUuid":"org-one"}}}`)
			held := lineageCreds("at-1", "rt-1")
			if err := s.Creds.WriteBackup("1", crashEmail, held); err != nil {
				t.Fatal(err)
			}
			writeLiveCreds(t, s, held)
			writeLiveIdentity(t, s, crashEmail, "org-one")

			var spent atomic.Int32
			arrived := make(chan struct{}, 1)
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.ReadAll(r.Body)
				spent.Add(1)
				if tc.step == "request written" {
					arrived <- struct{}{}
					<-release
					return
				}
				_, _ = io.WriteString(w, `{"access_token": "at-1-next", "refresh_token": "rt-1-next", "expires_in": 3600}`)
			}))
			t.Cleanup(srv.Close)
			t.Cleanup(func() { close(release) })

			cmd := exec.Command(exe, "-test.run=^TestRefreshCrashChild$")
			cmd.Env = append(os.Environ(), crashStepEnv+"="+tc.step, crashTokenEnv+"="+srv.URL)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			reached := make(chan string, 1)
			go func() {
				sc := bufio.NewScanner(stdout)
				for sc.Scan() {
					if line := sc.Text(); strings.HasPrefix(line, "at ") || strings.HasPrefix(line, "done") {
						reached <- line
					}
				}
			}()
			select {
			case line := <-reached:
				if line != "at "+tc.step {
					t.Fatalf("the child reached %q, want %q", line, "at "+tc.step)
				}
			case <-arrived:
			case <-time.After(30 * time.Second):
				t.Fatal("the child never reached the step")
			}
			_ = cmd.Process.Kill()
			_ = cmd.Wait()

			s.Creds = fileCreds(s)
			live, _, _ := s.Creds.ReadActive()
			slot, _ := s.ReadAccountCredentials("1", crashEmail)
			gotLive, gotSlot := strings.Contains(live, "rt-1-next"), strings.Contains(slot, "rt-1-next")
			if spent.Load() != tc.spent || gotLive != tc.live || gotSlot != tc.slot {
				t.Errorf("after a kill at %q: %d grants spent, successor live %v, in the slot %v; want %d, %v, %v",
					tc.step, spent.Load(), gotLive, gotSlot, tc.spent, tc.live, tc.slot)
			}
			if spent.Load() > 0 && !gotLive && !gotSlot && !tc.noDesignAvoids {
				t.Errorf("a kill at %q lost a spent grant's successor", tc.step)
			}
		})
	}
}
