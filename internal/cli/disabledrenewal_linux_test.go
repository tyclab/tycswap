//go:build linux

package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// signedInCreds is a login whose sign-in ends days after the first of 2027.
func signedInCreds(name string, days int) string {
	end := time.Date(2027, 1, 1+days, 0, 0, 0, 0, time.UTC).UnixMilli()
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"at-%s","refreshToken":"rt-%s","expiresAt":%d,"refreshTokenExpiresAt":%d}}`, name, name, farExpiry, end)
}

// A login renewed while its disabled account was still in use is stored only;
// whatever then takes the old one out of use leaves it stored.
func TestRenewedLoginsOfADisabledAccountOutliveTheOldOnes(t *testing.T) {
	disableAgain := func(t *testing.T, sw *core.Switcher) {
		if err := sw.SetAccountDisabled("1", true); err != nil {
			t.Fatal(err)
		}
	}
	for name, leave := range map[string]func(t *testing.T, sw *core.Switcher){
		"a switch by hand": func(t *testing.T, sw *core.Switcher) {
			if _, err := sw.SwitchTo("2", true); err != nil {
				t.Fatal(err)
			}
			if _, err := sw.SwitchFable("3", true); err != nil {
				t.Fatal(err)
			}
		},
		"disabled again": disableAgain,
		"a scheduled run": func(t *testing.T, sw *core.Switcher) {
			if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "true"); err != nil {
				t.Fatal(err)
			}
			runCLI(t, []string{"auto", "--once", "--json"}, false, false)
		},
		"emptied": func(t *testing.T, sw *core.Switcher) {
			setRecord(t, sw, "2", "disabled", true)
			setRecord(t, sw, "3", "disabled", true)
			disableAgain(t, sw)
		},
	} {
		t.Run(name, func(t *testing.T) {
			sw := withdrawalFixture(t)
			writeTickUsage(t, sw, nil)
			sw.Store.OAuth.(*oauth.FakeClient).ProfileFn = func(_ context.Context, token string) *oauth.Identity {
				if !strings.HasSuffix(token, "-old") {
					return nil
				}
				return &oauth.Identity{Email: fableEmail("1"), UUID: "u-1"}
			}
			live := map[string]string{filepath.Join(sw.Home, ".claude"): "default-old", paths.FableStoreDir(sw.BackupDir()): "fable-old"}
			for dir, name := range live {
				writeFile(t, filepath.Join(dir, ".credentials.json"), signedInCreds(name, 3))
			}
			registration := runningSession(t, sw, "fable")
			disableAgain(t, sw)
			if !strings.Contains(defaultLive(t, sw), "default-old") || !strings.Contains(storeLive(t, sw), "fable-old") {
				t.Fatal("the logins in use did not stay")
			}
			stores := map[string]*store.Store{"default-new": sw.Store, "fable-new": sw.Store.ForFable()}
			for name, s := range stores {
				if err := s.WriteAccountCredentials("1", fableEmail("1"), signedInCreds(name, 29)); err != nil {
					t.Fatal(err)
				}
			}
			if name == "emptied" {
				if err := os.Remove(registration); err != nil {
					t.Fatal(err)
				}
			}
			writeTickUsage(t, sw, map[string][3]float64{"2": {10, 20, 30}, "3": {10, 20, 30}})
			leave(t, sw)
			if strings.Contains(defaultLive(t, sw), "default-old") || strings.Contains(storeLive(t, sw), "fable-old") {
				t.Fatal("the old logins are still in use")
			}
			for name, s := range stores {
				if got, err := s.ReadAccountCredentials("1", fableEmail("1")); err != nil || got != signedInCreds(name, 29) {
					t.Errorf("stored login %q, %v, want the renewed %s", got, err, name)
				}
				old := strings.Replace(name, "new", "old", 1)
				if !s.Creds.HasUnclaimed(*oauth.CredentialFingerprint(signedInCreds(old, 3))) {
					t.Errorf("the %s login that left is not stashed", old)
				}
			}
		})
	}
}
