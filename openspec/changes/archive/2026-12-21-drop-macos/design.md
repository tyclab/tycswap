# Design

## Context

Read on `origin/main` 2a1a412 (v0.32.2). See `proposal.md` for the reason.

- **What macOS lacks.** A session gets a link of its own only on Linux
  (`internal/reporting/sessionlink.go:135-137`). The Fable store does not exist on macOS
  (`internal/store/fable.go:41-43`, the sole error return of `ForFable()` at `37-58`), so a Fable or
  Mythos sign-in is refused there (`internal/lifecycle/storelogin.go:240-248`). A strict Mythos
  start is refused (`internal/cli/startcmd.go:236-240`, `internal/store/nextstart.go:18-20`).
- **What macOS has of its own.** Logins in the Keychain: the package `internal/keychain` (795
  lines in six files) and the Keychain half of the credential store
  (`internal/credstore/store.go:106`, plus the Keychain-only `undo` argument and duplicate API-key
  write path in `internal/credstore/active.go:105-144, 244-273`). A menu-bar tray in Objective-C through cgo
  (`internal/tray/tray_darwin.go`, `tray_darwin.m`, `tray_darwin.h`), the one `import "C"` of the
  repository. A LaunchAgent entry (`internal/autostart/launchagent.go`, called from
  `autostart.go:75-76`, `89-90`, `119-121`). A proxy reader (`internal/netproxy/system_darwin.go`).
  A process stop (`internal/web/kill_darwin.go`). A Keychain migration
  (`internal/migrations/macos.go:38`, registered in `runner.go:18`) and the Keychain step of the
  store move (`internal/storemigrate/storemigrate.go:84-87`, `220-238`).
- **Branches.** `grep -rnE 'platform\.MacOS|"darwin"|internal/keychain"' --include='*.go' internal cmd desktop`
  prints 83 lines in 51 files outside tests and matches 86 test files. `Keychain:` is passed as an
  option in 65 files, 19 of them outside tests. Nine files carry `darwin` in a build constraint.
- **The platform value.** `MacOS` is the zero value of `platform.Platform`
  (`internal/platform/platform.go:13-24`). The Codex and Agy stores read a zero `Platform` in their
  options as "detect it" (`internal/codex/store/store.go:107`, `internal/agy/store/store.go:71`).
- **JSON.** `tycswap migrate --json` emits `schemaVersion: 1` (`jsonout.SchemaVersion`, documented
  as additive at `internal/jsonout/jsonout.go:21-22, 142-146`) with a `keychain` list, empty off
  macOS (`internal/cli/migrate.go:77-105`). The usage status `keychain_unavailable` is produced for
  the active account where the Keychain cannot be read (`internal/reporting/collect.go:257-258`,
  `internal/jsonout/jsonout.go:29`, `130-131`).
- **Words on the other systems.** `tycswap menubar` prints "The menu bar is only available on
  macOS; the tray app is `tycswap app`." and exits 1 (`internal/cli/dispatch.go:202-209`), held by
  `TestMenubarNotAvailable` (`dispatch_test.go:135-148`), which asks for the words "menu bar" and
  `tycswap app`. "menu bar / tray" stands in `dispatch.go:166`, `appcmd.go:221`, `462`, `757`,
  `remote.go:624`, `767`, `background.go:70`, `87`, `help.go:70`; `appshell.go:293` says "run in
  the menu bar from login on"; comments in `appicon.go:207`, `reporting/snapshot.go:78`,
  `providers/providers.go:2` and `internal/tray/tray.go:1-3,51,150,164,191` also name "menu bar"
  or macOS; the last line of `tycswap start --help` names macOS (`startcmd.go:1106`), `tycswap agy
  --help` says `"not yet verified on macOS or Windows"` (`internal/cli/agy.go:589`), and
  `releasectl decide --help` says `"the merge commit CI or macOS completed on"`
  (`internal/release/releasectl/main.go:109`).
- **Release.** The `darwin` job builds two binaries on a Mac and `attach-darwin` adds them to the
  release (`.github/workflows/release.yml:140-181`, `220-249`). The Release workflow starts when CI
  or macOS completes (`release.yml:14-16`). The gate takes the runs of both workflows
  (`internal/release/jobs.go:83-117`, `121-165`; `lookups.go:218-233`), giving a failed job
  precedence over a wait (`jobs.go:101-117`), and `DecideRetry` refuses automatic retry whenever
  any job ran and failed alongside a runnerless job (`jobs.go:186-213`). The assets are listed in
  `publish.go:26-40`, the plan's `darwin` output in `decide.go:43-71`, `109`, `121-126`. A merge
  releases every entry its `CHANGELOG.md` holds over the newest reachable `v*` tag—so a later
  doc-only merge carries an earlier untagged entry (`lookups.go:17-31`, `60-85`, `decide.go:82-87`)—
  while a merge with no untagged entries, or whose entries a later tag carries, releases nothing.
  `publish.go:62-110, 171-225, 228-256` currently deletes unfinished assets (`75-85`), uploads
  local builds (`86-105`), and runs `syncSums` (`171-225`, hashing every uploaded asset matching
  `binaryPrefix(tag)` and deleting/re-uploading `SHA256SUMS`) before checking `!rel.Draft` in
  `finish` (`230-248`), and `binaryPrefix(tag)` ignores wrong-version binaries (a different tag)
  and unrelated assets on a draft; meanwhile `PublishedMissing` (`lookups.go:191-217`) and `Decide`
  (`decide.go:113-127`) schedule repair builds whenever an already-published release lacks
  `SHA256SUMS` or an expected build.
- **The release tests read recorded job listings.** Six files in `internal/release/testdata` are
  recordings of GitHub's answers. Tests take jobs out of them by name, also where the job is not
  the subject: `TestGateRelease` takes its job without a runner from the file
  `jobs-45598548351-attempt1-macos-no-runner.json` to say that `windows` found no runner
  (`jobs_test.go:109-135`); `TestFoundNoRunnerOnRecordedJobs` (`26-46`), `TestDecideRetry`
  (`163-172`) and `TestRetry` (`lookups_test.go:128`) read the others.
- **CI.** `.github/workflows/macos.yml` runs the suite on a Mac. `ci.yml:68` vets the darwin build
  from Linux. `ci.yml:53-60` requires more than one job of `release.yml` to run
  `releasectl publish`; these are `publish` and `attach-darwin`.
- **Update.** A binary taken from a release is offered a newer release only once that release's
  `SHA256SUMS` lists the build for its machine; a build from source is offered the tag alone
  (`internal/update/checker.go:142-159`). `UpgradePlan` and `SelfUpgrade` (`download.go:90-111`,
  `upgrade.go:115-162`) route a replaceable release binary to `downloadUpgrade` (where a missing
  `SHA256SUMS` line prints that the build for this machine is not published yet and exits 0;
  `download.go:251-255`, `308-316`), a module build in a Go bin directory to `go install …@latest`
  (`download.go:44-45`, `96`), and a checkout, package-manager, `go install` elsewhere or
  non-replaceable build to print-only guidance (exit 1).
- **When a release becomes visible.** A draft is published only once the Linux and Windows builds
  and their lines in `SHA256SUMS` are attached (`internal/release/publish.go:228-256`). The macOS
  builds follow later, which is the one case in which a visible release lacks the line of a build
  it will carry; `BuildPendingError` and the probe of the update check exist for it
  (`download.go:308-316`, `checker.go:146-157`; commit 7ac05de, 2026-11-25).
- **What only the macOS tray reads.** `tray.Item.Dismiss` (`internal/tray/tray.go:52`, read at
  `tray_darwin.go:152`) and `tray.Icon.LargePNG` (`internal/tray/tray.go:141`, read at
  `tray_darwin.go:73-83`) are read by the macOS tray alone, and with them the counted badge
  (`internal/appicon/countbadge.go:67-120`, `internal/cli/appcmd.go:593-605`,
  `updatesshell.go:29-69`). `desktop/tray` exports both types as aliases (`desktop/tray/tray.go:6-7`);
  the one program outside this repository that imports it sets neither field (read by the lead,
  2026-12-20).
- **The Codex and Agy stores' platform.** Its one reader chooses the Keychain
  (`internal/codex/store/store.go:769`, `internal/agy/store/store.go:652`).
- **Claude Code under Homebrew.** Homebrew's live `claude-code` cask
  (`formulae.brew.sh/cask/claude-code`) ships Linux amd64 and arm64 casks under `Caskroom`, so a
  Linuxbrew binary at `/home/linuxbrew/.linuxbrew/bin/claude`
  (`internal/ccversion/ccversion.go:201`) can resolve into `/Caskroom/` and upgrade via
  `brew upgrade --cask` (`ccversion.go:46, 58-59, 69-70, 96, 104-110, 140, 147, 232, 298-314,
  402-407`). Only the macOS search prefix `/opt/homebrew/bin/claude` (`ccversion.go:199`) and
  `/opt/homebrew/...` test paths (`ccversion_test.go:26, 59`, `claudecodeshell_test.go:11, 17`,
  `update/download_test.go:501`) are macOS-only; `{"/cellar/", "Homebrew"}` in
  `internal/update/download.go:145` likewise matches Linuxbrew Cellar installs of tycswap.
- **Outside the repository.** The ruleset of `main` requires the status checks `test` and
  `windows` only (read from the repository's rulesets, 2026-12-20); the sentence of
  `renovate.json:17` that names `macos` is out of date.
- **Docs.** `README.md:11`, `29-31`, `51-52`, `61`, `89-91`;
  `docs/reference.md:11`, `15`, `23`, `29`; `docs/agents/releasing.md:32-38`; `AGENTS.md:17`;
  `renovate.json:17`; the guide of the dashboard (`internal/web/static/index.html:347`, `366`, `517`,
  `557`, `591`). (`README.md:113-131` "Native tray adapter" already names only Linux and Windows.)

## Goals / Non-Goals

**Goals:** no macOS binary is released or built; no file, branch, job or sentence for macOS is left
in code, workflows and docs; Linux, WSL and Windows change only where `proposal.md` says so.

**Non-Goals:** the other systems Go can build for (the BSDs) are not touched. The Windows build is
the subject of `reduce-windows-build-to-tray`. Nothing is deleted on a user's Mac. The CHANGELOG's
older entries keep their words.

## Decisions

- **The program is excluded from a macOS build** by a build constraint on `cmd/tycswap`, so
  `go install` stops with the Go tool's message (owner decision, 2026-12-20). Rejected: deleting
  the macOS files and nothing more; the files written for every Unix would still compile into a
  binary that nobody tests. Rejected: a macOS binary that prints one line and exits 1;
  `tycswap upgrade` of a go-installed v0.32 runs `go install …@latest` (`download.go:96`) and would
  put it in place of a working tycswap.
- **The code goes in the same change as the release.** Rejected: stop releasing and keep the code.
  Every later change would still have to keep the 83 branches compiling and say what it does on
  macOS.
- **The tray's stub is built for every system other than Linux and Windows.**
  `internal/tray/tray_stub.go:1` loses its `darwin` terms. Rejected: excluding `desktop/tray` from
  those builds; a program that imports it would fail to compile instead of getting the
  `ErrUnsupported` it already handles.
- **The credential store keeps one backend.** The type that chooses between Keychain and files
  keeps its file half, and `store.Options` loses its `Keychain` field. Rejected: keeping the field
  with a nil value; 65 files would go on passing an argument that nothing reads.
- **The Keychain leaves callers first.** The field is removed in three steps that each compile:
  the stores stop reading the client, the callers stop passing it, the field and the package go.
  Rejected: deleting `internal/keychain` first; thirteen packages import it.
- **The zero value of the platform stays unassigned, and the Codex and Agy stores lose their
  platform.** `MacOS` goes and no other value takes zero, so that a `Platform` nobody set never
  reads as Linux. `Options.Platform` and the field behind it go from both stores and both
  switchers with the Keychain choice, their one reader. Rejected: letting `Linux` become zero.
  Rejected: keeping the option; nothing would read it.
- **The release gate reads one workflow.** `GateRelease` takes CI's jobs alone while keeping
  block-over-wait precedence (`jobs.go:101-117`), and `DecideRetry` keeps refusing automatic retry
  whenever any job ran and failed beside a runnerless job (`jobs.go:186-213`); the plan loses its
  `darwin` output; `release.yml` loses the jobs `darwin` and `attach-darwin` and starts on CI's
  completion only. The check in `ci.yml:53-60` loses its condition "more than one job" and keeps
  the two conditions on the concurrency group. Rejected: removing that check; a second publishing
  job added later would then go unchecked.
- **Publication validates all draft asset names before the first write and protects
  already-published releases before the first write.** Once `attach-darwin` goes, no automated
  post-publish repair is permitted: only missing releases and unpublished drafts are built and
  published. In `PublishedMissing` (`lookups.go:191-217`), any existing published release
  (`rel != nil`) returns `Missing{}` so `Decide` (`decide.go:113-127`) schedules no build for
  historical published tags (`MissingFrom` leaves `decide.go`). In `Publisher.Run`
  (`publish.go:62-110, 171-225`), immediately after `ensure` returns `rel` and before any
  `DeleteAsset`, `UploadAsset`, `syncSums` or `UpdateRelease` call:
  1. if `!rel.Draft`, log that the published release stays untouched and return `nil` with zero
     writes;
  2. on a draft, after reading `localBuilds` and `p.API.Assets(ctx, rel.ID)`, validate **every**
     existing draft asset name (including non-uploaded / `"starter"` assets!) against
     `LinuxWindowsAssets(p.Tag)` + `SHA256SUMS`, and every name in `localBuilds` against
     `LinuxWindowsAssets(p.Tag)`, **before** deleting unfinished assets (`75-85`), **before**
     uploading (`86-105`), and **before** calling `syncSums` (`171-225`). If any unexpected asset
     (extra same-version binary, wrong-version binary or unrelated file — uploaded or `"starter"`)
     is present, fail immediately with zero API writes so the release stays an unmodified draft;
  3. only after validation passes, delete unfinished expected uploads, upload missing expected
     builds, run `syncSums` (which also refuses any unexpected asset or hash mismatch), and in
     `finish` (`228-256`) before `UpdateRelease` when `p.Publish`, re-verify the complete asset set
     is **exactly** the four expected uploaded names (`LinuxWindowsAssets(p.Tag)` + `SHA256SUMS`)
     with matching hashes for the three builds.
  Rejected: checking only uploaded assets or deferring draft validation to `finish` (which lets
  `75-85` delete an unexpected `"starter"` asset or lets `syncSums` at `171-225` overwrite
  `SHA256SUMS` before `finish` refuses), checking only `binaryPrefix(tag)` (which lets a
  wrong-version binary or unrelated asset publish), or letting `PublishedMissing` / `Run` mutate
  historical published releases before `finish` runs.
- **The recorded job listings stay,** all six, with their names. They are recordings of GitHub's
  answers, and the tests of what stays read them: a job that found no runner
  (`jobs_test.go:26-46`), the gate on CI's jobs (`109-135`), the retry (`163-172`;
  `lookups_test.go:79-82`, `137-166`). The job without a runner in them is the one named `macos`;
  no other recording of that answer exists. Rejected: deleting the three whose names carry macOS;
  the retry of a job without a runner stays and would lose its evidence. The assertions of
  `TestPublishThenAttachDarwin` on what a first publication shows (assets, sums, notes, latest;
  `publish_test.go:53-67`) move into the test of the one publication.
- **`tycswap menubar` goes**: the command, the flag `--menubar`, the alias and the help line
  (`internal/cli/dispatch.go:68-69`, `200-209`; `parse.go:45`, `279-283`; `translate.go:31`;
  `validate.go:19`; `help.go:71`). It existed to answer for the macOS menu bar; it is a usage
  error like any unknown command afterwards. Rejected: keeping its line without macOS; a command
  that only says it is retired is old code.
- **`migrate --json` loses its `keychain` key and bumps its own `schemaVersion` to 2** (owner
  decision, 2026-12-20: "Bump affected to v2", marked BREAKING in CHANGELOG). Unrelated JSON
  commands keep `jsonout.SchemaVersion` (1). The `keychain` key held a list that is empty off macOS
  (`internal/cli/migrate.go:77-105`). Rejected: keeping an empty list under schema version 1,
  dropping `keychain` under schema version 1 (which violates schema v1's additive contract at
  `internal/jsonout/jsonout.go:21-22, 142-146`), or bumping `jsonout.SchemaVersion` globally for
  unrelated commands.
- **The usage status `keychain_unavailable` goes with the code that produces it.** No build can
  produce it any more. Rejected: keeping a status nothing can report.
- **The pending build goes.** With the macOS builds gone, a visible release lists every build it
  carries, so `BuildPendingError`, the answer of `tycswap upgrade` that the build for this
  machine is not published yet (`download.go:251-255`), the unused `tag` parameter of `checksum`
  (`download.go:251, 322-338`) and the `SHA256SUMS` request of every update check
  (`checker.go:153-156`) go. A `SHA256SUMS` without the line of the build is an ordinary error of
  the verification (`download.go:320-338`). A machine without a published build keeps its line
  "has no build for this platform" (`checker.go:150-152`). Rejected: keeping the probe or the unused
  `tag` parameter; no release of the two remaining systems can be in that state.
- **`desktop/tray` loses `Icon.LargePNG` and `Item.Dismiss`** with their one reader. Rejected:
  keeping fields that no tray reads; a program that set them would compile and get nothing.
- **Only `/opt/homebrew/bin/claude` leaves `ccversion`; `ccversion.Homebrew`, `/Caskroom/`,
  `/home/linuxbrew/.linuxbrew/bin/claude` and `update`'s `/cellar/` detector stay.** Because
  Homebrew's live `claude-code` cask (`formulae.brew.sh/cask/claude-code`) ships Linux amd64 and
  arm64 casks under `Caskroom`, Linuxbrew installs at `/home/linuxbrew/.linuxbrew/bin/claude`
  (`ccversion.go:201`) can resolve into `/Caskroom/` and upgrade via `brew upgrade --cask`.
  Therefore `ccversion.Homebrew`, `Installed.Cask`, `defaultCask`, `Endpoints.Homebrew`,
  `/Caskroom/`, `brew upgrade --cask`, `brewSeat`, `/home/linuxbrew/.linuxbrew/bin/claude`, and
  `{"/cellar/", "Homebrew"}` (`internal/update/download.go:145`) all stay; only the macOS search
  candidate `/opt/homebrew/bin/claude` (`ccversion.go:199`) leaves production code, and
  `/opt/homebrew/...` paths in tests (`ccversion_test.go:26, 59`, `claudecodeshell_test.go:11, 17`,
  `update/download_test.go:501`) switch to Linuxbrew `/home/linuxbrew/.linuxbrew/...` paths with a
  Linuxbrew `/home/linuxbrew/.linuxbrew/bin/claude` -> `Caskroom` symlink fixture added in
  `ccversion_test.go`. Rejected: removing `ccversion.Homebrew` and `/Caskroom/` (which would break
  Linuxbrew cask detection and select `claude update` instead of `brew upgrade --cask`); or keeping
  `/opt/homebrew/bin/claude` (macOS-only search path).
- **`ForFable()` becomes infallible atomically with its callers, `dispatchMenubar` leaves before
  `platform.MacOS`, and `credstore/active.go` collapses its Keychain-only undo path.** Once
  `platform.MacOS` leaves `internal/store/fable.go:37-58`, `ForFable()` can never fail. Changing
  `(*store.Store).ForFable()` to return `*store.Store` (and `(*core.Switcher).ForFable()` to
  `*core.Switcher`, `cli.newFableAdapter` to `fableAdapter`) lands atomically in one compiling
  commit with all callers (`store`, `core`, `switching`, `lifecycle`, `reporting`, `cli`), deleting
  `fableScope()`, every dead nil fallback (`store/fable.go:75-81, 126-129, 147-150, 167-170,
  219-222, 370-374, 394-397, 440-443`) and every unreachable error check (including
  `lineageRefusal`), while keeping real I/O errors everywhere. Likewise, `dispatchMenubar`
  (`internal/cli/dispatch.go:203`, which references `platform.MacOS`) is removed before deleting
  `platform.MacOS` so every intermediate commit compiles cleanly. In
  `internal/credstore/active.go:105-144, 244-273`, removing Keychain leaves
  `writeManagedCredentials`'s `undo` parameter, `WriteActiveAccount`'s duplicate API-key branch,
  `writeOAuthCredentialsBeforeFile` and `clearOAuthLogin`'s `beforeFile` callback dead; collapsing
  them lets `WriteActiveAccount` delegate API keys to `WriteActive` while preserving `fileOnly`
  refusal and OAuth seat-wide carry-over. Rejected: package-by-package signature changes that break
  intermediate commits, removing `platform.MacOS` before `dispatchMenubar`, or keeping
  `(*Store, error)` on `ForFable()` and `undo bool` on `writeManagedCredentials` (leaving
  unreachable fallbacks that function-level `deadcode` does not flag).
- **The BSD half of the password prompt stays here.** `noecho_termios_bsd.go` loses `darwin` from
  its constraint; the file goes in `reduce-windows-build-to-tray`, where the account packages
  build for Linux only. Rejected: deleting `noecho_termios_bsd.go` here; as Non-Goals states, the
  other BSDs are not touched in this change and still compile `internal/lifecycle` with it.

## What goes

Checked on the code at `2a1a412` against the removal trace of 2026-12-20 that is kept with the
planning notes. A symbol is listed where every reader of it goes too.

**Files.** `.github/workflows/macos.yml`; `internal/keychain/` (six files);
`internal/tray/tray_darwin.go`, `tray_darwin.h`, `tray_darwin.m`, `tray_darwin_test.go`,
`testdata/active_rows_darwin.m`; `internal/autostart/launchagent.go`;
`internal/netproxy/system_darwin.go`; `internal/web/kill_darwin.go`;
`internal/migrations/macos.go`; `internal/appicon/countbadge.go` and `countbadge_test.go`, after
`nearStroke` and `segmentDist2` moved into `appicon.go`, which draws the mark with them
(`appicon.go:154`).

**Build constraints.** `darwin` leaves `internal/netproxy/system_other.go:1`,
`internal/web/kill_unix.go:1`, `kill_other.go:1`, `internal/tray/tray_stub.go:1` and
`internal/lifecycle/noecho_termios_bsd.go:1`; `cmd/tycswap/main.go` gets `!darwin`.

**Symbols, by package.**

| Package | Goes |
|---|---|
| `platform` | `MacOS` with its arms in `Detect` and `String` (`platform.go:15`, `29-30`, `46-47`) |
| `storenames`, `ccfile` | `KeychainAccount`, `KeychainAccountPrev`; `KeychainServiceName` with its three tests |
| `sessprofile` | `DeleteMacOSKeychainEntry`; the client parameter of `InvalidateSessionCredentials`, `DeleteSessionProfile`, `ReadSessionCredentials`, and the Keychain arm of the last |
| `credstore` | the Keychain half: the service names, the retry and cooldown values, `LastActiveBackend`, the second result (`keychainUnavailable`) of `ReadActive` — keeping `(value string, err error)` through `credstore.Store`, `FileKeychainStore`, `store.profileCredentials` (`store/scope.go:73`) and every caller — `Config.Platform`, `FileKeychainStore.platform`, `FileKeychainStore.mu`, `FileKeychainStore.sleep` (`store.go:69`, `77`, `84`, `175`; `sleep` is called only by Keychain retries at `active.go:66`, `350`), the fields `kc`, `cache`, `disabledUntil`, `lastActiveBackend`, the methods `macOS`, `useKeychain`, `learn`, `pinFileMode`, `setBackend`, `kcGet`, `kcSet`, `kcDelete` (`store.go`); every Keychain reader, writer and rollback of `active.go` and `backup.go`, `KCReadBackup` and `KCWriteBackup` among them; and the Keychain-only `undo` parameter of `writeManagedCredentials`, `WriteActiveAccount`'s duplicate API-key branch (`active.go:105-144, 244-273`, delegating API keys to `WriteActive` while keeping `fileOnly` refusal and OAuth seat-wide carry-over), `writeOAuthCredentialsBeforeFile` (`active.go:206`), and `clearOAuthLogin`'s `beforeFile` callback (`active.go:403`) |
| `store` | `Options.Keychain`, the field behind it, `Keychain()` (`store.go:192`), `migHost.Keychain()` (`store.go:224`), `DefaultKeychainService`, `validDefaultService`, the read of `TYCSWAP_DEFAULT_KEYCHAIN_SERVICE` (`store.go:123`), `ErrFableUnsupported`, `fableScope()` and all nil fallbacks and dead `ForFable()` error returns/checks (`fable.go:21, 37-58, 75-81, 104-107, 126-129, 147-150, 167-170, 219-222, 323-326, 342-345, 358-361, 370-374, 394-397, 440-443`; `fableparking.go:65`; `loginowner.go:22`; `ownertest/ownertest.go:167`), making `ForFable() *Store` infallible (keeping real I/O errors), and the macOS arms of `defaulthandoff.go`, `profilecredentials.go`, `legacyclaims.go`, `legacyrelease.go`, `legacyretire.go`, `scope.go` |
| `migrations` | `macos.go` and its registration in `runner.go:18`; `Host.Keychain()` and its macOS comment (`host.go:24, 26`); `fakeHost.Keychain()` (`migrations_test.go:57`) |
| `core` | the error return of `(*Switcher).ForFable()` (returning `*Switcher`) and dead `ForFable()` error checks (`internal/core/fable.go:16-22, 54-58, 87-90, 118-121`) |
| `codex/store`, `agy/store`, their switchers and transfers | `KeychainService`, `Options.Keychain`, `Options.Platform`, the fields behind both, `UsesKeychain`, `useKeychain`, `PurgeSlots` and its two wrappers, the Keychain arms of the snapshot functions |
| `agy/authfile` | the two `darwin` arms of `livekeyring_unix.go` with `errDarwinOversize`, `darwinKeychain`, `darwinFitsStdin`; `goKeyringBase64Prefix`, `goKeyringHexPrefix`, `encodeGoKeyringBase64`, `decodeGoKeyringSecret` (`livekeyring.go:18-19`, `123-145`) |
| `agy/procdetect`, `browser`, `groups`, `netproxy` | the `darwin` term of `foldCase` (`processes.go:56`); the `open` launcher (`browser.go:49-51`); `darwinSystemAlias` (`registry.go:103-105`, `114-129`); `parseScutil` (`netproxy.go:126-166`) |
| `autostart` | `Config.Run`, the `launchctl` runner and the three `darwin` arms (`autostart.go:35-36`, `56-65`, `75-76`, `89-90`, `119-121`) |
| `tray`, `desktop/tray`, `appicon` | `Item.Dismiss`, `Icon.LargePNG` and every literal that sets them (`appshell.go`, `traypanel.go`, `appcmd.go:593-605`); `DrawCounted`, `PNGCounted` and the geometry of the counted badge |
| `switching` | `KeychainFollowupNote` (`authmode.go:28`); the second result (`kcUnavailable` / `unavailable`) of `ReadActive` in `perform.go:154-167` and `withdraw.go:34-41`, `91-96` (keeping `readErr` so an unreadable active credentials file prevents a switch and leaves the backup intact) and the words "(Keychain unreadable?)" (`perform.go:166`, `734-748`); the dead `ForFable()` error checks (`fable.go:40, 163`) |
| `reporting`, `jsonout` | `reportKC`, `AccountInfo.KeychainUnavailable`, the Keychain result of the live read (`info.go:76`, `status.go:262-270`, `collect.go:257-259`), the dead `ForFable()` error checks (`defaultmodels.go:683`, `fable.go:57, 95`, `fableroom.go:62`, `132`, `logins.go:215`, `241`, `sessionlink.go:684`), `UsageKeychainUnavailable`, its line in `render.go:34` |
| `lifecycle` | the Keychain source of an added login (`addsource.go:14`, `25`, `34-41`, `54-60`); the Keychain loops and words of `purge.go`; `lineageRefusal` and its two call sites (`storelogin.go:52`, `220`, `240-248`) and every dead `ForFable()` error check (`fablelogin.go:36, 119, 157`, `fableparking.go:31, 102, 270`, `purge.go:302`, `storelogin.go:191, 277`, `withdraw.go:41, 143`); the unused second-result checks on `ReadActive` (`fableparking.go:129`, `183`, `284`) |
| `storemigrate` | `Options.Platform`, `Options.Keychain`, `KeychainItem`, `Report.Keychain`, `planKeychainFiles`, `keychainItems`, `copyKeychain`, `writeFallback`, `backupAccount`, `claudeBackupAccounts`, `rosterEmails`, the case `keychain-file`, and `copyTree`'s `inFiles` parameter and branch (`storemigrate.go:276-283`, `304`, `379-382`) |
| `update` | the `MacOS` case of `AssetName` (`download.go:173-174`); `BuildPendingError`, its branch in the upgrade, the unused `tag` parameter of `checksum` (`download.go:251, 322-338`), the macOS comment at `download.go:143`, and the probe of the check |
| `release` | `DarwinAssets`, `Missing.Darwin`, `MissingFrom` (`decide.go:46-59`), `Plan.Darwin`, the output `darwin`, `MacOSWorkflow`, `gateMacOS`, the second argument of `GateRelease`, the parameter `everyAttempt` of `runJobs` (`lookups.go:241-258`) with `RunJobs.Attempts` (`jobs.go:73`), and ` or macOS` in `releasectl/main.go:109` |
| `ccversion` | the macOS-only search candidate `/opt/homebrew/bin/claude` (`ccversion.go:199`) |
| `cli` | `loginKeychain` and the client parameter of the login scratch and its clean-up (`addlogin.go:27`, `42-46`, `177-200`; `logincleanup.go`); `newFableAdapter`'s error return and dead branches (`fabletick.go:40-46, 158, 167-170`) and every dead `ForFable()` error check (`adapters.go:221`, `addlogin.go:264-267, 273-275`, `fableplacement.go:124`, `logincmd.go:269-273`, `sessionplacement.go:308`, `startallocation.go:157`, `startstarted.go:137`, `webfacades.go:332`); `menuKeychain`, `errMenuReadOnly`, `menuFableStore`, `menuNoFable`, `menuNoMythos` and every arm on them; the `darwin` arms of `background.go:43-45` and `setupterminal.go:109-112`; `dispatchMenubar` with the flag, the alias and the parser field; `trayOnKeychain` (`appshell.go:693-695`, `714`); `attentionCount`, the count of `appIconBadge`, `maxBadge` and `badgeIcons` (`updatesshell.go:29-69`); `macOS or ` in `agy.go:589`; the `keychain` field of `migrate --json` (bumping its `schemaVersion` to 2) and its printed lines (`migrate.go:44`, `83-85`, `92`, `101`, `154-161`); the Keychain case of `trayorder.go:117` |

**Tests and fixtures.** The whole files `internal/cli/homekeychain_test.go`,
`internal/switching/keychainrollback_test.go`, `internal/credstore/oversize_test.go`,
`remainderfallback_test.go`. In shared files: the five macOS tests of
`credstore/managedrollback_test.go`, `TestMacOSIsHonouredOnlyWithAnInjectedKeychain`
(`codex/store/store_test.go:968`), `TestSafePathDarwinSystemAliases`,
`TestStartOnMacOSLeavesAFableSessionAsBefore`, `TestForFableRefusedOnMacOS` (`store/fable_test.go:191-204`),
the macOS `ErrFableUnsupported` cases of `lifecycle/storelogin_test.go:238-246, 277-284` and
`cli/cvpround_test.go:134-140`, `TestShellRowsThatCloseTheMenu` and the `Dismiss` checks at
`accountsmenu_test.go:40, 77, 124-136`, the counted-badge assertions of
`updates_e2e_test.go:236-239, 265-267` and `updatesshell_test.go:80-124, 180-217`,
`TestMenubarNotAvailable` and the `menubar` rows of `menucommands_test.go:54` and
`menucoverage_test.go:299`, `316`, the `UsageKeychainUnavailable` / `keychain_unavailable` /
`spanKeychain` sentinel cases in `internal/jsonout/jsonout_test.go:33`,
`internal/reporting/fetch_test.go:159`, `internal/tui/rosterspec_test.go:103, 112, 126-127, 851`,
`internal/tui/table_props_test.go:871, 1588, 2831`, `internal/tui/data_test.go:77`,
`internal/web/state_test.go:402`, and `internal/cli/traypanel_test.go:196` (plus the `keychain`
wording in `internal/tui/autoview_test.go:1231` and `internal/web/actions_test.go:68`),
`fakeHost.Keychain()` in `internal/migrations/migrations_test.go:57`, the `/opt/homebrew/...`
paths of `ccversion_test.go:26, 59` (updated to Linuxbrew `/home/linuxbrew/.linuxbrew/...` paths,
plus a Linuxbrew `/home/linuxbrew/.linuxbrew/bin/claude` -> `Caskroom` symlink fixture),
`brewSeat`'s macOS comment and `/opt/homebrew/...` paths in `claudecodeshell_test.go:11, 17`
(updated to Linuxbrew `/home/linuxbrew/.linuxbrew/...`, keeping `brewSeat` and all Homebrew cask
assertions intact), the `/opt/homebrew/Cellar/...` path of `update/download_test.go:501` (updated
to Linuxbrew's `/home/linuxbrew/.linuxbrew/Cellar/...`), `darwinDist` and its calls in
`release/publish_test.go:31, 72, 98, 106, 126`, the macOS cases of the menu tests,
`livekeyring_unix_test.go`, `identity_test.go:15-33`, `autostart_test.go`, `netproxy_test.go`,
`checker_test.go`, `download_test.go`, `shape_test.go`, `source_test.go:135`, and of the release
tests; every `Keychain:` and `Platform: platform.MacOS` argument and every 2-to-1 `ForFable()`
call update in tests. The six recorded job listings stay.

**Texts and flags.** `tycswap menubar` and `--menubar`; "menu bar / tray", "menu-bar" and "menu bar"
in `help.go:70`, `dispatch.go:166`, `appcmd.go:221`, `462`, `757`, `remote.go:624`, `767`,
`background.go:70`, `87`, `appshell.go:293`, plus comments in `appicon.go:207`,
`reporting/snapshot.go:78`, `providers/providers.go:2` and `internal/tray/tray.go`; the last line of
`tycswap start --help` (`startcmd.go:1106`); `macOS or ` in `tycswap agy --help` (`agy.go:589`);
` or macOS` in `releasectl decide --help` (`releasectl/main.go:109`); the three notes and lines
named under `switching` and `reporting`; the lines of the guide of the dashboard.

**Environment variables.** `TYCSWAP_DEFAULT_KEYCHAIN_SERVICE`.

**JSON.** The key `keychain` of `migrate --json`, with `migrate --json`'s `schemaVersion` bumped
from 1 to 2 (unrelated commands stay `schemaVersion` 1); the usage status `keychain_unavailable`
(`jsonout.go:29`, `130-131`) and its label in `internal/web/static/app.js:620`.

**Workflows and documentation.** `macos.yml`; in `release.yml` the trigger `macOS`, the output
`darwin`, the jobs `darwin` and `attach-darwin`; in `retry.yml` the trigger; in `ci.yml` the darwin
vet and the condition `length > 1`; `renovate.json:17`; the lines of `README.md`,
`docs/reference.md`, `docs/agents/releasing.md` and `AGENTS.md` named in Context.

## What stays although it looks removable

| What | Why it stays |
|---|---|
| `internal/oauth/windows.go` | quota time windows, not the system; read by auto-switch, the reports and the lists |
| `nearStroke`, `segmentDist2` | `appicon.Draw` draws the mark with them on Linux and Windows (`appicon.go:154`); they move out of `countbadge.go` |
| `ccversion.Homebrew`, `Installed.Cask`, `defaultCask`, `Endpoints.Homebrew`, `/Caskroom/`, `brew upgrade --cask`, `/home/linuxbrew/.linuxbrew/bin/claude` (`ccversion.go:201`) and `brewSeat` | Homebrew ships Linux amd64/arm64 `claude-code` casks under `Caskroom`, so Linuxbrew installs resolve into `Caskroom` and upgrade via `brew upgrade --cask` |
| the Homebrew row of the install shape (`update/download.go:145`) | a Linux Homebrew cellar (`{"/cellar/", "Homebrew"}`) |
| the six recorded job listings | read by the tests of the gate and of the retry |
| `tray.Asker`, `Tray.SetTitle` | the update question of the Windows tray (`appcmd.go:575-585`); the title of the Linux tray |
| `platform.Unknown` and the `default` arm of `Detect` | every system that is neither Linux nor Windows |
| `internal/migrations` and `internal/wincred` | the Windows migration still reaches them; both go in `reduce-windows-build-to-tray` |
| `store.SupportsMythosStart` | answers for every system that is not Linux or Windows; goes in `reduce-windows-build-to-tray` |

## Risks / Trade-offs

- The diff is large and touches the credential store → the order of `tasks.md` keeps every commit
  building for Linux and Windows; tests on Linux that name no macOS pass unedited except mechanical
  signature/field updates where `ReadActive` loses its second result (`store/refreshcrash_test.go`,
  `reporting/harvest_test.go`, `lifecycle/helpers_test.go`), `ForFable` loses its error return,
  `Item.Dismiss` / `LargePNG` / counted-badge assertions leave (`cli/accountsmenu_test.go`,
  `cli/updates_e2e_test.go`, `cli/updatesshell_test.go`), `/opt/homebrew/...` fixture paths switch
  to Linuxbrew (`/home/linuxbrew/.linuxbrew/...`) in `ccversion/ccversion_test.go`,
  `cli/claudecodeshell_test.go` and `update/download_test.go`, or the removed
  `UsageKeychainUnavailable`/`keychain_unavailable` sentinel case leaves `jsonout/jsonout_test.go`,
  `reporting/fetch_test.go`, `tui/{rosterspec,table_props,data,autoview}_test.go`,
  `web/{state,actions}_test.go`, and `cli/traypanel_test.go`, keeping all non-macOS assertions
  intact.
- A Go program that used `desktop/tray` on a Mac loses its tray, and one that sets `LargePNG` or
  `Dismiss` no longer compiles → the CHANGELOG entry says so.
- A release no longer proves that anything builds with cgo → nothing in the repository uses cgo
  after this change; `grep -rn 'import "C"' --include='*.go' .` prints nothing.

## Migration Plan

- What stays on a Mac, and how its owner retires and removes it safely. Nothing reads any Mac state
  once the binary is gone, but the order matters so Claude Code settings and rotating OAuth tokens
  are not damaged:
  - **Restore managed API-key endpoint settings first (before retiring or deleting `~/.tycswap`).**
    If the Mac is currently on a managed API-key endpoint account, use `tycswap` on the Mac to
    switch away from it first: `claude-settings.prev.json` inside `~/.tycswap` is the only record
    that restores Claude Code's prior `~/.claude/settings.json` values
    (`internal/lifecycle/purge.go:54-58`, `internal/switching/endpoint.go:180-204`). Verify that
    `~/.claude/settings.json` was restored without displaying any secret values; if restoration
    fails, preserve `claude-settings.prev.json` so recovery remains possible.
  - **Stop all Mac writers BEFORE the final export/transfer, and keep them stopped.** Quit every
    running Claude session, `tycswap app`, `tycswap web`, `tycswap auto` and any polling process,
    unload the LaunchAgent via `launchctl bootout gui/$(id -u)/io.github.tyclab.tycswap` (and the
    `.remote` label where the remote tray was registered), and keep them stopped across and after
    export. Every OAuth refresh rotates the refresh token, so a copied login survives only until
    one side refreshes it (`docs/agents/login-ownership.md:5-14`); if the Mac stays active, do not
    transfer its rotating OAuth login — create independent sign-ins on Linux with
    `tycswap add --login` instead.
  - **Export, import, restore metadata, and verify on Linux BEFORE deleting anything on the Mac.**
    Capture Claude's non-exported metadata (OAuth start eligibility, disabled flags, model
    allocations/forces) separately on Mac and Linux before importing (see below). Run
    `tycswap export`, `tycswap codex export`, and `tycswap agy export` to separate private
    unencrypted files (`internal/transfer/export.go:205-231`) and delete each file once imported —
    batch exports can skip accounts missing stored credentials or snapshots
    (`internal/transfer/export.go:143-153`). Reconcile Claude accounts by email **and organization
    UUID** (creating new Linux Fable and Mythos sign-ins since export carries default logins only,
    `README.md:68-70`), and reconcile Codex and Agy rosters by their provider `accountKey` (which
    both export alongside disabled flags, with no organization UUID). Restore Claude start
    eligibility, disabled flags, and model allocations/forces, and verify `tycswap start --list`,
    `tycswap list`, and every working destination login separately for Claude, Codex and Agy
    (without printing authentication payloads) before the first managed start and BEFORE deleting
    anything on the Mac.
  - **Remove LaunchAgent plists and confirmed tycswap-owned Keychain items only after verification.**
    Delete `~/Library/LaunchAgents/io.github.tyclab.tycswap.plist` (and `.remote` where present).
    Remove ONLY individually verified items in the tycswap-owned services `tycswap`,
    `tycswap-codex` and `tycswap-agy` (`internal/keychain/keychain.go:34-38`) via Keychain Access
    or `security delete-generic-password -s <service> -a <account>` (naming both service and
    account, never a service-only `-s <service>` delete). Do NOT delete `claude-swap` or
    `claude-swap-codex` Keychain items (or an old `claude-swap` store): they are read-only
    migration sources that another installed tool may still own
    (`internal/keychain/keychain.go:40-44`, `internal/storemigrate/storemigrate.go:1-10, 629-649`).
  - **Inventory legacy session/group profiles and abandoned scratch logins before removing hashed
    Keychain items.** Before deleting `~/.tycswap`, inventory any legacy session or group profile
    directories under `~/.tycswap/sessions/*` and group profile paths
    (`internal/lifecycle/purge.go:107-116, 263-295`): their hashed Keychain entries
    (`ccfile.KeychainServiceName(profile)`) are separate from `~/.tycswap/login.*`. Remove a
    profile's hashed Keychain item (by `-s <service> -a <account>`) only when the profile is
    confirmed tycswap-owned and inactive; preserve any profile (and its Keychain item) whose
    ownership or inactivity cannot be established. Separately check any leftover
    `~/.tycswap/login.*` directories for `.cleanup-pending` and its recorded backend
    (`internal/cli/logincleanup.go:16-22, 91-139`): an unmarked `login.*` directory may still be a
    live sign-in profile and must not be treated as abandoned. Only for a stopped `login.*`
    directory carrying `.cleanup-pending` with backend `keychain`, remove its two path-hashed
    Keychain items (`Claude Code-credentials-<8 hex>` and `Claude Code-<8 hex>`, by `-s` and `-a`).
    Never delete arbitrary `Claude Code-credentials-<8 hex digits>` items: live Claude Code
    profiles pinned by `CLAUDE_CONFIG_DIR` use the exact same service naming
    (`internal/ccfile/profile.go:14-18`, `internal/store/store.go:108-125`,
    `internal/store/defaulthandoff.go:52-59`).
  - **Log and store (last step, conditional).** Delete `~/Library/Logs/tycswap.log` and remove
    `~/.tycswap` (which holds logins that did not fit the Keychain) ONLY after all writers are
    stopped, endpoint settings restoration succeeded (preserving `claude-settings.prev.json` if
    restoration failed), profiles and `login.*` directories were inventoried with no preserved
    profile or live directory left inside `~/.tycswap`, and every Linux destination identity,
    login (Claude, Codex, Agy), and restored Claude metadata (`start --list`, `list`) is verified.
- `TYCSWAP_DEFAULT_KEYCHAIN_SERVICE` in a shell profile is no longer read.
- A Mac with v0.32 or older keeps working: nothing is removed from its Keychain or its store. How
  `tycswap upgrade` behaves there depends on the install method and version
  (`update/download.go:90-111`, `update/upgrade.go:115-162`):
  - a replaceable release binary on `v0.24.0`–`v0.32.x` (since `7ac05de`, which added
    `BuildPendingError`) shows no update notice, and `tycswap upgrade` answers that the build for
    this machine is not published yet (exit 0);
  - a replaceable release binary on `v0.23.3` and earlier offers a newer release by tag alone, and
    `tycswap upgrade` fails (exit 1) on the missing `SHA256SUMS` line without replacing the binary;
  - a `go install` binary in a Go bin directory (`$GOBIN`, `$GOPATH/bin`, `$HOME/go/bin`) goes on
    naming new versions, and its `tycswap upgrade` runs `go install`, which fails and leaves the
    installed binary in place;
  - a checkout build, package-manager binary (Homebrew Cellar, Nix, or symlinked), `go install`
    binary outside a Go bin directory, or non-replaceable release binary prints its upgrade guidance
    (exit 1) without replacing the binary.
- **Merge-safe OAuth eligibility, disabled flags, and model metadata restoration.** The export of
  v0.32 carries none of an account's start mark, disabled flag, or model allocations/forces
  (`internal/transfer/export.go:32-46`, `185-202`), an import keeps local metadata only on
  identities the box already holds (`import.go:329-340`, `655-675`), and `import` can skip an
  existing identity or renumber a colliding slot (`internal/transfer/import.go:279-307`).
  - Before running `tycswap import`, compute the effective OAuth start-eligible set **separately
    on each side** (Mac and Linux), ignoring any legacy `startLogin: true` on API-key accounts
    (`internal/lifecycle/startlogin.go:5-30`): on a pre-`add-no-start-mark` roster, if any OAuth
    account carries `startLogin: true` the effective eligible set is those marked OAuth accounts,
    otherwise all OAuth accounts; on an `add-no-start-mark` Linux roster, it is every OAuth account
    without `noStart`.
  - After import, match every account by email **and organization UUID** (never assuming Mac slot
    numbers) and form the merged desired OAuth eligible set: **preserve Linux's existing decision
    on every colliding OAuth identity**, and **apply the Mac's effective OAuth eligibility only to
    newly added OAuth identities**.
  - Encode that merged OAuth eligible set for the Linux version:
    - on a Linux version **before** `add-no-start-mark`: if all OAuth accounts in the merged roster
      are eligible, leave no `--allow` mark set; if only a strict nonempty subset is eligible, run
      `tycswap start --allow ID` for every desired eligible OAuth account first, then clear any
      unwanted `--allow` mark outside that set with `tycswap start --disallow ID` — **never**
      clearing the last `--allow` mark on an old Linux target when intending to restrict starts
      (zero `--allow` marks reopens the whole roster);
    - on a Linux version **with** `add-no-start-mark`: run `tycswap start --disallow ID` for every
      OAuth account outside the merged eligible set and `tycswap start --allow ID` for any OAuth
      account inside it that carries `noStart` (never running `--disallow` or `--allow` on API-key
      accounts, which `add-no-start-mark` refuses).
  - In either version, reconcile disabled flags (`tycswap disable ID` for newly added disabled
    accounts, preserving existing Linux decisions on collisions) and reconcile model allocations
    and forces (`models`, `mythos`, `fableContinue`, omitted by v0.32 export,
    `internal/transfer/export.go:32-46`). Verify with `tycswap start --list` and `tycswap list`
    before the first managed `tycswap start` and before deleting the Mac store.
- Rollback: open a forward rollback pull request that restores the macOS code, workflows and spec,
  keeps every merged `CHANGELOG.md` entry intact (`release/check.go:96-102` forbids removing or
  editing merged entries), and adds one new entry at the top of `## Since v0.24.1` so merging it
  triggers a new release carrying macOS binaries again. If `reduce-windows-build-to-tray` has
  already merged, the rollback pull request must also account for its dependent build-constraint and
  shared-package changes.
