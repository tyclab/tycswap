//go:build linux

package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/web"
)

func fableTrayState() web.State {
	live := panelRow("claude", 1, "first", "Ultra", limitWindow(10.0, ""), limitWindow(1.0, ""), nil)
	active := panelRow("claude", 2, "second", "Ultra", limitWindow(10.0, ""), limitWindow(2.0, ""), nil)
	codex := panelRow("codex", 1, "cx", "", nil, limitWindow(10.0, ""), nil)
	live["fableLogin"] = map[string]any{"live": true, "status": "ok"}
	active["isActive"] = true
	active["fableLogin"] = map[string]any{"live": false, "status": "ok"}
	st := panelState(live, active, codex)
	st.Fable = map[string]any{"state": "on", "number": 1}
	return st
}

func TestTrayFablePanelRows(t *testing.T) {
	sh, _, _ := newTestShell(t)
	panel := sh.panelAt(fableTrayState(), panelNow)
	live := rowByID(t, panel, "claude:1")
	active := rowByID(t, panel, "claude:2")
	if !live.Fable || live.Active || active.Fable || !active.Active {
		t.Errorf("Fable and default login indicators: %+v / %+v", live, active)
	}
}

// The tooltip names both stores' accounts while some account has a Fable
// login; the auto-switch state and the Codex account follow as before, and
// the title next to the icon does not change.
func TestTrayFableTooltip(t *testing.T) {
	sh, ft, _ := newTestShell(t)
	plain := fableTrayState()
	plain.Fable = nil
	sh.update(plain)
	title := ft.title
	if ft.tooltip != "tycswap — #2 second · 5h 10% · 7d 2% · auto-switch off" {
		t.Fatalf("tooltip without the Fable store %q", ft.tooltip)
	}
	for _, check := range []struct {
		name string
		edit func(st *web.State)
		want string
	}{
		{"number", func(*web.State) {}, "tycswap — Default #2 · Fable #1 · auto-switch off"},
		{"after JSON", func(st *web.State) { st.Fable["number"] = 1.0 }, "tycswap — Default #2 · Fable #1 · auto-switch off"},
		{"off", func(st *web.State) { st.Fable["state"], st.Fable["number"] = "off", nil }, "tycswap — Default #2 · Fable off · auto-switch off"},
		{"unknown", func(st *web.State) { st.Fable["number"] = nil }, "tycswap — Default #2 · Fable account unknown · auto-switch off"},
		{"unusable", func(st *web.State) { st.Fable["state"] = "unusable" }, "tycswap — Default #2 · Fable #1 · auto-switch off"},
		{"no default", func(st *web.State) { st.Accounts[1]["isActive"] = false }, "tycswap — no active account · Fable #1 · auto-switch off"},
		{"codex", func(st *web.State) { st.Accounts[2]["isActive"] = true }, "tycswap — Default #2 · Fable #1 · auto-switch off · codex #1 cx · 7d 10%"},
	} {
		st := fableTrayState()
		check.edit(&st)
		sh.update(st)
		if ft.tooltip != check.want {
			t.Errorf("%s: tooltip %q, want %q", check.name, ft.tooltip, check.want)
		}
		if check.name != "no default" && ft.title != title {
			t.Errorf("%s: title %q, want %q", check.name, ft.title, title)
		}
	}
	sh.act.AutoRunning = func() bool { return true }
	sh.update(fableTrayState())
	if ft.tooltip != "tycswap — Default #2 · Fable #1 · auto-switch on" {
		t.Errorf("auto-switch on: %q", ft.tooltip)
	}
	sh.act.Offline = func() (bool, string) { return true, "engine unreachable at http://127.0.0.1:7337" }
	sh.update(fableTrayState())
	if ft.tooltip != "tycswap — engine unreachable at http://127.0.0.1:7337" {
		t.Errorf("offline: %q", ft.tooltip)
	}
}

func TestTrayFableMenu(t *testing.T) {
	sh, ft, _ := newTestShell(t)
	sh.update(fableTrayState())
	for _, item := range ft.menu {
		if strings.HasPrefix(item.ID, "fable:") || strings.Contains(item.Title, "Use for Fable") {
			t.Errorf("Fable override in the tray menu: %+v", item)
		}
	}
	live, _ := ft.item("switch:claude:1")
	if !live.Clickable() || !strings.HasSuffix(live.Sub, " · Fable") || !strings.HasSuffix(live.FallbackTitle(), " · Fable") {
		t.Fatalf("the Fable store's row %+v", live)
	}
	for _, id := range []string{"switch:claude:2", "switch:codex:1"} {
		if row, _ := ft.item(id); strings.Contains(row.Sub, "Fable") {
			t.Errorf("%s says Fable: %+v", id, row)
		}
	}
}

type fableFacade struct {
	*fakeFacade
	fable map[string]any
}

func (f *fableFacade) AccountsSnapshot(hidden map[string]bool) *reporting.AccountsSnapshot {
	snap := f.fakeFacade.AccountsSnapshot(hidden)
	snap.Fable = f.fable
	return snap
}

type fableAuto struct{ *remoteFakeAuto }

func (a fableAuto) View() web.AutoView {
	v := a.remoteFakeAuto.View()
	v.Fable = &web.FableAutoView{Quarantine: map[string]any{"3": map[string]any{"reason": "invalid_grant"}}, Ranking: []string{"2"}}
	return v
}

func withRemoteFable(d *web.Deps) {
	fa := d.Facade.(*fakeFacade)
	fa.accounts[0].FableLogin = &reporting.FableLogin{Live: true, Status: reporting.FableLoginOK}
	fa.accounts[1].FableLogin = &reporting.FableLogin{Status: reporting.FableLoginOK}
	d.Facade = &fableFacade{fakeFacade: fa, fable: map[string]any{"state": "on", "number": 1}}
	d.Auto = fableAuto{d.Auto.(*remoteFakeAuto)}
}

// The remote tray decodes the Fable fields as the app's own tray reads them
// and shows the same; an older server sends none and the tray shows nothing
// new.
func TestRemoteTrayDecodesTheFableFields(t *testing.T) {
	fx := startRemoteServer(t, testRemoteToken, "127.0.0.1:0", withRemoteFable)
	st, err := newTestRemoteClient(t, fx, testRemoteToken).State()
	if err != nil {
		t.Fatal(err)
	}
	if st.Fable["state"] != "on" || st.Fable["number"] != 1.0 {
		t.Fatalf("fable %v", st.Fable)
	}
	if got := st.Accounts[0]["fableLogin"]; !reflect.DeepEqual(got, map[string]any{"live": true, "status": "ok"}) {
		t.Fatalf("row 1 fableLogin %#v", got)
	}
	if st.Auto == nil || st.Auto.Fable == nil || st.Auto.Fable.Quarantine["3"] == nil {
		t.Fatalf("auto.fable %+v", st.Auto)
	}
	sh, ft, _ := newTestShell(t)
	sh.update(st)
	if ft.tooltip != "tycswap — Default #1 · Fable #1 · auto-switch off" {
		t.Fatalf("tooltip %q", ft.tooltip)
	}
	p := sh.panelAt(st, panelNow)
	if !rowByID(t, p, "claude:1").Fable || rowByID(t, p, "claude:2").Fable {
		t.Fatalf("panel rows %+v", p.Rows)
	}

	old := startRemoteServer(t, testRemoteToken, "127.0.0.1:0")
	st, err = newTestRemoteClient(t, old, testRemoteToken).State()
	if err != nil {
		t.Fatal(err)
	}
	if st.Fable != nil || (st.Auto != nil && st.Auto.Fable != nil) || st.Accounts[0]["fableLogin"] != nil {
		t.Fatalf("an older server's state carries Fable fields: %+v", st)
	}
	sh.update(st)
	if strings.Contains(ft.tooltip, "Fable #") || rowByID(t, sh.panelAt(st, panelNow), "claude:1").Fable {
		t.Fatalf("the tray marks a Fable login for an older server: %q", ft.tooltip)
	}
}
