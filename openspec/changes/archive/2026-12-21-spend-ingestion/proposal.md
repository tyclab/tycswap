# Proposal

## Why

Operators running multiple coding agents across Claude Code, Codex, and Antigravity (`agy`) need
accurate, fast, multi-provider token spend accounting and observed quota-history sampling without
Herdr mods or slow Python rescans. `tycswap` already runs the Linux/WSL server and polls live usage
across Claude (`internal/store` / `internal/reporting`), Codex (`internal/codex/usagecache`), and
`agy` (`internal/agy/usagecache`). Building transcript ingestion, versioned aggregate caching, and
typed quota-history sampling directly into `tycswap`'s Linux server eliminates subprocess polling,
fixes verified double-counting, fork, and delta-corruption bugs, keeps Mythos permanently separate
from `"Other"`, and preserves the Windows tray's strict build boundary (`reduce-windows-build-to-tray`).

## What Changes

- Add a Linux-only (`//go:build linux` on all new sources and tests) pure-Go multi-provider
  transcript ingestion package (`internal/spend`) covering Claude Code, Codex, and `agy`:
  - Discovers local transcript stores (live Claude projects, retired `sessions/*/projects`, group
    profiles, local `state-sync/diverged` trees, `~/.codex/sessions`, `~/.codex/archived_sessions`,
    `agy` `.system_generated/logs/transcript_full.jsonl`) honoring effective `HOME`/XDG via
    `internal/paths`, plus an optional replicated archive root configured strictly via
    `TYCSWAP_SPEND_ARCHIVE_DIR` (`claude/`, `codex/`, `agy/` including separate `diverged/` trees).
  - Streams plain `.jsonl` and `.jsonl.zst` (`github.com/klauspost/compress/zstd`, `CGO_ENABLED=0`)
    using bounded `bufio.Reader` fragment reading (never `bufio.Scanner`, which halts permanently on
    oversized lines or emits truncated trailing records), draining oversized lines, committing only
    newline-complete valid JSON, and bounding zstd decompression work.
  - **Claude accounting:** reconciles events across equivalent copy sets, continuations, forks
    (e.g. copied `requestSessionId`), and `subagents/*.jsonl` by `(origin, message.id, requestId)`
    with deterministic largest-complete-observation selection, stable timestamps, explicit
    missing-ID rules, `cost-state` exclusion, dedicated `Mythos` (`claude-mythos-*`) series never
    folded into `"Other"`, and dedicated `Redacted` bucket for `[REDACTED:...]` models.
  - **Codex accounting:** computes cumulative deltas (`cached` inside `input`, `reasoning` inside
    `output`) before range filtering, quarantines impossible/corrupt spikes without poisoning the
    baseline, recursively baselines `diverged` archive forks by event sequence (handling redaction
    and flagging ambiguity), respects `subagent_history_start_ordinal` child offsets, retains
    turn-context model/project changes and auto-review, and extracts observed `rate_limits` events
    even at zero token delta.
  - **`agy` accounting:** prefers intact local `transcript_full.jsonl` over archive copies on
    tie/redaction, deduplicates by conversation+step+origin, counts disjoint measured `DONE`
    `CHECKPOINT` compaction records once without fabricating a model, distinguishes unreported
    `cacheWrite` from measured zero, resolves workspace metadata with explicit `"(unknown)"`, and
    never adds unverified summary database residuals.
  - **Private versioned cache:** stored privately outside any replicated archive (rejecting archive
    paths even via symlinks), keyed by source policy (`allowedRoots`), parser/schema version,
    timezone, and lineage; tracks sidecar metadata and copy-group dependencies, handles
    same-size/same-mtime replacements reliably, stores minimal timed numeric slices (never raw
    prompt/response/tool text or stale `"active"` booleans), writes via `internal/filelock` +
    `internal/atomicfile`, and serves last-good policy-matching data under single-flight refresh.
- Add Linux-only (`//go:build linux`) typed quota-history sampling captured **before** lossy
  provider normalization across Claude, Codex, and `agy` polls, keyed internally by
  `(provider, private opaque account generation ID, meter/scope/duration, reset-cycle ID)` (never
  mutable slot numbers, emails, or unsalted identity hashes), serialized with `internal/filelock` +
  `internal/atomicfile`, and bounded by both age and entry/byte caps.
- Coordinate cleanly with all nine active platform and account-login changes (`drop-macos`,
  `reduce-windows-build-to-tray`, `add-no-start-mark`, `judge-each-login-by-itself`,
  `refuse-remove-while-in-use`, `leave-disabled-accounts-at-once`,
  `keep-ended-logins-out-of-new-placement`, `give-one-fable-answer`,
  `match-best-candidate-to-engine`).

## Capabilities

### New Capabilities

- `spend-ingestion`: Linux-only multi-provider transcript discovery, event reconciliation, fork and
  subagent baselining, permanent Mythos separation, bounded streaming, private versioned caching,
  and explicit coverage provenance.
- `quota-history-sampling`: Linux-only pre-normalization typed quota observation sampling bound to
  opaque account generations with multi-process locking and dual age/size retention bounds.

### Modified Capabilities

None.

## Impact

- New Linux-only packages/files (`//go:build linux`): `internal/spend/`,
  `internal/usage/history_linux.go` (no-op counterpart `history_other.go`).
- Touched pollers and removal paths: `internal/oauth/`, `internal/reporting/`, `internal/store/`,
  `internal/codex/api/`, `internal/codex/usagecache/`, `internal/codex/switcher/`,
  `internal/agy/api/`, `internal/agy/usagecache/`, `internal/agy/switcher/`, `internal/lifecycle/`,
  `go.mod` / `go.sum` (`github.com/klauspost/compress` v1.21.0, Go 1.27.5).
- Windows tray invariance: ZERO `internal/spend` or `zstd` imports enter
  `GOOS=windows go list -deps ./cmd/tycswap`, and the change adds no package to that graph
  (`internal/atomicfile` is already in it through existing packages).
