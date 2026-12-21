# Tasks

## 1. Linux-Only Streaming Ingestion and Event Reconciliation (`internal/spend`)

- [x] 1.1 Add `github.com/klauspost/compress/zstd` to `go.mod`/`go.sum` (Go 1.27.5, `CGO_ENABLED=0`) and create `internal/spend` with `//go:build linux` on every source and test file; implement bounded `bufio.Reader` fragment streaming (never `bufio.Scanner`) draining oversized lines, committing only newline-complete valid JSON, bounding zstd decompression work, and counting skipped lines.
- [x] 1.2 Implement source discovery honoring effective `HOME`/XDG (`internal/paths`, `internal/codex/authfile/paths.go`): live Claude projects, retired `sessions/*/projects`, group profiles, `subagents/*.jsonl`, local `state-sync/diverged`, `~/.codex/sessions`, `~/.codex/archived_sessions`, local `agy` `transcript_full.jsonl`, and (ONLY when `TYCSWAP_SPEND_ARCHIVE_DIR` is set) archive `claude/`, `codex/`, `agy/` + `diverged/` subtrees, deduplicating path aliases without following arbitrary symlinks.
- [x] 1.3 Implement Claude event reconciliation across copies, continuations, forks (e.g. 1,000 parent + 303 fork, copied `requestSessionId`), and subagents by `(origin, message.id, requestId)` with largest-complete-observation tie-breaking, missing-ID rule, `cost-state` exclusion, permanent `Mythos` series, and dedicated `Redacted` bucket.
- [x] 1.4 Implement Codex cumulative delta accounting (`cached` inside `input`, `reasoning` inside `output`) before range filtering, spike quarantine protecting baselines, recursive event-sequence fork baselining (tolerant of redaction, flagging ambiguity), `subagent_history_start_ordinal` child offsets, turn-context model/project changes, auto-review, and observed `rate_limits` capture at zero token delta.
- [x] 1.5 Implement `agy` reader preferring intact local `transcript_full.jsonl` over archive copies on tie/redaction, deduplicating by `(conversation, step, origin)`, counting disjoint measured `DONE` `CHECKPOINT` records once under `compaction`, separating unreported `cacheWrite` from `0`, attributing missing metadata to `"(unknown)"`, and never adding unverified summary-DB residuals.

## 2. Policy-Gated Private Versioned Cache and Async Coordinator

- [x] 2.1 Implement the Linux-only private versioned cache outside any archive (verifying parent path containment via `internal/atomicfile` + `internal/filelock`, rejecting symlink escapes into archive) keyed on `(allowedRoots, parserVersion, timezone, lineage)`, tracking sidecar and copy-group dependencies, detecting same-size/same-mtime rewrites reliably, storing minimal timed numeric slices (zero raw content, zero stale `"active"` flags), checking EOF stability, and distinguishing transient mount errors from deletions.
- [x] 2.2 Implement the single-flight async refresh coordinator applying source policy BEFORE selecting memory/disk last-good snapshots, blocking stale in-flight publications after policy changes, and emitting complete `coverage` provenance (`logicalRoots`, `archiveConfigured`, `archivePresent`, `dateFrom`, `dateTo`, `lastScanAt`, `lastAttemptAt`, `ageSeconds`, `refreshing`, `skippedLines`, `skippedFiles`).

## 3. Pre-Normalization Typed Quota-History Sampling (`//go:build linux`)

- [x] 3.1 Implement Linux-only typed quota-history persistence keyed internally by `(provider, private opaque generationID, meter/scope/duration, reset-cycle ID)` with private identity binding (never exposing emails, unsalted hashes, or credentials), moving verified generations on swap/move, retiring on remove, and rejecting late polls for retired generations.
- [x] 3.2 Hook pre-normalization observation capture into committed usage fetches for Claude (raw `Scoped` without Fable->Mythos fallback, handling both default and alternative-login commits without disturbing strikes/statusline), Codex (preserving raw duration seconds), and `agy` (preserving underlying bucket provenance), ignoring non-fetch poll-plan/auth-strike writes, keeping failures/skips separate, serializing via `internal/filelock` + `internal/atomicfile` (preserving usage commits on history I/O failure), applying one explicit change+flat-interval dedup rule, and pruning by both age and entry/byte caps.

## 4. Synthetic Verification Matrix and Platform Boundary Checks

- [x] 4.1 Write unit tests in `internal/spend` covering: Claude interleaving (`13`), 1,000+303 fork, copied `requestSessionId`, `subagents/*.jsonl`, `cost-state`, Mythos permanence, `Redacted` bucket, retired/group profiles; Codex spike quarantine, `subagent_history_start_ordinal=3` (`630`), recursive `diverged/` fork, `rate_limits` at zero delta; `agy` local-preference recovery, `DONE` `CHECKPOINT`, unreported `cacheWrite`, `"(unknown)"`; oversized line + corrupt JSON + partial tail recovery; cache parity across restart, append, same-size/same-mtime rewrite, sidecar-only rewrite, `.jsonl.zst`, move, deleted winner promotion, policy enabled->disabled with warm cache, interrupted write, stale scan rejection, clock advance, and zero raw-content canary assertions.
- [x] 4.2 Write quota-history tests covering slot swap/renumber/remove+re-add/org change, late poll rejection, Fable-without-Mythos, Codex duration & `agy` bucket provenance, alternative-login commit parity, concurrent multi-process writes, equal timestamps, flat-slope samples, disk-full isolation, and dual age/byte pruning.
- [x] 4.3 Verify per `AGENTS.md` (not unconstrained local `go test ./...`): targeted `go test` on `./internal/spend/...`, `./internal/usage/...`, `./internal/store/...`, `./internal/codex/...`, `./internal/agy/...`, `make fmt`, `go vet ./...`, `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...`, `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/tycswap`, `GOOS=windows go list -deps ./cmd/tycswap` (asserting zero `internal/spend`/`zstd` and preserving `reduce-windows-build-to-tray`'s package set), Darwin vet until `drop-macos` lands, Linux amd64/arm64 static builds, `make release-check`, `gitleaks dir openspec/`, and `openspec validate spend-ingestion --strict`.

## Review round 2

- [x] R2.1 Fork without its sidecar in one copy double-counted: a fork is decided per conversation (any copy's sidecar or the directive), each copy counts after its own directive.
- [x] R2.2 Workflow agents under `subagents/workflows/<run>/` were ignored: discovered as subagents of their session.
- [x] R2.3 An incomplete record (null counter) replaced a complete usage: complete beats incomplete.
- [x] R2.4 A repeated quarantined Codex spike became the baseline: a zero-growth repeat is quarantined again.
- [x] R2.5 A Codex copy without totals became the first sequence: copies without totals are no baseline.
- [x] R2.6 Codex rate limits at one instant collapsed: kept per instant and content.
- [x] R2.7 Codex session id was the file name while subagents name the thread id: the session is the `session_meta` id.
- [x] R2.8 A stale unmeasured local agy step beat a measured archive step: measured beats unmeasured.
- [x] R2.9 A middle rewrite plus append kept the old value warm: the whole prefix is checked by CRC-32C; a file changed during its read is checked again.
- [x] R2.10 An empty archive mountpoint read as a deletion: a missing, unreadable or empty archive directory is unmounted.
- [x] R2.11 An unavailable archive froze the conversation's local growth: the conversation is counted from its readable copies, keeps at least its last counts per slice, and is reported in `coverage.partial`.
- [x] R2.12 A failed read was cached by the group shortcut: groups with failed or partial reads are recounted.
- [x] R2.13 A linked sidecar was read though its signature said missing: sidecars are read without following links.
- [x] R2.14 A save of a superseded policy reached the disk and the next save was throttled: the policy is re-checked under the cache lock and a policy change lifts the throttle.
- [x] R2.15 A removed account's first in-flight poll created a live generation: the generation is bound at reservation and a commit samples only while it is live.
- [x] R2.16 Series identity omitted duration and scope: series are keyed by meter, scope, duration and cycle.
- [x] R2.17 A parseable but invalid history panicked the next commit: null and generation-less entries are dropped on read.
- [x] R2.18 A read failure replaced good history: a file that cannot be read is never written over.
- [x] R2.19 The 300-second blackout was a time heuristic: replaced by the reservation-bound generation (R2.15); `LatePollS` is gone.
- [x] R2.20 The proposal claimed `internal/atomicfile` stays out of the Windows graph: corrected.
- [x] R2.21 The multi-process history test did not force overlap: the first writer stops inside its locked update and the others start only after seeing the lock held.
- [x] R2.22 For #234's exact ranges: the last two days and a slot are kept to the second, older tokens fold into 15-minute slots at each scan.
- [x] R2.23 For #234's retryable failure state: a root with an unreadable folder is marked in coverage, and `Rescan` starts a scan at once.
