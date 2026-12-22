'use strict';
// Runs the production Auto tab and Settings rows over a small DOM: the one switch, the heading's on/off and who checks, Counting now
// with no autoswitch.model warning, and every name a tile or toast
// shows taken from the registry labels the Go test passes in.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const js = fs.readFileSync(process.argv[2], 'utf8');
const registry = JSON.parse(process.argv[3]); // [{key, label}] from settings.SettingSpecs
const document = {activeElement: null, hidden: false};
class Node {
  constructor(tag) { this.tagName = tag.toUpperCase(); this.children = []; this.attrs = {}; this.events = {}; this.style = {}; this.className = ''; this.hidden = false; this.disabled = false; this.checked = false; this._text = ''; this.title = '';
    this.classList = {add: c => { this.className = (this.className + ' ' + c).trim(); }, contains: c => this.className.split(' ').includes(c), toggle() {}}; }
  appendChild(n) { if (n.parentNode) n.parentNode.removeChild(n); this.children.push(n); n.parentNode = this; return n; }
  removeChild(n) { this.children.splice(this.children.indexOf(n), 1); n.parentNode = null; }
  get firstChild() { return this.children[0] || null; }
  get textContent() { return this._text + this.children.map(c => c.textContent).join(''); }
  set textContent(v) { this.children = []; this._text = String(v); }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  removeAttribute(k) { delete this.attrs[k]; }
  addEventListener(k, fn) { (this.events[k] ||= []).push(fn); }
  emit(k) { for (let n = this; n; n = n.parentNode) for (const f of n.events[k] || []) f.call(n, {target: this, key: k, preventDefault() {}}); }
  click() { if (!this.disabled) this.emit('click'); }
  cloneNode() { const c = new Node(this.tagName); c._text = this.textContent; c.className = this.className; return c; }
  contains(n) { return this === n || this.children.some(c => c.contains(n)); }
  all() { return this.children.flatMap(c => [c, ...c.all()]); }
}
document.createElement = tag => new Node(tag);
document.createTextNode = text => Object.assign(new Node('#text'), {_text: String(text)});
document.body = new Node('body'); document.activeElement = document.body;
const ids = {};
for (const id of ['auto-badge', 'auto-body', 'auto-state', 'auto-counting', 'quarantine-body', 'quarantine-section',
  'nextbest-list', 'nextbest-sub', 'nextbest-empty', 'nextbest-tbl', 'badge-auto', 'settings-grid', 'settings-empty', 'settings-sub', 'toasts', 'conn-age', 'summary-tiles']) { ids[id] = new Node('div'); }
const switchLabel = new Node('label');
ids['auto-switch'] = switchLabel.appendChild(new Node('input'));
// The same switch in the Dashboard tab's Accounts card head.
ids['dash-auto-switch'] = new Node('label').appendChild(new Node('input'));
const toasts = [], requests = [];
let gate = null, fail = false; // a request held in flight, a request refused
const ctx = {document, console, Promise, setTimeout, Math, Date, JSON, Object, Array, String, Number, isNaN, parseFloat, parseInt, encodeURIComponent,
  state: null, minimumStateSequence: 0, lastStateAt: 0, $: id => ids[id], NAME: 'tycswap', CSRF: 'test', showTokenStatus: false,
  fetch: (url, opts) => {
    requests.push([opts.method, url]);
    const res = fail ? {ok: false, status: 500, text: () => Promise.resolve('{"error":"settings locked"}')} : {ok: true, status: 200, text: () => Promise.resolve('{"ok":true}')};
    return (gate || Promise.resolve()).then(() => res);
  }};
function block(start, end) { const a = js.indexOf(start), b = js.indexOf(end, a); assert.ok(a >= 0 && b > a, start); vm.runInNewContext(js.slice(a, b), ctx); }
block('  var UNSAFE_ATTR', '  // ---- tabs');
ctx.toast = (msg, kind) => toasts.push([msg, kind]);
block('  // ---- shared derivations', '  // ---- header + summary');
block('  // fallbackNotices:', '  // renderActiveStrip:');
block('  // ---- auto: render', '  // ---- settings (shared row renderer)');
block('  // ---- settings (shared row renderer)', '  // ---- guarded section rendering');

block('  function renderSummary(', '  // ---- accounts ----');
const text = node => node.textContent;
const nextBest = () => ids['nextbest-list'].children.map(r => [r.children[0], r.all().find(n => n.className === 'slot-chip'), r.children[r.children.length - 1]].map(text).join(' '));
// A test of the server hands in its state document and reads what the page says of it.
if (process.argv[4] === '--page') {
  const st = JSON.parse(fs.readFileSync(0, 'utf8'));
  ctx.state = st; ctx.renderAuto(st); ctx.renderSummary(st);
  const line = ids['auto-body'].all().find(n => n.attrs.id === 'auto-fable');
  process.stdout.write(JSON.stringify({
    best: /Best candidate(#\d+|—)/.exec(text(ids['summary-tiles']))[1],
    nextBest: nextBest(),
    accounts: ctx.displayAccounts(st, {key: 'best', direction: 1}).map(a => String(a.number)),
    fable: line ? text(line) : ''}));
  process.exit(0);
}
const label = key => registry.find(r => r.key === key).label;
const settings = registry.map(r => ({key: r.key, label: r.label, kind: 'float', value: 90, default: 90, isDefault: true}));
const owner = 'flakelab-tycswap-autoswitch.timer';
function auto(mode, on, hosted) {
  const counting = {mode, models: [], sessions: [], unservable: [], reserved: [], caption: 'counting 5h + 7d (' + mode + ')'};
  return {available: true, running: on, hosted, owner: hosted ? '' : owner, lastTickAt: Date.now() / 1000 - 120, settings: {'autoswitch.intervalSeconds': 60},
    counting, quarantine: {}, codex: {enabled: true, running: on, threshold: 97, lastTick: null}};
}
const words = () => [ids['auto-badge'], ids['auto-state'], ids['auto-counting'], ids['auto-body']].map(text).join(' ');

// Rows 1 and 7: on/off in both modes and the caption for the two counting
// modes; no line names the removed autoswitch.model.
const want = {
  'owner on': ['on', 'checked by ' + owner + ', last check 2m ago'],
  'owner off': ['off', 'not checked while off, last check 2m ago'],
  'hosted on': ['on', 'checked every 60 s by this dashboard'],
  'hosted off': ['off', 'not checked while off'],
};
for (const mode of ['sessions', 'hosted']) {
  for (const [name, [chipText, line]] of Object.entries(want)) {
    const st = {accounts: [], settings, auto: auto(mode, name.endsWith(' on'), name.startsWith('hosted'))};
    ctx.state = st;
    ctx.renderAuto(st);
    ctx.renderAutoBadge(st);
    assert.equal(text(ids['auto-badge']), chipText, name);
    assert.equal(text(ids['auto-state']), line, name);
    assert.equal(text(ids['badge-auto']), chipText, name + ': the tab badge follows the heading');
    assert.ok(ids['badge-auto'].title.endsWith(line), name + ': badge title ' + ids['badge-auto'].title);
    assert.equal(ids['auto-switch'].checked, name.endsWith(' on'), name + ': the switch follows the state');
    assert.equal(ids['dash-auto-switch'].checked, name.endsWith(' on'), name + ': the Dashboard tab switch follows the state');
    assert.ok(!ids['auto-switch'].parentNode.hidden && !ids['dash-auto-switch'].parentNode.hidden, name + ': both switches show');
    assert.equal(text(ids['auto-counting']), 'Counting now: 5h + 7d (' + mode + ')', mode + ': the label says counting once');
    assert.doesNotMatch(words(), /autoswitch\.model|session following is off/, mode + ': ' + words());
    if (name.startsWith('owner')) { assert.doesNotMatch(words(), /engine|running/i, name + ': ' + words()); }
  }
}

// Row 10: the tiles carry the registry's names.
const tiles = ids['auto-body'].all().filter(n => n.className === 'tile-label').map(text);
assert.deepEqual(tiles, ['autoswitch.fiveHourThreshold', 'autoswitch.sevenDayThreshold', 'autoswitch.modelThreshold', 'autoswitch.strategy', 'autoswitch.codexEnabled'].map(label));
const codexSub = ids['auto-body'].all().filter(n => n.className === 'tile-sub').map(text).pop();
assert.ok(codexSub.startsWith(label('autoswitch.codexThreshold') + ' 97%'), codexSub);

// An account whose default login has ended is no next pick: the list names the
// sign-in and ranks it last, and the tile and the list agree.
const candidate = (number, pct, ended) => ({number, email: 'acct' + number + '@example.com', rotationEligible: true, usageStatus: 'ok',
  usage: {sevenDay: {pct}, fiveHour: {pct}}, logins: {default: {status: ended ? 'sign in again' : 'ok', rejected: false, ended}}});
for (const strategy of ['best', 'soonest-reset']) for (const [ended, order, tile] of [
  [[false, false], ['#2', '#3'], '#2'], [[true, false], ['#3', '#2'], '#3'], [[true, true], ['#2', '#3'], '—']]) {
  const accounts = [candidate(2, 1, ended[0]), candidate(3, 40, ended[1])];
  const st = {accounts, settings: settings.map(s => s.key === 'autoswitch.strategy' ? {...s, value: strategy} : s), auto: auto('sessions', false, false)};
  ctx.state = st; ctx.renderAuto(st); ctx.renderSummary(st);
  const rows = ids['nextbest-list'].children;
  assert.deepEqual(rows.map(r => r.all().find(n => n.className === 'slot-chip').textContent), order, strategy + ' ' + ended);
  rows.forEach((row, i) => {
    const say = text(row.children[row.children.length - 1]);
    const dead = accounts.find(a => '#' + a.number === order[i]).logins.default.ended;
    assert.equal(say, dead ? 'default login: sign in again' : i === 0 ? 'next pick' : 'eligible', strategy + ' ' + ended);
  });
  assert.ok(text(ids['summary-tiles']).includes('Best candidate' + tile), strategy + ' ' + ended + ': ' + text(ids['summary-tiles']));
}
// Also where its usage could not be read; one that has not ended keeps the
// words of its usage status.
for (const [status, words] of [['token_expired', 'token expired'], ['no_credentials', 'no credentials']]) for (const ended of [true, false]) {
  ctx.renderAuto({accounts: [{...candidate(2, 1, ended), usageStatus: status}, candidate(3, 40, false)], settings, auto: auto('sessions', false, false)});
  const row = ids['nextbest-list'].children[1];
  assert.equal(text(row.children[row.children.length - 1]), ended ? 'default login: sign in again' : words, status + ' ' + ended);
}

// An account with room that the engine's order leaves out follows the
// candidates without a rank and a label; a blocked one keeps its rank and words.
// Without an order from the server the page ranks by itself.
const blocked = from => ['#6 quarantined (invalid_grant)', '#7 default login: sign in again', '#8 usage unknown'].map((row, i) => (from + i) + ' ' + row);
for (const [ranking, want, tile] of [
  [['3', '4'], ['1 #3 next pick', '2 #4 at threshold', '— #2 —', '3 #5 at limit', ...blocked(4)], '#3'],
  [['4', '3'], ['1 #4 at threshold', '2 #3 eligible', '— #2 —', '3 #5 at limit', ...blocked(4)], '#4'],
  [['3'], ['1 #3 next pick', '— #2 —', '— #4 —', '2 #5 at limit', ...blocked(3)], '#3'],
  [[], ['— #2 —', '— #3 —', '— #4 —', '1 #5 at limit', ...blocked(2)], '—'],
  [['2', '3', '4'], ['1 #2 next pick', '2 #3 eligible', '3 #4 at threshold', '4 #5 at limit', ...blocked(5)], '#2'],
  [undefined, ['1 #2 next pick', '2 #3 eligible', '3 #4 at threshold', '4 #5 at limit', ...blocked(5)], '#2']]) {
  const st = {accounts: [candidate(2, 1, false), candidate(3, 40, false), candidate(4, 98, false), candidate(5, 100, false),
    candidate(6, 1, false), candidate(7, 1, true), {...candidate(8, 1, false), usage: null}], settings,
    auto: {...auto('sessions', true, false), quarantine: {6: {reason: 'invalid_grant'}}, ranking}};
  ctx.state = st; ctx.renderAuto(st); ctx.renderSummary(st);
  assert.deepEqual(nextBest(), want, String(ranking));
  assert.ok(text(ids['summary-tiles']).includes('Best candidate' + tile), ranking + ': ' + text(ids['summary-tiles']));
  for (const row of ids['nextbest-list'].children) {
    const dash = row.children[row.children.length - 1].children[0];
    assert.equal(/would not take this account/.test(dash.title || dash.attrs.title), text(dash) === '—', 'the dash says why');
  }
}

(async () => {
  // Row 2: the one switch posts what Start and Stop did, and says so in the
  // registry's name.
  const toggle = ids['auto-switch'];
  toggle.checked = true; toggle.emit('change');
  await new Promise(r => setTimeout(r, 0));
  toggle.checked = false; toggle.emit('change');
  await new Promise(r => setTimeout(r, 0));
  assert.deepEqual(requests.splice(0), [['POST', '/api/auto/start'], ['POST', '/api/auto/stop']]);
  assert.deepEqual(toasts.splice(0).map(t => t[0]), [label('autoswitch.enabled') + ' on.', label('autoswitch.enabled') + ' off.']);

  // The Dashboard tab's switch is the same setting: the same two requests,
  // both switches show the change and are locked while it is in flight (a
  // state document then leaves them alone), and a refused change puts both
  // back.
  const dash = ids['dash-auto-switch'];
  const offState = {accounts: [], settings, auto: auto('sessions', false, false)};
  ctx.state = offState; ctx.renderAuto(offState);
  let release; gate = new Promise(r => { release = r; });
  dash.checked = true; dash.emit('change');
  assert.ok(toggle.checked && toggle.disabled && dash.disabled, 'both switches on and locked while the change is in flight');
  ctx.renderAuto(offState);
  assert.ok(toggle.checked && dash.checked, 'a state document during the change leaves the locked switches alone');
  release(); gate = null;
  await new Promise(r => setTimeout(r, 0));
  assert.ok(!toggle.disabled && !dash.disabled && toggle.checked && dash.checked, 'both unlocked and on after the change');
  fail = true;
  dash.checked = false; dash.emit('change');
  await new Promise(r => setTimeout(r, 0));
  fail = false;
  assert.ok(toggle.checked && dash.checked && !toggle.disabled && !dash.disabled, 'a refused change puts both back');
  assert.deepEqual(requests.splice(0), [['POST', '/api/auto/start'], ['POST', '/api/auto/stop']]);
  assert.deepEqual(toasts.splice(0).map(t => t[0]), [label('autoswitch.enabled') + ' on.', 'settings locked']);
  const none = {accounts: [], settings};
  ctx.state = none; ctx.renderAuto(none);
  assert.ok(toggle.parentNode.hidden && dash.parentNode.hidden, 'without auto-switch both switches hide');

  // Row 10: a Save and a Reset toast name the setting as the registry does.
  ctx.renderSettings({settings});
  const buttons = ids['settings-grid'].all().filter(n => n.tagName === 'BUTTON');
  for (const b of buttons) { b.click(); }
  await new Promise(r => setTimeout(r, 0));
  const named = toasts.map(t => t[0]);
  for (const r of registry) {
    assert.ok(named.includes('Save ' + r.label + ' done.'), 'save toast for ' + r.key + ': ' + named.join(' | '));
  }
  const rows = ids['settings-grid'].all().filter(n => n.className === 'label').map(text);
  assert.deepEqual(rows, registry.map(r => r.label), 'each row carries the registry name');
  console.log('auto tab: one switch, heading, counting and registry names passed');
})().catch(e => { console.error(e); process.exitCode = 1; });
