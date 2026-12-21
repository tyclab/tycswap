//go:build linux

package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A mutation's message comes back inside result; the toast says it, not
// "<label> done.".
const runToastScript = `'use strict';
const assert = require('node:assert/strict');
const js = require('node:fs').readFileSync(process.argv[2], 'utf8');
const a = js.indexOf('  function run(btn, label, promise, successMessage) {'), b = js.indexOf('  // ---- components', a);
assert.ok(a >= 0 && b > a);
const said = [];
const ctx = {toast: (text, tone) => said.push([text, tone])};
require('node:vm').runInNewContext(js.slice(a, b), ctx);
(async () => {
  const moved = 'Mythos login: Account-3 (x@example.com). Moved 2 linked sessions.';
  await ctx.run(null, 'Use for Mythos', Promise.resolve({ok: true, result: {message: moved, movedSessions: 2}, stateSequence: 1}));
  await ctx.run(null, 'Save', Promise.resolve({ok: true, message: 'Saved.'}));
  await ctx.run(null, 'Enable', Promise.resolve({ok: true, result: {number: 3}}));
  await ctx.run(null, 'Switch', Promise.resolve({ok: true, result: {message: 'Switched to Account-3 (x@example.com)'}}), 'Given.');
  await ctx.run(null, 'Remove', Promise.reject(new Error('refused')));
  assert.deepEqual(said, [[moved, 'ok'], ['Saved.', 'ok'], ['Enable done.', 'ok'], ['Given.', 'ok'], ['refused', undefined]]);
})().catch((err) => { console.error(err); process.exit(1); });
`

func TestRunToastsTheMutationsMessage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	src, err := staticFS.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	app, script := filepath.Join(dir, "app.js"), filepath.Join(dir, "runtoast.cjs")
	for path, body := range map[string][]byte{app: src, script: []byte(runToastScript)} {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command(node, script, app).CombinedOutput(); err != nil {
		t.Fatalf("toast: %v\n%s", err, out)
	}
}
