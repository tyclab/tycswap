//go:build linux

package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/reporting"
)

type fakeAgy struct {
	switched []string
	disabled []disableCall
	removed  []string
	pids     []int
	err      error
}

func (a *fakeAgy) SwitchTo(_ context.Context, id string) (agyswitcher.SwitchResult, error) {
	a.switched = append(a.switched, id)
	if a.err != nil {
		return agyswitcher.SwitchResult{}, a.err
	}
	return agyswitcher.SwitchResult{Number: id, Email: "agy-" + id + "@x", RunningPIDs: a.pids}, nil
}

func (a *fakeAgy) SetAccountDisabled(id string, disabled bool) (string, error) {
	a.disabled = append(a.disabled, disableCall{id, disabled})
	return id, a.err
}

func (a *fakeAgy) Remove(id string, _ bool) (bool, error) {
	a.removed = append(a.removed, id)
	return a.err == nil, a.err
}

func threeProviders(t *testing.T) (*Model, *fakeFacade, *fakeCodex, *fakeAgy) {
	t.Helper()
	codexRow := provAcct(reporting.ProviderCodex, "1", false)
	agyRow := provAcct(reporting.ProviderAgy, "1", false)
	agyRow.Disabled = true
	snap := reporting.AccountsSnapshot{
		ActiveNumber: "1",
		Accounts:     []reporting.AccountSnapshot{provAcct(reporting.ProviderClaude, "1", true), codexRow, agyRow},
		Provider:     "multi",
	}
	src := &stubSource{snap: snap, owners: map[string]providers.Provider{
		"claude:1": stubProvider{"claude"},
		"codex:1":  stubProvider{"codex"},
		"agy:1":    stubProvider{"agy"},
	}}
	f := &fakeFacade{backupDir: t.TempDir()}
	codex := &fakeCodex{}
	agy := &fakeAgy{}
	m := newModel(f, "dashboard", WithProviders(context.Background(), src, codex), WithAgy(agy))
	m.multi.owners = src.owners
	m.snapshot = &snap
	return m, f, codex, agy
}

func TestAgyBadgeAndActionRoutingIsolation(t *testing.T) {
	if b := providerBadge(provAcct(reporting.ProviderAgy, "1", false)); b != " ⟨agy⟩" {
		t.Fatalf("agy badge = %q", b)
	}
	m, f, codex, agy := threeProviders(t)
	text := monitorPanelText(m.snapshot, 100, true, nil, testNow, true).plain()
	if !strings.Contains(text, "⟨agy⟩") || !strings.Contains(text, "⟨codex⟩") {
		t.Fatalf("panel lacks provider badges:\n%s", text)
	}

	agy.pids = []int{777}
	deliver(t, m, m.doSwitch("agy:1"))
	if !reflect.DeepEqual(agy.switched, []string{"1"}) || len(f.switchToCalls) != 0 || len(codex.switched) != 0 {
		t.Fatalf("agy=%v claude=%v codex=%v", agy.switched, f.switchToCalls, codex.switched)
	}
	wantToasts := []string{
		"|Switched to Agy account 1: agy-1@x",
		"warning|agy is running (pid 777) — it keeps its old account and will overwrite antigravity-oauth-token on its next token refresh until restarted.",
	}
	if got := codexToasts(m); !reflect.DeepEqual(got, wantToasts) {
		t.Errorf("toasts = %q, want %q", got, wantToasts)
	}

	deliver(t, m, m.toggleDisabled("agy:1"))
	if !reflect.DeepEqual(agy.disabled, []disableCall{{"1", false}}) {
		t.Fatalf("disabled = %v", agy.disabled)
	}

	m.confirmRemove(m.snapshot.Accounts[2])
	modal, ok := m.top().(*confirmModal)
	if !ok {
		t.Fatalf("top screen = %T, want *confirmModal", m.top())
	}
	cmd := modal.onDone(m, true)
	deliver(t, m, cmd)
	if !reflect.DeepEqual(agy.removed, []string{"1"}) || len(f.removeCalls) != 0 || len(codex.removed) != 0 {
		t.Fatalf("removed agy=%v claude=%v codex=%v", agy.removed, f.removeCalls, codex.removed)
	}
}

// The modal names one login: if the slot holds another one (same email, other
// sign-in method) by the time it is confirmed, nothing is removed.
func TestAgyRemoveRechecksTheAccountKey(t *testing.T) {
	m, _, _, _ := threeProviders(t)
	m.snapshot.Accounts[2].AccountKey = "consumer::agy-1@x"
	m.confirmRemove(m.snapshot.Accounts[2])
	modal, ok := m.top().(*confirmModal)
	if !ok {
		t.Fatalf("top screen = %T, want *confirmModal", m.top())
	}
	m.snapshot.Accounts[2].AccountKey = "gcp::agy-1@x"
	_ = modal.onDone(m, true)
	if m.busy || !strings.Contains(strings.Join(codexToasts(m), "\n"), "nothing removed") {
		t.Fatalf("the remove ran after the slot's login changed: busy %v, toasts %q", m.busy, codexToasts(m))
	}
}

// Without an Agy switcher an agy row's actions do nothing, never Claude's slot of that number.
func TestAgyRowWithoutSwitcherReachesNoClaudeSlot(t *testing.T) {
	m, f, codex, _ := threeProviders(t)
	m.multi.agy = nil
	agyRow := &m.snapshot.Accounts[2]
	// Enabled, and with Claude slot 1's identity, so neither of Claude's own checks stops it.
	agyRow.Disabled, agyRow.Email, agyRow.OrgUUID = false, m.snapshot.Accounts[0].Email, m.snapshot.Accounts[0].OrgUUID
	settle(m, m.doSwitch("agy:1"))
	settle(m, m.toggleDisabled("agy:1"))
	settle(m, m.confirmRemove(*agyRow))
	if modal, ok := m.top().(*confirmModal); ok {
		settle(m, modal.onDone(m, true))
	}
	if len(f.switchToCalls)+len(f.disabledCalls)+len(f.removeCalls)+len(codex.switched)+len(codex.removed) != 0 {
		t.Fatalf("agy:1 reached claude switch %v, disable %v, remove %v", f.switchToCalls, f.disabledCalls, f.removeCalls)
	}
}

// settle runs cmd, if any, and feeds an action's result back through Update.
func settle(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if msg, ok := runCmd(cmd).(actionDoneMsg); ok {
		m.Update(msg)
	}
}
