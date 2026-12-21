package cli

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/testutil"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/trayview"
	"github.com/tyclab/tycswap/internal/update"
)

func TestTrayUpgradePinsAcceptedTagAcrossRace(t *testing.T) {
	pt := &panelFakeTray{}
	var upgradedTag, restartedTag string
	var sh *appShell
	sh = newAppShell(pt, shellActions{
		Current:       "v0.32.0",
		LatestVersion: func() (string, error) { return "v0.33.0", nil },
		Ask: func(title, body, okLabel, cancelLabel string) (bool, error) {
			// Simulate release B publishing while the user confirms release A.
			sh.mu.Lock()
			sh.pending = "v0.34.0"
			sh.mu.Unlock()
			return true, nil
		},
		Upgrade: func(tag string) (string, error) {
			upgradedTag = tag
			return "Updated tycswap 0.32.0 → " + strings.TrimPrefix(tag, "v") + ".", nil
		},
		Restart: func(tag string) { restartedTag = tag },
	})
	sh.offerUpdate()
	if upgradedTag != "v0.33.0" || restartedTag != "v0.33.0" {
		t.Fatalf("upgraded=%q restarted=%q, want pinned v0.33.0 for both", upgradedTag, restartedTag)
	}
	sh.mu.Lock()
	stillPending := sh.pending
	sh.mu.Unlock()
	if stillPending != "v0.34.0" {
		t.Fatalf("pending = %q after installing v0.33.0, want newer v0.34.0 preserved", stillPending)
	}

	// Clicking the pending install row pins the pending tag and clears it when unchanged.
	upgradedTag, restartedTag = "", ""
	sh.click("install-update")
	if upgradedTag != "v0.34.0" || restartedTag != "v0.34.0" {
		t.Fatalf("pending click upgraded=%q restarted=%q, want v0.34.0", upgradedTag, restartedTag)
	}
	sh.mu.Lock()
	cleared := sh.pending
	sh.mu.Unlock()
	if cleared != "" {
		t.Fatalf("pending = %q after installing v0.34.0, want cleared", cleared)
	}
}

func TestTrayNoUpdateCheckSuppressesScheduleButAllowsDashboardCheck(t *testing.T) {
	_ = testutil.IsolateHome(t)

	var dashChecks atomic.Int32
	var releaseChecks atomic.Int32
	dash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/events":
			fl := w.(http.Flusher)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("event: state\ndata: {\"schemaVersion\":2,\"accounts\":[]}\n\n"))
			fl.Flush()
			<-r.Context().Done()
		case "/api/updates/check":
			dashChecks.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{}`))
		case "/api/launch":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"url":"` + "http://" + r.Host + `/?token=` + testRemoteToken + `"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(dash.Close)

	releases := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		releaseChecks.Add(1)
		http.Redirect(w, r, "/releases/tag/v99.0.0", http.StatusFound)
	}))
	t.Cleanup(releases.Close)

	prevReleases, prevFirst := update.ReleasesURL, updateCheckFirst
	update.ReleasesURL = releases.URL
	updateCheckFirst = 10 * time.Millisecond
	t.Cleanup(func() {
		update.ReleasesURL = prevReleases
		updateCheckFirst = prevFirst
	})

	var opened []string
	prevOpen := openBrowser
	openBrowser = func(u string) error { opened = append(opened, u); return nil }
	t.Cleanup(func() { openBrowser = prevOpen })

	ft := &blockingTray{done: make(chan struct{})}
	var opts atomic.Pointer[tray.Options]
	prevTray := newTray
	newTray = func(_ tray.Icon, o tray.Options) (tray.Tray, error) { opts.Store(&o); return ft, nil }
	t.Cleanup(func() { newTray = prevTray })

	tok := tokenFile(t, testRemoteToken)
	var out, errb syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- runRemoteApp(appOptions{remote: dash.URL, tokenFile: tok, noUpdates: true},
			ioStreams{in: strings.NewReader(""), out: &out, err: &errb})
	}()

	waitUntil(t, "remote tray connected", func() bool {
		ft.mu.Lock()
		defer ft.mu.Unlock()
		_, off := findItem(ft.menu, "offline")
		return opts.Load() != nil && !off && len(ft.menu) > 0
	})
	time.Sleep(60 * time.Millisecond)
	if releaseChecks.Load() != 0 {
		t.Fatalf("scheduled release check ran %d times with --no-update-check", releaseChecks.Load())
	}

	opts.Load().OnPanelAction(tray.PanelAction{Kind: "command", Key: "updates-open"})
	if dashChecks.Load() != 1 {
		t.Fatalf("dashboard update checks = %d, want 1", dashChecks.Load())
	}
	if len(opened) != 1 || !strings.HasSuffix(opened[0], "&show=updates") {
		t.Fatalf("opened URLs = %v, want &show=updates", opened)
	}
	if releaseChecks.Load() != 0 {
		t.Fatalf("panel updates-open triggered local release check (%d)", releaseChecks.Load())
	}

	opts.Load().OnClick("quit")
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %q", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("tray did not exit on quit")
	}
}

func TestTrayUpdateGuidanceForNonReplaceableWindowsCopies(t *testing.T) {
	roExe := ""
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		roDir := filepath.Join(t.TempDir(), "ro")
		if err := os.MkdirAll(roDir, 0o755); err != nil {
			t.Fatal(err)
		}
		roExe = filepath.Join(roDir, "tycswap")
		if err := os.WriteFile(roExe, []byte("bin"), 0o555); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(roDir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) })
	}
	cases := []struct {
		name     string
		plan     update.Plan
		wantPart string
	}{
		{"checkout", update.UpgradePlan(update.SourceCheckout, `C:\dev\tycswap.exe`, func(string) string { return "" }, `C:\Users\u`), checkoutCommand},
		{"go-install", update.Plan{Method: update.MethodGoInstall}, "go install " + update.ModulePath + "@latest"},
		{"go-install-elsewhere", update.Plan{Method: update.MethodGoInstallElsewhere}, "go install " + update.ModulePath + "@latest"},
		{"package-manager", update.UpgradePlan(update.SourceRelease, filepath.Join(t.TempDir(), "scoop", "apps", "tycswap", "tycswap.exe"), func(string) string { return "" }, t.TempDir()), "Scoop"},
		{"read-only-manual", update.UpgradePlan(update.SourceRelease, roExe, func(string) string { return "" }, `C:\Users\u`), "download it from "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hint := methodHint(tc.plan, platform.Windows)
			if !strings.Contains(hint, tc.wantPart) {
				t.Fatalf("methodHint(%+v, Windows) = %q, want substring %q", tc.plan, hint, tc.wantPart)
			}
			pt := &panelFakeTray{}
			upgraded := false
			sh := newAppShell(pt, shellActions{
				Current:       "v0.32.0",
				LatestVersion: func() (string, error) { return "v0.33.0", nil },
				UpgradeHint:   func() string { return hint },
				Upgrade: func(string) (string, error) {
					upgraded = true
					return "", errors.New("must not install")
				},
			})
			sh.offerUpdate()
			sh.click("install-update")
			if upgraded {
				t.Fatalf("%s: Upgrade was called despite guidance hint", tc.name)
			}
			if panel := pt.panelNow(); !strings.Contains(panel.Note, hint) {
				t.Errorf("%s: panel note = %q, want guidance %q", tc.name, panel.Note, hint)
			}
		})
	}
}

func TestTraySwitchRefusalEmptyRowAndPanelUpdatesOpen(t *testing.T) {
	home := testutil.IsolateHome(t)
	storeDir := filepath.Join(home, ".tycswap")
	before := seedWindowsStore(t, storeDir)

	pt := &panelFakeTray{}
	var switched, checked, opened, upgraded []string
	var switchErr error = errors.New("dashboard refused switch")
	sh := newAppShell(pt, shellActions{
		OpenDashboard: func(show string) error { opened = append(opened, show); return nil },
		CheckUpdates:  func() error { checked = append(checked, "check"); return nil },
		SwitchTo: func(key string) ([]int, error) {
			switched = append(switched, key)
			return nil, switchErr
		},
		Upgrade: func(tag string) (string, error) {
			upgraded = append(upgraded, tag)
			return "", errors.New("must not install locally")
		},
	})

	// Empty-accounts menu row is preserved when addCurrentRow returns false.
	sh.update(trayview.State{})
	if none, ok := pt.item("none"); !ok || !none.Disabled || !strings.Contains(none.Title, "No accounts yet") {
		t.Fatalf("empty-accounts row = %+v (ok=%v)", none, ok)
	}

	// Populate with an unavailable OAuth row, a switchable OAuth row (whose switch fails), and an API-key row.
	sh.update(trayview.State{
		SchemaVersion: trayview.StateSchemaVersion,
		Accounts: []map[string]any{
			{"number": 1, "email": "a@example.com", "kind": "oauth", "isActive": true, "switchable": true, "provider": "claude", "key": "claude:1"},
			{"number": 2, "email": "b@example.com", "kind": "oauth", "isActive": false, "switchable": true, "provider": "claude", "key": "claude:2"},
			{"number": 3, "email": "c@example.com", "kind": "oauth", "isActive": false, "switchable": false, "provider": "claude", "key": "claude:3"},
			{"number": 4, "email": "d@example.com", "kind": "api_key", "isActive": false, "switchable": true, "provider": "claude", "key": "claude:4"},
		},
	})

	// Unavailable OAuth row #3 is disabled in both panel and menu.
	var foundRow3 bool
	for _, r := range pt.panelNow().Rows {
		if r.ID == "claude:3" {
			foundRow3 = true
			if !r.Disabled {
				t.Errorf("unavailable OAuth panel row claude:3 not disabled")
			}
		}
	}
	if !foundRow3 {
		t.Fatalf("panel missing claude:3 row")
	}
	if it3, ok := pt.item("switch:claude:3"); !ok || !it3.Disabled {
		t.Errorf("unavailable OAuth menu row claude:3 = %+v (ok=%v), want disabled", it3, ok)
	}

	// OAuth switch failure is reported and leaves store untouched.
	sh.click("switch:claude:2")
	if !reflect.DeepEqual(switched, []string{"claude:2"}) {
		t.Fatalf("switched = %v, want [claude:2]", switched)
	}
	if p := pt.panelNow(); !p.Alert || !strings.Contains(p.Note, "Switch failed: dashboard refused switch") {
		t.Fatalf("OAuth failure panel = alert:%v note:%q", p.Alert, p.Note)
	}

	// Successful OAuth switch posts the row key and notifies with the follow-up note.
	switchErr = nil
	sh.click("switch:claude:2")
	if !reflect.DeepEqual(switched, []string{"claude:2", "claude:2"}) {
		t.Fatalf("switched = %v, want two claude:2 attempts", switched)
	}
	if len(pt.notes) == 0 || !strings.Contains(pt.notes[len(pt.notes)-1], trayview.FileFollowupNote) {
		t.Fatalf("successful OAuth switch notes = %+v, want FileFollowupNote", pt.notes)
	}

	// API-key switch on tray shell without local hooks is refused without calling SwitchTo.
	sh.click("switch:claude:4")
	if len(switched) != 2 {
		t.Fatalf("API-key switch reached SwitchTo: %v", switched)
	}
	if p := pt.panelNow(); !p.Alert || !strings.Contains(p.Note, "uses an API key") || !strings.Contains(p.Note, "dashboard") {
		t.Fatalf("API-key refusal panel = alert:%v note:%q", p.Alert, p.Note)
	}

	// Panel updates-open triggers WSL dashboard check and opens updates view without installing locally.
	sh.panelAction(tray.PanelAction{Kind: "command", Key: "updates-open"})
	if len(checked) != 1 || !reflect.DeepEqual(opened, []string{"updates"}) || len(upgraded) != 0 {
		t.Fatalf("updates-open: checked=%v opened=%v upgraded=%v", checked, opened, upgraded)
	}

	// Store remained byte-for-byte identical throughout.
	after := snapshotDirBytes(t, storeDir)
	for rel, wantBytes := range before {
		if !bytes.Equal(after[rel], wantBytes) {
			t.Fatalf("store file %s changed", rel)
		}
	}
	if len(after) != len(before) {
		t.Fatalf("extra files written to store: before=%d after=%d", len(before), len(after))
	}
}
