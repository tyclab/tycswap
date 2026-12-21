'use strict';

// Runs the embedded spend.js against a small fake DOM: it reads nothing
// before its tab opens or while the page is hidden, polls only while the
// first count runs, drops answers for a range no longer shown, and writes
// every server label as text, never as markup or a style.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const src = fs.readFileSync(process.argv[2], 'utf8');
const html = fs.readFileSync(process.argv[3], 'utf8');

class Node {
  constructor(tag, ns) {
    this.tagName = tag; this.namespaceURI = ns || null; this.childNodes = [];
    this.attrs = {}; this.listeners = {}; this.text = ''; this.parentNode = null; this.value = '';
  }
  get firstChild() { return this.childNodes[0] || null; }
  get style() { throw new Error('inline style used on <' + this.tagName + '>'); }
  set innerHTML(v) { throw new Error('innerHTML used'); }
  get textContent() { return this.tagName === '#text' ? this.text : this.childNodes.map(c => c.textContent).join(''); }
  set textContent(v) { this.childNodes = []; if (this.tagName === '#text') { this.text = String(v); } else if (v !== '') { this.appendChild(doc.createTextNode(v)); } }
  appendChild(c) { assert.ok(c instanceof Node, 'only nodes are appended'); c.parentNode = this; this.childNodes.push(c); return c; }
  insertBefore(c, ref) { const i = this.childNodes.indexOf(ref); c.parentNode = this; this.childNodes.splice(i < 0 ? this.childNodes.length : i, 0, c); return c; }
  removeChild(c) { this.childNodes.splice(this.childNodes.indexOf(c), 1); c.parentNode = null; return c; }
  setAttribute(k, v) {
    assert.ok(!/^on|^style$|^href$|^src$/i.test(k), 'attribute ' + k + ' set');
    this.attrs[k] = String(v);
  }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  removeAttribute(k) { delete this.attrs[k]; }
  addEventListener(name, fn) { (this.listeners[name] = this.listeners[name] || []).push(fn); }
  fire(name, ev) { (this.listeners[name] || []).forEach(fn => fn(Object.assign({ preventDefault() {} }, ev))); }
  focus() {}
  walk(fn) { fn(this); this.childNodes.forEach(c => c.walk(fn)); }
  find(pred) { let hit = null; this.walk(n => { if (!hit && pred(n)) { hit = n; } }); return hit; }
}

const ids = [...html.matchAll(/id="((?:pace|spend)-[a-z-]+)"/g)].map(m => m[1]);
let doc;
function fresh() {
  const byId = {};
  ids.forEach(id => { byId[id] = new Node('div'); });
  const docListeners = {};
  doc = {
    hidden: false,
    createElement: tag => new Node(tag),
    createElementNS: (ns, tag) => new Node(tag, ns),
    createTextNode: t => { const n = new Node('#text'); n.text = String(t); return n; },
    getElementById: id => byId[id] || null,
    addEventListener: (name, fn) => { (docListeners[name] = docListeners[name] || []).push(fn); },
    setHidden(h) { this.hidden = h; (docListeners.visibilitychange || []).forEach(fn => fn()); }
  };
  const gets = [], timers = [];
  let view = null, cleared = 0;
  const page = {
    get(url) {
      let resolve, reject;
      const p = new Promise((res, rej) => { resolve = res; reject = rej; });
      gets.push({ url, resolve, reject });
      return p;
    },
    register(v) { view = v; }
  };
  const ctx = {
    window: { tycswapSpendPage: page }, document: doc, Date, Math, Object, String, Number, JSON, isNaN, encodeURIComponent, parseInt,
    setTimeout(fn, ms) { timers.push({ fn, ms, live: true }); return timers.length; },
    clearTimeout(id) { if (timers[id - 1] && timers[id - 1].live) { timers[id - 1].live = false; cleared++; } }
  };
  vm.runInNewContext(src, ctx);
  assert.ok(view, 'spend.js registers its view');
  return {
    byId, gets, timers, page, get view() { return view; }, get cleared() { return cleared; },
    live: () => timers.filter(t => t.live),
    fireTimer() { const t = timers.filter(x => x.live)[0]; t.live = false; t.fn(); },
    text: id => byId[id].textContent
  };
}
const tick = () => new Promise(r => setImmediate(r));
const iso = ms => new Date(ms).toISOString();
const NOW = Date.now();

function spendBody(range, total, label) {
  const series = ['Opus', 'Fable', 'Mythos', 'Claude other', 'Codex', 'agy', 'Redacted', 'Unclassified'];
  const day = new Date(NOW).toISOString().slice(0, 10);
  return {
    schemaVersion: 1, range, asOf: iso(NOW), timezone: 'UTC +00:00', hasData: true, refreshing: false, ageSeconds: 30, series,
    kpis: { total, claude: total - 10, opus: total - 20, fable: 10, mythos: 0, codex: 10, codexAutoReview: 0, agy: 0, agyCompaction: 0, output: 5, redacted: 0, unclassified: 0, rangeDelta: { previous: 1, pct: 50 } },
    weeklySeries: [{ date: day, partial: true, total, bySeries: { Opus: total - 20, Fable: 10, Codex: 10 } }],
    dailySeries: [{ date: day, total, bySeries: { Opus: total - 20, Fable: 10, Codex: 10 } }],
    compositionByService: [{ service: 'claude', total: total - 10, input: 1, cacheWrite: 2, cacheRead: total - 18, output: 5 },
      { service: 'codex', total: 10, input: 4, cacheWrite: 0, cacheRead: 6, output: 0, cacheWriteUnreported: true }, { service: 'agy', total: 0, input: 0, cacheWrite: 0, cacheRead: 0, output: 0 }],
    weeklyProjectShare: { weekStart: day, total, segments: [{ label, tokens: total }] },
    projects: [{ label, tokens: total, sparkline: [total], byService: { claude: total } }],
    recentActivity: [{ label, service: 'claude', tokens: 9, lastAt: iso(NOW) }],
    biggestSessions: [{ service: 'claude', project: label, model: '<script>alert(2)</script>', tokens: total, subagentTokens: total, subagents: 2, lastAt: iso(NOW - 864e5) }],
    modelsByService: [{ service: 'claude', total: total - 10, models: [{ model: '<script>alert(2)</script>', series: 'Opus', tokens: total - 10 }] }],
    rateLimitHistory: { state: 'unavailable', windows: [] },
    coverage: { logicalRoots: [{ name: 'claude', present: true, files: 2 }], archiveConfigured: false, archivePresent: false, cacheWriteUnreported: ['codex'] }
  };
}
const cold = { schemaVersion: 1, range: '7d', hasData: false, refreshing: true, series: [], kpis: {}, coverage: {}, timezone: 'UTC +00:00' };
const paceBody = {
  schemaVersion: 1, asOf: iso(NOW), freshnessSeconds: 3600, providers: {
    claude: { state: 'ok', historicalLimits: { state: 'observed', since: iso(NOW - 864e5 * 9), meters: [{ label: 'weekly', cycles: 3, hits: 1 }] }, accounts: [{
      label: '#2', active: true, state: 'ok', windows: [{
        name: 'seven_day', label: '<img src=x onerror=alert(3)> weekly', durationS: 604800, pct: 50, resetsAt: iso(NOW + 864e5 * 2),
        observedAt: iso(NOW - 6e4), ageSeconds: 60, state: 'ok', curve: [{ t: iso(NOW - 36e5), pct: 40 }, { t: iso(NOW - 6e4), pct: 50 }],
        projection: { status: 'runs_dry', runsDryAt: iso(NOW + 5 * 36e5), slopePerHour: 10 }
      }, {
        name: 'five_hour', label: '5-hour', durationS: 18000, pct: null, resetsAt: iso(NOW - 6e4), observedAt: iso(NOW - 3e5),
        ageSeconds: 300, state: 'expired_reset', curve: [{ t: iso(NOW - 3e5), pct: 90 }], projection: { status: 'expired_reset' }
      }]
    }]
    },
    codex: { state: 'error', accounts: [], historicalLimits: { state: 'unavailable', meters: [] } },
    agy: { state: 'unavailable', accounts: [], historicalLimits: { state: 'unavailable', meters: [] } }
  }
};

function noMarkup(p) {
  Object.values(p.byId).forEach(root => root.walk(n => {
    assert.ok(!['script', 'img', 'iframe', 'object', 'style'].includes(n.tagName), '<' + n.tagName + '> created');
    Object.entries(n.attrs).forEach(([k, v]) => assert.ok(!/[<>]/.test(v) || k === 'aria-label', 'markup in ' + k + '=' + v));
  }));
}

(async () => {
  // Nothing is read before the tab opens; opening reads both routes once.
  let p = fresh();
  await tick();
  assert.equal(p.gets.length, 0, 'no request before the tab opens');
  p.view.enter();
  assert.deepEqual(p.gets.map(g => g.url), ['/api/spend?range=7d', '/api/spend/pace']);

  // The first count is still running: poll, one request at a time, backing off.
  p.gets[0].resolve(cold);
  p.gets[1].resolve(paceBody);
  await tick();
  assert.equal(p.live().length, 1);
  assert.equal(p.live()[0].ms, 1000);
  assert.match(p.text('spend-summary'), /Counting transcripts/);
  p.fireTimer();
  assert.equal(p.gets.length, 3, 'the poll reads the spend route only');
  assert.equal(p.gets[2].url, '/api/spend?range=7d');
  assert.equal(p.live().length, 0, 'no second poll while one is in flight');
  p.gets[2].resolve(cold);
  await tick();
  assert.equal(p.live()[0].ms, 2000);

  // Hidden: the poll stops and nothing is read until the page shows again.
  doc.setHidden(true);
  assert.equal(p.live().length, 0, 'hiding clears the poll');
  await tick();
  assert.equal(p.gets.length, 3);
  doc.setHidden(false);
  assert.equal(p.gets.length, 5, 'showing the page again reads both routes once');
  p.gets[3].resolve(spendBody('7d', 1000, 'tycswap'));
  p.gets[4].resolve(paceBody);
  await tick();
  assert.equal(p.live().length, 0, 'no poll once counted');
  assert.match(p.text('spend-summary'), /^1k tokens, up 50% on the previous 7 days/);

  // Hidden and shown again reads both routes once more, so the readings
  // shown are not the ones of before; nothing more follows.
  doc.setHidden(true);
  doc.setHidden(false);
  assert.equal(p.gets.length, 7, 'showing a settled tab again reads both routes');
  p.gets[5].resolve(spendBody('7d', 1000, 'tycswap'));
  p.gets[6].resolve(paceBody);
  await tick();
  assert.equal(p.live().length, 0);
  p.gets.splice(5, 2);

  // Leaving drops what is in flight; a closed tab reads nothing on show.
  p.view.leave();
  doc.setHidden(true);
  doc.setHidden(false);
  await tick();
  assert.equal(p.gets.length, 5, 'a closed tab reads nothing');

  // A range answer that arrives after another range was picked is dropped.
  p.view.enter();
  assert.equal(p.gets.length, 7);
  const seven = p.gets[5];
  const range = p.byId['spend-range'];
  const day = range.find(n => n.getAttribute && n.getAttribute('data-range') === '24h');
  day.fire('click');
  assert.equal(p.gets[7].url, '/api/spend?range=24h');
  assert.equal(day.getAttribute('aria-checked'), 'true');
  p.gets[7].resolve(spendBody('24h', 2000000, 'tycswap'));
  await tick();
  seven.resolve(spendBody('7d', 3000, 'stale'));
  p.gets[6].resolve(paceBody);
  await tick();
  assert.match(p.text('spend-summary'), /^2M tokens, up 50% on the previous 24 hours/);
  assert.ok(!p.text('spend-projects').includes('stale'), 'the stale range answer is not drawn');

  // Hostile labels arrive as text only, in HTML and in SVG.
  p.gets.length = 0;
  p.view.leave();
  p.view.enter();
  p.gets[0].resolve(spendBody('24h', 5000, '<img src=x onerror=alert(1)>'));
  p.gets[1].resolve(paceBody);
  await tick();
  noMarkup(p);
  assert.ok(p.text('spend-projects').includes('<img src=x onerror=alert(1)>'));
  assert.ok(p.text('pace-share').includes('<img src=x onerror=alert(1)>'));
  assert.ok(p.text('spend-models').includes('<script>alert(2)</script>'));
  const titles = [];
  p.byId['pace-share'].walk(n => { if (n.tagName === 'title') { titles.push(n.textContent); } });
  assert.ok(titles.some(t => t.startsWith('<img src=x onerror=alert(1)>')), 'SVG titles hold the label as text');

  // Pace: the soonest dry window leads, an expired reading is unknown, not 0%.
  assert.match(p.text('pace-hero'), /Claude #2 · <img src=x onerror=alert\(3\)> weekly runs dry/);
  const limits = p.text('spend-limits');
  assert.match(limits, /5-hour.*unknown/);
  assert.ok(!/5-hour0%/.test(limits));
  assert.match(limits, /quota caches of Codex could not be read/);
  assert.match(limits, /weekly reached 100% in 1 of 3 reset cycles/);
  assert.match(p.text('spend-composition'), /not reported/);
  // 1 of 4990 is shown as 0.02%, not rounded away to 0.0%.
  assert.match(p.text('spend-composition'), /0\.02%/);

  // An app without the routes says so instead of failing silently.
  p = fresh();
  p.view.enter();
  p.gets[0].reject(new Error('HTTP 404'));
  p.gets[1].reject(new Error('HTTP 404'));
  await tick();
  assert.match(p.text('spend-summary'), /Linux app only/);
  assert.match(p.text('pace-hero'), /Linux app only/);
  assert.equal(p.live().length, 0);

  // A warm count still updating is read again until it is done.
  p = fresh();
  p.view.enter();
  p.gets[0].resolve(Object.assign(spendBody('7d', 1000, 'tycswap'), { refreshing: true }));
  p.gets[1].resolve(paceBody);
  await tick();
  assert.match(p.text('spend-summary'), /updating/);
  assert.equal(p.live().length, 1, 'an updating count is read again');
  p.fireTimer();
  assert.equal(p.gets[2].url, '/api/spend?range=7d');
  p.gets[2].resolve(spendBody('7d', 1200, 'tycswap'));
  await tick();
  assert.equal(p.live().length, 0);
  assert.ok(!/updating/.test(p.text('spend-summary')));

  // A range whose answer failed shows no figures of the range before.
  const r24 = p.byId['spend-range'].find(n => n.getAttribute && n.getAttribute('data-range') === '24h');
  r24.fire('click');
  p.gets[3].reject(new Error('HTTP 500'));
  await tick();
  assert.match(p.text('spend-summary'), /could not be read/);
  ['spend-kpis', 'spend-projects', 'spend-daily', 'spend-weekly', 'spend-models', 'spend-sessions'].forEach(id => {
    assert.equal(p.text(id), '', id + ' still shows the 7-day figures under 24 hours');
  });

  // Reads that failed in the last count: say so, and read again on request.
  p = fresh();
  p.view.enter();
  p.gets[0].resolve(Object.assign(spendBody('7d', 1000, 'tycswap'), { state: 'incomplete' }));
  p.gets[1].resolve(paceBody);
  await tick();
  assert.match(p.text('spend-summary'), /could not all be read/);
  const retry = p.byId['spend-summary'].find(n => n.tagName === 'button');
  assert.ok(retry, 'a retry button');
  retry.fire('click');
  assert.equal(p.gets[2].url, '/api/spend?range=7d&rescan=1');
  p.gets[2].resolve(Object.assign(spendBody('7d', 1000, 'tycswap'), { state: 'incomplete', refreshing: true }));
  await tick();
  assert.equal(p.live().length, 1, 'the new count is followed');

  // Mythos keeps its own row in a service's models however small.
  p = fresh();
  p.view.enter();
  const many = spendBody('7d', 100000, 'tycswap');
  many.modelsByService = [{ service: 'claude', total: 100000, models: [
    { model: 'claude-opus-5-5', series: 'Opus', tokens: 60000 }, { model: 'claude-fable-5-1', series: 'Fable', tokens: 30000 },
    { model: 'claude-sonnet-5', series: 'Claude other', tokens: 5000 }, { model: 'claude-haiku-5', series: 'Claude other', tokens: 4000 },
    { model: 'claude-other-x', series: 'Claude other', tokens: 900 }, { model: 'claude-mythos-1', series: 'Mythos', tokens: 100 }] }];
  many.rateLimitHistory = { state: 'observed', windows: [{ label: '5-hour', limit: 'codex-spark', windowMinutes: 300, cycles: 2, hits: 1 }] };
  // Times are the server's: +05:30 here, whatever the browser's zone.
  const when = Date.UTC(2026, 0, 5, 3, 0, 0);
  many.zone = [{ from: 0, offset: 19800 }];
  many.biggestSessions[0].lastAt = iso(when);
  p.gets[0].resolve(many);
  p.gets[1].resolve(Object.assign({}, paceBody, { zone: [{ from: 0, offset: 19800 }] }));
  await tick();
  assert.match(p.text('spend-models'), /claude-mythos-1/);
  assert.match(p.text('spend-limits'), /5-hour window.*codex-spark|codex-spark.*5-hour/);
  assert.match(p.text('spend-sessions'), /~08:30/);

  // Opened while hidden: the first read waits for the page to show.
  p = fresh();
  doc.setHidden(true);
  p.view.enter();
  assert.equal(p.gets.length, 0);
  doc.setHidden(false);
  assert.equal(p.gets.length, 2);
  console.log('spend.js: reads only while open and visible, drops stale ranges, writes labels as text');
})().catch(e => { console.error(e); process.exit(1); });
