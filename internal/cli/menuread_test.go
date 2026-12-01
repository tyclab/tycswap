// Tests of what the menu's header reads and how (DESIGN A139): figures as of
// now, the limiting windows' return, the update notice, the roster read
// without a lock or a write, the Keychain, an unreadable roster, and the
// environment a session the menu starts gets.
package cli

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/wincred"
)

// menuClockAt fixes the header's clock.
func menuClockAt(t *testing.T, now time.Time) {
	t.Helper()
	old := menuNow
	t.Cleanup(func() { menuNow = old })
	menuNow = func() time.Time { return now }
}

// readingAt is a usage entry fetched age seconds before now.
func readingAt(now time.Time, age float64, u map[string]any) usage.UsageEntry {
	fetched := float64(now.Unix()) - age
	return usage.UsageEntry{LastGood: u, AgeS: &age, FetchedAt: &fetched}
}

// The header reads the figures as list does, as of now: a window whose
// reset has passed is not at its old value, an old reading carries list's
// age note, and past the age the engine trusts the usage is not known.
func TestMenuHeaderReadsUsageAsOfNow(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	menuClockAt(t, now)
	stale := map[string]any{"five_hour": map[string]any{"pct": 100.0, "resets_at": "2026-11-28T14:00:00Z"},
		"seven_day": map[string]any{"pct": 97.0, "resets_at": "2026-11-30T00:00:00Z"},
		"scoped":    []any{map[string]any{"name": "Fable", "pct": 100.0, "resets_at": "2026-11-30T00:00:00Z"}}}
	renewed := map[string]any{"five_hour": map[string]any{"pct": 100.0, "resets_at": "2026-12-01T11:50:00Z"},
		"seven_day": map[string]any{"pct": 40.0, "resets_at": "2026-12-04T00:00:00Z"}}
	fresh := map[string]any{"seven_day": map[string]any{"pct": 12.0, "resets_at": "2026-12-04T00:00:00Z"}}
	for _, tc := range []struct {
		entry usage.UsageEntry
		want  string
	}{
		{readingAt(now, 3*86400, stale), "usage not known (last read 3d ago)"},
		{readingAt(now, 20*60, renewed), "5h 0% · 7d 40% · 20m ago"},
		{readingAt(now, 30, fresh), "7d 12%"},
	} {
		a := reporting.AccountSnapshot{Number: "1", Email: "a@example.com", Kind: "oauth", IsActive: true, Usage: tc.entry}
		if got := menuLoginUsage(a, "", now, false); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// "back" is the time oauth.LimitingWindows gives: none when a limiting
// window has no reset, though another window has one.
func TestMenuHeaderBackFromTheLimitingWindows(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	menuClockAt(t, now)
	mythos := reporting.AccountSnapshot{Number: "8", Kind: "oauth", MythosLogin: &reporting.MythosLogin{Status: reporting.FableLoginOK, Live: true},
		Usage: readingAt(now, 30, map[string]any{"seven_day": map[string]any{"pct": 100.0, "resets_at": "2026-12-03T12:00:00Z"},
			"scoped": []any{map[string]any{"name": "Mythos", "pct": 100.0}}})}
	if got := menuLoginUsage(mythos, "mythos", now, false); got != "at limit: 7d, Mythos" {
		t.Errorf("a window without a reset: %q", got)
	}
	def := reporting.AccountSnapshot{Number: "11", Kind: "oauth", IsActive: true, AtLimit: true, LimitingWindows: []string{"7d"},
		Usage: readingAt(now, 30, map[string]any{"seven_day": map[string]any{"pct": 100.0, "resets_at": "2026-12-03T12:00:00Z"}})}
	if got := menuLoginUsage(def, "", now, false); got != "at limit: 7d · back Dec 3" {
		t.Errorf("the default login: %q", got)
	}
}

// A default login that is not asked for a sign-in is named with the command
// list names for it (reporting.SentinelNoteFor).
func TestMenuHeaderSentinelNamesListsSignIn(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	a := reporting.AccountSnapshot{Number: "11", Kind: "oauth", IsActive: true, Usage: usage.UsageEntry{Sentinel: jsonout.UsageReloginRequired},
		Logins: &reporting.AccountLogins{Default: reporting.LoginState{Lineage: reporting.LineageDefault, Status: reporting.LoginSignInAgain}}}
	want := "re-login needed — refresh token dead; sign in again: tycswap login 11 --lineage default"
	if got := menuLoginUsage(a, "", now, false); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// The update notice: not on a checkout build, and after an upgrade from the
// menu the header names the installed version.
func TestMenuHeaderUpdateNotice(t *testing.T) {
	cleanHome(t)
	root := paths.GetBackupRoot()
	writeFile(t, filepath.Join(root, "cache", "update_check.json"), `{"timestamp": 1, "data": "v0.25.14"}`)
	for v, want := range map[string]bool{"v0.25.14-3-gabc1234": false, "v0.25.14-dirty": false, "v0.0.0-dev": false, "v0.25.13": true, "v0.25.14": false} {
		menuVersionIs(t, v)
		if got := strings.Contains(strings.Join(menuHeader(nil, nil, root, 120), "\n"), "Update waiting"); got != want {
			t.Errorf("%s: notice %v", v, got)
		}
	}
	menuVersionIs(t, "v0.25.13")
	manageAccount(t)
	workflowCommands(t)
	menuPauses(t)
	menuInstalledVersion = func() string { return "v0.25.14" }
	var errb strings.Builder
	menuScript(t, "Update and version", "Install the latest release", "Continue")
	humanMenu("tycswap", "", ioStreams{err: &errb})
	out := errb.String()
	last := out[strings.LastIndex(out, "tycswap 0.25"):]
	if !strings.Contains(out, "tycswap 0.25.13 ·") || !strings.HasPrefix(last, "tycswap 0.25.14 ·") || strings.Contains(last, "Update waiting") {
		t.Fatalf("headers %q", out)
	}
}

// menuHeaderStore stubs newSwitcher over the fixture home for the menu's own
// read: its Keychain is the menu's, with a fake behind it.
func menuHeaderStore(t *testing.T) string {
	t.Helper()
	fixtureSwitcher(t)
	prev := newSwitcher
	t.Cleanup(func() { newSwitcher = prev })
	newSwitcher = func(opts store.Options) (*core.Switcher, error) {
		mk, ok := opts.Keychain.(menuKeychain)
		if !ok || !opts.SkipMigrations {
			t.Errorf("the menu read the accounts with %T, migrations %v", opts.Keychain, !opts.SkipMigrations)
		}
		mk.KeychainClient = keychain.NewFake()
		opts.Keychain, opts.WinCred, opts.Stderr = mk, wincred.NewFake(), io.Discard
		return core.New(opts)
	}
	return paths.GetBackupRoot()
}

// files is every file under dir with its bytes.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		out[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The header's read takes no store lock and writes nothing, also for a
// roster whose records lack organizationUuid, which a command backfills.
func TestMenuHeaderTakesNoLockAndWritesNothing(t *testing.T) {
	root := menuHeaderStore(t)
	seq := filepath.Join(root, "sequence.json")
	raw, err := os.ReadFile(seq)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, seq, strings.ReplaceAll(string(raw), `"organizationUuid": "",`, ""))
	home, _ := os.UserHomeDir()
	before := files(t, home)
	accounts, err := menuAccounts(ioStreams{err: io.Discard})
	if err != nil || len(accounts) == 0 {
		t.Fatalf("accounts %d: %v", len(accounts), err)
	}
	menuHeader(accounts, err, root, 120)
	if after := files(t, home); !reflect.DeepEqual(after, before) {
		for path := range after {
			if after[path] != before[path] {
				t.Errorf("the header wrote %s", path)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".lock")); !os.IsNotExist(err) {
		t.Errorf("the header created the store lock: %v", err)
	}
}

// The menu's Keychain reads Claude Code's live login, leaves tycswap's
// per-account backup items unread and writes nothing.
func TestMenuKeychainReadsNoItemPerAccount(t *testing.T) {
	fake := keychain.NewFake()
	fake.Seed(keychain.BackupService, "Account-2", "backup")
	fake.Seed("Claude Code-credentials", "user", "live")
	k := menuKeychain{fake}
	if v, found, err := k.Get(keychain.BackupService, "Account-2"); found || v != "" || err != nil || k.Exists(keychain.BackupService, "Account-2") {
		t.Errorf("read a backup item: %q %v %v", v, found, err)
	}
	if v, found, err := k.Get("Claude Code-credentials", "user"); !found || v != "live" || err != nil {
		t.Errorf("live login: %q %v %v", v, found, err)
	}
	if k.Set("Claude Code-credentials", "user", "x") == nil || k.Delete(keychain.BackupService, "Account-2") == nil {
		t.Error("the menu's Keychain wrote")
	}
	if v, _, _ := fake.Get(keychain.BackupService, "Account-2"); v != "backup" {
		t.Errorf("backup item now %q", v)
	}
}

// A roster that is not valid JSON is its error in the header, not "0
// accounts" and Add account…; a picker says why instead of offering it.
func TestMenuUnreadableRoster(t *testing.T) {
	root := menuHeaderStore(t)
	writeFile(t, filepath.Join(root, "sequence.json"), "{not json")
	accounts, err := menuAccounts(ioStreams{err: io.Discard})
	if err == nil {
		t.Fatalf("read %d accounts from a broken roster", len(accounts))
	}
	header := strings.Join(menuHeader(accounts, err, root, 200), "\n")
	if strings.Contains(header, "0 accounts") || strings.Contains(header, "No account yet") || !strings.Contains(header, "! accounts unavailable: ") {
		t.Fatalf("header %q", header)
	}
	var errb strings.Builder
	offered := menuScript(t, "Add account")
	menuManage(ioStreams{err: &errb})
	if _, asked := offered["No account yet"]; asked || !strings.Contains(errb.String(), "sequence.json") {
		t.Fatalf("picker offered %q, said %q", mapsKeys(offered), errb.String())
	}
}

// A session started from the menu gets the session-store variable the
// process was started with, as tycswap start -- claude --bare hands it on.
func TestMenuStartKeepsTheSessionStore(t *testing.T) {
	_, rec := fableStart(t, "on")
	manageAccount(t)
	t.Setenv(secureStorageVar, fableStoreDir())
	t.Cleanup(func() { menuLaunch = nil })
	menuScript(t, "Start a session", "Start a command", "command", "--bare", "", "Continue")
	code := run("tycswap", []string{"menu"}, ioStreams{in: strings.NewReader(""), out: io.Discard, err: io.Discard}, true, true)
	if code != 23 || rec.execs != 1 || envValue(rec.env, secureStorageVar) != fableStoreDir() {
		t.Fatalf("exit %d, launches %d, store %q", code, rec.execs, envValue(rec.env, secureStorageVar))
	}
}

// menuAsked collects the confirmations the walks ask, for the width test.
var menuAsked map[string]bool

// Every confirmation fits at 80 columns: the prompt cuts a longer question
// from the left, and the action and account come first.
func TestMenuConfirmationsFitAt80Columns(t *testing.T) {
	menuAsked = map[string]bool{}
	t.Cleanup(func() { menuAsked = nil })
	t.Run("guided rows", TestMenuConfirmsEveryChangeAndPausesAfterOutput)
	if len(menuAsked) < 30 {
		t.Fatalf("the walks asked %d confirmations", len(menuAsked))
	}
	_, zshErr := exec.LookPath("zsh")
	for question := range menuAsked {
		if zshErr != nil {
			if n := len([]rune(question + " type to filter")); n > 77 {
				t.Errorf("%q is cut at 80 columns (%d)", question, n)
			}
			continue
		}
		var errb bytes.Buffer
		askTerminal(ioStreams{in: strings.NewReader("\x03"), err: &errb}, question, []string{"Cancel", "Continue"}, "")
		if !strings.Contains(errb.String(), "? "+question+" type to filter") {
			t.Errorf("%q is cut at 80 columns: %q", question, errb.String())
		}
	}
}
