//go:build linux

package store

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/groups"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/sessprofile"
	"github.com/tyclab/tycswap/internal/storenames"
)

// A drop needs its proof under the locks: anything else keeps login and claim.
func TestDiscardLegacyLoginRefusals(t *testing.T) {
	const login = `{"claudeAiOauth":{"accessToken":"old-access","refreshToken":"old-refresh"}}`
	for _, tc := range []struct {
		name     string
		setup    func(t *testing.T, dir string)
		expected string
		drops    bool
	}{
		{"neither live nor stale", func(*testing.T, string) {}, login, false},
		{"stale", func(_ *testing.T, dir string) { sessprofile.MarkStale(dir) }, login, true},
		{"changed meanwhile", func(_ *testing.T, dir string) { sessprofile.MarkStale(dir) }, "another login", false},
		{"other identity", func(t *testing.T, dir string) {
			sessprofile.MarkStale(dir)
			if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"other@example.test","organizationUuid":""}}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, login, false},
		{"running", func(t *testing.T, dir string) {
			sessprofile.MarkStale(dir)
			if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "sessions", "live.json"), []byte(`{"pid":`+strconv.Itoa(os.Getpid())+`}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, login, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, dir := claimedSession(t)
			tc.setup(t, dir)
			err := s.Lock.With(func() error { return s.DiscardLegacyLogin("1", tc.expected) })
			if (err == nil) != tc.drops {
				t.Fatalf("drop error = %v, want a drop %v", err, tc.drops)
			}
			profile, perr := s.LegacyProfileOf("1")
			if perr != nil {
				t.Fatal(perr)
			}
			if tc.drops != (!profile.Claimed && profile.Credential == "" && !profile.Stale) {
				t.Fatalf("after the drop: %+v", profile)
			}
			if !tc.drops && profile.Credential != login {
				t.Fatal("a refused drop changed the profile's login")
			}
		})
	}
}

// SES-6: a profile's session record whose PID now names a process with
// another start time does not hold the profile, nor does a record of another
// machine or PID namespace, whose PID names an unrelated process here.
func TestReusedPIDDoesNotHoldProfile(t *testing.T) {
	raw, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		t.Skip("no /proc on this system")
	}
	stat := string(raw)
	start := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])[19]
	pid := strconv.Itoa(os.Getpid())
	cases := []struct {
		record string
		want   int
	}{
		{`"procStart":"1"`, 0},
		{`"procStart":"` + start + `"`, 1},
	}
	if id, err := os.ReadFile("/etc/machine-id"); err == nil && strings.TrimSpace(string(id)) != "" {
		cases = append(cases, struct {
			record string
			want   int
		}{`"procStart":"` + start + `","pidDomain":"linux:another-box:pid:[1]"`, 0})
	}
	for _, tc := range cases {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sessions", pid+".json"), []byte(`{"pid":`+pid+`,`+tc.record+`}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if pids, err := LiveProfilePIDs(dir); err != nil || len(pids) != tc.want {
			t.Fatalf("%s: live PIDs %v, %v; want %d", tc.record, pids, err, tc.want)
		}
	}
}

// A refreshed login the profile cannot store is the only live copy of its
// token family: it is kept in the slot when the token response names the
// account, else in a recovery file beside the slot backup.
func TestRefreshedLoginKeptWhenProfileWriteFails(t *testing.T) {
	const login = `{"claudeAiOauth":{"accessToken":"old-access","refreshToken":"old-refresh"}}`
	const refreshed = `{"claudeAiOauth":{"accessToken":"new-access","refreshToken":"new-refresh","expiresAt":4102444800000}}`
	for name, account := range map[string]*oauth.Identity{"named": {Email: "one@example.test", UUID: "u-1"}, "unnamed": nil} {
		t.Run(name, func(t *testing.T) {
			s, _ := claimedSession(t)
			prev := writeLegacyLoginFile
			writeLegacyLoginFile = func(string, string) error { return errors.New("profile write refused") }
			t.Cleanup(func() { writeLegacyLoginFile = prev })
			fc := &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
				return oauth.RefreshOutcome{Credentials: refreshed, TokenAccount: account}
			}}
			err := s.Lock.With(func() error {
				_, err := s.RefreshLegacyLogin(context.Background(), fc, "1", login)
				return err
			})
			stored, _ := s.ReadAccountCredentials("1", "one@example.test")
			profile, perr := s.LegacyProfileOf("1")
			if perr != nil {
				t.Fatal(perr)
			}
			recovery := filepath.Join(s.CredentialsDir, storenames.CredsFile("1", "one@example.test")+".recovered")
			if account != nil {
				if err != nil || stored != refreshed || profile.Credential != "" || profile.Claimed {
					t.Fatalf("named: err %v, stored %q, profile %+v; want the refreshed login in the slot and the profile retired", err, stored, profile)
				}
				return
			}
			info, serr := os.Stat(recovery)
			// Windows reports no owner-only mode bits.
			if serr != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
				t.Fatalf("no 0600 recovery file %s: %v", recovery, serr)
			}
			raw, _ := os.ReadFile(recovery)
			if decoded, _ := base64.StdEncoding.DecodeString(string(raw)); string(decoded) != refreshed {
				t.Fatal("the recovery file does not hold the refreshed login")
			}
			if err == nil || stored != "" || profile.Credential != login || !profile.Claimed {
				t.Fatalf("unnamed: err %v, stored %q, profile %+v; want the slot untouched and the profile held", err, stored, profile)
			}
			registry, _ := groups.LoadRegistry(s.BackupDir())
			if registry.Held["1"].Digest != releaseDigest(login) {
				t.Fatal("the spent profile login is not held, so a later round would refresh it again")
			}
			if !strings.Contains(err.Error(), recovery) {
				t.Fatalf("the error for the warning does not name the recovery file: %v", err)
			}
			if err := s.WriteAccountCredentials("1", "one@example.test", refreshed); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(recovery); !os.IsNotExist(err) {
				t.Fatalf("the recovery file outlived the slot's next stored login: %v", err)
			}
		})
	}
}

// The expiry order is taken again under the locks: a slot login that moved
// past the profile's after the candidate was read stops the refresh.
func TestRefreshSkipsLoginOlderThanRewrittenBackup(t *testing.T) {
	s, dir := claimedSession(t)
	const login = `{"claudeAiOauth":{"accessToken":"p","refreshToken":"p-r","expiresAt":2000}}`
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(login), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Creds.WriteBackup("1", "one@example.test", `{"claudeAiOauth":{"accessToken":"b","refreshToken":"b-r","expiresAt":1000}}`); err != nil {
		t.Fatal(err)
	}
	account := groups.Account{Number: "1", Email: "one@example.test"}
	if s.LegacyLoginOrder(account, login) != LegacyLoginNewer {
		t.Fatal("fixture: the profile login is not the newest at the candidate read")
	}
	if err := s.Creds.WriteBackup("1", "one@example.test", `{"claudeAiOauth":{"accessToken":"b2","refreshToken":"b2-r","expiresAt":3000}}`); err != nil {
		t.Fatal(err)
	}
	refreshes := 0
	fc := &oauth.FakeClient{RefreshFn: func(context.Context, string) oauth.RefreshOutcome {
		refreshes++
		return oauth.RefreshOutcome{Error: oauth.ErrTransient}
	}}
	err := s.Lock.With(func() error {
		_, err := s.RefreshLegacyLogin(context.Background(), fc, "1", login)
		return err
	})
	if err == nil || refreshes != 0 {
		t.Fatalf("refresh error %v, %d refreshes; want none for a login older than the slot's", err, refreshes)
	}
}

// A stored login that either signal calls rejected orders nothing.
func TestARejectedStoredLoginOrdersNothing(t *testing.T) {
	const login = `{"claudeAiOauth":{"accessToken":"p","refreshToken":"p-r","expiresAt":1000}}`
	const stored = `{"claudeAiOauth":{"accessToken":"b","refreshToken":"b-r","expiresAt":2000}}`
	const email = "one@example.test"
	for name, tc := range map[string]struct {
		reject func(s *Store)
		want   LegacyOrder
	}{
		"nothing against it": {func(*Store) {}, LegacyLoginOlder},
		"a strike":           {func(s *Store) { strike(t, s, "1", email, "") }, LegacyLoginNewer},
		"an entry":           {func(s *Store) { quarantineLogin(t, s, "1", email, oauth.ErrInvalidGrant, stored) }, LegacyLoginNewer},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := claimedSession(t)
			if err := s.Creds.WriteBackup("1", email, stored); err != nil {
				t.Fatal(err)
			}
			tc.reject(s)
			if got := s.LegacyLoginOrder(groups.Account{Number: "1", Email: email}, login); got != tc.want {
				t.Errorf("order %v, want %v", got, tc.want)
			}
		})
	}
}
