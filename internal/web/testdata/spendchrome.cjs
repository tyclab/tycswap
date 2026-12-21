'use strict';

// Runs app.js's toast and Spend & Pace bridge against a fake DOM: while the
// view is open no notification shows, also one raised after it opened (a
// switch result names the account), and closing it shows them again.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const js = fs.readFileSync(process.argv[2], 'utf8');
function block(from, to) {
  const a = js.indexOf(from), b = js.indexOf(to, a);
  assert.ok(a >= 0 && b > a, from + ' block exists');
  return js.slice(a, b);
}
const toastSrc = block('  function toast(msg, kind) {', '  function setConn(');
const bridge = block('  // ---- Spend & Pace bridge', '  // ---- data flow');

function node(id) {
  return { id, hidden: false, children: [], parentNode: null, attrs: {},
    appendChild(c) { c.parentNode = this; this.children.push(c); return c; },
    removeChild(c) { this.children.splice(this.children.indexOf(c), 1); c.parentNode = null; },
    removeAttribute(k) { delete this.attrs[k]; }, get firstChild() { return this.children[0] || null; } };
}
const byId = { toasts: node('toasts'), 'hdr-acct': node('hdr-acct') };
const ctx = {
  window: {}, state: null, spendOpen: false, spendView: null, timers: [],
  $: id => byId[id] || null,
  el: (tag, attrs) => Object.assign(node(tag), { text: attrs.text, className: attrs.class }),
  clear: n => { n.children = []; },
  setTimeout(fn) { ctx.timers.push(fn); },
  api() {}, renderActiveStrip() {}, renderOnboarding() {}
};
vm.createContext(ctx);
vm.runInContext(toastSrc + bridge + '\nthis.toast = toast; this.setSpendOpen = setSpendOpen;', ctx);
const visible = () => byId.toasts.hidden ? [] : byId.toasts.children.map(c => c.text);

ctx.toast('Switched to bob@example.com.', 'ok');
assert.deepEqual(visible(), ['Switched to bob@example.com.']);
ctx.setSpendOpen(true);
assert.deepEqual(visible(), [], 'a toast stays visible over Spend & Pace');
ctx.toast('Switched to carol@example.com.', 'ok');
assert.deepEqual(visible(), [], 'a toast raised while Spend & Pace is open shows');
ctx.setSpendOpen(false);
assert.deepEqual(visible(), ['Switched to bob@example.com.', 'Switched to carol@example.com.']);
console.log('no notification shows while Spend & Pace is open');
