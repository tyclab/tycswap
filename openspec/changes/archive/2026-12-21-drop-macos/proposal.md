# Proposal

## Why

On macOS a session keeps the login it started on and there is no Fable store, so every rule for
starts and logins carries a second case that nothing can move afterwards. The owner drops macOS,
builds included (2026-12-20).

## What Changes

- **BREAKING**: a release carries no macOS binaries. Its assets are the Linux builds (amd64,
  arm64), the Windows build (amd64) and `SHA256SUMS`; publication refuses a draft with any extra,
  wrong-version or unrelated asset and leaves already-published releases untouched.
- **BREAKING**: tycswap does not build for macOS. `go install` there fails and installs nothing.
- **BREAKING**: the native tray adapter `desktop/tray` gives a tray on Linux and Windows only. A Go
  program that used it on a Mac gets `ErrUnsupported` from `New`. Its `Icon` loses `LargePNG` and
  its `Item` loses `Dismiss`, which only the macOS tray read; a program that sets either no longer
  compiles.
- **BREAKING**: `tycswap menubar` and the flag `--menubar` go; both are a usage error like any
  unknown command.
- **BREAKING**: `tycswap migrate --json` loses its `keychain` key and bumps its own `schemaVersion`
  to 2 (unrelated JSON commands stay `schemaVersion` 1).
- **BREAKING**: the usage status `keychain_unavailable` no longer occurs in `list --json`,
  `status --json` and the dashboard state.
- The `macOS` workflow goes. A merge whose CHANGELOG carries any untagged entry is released once
  CI's `test` and `windows` jobs pass (without automatic retry if either ran and failed); no job
  runs on a macOS runner.
- The Keychain backend, the menu-bar tray, the LaunchAgent entry and every macOS branch leave the
  code.
- On Linux, in WSL and on Windows, beside the breaking changes above: help texts and the
  tray's own menu say "tray" where they said "menu bar / tray" or "menu bar", and `tycswap agy --help`
  and `releasectl decide --help` no longer mention macOS; `tycswap upgrade` no
  longer answers that the build for this machine is not published yet, because a release lists every
  build once it is visible, and an update check asks for the release's tag alone;
  `TYCSWAP_DEFAULT_KEYCHAIN_SERVICE` is no longer read; a Claude Code at `/opt/homebrew/bin` is no
  longer looked for (Linuxbrew installs at `/home/linuxbrew/.linuxbrew/bin/claude` and shared
  Homebrew cask detection under `/Caskroom/` with `brew upgrade --cask` stay).
- README, `docs/reference.md`, `docs/agents/releasing.md` and `AGENTS.md` no longer name macOS.

## Capabilities

### New Capabilities

- `supported-platforms`: on which systems tycswap is released and built, and what its build does on
  each. One capability for both platform changes, because "what a build does on a system" is one
  behaviour that later changes can point to instead of carrying platform cases of their own.

### Modified Capabilities

None.

## Impact

- Code: `internal/keychain` (the package), `internal/credstore`, `internal/store`, `internal/core`,
  `internal/switching`, `internal/lifecycle`, `internal/migrations`, `internal/storemigrate`,
  `internal/sessprofile`, `internal/reporting`, `internal/jsonout`, `internal/tray`,
  `internal/autostart`, `internal/netproxy`, `internal/web`, `internal/cli`, `internal/ccversion`,
  the Codex and Agy stores and switchers, `internal/update`, `internal/release`,
  `internal/platform`, `cmd/tycswap`.
- CI and release: `.github/workflows/macos.yml`, `ci.yml`, `release.yml`, `retry.yml`. The ruleset
  of `main` requires `test` and `windows` only and is not changed.
- An installed macOS build keeps working at its version: a replaceable release binary on
  v0.24.0–v0.32.x shows no update notice and `tycswap upgrade` answers that the build for this
  machine is not published yet (while v0.23.3 and earlier offer a newer release by tag alone and
  fail on the missing `SHA256SUMS` line without replacing the binary); a `go install` binary in a
  Go bin directory goes on naming new versions and its `go install` fails without replacing the
  binary; a checkout, package-manager, or non-replaceable build prints its upgrade guidance without
  replacing the binary. What stays on a Mac, and how it is removed, is in `design.md`, Migration
  Plan.
