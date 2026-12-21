# Proposal

## Why

With `spend-ingestion` supplying verified Linux-only multi-provider token aggregates and
pre-normalization quota-history samples inside `tycswap`, the operator needs a single unified
**Spend & Pace** tab directly inside `tycswap`'s web dashboard (reachable from the Windows tray
pointing at the configured loopback listener) combining:
1. Burn-pace ergonomics: deterministic *"runs dry"* forecast curve, segmented weekly project
   **token-share** bar, *"Burning now"* recent-activity strip, `24h` / `7d` / `30d` / `All` range
   switching, Projects table with sparklines, Daily stacked bar chart, *Biggest sessions*, and
   Models by service.
2. Structured multi-provider report clarity: KPI cards (Claude total, Opus, Fable, **Mythos**
   permanently separate even when zero, Codex incl. auto-review, `agy` incl. compaction, combined
   Output, plus explicit `Redacted`/`Unclassified` balance), weekly stacked bars by model, 100%
   composition bars per service (preserving sub-0.5% precision in labels/tables), and `Limits &
   Resets` separating measured history, current live meters, and forecast — using observed client
   tokens only with zero fabricated API-dollar prices, strict CSP compliance, and zero-poll
   read-only quota reads.

## What Changes

- Add Linux-only (`//go:build linux`) authenticated read-only HTTP handlers under `internal/web`
  registered on the existing inner `api` mux (preserving `421` Host check, `401` auth, `403`
  cookie+CSRF check, remote bearer auth, and `Cache-Control: no-store`), wired via narrow `web.Deps`
  interfaces in `internal/cli/webcmd.go` (respecting `internal/web/web.go:4-11`'s import boundary:
  no `core`, `tui` or `cli`):
  - `GET /api/spend?range=24h|7d|30d|all`: returns `200` on complete/stale cached snapshot, `202`
    on initial cold empty scan (`refreshing: true, hasData: false`), `400` on invalid range (after
    auth), serving exact-integer reconciled totals, permanent `mythos` series, local-TZ Monday
    weekly & daily stacks, 100% service composition, project sparklines, weekly project token-share
    bar, recent transcript activity (labeled distinctly from live running processes), biggest
    sessions, and logical coverage provenance.
  - `GET /api/spend/pace`: uses a dedicated read-only, cache-only quota+history reader (NEVER
    reusing `Snapshot(nil)` / `oauth.AsOf` / `agy/switcher.CachedSnapshot` background refreshes!),
    returning observed pre-`AsOf` live meters, historical observed rate-limit events (or explicit
    `unavailable` for pre-sampling periods), and deterministic *"runs dry"* projections strictly
    within the active reset cycle.
- Add a lazy-loaded **Spend & Pace** tab alongside the existing `Dashboard`, `Auto`, `Sessions`,
  `Settings`, and `Guide` tabs in `internal/web/static/index.html`, `app.js`, `style.css`, and a
  new external `internal/web/static/spend.js` (strict CSP `style-src 'self'; script-src 'self'` —
  zero inline styles, zero `el.style.*`, zero inline scripts/handlers, zero CDN), suppressing or
  anonymizing global account-identity chrome while Spend & Pace is visible and staying responsive
  down to `360px` width in both themes.

## Capabilities

### New Capabilities

- `spend-pace-dashboard`: Linux-only authenticated Spend & Burn-Pace HTTP APIs and CSP-compliant
  responsive dashboard tab inside `tycswap` with deterministic runs-dry forecasting, permanent
  Mythos separation, read-only zero-poll quota inspection, and strict privacy filtering.

### Modified Capabilities

None.

## Impact

- Go backend: `internal/cli/{webcmd.go,webspend_linux.go,webspend_other.go}`, `internal/web/{web.go,handlers.go,spend_linux.go,pace_linux.go,spend_other.go}`, Linux-only tests (`spend_linux_test.go`, `pace_linux_test.go`, `spendjs_linux_test.go`, `internal/cli/webspend_linux_test.go`) and the browser fixtures `testdata/{navigation.cjs,spend.cjs,dashboard-layout.html}`.
- Frontend assets: `internal/web/static/{index.html,app.js,style.css,spend.js}`.
- Dependency: depends on `spend-ingestion`; preserves Windows tray 19/23 package boundary and all
  existing Dashboard/SSE/remote-tray behavior unchanged.
