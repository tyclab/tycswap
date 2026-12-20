# spend-ingestion Specification

## Purpose

Defines Linux-only multi-provider transcript ingestion, event reconciliation, fork/subagent
baselining, permanent Mythos separation, bounded streaming, private caching, and coverage
provenance across Claude, Codex, and `agy`.

## Requirements

### Requirement: Spend ingestion stays strictly Linux-only and excluded from the Windows tray build

All source and test files of `internal/spend` and any server-only spend helpers SHALL carry
`//go:build linux`, SHALL NOT be imported by any Windows-compiled package, SHALL keep
`GOOS=windows GOARCH=amd64` free of `internal/spend` and the zstd decoder, and SHALL add no package
to the Windows dependency graph (preserving `reduce-windows-build-to-tray`'s exact tray package
graph).

#### Scenario: Windows build graph excludes spend ingestion and zstd completely

- **WHEN** `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` evaluates `go list -deps ./cmd/tycswap`,
  `go vet ./...`, and `go build ./...`
- **THEN** `internal/spend` and `github.com/klauspost/compress/zstd` are absent from the Windows
  dependency graph and Windows vet/build pass cleanly

### Requirement: Claude transcripts reconcile copies, forks, and subagents with Mythos separate

The Claude reader SHALL discover live projects, retired `sessions/*/projects`, group profiles,
`subagents/*.jsonl`, and separate `diverged/` trees, SHALL reconcile events across continuations
and forks by `(origin, message.id, requestId)` (largest complete observation, stable timestamp,
defined missing-ID rule, `cost-state` excluded), SHALL keep `claude-mythos-*` permanently in
`Mythos` (never `"Other"`), and SHALL keep `[REDACTED:...]` models in a dedicated `Redacted` bucket.

#### Scenario: Interleaved duplicates, forks, and subagents reconcile without double counting

- **WHEN** fixtures contain interleaved updates (`A=10, B=2, A=11 -> 13`), a 1,000-token parent
  plus 303-token fork (`1,303`), copied `requestSessionId`, a duplicate usage block in a
  non-`assistant` record (`cost-state`), a retired `sessions/*/projects` file, a redacted model
  field, and `claude-mythos-5-2` beside 6 other models
- **THEN** totals match exact deduplicated events, Mythos stays separate from `"Other"`, redacted
  models land in `Redacted` (never guessed as Mythos), and partial trailing snapshots never erase
  prior usage

### Requirement: Codex transcripts baseline diverged forks, handle subagents, and quarantine spikes

The Codex reader SHALL scan `~/.codex/sessions`, `~/.codex/archived_sessions`, and archive/diverged
trees (`.jsonl` and `.jsonl.zst`), SHALL validate all cumulative deltas (`cached` inside `input`,
`reasoning` inside `output`) before range filtering—quarantining impossible spikes without
corrupting baselines—SHALL baseline diverged forks recursively by event sequence, SHALL respect
`subagent_history_start_ordinal` offsets, and SHALL retain observed `rate_limits` events even at
zero token delta.

#### Scenario: Corrupt cached spike, child subagent offset, and diverged fork compute accurately

- **WHEN** Codex fixtures contain a spike where `deltaCached > deltaInput`, a child session with
  `subagent_history_start_ordinal=3` (`5,100 -> 5,730`), and a base + `diverged/` archive fork
  sharing an initial event sequence before diverging
- **THEN** the impossible spike is quarantined without breaking subsequent deltas, the child adds
  exactly `630`, the shared prefix counts once, and `rate_limits` events are retained for limits
  reporting

### Requirement: Antigravity transcripts prefer intact local logs and count compaction once

The `agy` reader SHALL prefer intact local `.system_generated/logs/transcript_full.jsonl` over
archive copies on tie or redaction, SHALL deduplicate by `(conversation, step, origin)`, SHALL
count disjoint measured `DONE` `CHECKPOINT` records once under `compaction` (no fabricated model),
SHALL keep unreported `cacheWrite` distinct from measured zero, and SHALL attribute missing
workspace metadata to `"(unknown)"` without adding unverified summary-DB residuals.

#### Scenario: Local transcript recovers archive-redacted record type and counts checkpoints once

- **WHEN** an archive copy lost its record type while the matching local `transcript_full.jsonl`
  retains a planner response, alongside a `DONE` `CHECKPOINT` with no model and a conversation with
  no `.meta.json`
- **THEN** the local planner response is preserved, the checkpoint counts once under `compaction`,
  missing metadata attributes to `"(unknown)"`, and unreported `cacheWrite` is marked unreported

### Requirement: Streaming reader survives oversized lines and truncated records without stopping

Transcript readers SHALL stream `.jsonl` and `.jsonl.zst` via bounded `bufio.Reader` fragment
reads (never `bufio.Scanner`), draining oversized lines to the next newline, counting oversized
lines and malformed lines that could hold tokens in coverage provenance, committing only
newline-complete valid JSON records, bounding zstd window and decompressed work, and continuing to
read valid subsequent records.

#### Scenario: Valid rows following an oversized line or corrupt record are still counted

- **WHEN** a transcript contains a valid row, a line exceeding the read buffer limit, a malformed
  or truncated line, and another valid row after it
- **THEN** the oversized/malformed entries are counted in skipped coverage, both valid rows are
  counted accurately, and partial trailing bytes are revisited on later completion

### Requirement: Policy-gated archive reading and private versioned cache stay coherent

Archive reading SHALL run ONLY when `TYCSWAP_SPEND_ARCHIVE_DIR` is set, rejecting cache paths
inside any archive (even via symlinks) and labeling observed client tokens honestly. The private
cache (`internal/filelock` + `internal/atomicfile`, zero raw text) SHALL key on `(allowedRoots,
parserVersion, timezone, lineage)`, track sidecar/copy groups, detect same-metadata rewrites, keep
timed numeric slices, and block stale scans after policy change.

#### Scenario: Policy switch, sidecar rewrite, and same-metadata replacement stay exact

- **WHEN** a test exercises `TYCSWAP_SPEND_ARCHIVE_DIR` enabled -> disabled with a warm cache,
  sidecar-only `.meta.json` rewrite, same-size/same-mtime replacement, `.jsonl.zst` replacement,
  file move, deleted winner promoting a shorter copy, transient mount error, and clock advance
- **THEN** disabled policy never serves cached archive rows, warm cached totals match a cold full
  parse across all mutations, activity reflects query-time timestamps, and zero raw message text
  appears in the cache file
