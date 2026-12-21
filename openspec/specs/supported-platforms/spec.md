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

On Linux and in WSL, passing `menubar` as a command or `--menubar` as a flag to `tycswap` SHALL
fail with a usage error and exit code 2, as for any unknown command or flag. On native Windows,
both print the WSL line on stderr and exit 1 like every other non-tray invocation.
Source: owner decision, 2026-12-20, for native Windows; Linux and WSL proposed.

#### Scenario: Running tycswap menubar

- **WHEN** `tycswap menubar` runs on Linux or in WSL
- **THEN** stderr reports a usage error and the process exits 2

#### Scenario: Running tycswap --menubar

- **WHEN** `tycswap --menubar` runs on Linux or in WSL
- **THEN** stderr reports a usage error and the process exits 2

#### Scenario: Running tycswap menubar on native Windows

- **WHEN** `tycswap.exe menubar` or `tycswap.exe --menubar` runs on native Windows
- **THEN** stderr holds the WSL line, stdout is empty and the process exits 1

### Requirement: Store migration JSON emits no keychain field

On Linux and in WSL, `tycswap migrate --json` SHALL emit its report with `schemaVersion` 2 and
without a `keychain` field, while unrelated JSON commands SHALL keep their existing `schemaVersion`.
On native Windows, `tycswap.exe migrate` prints the WSL line and exits 1.
Source: owner decision, 2026-12-20.

#### Scenario: Migrating an old store with JSON output

- **WHEN** `tycswap migrate --json` succeeds on an old store on Linux or in WSL
- **THEN** the JSON output carries `schemaVersion` 2 and contains no `keychain` key

### Requirement: Usage JSON and dashboard state never report keychain unavailability

On Linux and in WSL, `tycswap list --json`, `tycswap status --json` and the dashboard state SHALL
never emit `keychain_unavailable` as an account's `usageStatus`. When an active OAuth account has
no cached usage and no usable active credential remains after resolution, its `usageStatus` SHALL
be `no_credentials`, while fallback to a managed API key (`api_key`) or another owned login stays
preserved.
Source: proposed.

#### Scenario: An account has no readable active credential

- **WHEN** `tycswap list --json`, `tycswap status --json` or the dashboard state runs on Linux or in WSL when an active OAuth account has no cached usage and no usable active credential remains after resolution
- **THEN** the account's `usageStatus` is `no_credentials` and never `keychain_unavailable`

#### Scenario: Credential resolution falls back to a managed API key

- **WHEN** `tycswap list --json`, `tycswap status --json` or the dashboard state runs on Linux or in WSL when an active OAuth account has no cached usage, its active OAuth credential file is absent, and credential resolution falls back to a managed API key
- **THEN** the account's `usageStatus` is `api_key` and never `keychain_unavailable`

### Requirement: Update checks and upgrades treat a visible release as complete

An update check on a supported release build SHALL offer a newer visible release from its tag alone
without probing `SHA256SUMS`. When `SHA256SUMS` lacks a line for the machine's build,
`tycswap upgrade` on Linux or in WSL SHALL exit 1 with a verification error and replace nothing
(never reporting pending), and the Windows tray's update item SHALL report that verification error
and leave the binary unchanged.
Source: proposed; native Windows tray-only upgrade per owner decision, 2026-12-20.

#### Scenario: A newer release is visible during an update check

- **WHEN** an update check runs on a Linux release binary or the Windows release tray and the latest release carries a newer tag
- **THEN** the release is offered from its tag without requesting `SHA256SUMS`

#### Scenario: Upgrading against a release whose checksums omit this machine's build

- **WHEN** `tycswap upgrade` on Linux or in WSL, or the tray's update item on a Windows release binary, downloads a newer release's `SHA256SUMS` and no line matches the machine's build
- **THEN** `tycswap upgrade` on Linux or in WSL exits 1 with a verification error naming the missing checksum line and leaves the running binary unchanged, and the Windows tray's update item reports that verification error and leaves the running binary unchanged

### Requirement: The Windows tray connects to a dashboard in WSL

On native Windows `tycswap app --remote URL` with a token file or environment variable SHALL run
the tray for the dashboard at that address. The tray SHALL list that dashboard's accounts once it
answers with a supported state `schemaVersion`, stay open showing it as unreachable until it does,
and surface a version mismatch instead of rendering rows when `schemaVersion` does not match.
Source: as built, v0.32.2; schema-version mismatch check proposed.

#### Scenario: The tray starts

- **WHEN** `tycswap.exe app --remote http://127.0.0.1:<port> --token-file <path>` runs while the dashboard at that address answers with a supported `schemaVersion`
- **THEN** the tray icon appears and its panel lists the accounts of that dashboard

#### Scenario: The dashboard is not up

- **WHEN** the same command runs while nothing answers at that address
- **THEN** the tray stays, shows the dashboard as unreachable, and lists the accounts once it answers

#### Scenario: The dashboard sends an unsupported state schema version

- **WHEN** the dashboard answers with a state document whose `schemaVersion` differs from the tray's supported version (for example `schemaVersion` 2 carrying `noStart` without `startLogin`)
- **THEN** the tray does not render misread account rows, surfaces the version-mismatch notice in both its panel and menu, and leaves its update and open-dashboard actions usable

### Requirement: The Windows tray switches OAuth accounts and refuses API-key switches

From the remote tray on native Windows, picking a switchable OAuth account while the WSL dashboard
is reachable SHALL switch the dashboard to that account without creating a Windows roster or login
file. When the dashboard is unreachable or refuses a switch, or when an account is unavailable or
uses an API key, the tray SHALL leave Windows state untouched and report the refusal or failure.
Source: as built, v0.32.2.

#### Scenario: A switch from the tray

- **WHEN** the owner picks a switchable OAuth account in the panel of a tray connected to a reachable WSL dashboard on a Windows user account without a roster
- **THEN** the dashboard in WSL switches to it, and the Windows side holds no roster and no login file afterwards

#### Scenario: A switch is unavailable or refused

- **WHEN** the dashboard is unreachable or refuses an OAuth switch, or an OAuth row is disabled as unavailable in the panel
- **THEN** the unavailable row cannot be picked or the tray reports the switch failure, and the Windows side holds no created or modified roster or login file afterwards

#### Scenario: An API-key switch from the tray

- **WHEN** the owner picks an API-key account in the panel of the remote tray on native Windows
- **THEN** the tray refuses the switch, directs the owner to the dashboard or the command line, and leaves Windows state untouched

### Requirement: Malformed remote-tray invocations on native Windows return usage errors

On native Windows a malformed `tycswap app --remote` invocation without `--help` or `-h` (including
a dangling `--remote` with no value, which takes precedence over the non-remote catch-all) SHALL
print its usage error on stderr with empty stdout, exit 2, and start no tray.
Source: as built, v0.32.2; dangling `--remote` precedence proposed.

#### Scenario: A remote-tray invocation has a usage error

- **WHEN** `tycswap.exe app --remote http://127.0.0.1:<port>` runs without a token file or environment variable, or with an invalid remote URL, a conflicting `--headless`, `--port` or `--interval` flag, a dangling `--remote` missing its value, or an unrecognized flag without `--help` or `-h`
- **THEN** stderr holds the remote-tray usage error (not the WSL message), stdout is empty, the exit code is 2 and no tray is started

### Requirement: The Windows tray checks for and installs Windows release updates

On native Windows the tray's update schedule and install action SHALL check for newer releases and
install the accepted release tag onto a replaceable release binary after matching its `SHA256SUMS`
hash, unless `--no-update-check` suppresses the schedule. Non-release, package-managed or read-only
copies SHALL show guidance instead. The panel's check action SHALL trigger a WSL dashboard check
and open its updates view.
Source: as built, v0.32.2; pinned tag and PowerShell hint proposed.

#### Scenario: Installing a pending Windows release update from the tray

- **WHEN** release A listing `tycswap_<version>_windows_amd64.exe` in `SHA256SUMS` is offered on a replaceable Windows release binary and the owner triggers the tray's install action
- **THEN** the binary is replaced by release A's Windows executable after its hash matches and the tray restarts passing tag A (or, if automatic restart fails, prints a PowerShell-quoted `app --remote` command carrying the original remote flags and only the token-file path)

#### Scenario: A newer release appears after an update is offered

- **WHEN** release A is offered to the owner and release B is published before download begins
- **THEN** confirming release A installs pinned release A and passes tag A to automatic restart, never silently installing release B without offering it first or passing tag A after installing B

#### Scenario: Scheduled update checks are suppressed

- **WHEN** the Windows tray starts with `--no-update-check`
- **THEN** no automatic release check or update prompt runs on a timer, while explicit dashboard update checks still work

#### Scenario: Updating a non-release, package-managed or read-only Windows copy

- **WHEN** a newer release is offered on a checkout, Go-installed, package-managed or non-replaceable read-only Windows copy and the owner triggers the tray's update row
- **THEN** the tray shows update guidance instead of replacing the binary

#### Scenario: Checking dashboard updates from the tray panel

- **WHEN** the owner triggers the panel's check-for-updates action while connected to the WSL dashboard
- **THEN** the tray requests an update check on the WSL dashboard and opens the dashboard's updates view without installing locally

### Requirement: The Windows tray starts at login with its remote arguments

On native Windows `tycswap app --remote URL --token-file PATH --autostart on`, `off` and `status`
SHALL manage the tray's start at login. Where a scheduled logon task with the tray's name exists,
it is enabled or disabled with its arguments intact. Where none exists, a Run value carrying the
remote arguments (including `--no-update-check` when passed) is written or removed.
Source: as built, v0.32.2; `--no-update-check` on Run values proposed.

#### Scenario: No scheduled task

- **WHEN** no scheduled logon task of the tray exists and the owner runs the command with `on` (with or without `--no-update-check`), then `status`, then `off`, then `status`
- **THEN** after `on` a Run value holds the command with `app --remote URL --token-file PATH` (plus `--no-update-check` when passed), the first `status` prints that start at login is on, after `off` the value is gone, and the second `status` prints that it is off

#### Scenario: A scheduled task owns the start

- **WHEN** a scheduled logon task of the tray exists and the owner runs the command with `off`, then with `on`
- **THEN** the task is disabled and then enabled, it still exists with the arguments it had, and no Run value stands beside it

### Requirement: Every other invocation on native Windows says that tycswap runs in WSL

On native Windows every invocation other than `app` targeting `--remote` (including a dangling
`--remote` without a value, which takes precedence and exits 2 unless help is requested), and every
invocation asking for help in any position, SHALL print one line on stderr that tycswap runs in WSL
and that the Windows build is the tray (`tycswap app --remote URL --token-file PATH`), print
nothing on stdout, launch nothing, and exit 1.
Source: owner decision, 2026-12-20.

#### Scenario: An account command

- **WHEN** `tycswap.exe list`, `switch 2`, `add`, `login`, `auto status` or `export out.json` runs on native Windows
- **THEN** stderr holds that one line, stdout is empty and the exit code is 1

#### Scenario: A start

- **WHEN** `tycswap.exe start -- claude` runs on native Windows
- **THEN** stderr holds that one line, the exit code is 1 and `claude` is not started

#### Scenario: The calls Claude Code makes itself

- **WHEN** `tycswap.exe start --started` or `tycswap.exe start --check` runs on native Windows
- **THEN** stderr holds that one line, stdout is empty and the exit code is 1

#### Scenario: Upgrade, help and version

- **WHEN** `tycswap.exe upgrade`, `help`, `--help`, `--version`, `app --remote URL --token-file PATH --help`, `app --remote URL --bogus --help` or `tycswap.exe` without arguments runs on native Windows
- **THEN** stderr holds that one line, stdout is empty, the exit code is 1 and no tray is started

#### Scenario: The app without a remote address

- **WHEN** `tycswap.exe app`, `app --help`, `app --autostart on`, `app --autostart off`, `app --autostart status`, `app --token-file --remote --bogus`, `web` or `tui` runs on native Windows
- **THEN** stderr holds that one line, the exit code is 1, and no start-at-login entry is written, changed or removed

#### Scenario: An empty remote address

- **WHEN** `tycswap.exe app --remote=` or `tycswap.exe app --remote URL --remote ""` runs on native Windows
- **THEN** stderr holds that one line, the exit code is 1, and no tray and no dashboard is started

### Requirement: The Windows build leaves a Windows store alone

On native Windows tycswap SHALL change no roster, login, settings, preferences, pre-existing
connection file or pre-existing update-check cache of a tycswap store in the Windows user's
profile, whatever the invocation. The tray SHALL write only its own lock and its log (including
rotated log output) there.
Source: proposed.

#### Scenario: A refused invocation

- **WHEN** an invocation that gets the one line runs on a Windows user account whose store holds accounts, logins, settings, a remembered auto-switch choice, a connection file and an update-check cache
- **THEN** every file of that store is byte for byte what it was

#### Scenario: The tray beside an existing Windows store

- **WHEN** the tray runs (including rotating an oversized log and completing a release check) and is quit on such a Windows user account
- **THEN** while running and after quit, the roster, the logins, the settings file, the preferences file, the pre-existing connection file and the pre-existing update-check cache are byte for byte what they were, and the tray writes only its lock, its log and rotated log output

### Requirement: The Windows distribution is built from the tray alone

The Windows binary and its Windows build SHALL contain only the remote tray program and its
supporting runtime components, with no account-management, store, login or session-start program
compiled into the Windows distribution.
Source: owner decision, 2026-12-20.

#### Scenario: Building for Windows

- **WHEN** tycswap is built for Windows from source or for a release
- **THEN** the resulting Windows binary links only the tray and its supporting components and omits the account-management, store, login and session-start components

### Requirement: Starting a Windows executable on Linux or in WSL is refused

On Linux and in WSL, `tycswap start` SHALL inspect the resolved target executable path (following
symlinks) before login selection and SHALL refuse Windows executables (`*.exe`, `*.cmd`) with a
notice on stderr and exit 1 without touching shared selection or launching the command. Versioned
Linux Claude executables resolved via `~/.local/bin/claude` SHALL keep running as native Claude.
Source: proposed.

#### Scenario: Direct or symlinked Windows executable in WSL

- **WHEN** `tycswap start` runs on Linux or in WSL targeting `claude.exe`, `claude.cmd`, or a symlink alias such as `~/.local/bin/claude` pointing to a `.exe` or `.cmd` file
- **THEN** the command prints a refusal notice on stderr, exits 1, performs no shared login selection and launches nothing

#### Scenario: Versioned Linux Claude executable

- **WHEN** `tycswap start` runs on Linux or in WSL targeting a versioned Linux Claude executable that `~/.local/bin/claude` symlinks to
- **THEN** the command recognizes it as native Linux Claude and proceeds through normal start handling
