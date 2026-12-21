# supported-platforms Specification

## Purpose

On which systems tycswap is released and built, and what its build does on each of them.

## Requirements

### Requirement: A release carries builds for Linux and Windows only

A published release SHALL hold `tycswap_<version>_linux_amd64`, `tycswap_<version>_linux_arm64`,
`tycswap_<version>_windows_amd64.exe` and `SHA256SUMS` with one line for each of the three, and no
other asset. Publication SHALL refuse a draft carrying any other asset, and SHALL never mutate an
already-published release.
Source: owner decision, 2026-12-20; draft refusal and published-release protection proposed.

#### Scenario: A merge is released

- **WHEN** a merge carrying untagged CHANGELOG entries is released
- **THEN** the published release holds exactly the three Linux and Windows binaries and `SHA256SUMS`, and `SHA256SUMS` has three lines

#### Scenario: A resumed draft holds an unexpected build

- **WHEN** publication runs against a draft release that carries an extra build for that version or a binary for a different version alongside the three expected binaries
- **THEN** publication fails and the release stays a draft

#### Scenario: A resumed draft holds an unrelated asset

- **WHEN** publication runs against a draft release that carries an unrelated file alongside the expected release assets
- **THEN** publication fails and the release stays a draft

#### Scenario: An already-published release is left untouched

- **WHEN** release planning or publication runs for a tag whose release is already published, including a historical release with macOS binaries or missing checksums
- **THEN** no build is scheduled, no asset, checksum file or release note is deleted, uploaded or edited, and the published release remains unchanged

### Requirement: A merge is released once the test and windows jobs passed

A merge to main whose CHANGELOG holds any untagged entry SHALL be tagged and released once CI's
`test` and `windows` jobs pass on its commit. While either is incomplete, or every non-passing job
only found no runner, release SHALL wait and retry reruns the runnerless job. If either ran and
failed, nothing SHALL be tagged and retry SHALL not run. No other job decides.
Source: owner decision, 2026-12-20, for "no other job"; the rest as built, v0.32.2.

#### Scenario: Both jobs passed

- **WHEN** CI completes on a merge commit whose CHANGELOG holds untagged entries, and `test` and `windows` pass
- **THEN** the commit is tagged and its release is published

#### Scenario: A later merge carries an earlier untagged entry

- **WHEN** a documentation-only merge lands after an earlier untagged merge whose CHANGELOG entry no tag carries, and `test` and `windows` pass on the later commit
- **THEN** the later merge commit is tagged and released with the pending untagged entry

#### Scenario: One of the two jobs failed

- **WHEN** CI completes on such a merge commit and `test` or `windows` ran and failed
- **THEN** nothing is tagged, the Release run fails naming the failed job, and automatic retry does not rerun the run

#### Scenario: One job failed beside a runnerless job

- **WHEN** CI completes on such a merge commit with `test` having run and failed while `windows` was cancelled before any of its steps ran (or the reverse)
- **THEN** nothing is tagged, the Release run fails naming the failed job, and automatic retry does not rerun the run

#### Scenario: A job found no runner

- **WHEN** CI completes on such a merge commit and `test` or `windows` was cancelled before any of its steps ran while the other passed
- **THEN** nothing is tagged by that run, the runnerless job is rerun automatically, and the commit is tagged once both pass

#### Scenario: A merge with no untagged entry

- **WHEN** CI completes with both jobs passed on a merge commit whose CHANGELOG holds no untagged entry
- **THEN** nothing is tagged and nothing is released

### Requirement: No job runs on a macOS runner

No job of this repository's workflows SHALL run on a macOS runner, for a pull request, a merge or a
release.
Source: owner decision, 2026-12-20.

#### Scenario: A pull request from its opening to its release

- **WHEN** a pull request is opened, merged and released
- **THEN** every job of every workflow run it causes runs on a Linux or a Windows runner

### Requirement: tycswap does not build for macOS

Building or installing the program `tycswap` from its source for macOS SHALL fail before a binary
is written.
Source: owner decision, 2026-12-20.

#### Scenario: Installing from source on a Mac

- **WHEN** `go install github.com/tyclab/tycswap/cmd/tycswap@latest` runs on macOS
- **THEN** the command fails, and any tycswap binary already installed there is unchanged

### Requirement: The native tray adapter gives a tray on Linux and Windows only

On every system, `New` of the public tray adapter `desktop/tray` SHALL validate its options before
creating a tray, returning a validation error for invalid options. For valid options on any system
other than Linux and Windows, `New` SHALL return `ErrUnsupported` and show no icon.
Source: as built for other systems, v0.32.2; proposed for macOS.

#### Scenario: Valid options on an unsupported system

- **WHEN** a Go program built for macOS or another system other than Linux and Windows calls `New` with valid options
- **THEN** `New` returns `ErrUnsupported` and no icon appears

#### Scenario: Invalid options on an unsupported system

- **WHEN** a Go program built for macOS or another unsupported system calls `New` with invalid options such as a NUL byte in `Name` or `Tooltip` or an invalid `Identifier`
- **THEN** `New` returns a validation error rather than `ErrUnsupported`

### Requirement: The public tray adapter carries only Linux and Windows icon and menu fields

The public `desktop/tray` package's `Icon` type SHALL expose `PNG`, `ARGB32` and `Size` only, and
its `Item` type SHALL expose no macOS-only menu-dismissal field (`LargePNG` and `Dismiss` are not
part of the API).
Source: proposed.

#### Scenario: Compiling against the public tray types

- **WHEN** a Go program compiles against `desktop/tray`
- **THEN** `Icon` accepts `PNG`, `ARGB32` and `Size`, and code referencing `Icon.LargePNG` or `Item.Dismiss` fails to compile

### Requirement: The CLI accepts no menubar command or flag

Passing `menubar` as a command or `--menubar` as a flag to `tycswap` SHALL fail with a usage error
and exit code 2, as for any unknown command or flag.
Source: proposed.

#### Scenario: Running tycswap menubar

- **WHEN** `tycswap menubar` runs
- **THEN** stderr reports a usage error and the process exits 2

#### Scenario: Running tycswap --menubar

- **WHEN** `tycswap --menubar` runs
- **THEN** stderr reports a usage error and the process exits 2

### Requirement: Store migration JSON emits no keychain field

`tycswap migrate --json` SHALL emit its report with `schemaVersion` 2 and without a `keychain`
field. Unrelated JSON commands SHALL keep their existing `schemaVersion`.
Source: owner decision, 2026-12-20.

#### Scenario: Migrating an old store with JSON output

- **WHEN** `tycswap migrate --json` succeeds on an old store
- **THEN** the JSON output carries `schemaVersion` 2 and contains no `keychain` key

### Requirement: Usage JSON and dashboard state never report keychain unavailability

`tycswap list --json`, `tycswap status --json` and the dashboard state SHALL never emit
`keychain_unavailable` as an account's `usageStatus`. When an active OAuth account has no cached
usage and no usable active credential remains after resolution, its `usageStatus` SHALL be
`no_credentials`, while fallback to a managed API key (`api_key`) or another owned login stays
preserved.
Source: proposed.

#### Scenario: An account has no readable active credential

- **WHEN** `tycswap list --json`, `tycswap status --json` or the dashboard state runs when an active OAuth account has no cached usage and no usable active credential remains after resolution
- **THEN** the account's `usageStatus` is `no_credentials` and never `keychain_unavailable`

#### Scenario: Credential resolution falls back to a managed API key

- **WHEN** `tycswap list --json`, `tycswap status --json` or the dashboard state runs when an active OAuth account has no cached usage, its active OAuth credential file is absent, and credential resolution falls back to a managed API key
- **THEN** the account's `usageStatus` is `api_key` and never `keychain_unavailable`

### Requirement: Update checks and upgrades treat a visible release as complete

An update check on a supported release build SHALL offer a newer visible release from its tag alone
without probing `SHA256SUMS`. When `tycswap upgrade` verifies a release whose `SHA256SUMS` lacks a
line for the machine's build, it SHALL exit 1 with a verification error and replace nothing, never
reporting the build as pending.
Source: proposed.

#### Scenario: A newer release is visible during an update check

- **WHEN** an update check runs on a Linux or Windows release binary and the latest release carries a newer tag
- **THEN** the release is offered from its tag without requesting `SHA256SUMS`

#### Scenario: Upgrading against a release whose checksums omit this machine's build

- **WHEN** `tycswap upgrade` downloads a newer release's `SHA256SUMS` and no line matches the machine's build
- **THEN** the command exits 1 with a verification error naming the missing checksum line and leaves the running binary unchanged
