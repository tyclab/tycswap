package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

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
