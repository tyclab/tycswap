# Design

## Context

`tycswap` is a Go 1.27.5 static binary (`CGO_ENABLED=0`) whose sibling OpenSpec changes
`drop-macos` and `reduce-windows-build-to-tray` restrict the Windows build to **19 remote-tray
dependencies / 23 packages** (`//go:build linux` on `internal/atomicfile`, `internal/usage`,
`internal/web`, `internal/store`, `internal/codex/*`, `internal/agy/*`). The Linux/WSL headless
server (`tycswap app --headless`) owns all dashboard state while Windows runs only the remote tray.

Real `tycswap` code constraints verified during review:
- `internal/usage/store.go:25-45,94-130,298-357` holds untyped `map[string]any` in three separate
  cache directories (`<backupDir>/cache`, `<codexDir>/cache`, `<agyDir>/cache`) with no provider
  field; `SetOnChange` also triggers on poll-plan writes and drives `PublishStatusline`
  (`internal/store/store.go:144,172`), while `internal/reporting/cvp.go:213-215` writes auth
  failures outside usage fetches.
- `internal/codex/api/usage.go:62-74,91-117` drops raw duration seconds after classifying windows;
  `internal/agy/api/usage.go:208-276` collapses secondary buckets; `internal/oauth/windows.go:66-93,192-205`
  routes Mythos via Fable when no Mythos meter exists.
- `bufio.Scanner` stops permanently on lines exceeding its max buffer and can emit partial trailing
  lines without trailing `\n`.
- Real archive trees place diverged copies in separate `diverged/` subtrees
  (`<archive>/<provider>/diverged/.../<stem>.<stamp>-<distro>.jsonl` and local
  `~/.local/state/flakelab/state-sync/diverged`), NOT `.diverged*` sibling files; Codex also has
  `~/.codex/archived_sessions/` and child `subagent_history_start_ordinal` offsets; Claude has
  `subagents/*.jsonl`, forks with copied `requestSessionId`, and retired `sessions/*/projects` +
  group profiles.

## Goals / Non-Goals

**Goals:**
- Build a strictly Linux-only (`//go:build linux`) pure-Go `internal/spend` ingestion engine and
  typed pre-normalization quota-history sampler that preserves `reduce-windows-build-to-tray`'s
  exact 19/23 Windows package boundary.
- Guarantee exact event-level reconciliation across all three providers, forks, subagents,
  oversized lines, same-metadata rewrites, sidecar changes, and policy toggles.
- Coordinate cleanly with all 9 active `tycswap` OpenSpec changes without altering account routing,
  strikes, backoff, placement, or statusline semantics.

**Non-Goals:**
- HTTP routes or dashboard UI (handled in `spend-pace-dashboard`).
- Compiling `internal/spend`, `internal/atomicfile`, or `zstd` for Windows.
- Fabricating API-dollar pricing or assuming every transcript belongs to a subscription (label
  totals honestly as observed client tokens when external/API-key usage may exist).

## Decisions

1. **Strict `//go:build linux` boundary across every new file and test.**
   Tag every file in `internal/spend/*_linux.go` (including `*_test.go`), `internal/usage/history_linux.go`,
   and any new server-only path helper with `//go:build linux` (not `!windows`, matching
   `drop-macos` + `reduce-windows-build-to-tray`). Coordinate landing after (or cleanly alongside)
   the platform split so `GOOS=windows go list -deps ./cmd/tycswap` never pulls `internal/spend`,
   `internal/atomicfile`, or `github.com/klauspost/compress/zstd`.

2. **Bounded `bufio.Reader` streaming + pure-Go zstd (`github.com/klauspost/compress/zstd`).**
   Never use `bufio.Scanner`. Read line fragments up to a bounded line cap (e.g. 16 MiB); if a
   record exceeds the cap, drain bytes until `\n`, increment `skippedOversizedLines`, and continue
   reading subsequent records! Commit only records terminated by `\n` and valid JSON (revisiting
   incomplete EOF tails on the next scan). Bound zstd decoder window size and concurrency so peak
   memory stays controlled on multi-gigabyte archives.

3. **Event-level reconciliation and fork/subagent baselining.**
   - **Discovery:** Honor effective `HOME`/XDG via `internal/paths` and `codex/authfile/paths.go`.
     Discover live Claude projects, retired `sessions/*/projects`, group profiles, `subagents/*.jsonl`,
     local `~/.local/state/flakelab/state-sync/diverged`, `~/.codex/sessions`,
     `~/.codex/archived_sessions/**/*.jsonl[.zst]`, local `agy` `.system_generated/logs/transcript_full.jsonl`,
     and—ONLY when `TYCSWAP_SPEND_ARCHIVE_DIR` is set—the archive's `claude/`, `codex/`, `agy/`
     trees including their `diverged/` subtrees. Deduplicate path aliases without following
     arbitrary symlinks.
   - **Claude:** Group copies by conversation UUID/lineage; select one representative per
     equivalent copy set and reconcile events across continuations, forks (copied `requestSessionId`),
     and `subagents/*.jsonl` by `(origin, message.id, requestId)` keeping the largest complete usage
     vector with stable timestamp and explicit missing-ID rules. Never allow a trailing partial
     record to erase usage; ignore `cost-state`; preserve trustworthy model metadata across matching
     copies; put `claude-mythos-*` permanently in `Mythos` and `[REDACTED:...]` in `Redacted`.
   - **Codex:** Compute cumulative deltas (`fresh = input - cached`, `cached` inside `input`,
     `reasoning` inside `output`) BEFORE range filtering. Validate every counter (input, cached,
     output, reasoning, nulls, resets, overflow) and quarantine impossible spikes without adopting
     the corrupt spike as the new baseline. Baseline diverged archive forks recursively by comparing
     stable event sequences (tolerant of redaction, flagging ambiguity). Respect
     `subagent_history_start_ordinal` child offsets. Track turn-context model/project changes,
     auto-review, and observed `rate_limits` events even when token delta is zero.
   - **`agy`:** Prefer intact local `transcript_full.jsonl` over archive copy on tie or redaction;
     deduplicate by `(conversation, step, origin)`; count disjoint measured `DONE` `CHECKPOINT`
     records once under `compaction`; keep unreported `cacheWrite` distinct from `0`; keep
     canceled/error/unmeasured rows explicit; never add `conversation_summaries.db` residuals.

4. **Coherent private versioned cache keyed on source policy.**
   Store the cache privately under `tycswap`'s local cache dir (verifying parent path containment
   and rejecting any path inside `TYCSWAP_SPEND_ARCHIVE_DIR` even via symlinks). Key cache
   generations on `(allowedRoots, parserVersion, timezone, lineage)`. Track copy-group membership
   and sidecar metadata (`.meta.json`) dependencies so changing any member or sidecar recomputes
   the group. For exact equivalence against same-size/same-mtime replacements, verify fast content
   digests/change signals (documenting exact warm-scan I/O vs freshness tradeoff). Store minimal
   timed numeric slices (e.g. hourly/event-bucketed counts + latest event timestamp per session) so
   rolling 24h queries and query-time activity computation stay accurate as wall clock advances
   without storing raw message content or stale `"active"` booleans. Check source policy BEFORE
   returning any memory/disk last-good snapshot and reject stale in-flight scan publications after
   policy changes; distinguish transient mount errors from deletions before pruning.

5. **Pre-normalization typed quota-history sampler with opaque generation identity.**
   Capture typed observations directly inside each provider's successful committed usage fetch path
   (Claude `reporting`/`store`, Codex `codex/usagecache`, `agy` `agy/usagecache`) **before** lossy
   normalization (keeping Codex duration seconds, `agy` bucket identity, and Claude raw `Scoped`
   meters without Fable fallback). Maintain a private identity-binding table mapping `(provider,
   email, orgUUID)` to a random opaque `generationID` stored privately and never emitted in history
   records or API DTOs; move verified generations on swap/move, retire on remove, reject late polls
   for retired generations, and sample both default-login and alternative-login commits (aligned
   with `judge-each-login-by-itself`) without clearing strikes or triggering on poll-plan writes.
   Apply one explicit dedup rule: always record on utilization/reset change AND record heartbeat
   samples on a fixed interval (e.g. 30 min) so unchanged flat slopes remain visible; serialize via
   `internal/filelock` + `internal/atomicfile` with explicit lock order (never blocking or losing a
   committed usage write on history I/O failure); prune by BOTH age (e.g. 30 days) AND entry/byte
   cap (e.g. 2,000 samples per meter / 4 MiB total).

## Risks / Trade-offs

- **Sibling `tycswap` changes in flight (`openspec-later`):** All 9 changes (`drop-macos`,
  `reduce-windows-build-to-tray`, `add-no-start-mark`, `judge-each-login-by-itself`,
  `refuse-remove-while-in-use`, `leave-disabled-accounts-at-once`,
  `keep-ended-logins-out-of-new-placement`, `give-one-fable-answer`,
  `match-best-candidate-to-engine`) are explicitly accounted for: land `drop-macos` +
  `reduce-windows-build-to-tray` first (or maintain exact `//go:build linux` parity), never assume
  `startLogin` schema 1 vs `trayview` schema 2, sample alternative-login commits cleanly, clean/retire
  generations on removal, preserve disabled/ended observed rows without inferring placement or
  expiry, and never derive Mythos % from Fable eligibility chips.
- **Same-metadata rewrite verification cost:** Fast head/tail/full hash checks on warm scans add
  measurable I/O on multi-gigabyte archives; benchmark cold/warm bytes, latency, peak RSS, and
  account-switch contention during implementation to tune buffer sizes honestly.
