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
  retires on removal, drops a reading committed within 300 s of the removal (a poll from before
  it), gives the identity a new generation when it is added again later, and never exposes emails,
  credentials, or unsalted identity hashes in history files or API responses (only the private
  binding table holds the identity)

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
