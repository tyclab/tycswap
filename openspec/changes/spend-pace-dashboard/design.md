# Design

## Context

Verified real architecture constraints of `tycswap/internal/web`:
- `internal/web/web.go:4-11` forbids `internal/web` from importing `internal/core`, `internal/store`,
  `internal/codex/*`, or `internal/agy/*`; dependencies are injected as narrow interfaces on
  `web.Deps` by `internal/cli/webcmd.go:331-375`.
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
- `reduce-windows-build-to-tray` puts `//go:build linux` on `internal/web` server files.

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
   Add `SpendReader` and `PaceReader` interfaces to `web.Deps` (`//go:build linux` implementations
   in `internal/web/spend_linux.go` and `internal/web/pace_linux.go`, wired from
   `internal/cli/webcmd.go`). `PaceReader` reads identity-guarded observed caches and
   `quota-history-sampling` directly **before** `oauth.AsOf`, never invoking `Snapshot(nil)`,
   `agy/switcher.CachedSnapshot` background refreshes, CLI probes, or account bootstraps.

2. **Explicit positive DTO schemas and label sanitization.**
   - `SpendResponse`: `{ schemaVersion, range, asOf, timezone, hasData, refreshing, lastScanAt,
     lastAttemptAt, ageSeconds, kpis: { total, claude, opus, fable, mythos, codex, agy, output,
     redacted, unclassified, rangeDelta }, weeklySeries[], dailySeries[], compositionByService[],
     weeklyProjectShare[], projects[{ key, label, tokens, sharePct, sparkline[], byService }],
     recentActivity[], biggestSessions[], modelsByService[], coverage }`.
   - `PaceResponse`: `{ schemaVersion, asOf, providers: { claude, codex, agy } }` where each
     provider holds `{ state, accounts[{ slot, active, windows[{ name, scope, durationS, pct,
     resetsAt, fetchedAt, ageSeconds, state, curve[], projection: { status, runsDryAt, slopePerHour,
     reason } }] }], historicalLimits: { state, observedHits[] } }`.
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
