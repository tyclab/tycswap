# Tasks

## 1. Read-Only Linux Endpoints and `web.Deps` Wiring

- [x] 1.1 Add narrow `SpendSource` and `PaceSource` interfaces (Linux-only, carried by the embedded `web.SpendDeps`, empty off Linux, because `internal/web` still builds for Windows) beside `internal/web/web.go`'s `Deps` (preserving `internal/web/web.go:4-11`'s import boundary: no `core`, `tui` or `cli`) and wire Linux-only (`//go:build linux`) implementations in `internal/cli/webcmd.go` reading `internal/spend` and pre-`AsOf` cached quotas + `quota-history-sampling` with zero network/CLI/background-refresh side effects.
- [x] 1.2 Implement `GET /api/spend` in `internal/web/spend_linux.go` (`//go:build linux`): `range=24h|7d|30d|all` (default `7d`, `400` after auth), `202` cold empty vs `200` complete/stale + retryable failed state, exact integer reconciliation (`weekly == daily == service == 4 components`), local-TZ half-open Monday weeks (DST/year boundaries, rolling 24h vs calendar 7d/30d vs full All), KPI set (Claude, Opus, Fable, permanent Mythos, Codex incl. auto-review, `agy` incl. compaction, Output, Redacted, Unclassified), 100% composition with sub-0.5% precision, weekly project token-share bar, projects with sparklines, recent transcript activity (distinct from running processes), biggest sessions, and sanitized logical coverage provenance.
- [x] 1.3 Implement `GET /api/spend/pace` in `internal/web/pace_linux.go` (`//go:build linux`): pre-`AsOf` cache-only reads across Claude, Codex, and `agy`, deterministic runs-dry rule (`>= 15 min` non-decreasing run, `<= resetsAt` tie rule, `40% @ 10:00 -> 50% @ 10:30` = `20 pp/h` / `13:00` acceptance case, fresh `100%` exhausted, explicit reasons for sparse/flat/stale/expired/missing), isolated provider errors, genuine Fable vs Mythos distinction, separate `historicalLimits` (quota-history cycles and hits per window, or explicit `unavailable`; Codex transcript `rate_limits` are served by `/api/spend` as `rateLimitHistory`, since reading them here would start a transcript scan), and positive privacy DTO filtering.
- [x] 1.4 Register `GET /api/spend` and `GET /api/spend/pace` on the inner `api` mux in `internal/web/handlers.go` (preserving Host `421`, auth `401`, cookie+CSRF `403`, remote bearer, method checks, `Cache-Control: no-store`, and `requireCookie` on `/static/spend.js`).

## 2. CSP-Compliant Responsive Spend & Pace Tab (`internal/web/static`)

- [x] 2.1 Add the **Spend & Pace** tab beside `Dashboard`, `Auto`, `Sessions`, `Settings`, and `Guide` in `internal/web/static/index.html`, `app.js`, and `testdata/navigation.cjs`, loading external `/static/spend.js` under strict CSP (`style-src 'self'; script-src 'self'` — zero inline `style=`, zero `el.style.*`, zero inline script/handlers, zero CDN).
- [x] 2.2 Implement `internal/web/static/spend.js` and CSS classes in `style.css` using SVG geometry attributes + DOM text nodes only: runs-dry pace curve with explicit selected account/meter label, weekly project **token-share** bar, recent-activity strip, `24h`/`7d`/`30d`/`All` switcher, KPI cards (Mythos permanent), weekly & daily stacked model charts, 100% service composition bars + accessible precision table, Projects sparklines, Biggest sessions, Models by service, `Limits & Resets` cards (as-of freshness, honest unknown/stale/unavailable states), and coverage footer.
- [x] 2.3 Implement lazy loading, single-flight progress polling on `202` with bounded backoff and cancellation on tab exit/`document.hidden`, stale-response rejection on rapid range switches, independent spend vs pace error rendering, and global identity-chrome anonymization while Spend & Pace is active (including initial hash entry and SSE ticks, restoring cleanly on exit).
- [x] 2.4 Verify responsive layout and header wrapping (`headerlayout_test.go`) down to `360px` width and desktop in both light and dark themes (tray browser entry is the same page and `#spend` hash entry; the Windows tray itself was not run).

## 3. Privacy, Auth, Math, and Platform Verification

- [x] 3.1 Add comprehensive tests in `internal/web/spend_linux_test.go`, `pace_linux_test.go` and `spendjs_linux_test.go` (Linux-only: the shared `auth_test.go`, `remote_test.go` and `server_test.go` also build for Windows; the `auth_test.go` route walk already covers the new routes) plus `testdata/navigation.cjs` and `testdata/dashboard-layout.html` covering: `421`/`401`/`403` (incl. query-only CSRF)/valid cookie+CSRF/bearer/`400`/`405`/`no-store`/CSP; counting spies proving zero network/CLI/background refreshes on `/api/spend/pace` (incl. post-response); exact integer reconciliation, DST & Sunday 23:30 UTC -> Monday Berlin week, 96-day span, sub-0.5% segment display; deterministic pace math (`12:00`/`13:00`/`14:00` reset cases, `< 15 min`, drop reset, overdue prediction, sleep across reset, expired reset != `0%`, isolated provider failure, Fable-without-Mythos); synthetic canary privacy checks across every string field through cache, API, and rendered DOM/SVG.
- [x] 3.2 Verify per `AGENTS.md`: targeted `go test` on `./internal/web/...`, `./internal/cli/...`, `./internal/spend/...`, `make fmt`, `go vet ./...`, `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...`, `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/tycswap`, `GOOS=windows go list -deps ./cmd/tycswap` (confirming Windows tray invariance), Darwin vet until `drop-macos` lands, static Linux amd64/arm64 builds, `make release-check`, `gitleaks dir openspec/`, and `openspec validate spend-pace-dashboard --strict`.

## Review round 2

- [x] R2.1 Rolling ranges used rounded quarter hours: ranges are `[from, asOf)` to the second (the engine keeps the last two days to the second, spend-ingestion R2.22).
- [x] R2.2 A project's recent activity took the session's last time: each project's own last second.
- [x] R2.3 All started at the first token day: it starts at the first token or rate-limit reading.
- [x] R2.4 Codex subagents split from their root: fixed at the cause, the session id is the thread id (spend-ingestion R2.7).
- [x] R2.5 Codex limit identities collapsed: rate-limit cycles are kept per limit id and shown with it.
- [x] R2.6 A reading without a reset counted as a cycle: only readings with a reset time count.
- [x] R2.7 A poll fabricated a reading for an omitted meter or after a failed history write: the usage table keeps each fetch's windows, and the fetch adds only its own reading of the windows it reported.
- [x] R2.8 The current series was chosen by meter name: windows are meter, scope and length.
- [x] R2.9 A forecast crossing a reset change in one rounded cycle: not a defect; a run is one quota-history cycle, whose five minutes absorb the seconds a provider's reset time wanders, and a real reset is another cycle whose drop restarts the run.
- [x] R2.10 Readings above 100% and up to 60 s ahead were accepted, before selection and in hit counts: readings are 0 to 100%, never after now, validated before selection and counting; the 60 s tolerance is gone.
- [x] R2.11 The quota adapter ignored last-good values and hid unreadable history: it passes the last fetch's windows, and an unreadable history file is the provider's error.
- [x] R2.12 An account email toast could show over Spend & Pace: notifications are hidden while the tab is open.
- [x] R2.13 Labels were filtered negatively: positive filter (letters, digits, spaces and a few marks; no path, opaque id or session-profile name).
- [x] R2.14 "updating…" without another read, and old pace readings after showing the page again: an updating count is polled, and showing the page reads both routes.
- [x] R2.15 A failed range switch left the previous range's figures: they are cleared.
- [x] R2.16 No retryable failed state: `state` `incomplete` with "Read again" (`?rescan=1`).
- [x] R2.17 A small Mythos model disappeared into "more": Mythos and Redacted rows are always shown.
- [x] R2.18 Times were formatted in the browser's zone: both routes carry the server zone's offsets and the page uses them.
- [x] R2.19 The pace test slept and counted calls: the reader test now proves no goroutine is started.
