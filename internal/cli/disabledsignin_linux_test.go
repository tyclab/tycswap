//go:build linux

package cli

import (
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// disabledLoginFixture is newLoginFixture with its account in use disabled.
func disabledLoginFixture(t *testing.T) (*loginFixture, *core.Switcher) {
	t.Helper()
	f := newLoginFixture(t)
	sw, err := newSwitcher(store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	setRecord(t, sw, "1", "disabled", true)
	return f, sw
}

func TestRenewedDefaultLoginOfADisabledAccountIsStoredOnly(t *testing.T) {
	f, _ := disabledLoginFixture(t)
	before := f.liveCreds(t)
	renewAs(t, "a@example.com")
	code, out, errb := f.run(t, "add", "--login")
	if want := "Account-1 is disabled: the stored login is not in use while it is. To use it: tycswap enable 1, then tycswap switch 1 --force.\n"; code != 0 || errb != "" || !strings.Contains(out, want) {
		t.Fatalf("exit %d, stderr %q, output %q, want %q in it", code, errb, out, want)
	}
	if got := f.storedCreds(t, "1", "a@example.com"); !strings.Contains(got, "renewed-access") {
		t.Errorf("stored login %q, want the renewed one", got)
	}
	if got := f.liveCreds(t); got != before {
		t.Errorf("the login file in use changed: %q", got)
	}
	for _, argv := range [][]string{{"enable", "1"}, {"switch", "1", "--force"}} {
		if code, _, errb := f.run(t, argv...); code != 0 {
			t.Fatalf("%v: exit %d %s", argv, code, errb)
		}
	}
	if got := f.liveCreds(t); !strings.Contains(got, "renewed-access") {
		t.Errorf("the login in use after the named commands: %q", got)
	}
}

func TestOwnLoginOfADisabledAccountIsStoredOnly(t *testing.T) {
	for name, runsMythos := range map[string]bool{"runs Mythos": true, "does not run Mythos": false} {
		t.Run(name, func(t *testing.T) { ownLoginStoredOnly(t, runsMythos) })
	}
}

func ownLoginStoredOnly(t *testing.T, runsMythos bool) {
	t.Helper()
	f, sw := disabledLoginFixture(t)
	if err := sw.SetForced("1", "mythos", runsMythos); err != nil {
		t.Fatal(err)
	}
	inUse := store.MythosLoginDir(sw.BackupDir(), "other@example.com", "")
	writeFile(t, filepath.Join(inUse, ".credentials.json"), dryCreds("mythos-other", "refresh-other"))
	if err := store.SelectMythosLogin(sw.BackupDir(), inUse); err != nil {
		t.Fatal(err)
	}
	renewAs(t, "a@example.com")
	if code, out, errb := f.loginRun(t, "\n", true, "1", "--lineage", "mythos"); code != 0 || errb != "" {
		t.Fatalf("exit %d, stderr %q, output %q", code, errb, out)
	}
	if got := readOrAbsent(t, filepath.Join(store.MythosLoginDir(sw.BackupDir(), "a@example.com", ""), ".credentials.json")); !strings.Contains(got, "renewed-access") {
		t.Errorf("Mythos login %q, want the new one", got)
	}
	if got, err := store.SelectedMythosDigest(sw.BackupDir()); err != nil || got != filepath.Base(inUse) {
		t.Errorf("Mythos login in use %q, %v, want %q", got, err, filepath.Base(inUse))
	}
	if data, err := sw.ReadSequence(); err != nil || sw.CanTakeStart(data, "1") {
		t.Errorf("a disabled account takes a start, %v", err)
	}
}

// The menu's renewal of the login in use asks for the switch only where the
// account may be switched to.
func TestMenuRenewsADisabledAccountsLoginWithoutASwitch(t *testing.T) {
	oldExec, oldAccounts := menuExecute, menuAccounts
	t.Cleanup(func() { menuExecute, menuAccounts = oldExec, oldAccounts })
	menuPauses(t)
	for _, disabled := range []bool{false, true} {
		menuAccounts = func(ioStreams) ([]reporting.AccountSnapshot, error) {
			return []reporting.AccountSnapshot{{Number: "1", Email: "a@example.com", Kind: "oauth", IsActive: true, Disabled: disabled}}, nil
		}
		var ran []string
		menuExecute = func(_ ioStreams, args ...string) int { ran = args; return 0 }
		menuScript(t, "claude #1", "Sign in again…", "Continue")
		menuManage(ioStreams{err: io.Discard})
		want := []string{"add", "--login", "--switch", "--", "--email", "a@example.com"}
		if disabled {
			want = []string{"add", "--login", "--", "--email", "a@example.com"}
		}
		if !reflect.DeepEqual(ran, want) {
			t.Errorf("disabled %v: ran %q, want %q", disabled, ran, want)
		}
	}
}
