// spend.js — the Spend & Pace tab. Reads GET /api/spend (counted client
// tokens, no prices) and GET /api/spend/pace (what the quota caches last
// observed) through app.js's authenticated request helper, only while the tab
// is open and the page is visible. Charts are SVG drawn from attributes and
// CSS classes alone (the page's CSP allows no inline style), and every name
// from the server is written as text.
(function () {
  'use strict';
  var page = window.tycswapSpendPage;
  if (!page) { return; }
  var SVG = 'http://www.w3.org/2000/svg';
  var $ = function (id) { return document.getElementById(id); };
  var RANGES = [['24h', '24 hours'], ['7d', '7 days'], ['30d', '30 days'], ['all', 'All']];
  var RANGE_WORDS = { '24h': 'the previous 24 hours', '7d': 'the previous 7 days', '30d': 'the previous 30 days' };
  var SERVICES = { claude: 'Claude', codex: 'Codex', agy: 'agy' };
  var SERVICE_CLASS = { claude: 'c1', codex: 'c5', agy: 'c6' };
  var COMPONENTS = [['cacheRead', 'cache read'], ['cacheWrite', 'cache write'], ['input', 'fresh input'], ['output', 'output']];
  // Polling runs only while a count runs (202 cold, or refreshing): one
  // request at a time, backing off to 15 s, at most POLL_MAX times.
  var POLL_DELAYS = [1000, 2000, 4000, 8000, 15000];
  var POLL_MAX = 30;
  var view = {
    open: false, hidden: !!document.hidden, range: '7d', spendGen: 0, paceGen: 0,
    timer: null, inflight: 0, tries: 0, spend: null, pace: null, pick: '', zone: []
  };

  // ---- elements -------------------------------------------------------------

  function build(node, attrs, kids) {
    Object.keys(attrs || {}).forEach(function (k) {
      var v = attrs[k];
      if (v === null || v === undefined || v === false) { return; }
      if (k === 'text') { node.textContent = String(v); } else { node.setAttribute(k, String(v)); }
    });
    (kids || []).forEach(function (c) {
      if (c === null || c === undefined || c === false) { return; }
      node.appendChild(typeof c === 'string' ? document.createTextNode(c) : c);
    });
    return node;
  }
  function el(tag, attrs, kids) { return build(document.createElement(tag), attrs, kids); }
  function sv(tag, attrs, kids) { return build(document.createElementNS(SVG, tag), attrs, kids); }
  function clear(n) { while (n.firstChild) { n.removeChild(n.firstChild); } }
  function put(id, kids) {
    var n = $(id);
    if (!n) { return; }
    clear(n);
    kids.forEach(function (k) { if (k) { n.appendChild(k); } });
  }
  function note(text) { return el('p', { class: 'muted small', text: text }); }

  // ---- numbers and times ------------------------------------------------------

  function fmtTok(n) {
    if (typeof n !== 'number' || isNaN(n)) { return '—'; }
    var units = [[1e12, 'T'], [1e9, 'B'], [1e6, 'M'], [1e3, 'k']];
    for (var i = 0; i < units.length; i++) {
      if (Math.abs(n) >= units[i][0]) {
        var v = n / units[i][0];
        return (Math.abs(v) >= 100 ? v.toFixed(0) : v.toFixed(1)).replace(/\.0$/, '') + units[i][1];
      }
    }
    return String(n);
  }
  function fmtExact(n) { return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ','); }
  // fmtShare keeps small shares readable: two decimals under 0.5%.
  function fmtShare(part, total) {
    if (!total) { return '—'; }
    var p = part / total * 100;
    if (p === 0) { return '0%'; }
    if (p < 0.01) { return '<0.01%'; }
    if (p < 0.5 || (p > 99.5 && p < 100)) { return p.toFixed(2) + '%'; }
    return p.toFixed(1) + '%';
  }
  function fmtPct(p) { return typeof p === 'number' ? (Math.round(p * 10) / 10) + '%' : '—'; }
  function parseT(s) { var t = s ? Date.parse(s) : NaN; return isNaN(t) ? null : t; }
  function pad(n) { return (n < 10 ? '0' : '') + n; }
  var DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  var MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  // Times are shown in the server's zone, the one its days and weeks use:
  // each answer carries the zone's UTC offsets ({from, offset} in seconds).
  function addZone(z) {
    (z || []).forEach(function (s) {
      if (!view.zone.some(function (x) { return x.from === s.from; })) { view.zone.push(s); }
    });
    view.zone.sort(function (a, b) { return a.from - b.from; });
  }
  function offsetAt(ms) {
    var z = view.zone;
    if (!z.length) { return -new Date(ms).getTimezoneOffset() * 60000; }
    var off = z[0].offset;
    for (var i = 0; i < z.length && z[i].from * 1000 <= ms; i++) { off = z[i].offset; }
    return off * 1000;
  }
  // wall is the server's wall clock at ms, read with the getUTC* methods.
  function wall(ms) { return new Date(ms + offsetAt(ms)); }
  function dayNum(ms) { return Math.floor((ms + offsetAt(ms)) / 864e5); }
  // midnight is the instant the server's day number n starts.
  function midnight(n) { var t = n * 864e5; return t - offsetAt(t - offsetAt(t)); }
  function dateText(ms) { var w = wall(ms); return DAYS[w.getUTCDay()] + ' ' + w.getUTCDate() + ' ' + MONTHS[w.getUTCMonth()] + ' ' + w.getUTCFullYear(); }
  // whenText: "today ~14:35", "tomorrow ~01:05", "Fri ~09:30", "4 Nov ~09:30".
  function whenText(ms) {
    var t = Math.round(ms / 300000) * 300000, w = wall(t);
    var days = dayNum(t) - dayNum(Date.now());
    var day = days === 0 ? 'today' : days === 1 ? 'tomorrow' : days === -1 ? 'yesterday' :
      (days > 1 && days < 7) ? DAYS[w.getUTCDay()] : w.getUTCDate() + ' ' + MONTHS[w.getUTCMonth()];
    return day + ' ~' + pad(w.getUTCHours()) + ':' + pad(w.getUTCMinutes());
  }
  function fmtDur(ms) {
    if (ms === null || isNaN(ms)) { return '—'; }
    var m = Math.max(0, Math.round(ms / 60000)), d = Math.floor(m / 1440), h = Math.floor((m % 1440) / 60);
    if (d > 0) { return d + 'd ' + h + 'h'; }
    if (h > 0) { return h + 'h ' + pad(m % 60) + 'm'; }
    return m < 1 ? '<1m' : m + 'm';
  }
  function ago(seconds) { return seconds < 60 ? 'just now' : fmtDur(seconds * 1000) + ' ago'; }
  function dateLabel(iso) { var p = String(iso).split('-'); return (+p[2]) + ' ' + MONTHS[(+p[1] - 1) || 0]; }
  function pctAttr(v) { return (Math.round(v * 1000) / 1000) + '%'; }
  function niceMax(v) {
    if (v <= 0) { return 1; }
    var e = Math.pow(10, Math.floor(Math.log10(v))), f = v / e;
    return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * e;
  }

  // ---- loading ----------------------------------------------------------------

  function enter() {
    view.open = true;
    if (!view.hidden) { load(); }
  }
  function leave() {
    view.open = false;
    stop();
  }
  // stop discards every request in flight and the pending poll.
  function stop() {
    view.spendGen++;
    view.paceGen++;
    if (view.timer !== null) { clearTimeout(view.timer); view.timer = null; }
  }
  function load() {
    stop();
    view.tries = 0;
    fetchSpend(view.spendGen);
    fetchPace(view.paceGen);
  }
  function retry() {
    view.spendGen++;
    if (view.timer !== null) { clearTimeout(view.timer); view.timer = null; }
    view.tries = 0;
    if (view.open && !view.hidden) { fetchSpend(view.spendGen, true); }
  }
  function setRange(r) {
    if (r === view.range) { return; }
    view.range = r;
    renderRange();
    view.spendGen++;
    if (view.timer !== null) { clearTimeout(view.timer); view.timer = null; }
    view.tries = 0;
    if (view.open && !view.hidden) { fetchSpend(view.spendGen); }
  }
  function request(url, gen, current, done, fail) {
    view.inflight++;
    page.get(url).then(function (d) {
      view.inflight--;
      if (gen === current()) { done(d); }
    }, function (err) {
      view.inflight--;
      if (gen === current()) { fail(err); }
    });
  }
  // rescan asks the server to count again now: the retry after reads failed.
  function fetchSpend(gen, rescan) {
    request('/api/spend?range=' + encodeURIComponent(view.range) + (rescan ? '&rescan=1' : ''), gen, function () { return view.spendGen; }, function (d) {
      view.spend = d;
      addZone(d && d.zone);
      renderSpend(d);
      if (d && (!d.hasData || d.refreshing)) { schedulePoll(gen, !d.hasData); }
    }, function (err) { renderSpendError(err); });
  }
  function fetchPace(gen) {
    request('/api/spend/pace', gen, function () { return view.paceGen; }, function (d) {
      view.pace = d;
      addZone(d && d.zone);
      renderPace();
    }, function (err) { renderPaceError(err); });
  }
  function schedulePoll(gen, cold) {
    if (!view.open || view.hidden || view.timer !== null) { return; }
    if (view.tries >= POLL_MAX) {
      if (cold) { setSummary('Still counting transcripts. Open this tab again to see the result.'); }
      return;
    }
    var delay = POLL_DELAYS[Math.min(view.tries, POLL_DELAYS.length - 1)];
    view.tries++;
    view.timer = setTimeout(function () {
      view.timer = null;
      if (gen === view.spendGen && view.open && !view.hidden) { fetchSpend(gen); }
    }, delay);
  }
  // Showing the page again reads both routes once: what was shown before it
  // was hidden may be old by now.
  document.addEventListener('visibilitychange', function () {
    view.hidden = !!document.hidden;
    if (view.hidden) {
      stop();
      return;
    }
    if (view.open) { load(); }
  });

  // ---- spend ------------------------------------------------------------------

  function renderRange() {
    var box = $('spend-range');
    if (!box) { return; }
    if (!box.firstChild) {
      RANGES.forEach(function (r) {
        var b = el('button', { type: 'button', role: 'radio', 'data-range': r[0], text: r[1] });
        b.addEventListener('click', function () { setRange(r[0]); });
        b.addEventListener('keydown', function (ev) {
          var i = RANGES.map(function (x) { return x[0]; }).indexOf(r[0]);
          var n = ev.key === 'ArrowRight' ? i + 1 : ev.key === 'ArrowLeft' ? i - 1 : null;
          if (n === null) { return; }
          ev.preventDefault();
          n = (n + RANGES.length) % RANGES.length;
          setRange(RANGES[n][0]);
          if (box.childNodes[n].focus) { box.childNodes[n].focus(); }
        });
        box.appendChild(b);
      });
    }
    for (var i = 0; i < box.childNodes.length; i++) {
      var on = box.childNodes[i].getAttribute('data-range') === view.range;
      box.childNodes[i].setAttribute('aria-checked', on ? 'true' : 'false');
      box.childNodes[i].setAttribute('tabindex', on ? '0' : '-1');
    }
  }
  function setSummary(text, kids) {
    put('spend-summary', [document.createTextNode(text)].concat(kids || []));
  }
  // RANGE_IDS are the sections drawn from one range's answer.
  var RANGE_IDS = ['spend-kpis', 'spend-projects', 'spend-daily', 'spend-sessions', 'spend-models', 'spend-weekly', 'spend-composition', 'pace-share', 'spend-recent'];
  // renderSpendError keeps figures only when they are the selected range's.
  function renderSpendError(err) {
    var msg = err && err.message ? err.message : String(err);
    if (!view.spend || view.spend.range !== view.range) {
      view.spend = null;
      RANGE_IDS.forEach(function (id) { put(id, []); });
    }
    setSummary(/HTTP 404/.test(msg) ? 'Spend & Pace is served by the Linux app only.' : 'Token counts could not be read: ' + msg);
  }

  function renderSpend(d) {
    renderRange();
    if (!d) { return; }
    if (!d.hasData) {
      setSummary('Counting transcripts for the first time… this view fills in when the count is done.');
      RANGE_IDS.forEach(function (id) { put(id, []); });
      renderCoverage(d);
      return;
    }
    var k = d.kpis || {};
    var parts = { input: 0, output: 0, cacheWrite: 0, cacheRead: 0 };
    (d.compositionByService || []).forEach(function (c) { Object.keys(parts).forEach(function (p) { parts[p] += c[p] || 0; }); });
    var delta = k.rangeDelta && typeof k.rangeDelta.pct === 'number'
      ? (k.rangeDelta.pct >= 0 ? ', up ' : ', down ') + Math.abs(k.rangeDelta.pct) + '% on ' + RANGE_WORDS[d.range] : '';
    var status = d.refreshing ? ' · updating…' : d.ageSeconds >= 0 ? ' · counted ' + ago(d.ageSeconds) : '';
    var failed = d.state === 'incomplete' && !d.refreshing;
    var again = failed ? el('button', { type: 'button', class: 'btn btn-sm', text: 'Read again' }) : null;
    if (again) { again.addEventListener('click', retry); }
    setSummary('', [
      el('strong', { class: 'spend-total', text: fmtTok(k.total), title: fmtExact(k.total) + ' tokens' }),
      document.createTextNode(' tokens' + delta + ' · ' + fmtTok(parts.input) + ' input · ' + fmtTok(parts.output) + ' output · ' +
        fmtTok(parts.cacheWrite) + ' cache write · ' + fmtTok(parts.cacheRead) + ' cache read' + status +
        (failed ? ' · some transcripts could not all be read, so these are at least the last counts ' : '')),
      again
    ]);
    renderKPIs(k);
    renderShare(d.weeklyProjectShare);
    renderRecent(d.recentActivity || []);
    renderProjects(d.projects || [], d.dailySeries || []);
    put('spend-daily', [stackedBars(d.dailySeries || [], d.series || [], 'Tokens per day', function (b) { return dateLabel(b.date); })].concat(legend(d.series || [], d.dailySeries || [])));
    renderSessions(d.biggestSessions || []);
    renderModels(d.modelsByService || []);
    put('spend-weekly', [stackedBars(d.weeklySeries || [], d.series || [], 'Tokens per week by model', function (b) {
      return dateLabel(b.date) + (b.partial ? '*' : '');
    }, true)].concat(legend(d.series || [], d.weeklySeries || []), [note('* a week the range or today cuts short. Mythos keeps its own series even at zero.')]));
    renderComposition(d.compositionByService || []);
    renderLimits();
    renderCoverage(d);
  }

  function tile(label, value, sub) {
    return el('div', { class: 'tile' }, [
      el('span', { class: 'tile-label', text: label }),
      el('span', { class: 'tile-value', text: fmtTok(value), title: fmtExact(value || 0) + ' tokens' }),
      sub ? el('span', { class: 'tile-sub', text: sub }) : null
    ]);
  }
  function renderKPIs(k) {
    put('spend-kpis', [
      tile('Claude', k.claude), tile('Opus', k.opus), tile('Fable', k.fable),
      tile('Mythos', k.mythos, 'always counted on its own'),
      tile('Codex', k.codex, k.codexAutoReview ? 'incl. ' + fmtTok(k.codexAutoReview) + ' auto-review' : 'incl. auto-review'),
      tile('agy', k.agy, k.agyCompaction ? 'incl. ' + fmtTok(k.agyCompaction) + ' compaction' : 'incl. compaction'),
      tile('Output', k.output, 'all services'),
      tile('Redacted', k.redacted, 'model name withheld'),
      tile('Unclassified', k.unclassified, 'no model recorded')
    ]);
  }

  // shareBar is one 100% bar of labelled parts, each with its own colour class.
  function shareBar(parts, label) {
    var total = parts.reduce(function (a, p) { return a + p.value; }, 0);
    var svg = sv('svg', { class: 'share-bar', role: 'img', 'aria-label': label });
    var x = 0;
    parts.forEach(function (p) {
      if (!p.value || !total) { return; }
      var w = p.value / total * 100;
      svg.appendChild(sv('rect', { x: pctAttr(x), y: 0, width: pctAttr(Math.max(w - 0.2, 0.15)), height: '100%', class: 'seg ' + p.cls }, [
        sv('title', { text: p.label + ': ' + fmtTok(p.value) + ' (' + fmtShare(p.value, total) + ')' })
      ]));
      x += w;
    });
    return svg;
  }
  function swatchList(parts, total) {
    return el('ul', { class: 'swatches' }, parts.map(function (p) {
      return el('li', null, [el('span', { class: 'swatch ' + p.cls, 'aria-hidden': 'true' }), el('span', { text: p.label }),
        total ? el('span', { class: 'muted', text: fmtShare(p.value, total) }) : null]);
    }));
  }
  function renderShare(ws) {
    if (!ws || !ws.segments || !ws.segments.length) { put('pace-share', [note('No transcript tokens this week yet.')]); return; }
    var parts = ws.segments.map(function (s, i) {
      return { label: s.label, value: s.tokens, cls: s.label === 'Other projects' ? 'cn' : 'c' + (i + 1) };
    });
    put('pace-share', [
      el('div', { class: 'pace-share-head' }, [el('span', { class: 'pace-share-title', text: 'This week by project' }),
        el('span', { class: 'muted small', text: 'token share since Monday, not quota share · ' + fmtTok(ws.total) + ' tokens' })]),
      shareBar(parts, 'Token share by project this week'),
      swatchList(parts, ws.total)
    ]);
  }
  function renderRecent(rows) {
    var head = el('div', { class: 'recent-head' }, [el('span', { class: 'recent-title', text: 'Recent transcript activity' }),
      el('span', { class: 'muted small', text: 'tokens written in the last hour; not a list of running sessions' })]);
    if (!rows.length) { put('spend-recent', [head, note('Nothing in the last hour.')]); return; }
    put('spend-recent', [head, el('ul', { class: 'recent-list' }, rows.map(function (r) {
      return el('li', null, [el('span', { class: 'swatch dot ' + (SERVICE_CLASS[r.service] || 'cn'), 'aria-hidden': 'true' }),
        el('span', { class: 'recent-label', text: r.label }), el('span', { class: 'muted small', text: SERVICES[r.service] || r.service }),
        el('span', { class: 'num', text: fmtTok(r.tokens) + '/h', title: fmtExact(r.tokens) + ' tokens in the last hour' })]);
    }))]);
  }

  function sparkline(values) {
    var max = Math.max.apply(null, [1].concat(values));
    var n = Math.max(values.length - 1, 1);
    var pts = values.map(function (v, i) { return (i / n * 100).toFixed(2) + ',' + (19 - v / max * 18).toFixed(2); }).join(' ');
    return sv('svg', { class: 'spark', viewBox: '0 0 100 20', preserveAspectRatio: 'none', 'aria-hidden': 'true' }, [
      sv('polyline', { points: values.length > 1 ? pts : '0,19 100,19', class: 'spark-line', 'vector-effect': 'non-scaling-stroke' })
    ]);
  }
  function renderProjects(rows, days) {
    if (!rows.length) { put('spend-projects', [note('No tokens in this range.')]); return; }
    var total = rows.reduce(function (a, r) { return a + r.tokens; }, 0);
    put('spend-projects', [el('div', { class: 'table-scroll' }, [el('table', { class: 'tbl compact spend-tbl' }, [
      el('thead', null, [el('tr', null, [el('th', { scope: 'col', text: 'Project' }), el('th', { scope: 'col', class: 'spark-col', text: days.length > 1 ? 'Per day' : '' }),
        el('th', { scope: 'col', class: 'num', text: 'Tokens' }), el('th', { scope: 'col', class: 'num', text: 'Share' })])]),
      el('tbody', null, rows.map(function (r) {
        var by = Object.keys(r.byService || {}).map(function (s) { return (SERVICES[s] || s) + ' ' + fmtTok(r.byService[s]); }).join(', ');
        return el('tr', null, [el('td', { class: 'proj-label', text: r.label, title: by }),
          el('td', { class: 'spark-col' }, [days.length > 1 ? sparkline(r.sparkline || []) : null]),
          el('td', { class: 'num', text: fmtTok(r.tokens), title: fmtExact(r.tokens) }),
          el('td', { class: 'num', text: fmtShare(r.tokens, total) })]);
      }))
    ])])]);
  }

  // stackedBars draws one bar per bucket, its series stacked in their fixed
  // order and colours; widths are percentages of the chart, heights pixels.
  function stackedBars(buckets, series, label, xLabel, labelTotals) {
    var H = 150, TOP = 18, BASE = 132;
    var svg = sv('svg', { class: 'chart', height: H + 20, role: 'img', 'aria-label': label });
    if (!buckets.length) { return svg; }
    var top = niceMax(Math.max.apply(null, buckets.map(function (b) { return b.total; })));
    [0, 0.5, 1].forEach(function (f) {
      var y = BASE - f * (BASE - TOP);
      svg.appendChild(sv('line', { x1: 0, x2: '100%', y1: y, y2: y, class: 'grid' }));
      if (f > 0) { svg.appendChild(sv('text', { x: 0, y: y - 3, class: 'axis', text: fmtTok(top * f) })); }
    });
    var n = buckets.length, slot = 100 / n, bw = slot * (n > 40 ? 0.8 : 0.66);
    var every = Math.ceil(n / 8), maxAt = 0;
    buckets.forEach(function (b, i) { if (b.total > buckets[maxAt].total) { maxAt = i; } });
    buckets.forEach(function (b, i) {
      var x = i * slot + (slot - bw) / 2, y = BASE;
      var parts = series.map(function (name, si) { return [name, (b.bySeries || {})[name] || 0, si]; }).filter(function (s) { return s[1]; });
      var tip = [xLabel(b) + ': ' + fmtTok(b.total)].concat(parts.map(function (s) { return s[0] + ' ' + fmtTok(s[1]); }));
      var g = sv('g', { class: 'bar' }, [sv('title', { text: tip.join(' · ') }),
        sv('rect', { x: pctAttr(i * slot), width: pctAttr(slot), y: TOP, height: BASE - TOP, class: 'hit' })]);
      parts.forEach(function (s) {
        var h = s[1] / top * (BASE - TOP);
        y -= h;
        g.appendChild(sv('rect', { x: pctAttr(x), width: pctAttr(bw), y: y.toFixed(2), height: Math.max(h - 1, 0.75).toFixed(2), class: 'seg c' + (s[2] + 1) }));
      });
      svg.appendChild(g);
      if (labelTotals && b.total && (i === maxAt || i === n - 1)) {
        svg.appendChild(sv('text', { x: pctAttr(x + bw / 2), y: Math.max(y - 4, 10), class: 'axis mid', text: fmtTok(b.total) }));
      }
      if (i % every === 0 || i === n - 1) {
        svg.appendChild(sv('text', { x: pctAttr(x + bw / 2), y: H + 14, class: 'axis mid', text: xLabel(b) }));
      }
    });
    return svg;
  }
  function legend(series, buckets) {
    var present = series.filter(function (name) {
      return name === 'Mythos' || buckets.some(function (b) { return (b.bySeries || {})[name]; });
    });
    return [el('ul', { class: 'swatches' }, present.map(function (name) {
      return el('li', null, [el('span', { class: 'swatch c' + (series.indexOf(name) + 1), 'aria-hidden': 'true' }), el('span', { text: name })]);
    }))];
  }

  function renderSessions(rows) {
    if (!rows.length) { put('spend-sessions', [note('No sessions in this range.')]); return; }
    put('spend-sessions', [el('ul', { class: 'big-list' }, rows.map(function (r) {
      var when = parseT(r.lastAt);
      var mostly = r.subagentTokens * 2 > r.tokens ? ', mostly subagents' : r.subagents ? ', ' + r.subagents + ' subagent' + (r.subagents === 1 ? '' : 's') : '';
      return el('li', null, [
        el('div', { class: 'big-main' }, [el('span', { class: 'big-title', text: r.project }), el('span', { class: 'muted small', text: (SERVICES[r.service] || r.service) + ' · ' + r.model + (when ? ', last ' + whenText(when) : '') + mostly })]),
        el('span', { class: 'num', text: fmtTok(r.tokens), title: fmtExact(r.tokens) + ' tokens' })
      ]);
    }))]);
  }

  function renderModels(groups) {
    if (!groups.length) { put('spend-models', [note('No tokens in this range.')]); return; }
    var series = (view.spend && view.spend.series) || [];
    put('spend-models', groups.map(function (g) {
      // Mythos and Redacted always keep a row of their own.
      var own = function (m, i) { return i < 4 || m.tokens / g.total >= 0.01 || m.series === 'Mythos' || m.series === 'Redacted'; };
      var shown = g.models.filter(own);
      var rest = g.models.filter(function (m, i) { return !own(m, i); });
      var restTokens = rest.reduce(function (a, m) { return a + m.tokens; }, 0);
      return el('div', { class: 'model-group' }, [
        el('div', { class: 'model-head' }, [el('span', { class: 'model-svc', text: SERVICES[g.service] || g.service }),
          el('span', { class: 'num', text: fmtTok(g.total), title: fmtExact(g.total) + ' tokens' })]),
        el('ul', { class: 'model-list' }, shown.map(function (m) {
          return el('li', null, [el('span', { class: 'model-name', text: m.model }),
            sv('svg', { class: 'model-bar', 'aria-hidden': 'true' }, [sv('rect', { x: 0, y: 0, height: '100%', width: pctAttr(Math.max(m.tokens / g.total * 100, 0.5)), class: 'seg c' + (series.indexOf(m.series) + 1 || 1) })]),
            el('span', { class: 'num', text: fmtShare(m.tokens, g.total), title: fmtExact(m.tokens) + ' tokens' })]);
        }).concat(rest.length ? [el('li', { class: 'muted small', text: rest.length + ' more, ' + fmtShare(restTokens, g.total) })] : []))
      ]);
    }));
  }

  function renderComposition(rows) {
    var shown = rows.filter(function (r) { return r.total > 0; });
    if (!shown.length) { put('spend-composition', [note('No tokens in this range.')]); return; }
    var bars = el('div', { class: 'comp-rows' }, shown.map(function (r) {
      var parts = COMPONENTS.map(function (c, i) { return { label: c[1], value: r[c[0]] || 0, cls: 'c' + (i + 1) }; });
      return el('div', { class: 'comp-row' }, [el('span', { class: 'comp-svc', text: SERVICES[r.service] || r.service }),
        shareBar(parts, (SERVICES[r.service] || r.service) + ' tokens by kind'),
        el('span', { class: 'muted small comp-note', text: fmtShare(r.cacheRead, r.total) + ' cache read · output ' + fmtShare(r.output, r.total) })]);
    }));
    var table = el('table', { class: 'tbl compact spend-tbl' }, [
      el('caption', { class: 'sr-only', text: 'Share of each kind of token per service' }),
      el('thead', null, [el('tr', null, [el('th', { scope: 'col', text: 'Service' })].concat(COMPONENTS.map(function (c) { return el('th', { scope: 'col', class: 'num', text: c[1] }); })))]),
      el('tbody', null, shown.map(function (r) {
        return el('tr', null, [el('th', { scope: 'row', text: SERVICES[r.service] || r.service })].concat(COMPONENTS.map(function (c) {
          var unreported = c[0] === 'cacheWrite' && r.cacheWriteUnreported;
          return el('td', { class: 'num', text: unreported ? 'not reported' : fmtShare(r[c[0]] || 0, r.total), title: unreported ? null : fmtExact(r[c[0]] || 0) + ' tokens' });
        })));
      }))
    ]);
    put('spend-composition', [bars, swatchList(COMPONENTS.map(function (c, i) { return { label: c[1], cls: 'c' + (i + 1) }; }), 0),
      el('div', { class: 'table-scroll' }, [table])]);
  }

  function renderCoverage(d) {
    var c = d.coverage || {};
    var roots = (c.logicalRoots || []).filter(function (r) { return r.present; });
    var files = roots.reduce(function (a, r) { return a + (r.files || 0); }, 0);
    var from = parseT(c.dateFrom), to = parseT(c.dateTo);
    var bits = ['Tokens are input + cache write + cache read + output as the clients recorded them; nothing is priced.',
      'Read from ' + files + ' files in ' + roots.length + ' sources (' + roots.map(function (r) { return r.name; }).join(', ') + ').',
      c.archiveConfigured ? (c.archivePresent ? 'The transcript archive is included.' : 'The transcript archive is configured but holds no transcript folders.') : 'No transcript archive is configured.'];
    if (from && to) { bits.push('Transcripts from ' + dateText(from) + ' to ' + dateText(to) + '.'); }
    if ((c.cacheWriteUnreported || []).length) { bits.push('Cache write is not reported by ' + c.cacheWriteUnreported.map(function (s) { return SERVICES[s] || s; }).join(' and ') + '.'); }
    if (c.skippedLines || c.skippedFiles || c.quarantined || c.ambiguousForks) {
      bits.push('Skipped ' + (c.skippedLines || 0) + ' lines and ' + (c.skippedFiles || 0) + ' files; ' + (c.quarantined || 0) + ' counter jumps set aside; ' + (c.ambiguousForks || 0) + ' ambiguous forks.');
    }
    if (c.cacheNotWritten) { bits.push('The count could not be saved; it is counted again after a restart.'); }
    bits.push('Times in ' + d.timezone + '.');
    put('spend-coverage', [document.createTextNode(bits.join(' '))]);
  }

  // ---- pace -------------------------------------------------------------------

  function renderPaceError(err) {
    var msg = err && err.message ? err.message : String(err);
    put('pace-hero', [el('p', { class: 'pace-headline', text: /HTTP 404/.test(msg) ? 'Spend & Pace is served by the Linux app only.' : 'Quota history could not be read: ' + msg })]);
    put('pace-curve', []);
    view.pace = null;
    renderLimits();
  }

  // windows lists every account window the caches hold, with a title that
  // names the provider, the slot and the window.
  function windows(p) {
    var out = [];
    Object.keys(SERVICES).forEach(function (svc) {
      var prov = (p && p.providers && p.providers[svc]) || {};
      (prov.accounts || []).forEach(function (a) {
        (a.windows || []).forEach(function (w) {
          if (w.state === 'no_data') { return; }
          out.push({ key: svc + ' ' + a.label + ' ' + w.name, title: SERVICES[svc] + ' ' + a.label + ' · ' + w.label, svc: svc, account: a, w: w });
        });
      });
    });
    return out;
  }
  // defaultPick is the window to show first: the one that runs dry soonest,
  // else one at its limit, else the active Claude account's weekly window.
  function defaultPick(list) {
    var dry = list.filter(function (x) { return x.w.projection.status === 'runs_dry'; })
      .sort(function (a, b) { return parseT(a.w.projection.runsDryAt) - parseT(b.w.projection.runsDryAt); });
    if (dry.length) { return dry[0]; }
    var full = list.filter(function (x) { return x.w.projection.status === 'exhausted'; });
    if (full.length) { return full[0]; }
    var weekly = list.filter(function (x) { return x.account.active && x.w.durationS === 604800; });
    return weekly[0] || list.filter(function (x) { return x.account.active; })[0] || list[0];
  }

  function headline(x) {
    var w = x.w, p = w.projection, reset = parseT(w.resetsAt), now = Date.now();
    var resetText = reset ? 'resets ' + whenText(reset) : 'no reset time reported';
    var slope = typeof p.slopePerHour === 'number' ? (Math.round(p.slopePerHour * 10) / 10) + ' pp/h' : '';
    var read = w.observedAt ? 'read ' + ago(w.ageSeconds) : '';
    switch (p.status) {
      case 'runs_dry':
        return p.overdue ? [x.title + ' was due to run dry ' + whenText(parseT(p.runsDryAt)) + '.', 'No newer reading yet · ' + read]
          : [x.title + ' runs dry ' + whenText(parseT(p.runsDryAt)) + '.', fmtDur(reset - parseT(p.runsDryAt)) + ' before its reset · ' + fmtPct(w.pct) + ' used, rising ' + slope + ' · ' + read];
      case 'clears_reset':
        return [x.title + ' lasts until it ' + resetText + '.', fmtPct(w.pct) + ' used, rising ' + slope + ' · ' + fmtDur(reset - now) + ' to the reset · ' + read];
      case 'exhausted':
        return [x.title + ' is at its limit.', fmtPct(w.pct) + ' used · ' + resetText + ' · ' + read];
      case 'flat':
        return [x.title + ' is not rising.', fmtPct(w.pct) + ' used · ' + resetText + ' · ' + read];
      case 'insufficient_span':
        return [x.title + ': ' + fmtPct(w.pct) + ' used.', 'Not enough rising readings yet to forecast (15 minutes needed) · ' + resetText + ' · ' + read];
      case 'stale':
        return [x.title + ': no current reading.', 'The last one, ' + fmtPct(w.pct) + ', was ' + read.replace('read ', '') + '; too old to forecast · ' + resetText];
      case 'expired_reset':
        return [x.title + ' has reset since its last reading.', 'Its use since the reset is unknown until the next reading.'];
      case 'missing_reset':
        return [x.title + ': ' + fmtPct(w.pct) + ' used, rising ' + slope + '.', 'The provider reports no reset time, so no date is forecast · ' + read];
    }
    return [x.title + ': no readings.', ''];
  }

  function renderPace() {
    var list = windows(view.pace);
    if (!list.length) {
      put('pace-hero', [el('p', { class: 'pace-headline', text: 'No quota readings yet.' }),
        el('p', { class: 'muted small', text: 'Quota history is recorded from the usage checks this dashboard and auto-switch run.' })]);
      put('pace-curve', []);
      renderLimits();
      return;
    }
    var pick = list.filter(function (x) { return x.key === view.pick; })[0] || defaultPick(list);
    view.pick = pick.key;
    var h = headline(pick), urgent = pick.w.projection.status === 'runs_dry' || pick.w.projection.status === 'exhausted';
    put('pace-hero', [el('p', { class: 'pace-headline' + (urgent ? ' urgent' : ''), text: h[0] }), el('p', { class: 'muted small', text: h[1] })]);
    var select = el('select', { id: 'pace-pick', 'aria-label': 'Window shown' }, list.map(function (x) {
      return el('option', { value: x.key, text: x.title + (x.account.active ? ' (active)' : '') });
    }));
    select.value = pick.key;
    select.addEventListener('change', function () { view.pick = select.value; renderPace(); });
    put('pace-curve', [el('div', { class: 'pace-curve-head' }, [el('label', { for: 'pace-pick', class: 'pace-curve-title', text: 'Window' }), select,
      el('span', { class: 'muted small', text: 'readings ' + (pick.w.curve || []).length + (pick.w.resetsAt ? ' · this reset cycle' : '') })]),
      paceChart(pick)]);
    renderLimits();
  }

  // paceChart: the window's readings this cycle, the even pace from its start
  // to its reset, and the projection to 100% or to the reset.
  function paceChart(x) {
    var w = x.w, p = w.projection;
    var pts = (w.curve || []).map(function (c) { return [parseT(c.t), c.pct]; }).filter(function (c) { return c[0] !== null; });
    var reset = parseT(w.resetsAt), dur = (w.durationS || 0) * 1000, now = Date.now();
    var x0 = reset && dur ? reset - dur : (pts.length ? pts[0][0] : now - 864e5);
    var x1 = reset || Math.max(now, pts.length ? pts[pts.length - 1][0] : now) + 36e5;
    if (pts.length && pts[0][0] < x0) { x0 = pts[0][0]; }
    if (x1 <= x0) { x1 = x0 + 36e5; }
    var H = 150, TOP = 10, BASE = 130;
    var X = function (t) { return Math.max(0, Math.min(1000, (t - x0) / (x1 - x0) * 1000)); };
    var Y = function (v) { return BASE - Math.min(Math.max(v, 0), 100) / 100 * (BASE - TOP); };
    var outer = sv('svg', { class: 'chart pace-chart', height: H + 18, role: 'img', 'aria-label': x.title + ' readings and forecast' });
    [0, 50, 100].forEach(function (v) {
      outer.appendChild(sv('line', { x1: 0, x2: '100%', y1: Y(v), y2: Y(v), class: 'grid' }));
      if (v) { outer.appendChild(sv('text', { x: 0, y: Y(v) - 3, class: 'axis', text: v + '%' })); }
    });
    var plot = sv('svg', { x: 0, y: 0, width: '100%', height: H, viewBox: '0 0 1000 ' + H, preserveAspectRatio: 'none' });
    if (reset && dur) {
      plot.appendChild(sv('line', { x1: X(x0), y1: Y(0), x2: X(reset), y2: Y(100), class: 'pace-even', 'vector-effect': 'non-scaling-stroke' }));
    }
    if (pts.length) {
      var line = pts.map(function (c) { return X(c[0]).toFixed(1) + ',' + Y(c[1]).toFixed(1); });
      plot.appendChild(sv('path', { d: 'M' + X(pts[0][0]).toFixed(1) + ',' + BASE + ' L' + line.join(' L') + ' L' + X(pts[pts.length - 1][0]).toFixed(1) + ',' + BASE + ' Z', class: 'pace-area' }));
      plot.appendChild(sv('polyline', { points: line.join(' '), class: 'pace-line', 'vector-effect': 'non-scaling-stroke' }));
      var last = pts[pts.length - 1];
      var end = null;
      if (p.status === 'runs_dry') { end = [parseT(p.runsDryAt), 100]; }
      if (p.status === 'clears_reset' && reset) { end = [reset, last[1] + p.slopePerHour * (reset - last[0]) / 36e5]; }
      if (end) {
        plot.appendChild(sv('line', { x1: X(last[0]), y1: Y(last[1]), x2: X(end[0]), y2: Y(end[1]), class: 'pace-proj' + (p.status === 'runs_dry' ? ' dry' : ''), 'vector-effect': 'non-scaling-stroke' }));
      }
    }
    if (now > x0 && now < x1) {
      plot.appendChild(sv('line', { x1: X(now), x2: X(now), y1: TOP, y2: BASE, class: 'pace-now', 'vector-effect': 'non-scaling-stroke' }));
    }
    outer.appendChild(plot);
    if (pts.length) {
      var lp = pts[pts.length - 1];
      outer.appendChild(sv('circle', { cx: pctAttr(X(lp[0]) / 10), cy: Y(lp[1]), r: 4, class: 'pace-dot' }, [sv('title', { text: fmtPct(lp[1]) + ' at ' + whenText(lp[0]) })]));
    }
    // Ticks at the server's midnights, or at whole hours of its clock.
    var days = Math.round((x1 - x0) / 864e5);
    var step = 36e5 * Math.max(1, Math.round((x1 - x0) / 36e5 / 6));
    var ticks = [];
    if (days >= 2) {
      for (var n = dayNum(x0) + 1; midnight(n) < x1; n++) { ticks.push(midnight(n)); }
    } else {
      for (var t = Math.ceil((x0 + offsetAt(x0)) / step) * step - offsetAt(x0); t < x1; t += step) { ticks.push(t); }
    }
    ticks.forEach(function (t) {
      var w = wall(t);
      outer.appendChild(sv('text', { x: pctAttr(X(t) / 10), y: H + 12, class: 'axis mid', text: days >= 2 ? DAYS[w.getUTCDay()] : pad(w.getUTCHours()) + ':00' }));
    });
    if (reset && dur) { outer.appendChild(sv('text', { x: '100%', y: Y(100) + 12, class: 'axis end', text: 'even pace' })); }
    return outer;
  }

  // ---- limits & resets ------------------------------------------------------------

  var STATE_WORDS = { stale: 'too old to forecast', expired_reset: 'reset since the reading', no_data: 'no readings' };
  var FORECAST = {
    runs_dry: function (p) { return (p.overdue ? 'was due to run dry ' : 'runs dry ') + whenText(parseT(p.runsDryAt)); },
    clears_reset: function () { return 'lasts to its reset'; },
    exhausted: function () { return 'at its limit'; },
    flat: function () { return 'not rising'; },
    insufficient_span: function () { return 'too few readings'; },
    stale: function () { return 'no current reading'; },
    expired_reset: function () { return 'unknown until the next reading'; },
    missing_reset: function () { return 'no reset reported'; },
    no_data: function () { return '—'; }
  };
  function renderLimits() {
    var p = view.pace, s = view.spend;
    var kids = [];
    var rows = [];
    var failed = [];
    Object.keys(SERVICES).forEach(function (svc) {
      var prov = p && p.providers && p.providers[svc];
      if (!prov) { return; }
      if (prov.state === 'error') { failed.push(SERVICES[svc]); return; }
      prov.accounts.forEach(function (a) {
        if (a.state === 'error' && !a.windows.length) { rows.push([SERVICES[svc] + ' ' + a.label, 'the last usage check failed', '', '', '', '']); }
        a.windows.forEach(function (w) {
          var reset = parseT(w.resetsAt);
          rows.push([SERVICES[svc] + ' ' + a.label + (a.active ? ' (active)' : ''), w.label,
            w.state === 'expired_reset' ? 'unknown' : fmtPct(w.pct),
            reset ? (reset > Date.now() ? 'in ' + fmtDur(reset - Date.now()) : 'passed') : '—',
            w.observedAt ? ago(w.ageSeconds) + (a.state === 'error' ? ' (last check failed)' : STATE_WORDS[w.state] ? ' (' + STATE_WORDS[w.state] + ')' : '') : '—',
            (FORECAST[w.projection.status] || FORECAST.no_data)(w.projection)]);
        });
      });
    });
    kids.push(el('h3', { class: 'spend-h3', text: 'Current meters and forecast' }));
    if (!p) {
      kids.push(note('Quota readings are not loaded.'));
    } else if (!rows.length) {
      kids.push(note('No quota readings are stored yet.'));
    } else {
      kids.push(el('div', { class: 'table-scroll' }, [el('table', { class: 'tbl compact spend-tbl' }, [
        el('thead', null, [el('tr', null, ['Account', 'Window', 'Used', 'Resets', 'Read', 'Forecast'].map(function (h) { return el('th', { scope: 'col', text: h }); }))]),
        el('tbody', null, rows.map(function (r) { return el('tr', null, r.map(function (c) { return el('td', { text: c }); })); }))
      ])]));
    }
    if (failed.length) { kids.push(el('p', { class: 'notice notice-warn', text: 'The quota caches of ' + failed.join(' and ') + ' could not be read; the others are shown.' })); }
    kids.push(el('h3', { class: 'spend-h3', text: 'Measured history' }));
    var hist = [];
    Object.keys(SERVICES).forEach(function (svc) {
      var h = p && p.providers && p.providers[svc] && p.providers[svc].historicalLimits;
      if (!h || h.state !== 'observed') { return; }
      hist.push(SERVICES[svc] + ' quota history of all accounts since ' + dateText(parseT(h.since)) + ': ' + h.meters.map(function (m) {
        return m.label + ' reached 100% in ' + m.hits + ' of ' + m.cycles + ' reset cycle' + (m.cycles === 1 ? '' : 's');
      }).join('; ') + '.');
    });
    var rl = s && s.rateLimitHistory;
    if (rl && rl.state === 'observed') {
      hist.push('Codex transcripts in this range: ' + rl.windows.map(function (w) {
        return w.cycles + ' ' + w.label + ' window' + (w.cycles === 1 ? '' : 's') + (w.limit ? ' of ' + w.limit : '') + ', ' + w.hits + ' of them used up';
      }).join('; ') + '.');
    }
    if (!hist.length) { hist.push('Unavailable: no limit was recorded yet. Readings before quota history started are not known, and are not counted as 0.'); }
    kids.push(el('ul', { class: 'hist-list' }, hist.map(function (t) { return el('li', { text: t }); })));
    kids.push(note('Forecasts use one window\u2019s own readings only: never another account\u2019s, and never token counts.'));
    put('spend-limits', kids);
  }

  renderRange();
  page.register({ enter: enter, leave: leave });
})();
