# Design

## Context

Verified real architecture constraints of `tycswap/internal/web`:
- `internal/web/web.go:4-11` forbids `internal/web` from importing `internal/core`, `internal/tui`
  and `internal/cli` (it already imports `usage`, `oauth`, `reporting` and others); dependencies are
  injected as narrow interfaces on `web.Deps` by `internal/cli/webcmd.go`.
- `internal/web/handlers.go:48-55,92-105,130-141,189-263` enforces:
  1. Strict CSP: `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; ...`
     — **inline `style="..."` and JS `element.style.*` are blocked by CSP!**
  2. Host check (`421`), bearer OR cookie + `X-CSRF-Token` header on ALL `/api/*` endpoints
     including `GET` (`401` no auth, `403` missing/wrong CSRF even if query param passed), and
     `requireCookie` on `/static/*`.
- `internal/web/state.go:157-191` calls `Snapshot(nil)` which applies `oauth.AsOf` (turning expired
  windows into `0%`) and `providers.NewMultiSnapshotSource` can invoke `agy/switcher.CachedSnapshot`
  which can launch a background refresh (`internal/agy/switcher/switcher.go:318-342`) — so
  `/api/spend/pace` MUST NOT reuse `W/state.go`'s snapshot helper!
- `internal/web/static/index.html:29-50` has 5 tabs (`Dashboard`, `Auto`, `Sessions`, `Settings`,
  `Guide`), puts the account header and sign-in banner outside panels, and is tested by
  `navigation_test.go` (`testdata/navigation.cjs`) and `headerlayout_test.go`.
- `internal/web` still builds for Windows on main (`reduce-windows-build-to-tray` has not landed), so
  shared files must compile there and the Linux-only parts need a no-op counterpart.

## Goals / Non-Goals

**Goals:**
- Deliver the complete combined **Spend & Pace** dashboard (runs-dry curve, weekly project
  token-share bar, Burning now recent-activity strip, `24h`/`7d`/`30d`/`All`, KPI cards with
  permanent Mythos, weekly & daily stacked model charts, 100% per-service composition with sub-0.5%
  precision, Projects sparklines, Biggest sessions, Models by service, `Limits & Resets`, and
  coverage footer) inside `tycswap`'s web UI.
- Obey `style-src 'self'; script-src 'self'` strictly (SVG geometry attributes + CSS classes only;
  zero `style=` or `el.style.*`; zero CDN).
- Guarantee zero network/CLI/refresh side effects on `/api/spend/pace` and exact deterministic
  runs-dry math.
- Define complete, privacy-sanitized positive DTO schemas and handle shared identity chrome
  honestly.

**Non-Goals:**
- Changing `tycswap`'s configured loopback listener bind address or remote-tray store contract.
- Promising whole-document anonymity across the authenticated `Dashboard` tab or `/api/events` SSE
  stream (scope privacy honestly: `/api/spend` & `/api/spend/pace` DTOs and Spend view chrome emit
  no account identity, while `Dashboard` + SSE keep their existing authenticated account views).
- Inferring quota share from token share or fabricating dollar costs.

## Decisions

1. **Dedicated Linux-only `web.Deps` interfaces wired in `internal/cli/webcmd.go`.**
   Add `SpendSource` and `PaceSource` interfaces, carried by an embedded `web.SpendDeps` (Linux:
   both sources and the time zone; elsewhere an empty struct, with a no-op `spendRoutes`), wired
   from `internal/cli/webcmd.go` through `spendDeps` (split the same way). The pace reader reads identity-guarded observed caches and
   `quota-history-sampling` directly **before** `oauth.AsOf`, never invoking `Snapshot(nil)`,
   `agy/switcher.CachedSnapshot` background refreshes, CLI probes, or account bootstraps.

2. **Explicit positive DTO schemas and label sanitization.**
   - `SpendResponse`: `{ schemaVersion, range, asOf, timezone, hasData, refreshing, lastScanAt,
     lastAttemptAt, ageSeconds, kpis: { total, claude, opus, fable, mythos, codex, agy, output,
     redacted, unclassified, rangeDelta }, weeklySeries[], dailySeries[], compositionByService[],
     weeklyProjectShare, projects[{ label, tokens, sparkline[], byService }], recentActivity[],
     biggestSessions[], modelsByService[], rateLimitHistory, coverage }`.
   - `PaceResponse`: `{ schemaVersion, asOf, providers: { claude, codex, agy } }` where each
     provider holds `{ state, accounts[{ label: "#<slot>", active, state, windows[{ name, label,
     durationS, pct, resetsAt, observedAt, ageSeconds, state, curve[], projection: { status,
     runsDryAt, slopePerHour, overdue } }] }], historicalLimits: { state, since, meters[{ label,
     cycles, hits }] } }`.
   - Every label (logical root name, sanitized project basename, model/window allowlist/fallback)
     strips emails, `sessprofile` email-derived directory names, raw machine paths, aliases, raw
     upstream error strings, and prompt text; DOM/SVG writes use `textContent` / text nodes only.

3. **Strict CSP-safe SVG charts + refresh/navigation lifecycle in `/static/spend.js`.**
   - Load `/static/spend.js` via `<script src="/static/spend.js" defer>` (served under
     `requireCookie`). Bridge cleanly into `app.js`'s CSRF-carrying request helper and hash/tab
     navigation (`testdata/navigation.cjs`, `headerlayout_test.go`).
   - Draw all SVG charts using SVG presentation attributes (`x`, `y`, `width`, `height`, `d`,
     `viewBox`, `class`) and CSS classes in `style.css` — ZERO `style="..."` and ZERO `el.style.*`.
   - On first cold visit (`202` with `refreshing: true, hasData: false`), display a scanning state
     and poll status with bounded backoff without re-triggering scans after completion; cancel
     in-flight polls on tab exit or `document.hidden`, reject stale responses if the user switches
     `range`, and handle `/api/spend` and `/api/spend/pace` errors independently.
   - While Spend & Pace tab is active (including initial hash entry), suppress or anonymize global
     account-identity chrome in the header/banner/tooltips/SSE refresh, restoring it cleanly when
     switching back to `Dashboard`.

4. **One deterministic *"runs dry"* algorithm and exact calendar/arithmetic rules.**
   - **Pace math:** For each `(account generation, meter, reset instant)`, take the latest maximal
     non-decreasing validated observation run (excluding out-of-range/future/duplicate timestamps,
     restarting after drops, reset changes, or discontinuities). Fresh `100%` -> `exhausted`. If
     `last.ts - first.ts >= 15 min` and `now - last.ts <= providerFreshnessLimit` and
     `last.pct > first.pct`, compute `slope = (last.pct - first.pct) / hours` and
     `runsDryAt = last.ts + (100 - last.pct) / slope`. If `resetsAt != nil`: `runsDryAt <= resetsAt`
     -> `runs_dry` (`Runs dry <day> ~<HH:MM>`), else `clears_reset`. Otherwise emit the curve with
     explicit reason (`insufficient_span`, `flat`, `stale`, `expired_reset`, `missing_reset`).
     Label the selected curve explicitly when multiple accounts/providers exist.
   - **Time & arithmetic:** Half-open `[start, end)` at one `asOf` instant; rolling 24 hours for
     `24h`, local-TZ calendar days for `7d`/`30d`, full history without mtime cutoff for `All`;
     Monday week boundaries across DST/year transitions (marking partial first/last weeks); exact
     integer sums reconciling `weekly == daily == service == 4 components` before rounding; display
     sub-0.5% composition segments with decimal precision in legends/tables; label weekly project
     bar strictly as **token share** and recent activity distinctly from live running processes.

## Risks / Trade-offs

- **Global chrome anonymization vs Dashboard SSE:** `app.js` updates header elements on `/api/events`
  SSE ticks. *Mitigation:* guard header/banner rendering in `app.js` whenever the Spend & Pace tab
  is active and test with synthetic identity canaries through SSE refresh in browser/DOM tests.
- **Historical limits before first quota poll:** Pre-sampling periods without structured Codex
  `rate_limits` events report `historicalLimits.state = "unavailable"` rather than `0`, avoiding
  false parity claims.

## As built

- Routes: `GET /api/spend` and `GET /api/spend/pace` are registered by `spendRoutes(api)` in
  `spend_linux.go`; `spend_other.go` registers none, so the Windows and macOS builds answer `404`
  and the tab says it is served by the Linux app. `GOOS=windows go list -deps ./cmd/tycswap` is
  unchanged against `origin/main` and holds no `internal/spend` or zstd package.
- Pace reads, per provider, `ReadSequence`/`Slots`, the usage table (`Entries`) and
  `QuotaHistory` from disk only; Codex and agy tables are opened with `usage.NewStore` plus
  `EnableHistory`, without their caches or clients. A panic or read error marks that provider
  `error` without its message.
- Freshness and the longest gap inside a run are `usage.TrustMaxAgeS` (3600 s); the shortest span
  is 15 minutes. A fetch after the last sample that recorded nothing (history skips an unchanged
  reading until `HistoryHeartbeatS`) adds that reading at the fetch time, unless the account's last
  fetch failed. The slope is the run's average, so a long steady run outweighs a recent burst.
- `historicalLimits` counts the reset cycles quota history holds per window label (all accounts of
  the provider) and how many reached 100%. Codex transcript `rate_limits` are counted in
  `/api/spend` as `rateLimitHistory` (cycles by reset rounded to 5 minutes, a hit at a peak of
  100%), because reading them through `spend.Service.Snapshot()` would start a transcript scan from
  the pace route.
- Labels: control characters stripped, at most 64 characters, and anything with `@` or `\`, a
  leading `/` or `~/`, or the session-profile slug form becomes `(hidden)`. Accounts appear only as
  `#<slot>`; session ids never leave the server; subagent sessions roll into their parent.
- The view: `spend.js` reads both routes only while the tab is open and the page visible, polls
  only on `202` (1, 2, 4, 8, then 15 s, at most 30 times, one request at a time), and drops answers
  of an older range by a generation counter. `app.js` exposes `window.tycswapSpendPage`
  (`get`, `register`) and calls `setSpendOpen` from tab selection; while open, the header's account
  strip and the sign-in notice stay empty and SSE renders leave them so.
- Charts are SVG with percentage `x`/`width` and pixel `y`/`height`; colours come from the
  `c1`…`c8` classes over a validated categorical palette with light and dark steps; every chart has
  a legend or a table. At 360 px the page does not scroll sideways; the two wide tables scroll in
  their own `.table-scroll`.
- Tests: `spend_linux_test.go`, `pace_linux_test.go`, `spendjs_linux_test.go` with
  `testdata/spend.cjs` (fake DOM, counting spies on requests and timers), `navigation.cjs`
  (open/close on click, link and hash), `dashboard-layout.html` (the tab names no account), and
  `internal/cli/webspend_linux_test.go`. The shared `auth_test.go` route walk covers the new routes
  on every platform; the other shared tests are left as they are, because spend tests there would
  not build on Windows.
