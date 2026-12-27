# Changelog

## Since v0.24.1

- **Fixed:** a Claude Code session record written in another PID namespace or
  on another machine no longer counts as a running session. Its PID is counted
  there; here the same number names an unrelated process or thread. After a
  restart of the box, an account could therefore show "held by another profile"
  and "no credentials" and drop out of auto-switch for as long as some process
  or thread happened to carry a number from an old record of its former
  profile. Until now such a record was judged by the PID alone. Where tycswap
  cannot read its own machine id or PID namespace, the PID still decides.
- **Fixed:** Claude Code's subcommands that open no session act on the login the
  caller is on when they run through `tycswap start`. Until now they were placed
  as starts and acted on a start account's own login.
  - These are `auth`, `setup-token`, `mcp`, `plugin` and `plugins` (without an
    argument `eval`), `update`, `upgrade`, `install`, `doctor`, `purge`,
    `auto-mode`, `accept-program`, `gateway`, `self-hosted-agent-proxy`, `logs`,
    `stop`, `kill` and `rm`. They run as `claude --version` does: no start
    account is chosen, no session link is made and no start line is logged.
  - They still work while every start is refused, for example `claude update` and
    `claude doctor`.
  - `claude auth login` signs in the login the caller is on: the default login in
    a plain terminal, the session's login inside a session. An account's own
    login is signed in with `tycswap login N --lineage mythos`.
  - The word must be the first argument, exactly: `claude --model opus mcp list`
    is placed as before.
  - So is a call with an option that is not on tycswap's list of these
    subcommands' own options: `claude doctor -p` and `claude update --bg x` start
    sessions. Options behind the bare `--` that ends the options do not count, as
    in `claude mcp add srv -- npx -p pkg cmd`.
  - `--account` with such a subcommand is refused with exit code 2, since the
    call runs on the login the caller is on.
  - In a shell that outlived its session, these calls and `claude --version` or
    `--help` run without the variable of that session's link where the link is
    gone or leads nowhere, so on the default login.
  - `agents`, `attach`, `respawn`, `daemon`, `import`, `remote-control`, `rc`,
    `self-hosted-runner`, `ultrareview` and `plugin eval` are placed as before.
  - Secrets that earlier `mcp` and `plugin` calls stored beside a start
    account's own login stay there.
- **Fixed:** a switch no longer takes a plugin's secret away.
  - Claude Code keeps a plugin's sensitive options under `pluginSecrets` in
    `~/.claude/.credentials.json`, beside the login. They now stay with the
    machine as the MCP server logins do: every switch carries them over, and
    no login is stored, stashed or exported with them. Until now they went
    with the account that was active when they were set.
  - A secret that was set while another account was active is in that account's
    stored login only and does not come back: set it once more with
    `claude plugin configure`. The old copy goes when that login is next
    stored.
  - On an API-key account a credentials file that holds only plugin secrets is
    no longer read as a login in place of the key.
- **Fixed:** `claude --version` and `claude --help` through `tycswap start` are
  no longer treated as a session start.
  - A Claude Code command whose only argument is `--version`, `-v`, `-V`,
    `--help` or `-h` runs unchanged: it takes no start account's login and no
    session link, and writes no start line to the log. It also works while
    every start is refused, for example with every start account disabled.
  - With a further argument, and for Claude Code's subcommands, nothing changes.
- The dashboard's "Best candidate", "next pick" and "Next best" rank and label
  only accounts the scheduled auto-switch run would take.
  - Beside a scheduler named in `TYCSWAP_AUTO_MANAGED_BY`, an account whose
    model allocation lacks a model that a session on the default login runs is
    no longer ranked or labelled; until now it could be the "Best candidate" the
    run never took. With room left it is listed after the others, with a dash
    for its rank.
  - An account with room that does not run Mythos gets the dash too while a
    Mythos session keeps the default login on accounts that do.
  - Where the run has no candidate, no account is the "next pick".
  - The account named as next for the Fable store is no longer one allocated
    away from Fable.
  - With no allocation and no Mythos session, and where the dashboard hosts the
    run, nothing changes on the page. Every auto-switch run takes the accounts
    it took before. "Switch now", `tycswap switch --strategy best` and the TUI's
    "Next best" still ignore allocations.
- **Breaking:** `tycswap remove` is refused while a session uses one of the
  account's logins, and what named the account goes with it.
  - **Breaking changes:** the removal fails, and removes nothing, while a
    session uses the account's default login, the Fable store on it or its
    Mythos login. Until now it deleted a Mythos login and emptied a Fable store
    under running sessions. A `claude` started without tycswap counts for the
    default login and the Fable store until its status line has recorded it,
    then for the default login alone. The refusal names each login in use, its
    sessions and what frees it; the dashboard, the TUI and the menu show the
    same sentence.
  - `remove` no longer answers "is held by default" where `~/.claude.json`
    names the account and only an IDE is open or every session is proven to run
    on another account's login. It still refuses there without a proven use: a
    `claude` started without tycswap may run on one of the account's logins,
    and so may a session on a default login or Fable store whose owner is not
    known. The refusal says which it is.
  - The account's usage row, its entries and failure count in the auto-switch
    states of the default login and the Fable store, a Mythos choice made by
    hand, its place as the parked Fable store's ready account and what a held
    release of its former session profile recorded are removed with it, and the
    roster no longer names it as the active account. An account added under its
    number later inherits none of it.
  - A part of this that fails leaves the account removed; the command and the
    log say what stays, also where the usage cache or an auto-switch state
    cannot be read. An unreadable record of the Mythos login in use no longer
    makes the command fail after the removal.
  - `tycswap switch` with a strategy that stays while no account is recorded as
    active says that it stays on the current login.
- **Breaking:** A login whose browser sign-in has reached its end date is no
  longer chosen for anything new. One in use keeps serving, new sessions
  included, until the server rejects it.
  - **Breaking changes:** `tycswap switch N` refuses an account whose saved
    default login has ended, also with `--force`, which until now installed
    it. So does a switch by hand of the Fable store or of the Mythos login in
    use. The refusal names the sign-in command and changes nothing.
    `tycswap start`, also with `--account N`, does not come up on an own login
    that has ended; where every start account's has, starts are refused with
    the sign-in command.
  - `tycswap switch` without an account, auto-switch, the refill of a parked
    Fable store, the withdrawal of a disabled account's logins and sessions and
    the choice of a Mythos login pass over an ended login. With no other left,
    and unless the login in use was rejected, auto-switch stays where it is.
  - What changes once logins end: a Fable session goes to the default login
    when the Fable store's account is full and only ended logins have room; a
    Fable store whose login was rejected is emptied when only ended ones are
    left; disabling the last account with a live sign-in empties the default
    login and the Fable store; an ended own login no longer lets auto-switch
    leave an account over its Opus share; and once every start account's own
    login has ended, every start is refused with the sign-in command.
  - The dashboard row of an account whose default login has ended offers
    neither "Switch" nor "Use saved login…", and "Next best" on the dashboard
    and in the TUI names it as one to sign in again. The tray offers no switch
    to a rejected or an ended default login, the menu's Mythos pickers and "Use
    for Mythos" no ended Mythos login.
  - The reset that auto-switch names when all accounts are at their limit is no
    longer that of an account it passes over for a rejected or an ended login.
  - `status` and `list` name the logins to sign in again also below the line
    about accounts with Fable room but no Fable login, which hid them.
  - `list` and `status` say on the account's own lines that its sign-in ended,
    with the command, and keep its usage, for a disabled account as well. In
    `list --json`, `login --list --json` and the dashboard state a row's
    `logins.default` carries `ended`: true where the end date refuses a switch
    to that login.
- **Breaking:** A rejected login is one state that every surface reads the
  same way, and each login of an account is judged by itself.
  - **Breaking changes:** `tycswap switch N` refuses an account whose default
    login was rejected, also with `--force`, which until now installed it. So
    does a switch by hand of the Fable store or of the Mythos login in use to
    a rejected login. The refusal names the sign-in command and changes
    nothing. The dashboard row of such an account offers neither "Switch" nor
    "Use saved login…".
  - `tycswap switch` without an account, with or without a strategy, skips an
    account whose default login was rejected and says that it needs a sign-in.
  - Signing a login in again, adding the account again or importing it ends
    its rejection at once, also with auto-switch off. Until now an entry of
    auto-switch stayed until its next run and kept the account out. After
    `/login` inside a session it ends once tycswap stores that login.
  - While an account's default login is rejected, its usage is read with its
    Fable login, else with its Mythos login. The Fable store and the linked
    Mythos sessions stay on such an account, and both logins stay targets.
    Until now its usage went stale and the Fable store left it.
  - `list`, `status` and the terminal UI name the sign-in command whenever the
    default login was rejected, also when only auto-switch or a login file
    without tokens says so, and show the usage read with the other login
    beside it. `list --json` and `status --json` carry that `usage` beside the
    `usageStatus` `relogin_required`, or `no_credentials` for a login file
    without tokens, where it was null. In `list --json`, `login --list --json`
    and the dashboard state a row's `logins.default` carries `rejected`: true
    where a switch to that login is refused.
- `tycswap disable N` moves what runs on the account at once, also with
  auto-switch off, while sessions run and during a hold after a switch by
  hand: the default login, the Fable store and the sessions on its Mythos
  login go to another account that can take them, from the command, the
  dashboard and the terminal UI alike. A Mythos session goes to another
  Mythos login, an Opus session to the default login, a Fable session to the
  Fable store. The command says where each went. A login that sessions use
  goes only to an account with known room, the default login only to one that
  runs the models of its sessions; without one it stays, as does a session
  that no login with known room can take, and the command names it and why.
  `tycswap disable N` again retries, and with auto-switch on its next run does
  so for the logins and the Mythos sessions. Until now a login in use stayed
  until its last session ended.
  - `list` and the dashboard row name what still uses a disabled account:
    the default login, the Fable store or sessions on its Mythos login.
    `list --json` and the dashboard state carry their number as
    `mythosSessions` on a disabled account.
  - All three logins of a disabled account can be signed in, as those of an
    enabled one. The login is stored and not put to use. A renewal of a
    default login in use no longer ends in an error: it names `tycswap
    enable N` and `tycswap switch N --force`, which put it to use.
    So does a renewal of its Fable login while the Fable store holds the old
    one, which until now went into the store. What then takes the old login
    out of use keeps the renewed one stored; until now it wrote the old one
    over it. For every account, a login that is not stored because the
    stored one was signed in later is kept among the unclaimed logins. A
    stored one that the server rejected is replaced as before.
  - `status`, `login --list`, `cvp` and `models --list` mark a disabled
    account, in JSON with `"disabled": true`, and so do the lines of
    `auto status`.
- **Breaking:** tycswap has one answer to whether an account runs Claude
  Fable, and every surface shows it with its reason. A model list that
  offers Fable, or without a known list a plan that runs it, decides first;
  a force overrides a list or a plan that says no. An API-key account never
  runs Fable. No stored login is read for it.
  - **Breaking changes:** In `list --json` and the dashboard state,
    `fableBy` of a forced account whose plan runs Fable, and whose model
    list is not known, is `plan` instead of `forced`. An account whose plan
    only its stored login names is `unknown` until its model list is known
    or its plan is recorded: until then no Fable session starts on it, the
    Fable store does not take it, and its Fable sign-in is refused.
    `tycswap cvp --check ID` reads its model list at once;
    `tycswap models ID --force fable` lets the Fable store and the sign-in
    take it, not a start.
  - An account that runs Fable by its plan now shows it: `(Fable)` in `list`
    and the menu, `fableCapable` in `list --json` and the dashboard state,
    the "runs Fable" chip and tray tag, a missing Fable login shown as
    `none`, and Fable counted in its Opus share. `fableBy` also appears
    where the answer is no or unknown (`plan`, `api-key`, `unknown`).
    `cvp` prints the plan as the roster names it.
  - The tray leaves out an account's Fable cell only where the answer is no:
    a model list without Fable hides it on every plan, a force shows it on
    Pro and Free.
  - A parked Fable store refills from any account that runs Fable, one
    forced or offered Fable by its model list on Pro included.
- **Fixed:** The SessionStart hook of a session whose tycswap store was
  removed meanwhile no longer creates the store folder again.
- **Breaking:** A session starts on the own login of an account without the
  no-start mark, and the placement moves it before its first request. A start
  no longer switches or holds the default login or the Fable store.
  - **Breaking changes:** The mark is turned round: `tycswap start --disallow
    ID` sets the no-start mark on an OAuth account, `--allow ID` removes it,
    `--list` prints the marked accounts; an API-key account takes no mark. A
    roster with the start marks of an earlier version is read converted: its
    OAuth accounts without one carry the no-start mark. A roster without
    start marks lets every enabled OAuth account with a signed-in own login
    take a start after updating: before updating, give the accounts that may
    start a start mark with the earlier version's `tycswap start --allow ID`,
    or run `tycswap start --disallow ID` right after. `list --json`,
    `status --json` and the dashboard state carry `schemaVersion` 2, with
    `noStart` in place of `startLogin` and `startRefusedWarning` in place of
    `ownStartLoginWarning`; other JSON
    commands stay on 1. `start --account N` names the own login to come up
    on and nothing else: it switches no login, a Mythos session no longer
    returns to N, and an N that cannot take the start is refused. A start is
    refused with exit code 1 and the next command where no start account can
    take it, an empty roster included, and where it gets no session link, a
    command that is not Claude Code included; also where
    `~/.claude/settings.json` or the workspace's `.claude/settings*.json`
    overrides authentication. Where tycswap's `settings.json` cannot be read,
    a start other than Mythos skips the room check and names the read error.
    A Mythos start comes up only on an account whose model
    list offers Mythos, a Fable start only on one that runs Fable without a
    force. A start while the default login is on a disabled account is no
    longer refused; a session of no known model is placed on the default
    login, and no OAuth session is moved onto a default login that holds an
    API key. `TYCSWAP_START_HOLD` and `TYCSWAP_START_RETURN` are no longer
    set or read.
  - **Lines that no longer appear:** a start's lines naming a switched, held
    or selected login; `Session link unavailable; launching on the selected
    login`; a start's Fable and Mythos sign-in hints; `; launching on the
    current login.` and `; continuing with the current login.` before a
    refusal; `(no start login has a Fable login)` in `start --check`; and the
    auto-switch reason `a session is starting`.
  - **What stays on a box:** `startLogin` keys stay in `sequence.json` until
    the next roster write; `startHolds` in both `autoswitch_state.json` files
    is ignored; a selected Mythos login stays until a placement or a switch
    changes it; an inherited `TYCSWAP_START_HOLD` or `TYCSWAP_START_RETURN`
    is ignored; a session an earlier start launched without a link keeps its
    login until it exits.
- **Fixed:** A switch on a box whose `~/.claude.json` names no account keeps
  a copy of the live login it replaces, and refuses, `--force` too, when the
  live credentials file cannot be read; it used to overwrite it. This came
  unannounced with the removal of macOS. `tycswap migrate --json` errors now
  carry `schemaVersion` 2, like its report.
- **Fixed:** The Windows tray no longer ends by itself with
  `fatal error: runtime: netpoll failed`. At start it gives up the console
  Windows opened for it, and Windows closes that console's handles. Go closed
  the same handle numbers a second time at a later memory clean-up, and by
  then they could belong to something else in the tray, such as one of its
  own timers.
- The Linux dashboard has a **Spend & Pace** tab. It counts the tokens Claude
  Code, Codex and agy wrote to this box's transcripts, and to the archive that
  `TYCSWAP_SPEND_ARCHIVE_DIR` names, over the last 24 hours, 7 or 30 days or
  all of them: totals for Claude, Opus, Fable, Mythos (always on its own),
  Codex, agy and output, each week and day by model, each project, the
  biggest sessions, each service's models and how much of it is cache. From
  the usage readings tycswap keeps, it shows when a quota window will run out
  before its reset, how often each window reached its limit, and which
  readings are too old to tell. Tokens are counted, never priced, and the tab
  names no account.
- **Breaking:** Reduced the native Windows build (`tycswap_<version>_windows_amd64.exe`)
  to the remote tray alone; Linux and WSL run the full CLI, dashboard, and store.
  - **Breaking changes on native Windows:** Only `tycswap app --remote URL` (with
    `--token-file PATH` or `TYCSWAP_REMOTE_TOKEN_FILE`) and its `--autostart
    on|off|status` management run on native Windows. Malformed `app --remote`
    invocations without `-h`/`--help` (including a dangling `--remote` missing
    its value) print the remote-tray usage error on stderr with empty stdout,
    start no tray, and exit 2. Every other invocation — account commands
    (`list`, `switch`, `add`, `login`, `auto`, `export`, `migrate`, etc.),
    `start`, `start --started`, `start --check`, `upgrade`, `help`, `--help` or
    `-h` in any position (including `app --remote URL --help` and `app --remote
    URL --bogus --help`), `--version`, bare `tycswap`, `app` without a remote
    address (including `app --autostart on|off|status`, `app --remote=`, `app
    --remote URL --remote ""`, and `app --token-file --remote --bogus`), `web`,
    `tui`, `menubar`, and `--menubar` — prints one line on stderr explaining
    that tycswap runs in WSL and that the Windows build is the tray (`tycswap
    app --remote URL --token-file PATH`), prints nothing on stdout, launches
    nothing, and exits 1. Account-management, store, login, session-start,
    legacy Windows Credential Manager (`wincred`), and store-migration
    (`migrations`) code are removed from the Windows binary (`.migrations.json`
    is no longer read or written). Native Windows leaves any existing
    `%USERPROFILE%\.tycswap` store untouched, writing only `remote.lock`,
    `app.log`, and rotated `app.log.1` (never `remote.connection.json` or
    `cache\update_check.json`).
  - **Other changes (tray hardening and Linux/WSL start):** On Linux and in WSL,
    `tycswap start` inspects the resolved target path (following symlinks)
    before login selection and refuses Windows executables (`*.exe`, `*.cmd`,
    direct or symlinked such as `~/.local/bin/claude -> claude.exe`) with a
    notice on stderr and exit 1 without touching shared selection or launching
    anything, while versioned Linux Claude executables resolved via
    `~/.local/bin/claude` keep running as native Claude. The remote tray checks
    dashboard `schemaVersion` and surfaces a version mismatch in both panel and
    menu without rendering misread account rows (leaving update, open-dashboard,
    and quit actions usable). Tray release upgrades pin the accepted release tag
    (downloading that exact tag's `SHA256SUMS` and binary without re-fetching
    latest, passing that tag to automatic restart, and leaving the binary
    unchanged with a verification error if `SHA256SUMS` omits the build's line).
    If automatic restart fails after a tray upgrade, the hint prints a
    PowerShell-quoted `app --remote ...` command preserving `--no-update-check`,
    `--open`, and `--debug` and showing only the `--token-file` path. Generated
    Windows Run autostart entries preserve `--no-update-check` across sign-in
    while leaving existing scheduled logon task arguments intact.
  - **Retiring a native Windows install safely (with v0.33.0 or earlier BEFORE
    upgrading to tray-only):** Complete all three steps below and verify every
    destination login and metadata field in WSL BEFORE deleting anything on
    Windows:
    1. **Revert any managed API-key endpoint first:** If active on a managed
       API-key endpoint account or if `%USERPROFILE%\.tycswap\claude-settings.prev.json`
       exists, switch away using your current full Windows release (v0.33.0 or
       earlier) and verify Claude Code's `settings.json` has been restored
       (checking key presence/absence without displaying secret values).
       Because `claude-settings.prev.json` inside `%USERPROFILE%\.tycswap` is
       the only restoration record, preserve it and do not delete
       `%USERPROFILE%\.tycswap` if restoration fails.
    2. **Stop all Windows writers before final export and keep them stopped:**
       Stop all native-Windows Claude Code, Codex, and Agy sessions, turn off
       the local app's start at login (`tycswap app --autostart off`), and stop
       any local Windows dashboard, auto-switch engine, or usage polling before
       the final export and keep them stopped afterwards (copied rotating OAuth
       logins survive only until one side refreshes; if native Windows stays
       active, create independent WSL sign-ins with `tycswap add --login`
       instead). Remove `tycswap start --started` (SessionStart hook) and
       `tycswap start --check` (status line) from Windows Claude Code
       `settings.json`.
    3. **Capture metadata, export/import, restore, and verify in WSL before
       deleting anything on Windows:** Before importing, capture non-exported
       Claude metadata on both Windows and WSL: Claude exports on v0.33.0 and
       earlier omit start marks, disabled flags, and model allocations/forces,
       and `import` can skip colliding identities or renumber slots. Compute
       effective Claude OAuth start eligibility separately on Windows and WSL
       before import (excluding API-key accounts, since v0.33.0 and earlier
       accepted start marks on any account kind: on rosters using allow marks,
       use the marked OAuth set when nonempty, otherwise all OAuth accounts; on
       rosters using `noStart` exclusion marks, all OAuth accounts without
       `noStart`). Export each provider to its own private unencrypted file and
       delete every export file once imported: Claude (`tycswap export <path>`),
       Codex (`tycswap codex export <path>`), and Agy (`tycswap agy export
       <path>`) — watch stderr because batch export can exit 0 while skipping
       Claude slots missing stored credentials/config or Codex/Agy slots missing
       snapshots, and every export contains live credentials in plain text.
       Import into WSL (`tycswap import`, `tycswap codex import`, `tycswap agy
       import`) and reconcile every source identity: match Claude accounts by
       email and organization UUID against `tycswap list` (never assuming
       Windows slot numbers, and signing in each account's required `default`,
       `fable`, and `mythos` logins in WSL since export carries default logins
       only), and reconcile Codex and Agy rosters separately by each provider's
       `accountKey` (Codex and Agy export their own `accountKey` and disabled
       flags in their separate private files, with no organization UUID). For
       Claude start eligibility, preserve existing WSL decisions on colliding
       OAuth identities and apply Windows's effective OAuth eligibility only to
       newly added OAuth identities, then encode the merged effective OAuth set
       for the WSL target: on releases using `--allow` start marks (v0.34.0 and
       earlier), leave zero `--allow` marks when all merged OAuth accounts are
       eligible, or for a strict subset add `tycswap start --allow ID` on
       desired eligible OAuth accounts first and remove unwanted `--allow`
       marks without ever clearing the last `--allow` mark on a restricted
       roster; on later releases using `noStart` exclusion marks, apply
       `tycswap start --disallow ID` (or `--allow ID`) on excluded OAuth
       accounts only (never issuing `--disallow` on API-key accounts, and never
       disallowing every OAuth account if Windows only had a stray API-key allow
       mark or no OAuth allow marks). Restore Claude disabled flags (`tycswap
       disable ID` for newly added disabled accounts) and reconcile Claude model
       allocations and forces (`tycswap models`), then verify `tycswap start
       --list`, `tycswap list`, and working destination logins for Claude,
       Codex, and Agy (without printing secret payloads) before the first
       managed `tycswap start` in WSL and before deleting anything on Windows.
  - **What stays on Windows and how to remove it safely (only after steps 1–3
    are verified, any managed endpoint is confirmed restored without needing
    `claude-settings.prev.json`, and all writers are stopped):**
    `%USERPROFILE%\.tycswap` keeps the old roster, settings, logins
    (`credentials`, `credentials-fable`, `mythos`, `codex`, `agy`, `sessions`,
    `groups`, `fable`, `configs`), any pre-existing `remote.connection.json`,
    and `cache\` (including any pre-existing `cache\update_check.json`).
    Nothing reads them; the tray writes only `remote.lock`, `app.log`, and
    `app.log.1` there, so the other files and directories can be deleted one by
    one, or the whole directory removed while the tray is quit. If upgraded
    without turning off local autostart first, remove the local scheduled task
    `\io.github.tyclab.tycswap` (`schtasks /Delete /TN
    "\io.github.tyclab.tycswap" /F`) or Run value `io.github.tyclab.tycswap`
    (`reg delete "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v
    io.github.tyclab.tycswap /f`), leaving the remote tray's `.remote` entry
    intact. Legacy Windows Credential Manager items (generic target
    `claude-code` matching the backup account username, or compound target
    `<account>@claude-code`) are no longer migrated; with writers stopped,
    inspect them with `cmdkey /list`, verify each target individually as a
    retired legacy backup item (never bulk-deleting entries another tool may
    own), and remove only individually verified retired items with
    `cmdkey /delete:<target>`.

- **Breaking:** Dropped macOS support (v0.32 is the last release with macOS
  binaries).
  - **Breaking changes:** Releases now publish Linux (`amd64`, `arm64`), Windows
    (`amd64`), and `SHA256SUMS` only (publication refuses any draft carrying an
    extra, wrong-version, or unrelated asset and leaves already-published
    releases untouched). `cmd/tycswap` no longer builds for `darwin` (`go
    install` on macOS fails and installs nothing). The `desktop/tray` adapter
    supports Linux and Windows only (`New` validates options and returns
    `ErrUnsupported` elsewhere) and removes `Icon.LargePNG` and `Item.Dismiss`.
    `tycswap menubar` and `--menubar` are removed (both exit 2 with a usage
    error). `tycswap migrate --json` drops its `keychain` key and bumps its own
    `schemaVersion` to 2 (unrelated JSON commands stay `schemaVersion` 1). Usage
    status `keychain_unavailable` no longer occurs in `list --json`,
    `status --json`, or dashboard state.
  - **Other changes on Linux, WSL, and Windows:** Help texts, notices, and the
    tray menu say "tray" instead of "menu bar / tray" or "menu bar", and
    `tycswap agy --help` and `releasectl decide --help` no longer mention macOS.
    `tycswap upgrade` no longer reports a pending build (a missing `SHA256SUMS`
    line is a verification error), and update checks offer a newer release from
    its tag alone without requesting `SHA256SUMS`.
    `TYCSWAP_DEFAULT_KEYCHAIN_SERVICE` is no longer read. Claude Code is no
    longer searched at `/opt/homebrew/bin/claude` (Linuxbrew at
    `/home/linuxbrew/.linuxbrew/bin/claude` and shared Homebrew cask detection
    under `/Caskroom/` with `brew upgrade --cask` stay). CI and release
    workflows run on Linux and Windows runners only.
  - **Existing macOS installs:** Installed macOS builds keep working at their
    current version. Replaceable release binaries on v0.24.0–v0.32.x show no
    update notice and `tycswap upgrade` reports the build for this machine is
    not published yet (exit 0); replaceable release binaries on v0.23.3 and
    earlier offer a newer release by tag alone and `tycswap upgrade` fails
    (exit 1) on the missing `SHA256SUMS` line without replacing the binary;
    `go install` binaries in a Go bin directory keep naming new versions and
    `go install` fails without replacing the binary; checkout, package-manager,
    or non-replaceable binaries print upgrade guidance without replacing the
    binary.
  - **Retiring a Mac install safely:** Before retiring or deleting anything on
    the Mac, restore managed API-key endpoint settings first: if active on a
    managed endpoint account, switch away with `tycswap` (`~/.tycswap/claude-settings.prev.json`
    is the only record that restores prior `~/.claude/settings.json` values)
    and verify restoration without printing secret values (preserving
    `claude-settings.prev.json` if restoration fails). Next, stop all Mac
    writers — running Claude, Codex, and Agy sessions,
    `tycswap app`/`web`/`auto`/polling, and `launchctl bootout` for
    `gui/$(id -u)/io.github.tyclab.tycswap` (and `.remote` if present) — before
    the final export and keep them stopped (or create independent sign-ins on
    Linux with `tycswap add --login` if the Mac stays active, since OAuth
    refresh tokens rotate). Before importing on Linux, capture Claude's
    non-exported metadata on both Mac and Linux: v0.32 Claude exports omit
    start marks, disabled flags, and model allocations/forces, and `import` can
    skip colliding identities or renumber slots. Compute effective Claude OAuth
    start eligibility separately on Mac and Linux (ignoring legacy `startLogin`
    on API-key accounts: on pre-`add-no-start-mark` rosters, use the marked
    OAuth set when nonempty, otherwise all OAuth accounts; on
    `add-no-start-mark` rosters, all OAuth accounts without `noStart`). Export
    each provider to its own private unencrypted file and delete the files once
    imported: Claude (`tycswap export`), Codex (`tycswap codex export`), and
    Agy (`tycswap agy export`) — batch exports can skip accounts missing stored
    credentials or snapshots. Import and reconcile on Linux BEFORE deleting any
    Mac state: match Claude accounts by email and organization UUID (creating
    new Linux Fable and Mythos sign-ins since export carries default logins
    only), and match Codex and Agy rosters by their provider `accountKey`
    (which Codex and Agy export alongside disabled flags, with no organization
    UUID). For Claude start eligibility, preserve existing Linux decisions on
    colliding OAuth identities and apply Mac eligibility only to newly added
    OAuth identities: on a pre-`add-no-start-mark` Linux target, leave zero
    `--allow` marks when all merged OAuth accounts are eligible, or for a
    strict subset set `tycswap start --allow ID` on desired eligible OAuth
    accounts first and clear unwanted `--allow` marks without ever clearing the
    last `--allow` mark; on an `add-no-start-mark` Linux target, reconcile
    `tycswap start --disallow ID` / `--allow ID` on OAuth accounts only (never
    on API-key accounts). Restore Claude disabled flags (`tycswap disable ID`
    for newly added disabled accounts) and model allocations/forces
    (`tycswap models`), and verify `tycswap start --list`, `tycswap list`, and
    every working destination login separately for Claude, Codex, and Agy
    (without printing authentication payloads) before the first managed start.
    Only after all destination logins and metadata are verified — and only if
    endpoint settings restoration succeeded — delete LaunchAgent plists
    (`~/Library/LaunchAgents/io.github.tyclab.tycswap.plist` and `.remote`) and
    individually verified Keychain items in `tycswap`, `tycswap-codex`, and
    `tycswap-agy` naming both service and account (`security
    delete-generic-password -s <service> -a <account>`), never deleting
    `claude-swap` or `claude-swap-codex`. Inventory legacy session/group
    profiles under `~/.tycswap/sessions/*` and group profile paths before
    removing their hashed Keychain entries (preserving any profile and Keychain
    item whose ownership or inactivity cannot be established), and inspect
    leftover `~/.tycswap/login.*` directories for `.cleanup-pending` with
    backend `keychain` before removing their hashed Keychain items (`Claude
    Code-credentials-<8 hex>` and `Claude Code-<8 hex>` by `-s` and `-a`;
    unmarked `login.*` directories may be live, and never delete arbitrary
    `Claude Code-credentials-*` items). Finally, delete
    `~/Library/Logs/tycswap.log` and remove `~/.tycswap` only once endpoint
    restoration succeeded and no preserved profile, live `login.*` directory,
    or recovery record remains inside it.
- **Fixed:** The dashboard's login notices no longer disagree. The notice that
  names the accounts to sign in shows above the tabs on every tab, and its
  **Sign in…** runs the command it prints (`tycswap login N` for one account).
  A Fable or Mythos login whose sign-in has ended no longer offers **Use for
  Fable** or **Use for Mythos**. A dead default login shows its chip and
  **Sign in…** only, without *re-login needed* or a usage line saying the same,
  and the Auto tab's *Next best* names it as the row does.
  The header's *needs a Fable sign-in* chip and the account menu's Fable note
  and **Sign in…** are gone. Headings reached from the Guide's contents or the
  header's update badge no longer sit under the tab bar, the header follows a
  new base URL of the active API-key account, and screen readers no longer
  announce the update age every second.
- **Fixed:** A sign-in for a named account (`tycswap login`, or `add --login`
  with `--slot`) that cannot be stored is refused before the browser opens.
  Without `--slot` the account is known only after the browser, and its rules
  still run there, before anything is stored. `tycswap login` names such a
  login on stderr with its reason ("… cannot be signed in: …"), does not ask
  "Enter to try again" for it, and still exits non-zero. A disabled account's
  Fable login is stored without making it the Fable store's login, and the
  command exits 0. Where the store would otherwise have been switched to it, one
  line says so. `--switch` for a disabled account is refused before anything is
  stored. `add --login --slot 0` is refused before the browser. The menu's
  **All commands** Fable sign-in now asks for the account. With nothing to sign
  in, `tycswap login N` offers `--lineage` only for the logins that account can
  sign in.
- tycswap shows when a login's browser sign-in ends. Claude Code ends a sign-in
  on a fixed date that using or refreshing the login does not move, and it warns
  only about the login in use. From 7 days before that date the dashboard, the
  menu, `list`, `status` and `tycswap login --list` now name each default, Fable
  and Mythos login of an enabled account that is about to end, and `tycswap login`
  (or the dashboard's **Sign in…**) renews it. `list --json`, `login --list --json`
  and the dashboard state carry the date as `signInEnds`.
- **Fixed:** Dashboard login labels and move previews share the initial registry
  lookup per refresh even when several sessions have no saved login link.
- **Fixed:** Dashboard refreshes reuse account eligibility and ownership checks
  within each update, reducing background CPU and disk reads.
- **Fixed:** `tycswap codex purge` and `tycswap agy purge` on macOS now
  propagate non-`ENOENT` read errors from `sequence.json` instead of treating
  an unreadable registry as empty and wiping it before deleting Keychain
  snapshots.
- **Fixed:** `tycswap purge`, `tycswap codex purge`, and `tycswap agy purge`
  now hold and preserve provider `.lock` files across all platforms, propagate
  removal errors, and refuse corrupt or symlinked `sequence.json` files on
  macOS before deleting Keychain snapshots. Value-taking subcommands (`export`,
  `import`, `remove`, `rm`, `disable`, `enable`) now accept `-h` or `--help`
  after other options before `--`.
- **Fixed:** On macOS, `tycswap purge` no longer rejects `codex` and `agy`
  stores under a symlinked store root or reports their retained lock
  directories on repeat purges. `tycswap codex purge` and `tycswap agy purge`
  now treat lock-only directories as empty, and `tycswap migrate` accepts
  lock- or cache-only `agy` directories on initial and resumed runs.
- **Fixed:** `export`, `import`, `remove` (`rm`), `enable` and `disable` now
  show help with `-h` or `--help` before an account or path is given. The
  app help explains how to open the menu, and the dashboard Guide shows
  which sessions follow a switch and which logins account removal deletes.
- **Fixed:** On macOS, `tycswap purge` now deletes saved Codex and Agy logins
  from the Keychain and reports failures when deleting Keychain entries.
- **Fixed:** A parked or recovered Fable store now recovers and releases without
  start marks and while other Claude sessions run on default or Mythos logins.
  Without marks, fresh native Fable starts and readiness pick an eligible
  account with Fable quota (marks still decide when set). Once the recovered
  process ends and no live session uses the Fable store, new Fable starts can
  rotate and running sessions asking for Fable move onto it.
- **Fixed:** Agy and Codex `DecisionPct` / `DecisionPctAt` now pass cached usage
  through `oauth.AsOf`, so `switch` best-account selection and auto-switch ticks
  score windows whose `resets_at` has already passed as `0%` (matching Claude
  and the web dashboard).
- **Fixed:** Web dashboard rows for Agy and Codex now read cached usage windows
  through `oauth.AsOf` at the server clock just like Claude rows, so a window
  whose `resets_at` has already passed displays `0%` with no reset countdown
  instead of holding its pre-reset percentage with `resets now` until the next
  poll lands. Compact meter tooltips also say `resets now` instead of `resets in
  now` when a countdown hits zero.
- **Fixed:** Agy binary lookup now falls back to `~/.local/bin/agy`
  (`.exe`/`.cmd` on Windows) when `agy` is missing from `PATH`, so background
  dashboard and auto-switch services keep refreshing Agy quota instead of
  failing with `agy not found`; the web dashboard now shows Agy above Codex.
- **Fixed:** The private copy of an Agy login that `agy usage --json` reads
  quota from is deleted when tycswap ends by a signal or exits with the read
  still running (`tycswap agy`, `auto`, `tui`, `web`, `app`); it stayed in
  the temp folder until a later read swept it. `agy` is stopped first and no
  new read starts. A stopped quota pass leaves the accounts it did not read
  due at once, a new login also ends a dead-login quarantine an earlier build
  left, a read that finds an account's stored login gone says `no
  credentials` instead of `re-login needed`, and the dashboard names the next
  attempt after agy's sign-in prompt.
- Added Antigravity CLI (`agy`) account management under `tycswap agy`
  (`list`, `status`, `switch`, `add`, `login`, `remove`, `alias`, `disable`,
  `enable`, `swap`, `move`, `export`, `import`, `purge`), reading quota windows
  (`5h`, `7d` and `Claude/GPT`) via `agy usage --json` in a private temporary
  `HOME` with `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` (verified on Linux/WSL;
  macOS and Windows keyring/subprocess isolation are not yet verified on host)
  and updating `~/.gemini/antigravity-cli/antigravity-oauth-token` (plus the OS
  keyring entry when `agy` uses one). Bare `tycswap` commands stay Claude-only;
  `tycswap auto` (`autoswitch.agyEnabled` and `autoswitch.agyThreshold`), the
  interactive menu, `tycswap tui`, `tycswap web` and `tycswap app` manage and
  display Agy accounts alongside Claude and Codex. Quota is read on a copy of
  the login, also when its access token has expired, and never makes a
  dashboard wait. The menu now shows Claude's, Codex's and Agy's entries only
  on a box that has that provider: its CLI on the PATH, its login folder or a
  stored account.
- **Fixed:** `tycswap login` asks for the Mythos sign-ins on a box that has
  no Mythos login yet. It asked for none there and said "No login needs a
  sign-in", so the first one had to be named with `tycswap login N --lineage
  mythos`. `tycswap login --list` marks these logins "(offered)"; status, the
  dashboard and the tray still name a missing Mythos login only once the box
  has one.
- **Fixed:** A Mythos start on a box without a ready Mythos login no longer
  comes up on the default login's account at its limit while another account
  that runs Mythos has room. Such a start took the default login as it was,
  with no selection and no auto-switch tick, so the session answered with the
  limit until the next timer tick or a switch by hand. With auto-switch on it
  now says `No Mythos login is ready and the default login's Account-1 is at
  its limit; moving the default login to Account-5.` and the start selection
  moves the default login there before the launch: every session on the
  default login moves with it. The target is the best ranked enabled account
  that runs Mythos, is allocated it and has Mythos room, a start login while
  any is marked. Without such an account, or with auto-switch off, the start
  opens at the limit as before.

- **Fixed:** A Codex account whose usage requests fail (for example
  `http 401` after a plan change) is no longer shown with its last good
  reading as if it were current. `tycswap codex list` reads
  `http 401 · last seen 5h 0%  7d 100% · 22h ago`, `codex status` heads its
  windows with `Usage: http 401 · last seen 22h ago`, and their `--json`
  carries the error in `sentinel` beside the reading's `ageSeconds` on every
  read, not only on the one that made the request (`status --json` gains
  `sentinel`, `fetchedAt` and `ageSeconds`, and no longer calls the failure
  `no_credentials`). A Codex reading older than three minutes ends with its
  age (`· 4m ago`), as Claude rows do. The terminal dashboard and the tray
  keep drawing such a reading as before and add the failure beside its age,
  muted (`· 2m ago · http-429`); the web dashboard's chip names it
  (`refresh failed: http 401`). Claude rows get the same.
  A new Codex login ends the wait after a failed request: the next read of
  that account fetches at once instead of after the retry delay.
  `codex status` computes each window's remaining time when it is shown
  instead of printing the one saved with the reading.

- **Fixed:** `tycswap start -- claude --model Mythos` (also `--resume`) no
  longer fails with an unknown model: Claude Code has no Mythos alias, so a
  native Claude start now passes `--model mythos` in any letter case, a
  `[1m]` suffix kept, as Claude Mythos' model id. A resume of a session last
  on the Fable store that `--model`, `ANTHROPIC_MODEL` or a settings
  `env.ANTHROPIC_MODEL` puts on Mythos now starts where a new Mythos session
  does, with its start logins, limits, allocation question and refusals,
  instead of coming up on the Fable store first. With auto-switch off,
  `tycswap start --mythos --account N` for an account that is no start login
  now ends up on Account-N's Mythos login also while that is at its limit,
  and the start line says so. A start that opens on a Mythos login at its
  limit whose account is allocated away from Mythos now asks with the
  wording that says cached usage shows no remaining Mythos quota.
- **Fixed:** `tycswap start --mythos --account N` (also the terminal menu's
  Mythos login choice) on an account that is no start login now comes up on a
  start login, so the account's organization cannot leave Mythos out of the
  session's models. Its SessionStart hook then places it as before: with
  auto-switch on like any Mythos session, off back on Account-N's Mythos
  login. The dashboard's buttons now show the message the action returned
  ("Mythos login: Account-N (…). Moved 2 linked sessions.", "Switched to
  Account-N (…)") instead of "… done.".
- **Fixed:** A new or resumed Claude conversation on Mythos now opens while
  every Mythos login is at its quota limit. It starts on a start login, whose
  sessions can change model freely, and the start line says when quota
  returns. The question that offered Opus instead is gone.
- **Fixed:** The dashboard's Guide tab says what the README and
  `docs/reference.md` hold now: the daily commands, and the store, the
  environment and the exit codes.
- **Fixed:** The Windows tray no longer quits when it starts before the
  taskbar exists, as a start at logon can. It stays and adds its icon once
  the notification area is ready.
- The tray panel and menu list accounts in the dashboard's **Best** order,
  with the active Claude account first. Removed **Use for Fable** and **Use
  for Mythos** from the tray. The dashboard and CLI still offer both actions.
- **Fixed:** When a new or resumed Claude conversation cannot open on Mythos
  because its logins are at their quota limit, the launcher offers to open
  the same conversation with Opus. A shared login at its limit can also open
  an Opus or Fable conversation after an allocation exception is approved.
  The one-shot Mythos switch was removed from the dashboard and tray. It is
  still available in the terminal menu and CLI.
- **Fixed:** Resuming a Claude session that is still open in another terminal
  now moves the resumed copy to the login with room. The original terminal
  keeps running on its login. The dashboard shows the login for each copy
  and offers move actions on the resumed one.
- **Fixed:** with no account marked as a start login, a new Mythos session
  or a Mythos resume came up straight on the Mythos login with room, also
  when that account serves Mythos only by force (`tycswap models ID --force
  mythos`). Its organization leaves Mythos out, so the session ran Opus and
  was moved to the default login. On Linux and WSL a Mythos start now begins
  on an account whose model catalog offers Mythos, also one at its limit,
  and moves to the login with room once it is up (`Starting on start login
  Account-N, which is at its limit; auto-switch moves the session to a
  Mythos login with room once it is up.`). Marks set with `tycswap start
  --allow` still decide while any account carries one.
- **Fixed:** resuming a session with another model than Mythos (`claude
  --resume ID --model fable`) was refused with `no available Mythos login has
  quota for fable` when the Mythos login the session last ran on was at its
  limit, although a new Fable session would start. Such a resume now starts
  where a new session of its model does and says so (`Account-N's Mythos
  login, where this session last ran, is at its limit; resuming on the login
  a new Fable session gets.`). On Linux and WSL a refused Mythos resume
  named only that login's return; it now takes the default login's fallback
  where a new Mythos session would, and is otherwise refused with a new
  session's refusal, naming the first Mythos login back and any Mythos
  sign-in needed.
  A `/resume` or `/clear` inside a running session left the process's link
  with the earlier session, so tycswap placed the session by that one and a
  later resume started on a stale login; the link now passes to the session
  running in the process (`Session … took over the link of session …` in
  `tycswap.log`).
- **Fixed:** resuming a session was refused with `the session's recorded
  login is unavailable` once the account of the Mythos login it last ran on
  was disabled or removed, or that login was signed out, and nothing but a
  new session brought it back. The resume now starts where a new session of
  its model does, on Linux, WSL and Windows, and says so (`Account-N's Mythos
  login, where this session last ran, is unavailable; resuming on
  Account-M.`, or `… on the default login.` for a session that no longer
  runs Mythos); on Linux and WSL its SessionStart hook then places it as a
  new session instead of leaving it on a start login at its limit. A resume
  that names another account with `--account` while its recorded login is
  ready is refused as before.
- **Fixed:** the week kept for Fable and Mythos (`autoswitch.fableReserve`)
  chose the wrong account in two cases. The default login left an account
  over its share even when no Fable or Mythos login of that account could use
  what it keeps, so a Fable session waiting for that room stayed at its
  limit; such an account now keeps the default login. A new Opus session
  could start on a login over a bar before one below every bar; the bar tier
  now decides first, as in the scheduled check. The dashboard chip no longer
  promises a move, and one check reads each stored login once for its plan
  instead of up to three times. With `autoswitch.fableReserve` 0, `switch
  --strategy`, *Switch now* and *Next best* take the Fable store's account
  and one whose Mythos login is in use after the other reserved accounts
  (since v0.29.0; now documented).
- **Fixed:** resuming a Mythos session on Linux and WSL was refused with `no
  available Mythos login has quota` when the Mythos login the session last
  ran on was at its limit, although another Mythos login had room. The resume
  now starts where a new Mythos session does and says so (`Account-N's Mythos
  login, where this session last ran, is at its limit; resuming on
  Account-M.`); it is still refused, naming that login's return, when no
  Mythos login has room.
- **Fixed:** the interactive menu's guided export of one account or with
  `--full` and its import that replaces accounts ran a command the parser
  refused, and the help of `remove`, `disable`, `enable`, `export` and
  `import` was a usage error; every guided command and help is now checked
  against the parser. **All commands…** runs a command as its guided entry
  does (the question, the pause, the failure line), and its force entry
  opens the force screen that shows the whole forced set. A command that
  asks its own question (`remove`, `purge`, the sign-in walk) is no longer
  asked about first, and `codex remove`, `codex purge` and a switch onto an
  API key get the `--yes` that answers theirs. *Check once now* and the dry
  run say "no switch needed" or "blocked" instead of failing. Questions are
  short with the account first, the address and what happens on the line
  above, so 80 columns no longer cut off the verb. The header shows usage as
  of now with its age, and "usage not known" for a reading older than an
  hour; names when the limiting windows renew, or no time; names the same
  sign-in command as `list`; shows no update on a checkout build and the new
  version after an upgrade; takes no store lock and writes nothing (it
  rewrote `sequence.json` and `statusline.json` to fill in organization
  fields); reads no Keychain item per account on macOS; and shows an
  unreadable roster as an error instead of "No account yet". A session
  started from the menu gets the session store the process was started with.
  Every list ends with Back, Enter works after a killed full-screen view,
  the sign-in line only precedes a browser sign-in, and the command echo
  drops control characters from stored addresses.
- Each account that runs Fable or Mythos keeps part of its week for them:
  `autoswitch.fableReserve` (50 by default, 0 turns it off) of the room left
  in its Fable or Mythos window. Other models fill such an account's week only
  up to that point; the default login prefers accounts that keep nothing,
  takes an account over its share last, moves off one with the `reserved`
  trigger and the numbers in the event, and otherwise stays and says why. A
  Fable or Mythos session on the default login is not moved by it, and an
  explicit allocation still wins. `list`, `status` and `auto status` (text and
  JSON, `opusShare`), the dashboard, the tray and the terminal dashboard show
  what each account keeps and mark one `over Opus share`; the switch by
  strategy and an idle Opus start rank the same way. The dashboard's
  start-login toggle and model editor are removed (`tycswap start
  --allow|--disallow` and `tycswap models ID SET` remain).
- **Fixed:** `tycswap models ID --force` now says what it did: one line per
  family it forces and per force it removed, and when that takes the Fable
  store's account off Fable or leaves a selected Mythos login unverifiable, a
  line saying so (`--json` the same as data). The set named is still the set
  forced, so `--force mythos` on an account forced to Fable, an earlier
  `fable --allow` included, removes that force; every hint that names
  `--force` now names the account's whole set (`tycswap models 3 --force
  mythos,fable`) instead of dropping the other force. A Mythos start that falls
  back to the default login no longer runs on the Fable store when started
  from a Fable session, and no longer trusts an account that only
  `~/.claude.json` or the last install names. A disabled account's dead default
  login is no longer asked for a sign-in, and a login that reads `sign in
  again` but is not asked for names `tycswap login N --lineage
  default|fable|mythos`, the command that signs it in. A renewal on a store
  whose roster disappeared says the account is not stored instead of crashing,
  and a login of another lineage that cannot be read refuses the sign-in again.
  The dashboard, tray and TUI refreshes no longer read a forced account's or a
  Fable-less account's stored credential (on macOS one `security` process per
  account per refresh). Messages that named the removed Mythos mark name the
  model catalog or a force, and a sign-in whose terminal cannot open or that
  the tray takes over names `tycswap login`.
- The interactive menu has a status header (the default login, the Fable
  store and the Mythos login with their usage or when they come back, logins
  to sign in, an update waiting; read from the cache, never the network) and
  the sections Accounts and usage, Switch account, Start a session, Sign in,
  Add account, Manage an account, Sessions, Auto-switch, Import / export,
  Dashboards, Update and version and All commands, which give every command
  and option a guided path. Every change asks Cancel / Continue, output stays
  until Enter, a failed command shows its exit code, an entry that does not
  apply on the platform says why, account rows show `list`'s markers, a store
  without accounts offers Add account… in place, the force entry shows and
  replaces the whole forced set, and `tycswap menu SECTION` opens any section.
- The model catalog alone says which accounts run Mythos and Fable (without a
  known catalog the plan still decides Fable), and `tycswap models ID --force
  mythos|fable|mythos,fable|none` is the one override. `tycswap mythos` and
  `tycswap fable --allow|--disallow|--list` are removed and say what replaces
  them, the dashboard's and the menu's Allow/Disallow entries are gone, `tycswap
  cvp` shows Mythos and Fable with what decided, disabled accounts' catalogs
  are checked too, and `tycswap enable` checks the account at once. Upgrade
  note: an account taken off Mythos or Fable by hand runs it again where its
  catalog offers it (keep a model off with `tycswap models ID SET`); an earlier
  `--allow` is now a force and keeps the account on, a Pro plan's or one whose
  catalog lists no such model included (`--force none` clears it).
- `tycswap login` signs in, one after another, every login that needs a
  browser sign-in: a dead default login, a Fable login, a Mythos login. It
  says first what is needed, fills the browser form with each account's
  address, offers a failed sign-in again and sums up what is still missing;
  `login N` asks one account, `--lineage` one login (also a healthy one), and
  `login --list [--json]` shows each account's three logins. Every hint now
  names `tycswap login N` (`tycswap login` for several), list JSON and the
  dashboard's rows carry `logins`, a Mythos login never signed in reads `no
  Mythos login` instead of `sign in again`, and nothing asks for a Mythos login
  on a box that has none. The dashboard and the tray offer **Sign in…**, which
  opens a terminal running `tycswap login N`. A Mythos start whose Mythos
  logins have no room starts on the default login when its account runs Mythos
  with room, and otherwise names the accounts whose Mythos sign-in is missing.
  `fable --login` is `login --lineage fable` and asks only once some account
  has a Fable login.
- **Fixed:** The model catalog check keeps a known answer until another answer replaces it: an account whose live login an idle session holds with an expired token no longer loses its grant after two days, which took its Mythos away and deleted the selected Mythos login, and a selected Mythos login stays while no answer is known (`cache/cvp.json` removed or not filled yet). Each round now checks every account that is due, one after the other, and stops at the first one the network does not answer, so a Mythos `tycswap start` after an upgrade or an `add` no longer moves the shared login to the one account that had an answer. An empty model list is no answer and a badge other than `CVP:` no grant; a live credential that is not the slot's lineage is not asked under the slot's account; a refresh answered `invalid_grant` marks the login dead instead of being sent again every hour; `tycswap remove` drops the account's answer. `tycswap cvp` and `tycswap fable --list` without any account print an empty list instead of crashing, and `tycswap cvp` shows each answer's age and the last failed check. The check runs after the Codex tick with the round's context, and `add` waits five seconds for another check and says when it skipped.

- **Fixed:** An Opus start on a default login that is allocated away from
  Opus and not idle (other sessions use it, or start cannot tell) no longer
  says `Could not select a start login: idle Opus start eligibility changed;
  continuing with the current login.` on the terminal and in `tycswap.log`:
  nothing had changed. It stays on that login and asks the allocation
  question as before. The line remains for a login that stops being idle
  while the start prepares the switch.
- An account whose model catalog offers Mythos now runs Mythos without a
  mark, and a known catalog decides whether an account runs Fable, over its
  plan. tycswap asks the model catalog Claude Code reads (the models an
  account is offered and its Cyber Verification Program grant, `CVP: Defense
  Access`) for each account once a day, one per round of the scheduled tick,
  `tycswap auto` or the dashboard's engine, and right after `tycswap add`.
  `tycswap cvp` lists each account's grant and offered models and `tycswap
  cvp --check [ID]` checks now; `list` shows `(CVP: <tier>)`, list JSON
  `cvp`, `offered`, `mythosBy`, `fableCapable` and `fableBy`, `list` also
  `(Fable)`, the dashboard `CVP` and `runs Fable` chips and the tray the
  same tags. `tycswap mythos --allow` and `--disallow` still decide
  (`--disallow` now writes an explicit no), and the new `--auto ID` hands the
  decision back to the catalog (DESIGN A136).
- **Fixed:** `tycswap app` wrote its dashboard address with the one-time
  launch token at every start, so a systemd user service left a usable token
  in the journal until the dashboard was first opened. Off a terminal the
  line now carries the address alone and names `tycswap web --reuse`
  (DESIGN A135).
- **Fixed:** A start without `--model` whose model reads as Opus (a settings
  `model` of `opus`, `ANTHROPIC_MODEL`) now moves an idle default login off an
  account allocated to other models like `--model opus` does, instead of
  asking the allocation question.
- **Fixed:** An explicit Opus start can move an idle default login off an
  account allocated to other models onto an eligible start login with verified
  Opus room. Other sessions and pending starts prevent the move; allocation
  exceptions still require approval, and account marks and model lists stay intact.
- **Fixed:** A session start that waited or asked left no trace:
  `tycswap start` and its SessionStart hook wrote what they decided only to
  the terminal that started the session. Each start now writes one line to
  `tycswap.log` before it launches or gives up, with the session's id where
  known, its model family, the login it came up on and why, whether it asked
  the allocation question and the answer, and how long it took; the hook
  writes one line with how long it waited for other starts, for its tick and
  for placing the session. The allocation question is logged when it is put,
  and a start or hook ended by Ctrl-C, `SIGTERM` or `SIGHUP` while it waits
  (a closed window, Claude Code's hook timeout) writes its line with the
  waits so far (DESIGN A132).
- **Fixed:** When no Claude Code ran on the active account and its token
  had expired, `list`, `status`, the tick or the dashboard sent its refresh
  before taking the locks and then waited for them to store the refreshed
  login, however long that took; a Claude Code that started meanwhile, or a
  login that changed, made them drop it with its refresh token spent, and
  Ctrl-C cut it off. The refresh is now sent only while the store lock and
  Claude Code's credential, config and storage-write locks are held, after
  the login is read again under them, and the refreshed login is stored
  before they are released: first in Claude Code's credential store, then in
  the account's slot. A busy lock skips the refresh for that pass, and the
  account shows `token expired` with `refresh skipped: …`. Ctrl-C, `SIGTERM`
  and `SIGHUP` now wait until a refresh in flight has stored its login, at
  most its 35 s bound, before they end a command as before (DESIGN A129).
- **Fixed:** `tycswap add --slot` and `add-token --slot` onto the account
  the Fable store runs on, and `remove` of that account, no longer turn the
  store off and then refuse because a session runs on an account they would
  delete: they refuse first and change nothing. An `add --slot` that moves
  an account from another slot onto an occupied one, refused because a
  session runs on the account it moves, no longer deletes the account it was
  to overwrite first. The log again records `Emptied the Fable store by
  hand` when one of these commands empties the store (DESIGN A130).
- **Fixed:** `tycswap add --slot` (and `add-token --slot`) onto the
  account the Fable store runs on no longer turns that store off when the
  add is then refused, for example because Claude Code cleared the live
  login's tokens while the overwrite question was open: the Fable store is
  emptied only once nothing refuses the add. A refreshed login the active
  account already received is no longer dropped, with its refresh token
  spent, when another tycswap holds the store lock longer than 53 s (a
  session profile's login refresh could): it is stored once the lock is
  free, and the log warns `Still waiting to store the refreshed login of
  account N` each time the lock's timeout passes meanwhile (DESIGN A129,
  A130).
- **Fixed:** Six follow-ups to the recent fixes. The dashboard now shows the
  warning that no start login has a Mythos login of its own, which `status`
  and `list` already showed. `tycswap add` of a live login whose tokens
  Claude Code cleared now refuses before it asks anything, instead of first
  turning off the Fable store of the account in the slot. A refreshed login
  the active account already received now waits up to 53 s for the store
  lock instead of 35 s, as long as a refresh of the Fable store's login can
  hold it, so it is no longer dropped with its refresh token spent. Tests
  now hold that no caller puts a deadline of its own on a guarded refresh.
  The default login no longer lands on an account whose Mythos login a
  session started on while the tick was choosing: the ranks are read again
  right before the switch. A release no longer splits into a published one
  without the macOS builds and a second draft that holds them (DESIGN A121,
  A126, A129, A130, A131).
- **Fixed:** With no session on the default login, auto-switch could move
  the default login back and forth between two accounts every few minutes
  (trigger `reserved`): the Fable store's account and an account whose
  Mythos login a session uses, or two accounts whose Mythos logins are in
  use. The default login now leaves such an account only for one of a lower
  rank that is below every bar: an account whose Mythos login is in use
  comes last, the Fable store's account before it, and two accounts of the
  same rank are no target for each other (DESIGN A131).
- **Fixed:** Follow-ups to the five fixes above. `tycswap import` no longer refuses a whole archive because one account's login carries no tokens: that entry is skipped with a warning naming the account and the others are imported, and `tycswap export` exports the active account's stored login instead of a live login Claude Code cleared, and says so. The active login's own token refresh, while no Claude Code runs, is logged like the others, and a refreshed login it already received waits up to 35 s for the store lock instead of being dropped after 10 s. A refresh's `Refreshing the token of …` line is written once the request went out, so an offline box no longer writes one per attempt. `tycswap start` says it may switch or hold the shared login instead of announcing a switch that may not happen, and an account that is no OAuth login no longer keeps the warning about start logins without a Mythos login of their own standing. The temporary-file sweep does nothing for an empty directory name instead of sweeping the current directory, and a Fable store login without tokens is no longer stashed (DESIGN A126, A128, A129, A130).
- **Fixed:** A start on Linux and WSL now says when it switches or holds the default login or the Fable store because no start login has a Mythos login of its own any more. Until now a start login that lost its Mythos login (signed out, its account disabled or unmarked for Mythos) silently brought back the old selection, and every session on the shared login ran on the account it was switched to, one at its limit included. While a start login carries the Mythos mark or holds a Mythos login, the start now prints `tycswap start: Account-9 is no start login; no start login has a Mythos login of its own, so this start switches the default login for every session on it. Give Account-8 one with tycswap add --login --lineage mythos --slot 8.` before its selection, naming `tycswap enable` or `tycswap mythos --allow` first where those are missing, and `tycswap status`, `tycswap list`, their `--json` (`ownStartLoginWarning`) and the dashboard carry the same warning while it holds (DESIGN A126).
- **Fixed:** When Claude Code had cleared the live login's tokens after a rejected refresh, a switch away replaced the account's stored login with that empty one (the previous one stayed in `.prev`), so switching back installed a login that could not work, and `tycswap add` stored it too. A switch now keeps the stored login and warns, `add` asks you to sign in again first, and `import` refuses such a login.
- **Fixed:** A token refresh that had sent its request no longer gives up on the reply after 5 seconds. A slow reply was dropped after the server had already replaced the account's refresh token, so the account later showed `re-login needed` for no visible reason. tycswap now waits up to 30 seconds for the reply, as Claude Code does, while a request that cannot be sent still ends after 5 seconds. Every refresh of a stored login is logged, and one that got no reply is logged as a warning that a later `re-login needed` comes from it.
- **Fixed:** Temporary files that a killed tycswap process left in the backup store are removed. A write goes through a `.atomic-*.tmp` file beside its target and renames it into place; a process killed in between, such as a status line Claude Code timed out, left that file behind for good, mode 0600, a copy of a state or config file. Every scheduled auto-switch round, on or off, now removes such files older than an hour anywhere in the backup store, following no symbolic link inside it, and logs `Removed N stale temporary files` when it removed any (DESIGN A128).
- **Fixed:** `tycswap.log` no longer fills with the warning `live config names slot X (…) but the live credential is slot Y's (…); using Y. A running Claude Code may have rewritten ~/.claude.json` while a session runs on an account's own Mythos login. Such a session writes its account into the shared `~/.claude.json`, and every auto-switch tick, status line and hook logged the line again, about 100 times in half an hour with one Mythos session open. tycswap takes the right account from the credential in every case, so the line asks nothing of you: it is now logged at DEBUG always, as it already was for the Fable store's account (DESIGN A127).
- **Fixed:** A start on Linux and WSL no longer switches or holds the default login or the Fable store when a start login has a Mythos login of its own. Until now a start whose shared login sat on an account that is no start login switched that login to one, one at its limit included, and a start on a start login at its limit held it there: every session on that login ran on that account meanwhile and answered with its limit. 0.25.1 ended this for a Fable start only while the default login sat on a start login with room. Such a start now comes up on the start login's own Mythos login (`tycswap start: Account-9 is no start login; starting on start login Account-8's Mythos login.`), for a session of any model, fresh, resumed or in print mode, and its SessionStart hook moves it to the default login, the Fable store or a Mythos login. A session that came up this way leaves the Mythos login at its hook also when its destination is at a limit, and one auto-switch tick then moves that login on. With no start login's Mythos login ready, with `--account`, and on Windows and macOS a start selects as before (DESIGN A125).
- **Fixed:** On Linux and WSL the first Mythos or Fable start after a login's token had expired sent its first message from the login it came up on, a start login at its limit or the default login, and got that login's limit. Claude Code refreshes the token as it comes up and holds the login's refresh lock meanwhile, so the SessionStart hook's move was deferred (`move deferred by hook: source login is refreshing`) until the first status-line report, and a print-mode session was not moved at all. The hook now waits for the refresh, at most 9 s, and then moves the session, before its first request.
- **Fixed:** A Fable start on Linux and WSL no longer moves the Fable store. While the store's account was no start login, each start switched the store to a start login, one at its Fable limit included, and held it there until the session was up: every Fable session on the store ran on that account meanwhile and could answer `You've hit your Fable limit`, and a start that took longer than the 30 s hold came up without Fable. A session with a link of its own now takes a login that already sits on a start login with room: the store itself, or else the default login, where it only comes up (`Fable store: Account-N is no start login; starting on the default login.`) and nothing is switched or held; its SessionStart hook moves it to the Fable store. With neither on a start login with room the store is switched as before. The hook now places a session by the model family `start` read when Claude Code names no model, as in print mode: a print-mode Mythos or Fable session no longer stays on the login it came up on. `--account` and a start without a link switch the store as before.
- Every merge to main that adds an entry to `CHANGELOG.md` is released, and nobody names a version any more: the release's notes are the entries the newest tag lacks, and its version is that tag's with the patch number raised when every one of them starts with `**Fixed:**`, else the minor number (after v0.24.1, v0.24.2 or v0.25.0). Entries go at the top of `## Since v0.24.1`, which is never renamed; `## Unreleased` is gone, and the pull request check (`make release-check`) prints what the merge will release or refuses, saying where the entry goes. When merges are released out of order, one release carries all their entries. A release no longer waits about 15 minutes for a Mac runner that does not come: the `macos` check runs in its own workflow, and a release waits for it only while it runs; a macOS job that ran and failed still holds the release.

## v0.24.1

- **Fixed:** A Mythos start on Linux and WSL, fresh or a resume, begins on a start login again, even one at its limit while another Mythos login has room, and its SessionStart hook moves it on: a resume to its recorded login while that has room, else to the selected Mythos login with room. Since 0.20.0 it linked straight to the selected login, or for a resume to its recorded one, whose organization's managed settings can leave out Mythos, so the session came up as Opus. A print-mode session, which draws no status line, now leaves the start login too. The start says `Starting on start login Account-N, which is at its limit; auto-switch moves the session to a Mythos login with room once it is up.`; `--account` of a start login at its limit, and with start logins marked a resume whose recorded login is at its limit, are no longer refused while another login has room.

## v0.24.0

- Releases publish themselves: a merge to main whose `CHANGELOG.md` names a new version (`## vX.Y.Z`) is tagged on its merge commit once CI passed there, and published with that section as its notes. A release appears with its Linux and Windows binaries and `SHA256SUMS`; the macOS binaries follow when a Mac runner has built them, and `SHA256SUMS` then lists them too, every earlier line unchanged. A pull request's check (`make release-check` locally) refuses a version that is not greater than every tag, repeats one, has no entries, is not `vMAJOR.MINOR.PATCH` or comes with a second new version, and any change to a section main already has. The entries written before this release keep their words under `## v0.23.3 and earlier`.
- **Fixed:** a release binary on macOS was offered a release whose macOS build was not attached yet: the update notice, the dashboard's Updates card and the tray announced it, and `tycswap upgrade` then failed with `SHA256SUMS has no line for tycswap_<version>_darwin_<arch>; refusing to install an unverifiable build` (exit 1). A newer release now counts for a release binary only once its `SHA256SUMS` lists this machine's build: until then nothing announces it, and `tycswap upgrade` prints `tycswap 0.23.3 is the latest version for this machine: tycswap 0.24.0 is released, but its build for this machine (tycswap_v0.24.0_darwin_arm64) is not published yet. Try again later.` and exits 0. Builds from source (`go install`, a checkout) are told about the release as before.
- CI and Release jobs that GitHub cancelled because no runner took them (cancelled before their first step, as macOS jobs were for hours on 2026-11-25) are rerun by the Retry workflow until they run; a job that ran and failed is left to a person.

## v0.23.3 and earlier

- **Fixed:** Moving a session to the Fable store no longer waits for tycswap's own store lock while an account belongs to a former session profile or a session group. Since 0.20.0 the decision waited about 10 seconds for each such account, twice, with the store lock held, so other tycswap commands waited too: `tycswap use fable` and the dashboard's move to the Fable store then failed with `timed out preparing the session move`, and the tick, the status line and the allocation answer moved the session about a minute late. The move is now decided at once (one tick placement on a test fixture: 60 s before, 0.1 s after), on the owned accounts' credentials; the empty credential it read before changed no placement. A tycswap process that asks for a lock it already holds now gets the refusal at once instead of waiting for itself.
- The dashboard service reads what no running session owns once per state build: the Fable store's start check, the Mythos selection and each login's verified owner are no longer read again for every linked session and destination, and the Auto tab is computed once. A build costs the same with 12 linked sessions as with one; on a test fixture with 12 it took a tenth of the time.
- `tycswap recovery` without `record` no longer has its own removal line: nothing called it, and it is an unrecognized argument like any unknown command (exit 2). `recovery record`, the hook a former group session may still run, still prints the line and exits 0.
- The dashboard service, the scheduled tick, `status` and `list` read each profile's `.claude.json` and scan its running sessions once per operation instead of once per account and question, and take the account out of a `.claude.json` without decoding the rest of it. With four large session profiles a dashboard state build took about 3.8 CPU-seconds every 5 seconds and a tick 13 to 17.
- A Fable session no longer starts on, or stays on, a Fable store whose logins are all at their limit while the default login's account has Fable room: `tycswap start`, the status line and the scheduled tick put it on the default login, the start notice says why and names the login that comes back first, and the session returns once a Fable login has room.
- `tycswap status`, `tycswap list`, that start notice and one `tycswap.log` warning name the accounts that have Fable room but no Fable login, with `tycswap fable --login`, which signs them in.
- `tycswap fable --login` signs in for Fable every account that runs Fable and has no usable Fable login, one after another: it names each account and waits for Enter, `s` skips and `q` stops, then lists what was signed in, skipped and failed with the reason, and a second run asks only for the rest. The menu's **Sign in for Fable** offers it first when two or more accounts lack a Fable login.
- The accounts that run Fable but have no usable Fable login are named before the Fable pool runs dry, not only once it has: `tycswap status` and `tycswap list` print `Accounts 1 and 4 need a Fable sign-in: tycswap fable --login` where no other Fable hint stands (JSON `fable.withoutLogin`, `fableWithoutLogin`), a Fable start prints it once, and the dashboard shows a header chip, a notice above the accounts and a `no Fable login` chip on each such row.
- Dashboard: status chips in the header (`at limit`, a Fable sign-in) are readable in the light theme. The header is dark in both themes, and its warning and limit chips used the light theme's dark text colours.

- Dashboard tabs and the Guide follow the browser’s font size. Account addresses, usage limits and reset times, and session logins stay readable on narrow screens. Process IDs and slot numbers stay on one line, and action labels wrap between words.
- **Sessions…** in the local and remote tray opens the dashboard’s Sessions tab. Move an individual session there.
- The dashboard fits account details beside the header controls or wraps them below. Account addresses, usage bars, limits and reset times stay visible on narrow screens and with larger browser fonts. The Mythos row separates quota and session details with middle dots.
- The terminal **Sessions…** picker shows the dashboard’s session titles and short IDs so you can tell sessions in the same folder apart.
- The terminal account menu labels its Mythos sign-in actions **Sign in for Mythos…** and **Sign in again for Mythos…**.
- On Linux and WSL, `statusline.json` gains `logins`, which names the account each login directory (the default login, the Fable store, each Mythos login) holds now, so a status line can show the session's own account instead of the one `~/.claude.json` names for every session.

- The selected Mythos login now shows which quota windows are full and when all of them reset in the CLI, dashboard and tray. A refused Mythos start names the eligible login with the earliest known return.
- Manual Mythos selections log the account number and actor once per change. Dashboard session moves record their source.
- When start logins are marked, saving a new account shows the command to include it in future starts.

- Mythos starts and linked-session rotation now count the account's Fable window when it reports no Mythos-named window. This keeps both explicit and queued starts off logins with known spent quota. The dashboard and tray now receive the Mythos login summary and show the window that counts.
- `tycswap start --next show` prints `mythos` or `none` without consuming the queued start.

- Select a ready Mythos login with `tycswap switch --store mythos N` or **Use for Mythos** in the menu, dashboard or tray. The login summary shows the counted windows and linked session count. The Sessions controls show each linked session’s login and verified account number and offer moves to other logins. Committed moves and changes in the reason a move is deferred appear in `tycswap.log`. The dashboard can edit a Claude account’s preferred models.
- **Set next start** requests Mythos for one bare Claude start. The terminal menu can also start a Mythos session immediately.

- Managed native Claude sessions on Linux and WSL can follow model changes across logins or move individually with `tycswap use <mythos|fable|default> [--session ID]`. The status line shows the pending model command and the tick can move Mythos sessions off a login at its limit.

- Disabling an idle selected account now moves the login to an eligible replacement. If none is available, tycswap saves the grant and clears the selection. A running client keeps its current login.
- The command picker supports dashboard modes, status checks from a file, and selecting an enrolled Fable login for a new session while its store is idle.
- The command menu now offers model allocations and independent sign-ins. A saved independent session keeps its credential identity across long breaks. The dashboard shows its login.
- Startup and scheduled placement honor model allocations and known model limits. A dedicated Fable launch selects only its own login. Opus can use an earlier binding reset when every known default session is running Opus.

- **Added:** An existing account can enroll an independent Mythos sign-in on Linux, WSL and Windows. New Mythos sessions select one of these logins. An explicit model allocation can require a one-time decision before launch.
- **Changed:** New Opus starts that already need to select a login on an idle profile prefer accounts with spent premium quota. Disabled accounts require re-enabling before a managed start or manual switch.

- **Fixed:** `tycswap start` panicked (nil pointer dereference) before launching anything while start logins were marked and auto-switch was on, whenever a Fable login file could not be decoded: its store snapshots, which log nothing, handed a nil logger to the Fable logins' credential store, which warned on it. A nil logger now writes nothing; the file is still logged by each read that meets it (twice per `start` or `start --check` run), and the account counts as one without a usable Fable login, so a Fable session starts on the default login with `no start login has a Fable login; starting on the default login.` (DESIGN A105, A108).
- **Fixed:** while the Fable store was usable, a Fable session running on the default login (after `/model Fable`, or resumed without its model) made the default login count the Fable window, so auto-switch moved the login the Opus sessions run on to the accounts that still had Fable room, `at-limit`, and burned their windows. While the Fable store is usable, the default login no longer follows a Fable session, whatever store it runs on: it counts nothing for it, and the Fable reservation and Mythos rules are as before. The Auto tab and the tray name such sessions in their counting caption (`1 Fable session on the default login not followed (start --check names it)`), and `auto.counting` carries their number as `fableOnDefault`. With the Fable store off, unusable or without Fable logins, such a session is followed as before (DESIGN A108).
- **Added:** `tycswap start --check` reads Claude Code's status-line JSON and reports a model on the wrong credential store. It identifies the model family, the active store and, when applicable, the missing start login (DESIGN A108).
- **Added:** `tycswap mythos --allow ID | --disallow ID | --list` marks the accounts that may run Claude Mythos, which nothing tycswap reads tells apart. The mark is the roster key `mythos` (only `true` counts), carried across a re-add and a forced import like the start login's; `list` shows `(Mythos)`, list JSON and the dashboard's rows `mythos: true` when marked, the dashboard a `Mythos` chip with **Allow for Mythos** / **Disallow for Mythos** (`POST /api/accounts/claude:ID/mythos/allow|disallow`), and the tray `Mythos` in the row's tag (DESIGN A106).
- **Fixed:** a Claude Mythos session was recorded as no model, so auto-switch moved the shared login to any account with room, and Mythos requests then failed with `There's an issue with the selected model` on an account without Mythos; a session that changed from Fable to Mythos stayed recorded as Fable for up to a day. `mythos` is now a model family, and while a default-store session runs Mythos the scheduled tick keeps the login on the marked accounts: an unmarked account is no target (`no-compatible-model-target`), an unmarked live account hands over at once to a marked one below every bar (`model-missing`), and the Fable reservation's hand-over takes marked accounts only. Mythos restricts only while it can be served: with no account marked, or every marked one over its bars (and the live one, if marked, at its hard limit), nothing is restricted and the `poll` event names `Mythos` in `unservable`, so the other sessions keep running. `switch --strategy best` and the dashboard's *Next best* rank the same way, and the Auto tab's caption says it: `live Mythos session: only accounts 2, 5`, `Mythos not served: marked accounts 2, 5 have no room` or `Mythos not served: no account marked` (DESIGN A106).
- **Changed:** `tycswap start` starts a Mythos session on an account marked for Mythos (ranked as start ranks, a start hold at a limit included), not on a start login; with no account marked it selects as before after one notice line. While a Mythos session runs, every other session's start logins are the marked ones too. A Mythos session's child gets `TYCSWAP_START_FAMILY=mythos` (any other child loses an inherited one), and `start --started` records that family for the hook's `session_id` before its tick, so the session counts before its first status line (DESIGN A106).
- **Added:** `tycswap fable --allow ID | --disallow ID | --list [--json]` marks the accounts that run Fable although their plan does not say so, as an organization's login with an empty plan field: `--allow` writes `fableContinue: true` into the roster record, `--disallow` removes it so the plan decides again, `--list` names per account whether it runs Fable, by plan or mark, and whether it holds a Fable login. Before, nothing but a hand edit of `sequence.json` wrote the key the Fable sign-in, the Fable store and the default login's reservation already read. A Pro or Free plan and an API-key account cannot be marked. The mark stays with its account across a re-add, a slot change and a forced import, as `startLogin` does (DESIGN A107).
- **Changed:** `add --login --lineage fable` of an account whose plan names no Fable says how to go on: `Account-N's plan does not offer Fable. If it runs Fable, mark it first: tycswap fable --allow N`. With `--slot N` the refusal now comes before the browser opens, not after the sign-in, and so does the refusal of an API-key account in that slot; a Pro or Free plan keeps the first sentence alone (DESIGN A107).
- **Added:** the `tycswap` menu signs in for Fable: *Add account* offers the Fable sign-in and asks for the account, those that run Fable without a Fable login first, and a Claude account's own menu offers *Sign in for Fable…* and, where it changes the answer, *Allow Fable* (the plan says nothing) or *Disallow Fable* (a mark decides), each asking first. None of them on macOS, which has no Fable store (DESIGN A107).

- **Fixed:** with auto-switch off, a login Claude Code rotated in the Fable store was never stored back as the account's Fable login: only the Fable tick did that, and it runs while auto-switch is on. The stored copy stayed the rotated-away token until the next switch of the Fable store, so a backup of `credentials-fable/` taken meanwhile carried a dead Fable login. A real `auto --once` now stores it with auto-switch off too, as every read does for the default login; the run prints what it printed, writes no Fable state, and does nothing on a box without a Fable login (DESIGN A102).
- **Fixed:** `add --slot N`, `add --login --slot N` and `add-token --slot N` of the account already in slot N, the renewal tycswap's own hints recommend, deleted that account's Fable login and its `.prev`, so it had to be signed in a second time again. Its Fable login now stays byte for byte; only a slot that changes account drops the old one's (DESIGN A101).
- **Fixed:** a stored Fable login whose credential names no plan (`subscriptionType` absent or null) was listed in the Fable pool and refused by every switch with `Account-N's plan offers no Fable`. Whether an account's plan offers Fable is now read from the roster and its default login everywhere: the sign-in, the pool and `switch --store fable` give one answer (DESIGN A100, A101).
- **Fixed:** a switch of the Fable store (by hand, by the Fable tick, or `--empty`) that waited for the store lock while a `swap`, `move` or `add --slot` committed wrote the outgoing login under the slot number it had read before the wait, into another account's Fable login. Under the lock it now reads the roster again: the outgoing login goes to its account's new number, and a target whose slot changed hands is refused with `Account-N changed while the switch waited for the store lock; nothing switched. Retry the command.` (DESIGN A100).
- **Fixed:** a switch of the Fable store, `--empty` and the emptying before `remove` put the outgoing account's own login in the unclaimed stash and left its Fable login on the refresh token Claude Code had just rotated away, whenever the rotation landed while the switch waited for Claude Code's lock or the profile endpoint did not answer for a login rotated since the last harvest; the next switch back installed a dead login. A switch by hand onto the account the store was on installed that dead predecessor over the working login. A login nothing else names is now taken for the account tycswap last installed in the Fable store (its chain record, while the roster still holds that account in that slot): it goes into that account's Fable login with `.prev` kept and a copy in the unclaimed stash, and a switch onto that account answers `already-active`. `--empty` removes the Fable chain record with the login (DESIGN A100).
- **Fixed:** `remove N`, and an `add --slot N` that puts another account in slot N, removed the account and left the Fable store on its login when Claude Code had rotated that login since the last harvest and the profile endpoint did not answer: Fable sessions kept starting on a removed account until a switch by hand. The store is now emptied first whenever its login is the account's last install too (DESIGN A101).
- **Fixed:** `move`, `swap` and an `add --slot` that moves the Fable store's account left the Fable chain record on the old number when the store's login was rotated and not yet attributed, so the store's login then had no account at all and the next switch only stashed it. The record now moves with the account in that case too (DESIGN A100, A101).
- **Fixed:** with the Fable store's login rotated and not yet attributed, a Fable target freshen or the keep-alive could refresh that account's stored Fable login, whose refresh token Claude Code had rotated away, get `invalid_grant` and quarantine the account while its working login was live in the store. The guarded refresh now declines the account the store is on by its last install too (DESIGN A100).
- **Fixed:** while some account has a Fable login, `tycswap switch N` answered `Already on Account-N` and switched nothing when a Fable session had written N into `~/.claude.json` while the default login was another account's, rotated and not yet attributed. It now switches (that account's login backed up first, as above); `switch` to that other account repairs the config. Without a Fable login the answer is as before (DESIGN A100).
- **Fixed:** in the same state, bare `tycswap switch` answered `Already on Account-N` for the Fable session's account N and switched nothing, and `switch --strategy next-available` and `best` counted from N, not from the account whose default login was live. Both now take the current account `switch N` takes; without a Fable login their result is as before (DESIGN A100).
- **Fixed:** `add --login --lineage fable` of the account the Fable store is on, when the store's login was rotated and not yet attributed, only stored the new sign-in, and the next switch then backed the store's older login up over it. The new sign-in now replaces the store's login too, as for an attributed one, after a copy of the replaced login goes to the unclaimed stash (DESIGN A101).
- **Fixed:** while some account has a Fable login, a default switch (by hand or by the tick) could write the default login into the slot of the Fable session's account: a Fable session writes its account into `~/.claude.json`, and when the default login had been rotated since the last harvest and the profile endpoint did not answer, the switch backed it up into the slot the config named, replacing that account's default login and leaving the real account on a rotated-away token. Such a login is now backed up into the default store's last install, the roster's active account, with a copy in the unclaimed stash, or, when the roster names no active OAuth account, only stashed. A box without a Fable login switches exactly as before (DESIGN A100).
- **Fixed:** an `add --slot N` that failed after its Fable step (a live session on the account it moves or displaces stops it) had already moved or deleted the Fable login while the roster kept the account where it was; retrying a move then deleted the moved login. A displaced account's Fable login now goes only once its default files are gone, and a moved one moves once the roster is written (DESIGN A101).
- **Fixed:** `add --login --lineage fable` refused because the account left the roster while the sign-in was stored (`Account-N changed while the sign-in was stored; nothing stored.`) left empty `fable/` and `credentials-fable/` directories on a box without a Fable login. They are now created only once that check passed (DESIGN A100, A101).
- **Fixed:** the Fable store read usable while its live login was quarantined as `identity-conflict` (a refresh showed another account's login), so `tycswap start` kept sending Fable sessions onto it while the account's row said to sign in again. A quarantine entry of any reason that names the live login now makes the store unusable, with `Account-N's Fable login: sign in again` (DESIGN A100).
- **Fixed:** the Guide's *Something looks wrong* said to run the command in the tooltip of *Fable login: sign in again*, but the header's chip of that name has the reason as its tooltip; only the chip in the account's row has the command. The Guide now says so.
- **Fixed:** `tycswap switch --store fable --empty` on a Fable store that held no login, or on a box without a Fable login, said `The Fable store is off now; …` as if it had turned the store off. It now says `The Fable store holds no login; Fable sessions start on the default login.`; `--json` (`"switched": false`) and the exit code are unchanged (DESIGN A100).
- **Fixed:** `tycswap help` listed `--lineage` but not the two options that run the Fable store: its options now name `--store {default,fable}` (with `switch`: `switch --store fable <num|email>` switches the Fable store) and `--empty` (with `switch --store fable`: turns it off).
- **Fixed:** `tycswap switch --store fable` took its account only right after the verb or after `--store fable`: `switch --json --store fable 2` answered the parser's `unrecognized arguments: 2`, and `switch --store fable --empty 2` the same two usage lines instead of `--store fable takes an account or --empty`. With `--store fable` the account, `--json` and `--debug` now come in any order, and an account with `--empty` gives the one documented line in every order; without `--store fable` the switch takes its arguments as before (DESIGN A100).
- **Fixed:** the Auto tab's Fable store line named the account the Fable store would take next also while no Fable tick acts on it: with auto-switch off it now reads `Fable store: not checked while off`, and with the Fable store off `Fable store: off; tycswap switch --store fable <account> turns it on` (DESIGN A102, A104).
- **Fixed:** the docs said a switch of the Fable store by hand logs `Switched the Fable store to account N by hand`, and that the dashboard writes that line beside its own. Each move writes one line with its actor, as the default switch does: `by cli(…)` from `switch --store fable` and `add --login --lineage fable`, `by tray`, `by dashboard(…)`; `Emptied the Fable store` likewise, `by hand` only when `remove` or `add --slot` empties it (DESIGN A100, A104).
- **Fixed:** `POST /api/switch/{key}?store=` with an empty `store` switched the default login, as no `store` does; it now answers 400 like any other value but `fable`. The page and the tray never send it (DESIGN A104).
- **Fixed:** a Fable login the Fable engine quarantined as `identity-conflict` (it authenticates as another account) read ok on the dashboard, which offered **Use for Fable**, while the tray hid that button and the Fable pool left the account out. Every surface now reads such a login as `sign in again`, as one quarantined on `invalid_grant` (DESIGN A104).
- **Fixed:** a Fable login signed in again with `tycswap add --login --lineage fable --slot N` kept reading *sign in again* until the next real Fable tick released its quarantine entry, and for good with auto-switch off: in `list`, on the dashboard's row (without **Use for Fable**), in the tray, in `auto.fable.quarantine` and in the Fable pool the engine and the default store's reservation read, while `status` already called the store usable. Every one of them now reads the Fable state file through one helper that leaves out an entry whose fingerprint is neither the account's stored Fable login's nor the Fable store's live login's, so the login reads ok at once; the engine still releases the entry at its next real tick (DESIGN A104).
- **Changed:** `tycswap start` uses a marked start login also when it is at its limit, on the operator's order (2026-11-19): a start login is needed for the session's first seconds only. The marked logins below every counted bar still rank first, then those with room, then those at a limit in sequence order; every other gate stays. Before, a known counted window at 100 % excluded the login, and with every marked login at its limit the session started on the current login (`no usable start login; continuing with the current login`). The move off a dead live Fable login ranks as before (DESIGN A105).
- **Added:** a start hold. A session that starts on a login at its limit while auto-switch is on, by a switch or because that login is already current, gets one in `autoswitch_state.json` (`startHolds`, token → expiry, 30 s) and its token in `TYCSWAP_START_HOLD`; the notice reads `Switched to start login Account-N, which is at its limit; auto-switch moves on once the session is up.` While a hold runs, auto-switch makes no switch, whatever the trigger, and says `a session is starting; held for another Ns` (`no-switch`, reason `cooldown`); a switch by hand is not held. `tycswap start --started`, a Claude Code SessionStart hook (`{"hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": "tycswap start --started", "timeout": 45}]}]}}`), ends the session's hold, waits while another session is starting, and runs one tick of both stores; it prints nothing and exits 0 whatever happens (not for a `clear` or `compact` source, and without `TYCSWAP_START_HOLD` it opens nothing). Without the hook a hold ends after 30 s and the login moves at the next check. A session without a hold gets no `TYCSWAP_START_HOLD`, an inherited one removed. A start on a login with room is as before byte for byte; a v0.16.0 engine keeps the new key and ignores it (DESIGN A105).
- **Changed:** `tycswap start --help`, `tycswap help`, the dashboard's *Allow for start* description and the `start login` chip's tooltip say a start login is used also at its limit.

- **Fixed:** two Fable ticks at once (the timer and a status line) that both found the live Fable login dead both moved the Fable store: the second, computed before the first had moved it, logged `could not move the store off the dead Fable login of account N to account M: <nil>` at WARNING, or, with a ranking changed in between, switched the store a second time with an event naming a `from` the store was no longer on. Under the Fable state lock the move now resolves the live slot again and leaves a store that is no longer on the dead login, silently (DESIGN A102).
- **Fixed:** the Fable tick never reported a login made elsewhere (a `/login` in a Fable-store session): it took the Fable chain record, which resolving such a login writes, as proof of a tycswap switch. It now takes the Fable state file's switch stamp, which only a tycswap switch of the Fable store writes, and reports `live-login-changed` (`Fable store: live login changed from account N to M without a tycswap switch`) as the default tick does (DESIGN A102).
- **Fixed:** `move`, `swap`, `add --slot` and `add-token --slot` of the Fable store's account made the next Fable tick report `live-login-changed from <old> to <new>` and log `Live login changed … without a tycswap switch`, although only the account's number had changed. They now renumber what `fable/autoswitch_state.json` remembers of the account (`lastSeenLive`, `lastSwitchTo`); a Fable tick that runs in the moment between the two writes may still report it once (DESIGN A101, A102).
- **Fixed:** when no account of the Fable pool had known room, the move off a dead live Fable login took the pool's first account even when its cached usage showed it at a limit (7d 100 %) and another had no usage reading yet; the engine then kept the store there. It now takes the first account not known to be at a limit, and the pool's first only when every one is (DESIGN A102).
- **Fixed:** a quarantined Fable login's line told the operator to run `tycswap --add-account --slot N`, which re-adds the default login. It now reads `Fable store: Account-N (<email>) quarantined: <reason>. Sign its Fable login in again with 'tycswap add --login --lineage fable --slot N'.`; the default store's line is unchanged (DESIGN A102).
- **Fixed:** idle Fable logins were kept alive only while the Fable store held a login, so after `tycswap switch --store fable --empty` every Fable login went unrefreshed until its refresh token expired (28 days) and needed a new browser sign-in. A real `auto --once` with auto-switch on now keeps one idle Fable login alive whether the store is on or off; with the store off its output is as before (DESIGN A102).
- **Fixed:** while the Fable store's login was rotated and not yet attributed, the keep-alive took the store's own account for an idle one, every run: the guarded refresh declines that account, so no other idle Fable login was kept alive meanwhile. The keep-alive now leaves the account the store is on by its last install too, and keeps the oldest of the others alive (DESIGN A100, A102).
- **Fixed:** beside a usable Fable store the default tick took the Fable store's own account as readily as another account reserved for Fable, so the default login could move onto it and then stay (`reserved-no-target`) while another reserved account was free, and Opus sessions burned the windows the Fable sessions ran on. The Fable store's account now ranks after the other reserved accounts, and a default login on it hands over, under the cooldown, to any other account below every bar; it does not come back (DESIGN A102).
- **Fixed:** `tycswap start` read no Fable for three inputs where Claude Code runs Fable, and started such a session on the default login: a settings file's `env.ANTHROPIC_MODEL` (Claude Code applies a settings `env` block as environment; it now counts after the real `ANTHROPIC_MODEL` and before every settings `model`), `--settings <file>` and `--settings <json>` (their `model` and `env.ANTHROPIC_MODEL` now count before the three settings files), and a provider's id such as `us.anthropic.claude-fable-5-2-v1:0`. `--model default`, no model at all, `ANTHROPIC_DEFAULT_MODEL`, `ANTHROPIC_DEFAULT_<FAMILY>_MODEL`, managed settings and a wrapper command remain unread; the reference lists them (DESIGN A103).
- **Fixed:** a Fable session on a usable Fable store skipped the start-login selection and started on whatever account the Fable store sat on, a work account included, against the rule that a session starts on a start login and may run on any account afterwards. Every session now gets the default selection, and a Fable-store session gets the same selection on the Fable store: the marked accounts with a usable Fable login are the candidates, the Fable store moves to the first (`tycswap start: Fable store: Switched to start login Account-N.`), and one at its limit holds the Fable store's check until the session is up, under the same `TYCSWAP_START_HOLD` token as the default login's hold; `tycswap start --started` releases both. With marks but no usable Fable login among them the session starts on the default login (`tycswap start: no start login has a Fable login; starting on the default login.`); `--account ID` is the Fable store's only candidate, and the old notice `--account selects the default login; this Fable session starts on the Fable store` is gone. Without marks, or with auto-switch off, a Fable session starts on the Fable store where it sits, as before (DESIGN A105).

- **Fixed:** the Auto tab's Fable store line named the account the Fable store would take next also while the dashboard ran the checks itself, whose engine never runs a Fable tick (only `tycswap auto --once` does). Without a scheduler it now reads `Fable store: this dashboard's checks do not move it; a scheduler running tycswap auto --once does`; under a scheduler it is as before.
- **Fixed:** the Sessions tab labelled every session of the default profile *default login*, also one running on the Fable store. While an account has a Fable login a session now shows *Fable store* or *default login* from the store its status line recorded (`tycswap auto --observe`, `default_models.json`, DESIGN A102), and nothing while no record says; the state document's session rows carry `store` (`fable` or `default`) then. Without a Fable login the tab and the document are as before.
- **Changed:** the dashboard's Guide tab is rewritten for the person using the page, at about 1,700 words (the pictures' text included) instead of 2,900, with three inline SVG pictures (the saved logins, the live login, the Fable store and the sessions that use them; one Auto-switch check as a flow; what a switch by hand does to running sessions) and "something looks wrong" as symptom, cause and what to do. Statements the code had outgrown are gone or corrected: *Force switch* (the row menu says *Use saved login…*), `tycswap run` and `env` (removed, DESIGN A92), a restart after every switch (a file-backed login is taken up at the next message, the Keychain within about 30 seconds), *usage unavailable* keeping the last good values (the meters are empty), *token expired* needing a new sign-in (Claude Code renews it), the Windows tray's sorting and *Add account…*, three meter colours (there are four), the Codex rotation and the Fable store's moves on every check (a scheduler's checks only for the Fable store, and not the terminal dashboard's engine for Codex), *Best* as the most headroom (the most weekly room), the cooldown as a pause between proactive switches only (a switch by hand holds every automatic switch), and the model windows following every session (only through a status line that runs `tycswap auto --observe`).
- **Fixed:** the tray's switch notification said "Restart running Claude Code sessions to pick it up." after every switch. It now says what `tycswap switch` says: `New account is active on your next message — no restart needed.`, on macOS the Keychain's 30-second note, and for an API-key account that running sessions keep their login until restarted. The dashboard's notice about auth variables no longer names the removed `run` and `env`, and the *usage unavailable* chip no longer says the meters keep the last good values.
- **Added:** the dashboard's **Auto-switch** switch is on the Dashboard tab too, in the Accounts card's head beside **Token status**, and stays there while the card is folded. It is the Auto tab's switch shown twice: the same state, `POST /api/auto/start` and `/api/auto/stop`, both switches locked while a change is in flight and put back together when it is refused (DESIGN A93).
- **Added:** an alias can be removed where it is set, by a control that says so: the dashboard's account menu shows **Remove alias** beside **Change alias…** on a row with an alias, and `tycswap menu`'s **Manage accounts…** offers **Remove alias** on such an account (`tycswap alias N --unset`, `codex alias` on a Codex row). Saving an empty alias still removes it. The dashboard logs its alias changes, `Set alias 'work' for account 2 by dashboard(…)` and `Removed alias for account 2 by dashboard(…)`; one that changes nothing logs none. Removal worked before on every surface (dashboard dialog saved empty, the menu's rename prompt cleared, `alias --unset`), but no control said remove and the dashboard left no log line.

- **Added:** two live logins on every surface while some account has a Fable login (DESIGN A104). `tycswap list` tags the Fable store's account `(Fable store)` and the other Fable logins `(Fable login)` or `(Fable login: sign in again)`, and `list --json` adds `fableAccountNumber` and a per-row `fableLogin` (`{"live", "status"}`). `tycswap status` adds the line `Fable store: Account-N (<email>) · Fable 34% · 7d 61%` (or `Fable store: off`), and `status --json` a `fable` object (`state`, `storeDir`, `number`, the account's `email`, `organizationName`, `plan`, `usageStatus` and `usage` from its shared usage row, `source`, `reason`). Without a Fable login every document and line is as before.
- **Added:** the dashboard shows the Fable store: a header line under the active account (`Fable: #N <name>`, or `Fable store off`), `Fable`, `Fable login` and `Fable login: sign in again` chips in the account table, **Use for Fable** per row with a usable Fable login (**Fable here** on the store's own row), and an Auto tab line `Fable store: counting 5h + 7d + Fable · next #M`. The state document gains `fable`, per-row `fableLogin` and `auto.fable` (`lastTickAt`, `caption`, `ranking`, `quarantine`, `heldUntil` from the Fable state file), and `POST /api/switch/{key}?store=fable` switches the Fable store by hand (`&empty=1` empties it); another `store` value answers 400. Without a Fable login the state document is byte for byte as before.
- **Added:** the tray shows the Fable store: the Windows panel's Fable store row carries a second outlined label `Fable`, its screen-reader text ends in `, Fable store`, and every row the Fable store can take has **Use for Fable** beside **Switch**, which switches the Fable store through the dashboard (a click while one is under way is dropped); the Linux and macOS menus mark the row ` · Fable` and list one `Use for Fable` item per such account; the icon's tooltip reads `Default #N · Fable #M`. A remote tray reads the new fields and shows nothing new against an older dashboard. The terminal dashboard (`tycswap tui`) still shows the default login only.
- **Removed:** the design specs and implementation plans the repository carried as working files; the Fable store spec's pilot record is in DESIGN A100.
- **Fixed:** a dead live Fable login is noticed: a real Fable tick checks the Fable store's own login, whose usage is the default login's, and once its access token has expired refreshes it in the store under the store's Claude Code locks; a refresh the server rejects quarantines it in `fable/autoswitch_state.json`, and a live login quarantined so is left at once. The store moves to the account the cached usage ranks first among those with a usable Fable login (`Switched the Fable store to account N by engine:failover`), or, with none, is emptied (`no-viable-target`), so `tycswap start` sends Fable sessions to the default login and says so; a switch of the Fable store by hand holds that move for the cooldown, and auto-switch turned off while the tick refreshes the login holds it as it holds any switch, while the quarantine already sends Fable sessions to the default login. Before, Fable sessions kept starting on a dead login. The default login is never touched (DESIGN A102).
- **Fixed:** a Fable login stays with the account it was signed in as. `add --slot N` and `add-token --slot N` that move an account to N take its Fable login along (and the Fable store's chain record); one that puts another account in N deletes the old account's Fable login, emptying the Fable store first when it is on N. A new account, also from `import`, never takes a Fable login left under its slot and email. Before, an account of the same email in another organisation that later took the slot read the leftover as its own (DESIGN A101).
- **Fixed:** `export` takes the live login from the account the live credential resolves to, not the one `~/.claude.json` names, and that account's stored config when `~/.claude.json` names another; while Fable logins exist, an unattributed live credential exports every account from its backup. A Fable session writes its own account into `~/.claude.json`, so exporting the Fable store's account wrote the default login, another account's, as its own (DESIGN A101).
- **Fixed:** `tycswap start --help` says what passes unchanged: the arguments, and the environment except `CLAUDE_SECURESTORAGE_CONFIG_DIR`, which `start` sets for a Fable session while the Fable store is usable and removes from any other session when it names the store (DESIGN A103).

- **Added:** `tycswap add --login --lineage fable [--slot N] [--switch]` signs an added account in a second time and stores that sign-in as its Fable login, once per account and box; nothing else is written. With `--slot N` it first prints `Sign in as <email> in the browser.` It stores nothing, exit 1, when the sign-in names no added account (`Account <email> is not stored yet: add it first with tycswap add --login.`), is not account N (`This sign-in is <email>, not Account-N (<email>); nothing stored.`), has no Fable on its plan (`Account-N's plan does not offer Fable.`) or is the account's default login (`This is Account-N's default login, not a second sign-in; sign in again in the browser.`). The first Fable login turns the Fable store on by a switch by hand (`The Fable store now uses Account-N.`), later ones only with `--switch`; signing in again the account the store is on replaces the store's login, which repairs a dead one. `--lineage default` is `add --login` as before; another value exits 2, `--lineage` without `--login` or with `--alias` exits 1, and macOS refuses it (DESIGN A101).
- **Changed:** `remove` also deletes the account's Fable login, emptying the Fable store first when it is on that account (nothing is removed if that fails); `move` and `swap` carry each Fable login with its account and point the Fable store's chain record at the new number; `purge` deletes `credentials-fable/` and `fable/`, and refuses while the Fable store holds a login and a Claude session runs. `export` and `import` never carry a Fable login (DESIGN A101).
- **Fixed:** `add --login` renews the live login only when the live credential is that account's: a Fable session writes its own account into `~/.claude.json`, and a sign-in of that account force-switched the default login onto it. A plain `add` refuses when `~/.claude.json` names the Fable store's account and the default login is another account's, instead of storing that login under the wrong account (DESIGN A101).
- **Changed:** `tycswap start`, which flakelab's `claude` launcher runs, picks the credential store by the session's model while some account has a Fable login. The model comes from `--model` (the last one), `ANTHROPIC_MODEL`, for `--resume <uuid>` the session's recorded model or else the last assistant line in the last 1 MiB of its transcript, then the `model` of the project's `settings.local.json`, `settings.json` and `~/.claude/settings.json`. A Fable session on a Fable store with a usable login gets `CLAUDE_SECURESTORAGE_CONFIG_DIR=<backup root>/fable/store` and skips the start-login selection, which belongs to the default login; with the store off or its login dead it starts on the default login with `tycswap start: the Fable store has no usable login (<reason>); starting on the default login.`; every other session drops a `CLAUDE_SECURESTORAGE_CONFIG_DIR` that names the Fable store. Before, an inherited value naming the Fable store counted as a user override, so every `claude` started from a Fable session stayed on the Fable store whatever its model. Any other value of the variable, `CLAUDE_CONFIG_DIR`, the other auth overrides and `--bare` still pass everything unchanged. `--account N` with a Fable session selects the default login and says the session starts on the Fable store. No network request is made and nothing is created; a box without a Fable login gets the environment unchanged, and macOS never sets the variable. A bare `--resume` and `--continue` name no model of their own, and a session that changes model with `/model` keeps the store it started on (DESIGN A103).
- **Added:** one tick per store: while auto-switch is on and the Fable store holds a login, `tycswap auto --once` (the timer, the quota hook, `--observe`) runs the Fable store's tick after the default one. It counts every Fable window the accounts report, over the accounts that are enabled, can run Fable, hold a Fable login and are not quarantined in `fable/autoswitch_state.json`, and switches the Fable store, never the default login; it reads the same usage rows, fetched with the default login. A switch of one store by hand holds only that store's tick. A Fable login the server rejects is quarantined in the Fable state file only, and a new Fable login releases it. The exit code is the more significant of the two outcomes (1, then 0, then 3, then 2). Its events carry `"store":"fable"`, its human lines start with `Fable store: `, and its switches log `Switched the Fable store to account N by engine:<trigger>`. The `tycswap auto` loop and an engine hosted by `web` or `app` run no Fable tick. Without a Fable login, or with the store off, the run is unchanged byte for byte (DESIGN A102).
- **Added:** a real Fable tick refreshes at most one idle Fable login, the one refreshed longest ago when that was more than 14 days ago, so its refresh token does not expire unused, and logs `Kept the Fable login of account N alive`; the live Fable login is left to Claude Code (DESIGN A102).
- **Changed:** while the Fable store is usable, the default store's session policy counts only the sessions recorded on the default store, and always leaves the accounts the Fable store can use with Fable room, and the Fable store's live account, to the Fable store: they rank last for the default login, so Opus sessions fill the accounts whose Fable week is spent. The dashboard's counting and ranking, `tycswap start` and `tycswap switch --strategy` follow. Off or without Fable logins it is unchanged (DESIGN A77, A91, A102).
- **Changed:** `tycswap auto --observe` records a Fable-store session's store in `default_models.json` (`"store":"fable"`; a changed store is news, as a changed model is) and, near a bar, makes the Fable store's live account due for a fetch instead of the default login's. The Fable store's live account is polled at the active account's cadence, on the Fable windows too (DESIGN A102).
- **Added:** the Fable store's core, on the operator's order (2026-11-18): each account can hold a second, independent sign-in, its Fable login, in `credentials-fable/`, and the Fable store, `<backup root>/fable/store/`, holds one of them live for the sessions that run with `CLAUDE_SECURESTORAGE_CONFIG_DIR` set to it. `tycswap switch --store fable <n>` switches it by hand: the outgoing Fable login goes back into its file, the incoming one is installed with the store's own MCP server logins under the store lock and the Fable store's own Claude Code locks, and the Fable engine alone is held for the cooldown (`fable/autoswitch_state.json`); the default login, `~/.claude.json`, the roster, `credentials/` and `configs/` are never written. `tycswap switch --store fable --empty` turns it off (`The Fable store is off now; Fable sessions start on the default login.`); `--store default` is the switch as before. `--store fable` with `--strategy`, `--force` or no account exits 2 with `--store fable takes an account or --empty`, another store name with `unknown store: X`. The Fable store's live account comes from its own login's lineage and its own chain record (`fable/live_lineage.json`), never from `~/.claude.json`. macOS has no Fable store. A box without a Fable login is unchanged: no command creates `fable/` or `credentials-fable/` and no JSON document gains a field (DESIGN A100).
- **Changed:** a tycswap command started under a Fable-store session (its status line, its quota hook, an agent's `tycswap`) unsets `CLAUDE_SECURESTORAGE_CONFIG_DIR` for itself when it names the Fable store, so it acts on the default login under the default store's Claude Code locks; another value is left as it is. `tycswap start` does the same for itself once it has captured the environment its child gets, so its start-login selection takes the default store's locks; the child's environment is unchanged by this (DESIGN A100).
- **Changed:** `live config names slot …` is logged at DEBUG, not WARNING, when `~/.claude.json` names the Fable store's live account: a Fable session writes its account there, and each scheduled tick would warn (DESIGN A100).

- **Changed:** a switch by hand to the best account, `tycswap switch --strategy best`, the dashboard's *Switch now · Best* and the TUI's best-switch, takes the account `autoswitch.strategy` ranks first, as the engine ranks its targets: `soonest-reset` puts accounts below every bar first and the earliest weekly renewal first, `best` the most weekly room; accounts left to Fable work rank last and quarantined ones are never targets. When the live account ranks first it answers `already-best` (`Already on the account the account order (soonest-reset) ranks first`). The dashboard's *Best candidate* and *Next best* order come from the same ranking, sent as the state's new `auto.ranking`, so the button, the page and the engine name the same account; before, *Best* took the most headroom, the page ranked by its own rules and the engine by a third, and with `soonest-reset` the three could name three accounts. The text output names the order (`Account order: soonest-reset`); `--json` is unchanged (DESIGN A99).
- **Fixed:** `tycswap switch --strategy best|next-available`, the dashboard's *Switch now* and the TUI's best-switch count the windows the default-session policy counts, the set *Counting now* shows: with a Fable session live, an account whose Fable week is spent is at its limit for them too. On v0.15.0 they judged on 5-hour and weekly windows only, so *Best* and *Next available* switched to an account the dashboard marked `at limit: Fable` instead of its best candidate. *Best* still moves only onto more headroom than the live account has. In text mode a line names the counted set (`Counting 5h + 7d + Fable (live Fable sessions)`) and a skipped account its full window (`Skipping Account-2 (at Fable limit)`, also in the `--json` warning); `--json` gains no field, `POST /api/switch` still ignores `models`, and `tycswap switch <id>` is unchanged (DESIGN A98).
- **Removed:** **Breaking:** the `autoswitch.model` setting, on the operator's ruling (2026-11-17): the scheduled tick (`auto --once`), `auto --observe` and `tycswap start` always count the model windows of the models the live sessions run, while some usable account can serve them. Every stored value had caused `all-exhausted` while accounts still had Opus room (`all` on one box, `Fable` on another): a set value switched session following off. `tycswap config set|get|unset autoswitch.model` answer `unknown setting`, and no settings list shows it. A `settings.json` that still holds it loads as before, the value is not read, and the next settings write drops it (DESIGN A97).
- **Removed:** **Breaking:** the `--model` flags of `tycswap auto` and `tycswap switch --strategy`: either exits 2 with `--model was removed: auto-switch counts the models the sessions run.` `switch --strategy` counts the 5-hour and weekly windows only; its `Using configured model limits` line, its model-name typo warning and the `models`/`modelSource` fields of its `--json` result go, and `POST /api/switch` ignores a `models` field. `--model-threshold` stays: it sets the model bar of the scheduled tick and of `auto --observe`, and has no effect on the `tycswap auto` loop, which counts no model window.
- **Changed:** **Breaking:** the `tycswap auto` loop, an engine hosted by `tycswap web` or `tycswap app` and the TUI's engine count the 5-hour and weekly windows only. Before, they counted a model window when `autoswitch.model` or `--model` named one; they never followed the sessions. The loop's start line no longer names a model bar.
- **Removed:** what only a set `autoswitch.model` used: the engine's `config-warning` for a model name no account reports (and the state file's `modelNamesChecked`), the dashboard's warning line and counting mode `setting` (`auto.counting.setting`), the `cleaned`/`notice` fields of `config list --json`/`config get --json` and the matching warning lines in `config`, the settings menus, the TUI and the dashboard's Settings rows. *Model threshold*'s help now reads `Switch at this usage percentage of every model window session following counts`.

- **Fixed:** a proactive move off a five-hour window at its bar takes an account that reports no five-hour window (an Ultra account Anthropic has verified) while that account is below its weekly bar and any counted model bar. Its weekly reading was held against the five-hour bar and against the active account's five-hour room plus the hysteresis margin, so on 2026-11-17 every tick answered `no-qualifying-candidate` while the active account sat at 93 to 98 % of its five-hour window and an account at 90 % of its week waited, and the engine would have moved only at 100 %. A candidate that reports a five-hour window, and moves the week or a model window makes, are judged as before.
- **Changed:** the dashboard's Auto tab has one *Auto-switch* switch in place of Start and Stop: on writes `autoswitch.enabled` on, off writes it off, with or without `TYCSWAP_AUTO_MANAGED_BY`. Its heading reads `Auto-switch` with an `on` or `off` chip, then who checks: `checked by <scheduler>, last check <time ago>`, or `checked every <n> s by this dashboard`; the tab badge says `on` or `off`. `Counting now: <caption>` shows what is counted, and while `autoswitch.model` is set a warning says that session following is off and names `tycswap config unset autoswitch.model` (DESIGN A93).
- **Changed:** `autoswitch.model` is set with `tycswap config` only: the dashboard's Settings tab and the TUI's Settings screen no longer list it, and `POST`/`DELETE /api/settings/autoswitch.model` answer 400 naming the command. `tycswap config` and `auto --model` are unchanged.
- **Changed:** the dashboard's Settings tab lists *Poll interval* only while no scheduler owns the checks, since `auto --once` never reads it. Every setting has one name everywhere, the registry's (*5-hour threshold*, *Weekly threshold*, *Model threshold*, *Account order*, *Switch cooldown*, *Minimum improvement*, *Failed polls*, …), on the rows, toasts, Auto tiles and Guide; the help texts of *Codex auto-switch*, *Codex threshold* (`0 = same as the weekly threshold`) and *Model threshold* say where they apply.
- **Removed:** from the dashboard's Auto tab: *Count model limits* with its Save, *Start dry-run* (use `tycswap auto --dry-run`), *Wake*, the *7d threshold, this run* slider and the event log, with `POST /api/auto/wake`, `/api/auto/threshold` and `/api/auto/model` (404) and the state's `auto.events`, `auto.dryRun` and `auto.managedBy`; `POST /api/auto/start` refuses `{"dryRun": true}`. Engine events still reach the tray's notifications.
- **Changed:** a switch by hand, from `tycswap switch`, the dashboard, the tray or the TUI, leaves auto-switch as it is, and for `autoswitch.cooldownSeconds` (300 by default) after it the engine makes no switch, whatever the reason, also off an account at its limit; each tick held by it says `no switch: cooldown (switched by hand to account 4; held for another 297s)`. After that it decides as always. On 2026-11-16 a dashboard switch to account 4 was undone three seconds later by the engine's at-limit switch. The tray no longer turns auto-switch off before a switch (`Auto-switch is now off, so the login stays there.`) or back on after a failed one. The engine's own switch and `tycswap start` keep their cooldown as before.
- **Fixed:** the tray's **Auto-switch** sets the opposite of the state it showed when clicked, and a click that arrives while a change is still in flight is dropped. Two quick clicks turned auto-switch off and 0.6 s later on again (2026-11-14, 11-15, 11-17).
- **Removed:** the tray menu's **Model limits** switch: on, it wrote `autoswitch.model = all`, which switched off following the sessions. Set `autoswitch.model` with `tycswap config`. The menu's "managed by" line, which the dashboard has not sent since auto-switch became a setting, goes too.
- **Removed:** **Breaking:** the handover after a limit, on the operator's ruling (2026-11-17): `tycswap recovery` and its verbs, the dashboard's *Continue after a limit* card and *Continue in Codex…* button, the `/api/recovery/*` routes and the state document's `recovery`, the tray's *Session at limit · review handover…* item and notification, and the sessions table's model label, which only that feature's hooks filled. No hook installs it and a session parked on a limit goes on when the login has room. Every `tycswap recovery` verb exits 2 before reading the store with `tycswap recovery was removed: a session parked on a limit goes on when the login has room.`; `recovery record`, the lifecycle hook a former group session may still run, prints it and exits 0 so the session's prompt is not blocked. `groups guard` no longer writes the recovery store, and the store's `recovery/` directory is left on disk unread.
- **Removed:** `autoswitch.handoverWaitMinutes` (*Handover wait*): `config` refuses it as an unknown setting and neither Settings screen lists it. A `settings.json` that still holds it loads as before, and the next settings write drops it.
- **Fixed:** `autoswitch.model` refuses a terminal control character wherever it is given: `config set`, the TUI's Settings, the dashboard (its settings route and the live model route), `auto --model` and `switch --strategy … --model` (an exit-2 flag error). TAB, LF, VT, FF, CR and NEL count as spaces, so a list pasted over two lines (`Fable,` then `Opus`) still names both models. A value already stored with other control characters (a raw paste stored by v0.12.0's TUI, or a hand edit) is read without them by everything that uses it, so a model it named still counts; `config list`/`get` (`--json`: `cleaned`, `notice`), both settings menus and the TUI's and the dashboard's Settings rows say so and how to clean the file. A refused value of another setting is quoted (`got "x"`), so a control character in it prints escaped.
- **Fixed:** a Claude Code session record whose PID now belongs to another process no longer counts as running: on Linux, where Claude Code records the process start time (`procStart`), a session is running only while its PID still has that start time; a record whose `pidDomain` names another machine id or PID namespace keeps the PID-only check. Before, a reused PID kept a former profile's claim, held its account and listed a dead session in the dashboard.
- **Fixed:** former `run`/`env` profiles retire on their own. On each scheduled tick (also while auto-switch is off, never a dry run or a status line's tick), a profile no Claude session uses, of any account including disabled and live ones, has its conversations copied into the default profile once, so `claude --resume <id>` continues them (with their modification times, which order `claude --resume`'s list; a conversation the default profile already has under the same name is not replaced, and one of another size is logged), and gives its account back: the live account's stale or duplicate profile login is dropped without touching the stored or live login (a claim of another lineage stays, logged as `Account-<n> profile retirement held`), and other accounts take the verified release. A stale profile login is never saved over the newer stored one, also on `tycswap switch`, and neither is one of another lineage that expires no later than the stored login (unless that one is known dead): it is dropped without a request to the token or profile endpoint, and one whose expiry cannot be read is held, also without a request. An expired, rotated profile login that expires later is verified by refreshing it, and a refused refresh drops it and keeps the stored login; a refreshed login that cannot be written back into the profile is saved into the slot when the token response names the account, else kept in a 0600 `.creds-<n>-<email>.enc.recovered` beside the slot's stored login, named in the warning and removed when that slot's login is next stored. A disabled account's profile retires too, which can ask the token or profile endpoint with its leftover login; the account stays disabled and is never switched to. A release that cannot verify the login now shows its reason in the dashboard, tray and list instead of offering the account, and that login is not asked about again until it changes (a refresh or identity check that failed in transport, a timeout, a 429 or a server error included, is tried again after the usage failure backoff, 30 seconds doubling to 10 minutes; a 401 or 403 from the identity check holds); `Account-<n> profile retirement held` is logged once per login. A hand-over with nowhere to go logs one line instead of two.
- **Removed:** **Breaking:** `tycswap run`, `tycswap env`, `tycswap map` and `tycswap unmap`, on the operator's ruling. Every Claude session uses the shared default login, which tycswap switches; the four commands now exit 2 with a pointer to it and to `claude --resume`, and `tycswap help` no longer lists them. `mappings.json` is no longer read, and `add`/`remove` no longer print `Removed N directory mapping(s)`. A shell whose `CLAUDE_CONFIG_DIR` still names a former profile runs every tycswap command on the default login with the notice `CLAUDE_CONFIG_DIR names a retired tycswap profile; operating on the default login.`, which, like the removed commands' message there, says to unset it (`unset CLAUDE_CONFIG_DIR`, fish `set -e CLAUDE_CONFIG_DIR`, PowerShell `Remove-Item Env:CLAUDE_CONFIG_DIR`): `claude`, plain or through `tycswap start`, still uses that profile until it is unset.
- **Changed:** in the terminal UI (since bubbletea v2) an Alt+letter chord no longer types its letter into a text field: the add-token form, the Settings input and the interactive menu's filter. A paste into one of those fields drops terminal control characters, so a copied token's trailing newline no longer lands in the field.
- **Fixed:** a model the default login's sessions run no longer blocks every account when no usable account can serve it. On 2026-11-15 a live Fable session made the scheduled tick count the Fable window while every account with Fable room was at its 5-hour limit, so all accounts read 0 % headroom and it reported `all-exhausted` while accounts without Fable had Opus room. While `autoswitch.model` is unset, a derived model now counts only while an enabled, eligible, unquarantined account (or the live one) is below the model, 5-hour and weekly bars on the reading the engine still decides on (also after failed fetches, up to an hour old while the engine extends its trust; a usage request answered with http-429 no longer drops the model); a dropped model is named as `unservable` in the poll event. The engine, this rule, `start`'s ranking, the at-limit marks and the dashboard's and tray's rows read a cached window whose reset has passed as 0 % with its next reset unknown, so an account that renewed is a target before its next fetch while its last reading is still trusted, and `soonest-reset` no longer puts it first on a renewal in the past. A blocked tick names the accounts below their 5-hour and weekly bars that a counted model window or an ownership hold kept out in a `blocked-with-room` event and a log warning, once per change of that set; a hold the hysteresis margin or the cooldown explains names nobody. Accounts are left to Fable work only while they still have Fable room under the model bar, so Opus fills the accounts whose Fable week is spent. `list`, `status`, `start` and the dashboard's at-limit marks follow the same result; an explicit `autoswitch.model` or `--model` is unchanged.
- **Changed:** the dashboard's Auto tab says what auto-switch counts now. *Count model limits* offers *Follow sessions (default)*, which unsets `autoswitch.model` (it never writes `none`), *All model windows* and *Selected models*; its caption, also on the Strategy tile and over *Next best*, comes from the new `auto.counting` in the state document: `counting 5h + 7d + Fable (live Fable sessions)`, `counting 5h + 7d; Fable not counted: no usable account can serve it`, or `counting 5h + 7d; no live Fable session — accounts with Fable room reserved: 3, 11`. The *Next best* ranking and the tray's figures count the same windows; the tray's *Model limits* switch still shows and sets the saved value, and while it is unset reads `follows sessions — <caption>`, `off` only for an explicit `none`. One *Bars* tile shows the 5h, 7d and model bars, and under an external scheduler a *Last tick* tile (`auto.lastTickAt`, written by every real tick) replaces *Started*, which said `not running` beside `scheduled by …`.
- **Added:** every enable, disable, switch and settings write made by hand names who made it in `tycswap.log`, one line after the change: `Disabled account 9 by dashboard(cookie,127.0.0.1:51234)`, `Switched to account 4 by cli(pid=4711,parent=zsh)`, `Set autoswitch.model=all by tray`, and `by tui`, `by start` and, after the unchanged `Switched from account X to Y`, `by engine:<trigger>`. On 2026-11-15 accounts 9 and 10 were enabled and disabled eight times through the dashboard's API and nothing said by whom. A real `auto` tick also reports a live login that changed without a tycswap switch (a `/login` in a session) once, as the event `live-login-changed` and a log line.
- **Added:** `tycswap start` selects a marked eligible startup login using cached usage, then launches the command once with unchanged arguments and environment. `--allow ID`, `--disallow ID` and `--list` manage marks; `--account ID` can explicitly select an eligible account while auto-switch is off. Selection errors fall back to the current login; an actual switch stamps cooldown, with no startup hold or model-access guarantee. Pinned profiles, `--bare` and auth overrides skip selection. List, dashboard and tray show marks, and the dashboard can toggle Claude marks.
- **Fixed:** re-adding the same account into a slot, migrating it through add-token, or forcibly importing its login retains local disabled/startup metadata and its alias when no replacement alias is supplied. Different identities cannot inherit the displaced account's marks. Legacy `run`/`env` commands remain, with their idle-profile reclaim limitations documented.

- **Fixed:** automatic rotation reclaims verified unused `run`/`env` profiles before polling, including expired logins that can then refresh. Running profiles remain protected. When they hold the remaining accounts, the engine reports `accounts-in-use` instead of `all-exhausted`; the dashboard and tray explain the ownership block and exclude those accounts from fallback rankings.
- **Fixed:** `tycswap add --login` as the account that is already live makes the new login the live one, as `--switch` did. Before, only the stored copy was renewed: the live store kept the old credential, so `list` and the dashboard went on reporting `no credentials` or `re-login needed` for the active account after a successful sign-in, until `tycswap switch <n> --force`. A login as any other account still leaves the live login untouched.
- **Fixed:** switching to an account held by an idle `run`/`env` profile returns its verified latest login to the default profile automatically. Conversation history and profile MCP logins remain intact; interrupted releases can be retried. Running sessions keep their claim and the error names their PIDs and the retry command.
- **Fixed:** with Codex rotation off (`autoswitch.codexEnabled` `false`) or no Codex account when it started, the app and the dashboard no longer run a Codex tick each round. That tick set Codex's last tick and logged a Codex `error` event, `snapshot failed (runtime error: invalid memory address or nil pointer dereference)`, on every round while auto-switch was on or a dry run ran.
- **Fixed:** signing in again releases an idle session profile's credential claim when its old credentials are invalidated. The renewed login stays usable in its existing slot instead of showing `no credentials` or conflicting owners. Running or unverifiable CLI and IDE sessions keep their credentials and claim until they can be safely invalidated.
- **Added:** **Check for updates…** in the Windows tray footer starts the dashboard's update check and opens its Updates section, including when scheduled checks are disabled. A remote tray checks the server's installation and keeps package-managed update instructions; clicking the shortcut never installs an update.
- **Fixed:** active tray switches use the same accent for their label, track and on state. An unavailable switch that remains on keeps a dimmed accent. Footer commands wrap when needed without widening the account table; Auto-switch, Start at login and Open dashboard stay together when space permits.
- **Changed:** the Windows tray panel is one page, the daily view. Each account row shows its name, the plan in a small label, `not rotated` for an account excluded from rotation and a warning in words when a reading failed; each limit (5-hour, weekly, each model window) shows the share and a bar, both orange once the share shown reaches that window's auto-switch threshold (a Codex row's: the Codex engine's), and under it the reset as clock time and time left (`Sat 10:00 · 2d 22h`); a dash stands where the account has no such limit or its plan cannot run Fable (Pro, free). A **Switch** button per row (**In use** on the active one), one line under the list for the last action's result, and a footer with **Quit**, the update buttons while one waits, the **Auto-switch** and **Start at login** switches and **Open dashboard**. The panel fits its content, scrolls its list past the screen's height, is reachable with Tab, Space, Enter and Esc, and gives screen readers each row in words; open, its countdowns are never more than a minute old. While the engine is out of reach the line says why and Switch and **Auto-switch** are disabled; **Start at login** and the updates stay usable.
- **Removed:** from the Windows panel: the **Accounts** / **Advanced** tabs and the settings editor (settings stay in the dashboard's Settings and `tycswap config`), **Add account…** and **Interactive menu…** (the dashboard's Add account, `tycswap add` and `tycswap menu`), the details box, the **Used by** column, column sorting, the switch confirmation, the version text and the **Open dashboard** button at the top, which moved to the footer. The Linux and macOS menus are unchanged.
- **Changed:** a switch from the tray, on every platform, turns auto-switch off first when it is on (a dry run is left alone; a Codex account only while Codex rotation is on), so its next tick no longer moves the login away from the account you picked; when the switch then fails auto-switch is turned on again, and when auto-switch cannot be turned off nothing is switched. The panel's line (`Switched to #2. Auto-switch is now off, so the login stays there.`) and the notification say so.
- **Fixed:** a tick that was already running when auto-switch was turned off (by `tycswap auto off`, the dashboard's Stop or a switch from the tray) no longer switches: the switch step reads the setting again under the state lock and reports `no-switch` `disabled`.
- **Fixed:** *Check for updates*, the update notice and `tycswap upgrade` failed with `HTTP 403` once GitHub's 60 unauthenticated API requests an hour were used up by any program or device on the same network. They now read the latest tag from where `https://github.com/tyclab/tycswap/releases/latest` redirects, without the API. A limit GitHub still sets reads `GitHub is limiting requests from this network; try again later`, with `(after HH:MM)` when GitHub says when; a missing release reads `no release found at <url>`. **Breaking:** for packagers, `update.Endpoint` is gone; `-X …/internal/update.ReleasesURL=…` sets the one address, whose `latest` must redirect to `…/releases/tag/<tag>`, and `upgrade` refuses one that is not https before asking it.
- **Added:** `tycswap auto on`, `tycswap auto off` and `tycswap auto status [--json]` (`{"schemaVersion":1,"enabled":true}`), and `tycswap auto on --if-unset`, which turns auto-switch on only while nothing has set `autoswitch.enabled` yet, for a provisioner that must not override a user's "off". Every tick honours the setting: the `auto` loop, `auto --once`, `auto --observe`, and the app's, the dashboard's and the TUI's engine. While it is off a tick asks for no usage, switches nothing and reports `no-switch` with reason `disabled`, the Codex tick does not run, and a foreground `tycswap auto` says once on stderr that it is off; a former session group is still retired, which never moves the default login. A `--dry-run` tick, `auto --observe --dry-run` included, warns that it is off and still decides.
- **Changed:** the tray's **Auto-switch** toggle and the dashboard's Start and Stop write `autoswitch.enabled` (Start on, Stop off; a dry run leaves it as it is). The app hosts its engine from launch to exit and the engine idles while the setting is off, so `tycswap auto on` from a shell, or a save in Settings, takes effect without touching the app; Stop no longer ends the engine, a dry run takes the idle engine's place while auto-switch is off, and quitting the app or `tycswap web` leaves the setting as it is. An external scheduler no longer disables the toggle: with `TYCSWAP_AUTO_MANAGED_BY` set, Start and Stop turn the setting the scheduler's ticks read on and off and start no engine here, `POST /api/auto/start` no longer answers 409, a model save there no longer fails, `auto.available` is always true, `auto.managedBy` always empty, and the state's `auto` gains `hosted` (an engine runs in this process) and `owner` (the scheduler's name), which the page uses for Wake, the live 7d slider and its State tile.
- **Breaking:** auto-switch is off on a store with no recorded choice until `tycswap auto on` (or the tray's toggle, or the dashboard's Start) turns it on, also where a timer runs `tycswap auto --once`. While it is off, `auto --once` and `auto --observe` exit 2 with one `no-switch` `disabled` line; `--observe` still records the session's model.
- **Added:** `autoswitch.enabled` (default `false`), auto-switch's on/off in `settings.json`, listed first by `tycswap config`, the TUI's Settings screen and the dashboard's Settings tab. **Breaking:** `ui_prefs.json` no longer holds `autoSwitch`, and the app no longer resumes auto-switch from it at start; the first command after the upgrade sets `autoswitch.enabled` to `true` when `autoSwitch` was `true` and the key is unset, then removes `autoSwitch`. A bool setting whose value in `settings.json` is not a JSON `true` or `false` now reads as its default: a hand-edited `"codexEnabled": 0` used to read as off, and `"false"` as on.
- **Added:** the plan Claude Code reports for a login (`Ultra`, `Max`, `Pro`) is recorded at `add` and on every switch, and shown as a chip in the dashboard, in the tray panel's row title, after the organization tag in `tycswap list`, and as `plan` in `list --json`, `status --json` and `statusline.json`.
- **Changed:** Claude.ai's placeholder organization "<email>'s Organization" counts as no organization: `list` tags the account `personal`, the dashboard shows the email alone and the status line label falls back to the email instead of repeating it.
- **Changed:** the dashboard draws a window Anthropic does not report for an account (a verified Ultra login has no 5-hour limit) as a muted dash instead of a "no data" meter, and leaves the 5-hour column out while no measured account has one; the tray panel's cells carry the reset countdown (`55% · 8m`) without selecting the row.
- **Changed:** **Add account…** and **Interactive menu…** open as a new tab in the current Windows Terminal window when `wt.exe` is installed, through `wsl.exe --shell-type login` for a WSL engine, instead of a fresh console; the PowerShell console path remains without it.
- **Fixed:** on Windows, where a scheduled task at logon named like the tray's start-at-login entry (`io.github.tyclab.tycswap`, `….remote` for a remote tray) starts the tray, the tray's **Start at login** switch showed off and turning it on added a `Run` value, a second start entry. The switch and `tycswap app --autostart` now read and switch that task and remove a `Run` value of the same name beside it; `--autostart status` names it (`Start at login: on (logon task io.github.tyclab.tycswap.remote)`), and a task that cannot be read or changed is an error naming it. The tray reads the state at most every 30 seconds.
- **Fixed:** `tycswap add --login` stores the account as soon as the login is complete and ends Claude Code's "Press Enter to continue…" prompt itself (SIGTERM; Windows still asks for Enter), so a sign-in window closed at that prompt no longer loses the login.

- **Removed:** session groups and `tycswap claude`. Plain `claude` on the default login now follows the session's model by itself, so `run --group`, every `tycswap groups` verb (switch, release, reconcile, config, capability), group settings, the group views in the menu, tray and dashboard, the routing mod and `routing.json` are gone. Running two accounts at once is still `tycswap run ACCOUNT` / `tycswap env`.
- **Changed:** existing session groups retire on their own: once no session runs in a group's profile, the next auto-switch tick hands its login back to the account's slot (after the usual ownership check), copies its conversations into the default profile so `claude --resume` continues them, and removes the group's control files. The `group-release` event reports it. A group session still running keeps working until it exits. A group login whose refresh token the server rejects is dropped instead of holding its account forever; the account keeps its stored login.
- **Changed:** the Claude side of **Continue in Codex / Claude** uses the default login; a Claude destination is plain `claude --model`.
- **Changed:** the default login leaves Fable-capable accounts to Fable work on its own. While none of its live sessions runs Fable (and each one's model is known from its status line), the scheduled tick ranks accounts that can run Fable last and hands over to one that cannot once it is below every bar (`reserved`). A Fable session clears that at once.
- **Fixed:** a new session, or a model change, on the default login moves the login right away: `tycswap auto --observe` runs a tick on the session's first status line and on a model change, and a `model-missing` hand-over no longer waits out the 5-minute cooldown, so a Fable session started on a login without Fable no longer waits for the timer or a manual switch.
- **Fixed:** `tycswap auto --observe` really fetches the active account's usage near a bar: it marks the account's poll due in the usage store, whose fetch gate served the cached reading to v0.8.4's engine-side request. Backoff, a recent 429 and a dead token still hold.

- **Fixed:** a session group gives its account back on its own once its sessions have been gone for its cooldown (5 minutes by default), and `groups release` refreshes a group login whose token expired while nothing ran, so an idle group can no longer hold an account for days and leave it with two owners when the same account is logged in again. `tycswap add` refuses an account a group holds instead of overwriting the login the group is verified against.
- **Added:** `tycswap auto --observe` reads the usage Claude Code passes its status line and, near a 5-hour or weekly bar, runs one tick with a fresh usage fetch (at most every 15 seconds), so a fast-burning window is caught between timer ticks. flakelab's status line feeds it.
- **Added:** while `autoswitch.model` is unset, the default login counts the model limits its live sessions run, as recorded from their status lines, the way a session group does; an explicit setting still wins.
- **Fixed:** with a model counted, an active account that reports no window for it (a Pro login when Fable is counted) hands over to an account that does and is below every bar (`model-missing`).
- **Fixed:** `tycswap config set autoswitch.model none` is refused with a pointer to `unset`, and a stored `none` counts nothing; before, it counted a model named "none" that no account reports, which blocked every automatic switch.

- **Added:** `github.com/tyclab/tycswap/desktop/tray` gives other Go programs the native tray (icon, menu, tooltip, notifications) without account APIs, with `Name` and `Identifier` for their own product and Windows power, display and session events through `OnSystemEvent`; see [Native tray adapter](README.md#native-tray-adapter).

- **Fixed:** Ultra accounts (formerly Max 20x) remain eligible for Fable, model routing and recovery after Anthropic removes their five-hour limit. Decisions follow reported windows during the staged rollout; weekly, model and any remaining five-hour limits still apply.

- **Changed:** the Opus / other group leaves Fable-capable accounts to Fable work. Its auto-switch ranks accounts that cannot run Fable first under either strategy, and when the group sits on an account that can, it hands over to one that cannot as soon as that one is below every bar (`switch` trigger `reserved`, `no-switch` reason `reserved-no-target`, both under the usual cooldown). The default login and the Fable group are unchanged; `tycswap claude` already preferred those accounts.
- **Fixed:** the tray repaints one at a time, so after **Check for updates** the menu and panel show every update the checks found; before, the two checks' repaints could overlap and leave the older layout in place.
- **Added:** `tycswap claude` selects an account for each model request using compatibility and fresh quota, supports model changes within the running conversation, and keeps separate credential profiles for simultaneous conversations. Request reservations protect streamed responses and subagents from conflicting account switches.
- **Fixed:** purge checks managed launches and native group sessions before and after confirmation, removes group Keychain credentials, and preserves coordination lock files during deletion.

- **Added:** `tycswap groups release fable|opus` (and **Release account** in the group menu) returns a group's account to the shared pool once its sessions have exited, so the default login and the other group can rotate onto it. The group's newest credential is saved first.

- **Fixed:** backspace in the terminal dashboard's **Add account from token** form removes a whole character, so "ä" or "日" no longer leaves a broken byte behind.

- **Fixed:** two slots of one login in different organisations: the live slot is the one whose credential Claude Code holds, also after Claude Code refreshed that token itself or rewrote `~/.claude.json`; `switch` to that slot repairs the config.
- **Fixed:** when the active account's usage is not fetched, the tray, dashboard, `list --json` and the engine's events say why, and the log records each change of reason.
- **Fixed:** the auto-switch engine keeps nothing between ticks: failover counting, the idle hold and the model-name check live in the state file, so `auto --once` under a timer, the loop and the app's hosted engine behave the same and survive restarts. Once an idle hold has run out, candidates are polled again, so the failover it falls through to has a target.

- **Added:** guided session-group management and Claude/Codex import/export in the shared zsh menu, accessible through **Interactive menu…** in the web dashboard and tray.
- **Fixed:** opening the web dashboard from the menu reuses the running app; `web --reuse` offers the same behavior without holding the terminal open.
- **Fixed:** signing in again with `add --login --switch` activates new credentials for an already-active account. Account management exposes sign-in renewal and saved-login activation.

- **Fixed:** Windows account setup receives real console input/output, so its interactive menu stays open when launched from the tray or web dashboard.

- **Fixed:** tray-launched account setup loads the user's login shell on WSL and Linux, so native Claude installations and user-installed Codex remain on PATH. Expired group credentials stay visible between polls; the dashboard no longer promises retries for expired logins, rejected refresh tokens, or past retry timestamps.

- **Changed:** terminal menus reuse flakelab's zsh prompt library, including filtering, editable input, visible answers and copyable commands. The Go renderer remains a fallback when zsh is unavailable.
- **Added:** incomplete account-management and config commands ask for missing arguments at a human terminal. Scripts, JSON, complete commands and existing defaults retain their behavior.

- **Fixed:** release builds use the patched toolchain that `go.mod`'s `toolchain` line pins, with the HTTP/2, crypto/x509 and net/http security fixes the vulnerability check requires.
- **Added:** a searchable human action menu on bare `tycswap`, also available as `tycswap menu`, with browser sign-in, account management and settings. It works while the tray runs; scripts and explicit CLI commands retain their existing behavior.
- **Added:** Add account in the web dashboard and tray opens guided setup. The Windows tray targets its WSL distro and can receive a setup request from the web page. First-time Codex accounts appear without restarting the dashboard.
- **Changed:** tray rotation tuning is under Advanced, with concise setting help and no duplicate source text. Switching thresholds are unchanged.

- **Changed:** the Windows tray separates each table from its details with a divider line and frames the account details and the setting description.

- **Changed:** in the Windows tray, double-click an account (or press Enter) to switch: a confirmation lists each destination (default login, Fable, Opus/other), and blocked destinations show why. The Switch group list and the Use this account button are gone.
- **Changed:** the Windows tray panel fits its content. Every size derives from the font, as on a web page: columns, buttons, tabs and the settings selector fit their text, spacing follows the line height, account names are no longer cut off, and tables are as tall as their rows. Open dashboard sits beside the version.
- **Fixed:** the Windows tray's Settings tab opens with the selected setting in view, and moving the selection no longer leaves stale highlight fragments in a row.

- **Changed:** the Windows tray opens a compact Accounts / Settings panel. Each account appears once with separate quota columns, clickable sorting, focused reset details and an explicit destination for switching. Active accounts retain bold blue text and an aligned checkmark in either app theme.
- **Added:** tray and dashboard settings share the same validated settings API, with shared defaults, Fable and Opus/other scopes. Reset removes a group override; model limits follow the group's sessions. Flakelab-managed automation is labelled as managed, with its timer cadence distinguished from tycswap's continuous-loop interval.
- **Fixed:** group target previews apply startup compatibility when no sessions are running, matching the switch guard. Accounts excluded only from automatic rotation remain available for explicit manual switches.

- **Added:** independent Fable and Opus/other session groups, shared-account rotation within each group, explicit restart/resume migration preserving native history, and credential ownership guards across group, default and legacy profiles.
- **Added:** one dashboard group selector, clickable quota sorting, labelled compact tray accounts, and a session guide. Group-specific model limits also govern shared usage polling.
- **Added:** reviewed Claude/Codex saved-context handover after confirmed limits, compatible rotation and a configurable wait (30 minutes by default). Managed hooks, workspace editing ownership and uncertain-launch reconciliation protect the transfer; ordinary Codex terminal errors alone do not support automatic detection.

- **Fixed:** the Windows tray follows the Windows app theme, updates after theme changes, and preserves native high-contrast rendering. The dashboard adds Auto, Light and Dark appearance choices.
- **Fixed:** dashboard account rows show the usage fetch time, next scheduled attempt, and failed or rate-limited refreshes alongside retained measurements.

- **Fixed:** automatic rotation requires reported usage for each counted model before selecting a target, including 5-hour triggers and failover. With no compatible target it keeps the current account. The dashboard explains missing model data; disabling model counting retains ordinary quota-based rotation.

- **Changed:** active account rows in the Windows tray use bold text and the dashboard's theme-appropriate blue accent instead of disabled gray, while remaining non-clickable and aligned with the other account rows. The macOS tray's active account title is also bold with the same accent.
- **Changed:** the dashboard's Next best panel compares weekly, counted model-weekly, then 5-hour usage before account number. Only enabled model limits count. Full accounts stay below usable ones, with those whose full windows reset within five hours first among blocked accounts and clearly labelled. Soonest-reset mode retains its reset-time priority.

- **Fixed:** Codex usage stuck after an upgrade now recovers without clearing the cache: old schedules that deferred polling until a reset days away are retried within the cache trust window. “Add current Codex login” requests fresh usage while preserving request backoff and in-flight claims. Codex automatic and best-account switching no longer rank expired measurements.

- The dashboard guide says why macOS refuses a release binary downloaded in a browser and how to lift the quarantine.
- `docs/reference.md`: the exit-status table no longer says Ctrl-C always exits `130`; `web` and `app` exit `0`.
- **Fixed:** `tycswap run` refuses an argument a Windows `claude.cmd` shim cannot take before preparing the session profile.
- **Fixed:** on Windows, the Claude Code version check and update no longer open a console window when the tray application runs them.
- **Fixed:** in Git Bash (mintty), the API-key switch prompt reads the answer typed in the terminal instead of refusing it as "Not a terminal"; a pipe or `/dev/null` is still refused.
- **Fixed:** a live credential that differs from its slot backup only in JSON encoding or MCP server logins no longer reads as a different credential, so the active usage fetch stops warning "provenance unknown" for setup-token accounts.
- **Fixed:** `tycswap run` and `tycswap env` drop `CLAUDE_SECURESTORAGE_CONFIG_DIR`, as `add --login` already did: Claude Code keeps credentials under that dir instead of the session profile, and in the live login's default storage when it is set but empty, so a pinned session could read or overwrite the live account's login. `env` now unsets it even when it is empty.
- **Fixed:** a slot backup no longer keeps the MCP server logins (`mcpOAuth`, `mcpOAuthClientConfig`) of the live file it was taken from. A slot stored before they were split off kept them, an inactive account's token refresh wrote them back, and `tycswap run` seeded them into its session profile; every backup write now stores the account part and every read sets them aside (DESIGN A59).
- **Fixed:** with no `HTTPS_PROXY` or `HTTP_PROXY` set, as for `tycswap app` started at login, OAuth, usage, Codex and update requests use the system proxy (macOS `scutil --proxy`, Windows Internet Settings) with its bypass list, instead of going direct and failing behind a proxy set by a configuration profile or group policy; `NO_PROXY` applies to it too and loopback is never proxied (DESIGN A58).
- **Fixed:** on Windows, taking a Claude Code lock right after another process released it no longer fails with "Access is denied": a lock directory pending delete counts as held and is retried.
- **Fixed:** `status` and `list` report a busy store lock. On a roster that still needed the organization backfill, they read a store another tycswap process held as empty, showing the live account as "(not managed)" and listing no accounts (DESIGN A57).
- **Fixed:** on Windows, replacing a store file while another reader of it is open (the status-line rebuild reads `sequence.json` while a roster write replaces it) no longer fails with "Access is denied": the atomic rename is retried for about half a second.
- **Fixed:** `add --login` no longer passes `CLAUDE_SECURESTORAGE_CONFIG_DIR` to the login, which could store it into the live login's Keychain item or credential file, and its cleanup also deletes the scratch profile's API-key Keychain item that a managed `forceLoginMethod` of `console` creates. When `--slot` moves the live account or overwrites its record, `activeAccountNumber` follows it or is cleared instead of naming a deleted slot (DESIGN A56).
- **Fixed:** a switch holds Claude Code's storage-write lock (`.storage-write.lock` in the config home, or in `CLAUDE_SECURESTORAGE_CONFIG_DIR` when set, where the credential-refresh lock now follows too), so an MCP login Claude Code saves mid-switch is no longer lost or written back over the new account; Claude Code's credential-refresh lock is taken over only after 60 s (storage-write 15 s, config 10 s), not after 10 s while Claude Code may still hold it; and Ctrl-C releases the Claude Code locks the process holds instead of leaving them for Claude Code to wait out (DESIGN A55).
- **Added:** `statusline.json` in the store for Claude Code status lines: each account's label and last measurement (5h, 7d and per-model windows, integer epochs), keyed by `email|organizationUuid` as in `~/.claude.json`. Rebuilt whole after every switch, roster change and usage merge; it never holds a key or token, a failure to write it never fails an operation, and `tycswap migrate` does not copy another tool's. See "Status line integration" in the README (DESIGN A54).
- **Fixed:** on Windows, `add --login -- …` and `tycswap run -- …` run Claude Code installed by npm (`claude.cmd`) from a path with a space, such as a user profile named `First Last`, when an argument also holds a space. cmd.exe stripped the quotes off the command line and ran the path only up to its first space; tycswap now quotes the line for cmd.exe itself, for every claude and codex `.cmd` it starts.
- **Fixed:** with the tray app and a command logging at once, one no longer writes into the log file the other rotated away, and on Windows the open log no longer blocks its rotation or deleting the store. A shell pinned to a removed session profile is unpinned also when the store's path runs through a symlink or a Windows short name. The dashboard serves its script, stylesheet and icon with fixed content types, not the ones the Windows registry records.
- **Fixed:** the Windows tray icon comes back after Explorer restarts. Explorer recreates the taskbar empty and asks every program to add its icon again; the tray added its icon only at start, so after an Explorer restart it was gone until the app restarted, while the app kept running unseen. It now adds the icon again with its current tooltip and icon (DESIGN A52).
- **Fixed:** on Windows, a Ctrl-C while `tycswap app` or `tycswap app --remote` is starting, before its tray icon shows, ends it; the tray kept running and ignored every later Ctrl-C. When adding the icon again after an Explorer restart fails, the tray keeps the icon the taskbar may still show instead of destroying it (DESIGN A52).
- Complete the model-window controls on Auto and Settings: Off/All/Selected, stable drafts and focus, empty-selection Reset, and stale-state rejection across saves. Tray percentages now honor selected model names instead of counting every model window.
- `TYCSWAP_AUTO_MANAGED_BY` protects externally scheduled auto-switch: the dashboard server rejects hosted-engine starts and remembered resume, and dashboard/tray controls show the owner and disable startup.


- Fixed storage transaction isolation: Claude's lazy roster migration now takes the writer lock and re-reads after acquisition; Codex registry and snapshot writes reuse a lock only through an explicit transaction view, never because another goroutine holds it.
- `add --login` selects subscription mode and refuses `--console` before launch. Failed scratch-Keychain cleanup is reported and retried on the next login; shared Console keys and live credentials remain untouched.

- The model windows auto-switch counts (`autoswitch.model`) are chosen beside their bar. The key was the last of eleven in the registry, so `tycswap config`, the TUI's Settings screen and the dashboard's Settings tab listed it at the bottom, eight rows below `autoswitch.modelThreshold`, the bar that applies only to the windows it names; it now sits between the 7d threshold and the model threshold. On the Settings tab it is a switch for every per-model window the accounts report (*Fable*) and *All models* instead of a text field to type names into; a name the saved value carries that no account reports keeps a switch of its own, ticked, so a save never drops it, and *Save* with nothing ticked resets the key. With no model window reported and no name saved, the row keeps the text field. The "limits ignored" warning's tooltip points at those switches (DESIGN A49).
- **Fixed:** Ctrl-C ends `tycswap web` and `tycswap app` with 0 and lets them clean up. The program-wide Ctrl-C handler, which prints `Operation cancelled` and exits 130 for every other command, received the signal beside the servers' own and won, so the app's remote token file stayed behind and an engine's Codex switch in flight was cut off; the two servers now claim the signal while they serve, their context ends the serve loop and their deferred work runs. v0.7.1's note said Ctrl-C already ended `tycswap web` with 0; only SIGTERM did (DESIGN A48).
- **Fixed:** `tycswap codex disable`, `enable` and `remove`, and the terminal dashboard's Codex disable and remove, hold the Codex store lock as a Codex switch does. They wrote through the store's own lock, which a process then skipped while another of its goroutines held the lock, and the usage refresh holds it around its network call: a remove in the terminal dashboard during a refresh of the same account deleted the slot, and the refresh then wrote the refreshed token back under the removed account's key, a live credential file for an account that no longer existed. Every Codex verb now waits up to 10 s for a holder, in this process or another, and refuses when the store stays busy; the browser dashboard's own wrapper around disable and remove is gone, since the switcher holds the lock for every caller (DESIGN A48).
- A busy Codex store is a lock error for every Codex verb (409 on the dashboard's API); a Codex switch or add reported it as a switch error (500 on the API). `codex disable`, `enable` and `remove` now report `Another tycswap process is using the Codex store; try again.` like the other Codex verbs, instead of the store's own `Failed to acquire lock` line (DESIGN A48).
- `tycswap web` ends with 0 when SIGTERM stops it, as `tycswap app` does; it ended with 130, which a service manager reads as a failure (DESIGN A48).
- **Breaking:** a bare `tycswap` in a terminal starts the tray application in the background and gives the prompt back; the full-screen terminal dashboard it used to open is `tycswap tui`. A bare `tycswap` from a script or pipe is still the `no command given` usage error, and `tycswap menubar` now names `tycswap app` (DESIGN A40).
- `tycswap app`: the dashboard as a menu-bar (macOS) or notification-area (Windows, Linux) application. The icon shows the active account and its fullest window (`⟳` while auto-switch runs); the menu switches accounts in one click (more than ten in a submenu), adds the login Claude Code has, turns auto-switch on and off (naming each window's threshold), counts or ignores the per-model windows, registers start at login, checks for updates and opens the dashboard; notifications report auto-switch's moves and quarantines and an account reaching a window's threshold. A badge (a dot, or the count on macOS) means a newer tycswap or Claude Code waits; the tray installs it after asking and restarts itself after its own update. Auto-switch that was on when the app quit is on again when it starts (`autoSwitch` in `ui_prefs.json`). The tray shows the dashboard's state, Codex accounts and the Codex engine included (DESIGN A47). One app runs per machine (`app.lock`), and `tycswap purge` refuses while it runs. The icon is tycswap's octopus in the accent colour's shades (DESIGN A35–A44).
- `tycswap upgrade`, and the tray's and the dashboard's install, replace a release binary that tycswap can replace (it can write the directory and the file and owns the file) with the newest release's build for this machine: downloaded over https, refused unless the release's `SHA256SUMS` has exactly one matching line, renamed over the running file (on Windows the old `.exe` is moved aside and removed at the app's next start). Checkout builds and go-installed binaries keep their own way, and a release binary a package manager installed (the Nix store, a Homebrew Cellar, Scoop, WindowsApps, or started through a symbolic link) is left to it, with a hint that names it (DESIGN A24, A36).
- **Fixed:** release binaries, and the ones package managers build from a release, were taken for checkout builds and told "git pull && make install" by `tycswap upgrade`, the update notice and the dashboard's Updates card (and the new tray's Updates rows). The build is now recognised from what its build info records for certain and the version linked into it, not from build flags Go leaves out (DESIGN A24).
- `tycswap app --remote http://127.0.0.1:<port> --token-file <path>`: the Windows tray for the app running in a WSL distro (`tycswap app --headless --port <port>` there, best as a systemd user service). The distro's app writes a per-start token to `remote.token` beside its data; its dashboard accepts that token as a bearer on the API and hands out one-time dashboard URLs on `POST /api/launch` (DESIGN A45).
- Releases: every `v*` tag builds the Linux, macOS and Windows binaries with `SHA256SUMS` in GitHub Actions and attaches them to the tag's release (a draft when there is none yet); the macOS binaries are built on a Mac, with cgo for the menu-bar tray (DESIGN A12 as amended by A35). The binaries are not code-signed. CI vets and builds everything on Windows and macOS too, and runs the whole suite there (DESIGN A35).
- `tycswap web` drives Codex accounts too, on a machine that has them when it starts. The account table lists them under a Codex heading after the Claude accounts, with their 5h and 7d windows, *Switch*, *Disable* / *Enable* and *Remove*, the terminal dashboard's actions on a Codex row; *+ Add current Codex login* stores the account the codex CLI is signed in with, and a switch that leaves codex sessions running names their PIDs. The Auto tab's Start runs the Codex engine beside the Claude one, built and ticking exactly as in `tycswap auto` (its bar is `autoswitch.codexThreshold`, or the 7d threshold when that is 0, fixed for the run; the slider leaves it), with a tile of its own and its switches and errors in the event log tagged `codex`. The state document's rows gain the Codex accounts (`provider` `codex`, key `codex:<n>`), `auto.codex` describes the Codex engine (null without Codex accounts), and an engine event carries `provider` only for a Codex tick, so the existing JSON is unchanged; the account routes take `codex:` keys for switch, disable, enable and remove, `POST /api/accounts/add` takes `{"provider": "codex"}`, and alias, move and swap stay Claude-only. `tycswap app` builds the same dashboard: its menu lists the Codex accounts under a Codex heading, a click switches one by its key (locally and from a remote tray) and names the codex sessions still running, a Codex auto-switch is notified as one, the auto-switch row names the Codex bar, and the resumed auto-switch starts both engines (DESIGN A47).
- An API-key account may carry a base URL: `tycswap add-token --base-url URL` (the TUI's and the dashboard's add-token forms have the field too) stores the key as that endpoint's, whatever it looks like, and a switch onto the account points Claude Code at it. Such a switch stores no key in Claude Code's credential store; it writes `env.ANTHROPIC_BASE_URL` and the key as `env.ANTHROPIC_AUTH_TOKEN` into Claude Code's `settings.json` and removes `env.ANTHROPIC_API_KEY` (which Claude Code would send to the endpoint as well), after recording what those keys held in `claude-settings.prev.json` in the backup root, and a switch onto any other account (`--force` and the fresh machine included) puts exactly that back and leaves every other key of the file as it is now. It warns, by name, when an `apiKeyHelper` in `settings.json` or `ANTHROPIC_API_KEY` in the environment would still send a second key. A switch that fails puts both files back. The approval prompt names the URL, `list` and `status` show the host, their `--json` rows and `export`/`import` carry `baseUrl`, and `purge` says when it deletes the record (DESIGN A46).
- Auto-switch judges each usage window against a threshold of its own: `autoswitch.fiveHourThreshold` (default 85) for the 5h window, `autoswitch.sevenDayThreshold` (97) for the 7d window and `autoswitch.modelThreshold` (95) for the per-model weekly windows `autoswitch.model` counts, each 50–100, where 100 means never move before that window is full. The 5h window bursts (parallel subagents can fill it between two polls), so its bar is the lowest; the weekly windows creep and can run close to full. The costliest window over its bar decides (the week, then a model's week, then the 5h window) and the switch names it (`axis` in `auto --json`, `(proactive, 5h)` in the line); a candidate is judged on that window, a spent week is never a target, `best` ranks by weekly headroom, and the poll cadence keys on the lowest bar in force. The TUI's `t` adjustment and the dashboard slider move the 7d bar; the TUI summary and the dashboard's Next best name every bar and mark a row at threshold when any window reached its own bar. The Codex engine keeps its single bar, the worse of its windows against `autoswitch.codexThreshold`, which now falls back to the 7d bar (97 by default, or the value an old `autoswitch.threshold` seeds) instead of the removed single threshold. **Breaking:** `autoswitch.threshold` and `tycswap auto --threshold` are replaced by the three settings and `--five-hour-threshold`, `--seven-day-threshold` and `--model-threshold`; a `settings.json` that still has `autoswitch.threshold` keeps working, its value seeds the 7d bar, and `config unset autoswitch.sevenDayThreshold` removes both keys (DESIGN A34).
- A switch onto an API-key account needs the user's approval, and auto-switch never makes one. Such a switch changes how Claude Code authenticates (a key billed per token instead of the subscription login), and a session that is already running keeps its old login until it is restarted. `switch <n>` onto an API-key account prints what changes and how many Claude Code sessions are running, then asks `[y/N]`; `--yes` (`-y`) answers for scripts, a run whose stdin is not a terminal is refused at once, every refusal exits 1, and `--json` switches only with `--yes`. The dashboard's *Switch* confirms first; the TUI and the dashboard's *Force switch* refuse and point at `tycswap switch <n>`. The switch itself refuses an API-key target without that approval, so no caller can skip it, and an approval is used up by the switch it was given for. After the switch the note says to restart the running sessions. Auto-switch, the bare `switch` rotation and `switch --strategy` rotate between subscription accounts only, even when all are at their limit, and leave an active API-key account alone. **Breaking:** `autoswitch.includeApiKeyAccounts` and `tycswap auto --include-api-key-accounts` / `--no-include-api-key-accounts` are removed; a `settings.json` that still has the key loads as if it did not, and `config set` refuses it as unknown (DESIGN A33).
- Auto-switch orders the accounts that qualify by earliest weekly renewal by default: `autoswitch.strategy` defaults to `soonest-reset` instead of `best`, so quota is spent where it comes back soonest and an account whose weekly window is about to renew is not left idle. A `settings.json` without the key (including a store copied from claude-swap) follows the new default; one that sets `best` keeps it, and `tycswap config set autoswitch.strategy best` restores the old order. `tycswap config`, the TUI's Settings screen, the dashboard's Settings tab and Guide show the new default (DESIGN A32).
- CI: a GitHub Actions workflow runs `make fmt`, `make vet` and `make test` on every push to `main` and every pull request. Until now the suite ran only on a developer's machine; the flakelab build of a release skips it.

- `tycswap web`: the "limits ignored" warning's tooltip says where model windows are counted: the *Count model limits* switch on the Auto tab, or `autoswitch.model` on the Settings tab. It still sent the user to the Auto tab for `autoswitch.model`, which moved to the Settings tab with the rest of the editor.
- On macOS, a switch onto an API key keeps the key readable when an oversized MCP credential falls back from Keychain to the credentials file. If the managed-key fallback cannot be saved, the switch fails before replacing the original OAuth credential.
- On macOS, a switch onto an API-key account (also `--force`) that fails after storing the key in the Keychain, because `~/.claude.json` could not be updated, no longer leaves the key there. The switch rolls the credential back only after a write that succeeded, so nothing removed it: from a subscription login the key stayed in the Keychain beside the login, and from another API-key account it replaced that account's key while tycswap still recorded that account as active. The failed write now puts the Keychain item back as it was, the previous key or none; a previous key held in `primaryApiKey` alone goes into the item, so it stays live; and when the item cannot be put back, the error says the new key is still there. To know what to put back, the switch reads the item first; when that read keeps failing, the key goes to `~/.claude.json`, as when the Keychain cannot store it. A rollback onto an API key keeps the key it restores. Outside the Keychain such a failure already wrote nothing (DESIGN A29).
- An account at the limit of a window that resets more than an hour out no longer reads as `usage unavailable` from an hour after its last fetch until that reset. Such an account (for example an inactive one whose per-model weekly window is at 100% while `autoswitch.model` is `all`) was not polled again before the window reset, days later, while its measurement stopped being trusted after an hour: `list --json` and `status --json` reported `usageStatus: "unavailable"`, the dashboard showed *usage unavailable*, `list` printed the old numbers with an age note and did not refetch, and the auto-switch engine could not rank the account. An account at its limit is now polled again at least every 57 minutes until its reset (DESIGN A31).
- Accounts at their limit that one pass fetched together (the auto-switch engine's full refresh while the active account nears the threshold, or a read that found them all due or without a plan) no longer all fall due at the same moment 57 minutes later. The engine fetches one due candidate per tick, so all but the first read as untrusted for a tick or more past their due time, to the engine and to views that only read the store, such as `tycswap tui` while its auto-switch view is open. The park of an account at its limit now ends a random 0–10% early, 51 to 57 minutes after its fetch, so such accounts mostly fall due on different ticks; it never ends later, so the measurement is still trusted when its poll falls due (DESIGN A31).
- Dashboard fixes: Guide contents links keep the Guide open and scroll to the requested section, including after a reload. Native Claude Code update checks respect `autoUpdatesChannel` in the user's `settings.json` (including `CLAUDE_CONFIG_DIR`), and an update only reports success after the advertised version is verified as installed.
- `tycswap web`: two new tabs and more on the first page, for parity with the reference dashboard. **Settings** lists every `settings.json` key `tycswap config` knows with a control of its type, its range, default and current value, when a saved value takes effect, and *Save* / *Reset* per key (the editor used to be a card on the Auto tab, which keeps its live slider and links there). An **Updates** card and a header pill show a newer tycswap release and a newer Claude Code (from the installer Claude Code was set up with: native, npm, Homebrew or WinGet) and install either after a confirmation, with the installer's output; the server checks at start and every six hours, *Check now* checks again, and a failed check keeps what it knew and names the error. A **Guide** tab explains slots, windows, the threshold, getting started, switching, Auto, Settings, Sessions, Updates, Codex, the commands, troubleshooting and where the data lives. The Accounts card shows a callout when Claude Code is signed in with an account that is not stored yet and has *Add current login* as its main button (no confirmation); a notice above the accounts names an `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_BASE_URL` set in the server's environment or in Claude Code's `settings.json` (names only). The Accounts and Updates cards fold, remembered in `ui_prefs.json` under the backup root (`POST /api/ui/folded`). New routes: `POST /api/updates/check`, `POST /api/updates/apply`, `POST /api/ui/folded`, all behind the cookie and CSRF checks; the state document gains `currentLogin`, `authOverrides`, `updates` and `ui`. New packages `internal/ccversion` (the Claude Code check) and `update.Checker.Latest` (the release check that reports its error and refreshes the passive notice's cache).
- `tycswap tui` has a Settings screen: `c` on the dashboard, or the menu's "Settings…" row. It lists every `settings.json` key under its section with its effective value, a `(default)` marker when the key is not set, and the highlighted key's help, range or choices and default; `enter` edits the key with a control matching its kind (a bool toggles, a choice cycles, a number or string is typed), `u` resets it to its default, and every change is validated and written at once through the same path `tycswap config set` and `unset` use, one at a time. A refused value shows its message without writing; a saved threshold moves the dashboard's bar tick. The engine reads the file when it starts, so a change applies when the auto-switch screen is next opened (or `tycswap auto` next starts), and the screen says so; the auto-switch screen's `t` adjustment stays session-only and its hint now points at Settings. This lands beside the browser dashboard's Settings tab, which edits the same file (DESIGN A28).
- `tycswap config set` refuses `nan` for a number setting with the usual `must be between` message; it used to pass the range check and fail in the JSON encoder.
- `tycswap --version` of a `go install github.com/tyclab/tycswap/cmd/tycswap@vX` build prints vX, read from the build info, instead of `0.0.0-dev`; the update notice and the dashboard's Updates card no longer offer such a build the release it already is. Builds with an injected version and checkout builds are unchanged.
- Security: a switch no longer logs the MCP servers out. Claude Code keeps its MCP server OAuth tokens in `~/.claude/.credentials.json` under `mcpOAuth`, keyed by server rather than by account; a switch (manual, `--force`, auto, or `add --login --switch`) now writes the target account's stored credential with the live `mcpOAuth` carried over it, and `add`, the switch-time backup, the unclaimed stash, the active refresh write-back and `export` store or ship the account part only, so MCP logins neither flip with the account, go stale in a backup, nor travel in an export. `trustedDeviceToken` stays with the account. Rollback still restores the exact pre-switch bytes.
- An API-key seat no longer loses its key or its MCP logins. On such a seat Claude Code writes `~/.claude/.credentials.json` holding only the MCP server logins when one is signed in to; tycswap read that file as the live OAuth login, so a switch away stored it in the API-key slot in place of the key, the switch back cleared the key and left no working credential, `status` and `list` showed the account as `no credentials`, and `add` stored the MCP data as a new subscription account. A credentials file or Keychain item holding nothing but seat-wide keys (or `{}`) is now no login: the managed key behind it is the live credential for the switch-time backup, `add`, `export`, `status` and `list`, and with no key behind it a switch away refuses as for an empty credential. A switch onto an API-key account keeps the seat-wide keys in the credentials file (or Keychain item) instead of deleting it, as Claude Code's own move onto an API key does. `mcpOAuthClientConfig`, the client secret an MCP server was added with (`claude mcp add --client-secret`), is seat-wide too: it is carried over every switch and left out of every stored or exported credential like `mcpOAuth`; a stored credential's own copy of either key is never written live, and `import` and the legacy keyring migration store the account part only (DESIGN A29).
- An API-key slot the switch-time backup had already emptied before that fix (it holds `{}`, or only the MCP server logins or client secrets, and its key survives in `.prev`) is no longer switched to. tycswap took the stored text for an OAuth login, wrote it live and cleared the managed key, so `switch`, `switch --force`, the rotation, the dashboard and the auto-switch engine reported success over a seat left with no working credential, and `export` shipped the `{}` as the account's credentials. A stored credential holding nothing but seat-wide keys now counts as no stored credential: `switch <n>` stops with `Account-<n> has no stored credentials` before the live login or the managed key is written, the rotation and the auto-switch engine skip the slot, and `export` leaves it out (DESIGN A30).
- A direct activation onto an API-key account (`switch <n> --force`, a fresh machine, or a live login no slot holds) no longer loses the key. It wrote back the copy of `~/.claude.json` it had read before writing the credential, which dropped what the key write had just stored there: `primaryApiKey` and the key's approval. Outside the macOS Keychain the seat was left with no credential while the switch reported success. In the other direction, a `--force` from a live API key onto a subscription account left the old key in `~/.claude.json`. The activation now reads the file again after the credential write, as the normal switch does (DESIGN A29).
- `list` no longer prints an empty "Running instances:" heading when the only live IDE lock has no workspace folders. Paths are shortened to `~` only when the home directory is followed by a separator (`/home/xavier` is no longer `~avier` for home `/home/x`); Windows compares case-insensitively.
- `tycswap migrate` resumes an interrupted copy: a rerun copies what is missing, verifies byte for byte what is there, removes a leftover temp file, and refuses only when a path differs from the old store or is not from it. A rerun after a complete copy is a verified no-op.
- Hardening: atomic writers fsync the temp file and the directory, and config backups are written atomically. `settings.json` and `mappings.json` updates hold a lock (`.settings.lock`, `.mappings.lock`) so concurrent commands no longer lose each other's change. `go.mod` pins `toolchain go1.25.14`; `golang.org/x/mod` is raised to v0.40.0 (GO-2026-6179, GO-2026-6180; tycswap does not call the affected code); `make vuln` runs govulncheck.
- Security: strings from exports, APIs and other tools' files (emails, aliases, organization/workspace names, IDE paths) are printed without C0/C1/ESC control characters in `list`, `status`, the dashboard and the Codex commands; `--json` output carries them as stored. `env --shell pwsh` doubles U+2018–U+201B as well as `'`. `add --login` scrubs the auth override variables like `run`/`env`. `add-token` warns when the token is given on the command line, and the docs show the prompt and `-` instead. On Windows, `run` and `add --login` refuse cmd.exe metacharacters in arguments when `claude` is a `.cmd`/`.bat` shim.
- Security: every command refuses a store root not owned by the effective user, naming the path, and makes a root writable by group/other 0700 before it runs; when the mode does not change (a filesystem without POSIX modes, such as a Windows drive under WSL), it warns once on stderr and continues (POSIX). The store lock is opened without following symlinks and without truncation (0600). A stale Claude Code lock directory is broken by rename-then-remove with an age recheck, so two waiters can no longer both hold it; a lock found fresh after the rename is put back without replacing one a third waiter took meanwhile (`renameat2` with `RENAME_NOREPLACE` on Linux). Directories tycswap creates (credentials, `~/.claude`, export parents, lock dirs) are 0700 instead of 0777 before umask. The Claude and Codex HTTP clients no longer follow redirects (a 307 would have re-posted the refresh token); the Claude client caps success bodies at 1 MiB, requires a non-empty string `access_token` and 0 < `expires_in` < 1e7, and logs only the error code of a failed refresh, never the body.
- Security: an inactive account's token refresh (`list`, `status`, dashboard) now takes the store lock before the request, re-checks that the slot is still inactive with no live session, re-reads the backup, and refreshes only when its refresh token is unchanged, as the Codex side does; a concurrent switch or refresh can no longer be overwritten or have its token consumed. `run`/`env` no longer refresh a backup that shares its refresh token with the live login (slot is the current account, or the fingerprints match). `codex login` stores the live auth into its slot before codex replaces it.
- Security: `add` and `add --login` refuse a login whose email cannot name a file, since the email names the account's backup files (`a/../../../x` would name files outside the store): it must hold one `@` between a non-empty local part and domain, at most 254 bytes, and no whitespace, control character, `/`, `\` or `< > : " | ? *`; every real address, an apostrophe or a non-ASCII letter included, is accepted and stored under its raw name. `purge` applies the same check to every `sequence.json` email before it builds a path from one and refuses with the slot named. `import` keeps claude-swap's stricter address pattern for export files. `codex import` validates every row first (email, alias, accountKey) and refuses the file on a bad one; both imports store display fields without control characters.
- `tycswap migrate` copies a macOS Keychain item too large for the `security` command's stdin line (over about 2 KB, as the old tool stored through the command line) to the file tycswap reads for it instead of failing: `credentials/.creds-<n>-<email>.enc[.prev]`, `codex/credentials/<key>.json` or the session profile's `.credentials.json`, mode 0600; the report names the file. The legacy keyring migration does the same with the `.enc` file instead of retrying on every launch.
- Security: on macOS a Claude credential too large for `security -i`'s stdin line (over about 2 KB, reachable with `mcpOAuth` tokens) was passed to `security` on its command line, where `ps` shows it to every local user. The Keychain wrapper now refuses such a payload and the credential is stored in its 0600 file instead (backup `.enc`, `.enc.prev`, or the live `.credentials.json`); the Keychain stays in use for everything else.
- Security: `import` keeps only each account's `oauthAccount` from an export's `config` (a `--full` export included), so an export carrying `mcpServers`, allowed tools or hooks can no longer configure commands on the importing machine; an account without `oauthAccount` is refused. Members are matched exactly and the stored credentials are the bytes that were validated (a `CREDENTIALS` twin used to be stored instead); input over 8 MiB is refused. A switch with no live `~/.claude.json` writes `{"oauthAccount": …}` alone instead of the whole stored config, and a live `~/.claude.json` that exists but does not parse is an error for a switch and for `add-token` instead of being replaced by the few keys tycswap sets.
- `tycswap web [--port N] [--no-open] [--interval SECONDS] [--debug]` serves a browser dashboard on 127.0.0.1: Dashboard (accounts and their actions), Auto (a hosted auto-switch engine with its settings, Next best, quarantine and event log), and Sessions (running Claude Code sessions, including `run`/`env` profiles, with Stop). The printed URL carries a one-time token; redeeming it sets the port-scoped session cookie and hands the page its CSRF token in the redirect's URL fragment, so the browser tab that opened the URL is the only one that can drive the page (a reload keeps it, a new tab needs a fresh URL). Every API call needs cookie and token, mutations a same-origin request, and a foreign Host gets 421. Stop signals a session only after the process start time matches its session file. On Linux and macOS the launch token reaches the browser through a 0600 redirect page in a private directory, never a command line. Export and import stay on the command line.
- The auto-switch engine can retarget its model windows while it runs (`Engine.ApplyModels`), so the dashboard's *Count model limits* applies at once.
- Internal: JSON account listings carry `tokenStatus` when token status is asked for; it was ignored before. Build-time branding vars in `internal/brand` (see `docs/reference.md`, BUILD-TIME BRANDING).
- Security: Keychain service and account names holding a control character (CR, LF, NUL, DEL, C1) are refused before the `security` CLI runs, so a crafted name cannot inject a second command into `security -i`. `import` anchors the email check strictly (a trailing newline is no longer accepted, unlike claude-swap) and refuses whitespace or control characters in email and alias, emails over 254 bytes, aliases over 64 bytes and slots over 999999. Codex exports are written atomically (0600 temp file, then rename) like Claude exports; the log, the usage cache, lock files and session markers are created 0600 under 0700 directories.
- `purge` removes each account's retained `.prev` Keychain item as well as the current one; before, the `.prev` generation outlived the purge on macOS.
- `tycswap upgrade` installs `github.com/tyclab/tycswap/cmd/tycswap@latest`, and the update notice reads tycswap's GitHub releases; before, both pointed at the upstream project. A binary built from a checkout is told `git pull && make install` and nothing is installed. `update.ModulePath`, `update.Endpoint` and `update.ReleasesURL` are settable with `-ldflags -X`.
- **Breaking:** renamed to tycswap. The module is `github.com/tyclab/tycswap`, the binary `tycswap`, the store `~/.local/share/tycswap` (Linux/WSL, `$XDG_DATA_HOME/tycswap` when set) or `~/.tycswap` (macOS/Windows), the log `tycswap.log`, the macOS Keychain services `tycswap` and `tycswap-codex`, and exports are named `.tycswap`. There is no `cswap` alias and no fallback to the old store; `tycswap migrate [--dry-run] [--json]` copies an existing claude-swap store once and never changes it. The startup move of `~/.claude-swap-backup` is gone, and `purge` no longer removes that directory.
- `tycswap add --login [--switch]` runs `claude auth login` in a scratch profile and stores the second account without a logout; the live login stays untouched.
