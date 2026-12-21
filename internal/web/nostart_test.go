//go:build linux

package web

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const noStartScript = `'use strict';
const assert = require('node:assert/strict');
const js = require('node:fs').readFileSync(process.argv[2], 'utf8');
function block(start, end) {
  const a = js.indexOf(start), b = js.indexOf(end, a);
  assert.ok(a >= 0 && b > a);
  return js.slice(a, b);
}
const ctx = {el: (tag, attrs) => attrs, chip: (text) => text, SENTINEL_STATUSES: {}, NAME: 'tycswap'};
require('node:vm').runInNewContext(
  block('  function isClaude(', '  // rowKey ') +
  block('  function rowKey(', '  function accountLabel(') +
  block('  var SENTINEL_STATUSES', '  // rankCandidates mirrors') +
  block('  function statusChips(', '  function usageFreshness(') +
  block('  function menuButton(', '  function modelMeter('), ctx);
assert.equal(typeof ctx.noStartAction, 'undefined', 'the row has no no-start toggle');
assert.ok(!js.includes('/start-login/') && !js.includes('/no-start/'), 'nothing posts a start mark');
assert.ok(!js.includes('startLogin'), 'the page reads no startLogin');
for (const noStart of [false, true]) {
  const row = {provider: 'claude', number: 2, key: 'claude:2', noStart, switchable: true};
  assert.equal(ctx.statusChips(row).includes('no start'), noStart);
  assert.equal(ctx.statusChips(row).includes('start login'), false);
  row.provider = 'codex'; row.key = 'codex:2';
  assert.equal(ctx.statusChips(row).includes('no start'), false);
}
// A row of a dashboard of an earlier version shows no mark.
assert.equal(ctx.statusChips({provider: 'claude', number: 3, key: 'claude:3', startLogin: true}).includes('no start'), false);
`

// The no-start mark shows as a chip on marked Claude rows only; the dashboard
// has no toggle for it (tycswap start --allow|--disallow sets it).
func TestDashboardNoStartChipWithoutAToggle(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	src, err := staticFS.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	app, script := filepath.Join(dir, "app.js"), filepath.Join(dir, "nostart.cjs")
	for path, body := range map[string][]byte{app: src, script: []byte(noStartScript)} {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command(node, script, app).CombinedOutput(); err != nil {
		t.Fatalf("no-start chip: %v\n%s", err, out)
	}
}

// The dashboard state carries schema version 2 and "noStart": true on the
// marked Claude row alone, also with no account.
func TestNoStartShown(t *testing.T) {
	state := func(h *harness) map[string]any {
		t.Helper()
		resp := h.get("/api/state")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status %d", resp.StatusCode)
		}
		var got map[string]any
		if err := json.Unmarshal(readBody(t, resp), &got); err != nil {
			t.Fatal(err)
		}
		if got["schemaVersion"] != float64(2) {
			t.Fatalf("schemaVersion %v", got["schemaVersion"])
		}
		return got
	}
	h := newHarness(t)
	h.fa.snap.Accounts[1].NoStart = true
	for _, row := range state(h)["accounts"].([]any) {
		r := row.(map[string]any)
		value, marked := r["noStart"]
		if want := r["number"] == float64(2); marked != want || marked && value != true {
			t.Errorf("row %v noStart = %v (%v)", r["number"], value, marked)
		}
		if _, legacy := r["startLogin"]; legacy {
			t.Errorf("row %v carries startLogin", r["number"])
		}
	}
	empty := newHarness(t)
	empty.fa.snap.Accounts, empty.fa.snap.ActiveNumber = nil, ""
	state(empty)
}

// notingFacade is a facade whose add-token returns its no-start line.
type notingFacade struct {
	*fakeFacade
	hint string
}

func (f notingFacade) AddAccountFromTokenNoting(token, _ string, email, slotArg *string, assumeYes bool) (string, error) {
	return f.hint, f.AddAccountFromToken(token, email, slotArg, assumeYes)
}

// A setup token added in the dashboard beside marked accounts shows the line
// that names the command that marks it; none shows without marks.
func TestAddTokenShowsTheNoStartLine(t *testing.T) {
	const hint = "Account-4 may start sessions; to keep it from starting them like the marked accounts, run tycswap start --disallow 4."
	for _, want := range []string{hint, ""} {
		h := newHarness(t, func(h *harness, d *Deps) { d.Facade = notingFacade{h.fa, want} })
		resp := h.postJSON("/api/accounts/add-token", map[string]any{"token": secretSetupToken})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status %d", resp.StatusCode)
		}
		var body struct {
			Result map[string]any `json:"result"`
		}
		if err := json.Unmarshal(readBody(t, resp), &body); err != nil {
			t.Fatal(err)
		}
		if got, shown := body.Result["message"]; want != "" && got != want || want == "" && shown {
			t.Fatalf("message %v (%v), want %q", got, shown, want)
		}
	}
}
