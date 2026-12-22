'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const js = fs.readFileSync(process.argv[2], 'utf8');
const now = Date.now();
class FixedDate extends Date { static now() { return now; } }
const ctx = {Date: FixedDate};
function block(start, end) {
  const a = js.indexOf(start), b = js.indexOf(end, a);
  assert.ok(a >= 0 && b > a);
  return js.slice(a, b);
}
vm.runInNewContext(block('  function pctNum(', '  function accountName(') +
  block('  function isClaude(', '  // rowKey ') +
  block('  // ---- shared derivations ', '  function countingNote('), ctx);
const reset = hours => new Date(now + hours * 3600000).toISOString();
function account(number, week, model, burst, hours=24) {
 return {number, rotationEligible:true, usageStatus:'ok', usage:{
  sevenDay:{pct:week,resetsAt:reset(hours)},fiveHour:{pct:burst,resetsAt:reset(3)},
  scoped:[{name:'Fable',pct:model,resetsAt:reset(hours)}]
 }};
}
// Feed both tray surfaces the same states as the dashboard and its rendered order.
if (process.argv[3] === '--tray-orders') {
  const full = account(9,100,100,20,2);
  full.usage.scoped[0].resetsAt = reset(-1);
  const a = [
    {...account(3,10,5,50,48), provider:'codex'},
    {...account(6,5,5,5), rotationEligible:false},
    {number:8, rotationEligible:true, usageStatus:'unavailable'},
    account(10,100,0,10,12), account(11,100,0,30,3), full,
    account(12,75,15,20,20), account(1,82,20,10,1), account(16,82,3,11,1),
    account(13,96,10,5,20), account(14,32,89,20,28),
    {...account(15,100,100,100), isActive:true},
    {number:17, rotationEligible:true, usage:{fiveHour:{pct:20}}},
    {number:18, rotationEligible:true, usage:{fiveHour:{pct:90}}},
    {number:21, rotationEligible:true, usage:{sevenDay:{pct:96}}},
    {number:19, rotationEligible:true, usage:{sevenDay:{pct:1}}},
    {number:7, rotationEligible:true, usage:{fiveHour:{pct:'NaN'},sevenDay:{pct:'unavailable'}}},
    {number:2, rotationEligible:true, usageStatus:'token_expired'},
    {...account(20,1,1,1), logins:{default:{status:'sign in again',rejected:false,ended:true}}},
    {...account(22,2,2,2), logins:{default:{status:'ok',rejected:false,ended:false}}},
    {...account(4,20,40,20), provider:'codex', isActive:true}
  ].map(row => Object.assign({isActive:false}, row));
  const saved = [{key:'autoswitch.strategy',value:'best'},{key:'autoswitch.sevenDayThreshold',value:95}];
  const auto = {counting:{models:['Fable'],modelsByAccount:{17:[],18:[],21:[],7:[],19:null}}, quarantine:{'12':{}}};
  const running = Object.assign({},auto,{running:true, settings:{'autoswitch.strategy':'soonest-reset','autoswitch.modelThreshold':85}});
  function fixture(name, state) {
    const rows = ctx.displayAccounts(state,{key:'best',direction:1}).concat(ctx.codexRows(state));
    return {name, state, order:rows.map(r => (r.provider || 'claude') + ':' + r.number)};
  }
  const cases = [
    fixture('engine ranking and nested quarantine',{accounts:a, settings:saved, auto:{...running, ranking:['1','16'],quarantine:{quarantine:auto.quarantine}}}),
    fixture('best with saved thresholds',{accounts:a,settings:saved,auto}),
    fixture('running strategy and thresholds',{accounts:a,settings:saved,auto:running}),
    fixture('older server without an engine view',{accounts:a})
  ];
  process.stdout.write(JSON.stringify({now:new Date(now).toISOString(), cases}));
  process.exit(0);
}
// models is what the engine counts now (auto.counting).
function rank(accounts, models=['Fable'], strategy='best') {
 return ctx.rankCandidates({accounts,settings:[{key:'autoswitch.strategy',value:strategy}],auto:{counting:{models}}}).ranked;
}
function order(...args) { return Array.from(rank(...args), x => x.number); }
// A complete tie alone falls back to slot number, in either strategy.
for (const strategy of ['best','soonest-reset']) {
 assert.deepEqual(order([account(1,40,30,60),account(2,40,30,10),account(3,40,20,70),account(4,30,50,70)],['Fable'],strategy),['4','3','2','1']);
}
// Uncounted model limits neither sort nor block accounts.
assert.deepEqual(order([account(1,40,100,10),account(2,40,0,60)],[]),['1','2']);
assert.deepEqual(order([account(1,40,100,10),account(2,40,0,60)],['Fable']),['2','1']);
// A settings list that still names autoswitch.model counts nothing.
assert.deepEqual(Array.from(ctx.rankCandidates({accounts:[account(1,40,100,10),account(2,40,0,60)],settings:[{key:'autoswitch.model',value:'all'},{key:'autoswitch.strategy',value:'best'}]}).ranked,x=>x.number),['1','2']);
// A full weekly window is always below usable accounts. A soon reset leads
// the blocked group even if the other account has lower model/burst usage.
const fullSoon=account(3,100,70,70,2);
for (const strategy of ['best','soonest-reset']) {
 const rows=rank([account(1,100,0,0,48),account(2,98,80,70,48),fullSoon],['Fable'],strategy);
 assert.deepEqual(Array.from(rows,x=>x.number),['2','3','1']);
 assert.equal(rows[1].soonReset,true);
 assert.equal(rows[1].tier,3); // never claim it is usable yet
}
// Another full, enabled model window with a later reset prevents the promise.
const blocked=account(1,100,100,10,2);
blocked.usage.scoped[0].resetsAt=reset(48);
assert.equal(rank([blocked])[0].soonReset,false);
assert.equal(rank([blocked],[])[0].soonReset,true);
for (const stamp of [null,'broken',reset(-1),reset(0),reset(5),reset(6)]) {
 const a=account(1,100,0,0); a.usage.sevenDay.resetsAt=stamp;
 assert.equal(rank([a])[0].soonReset,false);
}
// Preserve reset strategy and filter active/disabled/Codex accounts.
assert.deepEqual(order([account(1,10,0,0,48),account(2,30,0,0,12)],['Fable'],'soonest-reset'),['2','1']);
const hidden=[{...account(3,0,0,0),isActive:true},{...account(4,0,0,0),rotationEligible:false},{...account(5,0,0,0),provider:'codex'}];
assert.deepEqual(order([...hidden,account(2,20,0,0)]),['2']);
console.log('hierarchical ranking and soon-reset groups passed');

const justSoon=account(1,100,0,0,5-1/3600);
assert.equal(rank([justSoon])[0].soonReset,true);

ctx.el = (tag, attrs) => attrs;
vm.runInNewContext(block('  function usageFreshness(', '  function menuButton('), ctx);
assert.equal(ctx.usageFreshness({}), null);
const stamp = reset(-0.2);
const cached = ctx.usageFreshness({usageFetchedAt:stamp, usageRefresh:{error:'http-429',nextAt:reset(0.1)}});
assert.match(cached.text, /Usage checked .*refresh rate-limited.*next attempt/);
assert.equal(cached.class, 'chip chip-warn');
assert.match(ctx.usageFreshness({usageRefresh:{error:'network'}}).text, /refresh failed/);
assert.equal(ctx.usageFreshness({usageFetchedAt:stamp,usageRefresh:{error:'http 401'}}).text.split(' · ')[1], 'refresh failed: http 401');
assert.equal(cached.text.split(' · ')[1], 'refresh rate-limited: http-429');
assert.doesNotMatch(ctx.usageFreshness({usageFetchedAt:stamp,usageRefresh:{nextAt:reset(1)}}).text, /failed|limited/);
assert.equal(ctx.usageFreshness({usageRefresh:{nextAt:reset(-240)}}),null);
assert.doesNotMatch(ctx.usageFreshness({usageRefresh:{error:'network',nextAt:reset(-1)}}).text,/next attempt/);
assert.match(ctx.usageFreshness({usageStatus:'token_expired',usageRefresh:{nextAt:reset(1)}}).text,/Waiting for Claude/);
assert.doesNotMatch(ctx.usageFreshness({usageStatus:'token_expired',usageRefresh:{nextAt:reset(1)}}).text,/next attempt/);
assert.match(ctx.usageFreshness({usageStatus:'relogin_required',usageRefresh:{error:'invalid_grant',nextAt:reset(1)}}).text,/Sign in again/);
assert.doesNotMatch(ctx.usageFreshness({usageStatus:'relogin_required',usageRefresh:{error:'invalid_grant',nextAt:reset(1)}}).text,/next attempt/);

const missing=account(1,0,0,0);delete missing.usage.scoped;
assert.deepEqual(order([missing,account(2,40,20,20)],['Fable']),['2','1']);
assert.equal(rank([missing],['Fable'])[0].label,'model usage missing: fable');
assert.deepEqual(order([missing,account(2,40,20,20)],[]),['1','2']);

ctx.modelWindowNames = st => [...new Set(st.accounts.flatMap(a => (a.usage.scoped || []).map(w => w.name)))];
const sharedState = {accounts:[account(1,20,100,20),account(2,50,20,10)], settings:[], auto:{counting:{models:['Fable']}}};
const originalState = JSON.stringify(sharedState);
assert.deepEqual(Array.from(ctx.displayAccounts(sharedState,{key:'model',direction:1}),a=>a.number),[2,1]);
assert.deepEqual(Array.from(ctx.displayAccounts(sharedState,{key:'model',direction:-1}),a=>a.number),[1,2]);
const ties = {accounts:[account(1,40,30,60),account(2,40,30,10),account(3,40,20,70)],settings:[],auto:sharedState.auto};
assert.deepEqual(Array.from(ctx.displayAccounts(ties,{key:'sevenDay',direction:1}),a=>a.number),[3,2,1]);
assert.equal(JSON.stringify(sharedState),originalState);
