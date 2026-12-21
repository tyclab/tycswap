//go:build linux

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
)

type menuAnswer struct {
	index int
	text  string
}

func workflowAnswers(t *testing.T, answers ...menuAnswer) {
	t.Helper()
	old := askMenu
	t.Cleanup(func() { askMenu = old })
	askMenu = func(_ ioStreams, title string, choices []string, _ string) (int, string, bool) {
		if len(answers) == 0 {
			return 0, "", false
		}
		a := answers[0]
		answers = answers[1:]
		if choices != nil && (a.index < 0 || a.index >= len(choices)) {
			t.Fatalf("invalid answer for %s", title)
		}
		return a.index, a.text, true
	}
}

func workflowCommands(t *testing.T) *[][]string {
	t.Helper()
	old, oldVersion, oldInstalled := menuExecute, menuVersion, menuInstalledVersion
	t.Cleanup(func() { menuExecute, menuVersion, menuInstalledVersion = old, oldVersion, oldInstalled })
	menuInstalledVersion = func() string { return menuVersion }
	var commands [][]string
	menuExecute = func(_ ioStreams, args ...string) int {
		commands = append(commands, append([]string(nil), args...))
		return 0
	}
	return &commands
}

func TestTransferMenuPreservesLiteralPathsAndProvider(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "backup '$name.tycswap")
	commands := workflowCommands(t)
	workflowAnswers(t, menuAnswer{0, ""}, menuAnswer{1, ""}, menuAnswer{0, ""}, menuAnswer{0, dest}, menuAnswer{1, ""})
	menuTransfer(ioStreams{err: io.Discard})
	if want := [][]string{{"codex", "export", dest}}; !reflect.DeepEqual(*commands, want) {
		t.Fatalf("commands=%v", *commands)
	}
}

func TestTransferMenuRefusesOverwriteAndStdout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.tycswap")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for dest, refusal := range map[string]string{path: "That path already exists", "-": "Choose a file path"} {
		t.Run(dest, func(t *testing.T) {
			commands := workflowCommands(t)
			workflowAnswers(t, menuAnswer{0, ""}, menuAnswer{0, ""}, menuAnswer{0, ""}, menuAnswer{0, ""}, menuAnswer{0, dest}, menuAnswer{1, ""})
			var errb strings.Builder
			menuTransfer(ioStreams{err: &errb})
			if len(*commands) != 0 {
				t.Fatal("unsafe destination reached export")
			}
			if !strings.Contains(errb.String(), refusal) {
				t.Fatalf("the menu never asked for the destination: stderr %q", errb.String())
			}
		})
	}
	if raw, _ := os.ReadFile(path); string(raw) != "keep" {
		t.Fatal("overwrote existing export")
	}
}

func TestImportMenuKeepsExistingUnlessExplicitlyReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.tycswap")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, replace := range []int{0, 1} {
		t.Run([]string{"keep", "replace"}[replace], func(t *testing.T) {
			commands := workflowCommands(t)
			workflowAnswers(t, menuAnswer{1, ""}, menuAnswer{0, ""}, menuAnswer{0, path}, menuAnswer{replace, ""}, menuAnswer{1, ""})
			menuTransfer(ioStreams{err: io.Discard})
			want := []string{"import", path}
			if replace == 1 {
				want = append(want, "--force")
			}
			if !reflect.DeepEqual(*commands, [][]string{want}) {
				t.Fatal(*commands)
			}
		})
	}
}

func TestMenuRenewActiveLoginRequestsActivation(t *testing.T) {
	manageAccount(t, reporting.AccountSnapshot{Number: "1", Email: "a@example.com", IsActive: true})
	commands := workflowCommands(t)
	menuPauses(t)
	menuScript(t, "claude #1", "Sign in again", "Continue")
	menuManage(ioStreams{})
	if want := [][]string{{"add", "--login", "--switch", "--", "--email", "a@example.com"}}; !reflect.DeepEqual(*commands, want) {
		t.Fatal(*commands)
	}
}

// An account with an alias offers Remove alias as its own choice, after Set
// alias…, which runs `alias N --unset` (`codex alias` on a Codex row); one
// without has none.
func TestMenuRemoveAliasIsItsOwnChoice(t *testing.T) {
	for _, tc := range []struct {
		account reporting.AccountSnapshot
		want    []string
	}{
		{reporting.AccountSnapshot{Number: "1", Email: "a@example.com", Alias: "work", IsActive: true}, []string{"alias", "1", "--unset"}},
		{reporting.AccountSnapshot{Number: "2", Email: "c@example.com", Alias: "cx", Provider: reporting.ProviderCodex}, []string{"codex", "alias", "2", "--unset"}},
		{reporting.AccountSnapshot{Number: "3", Email: "b@example.com"}, nil},
	} {
		manageAccount(t, tc.account)
		commands := workflowCommands(t)
		menuPauses(t)
		offered := menuScript(t, tc.account.ProviderName()+" #"+tc.account.Number, "Remove alias", "Continue")
		menuManage(ioStreams{err: io.Discard})
		var labels []string
		for _, c := range offered[tc.account.Email] {
			labels = append(labels, menuLabelOf(c))
		}
		if tc.want == nil {
			if len(*commands) != 0 || slices.Contains(labels, "Remove alias") {
				t.Errorf("#%s without an alias: offered %q, ran %v", tc.account.Number, labels, *commands)
			}
			continue
		}
		i := slices.Index(labels, "Set alias…")
		if !reflect.DeepEqual(*commands, [][]string{tc.want}) || i < 0 || i+1 >= len(labels) || labels[i+1] != "Remove alias" {
			t.Errorf("#%s: offered %q, ran %v, want %v", tc.account.Number, labels, *commands, tc.want)
		}
	}
}

func TestDashboardReuseAuthenticatesAndDoesNotStartAnotherApp(t *testing.T) {
	appLockHome(t)
	lock, held, err := heldElsewhere(acquireAppLock)
	if err != nil || !held {
		t.Fatal(err)
	}
	defer lock.Release()
	tokenPath := remoteTokenPath(paths.GetBackupRoot())
	if err := writeRemoteToken(tokenPath, strings.Repeat("a", 32)); err != nil {
		t.Fatal(err)
	}
	var base string
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/launch" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 32) {
			t.Error("invalid authenticated launch request")
			w.WriteHeader(403)
			return
		}
		requests++
		json.NewEncoder(w).Encode(map[string]string{"url": base + "/?token=" + strings.Repeat("b", 32)})
	}))
	defer server.Close()
	base = server.URL
	cleanup, err := publishDashboardConnection(base+"/?token=not-for-disk", tokenPath, false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if raw, _ := os.ReadFile(dashboardConnectionPath(false)); strings.Contains(string(raw), "not-for-disk") {
		t.Fatal("published a launch token")
	}
	oldStart, oldOpen := menuStartApp, openBrowser
	t.Cleanup(func() { menuStartApp, openBrowser = oldStart, oldOpen })
	menuStartApp = func(string, ioStreams) int { t.Fatal("started another app"); return 1 }
	opened := ""
	openBrowser = func(url string) error { opened = url; return nil }
	if code := menuOpenDashboard("tycswap", ioStreams{out: io.Discard, err: io.Discard}); code != 0 || requests != 1 || opened != base+"/?token="+strings.Repeat("b", 32) {
		t.Fatalf("code=%d requests=%d opened=%q", code, requests, opened)
	}
	cleanup()
	if _, err := os.Stat(dashboardConnectionPath(false)); !os.IsNotExist(err) {
		t.Fatal("connection file was not removed")
	}
}

func TestDashboardDiscoveryIgnoresStaleFiles(t *testing.T) {
	appLockHome(t)
	cleanup, err := publishDashboardConnection("http://127.0.0.1:1234", "unused", false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if client, running, err := runningDashboard(); client != nil || running || err != nil {
		t.Fatalf("stale connection considered live: %v %v %v", client, running, err)
	}
}

func TestRemoteMenuSectionsAreValidated(t *testing.T) {
	c := newRemoteClient("http://127.0.0.1:1234", "unused")
	var sections []string
	c.accountSetup = func(section string) { sections = append(sections, section) }
	for _, data := range []string{`{}`, `{"section":"groups"}`, `{"section":"transfer"}`, `{"section":"main; echo unsafe"}`, `not json`} {
		c.dispatch("account-setup", []byte(data), nil, nil, nil)
	}
	if !reflect.DeepEqual(sections, []string{"add", "transfer"}) {
		t.Fatal(sections)
	}
}
