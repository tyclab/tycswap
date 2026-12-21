//go:build linux

package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const startLoginScript = `'use strict';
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
assert.equal(typeof ctx.startLoginAction, 'undefined', 'the row has no start-login toggle');
assert.ok(!js.includes('/start-login/'), 'nothing posts a start-login mark');
for (const startLogin of [false, true]) {
  const row = {provider: 'claude', number: 2, key: 'claude:2', startLogin, switchable: true};
  assert.equal(ctx.statusChips(row).includes('start login'), startLogin);
  row.provider = 'codex'; row.key = 'codex:2';
  assert.equal(ctx.statusChips(row).includes('start login'), false);
}
`

// A start login still shows as a chip; the dashboard has no toggle for it
// (tycswap start --allow|--disallow sets it).
func TestDashboardStartLoginChipWithoutAToggle(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	src, err := staticFS.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	app, script := filepath.Join(dir, "app.js"), filepath.Join(dir, "startlogin.cjs")
	for path, body := range map[string][]byte{app: src, script: []byte(startLoginScript)} {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command(node, script, app).CombinedOutput(); err != nil {
		t.Fatalf("start login controls: %v\n%s", err, out)
	}
}
