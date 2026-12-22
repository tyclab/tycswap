'use strict';
// Runs the production header strip, account table and Auto tab over a small
// DOM: with a Fable store every Fable element is there, and
// Use for Fable posts the store's switch; without one there is none.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const js = fs.readFileSync(process.argv[2], 'utf8');
const document = {activeElement: null, hidden: false, listeners: {}};
class Node {
  constructor(tag) { this.tagName = tag.toUpperCase(); this.children = []; this.attrs = {}; this.events = {}; this.style = {}; this.className = ''; this.hidden = false; this.disabled = false; this.checked = false; this._text = ''; this.title = '';
    this.classList = {add: c => { this.className = (this.className + ' ' + c).trim(); }, contains: c => this.className.split(' ').includes(c), toggle() {}, remove() {}}; }
  appendChild(n) { if (n.parentNode) n.parentNode.removeChild(n); this.children.push(n); n.parentNode = this; return n; }
  removeChild(n) { this.children.splice(this.children.indexOf(n), 1); n.parentNode = null; }
  get firstChild() { return this.children[0] || null; }
  get textContent() { return this._text + this.children.map(c => c.textContent).join(''); }
  set textContent(v) { this.children = []; this._text = String(v); }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  removeAttribute(k) { delete this.attrs[k]; }
  addEventListener(k, fn) { (this.events[k] ||= []).push(fn); }
  click() { if (this.disabled) return; const ev = {target: this, preventDefault() {}}; for (const f of document.listeners.click || []) f(ev); }
  closest(sel) { for (let n = this; n; n = n.parentNode) { if (n.tagName === 'BUTTON' && sel.split(',').some(s => n.getAttribute(s.trim().match(/\[(.+)\]/)[1]) !== null)) return n; } return null; }
  cloneNode() { const c = new Node(this.tagName); c._text = this.textContent; c.className = this.className; return c; }
  all() { return this.children.flatMap(c => [c, ...c.all()]); }
}
document.createElement = tag => new Node(tag);
document.createTextNode = text => Object.assign(new Node('#text'), {_text: String(text)});
document.addEventListener = (k, fn) => { (document.listeners[k] ||= []).push(fn); };
document.querySelector = () => null;
document.querySelectorAll = () => [];
const ids = {};
for (const id of ['hdr-acct', 'accounts-body', 'accounts-empty', 'add-callout', 'add-callout-email', 'add-hint', 'accounts-tbl', 'add-current-codex', 'accounts-sub',
  'auto-badge', 'auto-body', 'auto-state', 'auto-counting', 'quarantine-body', 'quarantine-section', 'nextbest-list', 'nextbest-sub', 'nextbest-empty', 'nextbest-tbl', 'toasts',
  'sess-filter', 'sess-status', 'sess-sort']) { ids[id] = new Node('div'); }
ids['auto-switch'] = new Node('label').appendChild(new Node('input'));
const requests = [];
const ctx = {document, console, Promise, setTimeout, Math, Date, JSON, Object, Array, String, Number, isNaN, parseFloat, parseInt, encodeURIComponent, URL,
  state: null, minimumStateSequence: 0, lastStateAt: 0, inflight: {}, accountOrder: {key: 'number', direction: 1}, $: id => ids[id], NAME: 'tycswap', CSRF: 'test', showTokenStatus: false,
  closeMenus() {}, toast() {},
  fetch: (url, opts) => { requests.push([opts.method, url]); return Promise.resolve({ok: true, status: 200, text: () => Promise.resolve('{"ok":true}')}); }};
function block(start, end, head = '') { const a = js.indexOf(start), b = js.indexOf(end, a); assert.ok(a >= 0 && b > a, start); vm.runInNewContext(head + js.slice(a, b), ctx); }
block('  var UNSAFE_ATTR', '  function toast(');
block('  function api(', '  // ---- tabs');
block('  // ---- shared derivations', '  // ---- header + summary');
block('  // fallbackNotices:', '  function renderSummary(');
block('  // ---- accounts', '  // ---- sessions');
block('  // ---- sessions', '  // ---- auto: render');
block('  // ---- auto: render', '  // The Auto-switch switch:');
block('  function codexRestartNote(', '  function showUpdates(');
block("    var btn = ev.target.closest ? ev.target.closest('button[data-post], button[data-action]')", "  $('token-status-toggle')", "  document.addEventListener('click', function (ev) {\n");

const usage = {sevenDay: {pct: 40, resetsAt: new Date(Date.now() + 86400000).toISOString()}, scoped: [{name: 'Fable', pct: 20}]};
const row = (n, extra) => Object.assign({number: n, key: 'claude:' + n, provider: 'claude', email: 'acct' + n + '@example.com', kind: 'oauth',
  switchable: true, rotationEligible: true, usageStatus: 'ok', usage}, extra);
const auto = {available: true, running: true, owner: 'timer', lastTickAt: Date.now() / 1000, settings: {}, quarantine: {},
  counting: {mode: 'sessions', models: [], sessions: [], unservable: [], reserved: [], caption: 'counting 5h + 7d'}};
// logins is a row's three logins as the server sends them.
const logins = (fable, extra) => Object.assign({default: {status: 'ok'}, fable: {status: fable}, mythos: {status: 'not applicable'}}, extra);
function fableState() {
  return {
    activeNumber: 1, settings: [],
    accounts: [row(1, {isActive: true, logins: logins('none', {default: {status: 'in use'}})}), row(2, {fableLogin: {live: true, status: 'ok'}, logins: logins('in use')}),
      row(3, {fableLogin: {live: false, status: 'ok'}, logins: logins('ok')}),
      row(4, {fableLogin: {live: false, status: 'sign in again'}, logins: logins('sign in again')}), row(5, {logins: logins('none')})],
    fable: {state: 'on', number: 2, email: 'acct2@example.com', storeDir: '/x/fable/store', source: 'backup'},
    auto: Object.assign({}, auto, {fable: {lastTickAt: null, caption: 'Counting 5h + 7d + Fable', ranking: ['3'], quarantine: {}}}),
  };
}
function plainState() {
  const st = fableState();
  delete st.fable; delete st.auto.fable;
  st.accounts.forEach(a => { delete a.fableLogin; a.logins.fable = {status: 'not applicable'}; });
  return st;
}
const text = n => n.textContent;
const rowOf = n => ids['accounts-body'].children.find(tr => tr.getAttribute('data-key') === 'claude:' + n);
const titleOf = e => e.getAttribute('title') || e.title;
const chips = n => rowOf(n).all().filter(e => e.className.startsWith('chip')).map(e => [text(e), e.className, titleOf(e)]);
const buttons = n => rowOf(n).all().filter(e => e.tagName === 'BUTTON' && e.getAttribute('data-label') === 'Use for Fable');
function render(st) {
  ctx.state = st;
  ids['hdr-acct'].removeAttribute('data-sig');
  ctx.renderActiveStrip(st); ctx.renderAccounts(st); ctx.renderAuto(st);
}

if (process.argv[3] === 'share') {
  // What an account keeps for Fable and Mythos: a chip whose
  // title has the numbers, a mark on the week bar where other models stop;
  // nothing without a reserve, nor on a Codex row. No no-start toggle and
  // no model editor.
  const st = plainState();
  st.accounts[0].opusShare = {reserve: 45, free: 25, over: false, weekPct: 30, window: 'Fable', windowPct: 10};
  st.accounts[1].opusShare = {reserve: 45, free: 0, over: true, weekPct: 62, window: 'Fable', windowPct: 10};
  st.accounts.push(row(6, {key: 'codex:6', provider: 'codex', opusShare: st.accounts[1].opusShare}));
  st.accounts[2].models = ['opus'];
  st.accounts[2].noStart = true;
  render(st);
  const shareChips = n => chips(n).filter(c => /Opus share|for Fable$/.test(c[0]));
  assert.deepEqual(shareChips(1), [['keeps 45% for Fable', 'chip chip-outline', '45% of the week kept for Fable and Mythos (week 30%, Fable window 10%): other models may use 25% more']]);
  assert.deepEqual(shareChips(2), [['over Opus share', 'chip chip-warn', '45% of the week kept for Fable and Mythos (week 62%, Fable window 10%): other models have used the rest']]);
  for (const n of [3, 4, 5]) assert.deepEqual(shareChips(n), [], '#' + n + ' shows a share chip');
  const codexRow = ids['accounts-body'].children.find(tr => tr.getAttribute('data-key') === 'codex:6');
  assert.deepEqual(codexRow.all().filter(e => e.className.startsWith('chip') && /Opus share|for Fable$/.test(text(e))).map(text), [], 'the Codex row shows a share chip');
  const marks = n => rowOf(n).all().filter(e => e.className === 'meter-mark');
  assert.equal(marks(1).length, 1);
  assert.equal(marks(1)[0].style.left, '55%');
  assert.match(titleOf(marks(2)[0]), /other models have used the rest/);
  for (const n of [3, 4, 5]) assert.equal(marks(n).length, 0, '#' + n + ' has a week mark');
  const labels = n => rowOf(n).all().filter(e => e.tagName === 'BUTTON').map(text);
  for (const n of [1, 2, 3, 4, 5]) {
    assert.ok(!labels(n).some(l => /edit models|allow for start|disallow for start/i.test(l)), '#' + n + ' keeps a removed control: ' + labels(n));
    assert.ok(!rowOf(n).all().some(e => e.getAttribute('data-action') === 'models' || /start-login/.test(e.getAttribute('data-post') || '')), '#' + n);
  }
  assert.ok(chips(3).some(c => c[0] === 'no start'), 'the no-start chip stays');
  console.log('share: row passed');
  process.exit(0);
 } else if (process.argv[3] === 'disabled') {
  // A disabled account says what still uses it.
  const st = plainState();
  Object.assign(st.accounts[0], {disabled: true, stillInUseBy: 'the default login and 2 sessions on its Mythos login'});
  Object.assign(st.accounts[1], {disabled: true, mythosSessions: 0});
  render(st);
  const marks = n => chips(n).filter(c => /disabled|still in use/.test(c[0])).map(c => c[0]);
  assert.deepEqual(marks(1), ['disabled', 'still in use by the default login and 2 sessions on its Mythos login']);
  assert.deepEqual(marks(2), ['disabled']);
  assert.deepEqual(marks(3), []);
  process.exit(0);
 } else if (process.argv[3] === 'session-owner') {
  for (const id of ['sessions-groups','sessions-stats','sessions-empty','ide-list','ide-count','ide-empty','ide-tbl']) ids[id] = new Node('div');
  document.querySelector = () => new Node('div');
  ctx.sessFilter = {q: '', status: '', sort: 'busy'};
  ctx.openGroups = {};
  ctx.state = fableState();
  const message = 'The session login is refreshing.';
  ctx.renderSessions({claude: [
    {pid: 31, sessionId: 'refreshing', cwd:'/fixture', status:'busy', store:'default', login:'Mythos login', accountNumber:'8', movesError:message},
    {pid: 32, sessionId: 'fresh', cwd:'/fixture', status:'busy', login:'Fable store', accountNumber:'unknown'},
    {pid: 33, sessionId: 'normal', cwd:'/fixture', status:'busy', login:'default login', accountNumber:'3'},
  ]});
  const body = ids['sessions-groups'].all().find(n => n.tagName === 'TBODY');
  const cells = body.children.filter(n => n.tagName === 'TR');
  const ix = cells.findIndex(r => text(r).includes(message));
  assert.ok(ix > 0 && cells[ix].children.length === 1 && cells[ix].children[0].getAttribute('colspan') === '6',
    'put one refresh warning in its own full-width row below the session');
  assert.ok(text(cells[ix-1]).includes('Mythos login · #8'));
  assert.ok(text(body).includes('Fable store · unknown'));
  assert.ok(text(body).includes('default login · #3'));
} else if (process.argv[3] === 'mythos') {
  const st = plainState();
  const longEmail = 'long'.repeat(25) + '@example.com';
  st.mythos = {number: 1, email: longEmail, linkedSessions: 2, countedWindows: ['5h', '7d', 'Mythos']};
  st.accounts[0].email = longEmail;
  st.accounts[0].mythosLogin = {live: true, selectable: true, status: 'ok'};
  st.accounts[1].mythosLogin = {live: false, selectable: true, status: 'ok'};
  st.accounts[1].models = ['opus', 'fable'];
  st.accounts[2].mythosLogin = {live: false, selectable: false, status: 'sign in again'};
  st.accounts[0].logins.mythos = {status: 'in use'};
  st.accounts[1].logins.mythos = {status: 'ok'};
  st.accounts[2].logins.mythos = {status: 'sign in again', needed: true};
  render(st);
  const header = text(ids['hdr-acct']);
  assert.match(header, /Mythos login.*#1/);
  for (const value of [longEmail, '5h', '7d', '2 linked sessions']) assert.ok(header.includes(value), header);
  const mythosLine = ids['hdr-acct'].all().find(e => e.className === 'hdr-mythos');
  assert.ok(!mythosLine.all().some(e => e.classList.contains('ellipsis') && text(e).includes(longEmail)),
    'the Mythos account must remain readable when the header is narrow');
  const labels = n => rowOf(n).all().filter(e => e.tagName === 'BUTTON').map(text);
  assert.ok(labels(2).includes('Use for Mythos'));
  for (const n of [1,3,4]) assert.ok(!labels(n).includes('Use for Mythos'));
  // The login model decides: a Mythos login whose sign-in has ended offers
  // none, though its file still holds a token.
  const ended = structuredClone(st);
  ended.accounts[1].logins.mythos = {status: 'sign in again', signInEnds: new Date(Date.now() - 60000).toISOString()};
  render(ended);
  assert.ok(!labels(2).includes('Use for Mythos'), 'an ended Mythos sign-in offers Use for Mythos');
  // mythosLogin still says which usable login may be selected: none that is
  // not selectable, none already live, none without the object.
  for (const [name, change] of [['not selectable', l => { l.selectable = false; }], ['live', l => { l.live = true; }], ['absent', null]]) {
    const other = structuredClone(st);
    if (change) { change(other.accounts[1].mythosLogin); } else { delete other.accounts[1].mythosLogin; }
    render(other);
    assert.ok(!labels(2).includes('Use for Mythos'), 'Use for Mythos on a Mythos login that is ' + name);
  }
  render(st);
  assert.ok(chips(1).some(c => c[0] === 'Mythos login: in use'), 'selected Mythos login needs an explicit label');
  assert.ok(chips(2).some(c => c[0] === 'Mythos login'));
  assert.ok(chips(3).some(c => c[0] === 'Mythos login: sign in again' && c[2] === 'Sign in again: tycswap login 3'));
  assert.ok(labels(3).includes('Sign in\u2026') && !labels(2).includes('Sign in\u2026'), 'a row with a login to sign in offers Sign in\u2026');
  for (const n of [1, 2, 3, 4]) assert.ok(!labels(n).some(l => /edit models/i.test(l)), 'the dashboard edits no allocation');
  const moves = c => ctx.sessionRow(c).all().filter(e => e.tagName === 'BUTTON' && text(e).startsWith('Move to')).map(text);
  assert.deepEqual(moves({pid: 12, sessionId: 'test', moves: ['mythos', 'fable', 'default']}), ['Move to Mythos login','Move to Fable store','Move to default login']);
  assert.deepEqual(moves({pid: 13, sessionId: 'legacy'}), []);
  process.exit(0);
} else if (process.argv[3] === 'cvp') {
  // The CVP chip beside the Mythos chip: a grant names its
  // tier as the title, an unknown check its reason, none and no check
  // nothing; the Mythos chip says when the model catalog decided it.
  const st = plainState();
  st.accounts[0].cvp = {status: 'granted', tier: 'Defense Access', checkedAt: '2026-11-30T12:00:00Z'};
  st.accounts[0].mythos = true; st.accounts[0].mythosBy = 'catalog';
  st.accounts[1].cvp = {status: 'unknown', reason: 'model catalog: HTTP 503', checkedAt: '2026-11-30T12:00:00Z'};
  st.accounts[2].cvp = {status: 'none', checkedAt: '2026-11-30T12:00:00Z'};
  st.accounts[3].mythos = true; st.accounts[3].mythosBy = 'forced';
  render(st);
  const cvpChips = n => chips(n).filter(c => c[0].startsWith('CVP'));
  assert.deepEqual(cvpChips(1), [['CVP', 'chip chip-outline', 'Defense Access']]);
  assert.deepEqual(cvpChips(2), [['CVP ?', 'chip chip-outline', 'the last CVP check had no answer: model catalog: HTTP 503']]);
  for (const n of [3, 4, 5]) assert.deepEqual(cvpChips(n), [], '#' + n + ' shows a CVP chip');
  const mythosChip = n => chips(n).find(c => c[0] === 'Mythos');
  assert.match(mythosChip(1)[2], /its model catalog offers it/);
  assert.ok(!/catalog/.test(mythosChip(4)[2]) && /forced \(tycswap models --list/.test(mythosChip(4)[2]), 'a forced account is said to be forced');
  const order = chips(1).map(c => c[0]);
  assert.equal(order.indexOf('CVP'), order.indexOf('Mythos') + 1, 'the CVP chip follows the Mythos chip: ' + order);
  // The Fable chip says what decided: the catalog, a force or the plan; none
  // where the answer is no or unknown.
  const fable = plainState();
  fable.accounts[0].fableCapable = true; fable.accounts[0].fableBy = 'catalog';
  fable.accounts[1].fableCapable = true; fable.accounts[1].fableBy = 'forced';
  fable.accounts[2].fableBy = 'catalog';
  fable.accounts[3].fableCapable = true; fable.accounts[3].fableBy = 'plan'; fable.accounts[3].plan = 'Ultra';
  fable.accounts[4].fableBy = 'unknown';
  render(fable);
  const fableChip = n => chips(n).filter(c => c[0] === 'runs Fable');
  assert.deepEqual(fableChip(1), [['runs Fable', 'chip chip-outline', 'runs Claude Fable: its model catalog offers it']]);
  assert.deepEqual(fableChip(2), [['runs Fable', 'chip chip-outline', 'runs Claude Fable: forced (tycswap models --list shows the forces)']]);
  assert.deepEqual(fableChip(4), [['runs Fable', 'chip chip-outline', 'runs Claude Fable: its plan Ultra runs it']]);
  for (const n of [3, 5]) assert.deepEqual(fableChip(n), [], '#' + n + ' shows a Fable chip');
  console.log('cvp: chips passed');
  process.exit(0);
} else if (process.argv[3] === 'signin') {
  // The accounts with a login to sign in, from the login model: the notice
  // above the tabs and the row's chip and Sign in…; fable.withoutLogin
  // names none of them.
  for (const id of ['onboard', 'auth-overrides', 'auth-overrides-env', 'auth-overrides-env-keys', 'auth-overrides-settings', 'auth-overrides-settings-keys',
    'auth-overrides-path', 'fable-signin', 'fable-signin-text', 'fable-signin-command', 'fable-signin-button', 'start-refused']) { ids[id] = new Node('div'); }
  block('  // ---- onboarding', '  // ---- updates');
  const withSet = (...nums) => {
    const st = fableState(); st.fable.withoutLogin = nums;
    for (const n of nums) { st.accounts[n - 1].logins.fable.needed = true; }
    return st;
  };
  const headerChip = () => ids['hdr-acct'].all().filter(e => e.className.startsWith('chip') && /sign-in/.test(text(e)));
  for (const st of [withSet(4, 5), withSet(5)]) {
    render(st);
    assert.deepEqual(headerChip().map(text), [], 'the header counts Fable sign-ins');
  }
  const off = withSet(5); off.fable = {state: 'off', number: null, reason: 'the store is empty', withoutLogin: [5]};
  ctx.renderActiveStrip(off);
  assert.deepEqual(headerChip().map(text), [], 'the header counts Fable sign-ins with the store off');

  // The notice names every account with a login to sign in, of any lineage,
  // and the one command for them, which its Sign in… runs.
  const button = () => [ids['fable-signin-button'].getAttribute('data-section'), titleOf(ids['fable-signin-button'])];
  ctx.renderOnboarding(withSet(4, 5));
  assert.equal(ids['fable-signin'].hidden, false);
  assert.equal(ids.onboard.hidden, true, 'the panel keeps an empty wrapper for a notice above the tabs');
  assert.equal(text(ids['fable-signin-text']), '#4 acct4@example.com and #5 acct5@example.com need a sign-in.');
  assert.equal(text(ids['fable-signin-command']), 'tycswap login');
  assert.deepEqual(button(), ['login', 'Opens a terminal: tycswap login']);
  ctx.renderOnboarding(withSet(5));
  assert.equal(text(ids['fable-signin-text']), '#5 acct5@example.com needs a sign-in.');
  assert.equal(text(ids['fable-signin-command']), 'tycswap login 5');
  assert.deepEqual(button(), ['login:5', 'Opens a terminal: tycswap login 5']);
  ctx.renderOnboarding(withSet(4, 5));
  assert.deepEqual(button(), ['login', 'Opens a terminal: tycswap login'], 'from one account back to several');
  // The notice is a status region on every tab: a state event that changes
  // nothing in it writes nothing to it.
  const writes = [];
  for (const id of ['fable-signin', 'fable-signin-text', 'fable-signin-command', 'fable-signin-button']) {
    const n = ids[id], setAttribute = n.setAttribute.bind(n);
    let content = n.textContent, hidden = n.hidden;
    Object.defineProperty(n, 'textContent', {get: () => content, set: v => { writes.push(id + ' text'); content = String(v); }});
    Object.defineProperty(n, 'hidden', {get: () => hidden, set: v => { writes.push(id + ' hidden'); hidden = v; }});
    n.setAttribute = (k, v) => { writes.push(id + ' ' + k); setAttribute(k, v); };
  }
  for (const st of [withSet(5), withSet(4, 5)]) {
    ctx.renderOnboarding(st);
    writes.length = 0;
    ctx.renderOnboarding(structuredClone(st));
    assert.deepEqual(writes, [], 'an unchanged notice was written');
  }
  ctx.renderOnboarding(withSet(5));
  assert.deepEqual(button(), ['login:5', 'Opens a terminal: tycswap login 5']);
  assert.equal(text(ids['fable-signin-text']), '#5 acct5@example.com needs a sign-in.');
  const authToo = withSet(5); authToo.authOverrides = {env: ['ANTHROPIC_API_KEY'], settings: []};
  ctx.renderOnboarding(authToo);
  assert.equal(ids.onboard.hidden, false, 'the auth-overrides notice shows in the panel');
  const dead = fableState(); dead.accounts[0].logins.default = {status: 'sign in again', needed: true};
  ctx.renderOnboarding(dead);
  assert.equal(text(ids['fable-signin-text']), '#1 acct1@example.com needs a sign-in.');
  ctx.renderOnboarding(fableState());
  assert.equal(ids['fable-signin'].hidden, true);
  assert.equal(ids.onboard.hidden, true);
  ctx.renderOnboarding(plainState());
  assert.equal(ids['fable-signin'].hidden, true);
  // The server's warning while every start is refused, from the
  // /api/state the Go test served over the dashboard's merged source.
  const refused = JSON.parse(fs.readFileSync(process.argv[4], 'utf8'));
  ctx.renderOnboarding(refused);
  assert.equal(ids['start-refused'].hidden, false, 'the served state carries no start-refused warning');
  assert.equal(text(ids['start-refused']), 'No start account can take a start.');
  assert.equal(ids.onboard.hidden, false);
  ctx.renderOnboarding(plainState());
  assert.equal(ids['start-refused'].hidden, true);
  assert.equal(ids.onboard.hidden, true);

  // 5 has no Fable login, 4's reads sign in again, 1 has none and is not in the set.
  render(withSet(4, 5));
  const noLogin = n => chips(n).filter(c => c[0] === 'no Fable login');
  assert.deepEqual(noLogin(5), [['no Fable login', 'chip chip-warn', 'Sign in: tycswap login 5']]);
  for (const n of [1, 2, 3, 4]) { assert.equal(noLogin(n).length, 0, '#' + n + ' has a no Fable login chip'); }
  assert.deepEqual(chips(4).filter(c => /Fable/.test(c[0])).map(c => c[0]), ['Fable login: sign in again']);
  // Sign in... on each row with a login to sign in, in the row and not in
  // its menu, opens a terminal running tycswap login N.
  const signIns = n => rowOf(n).all().filter(e => e.tagName === 'BUTTON' && text(e) === 'Sign in\u2026')
    .map(e => [e.getAttribute('data-action'), e.getAttribute('data-section'), titleOf(e)]);
  const menuItems = n => rowOf(n).all().filter(e => e.className === 'menu-list').flatMap(m => m.all()).map(text);
  for (const n of [4, 5]) {
    assert.deepEqual(signIns(n), [['account-setup', 'login:' + n, 'Opens a terminal: tycswap login ' + n]]);
    assert.ok(!menuItems(n).includes('Sign in\u2026'), '#' + n + ' offers Sign in in its menu');
  }
  for (const n of [1, 2, 3]) { assert.equal(signIns(n).length, 0, '#' + n + ' offers Sign in'); }
  const deadRow = fableState(); deadRow.accounts[0].logins.default = {status: 'sign in again', needed: true, rejected: true};
  render(deadRow);
  assert.deepEqual(chips(1).filter(c => /default login/.test(c[0])), [['default login: sign in again', 'chip chip-warn', 'Sign in again: tycswap login 1']]);
  assert.equal(signIns(1).length, 1);
  // A row whose default login was rejected or has ended offers no switch to it.
  const switches = n => rowOf(n).all().filter(e => e.tagName === 'BUTTON' && ['Active', 'Switch', 'Use saved login…'].includes(text(e))).map(text);
  const withDefault = (n, login) => { const st = fableState(); st.accounts[n - 1].logins.default = login; return st; };
  render(fableState());
  assert.deepEqual([switches(1), switches(3)], [['Active', 'Use saved login…'], ['Switch', 'Use saved login…']]);
  render(withDefault(3, {status: 'sign in again', needed: true, rejected: true}));
  assert.deepEqual(switches(3), []);
  render(withDefault(3, {status: 'sign in again', needed: true, rejected: false, ended: true, signInEnds: new Date(Date.now() - 60000).toISOString()}));
  assert.deepEqual(switches(3), []);
  // One in use with an empty or ended login file takes the saved login, which is not refused.
  render(withDefault(1, {status: 'sign in again', needed: true, rejected: false, ended: false}));
  assert.deepEqual(switches(1), ['Active', 'Use saved login…']);
  render(withDefault(1, {status: 'in use', rejected: false, ended: true}));
  assert.deepEqual(switches(1), ['Active']);
  render(deadRow);
  assert.deepEqual(switches(1), ['Active']);
  // A dead default login is said once, by its chip and Sign in…: not by the
  // usage reading's chip, line or tooltip, on the active account (#1, whose
  // skipped fetch names the re-login, as the server writes it) nor on another
  // (#3, whose refresh failed with invalid_grant).
  const at = new Date(Date.now() - 60000).toISOString(), next = new Date(Date.now() + 60000).toISOString();
  const deadUsage = fableState();
  Object.assign(deadUsage.accounts[0], {usageStatus: 'relogin_required', usageFetchedAt: at, usageRefresh: {skipReason: 're-login needed', skipAt: at}});
  Object.assign(deadUsage.accounts[2], {usageStatus: 'relogin_required', usageFetchedAt: at, usageRefresh: {error: 'invalid_grant', nextAt: next}});
  for (const n of [1, 3]) { deadUsage.accounts[n - 1].logins.default = {status: 'sign in again', needed: true}; }
  render(deadUsage);
  const usageLine = n => rowOf(n).all().find(e => /^Usage checked/.test(e._text));
  for (const n of [1, 3]) {
    assert.deepEqual(chips(n).filter(c => /warn|serious|crit/.test(c[1])).map(c => c[0]), ['default login: sign in again'], '#' + n);
    assert.doesNotMatch(text(rowOf(n)), /re-login needed|restore usage|refresh failed|invalid_grant|relogin_required/, '#' + n);
    assert.doesNotMatch(titleOf(usageLine(n)), /re-login needed|invalid_grant/, '#' + n + ' tooltip');
    assert.equal(signIns(n).length, 1, '#' + n);
  }
  // The Auto tab's Next best names #3 as its row does; the ranking stays.
  const nextBest = () => ids['nextbest-list'].children.map(tr => [text(tr.all().find(e => e.className === 'slot-chip')), tr.className,
    tr.all().filter(e => e.className.startsWith('chip')).map(text)]);
  const deadRanked = nextBest();
  assert.deepEqual(deadRanked.find(r => r[0] === '#3'), ['#3', 'nonviable', ['default login: sign in again']]);
  assert.doesNotMatch(JSON.stringify(deadRanked), /re-login needed/);
  const sameReading = structuredClone(deadUsage); sameReading.accounts[2].logins.default = {status: 'ok'};
  render(sameReading);
  assert.deepEqual(nextBest().map(r => [r[0], r[1]]), deadRanked.map(r => [r[0], r[1]]), 'the ranking moved');
  assert.deepEqual(nextBest().find(r => r[0] === '#3')[2], ['re-login needed'], 'without the model the reading names it');
  // What the usage reading says about anything else stays on such a row: an
  // expired token on the active account, a rate-limited refresh on #3.
  const deadOther = fableState();
  const expired = 'owner holds an expired token; Claude Code refreshes it on next use';
  Object.assign(deadOther.accounts[0], {usageStatus: 'token_expired', usageFetchedAt: at, usageRefresh: {skipReason: expired, skipAt: at}});
  Object.assign(deadOther.accounts[2], {usageStatus: 'unavailable', usageFetchedAt: at, usageRefresh: {error: 'HTTP 429', nextAt: next}});
  for (const n of [1, 3]) { deadOther.accounts[n - 1].logins.default = {status: 'sign in again', needed: true}; }
  render(deadOther);
  assert.ok(chips(1).some(c => c[0] === 'token expired'), 'the token-expired chip went');
  assert.ok(text(usageLine(1)).includes(expired) && titleOf(usageLine(1)).includes(expired), 'the skip reason went: ' + text(usageLine(1)));
  assert.match(text(usageLine(3)), /refresh rate-limited: HTTP 429 · next attempt/);
  assert.equal(usageLine(3).className, 'chip chip-warn');
  assert.ok(chips(3).some(c => c[0] === 'usage unavailable'), 'the usage-unavailable chip went');
  // A dead login the walk does not ask for (a disabled account's) names the
  // command that signs it in.
  deadRow.accounts[0].logins.default = {status: 'sign in again'};
  render(deadRow);
  assert.deepEqual(chips(1).filter(c => /default login/.test(c[0])), [['default login: sign in again', 'chip chip-warn', 'Sign in again: tycswap login 1 --lineage default']]);
  render(fableState());
  assert.equal(noLogin(5).length, 0, 'the row chip stays without a set');
  assert.equal(signIns(5).length, 0, 'Sign in stays without a set');
  console.log('fable sign-in: header chip, notice and row chip passed');
}

if (!process.argv[3]) {
// With a Fable store: the header's second line, the chips, the buttons, no
// menu note and the Auto tab's line.
render(fableState());
assert.match(text(ids['hdr-acct']), /Fable: #2 acct2@example\.com/);
assert.deepEqual(chips(2).filter(c => c[0].startsWith('Fable')).map(c => c[0]), ['Fable login: in use']);
assert.deepEqual(chips(3).filter(c => c[0].startsWith('Fable')).map(c => c[0]), ['Fable login']);
const dead = chips(4).find(c => c[0] === 'Fable login: sign in again');
// Not needed in this state (no needed flag): the command names the lineage.
assert.ok(dead && dead[1].includes('chip-warn') && dead[2] === 'Sign in again: tycswap login 4 --lineage fable', String(dead));
for (const n of [1, 5]) { assert.equal(chips(n).filter(c => c[0].startsWith('Fable')).length, 0, '#' + n + ' has no Fable login'); }
assert.deepEqual(buttons(2).map(b => [text(b), b.disabled]), [['Fable here', true]]);
assert.deepEqual(buttons(3).map(b => [text(b), b.disabled]), [['Use for Fable', false]]);
for (const n of [1, 4, 5]) { assert.equal(buttons(n).length, 0, '#' + n + ' has no usable Fable login'); }
// The login model decides: a Fable login whose sign-in has ended offers
// none; one the model calls usable offers it.
const ended = fableState();
ended.accounts[2].logins.fable = {status: 'sign in again', signInEnds: new Date(Date.now() - 60000).toISOString()};
ended.accounts[4].logins.fable = {status: 'ok'};
render(ended);
assert.equal(buttons(3).length, 0, 'an ended Fable sign-in offers Use for Fable');
assert.deepEqual(buttons(5).map(b => [text(b), b.disabled]), [['Use for Fable', false]]);
// "Fable here" too comes from the login model, whatever fableLogin.live says.
const inUse = fableState();
inUse.accounts[1].logins.fable = {status: 'ok'};
inUse.accounts[2].logins.fable = {status: 'in use'};
inUse.accounts[4].logins.fable = {status: 'in use'};
render(inUse);
assert.deepEqual(buttons(2).map(b => [text(b), b.disabled]), [['Use for Fable', false]], 'fableLogin.live decides Fable here');
for (const n of [3, 5]) { assert.deepEqual(buttons(n).map(b => [text(b), b.disabled]), [['Fable here', true]], '#' + n); }
// The menu names no command for a Fable login: the row's chip and Sign in… do.
render(fableState());
const notes = () => ids['accounts-body'].all().filter(e => e.className === 'menu-note' || /Add a Fable login/.test(e._text)).map(text);
assert.deepEqual(notes(), []);
assert.equal(text(ids['auto-body'].children[0]), 'Fable store: counting 5h + 7d + Fable · next #3');
// The header redraws when only the Fable store moved.
render(fableState());
const moved = fableState(); moved.fable.number = 3; moved.fable.email = 'acct3@example.com';
ctx.renderActiveStrip(moved);
assert.match(text(ids['hdr-acct']), /Fable: #3 acct3@example\.com/);
// ... and when only the active account's kind or base URL changed.
const keyed = (baseUrl) => { const st = fableState(); Object.assign(st.accounts[0], {kind: 'api_key', baseUrl}); return st; };
render(keyed('https://one.example.com'));
assert.match(text(ids['hdr-acct']), /API key · one\.example\.com/);
ctx.renderActiveStrip(keyed('https://two.example.com'));
assert.match(text(ids['hdr-acct']), /API key · two\.example\.com/);
ctx.renderActiveStrip(fableState());
assert.doesNotMatch(text(ids['hdr-acct']), /API key/);
// The kind alone: an API-key account without a base URL.
const kindOnly = kind => { const st = fableState(); st.accounts[0].kind = kind; return st; };
for (const [kind, shown] of [['api_key', true], ['oauth', false], ['api_key', true]]) {
  ctx.renderActiveStrip(kindOnly(kind));
  assert.equal(/API key · billed per token/.test(text(ids['hdr-acct'])), shown, kind);
}
// Only a scheduler's `auto --once` runs the Fable tick: while
// this dashboard runs the checks itself the line names no next account.
const hosted = fableState(); hosted.auto.owner = ''; hosted.auto.hosted = true;
render(hosted);
assert.equal(text(ids['auto-body'].children[0]), "Fable store: this dashboard's checks do not move it; a scheduler running tycswap auto --once does");
// Nor while no Fable tick acts on it: auto-switch off, or the store off
// (only a switch by hand turns it on).
const autoOff = fableState(); autoOff.auto.running = false;
render(autoOff);
assert.equal(text(ids['auto-body'].children[0]), 'Fable store: not checked while off');

// The store off: the header says so and names the command; the unusable
// store warns.
const off = fableState(); off.fable = {state: 'off', number: null, storeDir: '/x/fable/store', source: null, reason: 'the store is empty'};
render(off);
const offLine = ids['hdr-acct'].all().find(e => e.className === 'hdr-fable');
assert.equal(text(offLine), 'Fable store off');
assert.equal(titleOf(offLine), 'Turn it on: tycswap switch --store fable <account>');
assert.equal(text(ids['auto-body'].children[0]), 'Fable store: off; tycswap switch --store fable <account> turns it on');
const parked = fableState();
parked.fable = {state: 'parked', number: null, startup: 'parked, waiting for an eligible native Fable start'};
render(parked);
assert.equal(text(ids['hdr-acct'].all().find(e => e.className === 'hdr-fable')), 'Fable store: ' + parked.fable.startup);
assert.equal(text(ids['auto-body'].children[0]), 'Fable store: ' + parked.fable.startup);
parked.fable.startup = 'Account-2 ready for the next native Fable start';
delete parked.auto.fable;
ctx.renderActiveStrip(parked);
ctx.renderAuto(parked);
assert.equal(text(ids['hdr-acct'].all().find(e => e.className === 'hdr-fable')), 'Fable store: ' + parked.fable.startup);
assert.equal(text(ids['auto-body'].children[0]), 'Fable store: ' + parked.fable.startup);
const unusable = fableState(); unusable.fable.state = 'unusable'; unusable.fable.reason = "Account-2's Fable login: sign in again";
render(unusable);
assert.match(text(ids['hdr-acct']), /Fable: #2 acct2@example\.com.*Fable login: sign in again/);

// Without a Fable login nothing of it shows.
render(plainState());
for (const id of ['hdr-acct', 'accounts-body', 'auto-body']) {
  const all = [ids[id], ...ids[id].all()];
  assert.ok(!all.some(e => /Fable (store|login|here)|for Fable|Fable:/.test(e._text) || e.className.startsWith('chip') && text(e) === 'Fable' ||
    /fable/.test(e.className + ' ' + (e.attrs['data-post'] || '') + ' ' + (e.attrs.id || ''))), id + ' shows Fable without a Fable login: ' + text(ids[id]));
}

// The Sessions tab names a session's store where its status line recorded
// it: the Fable store, the default login, or, while an account has a Fable
// login and no record says, nothing. Without a Fable login every session is
// on the default login.
const storeChips = c => ctx.sessionRow(c).all().filter(e => e.className.startsWith('chip') && /Fable store|default login/.test(text(e))).map(text);
const session = store => ({pid: 7, sessionId: 'abcdef12-0000', status: 'busy', store});
ctx.state = fableState();
assert.deepEqual(storeChips(session('fable')), ['Fable store']);
assert.deepEqual(storeChips(session('default')), ['default login']);
assert.deepEqual(storeChips(session(undefined)), [], 'an unknown store is not named');
ctx.state = plainState();
assert.deepEqual(storeChips(session(undefined)), ['default login']);

(async () => {
  // Use for Fable posts the Fable store's switch for its row.
  render(fableState());
  buttons(3)[0].click();
  buttons(2)[0].click();
  await new Promise(r => setTimeout(r, 0));
  assert.deepEqual(requests, [['POST', '/api/switch/claude%3A3?store=fable']]);
  console.log('fable: header, chips, Use for Fable and Auto line passed');
})().catch(e => { console.error(e); process.exitCode = 1; });
}
