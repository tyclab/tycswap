# quota-history-sampling Specification

## Purpose

Defines Linux-only, pre-normalization typed quota observation sampling bound to private opaque
account generations across Claude, Codex, and `agy` without extra upstream API traffic or
cross-account pooling.

## Requirements

### Requirement: Pre-normalization observations bind to opaque account generations without extra polls

On Linux (`//go:build linux`), each provider poll path (Claude, Codex, `agy`) SHALL capture typed
observations **before** lossy normalization (preserving Codex duration seconds, `agy` bucket
identity, and Claude raw `Scoped` meters without Fable fallback), bind internally to `(provider,
private opaque generationID, meter/scope/duration, reset-cycle ID)` rather than slot numbers, and
never add extra polls or disturb statusline, strikes, or routing.

#### Scenario: Slot swap, renumbering, or remove-and-readd never pools two accounts' burn histories

- **WHEN** two accounts swap slots, a slot is renumbered, or an account is removed and a different
  account is added into the same slot number (including racing with an in-flight poll)
- **THEN** the generation, bound to the account identity, follows its owning account on swap/move,
  retires on removal, drops the reading of a poll reserved before the removal however late it
  commits (also for an account that had no generation yet), gives the identity a new generation at
  its first poll reserved after it is added again however soon, keeps windows that share a meter
  name but differ in scope or length apart, and never exposes emails, credentials, or unsalted
  identity hashes in history files or API responses (only the private binding table holds the
  identity)

#### Scenario: Provider normalization nuances and alternative-login commits stay faithful

- **WHEN** Claude reports `Fable` without a `Mythos` meter, Codex reports explicit window seconds,
  `agy` reports multiple secondary buckets, or an alternative-login poll succeeds alongside a
  default-login strike
- **THEN** no Mythos percentage is fabricated from Fable, Codex duration and `agy` bucket provenance
  are preserved, non-fetch events (poll-plan writes, auth strikes, skipped polls) never re-stamp
  old utilization as a fresh sample, and existing strike/routing state stays untouched

### Requirement: Quota history writes serialize across processes and enforce dual age and size bounds

Quota-history persistence SHALL serialize concurrent writers (`tycswap auto` and `tycswap app`) via
`internal/filelock` + `internal/atomicfile` in a fixed lock order, preserve committed usage on
history I/O failure, apply one explicit change+flat-interval dedup rule, and prune by BOTH age and
entry/byte caps while keeping `0%`, stale, `expired_reset`, failed, and absent distinct.

#### Scenario: Multi-process concurrent writes and retention pruning remain coherent

- **WHEN** concurrent `tycswap auto` and `tycswap app` processes record samples (including equal
  timestamps, unchanged utilization values, disk-full failure, and exceeding retention bounds)
- **THEN** no torn records or lost usage commits occur, flat-slope observations remain available,
  history file size remains strictly bounded by both age and count/byte caps, a `0%` reading is a
  sample, a failed or skipped poll writes none, and every sample keeps its time and reset so
  readers can tell stale and expired-reset readings apart

### Requirement: A poll's generation is bound when the poll is reserved

The generation a poll samples under SHALL be the account identity's live generation when the poll
is reserved (created then when it has none), and its commit SHALL be sampled only while that
generation is still live; no time window SHALL decide.

#### Scenario: A removal during a poll and an immediate re-add

- **WHEN** a poll is reserved for an account with no generation yet, the account is removed and
  added again before the poll commits, and a poll reserved after the re-add commits first
- **THEN** the re-added account's poll is sampled under a new generation and the poll reserved
  before the removal is dropped

### Requirement: Unreadable or invalid quota-history files are never written over or fatal

A quota-history or identity file that exists but cannot be read SHALL never be replaced, and null
or generation-less entries of a file that parses SHALL be dropped on read.

#### Scenario: A file unreadable for one poll, and a file with null entries

- **WHEN** one poll commits while `quota-history.json` or `quota-identities.json` cannot be read,
  and another commits over a history whose series list holds `null`
- **THEN** the unreadable file keeps its earlier samples and bindings, and the second commit is
  sampled without a panic
