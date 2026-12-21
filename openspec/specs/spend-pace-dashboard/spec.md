# spend-pace-dashboard Specification

## Purpose

Defines the Linux-only authenticated Spend & Burn-Pace HTTP endpoints and CSP-compliant responsive
dashboard tab inside `tycswap` across Claude, Codex, and `agy`.

## Requirements

### Requirement: Spend API enforces auth, exact integer reconciliation, and honest cold/warm states

`GET /api/spend` (`//go:build linux`, behind Host `421`, auth `401`, cookie+CSRF `403`, bearer,
`no-store`) SHALL accept `range=24h|7d|30d|all` (default `7d`, `400` after auth), return `202` cold
empty vs `200` complete/stale, reconcile `weekly == daily == service == 4 components` in exact
integers (local-TZ Monday weeks), keep `mythos` permanent, omit currency, and emit sanitized
logical provenance.

#### Scenario: Fetching spend data satisfies auth, reconciliation, and privacy invariants

- **WHEN** clients call `GET /api/spend` with invalid Host (`421`), no auth (`401`), cookie without
  `X-CSRF-Token` (`403`), invalid range (`400`), cold empty cache (`202`), or warm cache (`200`)
- **THEN** exact status codes return, weekly/daily/service/component integer sums reconcile before
  rounding (handling DST, Sunday 23:30 UTC -> Monday local TZ, and sub-0.5% composition segments),
  `mythos` stays separate from `"Other"`, and zero emails, raw paths, aliases, prompts, or currency
  fields appear

### Requirement: Pace API reads pre-AsOf cached quotas with zero network, CLI, or refresh side effects

`GET /api/spend/pace` (`//go:build linux`, behind the same auth/CSRF chain) SHALL use an injected
cache-only reader reading observed values **before** `oauth.AsOf` with zero network calls, CLI
probes, or background refreshes (including `agy` and `codex`), emitting opaque labels, reported
windows, percentages, resets, as-of times, isolated states (`ok`, `stale`, `expired_reset`,
`unavailable`, `error`), and separate historical limits.

#### Scenario: Read-only quota inspection isolates failures and preserves expired-reset unknowns

- **WHEN** `GET /api/spend/pace` runs with counting fake network/CLI/refresh spies against caches
  containing a fresh meter, a passed `resetsAt <= now`, a stale last-good error, a Fable-only
  account, and an unavailable provider
- **THEN** spies record zero network/CLI/background-refresh calls even after the response completes,
  expired resets report `expired_reset` (unknown, NOT `0%`), Fable never fabricates Mythos, failing
  providers stay isolated without raw error strings, and healthy providers render normally

### Requirement: Burn-pace runs-dry forecasts follow one deterministic mathematical rule

`GET /api/spend/pace` SHALL project *"runs dry"* strictly from first and last validated samples in
the latest non-decreasing run of one `(generation, meter, reset)` spanning `>= 15 min` within
freshness bounds (restarting on drop/reset change; never averaging accounts or inferring from token
share). Fresh `100%` -> `exhausted`; `runsDryAt <= resetsAt` projects the time; `> resetsAt`
reports clearing reset; other states return explicit reasons with no projected instant.

#### Scenario: Deterministic projection math matches exact acceptance thresholds

- **WHEN** one active generation meter records `40%` at `10:00` and `50%` at `10:30` (`20 pp/h`,
  projected exhaustion `13:00`) against reset instants at `12:00`, `13:00`, and `14:00`
- **THEN** `12:00` reports reaching reset first, `13:00` and `14:00` report projected runs-dry at
  `13:00` (with explicit tie rule `<=`), and spans `< 15 min` or drops return no fabricated instant

### Requirement: Spend & Pace tab complies with strict CSP, privacy chrome, and responsive layout

`tycswap`'s web UI SHALL add a lazy-loaded **Spend & Pace** tab beside `Dashboard`, `Auto`,
`Sessions`, `Settings`, and `Guide` via external `/static/spend.js` under strict CSP (`style-src
'self'; script-src 'self'`, zero inline styles/`el.style.*`/inline scripts/CDN), writing text via
safe DOM/SVG text nodes, anonymizing global identity chrome while active, cancelling polls on exit,
and fitting `360px` and desktop in both themes.

#### Scenario: Switching between Dashboard and Spend & Pace stays CSP-clean and responsive

- **WHEN** a user navigates via click, keyboard, or URL hash between `Dashboard` and `Spend & Pace`
  (including from the Windows tray) at `360px` and desktop widths in light and dark themes
- **THEN** zero CSP violations occur, global identity chrome is anonymized while Spend & Pace is
  active and restored on exit, `Dashboard` SSE stays intact, weekly project bar is labeled as token
  share, recent transcript activity is distinct from live running processes, and all visual
  sections render with zero horizontal overflow
