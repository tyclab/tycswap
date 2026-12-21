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
   Tag every file in `internal/spend/` (including `*_test.go`), `internal/usage/history_linux.go`
   and every new test of a shared package with `//go:build linux` (not `!windows`, matching
   `drop-macos` + `reduce-windows-build-to-tray`); `internal/usage/history_other.go`
   (`//go:build !linux`) holds the no-op hooks. The change adds no import edge between packages,
   so the Windows graph stays exactly what it is on `main` (`internal/atomicfile` leaves it only
   when `reduce-windows-build-to-tray` lands) and never holds `internal/spend` or
   `github.com/klauspost/compress/zstd`.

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

## As built

- **Slots:** spend is summed per session, model and project to the second it was recorded for the
  two days and fifteen minutes before each scan, and in 15-minute UTC slots before that, so a
  rolling 24 hours and the 24 hours before it, cut at any instant, and every local-time day and
  week boundary are exact. Each scan folds the seconds that aged out into their slots (a copy, as
  the published snapshot may share them); the time zone stays in the cache key.
- **Claude:** a response is keyed `(sessionId, message.id, requestId)`, else by record `uuid`; a
  record with neither counts from the best non-diverged copy only. A usage with no null counter is
  complete and beats an incomplete one; among the same kind the largest wins. Only `assistant`
  records count: any other record repeating a usage block (the `cost-state` case) is ignored.
  Copies whose `requestSessionId` differs from `sessionId` are a fork's copies of its parent and
  count where they were made. An agent is a fork in every copy when any copy's sidecar
  (`<agent>.meta.json` `isFork`) says so or any copy holds the `<fork-boilerplate>` directive; each
  copy then counts only what follows its own directive, so an archive copy that came without its
  sidecar adds nothing of the parent's. Agents are found in `<session>/subagents/` and a workflow
  run's in `<session>/subagents/workflows/<run>/`. Conversations group by file stem
  (`<stem>.<stamp>-<distro>` for diverged copies).
- **Codex:** `cache_write_input_tokens` is recorded but zero in every rollout checked, so Codex,
  like `agy`, is marked `cacheWriteUnreported`. A session is the thread its `session_meta` id
  names (the id a subagent's `parent_thread_id` joins); a rollout without one keeps its file name.
  A quarantined total becomes the baseline only when a later total grows from it; repeated
  unchanged it is quarantined again. A copy without totals is no baseline. A branch sharing no
  event with an accepted copy is counted from its second total and flagged in
  `coverage.ambiguousForks`. Rate-limit observations are kept per instant and content, so two
  different readings at one instant both stay.
- **agy:** a measured step beats an unmeasured record of the same step in any copy, then an intact
  type beats a redacted one; a record whose type the gate redacted counts as a planner response
  when its model survived, else under `Unclassified`; workspace and parent come only from the
  archive's `<uuid>.meta.json`.
- **Change detection:** a file's signature is `(device, inode, size, mtime ns, ctime ns)`; an
  unchanged file is not opened. A grown file is read on from its last newline when the inode and
  the sidecar are unchanged and the CRC-32C of every byte before that point still matches; anything
  else, and every `.zst`, is read whole. Checking the prefix reads it (at CRC-32C speed, no JSON
  parse) on each growth. A file that changed while it was read is checked again on the next scan.
  A file whose read failed is read again on the next scan even when its signature is unchanged.
  Sidecars behind a link are no sidecars: they are neither stat'ed nor read.
- **Unreadable sources:** a root with a folder that could not be read is marked `unreadable` in
  its coverage entry. `Rescan` starts a scan at once, without waiting for it, for a retry. A root
  that cannot be read, an archive directory that is missing,
  unreadable or empty (an unmounted mountpoint), or a copy missing under a folder that could not
  be read, makes a conversation partial: it is counted from the copies it has and keeps, per slice
  and counter, at least its last counts, and `coverage.partial` counts it until the copies can be
  read again, when it is counted whole.
- **Cache:** `<backupRoot>/cache/spend/cache.json` (directory `0700`), refused inside the archive
  or behind a link; it holds file signatures, counts, model and project names only. A scan of a
  policy that changed while it ran is not published; another starts. A save checks under the cache
  lock that its policy is still current, and a policy change lets the next scan save at once.
- **Quota history:** `oauth.ClaudeMeters`, `codex/api.Meters` and `agy/api.Meters` read the raw
  response beside normalization into `[]oauth.Meter` (name, scope, seconds, percent, reset), carried
  on the fetch outcome and `usage.FetchRecord`. `usage.Store.Record` samples successful records
  after its commit, outside the usage lock, under its own lock; a history failure never reaches
  the commit. Each provider's cache directory gets `quota-history.json` (series per generation,
  meter and reset cycle: the reset rounded to five minutes) and the private binding table
  `quota-identities.json`. A series is one generation, meter, scope, window length and reset
  cycle. A generation is bound to the account identity (email and organization; Codex account id;
  agy account key), so a swap or renumbering follows the account without a move step. It is bound
  when a poll is reserved (`ReserveClaim`, `ReserveReleasable`), and the poll's commit
  (`RecordClaim`) samples only while that generation is still live. Removal retires it
  (`lifecycle.RemoveAccount`, the Codex and agy switchers): a poll reserved before the removal is
  dropped however late it commits, and the first poll reserved after the identity is added again,
  however soon, binds a new generation. No time window decides. A pass that read the account list
  before a removal and reserves only after it binds a generation for the removed identity; that
  window lies between two local file operations of one pass. A history or identity file that
  cannot be read is never replaced; one that does not parse starts empty, and null or
  generation-less entries are dropped. Failures, skips, poll plans and auth strikes write no
  sample: the failure state stays in the usage table. Readers get `Store.QuotaHistory(identity)`
  without the generation.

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
- **Same-metadata rewrites:** warm scans stat every file and open only changed ones; ctime and
  inode catch an in-place or renamed rewrite that keeps size and mtime. A rewrite in the same
  kernel timestamp tick as the previous scan's stat is not seen until the file changes again.
  Cold/warm I/O, latency and peak RSS on a multi-gigabyte archive are not yet measured.
