'use strict';
// Runs two of app.js's guards as the page runs them: el() never sets an unsafe
// attribute, and a stream whose tokens died stops for good and says so.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const js = fs.readFileSync(process.argv[2], 'utf8');

class Node {
  constructor(tag) { this.tagName = tag; this.attrs = {}; this.children = []; this.textContent = ''; this.className = ''; }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  appendChild(c) { this.children.push(c); return c; }
}
const document = {createElement: tag => new Node(tag), createTextNode: text => ({text})};
function load(ctx, start, end) {
  const a = js.indexOf(start), b = js.indexOf(end, a);
  assert.ok(a >= 0 && b > a, start);
  vm.runInNewContext(js.slice(a, b), ctx);
  return ctx;
}

if (process.argv[3] === 'el') {
  const ctx = load({document, Object, String}, '  var UNSAFE_ATTR', '  function clear(');
  const attrs = {title: 'kept', 'data-key': 'kept', text: 'body'};
  for (const k of ['href', 'HREF', 'src', 'srcdoc', 'style', 'onclick', 'OnMouseOver', 'formaction', 'action', 'xlink:href']) attrs[k] = 'javascript:alert(1)';
  const e = ctx.el('a', attrs);
  assert.deepEqual(e.attrs, {title: 'kept', 'data-key': 'kept'});
  assert.equal(e.textContent, 'body');
} else if (process.argv[3] === 'dead-session') {
  // status: what /api/state answers once the stream has closed.
  async function run(status) {
    const streams = [], fetched = [], toasts = [], removed = [], conn = [];
    class EventSource {
      constructor(url) { this.url = url; this.readyState = 0; this.listeners = {}; this.closed = false; streams.push(this); }
      addEventListener(k, f) { (this.listeners[k] ||= []).push(f); }
      close() { this.closed = true; }
    }
    const text = new Node('span');
    const ctx = load({
      window: {EventSource}, EventSource, CSRF: 'tok', NAME: 'tycswap', showTokenStatus: true, encodeURIComponent, JSON,
      $: id => (id === 'conn-text' ? text : new Node('span')), setConn: s => conn.push(s), toast: m => toasts.push(m), render() {},
      sessionStorage: {removeItem: k => removed.push(k)}, setTimeout: f => f(), setInterval() {},
      fetch: (url, opts) => { fetched.push([url, opts.headers['X-CSRF-Token']]); return Promise.resolve({status}); },
    }, '  var es = null;', '  if (!CSRF) {');
    ctx.subscribe();
    assert.equal(streams[0].url, '/api/events?csrf=tok&tokenStatus=1');
    streams[0].readyState = 2;
    for (const f of streams[0].listeners.error) f({});
    await new Promise(r => setImmediate(r));
    assert.deepEqual(fetched, [['/api/state', 'tok']]);
    assert.ok(streams[0].closed, 'the refused stream stays open');
    return {ctx, streams, toasts, removed, conn, text};
  }
  (async () => {
    const dead = await run(401);
    assert.equal(dead.streams.length, 1, 'a dead session opened another stream');
    assert.deepEqual(dead.removed, ['csrf']);
    assert.equal(dead.conn.at(-1), 'off');
    assert.equal(dead.text.textContent, 'session ended');
    assert.match(dead.toasts.join('\n'), /session has ended/);
    dead.ctx.resubscribe();
    assert.equal(dead.streams.length, 1, 'a dead session resubscribed');
    const down = await run(503);
    assert.equal(down.streams.length, 2, 'a server that is only down is not retried');
    assert.deepEqual([down.removed, down.toasts, down.text.textContent], [[], [], '']);
  })().catch(e => { console.error(e); process.exitCode = 1; });
} else {
  throw new Error('mode: el or dead-session');
}
