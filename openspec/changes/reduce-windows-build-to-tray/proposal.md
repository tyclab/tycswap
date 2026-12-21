# Proposal

## Why

On native Windows a start gets no session link, so nothing can move its session afterwards, and the
account commands there serve a second store beside the one in WSL. The owner reduces the Windows
build to the tray and nothing else (2026-12-20).

## What Changes

- **BREAKING**: on native Windows only `tycswap app --remote URL --token-file PATH` runs, with its
  options and its start-at-login setting; malformed remote-tray invocations without `--help` or
  `-h` (including a dangling `--remote` without a value, which takes precedence over the non-remote
  catch-all) exit 2 with their usage error. Every other invocation, and any invocation that asks
  for help in any position, prints one line that tycswap runs in WSL and exits 1: the account
  commands, `start` with the hook calls `start --started` and `start --check`, `upgrade`, `help`,
  `--version`, `web`, `tui`, the menu, and `app` without `--remote`, with or without `--autostart`.
- The tray works as it does now: it switches switchable OAuth accounts through a reachable WSL
  dashboard (refusing API-key switches with a pointer to the dashboard and leaving Windows state
  untouched when the dashboard is unreachable or refuses a switch), surfaces a dashboard state
  `schemaVersion` mismatch instead of misreading account rows, manages its start at login
  (preserving `--no-update-check` on generated Run entries while keeping existing scheduled task
  arguments intact), opens WSL dashboard updates from its panel check, and updates replaceable
  Windows release binaries by pinning the accepted release tag through its pending install row or
  scheduled prompt (unless `--no-update-check` suppresses the schedule; non-release,
  package-managed or read-only copies show update guidance instead). A failed automatic restart
  after a tray update prints a PowerShell-quoted `app --remote` command preserving the original
  flags and showing only the token-file path. A release keeps `tycswap_<version>_windows_amd64.exe`.
- A store and the logins of a Windows installation are left where they are. The Windows build
  changes no roster, login, settings, preferences, pre-existing connection file or pre-existing
  update-check cache there; the tray no longer writes `remote.connection.json` or
  `cache/update_check.json` on native Windows and writes only its own lock (`remote.lock`), log
  (`app.log`) and rotated log (`app.log.1`) in that directory.
- A start-at-login entry of the local app that v0.32 registered is not removed: at login it runs
  `tycswap.exe app`, which prints the line and exits. It is turned off with v0.32 before the
  update, or deleted by hand afterwards.
- The Windows binary is built from the tray's files alone and holds no code of the account
  program: 19 packages of this module where v0.32.2 holds 68. Local-only shell actions (Claude
  Code updates, adding the current login, and API-key switch approval) sit behind Linux-only hooks
  so `internal/ccversion`, `internal/lifecycle` and `internal/groups`'s model policy stay
  Linux-only; only the pure view types/helpers and a normalized Pro/free plan check move into
  `internal/trayview`. Every other package (including `internal/atomicfile`, no longer reached once
  Windows stops writing `remote.connection.json`) builds for Linux only.
- Every file and branch for a Windows store, a Windows login, Windows command recognition
  (`claude.exe`, `claude.cmd` in `internal/launch`) or a Windows process list leaves the code,
  with `internal/migrations` and `internal/wincred`. On Linux and in WSL, `tycswap start` checks
  the resolved executable path (including symlinks such as `~/.local/bin/claude -> claude.exe`)
  before shared login selection and refuses Windows executables (`*.exe`, `*.cmd`) with exit 1
  while keeping versioned Linux Claude executables (`3e05fe6`) working. CI's `windows` job keeps
  its commands and runs the tests that build for Windows.
- On Linux and in WSL account behaviour is otherwise unchanged; only that Windows-executable start
  refusal, words and dead native-Windows checks change: the last line of `tycswap start --help`
  (`internal/cli/startcmd.go:1106`), the dead non-native Mythos guard
  (`internal/cli/startcmd.go:236-239`), the PowerShell advice in profile-removal hints
  (`internal/cli/cli.go:179, 189`), the Windows note in `tycswap agy --help`
  (`internal/cli/agy.go:589`), the native-Windows lines in the dashboard guide
  (`internal/web/static/index.html:527, 591`), and the failed-restart hint after a remote tray
  update (`internal/cli/remote.go:787`). A store's `.migrations.json` is no longer read.
- README and `docs/reference.md` say that tycswap runs on Linux and in WSL, with a tray for
  Windows.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `supported-platforms`: adds what the Windows build does, that the Windows distribution holds the
  tray alone, and that `tycswap start` on Linux/WSL refuses Windows executables before login
  selection. The capability is created by `drop-macos`, which is built first.

## Impact

- Code: `internal/cli` is split into the tray's files and the files of the account program, with
  local-only shell actions behind Linux-only hooks; a lean new package `internal/trayview`; one
  build constraint on every file of the packages the Windows binary no longer holds; the Windows
  files and branches of those packages.
- Kept for Windows: `internal/tray`, `internal/autostart`, `internal/browser`,
  `internal/filelock`, `internal/update`, `internal/netproxy`, `internal/paths`,
  `internal/platform`, `internal/printer`, `internal/cerr`, `internal/termsafe`,
  `internal/trayview`, `internal/appicon`, `internal/brand`, `internal/clock`, `internal/locknest`,
  `internal/version`, `cmd/tycswap` and the tray's part of `internal/cli`.
- Left on a Windows machine: the store of an earlier version (including any pre-existing
  `remote.connection.json`, `cache/update_check.json`, and `claude-settings.prev.json` if a
  managed endpoint was not reverted first), a start-at-login entry of the local app, logins of a
  program older than the Go version in the Credential Manager. `design.md`, Migration Plan, says
  what each does and how to retire it safely before upgrading.
- A script that calls `tycswap.exe start`, `upgrade`, `--version` or an account command on native
  Windows stops working. A Claude Code on native Windows whose settings still name the hook
  `tycswap start --started` or a status line with `tycswap start --check` shows that command's
  failure.
