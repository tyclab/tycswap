//go:build linux

package web

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tyclab/tycswap/internal/reporting"
)

// The Mythos mark's routes are removed with the mark: the
// model catalog says which accounts run Mythos; nothing is called.
func TestMythosMarkRoutesAreGone(t *testing.T) {
	h := newHarness(t)
	for _, action := range []string{"allow", "disallow"} {
		resp := h.post("/api/accounts/claude:work/mythos/" + action)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s: %d", action, resp.StatusCode)
		}
	}
	if got := h.ops.Calls(); len(got) != 0 {
		t.Fatalf("calls %v", got)
	}
}

// A row carries mythos only when the mark is set.
func TestStateRowMythosOnlyWhenMarked(t *testing.T) {
	for _, marked := range []bool{false, true} {
		row := accountRow(reporting.AccountSnapshot{Number: "1", Email: "a@example.com", Mythos: marked, Provider: reporting.ProviderClaude})
		if v, present := row["mythos"]; present != marked || marked && v != true {
			t.Fatalf("marked %v: row %v", marked, row)
		}
	}
}

const mythosScript = `'use strict';
const assert = require('node:assert/strict');
const js = require('node:fs').readFileSync(process.argv[2], 'utf8');
function block(start, end) {
  const a = js.indexOf(start), b = js.indexOf(end, a);
  assert.ok(a >= 0 && b > a);
  return js.slice(a, b);
}
const ctx = {el: (tag, attrs) => attrs, chip: (text) => text, SENTINEL_STATUSES: {}};
require('node:vm').runInNewContext(
  block('  function isClaude(', '  // rowKey ') +
  block('  function rowKey(', '  function accountLabel(') +
  block('  var SENTINEL_STATUSES', '  // rankCandidates mirrors') +
  block('  function statusChips(', '  function usageFreshness(') +
  block('  function menuButton(', '  function modelMeter('), ctx);
assert.equal(ctx.mythosAction, undefined, 'the Allow/Disallow for Mythos entry is removed');
assert.ok(!/mythos\/(allow|disallow)/.test(js), 'no control posts a Mythos mark');
for (const mythos of [false, true]) {
  const row = {provider: 'claude', number: 2, key: 'claude:2', mythos, mythosBy: 'catalog', switchable: true};
  assert.equal(ctx.statusChips(row).includes('Mythos'), mythos);
  row.provider = 'codex'; row.key = 'codex:2';
  assert.equal(ctx.statusChips(row).includes('Mythos'), false);
}
const unmarked = ctx.statusChips({provider: 'claude', number: 3, key: 'claude:3', switchable: true});
assert.equal(unmarked.includes('Mythos'), false);
`

func TestDashboardMythosControls(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	src, err := staticFS.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	app, script := filepath.Join(dir, "app.js"), filepath.Join(dir, "mythos.cjs")
	for path, body := range map[string][]byte{app: src, script: []byte(mythosScript)} {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command(node, script, app).CombinedOutput(); err != nil {
		t.Fatalf("Mythos controls: %v\n%s", err, out)
	}
}
