//go:build linux

package web

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/usage"
)

func TestAgyRoutesAndStateIsolation(t *testing.T) {
	agyOps := &fakeCodexOps{errs: map[string]error{}}
	withAgy := func(h *harness, d *Deps) {
		d.Agy = agyOps
		d.Snapshot = fakeAgyMulti{fa: h.fa}
		h.auto.view.Agy = &CodexAutoView{Enabled: true, Running: true, Threshold: 88}
	}
	h := newHarness(t, withCodex(), withAgy)

	// GET /api/state exposes agy rows and auto.agy
	var st map[string]any
	if err := json.Unmarshal(readBody(t, h.get("/api/state")), &st); err != nil {
		t.Fatal(err)
	}
	autoMap, _ := st["auto"].(map[string]any)
	agyAuto, _ := autoMap["agy"].(map[string]any)
	if agyAuto == nil || agyAuto["threshold"] != float64(88) {
		t.Fatalf("state.auto.agy = %v", autoMap["agy"])
	}

	// Switch, disable, enable, remove, and add-current route exclusively to d.Agy
	if resp := h.post("/api/switch/agy:1"); resp.StatusCode != http.StatusOK {
		t.Fatalf("switch agy:1 = %d: %s", resp.StatusCode, readBody(t, resp))
	}
	if resp := h.post("/api/switch/agy:1?force=1"); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("force on agy:1 = %d, want 400", resp.StatusCode)
	}
	if resp := h.post("/api/accounts/agy:1/disable"); resp.StatusCode != http.StatusOK {
		t.Fatalf("disable agy:1 = %d", resp.StatusCode)
	}
	if resp := h.post("/api/accounts/agy:1/enable"); resp.StatusCode != http.StatusOK {
		t.Fatalf("enable agy:1 = %d", resp.StatusCode)
	}
	if resp := h.post("/api/accounts/agy:1/remove"); resp.StatusCode != http.StatusOK {
		t.Fatalf("remove agy:1 = %d", resp.StatusCode)
	}
	if resp := h.postJSON("/api/accounts/add", map[string]any{"provider": "agy"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("add agy = %d: %s", resp.StatusCode, readBody(t, resp))
	}
	wantAgyCalls := []string{
		"SwitchTo(1)",
		"SetAccountDisabled(1,true)",
		"SetAccountDisabled(1,false)",
		"RemoveAccount(1)",
		"AddCurrent()",
	}
	if got := agyOps.Calls(); !reflect.DeepEqual(got, wantAgyCalls) {
		t.Fatalf("agy calls = %v, want %v", got, wantAgyCalls)
	}
	if len(h.codex.Calls()) != 0 || len(h.fa.Calls()) != 0 {
		t.Fatalf("leaked to codex=%v claude=%v", h.codex.Calls(), h.fa.Calls())
	}

	// Nil d.Agy returns 503, serializes auto.agy as explicit null, and omits agyPresent when false.
	hNoAgy := newHarness(t)
	var baseState map[string]any
	if err := json.Unmarshal(readBody(t, hNoAgy.get("/api/state")), &baseState); err != nil {
		t.Fatal(err)
	}
	baseAuto := baseState["auto"].(map[string]any)
	if val, exists := baseAuto["agy"]; !exists || val != nil {
		t.Fatalf("auto.agy exists=%v val=%#v, want explicit null", exists, val)
	}
	if _, exists := baseState["agyPresent"]; exists {
		t.Fatalf("expected agyPresent omitted when false, got %#v", baseState["agyPresent"])
	}
	hPresent := newHarness(t, func(_ *harness, d *Deps) { d.AgyPresent = func() bool { return true } })
	var presentState map[string]any
	if err := json.Unmarshal(readBody(t, hPresent.get("/api/state")), &presentState); err != nil {
		t.Fatal(err)
	}
	if presentState["agyPresent"] != true {
		t.Fatalf("agyPresent = %#v, want true", presentState["agyPresent"])
	}
	for _, fn := range []func() *http.Response{
		func() *http.Response { return hNoAgy.post("/api/switch/agy:1") },
		func() *http.Response { return hNoAgy.post("/api/accounts/agy:1/disable") },
		func() *http.Response { return hNoAgy.post("/api/accounts/agy:1/remove") },
		func() *http.Response { return hNoAgy.postJSON("/api/accounts/add", map[string]any{"provider": "agy"}) },
	} {
		if resp := fn(); resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("without Agy facade: status %d, want 503", resp.StatusCode)
		}
	}

	for _, key := range []string{"autoswitch.agyEnabled", "autoswitch.agyThreshold"} {
		if got := settingApplies(key); !strings.Contains(got, "Agy auto-switch") {
			t.Errorf("settingApplies(%s) = %q", key, got)
		}
	}
}

func TestAgySectionRenderedBeforeCodex(t *testing.T) {
	raw, err := staticFS.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)
	pairs := [][2]string{
		{"text: 'Agy'", "text: 'Codex'"},
		{"agy.length + ' Agy'", "codex.length + ' Codex'"},
		{"tiles.appendChild(agyTile(st, a.agy))", "tiles.appendChild(codexTile(st, a.codex))"},
	}
	for _, p := range pairs {
		ai, ci := strings.Index(js, p[0]), strings.Index(js, p[1])
		if ai < 0 || ci < 0 || ai >= ci {
			t.Errorf("want %q (%d) before %q (%d) in app.js", p[0], ai, p[1], ci)
		}
	}
}

type fakeAgyMulti struct {
	fa *fakeFacade
}

func (m fakeAgyMulti) AccountsSnapshot(fetch map[string]bool) *reporting.AccountsSnapshot {
	base := m.fa.AccountsSnapshot(fetch)
	out := *base
	out.Provider = "multi"
	out.Accounts = append(append([]reporting.AccountSnapshot(nil), base.Accounts...), reporting.AccountSnapshot{
		Number: "1", Email: "agy@example.com", Kind: "oauth", Plan: "Google AI Pro",
		IsActive: true, Switchable: true, RotationEligible: true, Provider: reporting.ProviderAgy,
		Usage: usage.UsageEntry{LastGood: map[string]any{
			"five_hour": map[string]any{"pct": 25.0},
			"seven_day": map[string]any{"pct": 10.0},
			"scoped":    []any{map[string]any{"name": "Claude/GPT", "pct": 40.0}},
		}},
	})
	return &out
}
