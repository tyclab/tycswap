//go:build linux

// Tests for the Sign in… actions of the tray and the setup terminal they open.
package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/tray"
)

// A login section opens tycswap login, a menu section tycswap menu; a
// section that is neither opens nothing.
func TestSetupOpensTheSignInWalk(t *testing.T) {
	if got := setupLoginArgs("/opt/tycswap", "login:7"); got[len(got)-1] != "exec '/opt/tycswap' 'login' '7'" {
		t.Fatalf("login:7 runs %q", got[len(got)-1])
	}
	if got := setupLoginArgs("/opt/tycswap", "login"); got[len(got)-1] != "exec '/opt/tycswap' 'login'" {
		t.Fatalf("login runs %q", got[len(got)-1])
	}
	if got := setupLoginArgs("/opt/tycswap", "add"); got[len(got)-1] != "exec '/opt/tycswap' 'menu' 'add'" {
		t.Fatalf("add runs %q", got[len(got)-1])
	}
	if got := wslLoginArgs("Distro", "tycswap", "login:12"); !slices.Equal(got[len(got)-3:], []string{"tycswap", "login", "12"}) {
		t.Fatalf("WSL login:12 runs %q", got)
	}
	previous := setupLookPath
	t.Cleanup(func() { setupLookPath = previous })
	setupLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	cmd, err := accountSetupCommand("linux", "", "/opt/tycswap", "login:3")
	if err != nil || cmd.Args[len(cmd.Args)-1] != "exec '/opt/tycswap' 'login' '3'" {
		t.Fatalf("Linux login:3: %v, %q", err, cmd)
	}
	for _, bad := range []string{"login:", "login:x", "login:3;rm", "logout"} {
		if _, err := accountSetupCommand("linux", "", "/opt/tycswap", bad); err == nil {
			t.Errorf("section %q opened a terminal", bad)
		}
	}
}

// signInState is sampleState with Account-2's Fable login to sign in, and
// with both when both is set.
func signInState(both bool) map[string]map[string]any {
	needed := map[string]any{"default": map[string]any{"status": "ok"}, "fable": map[string]any{"status": "none", "needed": true}, "mythos": map[string]any{"status": "not applicable"}}
	none := map[string]any{"default": map[string]any{"status": "in use"}, "fable": map[string]any{"status": "ok"}, "mythos": map[string]any{"status": "not applicable"}}
	rows := map[string]map[string]any{"2": needed, "1": none}
	if both {
		rows["1"] = needed
	}
	return rows
}

// The tray names each account with a login to sign in by a Sign in… item
// that opens tycswap login N, and every account by one more while several
// have one; the panel's footer carries Sign in…, which opens tycswap login.
func TestTraySignInActions(t *testing.T) {
	for _, both := range []bool{false, true} {
		sh, ft, _ := newTestShell(t)
		var opened []string
		sh.act.AccountSetup = func(section string) error { opened = append(opened, section); return nil }
		st := sampleState()
		logins := signInState(both)
		for _, row := range st.Accounts {
			row["logins"] = logins[rowNumber(row)]
		}
		sh.update(st)
		item, ok := ft.item("login:2")
		if !ok || !strings.HasPrefix(item.Title, "Sign in…: #2") || item.Sub != "tycswap login 2" {
			t.Fatalf("both %v: Account-2's Sign in… item %+v (%v)", both, item, ok)
		}
		_, one := ft.item("login:1")
		_, all := ft.item("login")
		if one != both || all != both {
			t.Fatalf("both %v: Account-1's item %v, the item for all %v", both, one, all)
		}
		sh.click("login:2")
		sh.click("login")
		sh.click("menu:login:2")
		if want := []string{"login:2", "login", "login:2"}; !slices.Equal(opened, want) {
			t.Fatalf("opened %q, want %q", opened, want)
		}
		pt := &panelCaptureTray{fakeTray: ft}
		sh.tray = pt
		sh.repaint()
		if i := slices.IndexFunc(pt.panel.Actions, func(a tray.Item) bool { return a.ID == "login" }); i < 0 || pt.panel.Actions[i].Title != "Sign in…" {
			t.Fatalf("both %v: footer %v", both, footerIDs(pt.panel))
		}
	}
	sh, ft, _ := newTestShell(t)
	sh.act.AccountSetup = func(string) error { return nil }
	sh.update(sampleState())
	if _, ok := ft.item("login:2"); ok {
		t.Fatal("a Sign in… item without a login to sign in")
	}
}
