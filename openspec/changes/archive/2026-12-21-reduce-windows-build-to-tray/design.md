# Design

## Context

Read on `origin/main` 2a1a412 (v0.32.2). See `proposal.md` for the reason. Built after `drop-macos`
(which drops `/opt/homebrew/bin/claude` while keeping `ccversion.Homebrew` and `/Caskroom/` for
Linuxbrew casks, makes `store.ForFable()` infallible, bumps `migrate --json` to `schemaVersion: 2`
without `keychain`, removes `attentionCount` and counted tray badges, and removes
`BuildPendingError`).

- **The Windows build is the whole program.** `GOOS=windows go list -deps ./cmd/tycswap` names 68
  packages of this module, `cmd/tycswap` and 67 under `internal/`, the same as the Linux build;
  `GOOS=windows go list ./...` names all 73. The process entry `Main` calls
  `printer.ForceUTF8Output()` and hands every invocation to `run` (`internal/cli/cli.go:27-36`,
  `39-157`): `start` first (`43-45`), then two steps on the caller's environment and an old store
  (`57`, `60`), then the store check with the move of a remembered auto-switch choice into
  `settings.json` (`66-81`; `internal/cli/appstate.go:135-169`), then the commands by name
  (`91-129`), `app` among them.
- **The remote tray.** `app --remote URL` is the tray for a dashboard in another process. It takes
  no store lock, builds no dashboard and resumes no engine (`internal/cli/remote.go:619-622`). The
  app's parser keeps the last `--remote` value, an empty value selects the local app, and `--help`
  ends parsing where it stands, while an unrecognized argument returns before later flags are
  scanned (`internal/cli/appcmd.go:81-181`). Currently `remoteClient.State()` (`remote.go:337-345`)
  and `remoteClient.dispatch()` (`remote.go:596-604`) decode state frames without verifying
  `SchemaVersion`, so a newer dashboard schema (such as `add-no-start-mark`'s v2, which drops
  `startLogin` in favor of `noStart`) would be misread as unrestricted by `traypanel.go:64` and
  `appshell.go:356`. The tray's lock is `remote.lock` in the Windows user's store directory
  (`remote.go:122-127`); its log is `app.log`, rotated to `app.log.1` when larger than `maxAppLog`
  (`background.go:40-63`, `console_windows.go:28-33`). At v0.32.2 `remote.go:685` also writes
  `remote.connection.json` via `publishDashboardConnection` (`dashboardopen.go:16-50`) and
  `appcmd.go:565-572` / `update/checker.go:138` writes `cache/update_check.json`; neither file has
  any reader on native Windows once `runningDashboard`, `Checker.CheckForUpdate` and
  `menuheader.go:302` move to Linux-only. On failed automatic restart after an update,
  `remote.go:787` currently prints `"start "+brandName()+" app again"`, which the reduced Windows
  entry rejects, drops `--no-update-check`/`--open`/`--debug`, and lacks PowerShell quoting for
  token-file paths containing spaces, `&`, `$`, or apostrophes (`setupterminal.go:49`).
- **The tray's shell is one type for the local app and the remote tray**
  (`internal/cli/appshell.go:39-155`). The remote tray leaves `AddCurrent`, `ApproveAPIKey`,
  `RestartNotice`, `EndpointSessionNotice`, `RunClaudeCode` and `CheckClaudeCode` nil
  (`remote.go:712-736`), while the local app wires all six (`appcmd.go:387-420`). On Windows,
  `claudecodeshell.go` exits before any installer work (`claudecodeshell.go:78-98, 146-152`), and
  API-key switches are always refused with a pointer to the dashboard (`appshell.go:735-744`).
  Isolating those local-only fields and methods behind `appshell_local.go` (`//go:build linux`)
  and a tiny Windows no-op/direct-refusal `appshell_local_windows.go` (`//go:build windows`) keeps
  `claudecodeshell.go`, `internal/ccversion` and `internal/lifecycle` 100% Linux-only and keeps
  the four API-key/endpoint approval notes inside `internal/switching`.
- **What the tray's entry reaches in `internal/cli`.** Followed by reference from the reduced
  Windows entry after moving local-only shell hooks into `appshell_local.go`: **22** of the 94
  non-test files. Six are reached whole (three shared: `traypanel.go`, `trayorder.go`, `prog.go`;
  three Windows-only: `console_windows.go`, `restart_windows.go`, `setupterminal_windows.go`).
  Sixteen are reached in part: `background_windows.go` (without `spawnDetachedApp`) and the 15
  shared files in the table "The split of `internal/cli`". The other **72** non-test files
  (including `claudecodeshell.go` whole) build for Linux only.
- **What the reached declarations take from other packages.** From packages without a login or a
  store: `tray`, `autostart`, `browser`, `filelock`, `update`, `paths`, `platform`, `printer`,
  `brand`, `appicon`, `version`, `cerr`, `termsafe`, plus `clock` (through `update`), `locknest`
  (through `filelock`), and `netproxy` (through `cmd/tycswap`). Moving `publishDashboardConnection`
  to Linux-only drops the last Windows importer of `internal/atomicfile`, leaving **19** packages
  of this module in `GOOS=windows go list -deps ./cmd/tycswap` (and **23** in
  `GOOS=windows go list ./...`, adding `desktop/tray`, `internal/testutil`, and the two of
  `internal/release`). From packages of the account program, the remote tray renders ~55 shared
  declarations (plus 4 Linux-only methods moved to `//go:build linux` once their callers move)
  across **6** packages (`web`, `reporting`, `usage`, `cvp`, `ccsettings`,
  `switching.FileFollowupNote`) plus one shared normalized Pro/free plan helper
  (`PlanExcludesFable`, keeping `internal/groups`'s model policy 100% Linux-only): the table "What
  moves into the tray's package" lists them. Together they pull one name from this module
  (`termsafe.Strip`) and zero external packages (not even `golang.org/x/mod/semver`).
- **The update check and the usage cache.** `internal/update` imports `internal/usage` for two
  functions that read and write a time-stamped cache file (`internal/usage/cache.go:16`, `46`;
  `update/checker.go:87`, `96`, `138`), where `usage.ReadCache` (`cache.go:29`) calls private
  `usage.numPtr` (`usage/store.go:522`). Their one other reader is the menu's header
  (`internal/cli/menuheader.go:302`, Linux-only). Through `usage`, the tray's build holds `oauth`
  and `ccfile`. Moving both cache functions into `internal/update` (replacing `numPtr` with a
  checked `float64` assertion and routing `Checker.Latest`'s cache write through a build-tagged
  `writeUpdateCache` helper whose `cache_windows.go` half is a no-op) removes `usage`/`oauth`/`ccfile`
  from Windows and stops Windows from writing a write-only `cache/update_check.json`.
- **Start at login.** `app --autostart` acts on the entry of the mode its arguments select: the
  remote tray's entry has its own name and carries the remote arguments (`appcmd.go:662-670`,
  `remote.go:111-119`). On Windows a scheduled logon task of the entry's name is enabled or
  disabled where it exists without altering its arguments; where none exists a Run value is written
  or removed (`internal/autostart/logontask.go:57-89`). Currently `remoteAutostartArgs` omits
  `--no-update-check` on generated Run values; preserving it keeps the operator's update-schedule
  preference across sign-in while leaving existing scheduled tasks untouched. The local app's entry
  is named by the brand's identifier, `io.github.tyclab.tycswap` in the released build
  (`internal/autostart/autostart.go:19`, `internal/brand/brand.go:13`), under
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
  (`internal/autostart/registry_windows.go:11`); the tray's is that name with `.remote`.
- **How the Windows binary updates.** Three distinct update paths exist in the tray:
  1. **Panel check (`updates-open`)**: asks the WSL dashboard (`POST /api/updates/check`) and opens
     its Updates view (`traypanel.go:130`, `appshell.go:588-612`); never installs locally.
  2. **Scheduled check (`updateCheckLoop` -> `offerUpdate`)**: prompts and installs a newer Windows
     release when `--no-update-check` is absent (`remote.go:762-766`, `appshell.go:926-964`).
  3. **Pending install row (`install-update`)**: replaces a replaceable Windows release binary in
     the tray's own process after matching `SHA256SUMS` (`remote.go:722`, `appcmd.go:617-647`,
     `updatesshell.go:75-89`), while a checkout, Go-installed, package-managed or non-replaceable
     read-only copy shows update guidance instead (`update/download.go:90-111`,
     `appshell.go:823-831`, `updateshost.go:121-134`). Currently `appshell.go:864-879` calls a
     tagless `Upgrade()` while `downloadUpgrade` (`internal/update/download.go:230-251`) re-fetches
     latest, so if release B appears after A was offered the tray can silently install B and pass A
     to `restartSelf`. Pinning the accepted tag fixes that race. The tray never runs
     `tycswap.exe upgrade`.
- **Windows-only code.** 28 files outside the 19 packages of the tray are named or constrained for
  Windows or for "not Linux", and 60 lines outside tests branch on Windows or on "not Linux", 35
  of them outside the tray's 19 packages (29 in account packages plus 6 in `internal/atomicfile`).
  In addition, `internal/launch/launch.go:19-29` still recognizes `claude.exe`, `claude.cmd` and
  `~/.local/bin/claude.exe`; simply removing those names from `IsClaudeCommand` would let
  `internal/cli/startcmd.go:273, 325-326, 370, 539-549` clear the model, enter shared selection and
  run a Windows binary via POSIX exec, and `~/.local/bin/claude -> claude.exe` would still match
  basename `"claude"`. Checking the resolved target executable path (including symlinks) before
  shared selection in `startcmd.go` prevents that in this release while preserving versioned Linux
  Claude executables (`3e05fe6`). Linux-only helpers at `internal/agy/api/client.go:60-95`,
  `internal/cli/setupterminal.go:78-109`, `internal/ccversion/ccversion.go:153, 169, 189` and
  `internal/cli/startcmd.go:236-239` carry OS parameters/fields or branches that become constant or
  dead once Linux-only. A Windows file's twin for the other systems can need calls Windows lacks
  (`internal/lifecycle/noecho_unix.go:1-34`, `internal/launch/exec_posix.go:1-18`), so Windows file
  deletion and `//go:build linux` tagging on Linux-only packages must stay synchronized so every
  commit compiles on both Linux and Windows.
- **The store's migrations.** After `drop-macos` the registry holds one migration, of a Windows
  store that an older program wrote into the Credential Manager
  (`internal/migrations/runner.go:15-18`, `windows.go:20-22`). `internal/wincred` is read by it and
  by the Agy login on Windows (`internal/agy/authfile/livekeyring_windows.go`).
- **Reachability.** Measured with `deadcode@v0.52.0` for `GOOS=windows`: 110 functions of the
  program are unreachable at v0.32.2; with the tests and the tray's preview program as roots, 22.
  After extracting `internal/trayview`, moving `internal/atomicfile` and `update`'s cache helpers
  to Linux-only, and moving remaining Linux-only functions of shared packages into Linux-only files
  along "Shared packages", `GOOS=windows deadcode -test` prints nothing.
- **CI and release.** The `windows` job runs `go vet ./...`, `go build ./...` and
  `go test -count=1 ./...` on Windows (`.github/workflows/ci.yml:73-82`); `ci.yml` vets the Windows
  build from Linux. Note that non-verbose `go test -count=1 ./...` prints package lines only, not
  individual test file or test function names. A release builds `windows/amd64`
  (`.github/workflows/release.yml:123`; `internal/release/publish.go:32-35`).
- **The owner's boxes.** flakelab starts the tray as `app --remote … --token-file …
  --no-update-check` and runs no other command of the Windows binary; nothing in `internal/update`
  runs the binary with a flag; nothing in `flakelab`, `flakelab-config` or `party-visuals` reads
  `remote.connection.json` (checked by the lead, 2026-12-20).

## Goals / Non-Goals

**Goals:** on native Windows tycswap is the tray and says so for everything else; the Windows
binary holds no code of the account program and no function it cannot reach; no file, branch,
Windows executable recognition or package for a Windows store is left; `tycswap start` on Linux/WSL
refuses Windows executables (`*.exe`, `*.cmd`, direct or symlinked) before shared selection; the
tray surfaces dashboard `schemaVersion` mismatches, pins the accepted release tag on upgrade,
quotes failed-restart commands for PowerShell, preserves `--no-update-check` on generated Run
entries, and writes only its lock (`remote.lock`), log (`app.log`) and rotated log (`app.log.1`).

**Non-Goals:** WSL is Linux here and is untouched apart from refusing Windows `*.exe`/`*.cmd`
executables before shared selection in `startcmd.go`. The release tooling (`internal/release`)
keeps building on every system. Nothing is deleted on a user's Windows machine.

## Decisions

- **The Windows build is the tray and nothing else** (owner decision, 2026-12-20; "the cut is made
  in full"). The Windows binary is built from the files the remote tray reaches. Rejected: the
  answer in a process entry ahead of a front controller that Windows still compiles and its test
  job keeps driving; the whole account program would stay in a binary that refuses to run it.
- **`internal/cli` is split by reach, and `cli_windows.go`'s `Main` keeps UTF-8 setup.** A file
  that the tray's entry reaches builds for Linux and Windows; every other file of the package
  builds for Linux only. A file reached in part is cut in two along the table below. The testable
  Windows entry (`nativeWindowsMain`) lives in a shared tray file (`winentry.go`) and takes the
  streams and arguments so its unit tests run on Linux and Windows alike; on Windows `Main`
  (`cli_windows.go`) calls `printer.ForceUTF8Output()` (matching `cli.go:28`, preserving UTF-8
  console output on Windows and keeping `ForceUTF8Output` live for `deadcode`) and then
  `nativeWindowsMain`. On Linux `Main` and `run` stay as they are. Mixed test files are split
  before constraints switch: `childproc_test.go` splits its shared tray harness (`childRoleEnv`,
  `"release-console"`, tray `TestMain` setup) from Linux-only imports/hooks/tests, and
  `remote_test.go` splits its portable client tests (`41`, `830`, `888`, `904`, `952`, `1003`,
  `1039`, `1252`, switching `linkRecorder`, `newLinkRecorder`, `onState`, `onAuto` and `waitState`
  at `remote_test.go:614-649` from `web.State`/`web.AutoEventView` to
  `trayview.State`/`trayview.AutoEventView`) from the local-`web.Server` tests so Windows actually
  executes remote-client tests. Rejected: a second package for the tray (the shell and its tests
  would move for no change in what is built); omitting `printer.ForceUTF8Output()` in
  `cli_windows.go` (would regress UTF-8 console output and leave `ForceUTF8Output` dead on
  Windows); tagging all of `remote_test.go` Linux-only (would drop portable client tests from the
  Windows job).
- **One `appShell` with Linux-only local shell hooks (`appshell_local.go` / `appshell_local_windows.go`).**
  `shellActions` embeds `localShellActions` and `appShell` embeds `localShell`. On Linux
  (`appshell_local.go`, `//go:build linux`), `localShellActions` holds the six local-only hooks
  (`AddCurrent`, `ApproveAPIKey`, `RestartNotice`, `EndpointSessionNotice`, `RunClaudeCode`,
  `CheckClaudeCode`) and `localShell` holds the five Claude Code state fields, alongside
  `addCurrentItem`, `addCurrentRow(st) (tray.Item, bool)` (returning `(addCurrentItem(st), true)`
  when `a.act.AddCurrent != nil` and `(tray.Item{}, false)` otherwise, so `appshell.go:331-335`
  keeps its `else if len(st.Accounts) == 0` empty-accounts row on both platforms),
  `addCurrentClick`, `askClaudeSwitch`, `approveAPIKeySwitch`, `claudeSwitchFollowup`,
  `endpointSessionNotice` and `claudeCodeOutcome`; `claudecodeshell.go` moves 100% to
  `//go:build linux`, and only the two Linux struct literals (`appcmd.go:379`,
  `updates_e2e_test.go:121`) nest those six fields under `localShellActions` while every test
  field assignment (`sh.act.ApproveAPIKey = ...`, etc.) keeps working unedited via Go field
  promotion. On Windows (`appshell_local_windows.go`, `//go:build windows`), `localShellActions`
  and `localShell` are empty structs, `addCurrentRow` returns `(tray.Item{}, false)` (preserving
  the empty-accounts row in `appshell.go:331-335`), `addCurrentClick` and `claudeCodeOutcome` are
  no-ops, all six `claudecodeshell.go` methods called by shared `appshell.go` and `updatesshell.go`
  are explicit one-line no-op stubs (`claudeCodeLine`, `claudeCodeItem`, `claudeCodeUpdate`,
  `claudeCodeUpdateLocked`, `claudeCodeClick`, `checkClaudeCode`), `askClaudeSwitch` refuses every
  API-key account directly via shared `refuseAPIKeySwitch`, and `claudeSwitchFollowup` returns
  `trayview.FileFollowupNote`. This keeps `internal/ccversion`, `internal/lifecycle` and the four
  API-key/endpoint approval notes of `internal/switching` 100% Linux-only. Rejected: building two
  separate shells for one tray; moving the `else if len(st.Accounts) == 0` branch into
  `addCurrentRow` (stubbing it as a no-op on Windows would drop the empty-accounts menu row); OR
  keeping all six local callbacks in shared `appshell.go` and dragging `ccversion`,
  `lifecycle.AddLoginResult` and `switching` approval notes into `internal/trayview`.
- **What the remote tray renders moves into a lean package `internal/trayview`, leaving `internal/groups` Linux-only.**
  `internal/trayview` holds the ~55 shared view types, constants and helpers across **6** packages
  (`web`, `reporting`, `usage`, `cvp`, `ccsettings`, `switching.FileFollowupNote`) plus
  `StateSchemaVersion = 1` and one shared normalized Pro/free plan check
  (`PlanExcludesFable(plan string) bool`, from `internal/groups/groups.go:96-114`, called by
  `groups.Entitlement` and `traypanel.go:123-125, 196-201`), importing `internal/termsafe` and
  nothing else of this module (and zero external packages). Every package a declaration leaves
  keeps a type, constant or function-value alias so Linux callers stay unchanged;
  `internal/groups` (`Entitlement`, `ID`, `ID.Label`, `Intent`, `Compatibility`, `Fable`, `Opus`,
  `Continue`), `internal/ccversion`, `internal/lifecycle` and `web.UpdateResult` stay 100%
  Linux-only. `LoginState.endsAt` becomes a package helper in `internal/reporting/logins.go`
  (`239`, `284`, `315`), and `MythosLogin.signInEnds` is exported as `SignInEnds` (`json:"-"`) for
  `internal/reporting` (`mythoslogin.go:60`, `logins.go:315`). The **4** remaining Linux-only
  methods on moved types (`AuthOverridesView.Any`, `AccountLogins.Of`, `LoginState.Remedy`,
  `Class.Name`) stay unconstrained in Task 1.1 while their consumers (`reporting/render.go:52`,
  `cli/menusections.go:352`, etc.) still build on Windows, then move into `internal/trayview/*_linux.go`
  in Task 3.2 once those consumers become Linux-only. Verification checks forbidden dependencies and
  rendered behavior rather than enforcing a brittle declaration count. Rejected: moving
  `groups.Entitlement`, `ID`, `Intent`, `Compatibility`, `Fable`, `Opus` and `Continue` into
  `trayview` (the panel only asks whether a plan excludes Fable with both capability overrides nil);
  or leaving the wire types in `internal/web` (`web` alone brings 37 packages into the Windows build).
- **The Windows tray writes neither `remote.connection.json` nor `cache/update_check.json`, verified by real writers.**
  Nothing on native Windows reads either file once `runningDashboard`, `Checker.CheckForUpdate`
  and `menuheader.go:302` move to Linux-only.
  - `publishDashboardConnection`, `dashboardConnection` and `dashboardConnectionPath`
    (`dashboardopen.go:16-50`) move to Linux-only behind `publishRemoteConnection` (real writer in
    `dashboardopen_linux.go`, no-op in `dashboardopen_windows.go`), removing the last Windows
    importer of `internal/atomicfile`.
  - `ReadCache` and `WriteCache` move from `internal/usage` into `internal/update` (replacing
    private `usage.numPtr` at `usage/cache.go:29` with a checked `float64` type assertion after
    decoding into `any`), and `Checker.Latest` calls build-tagged `writeUpdateCache(c.CacheDir, ...)`
    (`internal/update/cache_linux.go` writes `cache/update_check.json`;
    `internal/update/cache_windows.go` is a no-op). `ReadCache`, `WriteCache` and
    `Checker.CheckForUpdate` move to `//go:build linux` in Task 4.2 once `internal/cli` has split.
  - Store-preservation tests exercise the real writers rather than passing vacuously behind stubbed
    console/network hooks or a synthetic `nativeWindows` option: (1) a real fake release tag check
    proves the Linux control (`TestLatest_ReportsTagAndRefreshesCache` in `checker_linux_test.go`)
    actually writes `cache/update_check.json`, while the Windows test
    (`TestLatest_DoesNotWriteCacheOnWindows` in `cache_windows_test.go`) drives the same successful
    fake tag check and asserts `cache/update_check.json` stays byte-for-byte unchanged; (2) a Linux
    test confirms `app --remote` still writes and cleans up `remote.connection.json`, while
    `cli_windows_test.go` runs the real Windows remote tray against a fake dashboard and fake
    release endpoint (shortening `updateCheckFirst` so the check completes) and checks every seeded
    store file byte-for-byte while running and after quit; (3) `childproc_windows_test.go`
    (`internal/cli/childproc_windows_test.go:29-50`) seeds an oversized `app.log` (> `maxAppLog`)
    beside accounts, logins, `settings.json`, `ui_prefs.json`, `remote.connection.json` and
    `cache/update_check.json` and asserts real `app.log` -> `app.log.1` rotation occurred before
    comparing every other seeded file byte-for-byte; (4) portable `TestNativeWindowsLeavesTheStore`
    asserts zero writes across all refused invocations on both Linux and Windows.
  Rejected: keeping `remote.connection.json` or `cache/update_check.json` on Windows (dead I/O,
  and `remote.connection.json` keeps `internal/atomicfile` in the tray build); OR duplicating build
  constraints with a synthetic `o.nativeWindows` flag while `childproc_test.go`'s stubbed console
  and refused `ReleasesURL` prevent the log-rotation and cache writers from ever executing.
- **The remote tray detects and surfaces dashboard `schemaVersion` mismatches.**
  `trayview.StateSchemaVersion` (`1`, aliased by `web.stateSchemaVersion`) defines the schema this
  tray understands. Both `remoteClient.State()` (`remote.go:337-345`) and `remoteClient.dispatch()`
  (`remote.go:596-604`) reject any state document with `st.SchemaVersion != trayview.StateSchemaVersion`:
  `State()` returns a version-mismatch error without caching `st`, and `dispatch()` clears cached
  state, hands empty `trayview.State{}` to `onState` (preventing stale or misread rows), marks the
  client unable to render (`c.down = true`, `c.why` naming the dashboard version, expected version
  and to update the tray), and notifies/repaints so both `sh.panel` (`Offline`, `Note`, `Alert`)
  and `sh.menu` (disabled status row, tooltip, `⚠` title) surface the mismatch while keeping update,
  open-dashboard and quit actions usable. Bare-`httptest` SSE stubs at `remote_test.go:868, 921`
  include `"schemaVersion":1`. Rejected: silently accepting mismatched schemas or guessing an
  inverse from a missing `startLogin` key (a newer `noStart` dashboard on an unmarked or partially
  marked roster would be silently misread).
- **Tray upgrades pin the accepted release tag.**
  `update.Upgrader` gains an optional `TargetTag string` field: when non-empty, `downloadUpgrade`
  (`internal/update/download.go:230-251`) validates `TargetTag` against `current` and downloads
  that exact tag's `SHA256SUMS` and binary directly without calling `fetchLatestTag` (when empty,
  `tycswap upgrade` keeps fetching latest). `shellActions.Upgrade` takes the accepted `tag string`
  (`func(tag string) (string, error)`), `upgradeForShell(tag)` / `runUpgradeForShell(tag)` sets
  `TargetTag: tag`, and `installUpdate(tag)` / `upgradeApp(tag)` passes the offered/confirmed tag
  (from `askInstall(latest)`, `checkForUpdatesClick()`, or `a.pending` captured at click) into both
  `a.act.Upgrade(tag)` and `a.act.Restart(tag)` (clearing `a.pending` only when it still equals
  `tag`, or asking again if a newer tag B appeared before confirmation). Download, `SHA256SUMS`
  verification and A -> B tag pinning are tested in `internal/update` using the existing release
  fixture and fake server (`internal/update/download_test.go:565-596`), while tray wiring is tested
  through the shell hooks in `internal/cli`. Rejected: calling a tagless `Upgrade()` that re-fetches
  latest and restarting with `a.pending` (if release B publishes between offer A and download, the
  tray silently installs B without offering it and passes A to `restartSelf`).
- **Windows file deletion, CLI split and `//go:build linux` tagging stay buildable at every commit.**
  - Task 1.1 keeps the 4 Linux-only `trayview` methods shared until Task 3.2 moves them to
    `internal/trayview/*_linux.go` after their consumers (`reporting/render.go:52`,
    `cli/menusections.go:352`, etc.) become Linux-only.
  - Task 2.2 deletes obsolete CLI files `sessionask_other.go`, `addlogin_windows_test.go` and
    `exitsignal_windows.go` (and narrows `sessionask_linux.go` and `exitsignal_unix.go` to
    `//go:build linux`) at the CLI split so `GOOS=windows go vet/test ./internal/cli` passes
    immediately.
  - Task 3.1 deletes `internal/migrations`, `internal/wincred` and
    `internal/agy/authfile/livekeyring_windows.go` while keeping `internal/agy/authfile` untagged
    (dropping `//go:build !windows` from stdlib-only `livekeyring_unix.go` and
    `livekeyring_unix_test.go`) so `GOOS=windows go build ./...` compiles cleanly alongside
    `internal/agy/api`, `internal/agy/transfer` and `internal/lifecycle`.
  - Task 3.2 deletes the remaining Windows/`!linux`/BSD files of Linux-only packages (avoiding
    duplicate `//go:build` comments and duplicate Linux symbols on twins like `kill_other.go` beside
    `kill_unix.go` and `rename_other.go` beside `rename_linux.go`), moves the 4 Linux-only
    `trayview` methods to `internal/trayview/*_linux.go`, and tags `internal/agy/authfile` together
    with all other Linux-only packages (including `internal/agy/api`, `internal/agy/transfer`,
    `internal/lifecycle`, `internal/atomicfile`, `internal/groups`) `//go:build linux`, explicitly
    excluding `desktop/tray`, `internal/testutil`, `internal/release/...`,
    `internal/tray/testdata/panelpreview/main.go` and `internal/update/testdata/printvars`.
  - `internal/paths/private_windows.go` lives in shared `internal/paths` and is deleted in Task 4.2
    when `paths.CheckPrivateRoot` moves to Linux-only.
  Every intermediate commit keeps `go build ./...`, `GOOS=windows go build ./...`, `go vet ./...`
  and `GOOS=windows go vet ./...` green. Rejected: tagging `trayview`'s Linux-only methods in Task
  1.1, deferring `sessionask_other.go`/`addlogin_windows_test.go` deletion past Task 2.2, or
  tagging `internal/agy/authfile` Linux-only before its dependents in Task 3.1 (each breaks
  `GOOS=windows go build ./...` or `go test ./internal/cli` on its intermediate commit).
- **A function of a shared package that only Linux reaches moves into a Linux-only file** of that
  package, with its tests split into a Linux-only `*_test.go` file, so that
  `GOOS=windows go test ./...` passes and `GOOS=windows deadcode -test` prints nothing. The table
  "Shared packages" has the list. Functions that only Windows tests or the tray's preview program
  reach stay (including `cerr.TypeName`, called by `internal/filelock/filelock_test.go:101-102`).
  Rejected: accepting a non-empty unreachable list; it would hide the next function that the tray
  stops reaching.
- **The Windows entry checks for help first, then uses the app's own parser with shared flag-value scanning.**
  When `len(argv) == 0 || argv[0] != "app"`, it prints the WSL line on stderr and exits 1. For
  `argv[0] == "app"`, it first scans `argv[1:]` for `-h` or `--help` in ANY position (before
  `parseAppArgs` can stop at an unrecognized flag such as `app --remote URL --bogus --help`) and
  prints the WSL line with exit 1 if found. Otherwise it calls `parseAppArgs(argv[1:])`, sharing
  its value-taking flag table (`--port`, `--interval`, `--autostart`, `--remote`, `--token-file`,
  `appcmd.go:80-174`) with the secondary remote-intent scanner:
  - If `parseAppArgs` returns an error and the invocation targets `--remote` — scanned left-to-right
    using that shared value-flag table so a value like `--token-file --remote` is never mistaken for
    a `--remote` flag, where the last actual `--remote` flag is either dangling (no value token,
    explicitly taking precedence over the non-remote catch-all) or carries a non-empty value — it
    prints the app's usage error via `subError(prog+" app", s.err, err.Error())` and exits 2.
  - If `parseAppArgs` returns an error on a non-remote `app` invocation (including
    `app --token-file --remote --bogus`), or succeeds with `o.remote == ""` (including
    `app --remote=` and `app --remote URL --remote ""`), it prints the WSL line on stderr and
    exits 1.
  - If `parseAppArgs` succeeds with `o.remote != ""`, it runs `appAutostart` when
    `o.autostart != ""` and `runRemoteApp` otherwise (releasing the app console first).
  Rejected: looking only for the literal token `--remote` without sharing `parseAppArgs`'s
  value-flag table (drifts or misclassifies `app --token-file --remote --bogus`); relying on
  `parseAppArgs` alone to detect `--help` (stops at an earlier unrecognized flag); or leaving the
  dangling `--remote` precedence ambiguous between exit 1 and exit 2.
- **Failed automatic restart uses PowerShell quoting, and generated Run entries preserve `--no-update-check`.**
  - `internal/cli/remote.go:787` formats the restart hint via `formatRemoteRestartCommand`, naming
    PowerShell and quoting arguments containing whitespace or PowerShell metacharacters (spaces,
    `&`, `$`, `'`, quotes, etc.) with PowerShell single quotes (`'` doubled to `''`, matching
    `internal/cli/setupterminal.go:49`), preserving `--no-update-check`, `--open` and `--debug`, and
    showing only the `--token-file` path (never token contents).
  - `remoteAutostartArgs` (`remote.go:117-119`, called by `appcmd.go:665-669`) appends
    `--no-update-check` when `o.noUpdates` is true so generated Run values preserve the
    update-schedule preference across sign-in, while leaving any existing scheduled logon task's
    arguments intact (`internal/autostart/logontask.go:57-89`).
  Rejected: using `windowsArgument` (`setupterminal.go:172-194`, which leaves `&` and `$` unquoted
  when no space is present, misparsing in PowerShell), keeping bare `app` (rejected on Windows), or
  dropping `--no-update-check` on generated Run entries (re-enables scheduled prompts after sign-in).
- **No exception beside the tray** (owner decision, 2026-12-20). `start --started`,
  `start --check`, `upgrade`, `help` and `--version` get the line like every other command. What
  follows: a Claude Code on native Windows whose settings still name the hook or the status line
  shows that command's failure until the entries are removed, and the Windows binary updates
  through the tray's update item or by replacing the file. Rejected: keeping `start --started` and
  `start --check` as silent exit-0 no-ops or keeping `tycswap upgrade` on Windows; silent hooks
  hide a broken native-Windows setup and `upgrade` would preserve a second CLI command surface
  beside the tray's own update item.
- **`app --autostart` without `--remote` gets the line, `off` included** (owner decision,
  2026-12-20). A start-at-login entry of the local app that v0.32 registered is left as it is.
  After the update it runs `tycswap.exe app` at each login: the line is printed and the process
  exits 1; a console window opens and closes for a Run value, and a scheduled task records the
  result 1. It is turned off with v0.32 before the update, or deleted by hand afterwards. Rejected:
  keeping `app --autostart off` as a one-time cleanup command on Windows; it would keep local-app
  entry handling in the tray-only binary for one transition that v0.32 and two built-in Windows
  commands already cover.
- **`internal/migrations` and `internal/wincred` go.** Nothing on Windows opens a store, and no
  migration is left for Linux. With them go `internal/agy/authfile/livekeyring_windows.go`, the
  options `SkipMigrations` and `WinCred` of the store, the migration host, and the error kind
  `MigrationIncomplete`. Rejected: keeping the runner for a later migration; an empty registry
  behind every `store.New` is code for nothing.
- **Windows executables are refused before shared selection in WSL, and dead Linux-only OS parameters/branches go.**
  - `internal/launch/launch.go:19-29` (`IsClaudeCommand`) drops `"claude.exe"`, `"claude.cmd"`,
    and the `sameFile(bin, filepath.Join(dir, "claude.exe"))` arm while preserving the Linux
    versioned executable check `sameFile(bin, filepath.Join(dir, "claude"))` from commit `3e05fe6`.
    A new helper `launch.IsWindowsExecutable(bin string) bool` inspects both `bin` and
    `filepath.EvalSymlinks(bin)` for `.exe`/`.cmd` extensions (so `~/.local/bin/claude -> claude.exe`
    is caught too), `IsClaudeCommand` returns `false` when `IsWindowsExecutable(bin)` is true, and
    `runStart` (`internal/cli/startcmd.go:205`) checks `launch.IsWindowsExecutable(bin)` BEFORE
    `IsClaudeCommand` and BEFORE shared login selection (`startcmd.go:273, 370`), refusing with a
    stderr notice and exit 1 without touching shared selection or exec'ing the binary.
  - The unreachable `if !native` guard inside `if strictMythos` at `internal/cli/startcmd.go:236-239`
    is deleted completely once `SupportsMythosStart()` goes (`parseStartArguments` at `150-152`
    rejects commands alongside `--mythos`, and `ReadNextStart` at `221` runs only when `native` is
    true).
  - Redundant OS parameters and fields that become constant once Linux-only leave: `goos` and
    `fallbackNames` in `internal/agy/api/client.go:60-95`, `goos` in
    `internal/cli/setupterminal.go:78-109` (`accountSetupCommand`), and `Env.GOOS` in
    `internal/ccversion/ccversion.go:153, 169, 189`.
  - Every other Windows file, branch on Windows or on "not Linux" in a Linux-only file (including
    `internal/atomicfile`), twin file, and BSD half of the password prompt goes, along with
    `SessionLinksSupported`, `SupportsMythosStart`, `menuLinux`, `platformGOOS`, `renameBusy`,
    `startWindows`, and `"not yet verified on Windows"` in `internal/cli/agy.go:589`.
    `spawnDetachedApp` goes ONLY from `internal/cli/background_windows.go` — Linux keeps
    `background_unix.go` and the Linux half of `background.go` so the terminal menu still starts
    the local app in the background.
  Rejected: only removing `claude.exe`/`claude.cmd` from `IsClaudeCommand` without refusing them
  before shared selection in `startcmd.go` (lets `startcmd.go:273, 325-326, 370` fall into shared
  selection and POSIX-exec a Windows binary, and still matches `~/.local/bin/claude -> claude.exe`);
  or leaving dead `if !native` guards and constant `goos` parameters behind `//go:build linux`.
- **The store on Windows is left alone.** Rejected: removing it or exporting it at the first run.
  Deleting logins nobody asked to delete is worse than leaving files that nothing reads.
- **The `windows` job keeps its commands, paired with explicit test-file and verbose verification.**
  `.github/workflows/ci.yml` keeps `go vet ./...`, `go build ./...` and `go test -count=1 ./...`
  unchanged so `./...` automatically covers every package that builds on Windows without a
  hand-maintained package list. Because non-verbose `go test` prints package lines only, PR
  verification additionally checks `GOOS=windows go list -f '{{.ImportPath}}: {{.TestGoFiles}} {{.XTestGoFiles}}'`
  and a focused verbose Windows test run across `./internal/cli`, `./internal/tray`,
  `./internal/autostart`, `./internal/filelock` and `./internal/update` to confirm every expected
  Windows and shared test file executes. Rejected: replacing `./...` in `ci.yml` with an explicit
  package list (drifts and risks silently skipping shared package tests) or relying on non-verbose
  package pass lines alone (cannot prove which test files compiled and ran).

## The split of `internal/cli`

Reached whole (6 files): three built for Linux and Windows (`traypanel.go`, `trayorder.go`,
`prog.go`); three built for Windows alone (`console_windows.go`, `restart_windows.go`,
`setupterminal_windows.go`). Reached in part (16 files): `background_windows.go` (keeps
`startDetached`, `detachedProcess`, `createNewProcessGroup`; drops `spawnDetachedApp`) and the 15
shared files in the table below. Their twins for Linux stay (`console_other.go`, `restart_unix.go`,
`setupterminal_other.go`, `background_unix.go`). Obsolete Windows/non-Linux CLI files deleted at
the split (Task 2.2): `sessionask_other.go`, `exitsignal_windows.go`, `addlogin_windows_test.go`
(with `sessionask_linux.go` and `exitsignal_unix.go` narrowed to `//go:build linux`). New files for
the Windows entry, no-op connection publisher and platform shell hooks: `winentry.go` (shared,
testable `nativeWindowsMain`), `cli_windows.go` (`//go:build windows`, `Main()` calling
`printer.ForceUTF8Output()` then `nativeWindowsMain`), `dashboardopen_windows.go` (`//go:build windows`,
no-op `publishRemoteConnection`), `appshell_local.go` (`//go:build linux`, local-only shell hooks)
and `appshell_local_windows.go` (`//go:build windows`, no-op/direct-refusal shell hooks).

| File | Stays with the tray | Moves into a Linux-only file |
|---|---|---|
| `appshell.go` | `shellActions` (embedding `localShellActions`, `Upgrade func(string) (string, error)`), `appShell` (embedding `localShell`), `newAppShell`, `update`, `paint`, `menu`, `accountRows` (calling `addCurrentRow(st)` and keeping `else if len(st.Accounts) == 0`), `gaugeGroup`, `apiKeyAccount`, `rowBaseURL`, `endpointHost`, `thresholdLabel`, `sideRotates`, `rotatedAccounts`, `click`, `autoClick`, `switchClick`, `refuseAPIKeySwitch`, `fableTooltip`, `codexRestartSentence`, `sideRestartSentence`, `repaint`, `autoRunning`, `offline`, `upgradeHint`, `installUpdate(tag)`, `releaseTitle`, `upgradeApp(tag)`, `restartByHand`, `checkRelease`, `offerUpdate`, `askInstall`, `autoEvent`, `thresholdAlert`, state helpers | `localShellActions` (`AddCurrent`, `ApproveAPIKey`, `RestartNotice`, `EndpointSessionNotice`, `RunClaudeCode`, `CheckClaudeCode`), `localShell` (Claude Code fields), `addCurrentItem`, `addCurrentRow(st) (tray.Item, bool)`, `addCurrentClick`, `askClaudeSwitch`, `approveAPIKeySwitch`, `claudeSwitchFollowup`, `endpointSessionNotice` (`appshell_local.go`); Windows `appshell_local_windows.go` stubs `addCurrentRow` -> `(tray.Item{}, false)`, `addCurrentClick`, `claudeCodeOutcome`, and the six `claudecodeshell.go` methods (`claudeCodeLine`, `claudeCodeItem`, `claudeCodeUpdate`, `claudeCodeUpdateLocked`, `claudeCodeClick`, `checkClaudeCode`), plus direct `askClaudeSwitch` refusal via `refuseAPIKeySwitch` and `claudeSwitchFollowup` returning `trayview.FileFollowupNote` |
| `updatesshell.go` | `updateWaiting`, `plainTrayIcon`, `badgeTrayIcon`, `syncIcon`, `updatesSection`, `updateCount`, `updatesHeader`, `updatesChanged`, `dashboardChanged`, `beginCheck`, `checkEverything`, `releaseQuestion`, `checkForUpdatesClick`, `checkOutcome` (delegating Claude Code summary to `claudeCodeOutcome`), `unchecked`, `notifyLimit`, `fitNotification`, `upToDate`, `joinAnd` | `claudeCodeOutcome` (`appshell_local.go`) |
| `appcmd.go` | the options, value-flag table and parser, `errHelp`, `appAutostart`, `autostartConfig` (forwarding `o.noUpdates`), `autostartLine`, `setAutostart`, `trayAutostart`, `cachedAutostart`, `releaseAppConsole`, `newTray`, `appIcon`, `appIconBadge`, `askVia`, `latestReleaseTag`, `updateCheckFirst`, `updateCheckEvery`, `updateCheckLoop`, `checkLoop`, `upgradeForShell(tag)`, `runUpgradeForShell(tag)`, `appUpgradeHint`, `applyTestHooks`, `modTime`, `justInstalledEnv`, `remoteTokenFileEnv` | `appCommand`, `renderAppHelp`, `resumeAutoSwitch`, `claudeCodeCheckFirst` |
| `remote.go` | the remote client (with `schemaVersion` validation in `State()` and `dispatch()`), `remoteAutostartArgs` (preserving `--no-update-check`), `formatRemoteRestartCommand` (PowerShell-quoted hint at line 787) and `runRemoteApp` (calling `publishRemoteConnection`, passing accepted tag to `upgradeForShell`) | `mintRemoteToken`, `remoteTokenPath`, `writeRemoteToken`, `removeRemoteToken` |
| `setupterminal.go` | `setupLookPath`, `setupStart`, `shellWord`, `setupLoginArgs`, `setupShellCommand`, `powershellSetupCommand`, `remoteSetupDistro`, `openRemoteAccountSetup`, `windowsTerminalCommand`, `wslLoginArgs`, `canOpenRemoteSetup`, `windowsArgument` | `accountSetupCommand` (without `goos`), `openAccountSetup`, `setupHint` |
| `updateshost.go` | `brandName`, `buildSource`, `upgradePlan`, `upgradeHint`, `methodHint`, `checkoutCommand`, `lastOutputLine`, `updateApplyTimeout` | the updates host of the local dashboard, `sameClaudeCode`, `claudeCodeView`, `newerRelease`, `platformGOOS` (removed in Group 4) |
| `webcmd.go` | `openBrowser`, `launchBrowser`, `browserGOOS`, `fileURL`, `redirectDir`, `redirectFileTTL`, `userCacheDir`, `notifyContext` | `webCommand`, the dashboard and its options |
| `dashboardopen.go` | `openTrayDashboard` (with Windows no-op `publishRemoteConnection` in `dashboardopen_windows.go`) | `publishDashboardConnection`, `dashboardConnection`, `dashboardConnectionPath`, Linux `publishRemoteConnection`, `menuOpenDashboard`, `menuStartApp`, `runningDashboard` |
| `applock.go` | `acquireLockAt`, `lockHeldAt`, `startGrace` | `acquireAppLock`, `appIsRunning`, `appLockPath` |
| `background.go` | `appLogPath`, `openAppLog`, `maxAppLog` | the background start of the local app (`backgroundApp`, `spawnBackgroundApp = spawnDetachedApp`, `appRunning`, `backgroundStartWait`, `backgroundPoll`, `startBackgroundApp`, `logTail`, `processApp`, `watchProcess`) |
| `cli.go` | `ioStreams`, `isTTY` | `Main` for Linux, `run` and what only it calls |
| `config.go`, `dispatch.go`, `exit.go`, `sigint.go` | `subError`; `exePath`; `errorTo` with its two colours; `claimSignals`, `signalChans` | everything else |

The **72** other non-test files of `internal/cli` (including `claudecodeshell.go` whole) build for
Linux only. For tests:
- `childproc_test.go` splits into a shared tray harness (`childRoleEnv`, `TestMain`'s
  `releaseAppConsole`, `restartSelf`, `update.ReleasesURL`, `"app"` child guard, and the
  `"release-console"` child role needed by `childproc_windows_test.go` and
  `console_windows_test.go`) and a Linux-only test file (Linux-only imports `agy/api`, `codex/*`,
  `core`, local-menu/CVP stubs, `resetRunState`, Linux child roles, and
  `TestSpawnDetachedAppRealChild`).
- `remote_test.go` splits out its portable client tests (`TestParseAppArgsRemote` at `41`,
  `TestRemoteFirstFailureIsNoOutage` at `830`, `TestRemoteStreamWatchdogEndsASilentStream` at `888`,
  `TestRemoteStreamPingsKeepItAlive` at `904`, `TestRemoteStreamFrameBound` at `952`,
  `TestRemoteClientFollowsNoRedirect` at `1003`, `TestRemoteLaunchURLIsChecked` at `1039`,
  `TestRemoteCheckUpdatesUsesEngine` at `1252`, plus their portable helpers `tokenFile`,
  `fastRemote`, `linkRecorder`, `newLinkRecorder`, `onState`, `onAuto`, `onLink`, `waitState`,
  `waitLink`, `startLoop`, `sseFake`) into an unconstrained test file (`remote_client_test.go`),
  switching `web.State` and `web.AutoEventView` at `remote_test.go:614-649` to `trayview.State` and
  `trayview.AutoEventView` and updating `startSSEFake` (`868`) and
  `TestRemoteStreamPingsKeepItAlive` (`921`) to emit `"schemaVersion":1`, before marking the
  local-server tests (`startRemoteServer`, `run`, `TestRemoteTokenFile`,
  `TestHeadlessAppWritesTheRemoteToken`, `TestRemoteModeRunsTheTray`, etc.) Linux-only.
- Any other mixed test file is split the same way; every test file that names only Linux-side
  declarations builds for Linux only.

## What moves into the tray's package

Every moved declaration keeps its name and definition, and every package a declaration leaves keeps
an alias (`type State = trayview.State`, a constant, or a function value) so Linux callers need no
edit. `internal/ccversion`, `internal/lifecycle` and `internal/groups`'s model policy stay **100%
Linux-only** (`web.UpdateResult` stays in `internal/web`, and `groups.Entitlement` simply delegates
its normalized Pro/free check to `trayview.PlanExcludesFable`). Four methods of the moved types are
called on Linux only (`AuthOverridesView.Any`, `AccountLogins.Of`, `LoginState.Remedy`,
`Class.Name`); they stay unconstrained in Task 1.1 while their consumers still build for Windows,
and move into a `//go:build linux` file of `internal/trayview` in Task 3.2 once those consumers
become Linux-only. `LoginState.endsAt` becomes a package helper in `internal/reporting/logins.go`
(`239`, `284`, `315`), and `MythosLogin.signInEnds` is exported as `SignInEnds` (`json:"-"`) so
`internal/reporting` (`mythoslogin.go:60`, `logins.go:315`) keeps reading and setting it with no
JSON change.

| From | Names (~55 shared + 4 Linux-only methods) | Used by |
|---|---|---|
| `web` | `StateSchemaVersion` (`1`), `State` with the types of its fields (`SessionsJSON`, `ClaudeSessionJSON`, `IdeInstanceJSON`, `SettingView`, `AutoView`, `CountingView`, `CodexTickView`, `FableAutoView`, `CurrentLoginView`, `AuthOverridesView` with Linux-only `Any`, `UpdatesView`, `AppUpdateView`, `ClaudeCodeUpdateView`, `UIView`), `AutoEventView`, `CodexAutoView`, `ValidMenuSection`, `SetupCommand` | the shell, the panel, the order of the rows, the remote client (`schemaVersion` check), the setup terminal |
| `reporting` | `ProviderClaude`, `ProviderCodex`, `ProviderAgy`; `LineageDefault`, `LineageFable`, `LineageMythos`, `LineageName`; `AccountLogins` with `Each`, `Needed` and Linux-only `Of`; `LoginState` with `Shown`, `Label`, `Ending`, `EndClock` and Linux-only `Remedy`; `LoginOK`, `LoginNone`, `LoginInUse`, `LoginSignInAgain`, `LoginRemedy`, `FableLoginOK`; `MythosLogin` (with `SignInEnds` `json:"-"`) with `Label`, `MythosLoginLine`; `OverShareMarker` | the panel's login lines and tags, the rows' providers |
| `usage` | `Class` with Linux-only `Name`, `ClassOf`, `ClassSession`, `ClassWeek`, `ClassModel`, `FiveHourLabel`, `SevenDayLabel` | the bars and the order of the rows |
| `groups` (stays Linux-only) | `PlanExcludesFable(plan string) bool` (shared normalized Pro/free check from `groups/groups.go:96-114`, called by `groups.Entitlement` and `traypanel.go`) | whether a row's plan excludes Fable (`traypanel.go:123-125, 196-201`) |
| `cvp` | `Granted` | the tag of a row |
| `ccsettings` | `Host` | the host of an endpoint in a row (`appshell.go:377, 481`) |
| `switching` | `FileFollowupNote` | the follow-up note of an OAuth switch (`appshell_local_windows.go`, `appshell.go:692`) |

## Shared packages: what only Linux reaches

`internal/atomicfile` is no longer a shared package (it moves whole to Linux-only once
`publishDashboardConnection` moves to Linux-only). In the remaining shared packages, functions that
only Windows tests or the tray's preview program reach stay where they are: the fake clock
(`clock.go:45-75`), `printer.ForceColor` and `resetColorCache`, `locknest.Observe`, the launchers
of `browser.go:48-73`, `update.InstallShape.String`, `cerr.IsClaudeSwitchError` and `cerr.TypeName`
(called by `internal/filelock/filelock_test.go:101-102`), `paths.GetGlobalConfigPath`,
`paths.GetCredentialsPath`, `paths.GetClaudeConfigHome` and `paths.fileExists` (reached by
`internal/testutil/testutil_test.go:25, 31`), and the picture of the tray's panel, which the
preview program `internal/tray/testdata/panelpreview` draws (`panel_picture_windows.go`,
`menu_windows.go:86`, `132`). The others move into a Linux-only file of their package (with their
tests split out of unconstrained `*_test.go` files into `//go:build linux` test files), or go:

| Package | Moves to Linux (with its tests split to `*_linux_test.go`) | Goes |
|---|---|---|
| `printer` | `Muted`, `Dimmed`, `Bolded`, `BoldAccent`, `Yellowed`, `Warning`, `EntrypointLabel`, `IDEShortName`, `AbbreviatePath`, `abbreviateUnder`, `FormatAge`, `FormatElapsed` (`abbrev_test.go`, `printer_test.go`) | `Error`, which nothing reaches at v0.32.2, tests included; the Windows arm of `abbreviateUnder` |
| `update` | `ReadCache`, `WriteCache`, Linux `writeUpdateCache` (`cache_linux.go`; Windows no-op in `cache_windows.go`), `Checker.CheckForUpdate` with `Checker.getenv`, `Checker.homeDir` and method `Checker.fetchLatestTag` (`checker.go:113`; package-level `fetchLatestTag` at `checker.go:170` stays shared for `Checker.Latest` and `SelfUpgrade`), `UpgradeHint`, `CheckoutVersion` (`cache_test.go`, `CheckForUpdate` and `TestLatest_ReportsTagAndRefreshesCache` tests from `checker_test.go` keeping shared `releaseServer`/`releasePages`/`fakeAt` helpers unconstrained, `source_test.go`, `shape_test.go`) | the Windows case of `UpgradeHint` |
| `cerr` | `Config`, `Switch`, `Session`, `AccountNotFound`, `Credential`, `CredentialRead`, `CredentialWrite`, `ClaudeCodeLockTimeout`, `Transfer`, `Migration`, `(*Error).Wrap`, `(*Error).Unwrap` (`cerr_test.go`; `Lock`, `Validation`, `IsClaudeSwitchError`, `TypeName` stay shared) | `MigrationIncomplete` with `KindMigrationIncomplete` |
| `paths` | `GetClaudeSettingsPath`, `GetSecureStorageHome`, `OldBackupRoots` without its Windows arm, `CheckPrivateRoot` (narrowing `private_unix.go` and `private_unix_test.go` to `//go:build linux`), `FableScopeDir`, `FableStoreDir`, `FableCredentialsDir` (`paths.go:152-159`; `paths_test.go`) | `private_windows.go`; `GetDefaultGlobalConfigPath` and `paths_test.go`'s `mustWrite`, which nothing reaches at v0.32.2, tests included |
| `platform` | `RunningInContainer`, `fileExists`, `fileContainsAny` (`platform_test.go`) | the Windows arm of `RunningInContainer` |
| `termsafe` | `HasControl` (`termsafe_test.go`) | |
| `testutil` | `HoldLock`, `NestedLocks`, `Parked`, `LockHeld` (`internal/testutil/locks.go`), which only tests of Linux-only files call | |

## What a user sees on native Windows

| Invocation | v0.32.2 | This change |
|---|---|---|
| `app --remote URL --token-file PATH` | the tray | unchanged (writes no `remote.connection.json` or `cache/update_check.json`; surfaces mismatched dashboard `schemaVersion`) |
| the same with `--autostart on\|off\|status` | sets, removes, shows the tray's entry | unchanged (preserves `--no-update-check` on generated Run entries; leaves existing scheduled task args intact) |
| `app --remote ...` with a usage error (including dangling `--remote`, no `--help`/`-h`) | usage error, exit 2 | unchanged (usage error, exit 2) |
| the update item of the tray's menu | replaces replaceable release binary; guidance on other copies | pins accepted release tag; failed restart prints PowerShell-quoted `app --remote …` with original flags and token-file path only |
| `upgrade`, `--version` | work | the line, exit 1 |
| `help`, `--help`, no arguments, `app --remote URL --help`, `app --remote URL --bogus --help` | every command, the menu, or the app's help | the line, exit 1 |
| `app` without a remote address, also with `--help`, `--autostart`, or `--token-file --remote --bogus`; `web`; `tui` | the local dashboard, tray or entry | the line, exit 1 |
| `list`, `switch`, `add`, `login`, `auto`, `config`, `export`, every other account command | act on the Windows store | the line, exit 1 |
| `start` | launches on a Windows login, unlinked | the line, exit 1, nothing launched |
| `start --started`, `start --check` | act on the Windows store | the line, exit 1 |
| the store in `~/.tycswap` | read and written | left as it is, beside `remote.lock`, `app.log` and rotated `app.log.1` |

## What goes

Checked on the code at `2a1a412` against the removal trace of 2026-12-20 that is kept with the
planning notes. Every item is in a package the Windows binary no longer holds, or is unreached by
the tray's entry.

**Packages.** `internal/migrations` (after `drop-macos`: `host.go`, `windows.go`, `relocate.go`,
`runner.go`, `state.go`, `migrations_test.go`); `internal/wincred` (six files).

**Files.** `internal/agy/api/hidewindow_windows.go`, `hidewindow_windows_test.go`,
`hidewindow_other.go`; `internal/agy/authfile/livekeyring_windows.go` (deleted with
`internal/wincred` in Task 3.1, dropping `//go:build !windows` from `livekeyring_unix.go` /
`livekeyring_unix_test.go` until Task 3.2 tags the whole package `//go:build linux`);
`internal/agy/procdetect/processes_windows.go`; `internal/ccversion/hidewindow_windows.go`,
`hidewindow_other.go`; `internal/codex/procdetect/hidewindow_windows.go`, `hidewindow_other.go`;
`internal/launch/exec_windows.go`, `exec_windows_test.go`; `internal/lifecycle/noecho_windows.go`,
`noecho_termios_bsd.go`; `internal/paths/private_windows.go` (deleted in Task 4.2 when
`paths.CheckPrivateRoot` moves to Linux-only); `internal/procdetect/pid_windows.go`,
`pid_windows_test.go`; `internal/web/kill_windows.go`, `kill_other.go`;
`internal/cclock/rename_other.go`; in `internal/cli` `sessionask_other.go`,
`exitsignal_windows.go`, `addlogin_windows_test.go` (deleted at the CLI split in Task 2.2). A twin
that is left alone narrows its constraint to `//go:build linux` (`livekeyring_unix.go`,
`livekeyring_unix_test.go`, `processes_other.go`, `processes_other_test.go`, `exec_posix.go`,
`noecho_unix.go`, `private_unix.go`, `private_unix_test.go`, `pid_unix.go`, `pid_unix_test.go`,
`kill_unix.go`, `rename_linux.go`, `sessionask_linux.go`, `exitsignal_unix.go`).

**Symbols.**

| Where | Goes |
|---|---|
| `store` | `Options.SkipMigrations`, `Options.WinCred`, the field behind it, `migHost` and the call of the runner (`store.go:73`, `91`, `177-180`, `220`); `SupportsMythosStart` and `errMythosStartUnsupported` (`nextstart.go:18-22`, `57-59`, `65-67`) with their guards in `cli/startcmd.go:221`, `1036` and the whole dead `if !native` block at `cli/startcmd.go:236-239`; the `GOOS` guard of `statusline.go:100` |
| `cerr` | `KindMigrationIncomplete`, `MigrationIncomplete` (`cerr.go:24`, `94`) |
| `reporting` | `SessionLinksSupported` and the `GOOS` guards of `sessionlink.go:137-142`, `715` with the words "session links require Linux" |
| `launch` | `"claude.exe"`, `"claude.cmd"` and the `sameFile(bin, filepath.Join(dir, "claude.exe"))` arm in `IsClaudeCommand` (`launch.go:21`, `29`, preserving `sameFile(bin, filepath.Join(dir, "claude"))` from `3e05fe6`; replaced by `IsWindowsExecutable(bin)` checking `.exe`/`.cmd` on `bin` and `filepath.EvalSymlinks(bin)` before shared selection in `startcmd.go:205`); `CheckCmdShimArgs`, `isCmdShim` (`launch.go:77-92`) and their calls in `cli/startcmd.go:209` and `addlogin.go:192` |
| `ccversion` (100% Linux-only) | `WinGet`, its `Label`, `Classify` and `UpgradeCommand` arms (`ccversion.go:47`, `60-61`, `120`, `408-409`); `Env.GOOS` (`153`, `169`, `189-195`); the `/appdata/roaming/npm/` classifier arm (`114`); the Windows arm and dead `goos` parameter of `InstallHint` (`422-426`); `hideWindow` (`507`) |
| `codex/procdetect`, `agy/procdetect`, `agy/api` | the Windows branch of the process list with `parseTasklist` and `hideWindow` (`processes.go:51`, `58`, `63-95`); `foldCase`; `goos` parameter of `lookPath` and `isExecutableFile`, `fallbackNames`, the Windows names, the mode guard and `hideWindow` of `client.go:60-95`, `165`, `307` |
| `atomicfile` | the Windows arms of `Write`, `WriteJSONValidated`, `SyncDir` and `rename`, with `renameBusy` (`atomicfile.go:57`, `85`, `170`, `208`, `227`, `235`; `sync.go:32`; `atomicfile_test.go:25`) |
| `cclock`, `paths`, `platform`, `printer`, `update` | `pendingDelete` (`cclock.go:258`); the Windows arm of `OldBackupRoots` (`paths.go:106-120`); the Windows arm of `RunningInContainer` (`platform.go:86-88`) and the stale comment on `IsWindows` (`platform.go:59`); the Windows arm of `abbreviateUnder` (`printer.go:180`, `189-191`); the Windows case of `UpgradeHint` (`hint.go:12-13`) |
| the mode guards of the account packages | `ccfile/ccfile.go:394`, `ccsettings/ccsettings.go:582`, `credstore/backup.go:366`, `store/store.go:253`, `store/fable.go:90`, `switching/configio.go:144`, `transfer/export.go:342`, `352`, `storemigrate/storemigrate.go:582`, `599`, `codex/authfile/identity.go:322`, `codex/transfer/transfer.go:170`, `agy/authfile/identity.go:346`, `agy/transfer/transfer.go:128` |
| `cli`, Windows side | `spawnDetachedApp` in `internal/cli/background_windows.go:18-25` only (`background_unix.go:15-34` and the Linux half of `background.go:26, 79` stay) |
| `cli`, Linux side | `goos` parameter and Windows arm of `accountSetupCommand` (`setupterminal.go:78-97`); `platformGOOS` (`updateshost.go:274-279`, callers at `claudecodeshell.go:183`, `updateshost.go:246`, `claudecodeshell_test.go:160`); dead `if !native` block at `startcmd.go:236-239`; the seam `startWindows` with the case-blind matching of `startstore.go:23`, `77`, `268`, `fablesession.go:38`, `46-51`, `startcmd.go:575`, `614`, `startmythos.go:29`, `801`; the same in `addlogin.go:350`; the PowerShell advice of `cli.go:179`, `189`; the Windows note of `agy.go:589`; the Windows arm of `guardRoot` (`exit.go:68-70`); `menuLinux`, `menuNoSessions` (`menu.go:279`, `menusections.go:16`); the `GOOS` guards of `sessionplacement.go:40`, `411`, `fableplacement.go:87`, `mythostick.go:120`; `installSigint` and `awaitExit` on Windows |

**Tests and fixtures.** The tests of the files and symbols above: `TestAddLoginRunsTheNpmShim`,
`TestStartOnWindowsMatchesTheVariableCaseInsensitively`, the Windows cases of
`fablesession_test.go`, `ccversion_test.go` (`25`, `28`, `83`, `89-90`, `100`, `185`),
`launch_test.go` (replacing `TestCheckCmdShimArgs` with tests rejecting `claude.exe`/`claude.cmd`
and symlink aliases to them while keeping versioned Linux `claude`, plus `startcmd` tests through
stubbed `startExec`/`startSelect`), `agy/api/api_test.go:534-571`, `setupterminal_wt_test.go:26`
(and updating `accountSetupCommand` call sites in `loginsetup_test.go`, `menu_test.go`,
`setupterminal_test.go`, `setupterminal_wt_test.go`), the two `procdetect` packages,
`update/shape_test.go` (`TestUpgradeHint`), the tests of the two packages that go, and every
`SkipMigrations:` and `WinCred:` argument of a test.

**Texts and flags.** On Windows: every command, flag and help text but the tray's. On Linux: the
last line of `tycswap start --help` names no Windows (`startcmd.go:1106`); the dead block at
`startcmd.go:236-239` is deleted; the PowerShell advice in `cli.go:179`, `189` leaves;
`agy.go:589` drops `, not yet verified on Windows` (after `drop-macos` dropped `macOS or`,
leaving `"verified on Linux/WSL"`); the failed-restart hint in `remote.go:787` prints a
PowerShell-quoted `app --remote …` command preserving original flags and showing only the
token-file path instead of bare `app`.

**Settings, roster and JSON fields.** None of a store. `.migrations.json` in a store is no longer
read or written.

**Dashboard and tray elements.** The guide's native-Windows lines
(`internal/web/static/index.html:527`, `591`; line `231` describes the Windows tray's theme and
stays).

**Workflows and documentation.** The comments of `.github/workflows/ci.yml` on what the Windows
vet and the `windows` job cover (`65-66`, `70-72`); `AGENTS.md`; `README.md:11`, `51`, `61-64`,
`89-90`; `docs/reference.md:12`, `17`, `29`.

## What stays although it looks removable

| What | The tray reaches it through |
|---|---|
| `internal/oauth/windows.go` | quota time windows, not the system; Linux only |
| `startDetached`, `detachedProcess`, `createNewProcessGroup` (`background_windows.go`) | the restart after the tray's own update (`remote.go:778`, `restart_windows.go:18`) |
| `spawnDetachedApp` (`background_unix.go`, Linux half of `background.go`) | the interactive menu's background start of the local app on Linux |
| `console_windows.go`, `console_windows_test.go`, `childproc_windows_test.go` | `releaseAppConsole` before the tray runs (and real oversized-log rotation tests) |
| `setupterminal_windows.go`, the remote half of `setupterminal.go` (including `windowsArgument`) | the tray's items "Add account…" and "Interactive menu…" (`remote.go:715`, `740`) |
| `browser_windows.go` and `openBrowser` | "Open dashboard" and `--open` (`remote.go:703`, `dashboardopen.go:88`, `webcmd.go:93-94`) |
| the Windows files of `internal/autostart` | `app --remote … --autostart` and the tray's toggle (`remote.go:708`) |
| `netproxy/system_windows.go`, `parseProxyServer` | `netproxy.Install` in `main`, for the update check behind a proxy |
| `filelock_windows.go` | the tray's single-instance lock (`remote.go:658`) |
| the Windows arm of `paths.GetBackupRoot` (`paths.go:93-102`) | the tray's lock and log (`remote.lock`, `app.log`, `app.log.1`) |
| `printer/console_windows.go`, `ForceUTF8Output` | `cli_windows.go`'s `Main` (`ForceUTF8Output()`) and the tray's output |
| every Windows file of `internal/tray`, `Asker`, `SetTitle` | the tray, its panel and the update question |
| the Windows half of `internal/update` (`download.go:145-148`, `177-188`, `288`, `391-415`; `replaceable_windows.go`; `upgrade.go:157-162`) and `methodHint` (`updateshost.go:121-127`) | the update item of the tray's menu and `RemoveStaleBinary` (`remote.go:708-722`) |
| `brand.LightAccent` | the light menu of the Windows tray |
| `internal/testutil` (`testutil.go`, `testutil_test.go`) | the tests of `internal/update` and of the tray's files |
| `internal/tray/testdata/panelpreview/main.go`, `internal/update/testdata/printvars` | Windows `deadcode` root (Task 4.2) and `update/source_test.go:182-213` on Windows |
| the release asset `tycswap_<version>_windows_amd64.exe`, the `windows` job | the tray is released and tested on Windows |

## Risks / Trade-offs

- The diff touches every file of the account packages with one line → it is made cleanly after
  deleting Windows/`!linux`/BSD files so no duplicate build constraint or duplicate symbol arises,
  and the builds for both systems check it.
- A Windows user with an active managed API-key endpoint updates before reverting it → the
  Migration Plan and CHANGELOG say to switch away from any managed endpoint with v0.32 and verify
  restoration BEFORE upgrading (and to preserve `claude-settings.prev.json` if restoration fails);
  the v0.32 binary stays on its release page.
- A Windows user with accounts updates and finds every command refused → the CHANGELOG entry says
  to stop writers, export and reconcile with v0.32 first; the v0.32 binary stays on its release
  page.
- A Claude Code on native Windows that still names the hook shows a failure at every session
  start → the CHANGELOG entry and the Migration Plan say which two entries to remove.
- A local start-at-login entry flashes a console window at each login → the CHANGELOG entry and
  the Migration Plan name the command of v0.32 and the two entries to delete by hand.
- A later change adds a field to the dashboard state in `web` and the tray does not see it → the
  type lives in `internal/trayview`, and `web` holds an alias, so there is one place to add it;
  breaking dashboard schema bumps are caught by `StateSchemaVersion` instead of silently misread.
- `add-no-start-mark` is built on this change: where it names a line of `web/state.go` or of
  another file whose declarations moved, the declaration is found in `internal/trayview`, and
  new Linux-only test files in `internal/cli` carry `//go:build linux` (or `_linux_test.go`) so
  `GOOS=windows go vet ./...` keeps passing.

## Migration Plan

Before updating a Windows installation to the tray-only release, while v0.32's full CLI is still
installed:

1. **Revert any managed API-key endpoint BEFORE upgrading to tray-only.**
   - Switching onto a managed API-key endpoint writes endpoint keys into Claude Code's
     `settings.json` outside `%USERPROFILE%\.tycswap` and stores the previous values in
     `%USERPROFILE%\.tycswap\claude-settings.prev.json`
     (`internal/switching/endpoint.go:34-35, 180-204`,
     `internal/ccsettings/ccsettings.go:54-55, 98-110, 160-175, 189-234`,
     `internal/lifecycle/purge.go:54-58`). Upgrading native Windows to tray-only removes the
     Windows `switch` command needed to revert it.
   - If a managed endpoint is active or `claude-settings.prev.json` exists, use v0.32 to switch
     away from that managed endpoint account and verify that Claude Code's `settings.json` has been
     restored (checking key presence/absence without displaying secret values). If restoration
     fails, **preserve `claude-settings.prev.json`** and do not delete `%USERPROFILE%\.tycswap`.
2. **Stop ALL Windows writers BEFORE the final export/transfer and keep them stopped.**
   - A copied rotating OAuth login survives only until one side refreshes it
     (`docs/agents/login-ownership.md:5-14`). Before the final export, stop all native-Windows
     Claude Code, Codex and Agy sessions, turn off the local app's start at login
     (`tycswap app --autostart off`), and stop any local Windows dashboard, auto-switch engine or
     usage polling — and keep them stopped afterwards. If native Windows must stay active, give WSL
     independent sign-ins (`tycswap add --login`) instead of transferring rotating logins.
   - Where Claude Code on Windows names `tycswap start --started` as a hook or
     `tycswap start --check` in a status line, remove both from its `settings.json`.
3. **Export, verify in WSL, and merge eligibility/allocations safely before deleting anything on Windows.**
   - Compute effective **OAuth** start eligibility separately on Windows and on WSL **before**
     importing (excluding API-key accounts, since v0.32's setter accepted any account kind,
     `internal/lifecycle/startlogin.go:5-30`).
   - Run `tycswap export <path>` on Windows and `tycswap import <path>` in WSL (plus
     `tycswap codex export`/`import` and `tycswap agy export`/`import` where used). Watch stderr:
     batch export can exit 0 while skipping slots missing stored credentials or config
     (`internal/transfer/export.go:143-153`), and it writes an **unencrypted** file containing live
     credentials (`Encrypted: false`, `export.go:205-231`) — store it privately and delete it once
     imported.
   - Reconcile **every** source account identity by email **and organization UUID** against
     `tycswap list` in WSL (never assuming Windows slot numbers, because `tycswap import` can skip
     an existing identity or renumber a colliding slot, `internal/transfer/import.go:279-307`), and
     verify Codex and Agy separately. Because export carries default logins only, complete each
     account's required sign-ins in WSL (`default`, `fable`, `mythos`, plus Codex and Agy) and
     confirm every login works there before deleting anything on Windows.
   - Restore start eligibility, `disabled` flags, and model allocations/forces (none are carried in
     v0.32's export, `internal/transfer/export.go:32-46, 185-202`, and `import` keeps existing local
     settings on colliding identities, `import.go:329-340`). Apply Windows's effective OAuth
     eligibility marks **only to newly added OAuth identities**, preserving existing WSL
     eligibility decisions on colliding identities (never overwriting WSL's independent
     restrictions or clearing the last `--allow` on an old restricted WSL roster), then encode the
     merged effective OAuth set for the target WSL version:
     - **Before `add-no-start-mark`** (allow marks): reconcile `--allow` entries to match the
       merged effective OAuth allow set without clearing the last allow on a restricted roster.
     - **After `add-no-start-mark`** (no-start marks, where unmarked OAuth accounts may start):
       apply `tycswap start --disallow ID` for each OAuth identity excluded by the merged effective
       eligibility (never issuing `--disallow` on API-key accounts, and never disallowing every
       OAuth account if Windows only had a stray API-key allow mark or no OAuth allow marks).
     - Restore `tycswap disable ID` for disabled accounts and reconcile model allocations and
       forces.
   - Verify the final roster with `tycswap start --list` and `tycswap list` before the first
     managed `tycswap start` in WSL and before deleting anything on Windows.

What stays on a Windows machine, and how its owner removes it (only after steps 1–3 are verified,
any managed endpoint is confirmed restored without needing `claude-settings.prev.json`, and all
writers are stopped):

- The store `%USERPROFILE%\.tycswap` with the roster, the settings, the logins (`credentials`,
  `credentials-fable`, `mythos`, `codex`, `agy`, `sessions`, `groups`, `fable`, `configs`), any
  pre-existing `remote.connection.json`, and `cache\` (including any pre-existing
  `cache\update_check.json`). Nothing reads them. The tray writes only `remote.lock`, `app.log`
  and rotated `app.log.1` in that directory, so the other files and directories can be deleted one
  by one, or the whole directory removed while the tray is quit.
- After an update without turning off local autostart first, the start at login of the local app:
  the scheduled task `\io.github.tyclab.tycswap`
  (`schtasks /Delete /TN "\io.github.tyclab.tycswap" /F`), or the value
  `io.github.tyclab.tycswap` under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
  (`reg delete "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v io.github.tyclab.tycswap /f`).
  The tray's own entry, with `.remote` at the end of the same name, stays.
- Logins that a program older than the Go version wrote into the Windows Credential Manager:
  `internal/wincred/wincred_windows.go:129-157` reads either a generic credential whose target is
  `claude-code` and whose username matches the backup account, or the compound target
  `<account>@claude-code`. No version of tycswap migrates them any more. With writers stopped,
  inspect entries with `cmdkey /list`, verify each target individually as a retired legacy backup
  item (never bulk-deleting entries another tool may own), and remove only individually verified
  retired items with `cmdkey /delete:<target>`.

On Linux and in WSL a store may hold `.migrations.json` from a run on another system; it is not
read and can be deleted.

Rollback: open a forward rollback pull request that restores the full Windows build and specs while
preserving all merged `CHANGELOG.md` history (`internal/release/check.go:96-102` forbids removing
or editing merged entries) and adding one new entry at the top of `## Since v0.24.1` to trigger the
next release; the untouched Windows store is read as it was.
