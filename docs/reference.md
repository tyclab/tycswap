# tycswap reference

Commands: `tycswap help`; a command's own flags: its `--help`. Settings with
their defaults: `tycswap config --help`. This file holds what the binary does not print.

## Disabling an account

`tycswap disable` moves the account's logins in use and the sessions on its
Mythos login to other accounts, also with auto-switch off, and says what stays
and why. Disabling it again retries what stayed.

## Removing an account

`tycswap remove` deletes the account's saved default login, its Fable login and
its Mythos login, and empties the Fable store when that is on the account. The
live default login stays.

- It is refused, and removes nothing, while a session uses the account's default
  login, the Fable store on it, its Mythos login or its former session profile.
  For the first three the refusal names each login in use and its sessions, by
  session id or else by process id, and what frees it: `tycswap switch N` for
  the default login, `tycswap switch --store fable N` for the Fable store, and
  ending the sessions or moving them (`tycswap use`) for the Mythos login. The
  dashboard, the TUI and the menu give the same refusal.
- In some states a switch would be refused, and the refusal says only to end
  what uses the login: for the default login while no account can be read from
  the configuration file (`~/.claude.json`) or no login from the default profile
  (an account with a base URL needs none there), for the Fable store while
  sessions are recorded as readers of a recovered one.
- A `claude` started without tycswap counts for the default login and the Fable
  store until its status line has recorded it, then for the default login alone.
  An open IDE by itself does not count.
- Where nothing proves whose the default login or the login in the Fable store
  is, as after a sign-in by hand, a session on it counts for each account it may
  belong to, and the refusal says that the owner is not known.
- While the configuration file names the account, or no account can be read from
  it, `remove` also refuses without a proven use:
  - beside a session on the default login or the Fable store, unless that login
    is proven to be another account's;
  - beside a process without a link of its own, such as a `claude` started
    without tycswap, unless both are proven to be other accounts' and the
    account has no Mythos login.

  End the process. If it uses another account and the refusal names
  `tycswap switch N`, that is enough: the file then names that account. For a
  process without a link of its own `tycswap switch --store fable N` alone may
  not be.
- Beside sessions proven to be on other accounts' logins `remove` no longer
  answers "is held by default". `move`, `swap` and `add --slot` still do.
- Its usage row, its auto-switch entries and failure count, a Mythos choice made
  by hand, its place as the parked Fable store's ready account and what a held
  release of its former session profile recorded go with it. Was it the active
  account, none is recorded as active.
- Where one of these cannot be removed, the account stays removed, and the
  command and the log name what stays. After a removal from the dashboard or the
  TUI only the log does.

## A rejected login

Each of an account's logins is judged by itself. A default login counts as
rejected when the server refused it, in a usage read or an auto-switch run; a
Fable login when the server refused it; either also when its login file in use
holds no tokens; a Mythos login when its login file holds none.

- `tycswap switch` to a named account refuses a rejected default, Fable or
  Mythos login, with or without `--force`, and names the sign-in command.
  Without a name it skips an account whose default login is rejected and says so.
  Where only the login file in use holds no tokens, `tycswap switch N --force`
  onto its account installs the stored login.
- Storing a new login (`tycswap login`, `add`, `import`) ends the rejection at
  once, also with auto-switch off. After `/login` inside a session it ends once
  tycswap stores that login.
- While the default login is rejected, the account's usage is read with its
  Fable login, else with its Mythos login until that one's access token
  expires. Both stay in use and stay targets. `list`, `status` and the TUI show
  that usage beside the sign-in command; in `list --json` and `status --json`
  it is `usage` beside the `usageStatus` `relogin_required`, or `no_credentials`
  for a login file without tokens.
- In `list --json` and `login --list --json` a row's `logins.default` carries
  `rejected`: true where a switch to that login is refused for its rejection.

## An ended login

A browser sign-in records its end date. A default, Fable or Mythos login has
ended once the date of the account's saved login has come; one without a date
never does.

- `tycswap switch` to a named account refuses an ended login as it does a
  rejected one, with or without `--force`. Without a name it skips an account
  whose default login has ended and says so.
- Auto-switch, the refill of a parked Fable store, the withdrawal of a disabled
  account's logins and sessions and the choice of a Mythos login pass over it.
  `tycswap start` does not come up on an own login that has ended.
- A default login, Fable store or Mythos login in use keeps serving past its end
  date, new sessions included, until the server rejects it.
- "Next best" on the dashboard and in the TUI names an account whose default
  login has ended as one to sign in again. The dashboard and the tray offer no
  switch to it, and the menu's Mythos pickers and "Use for Mythos" offer no
  ended Mythos login.
- `list`, `status` and the TUI name the sign-in command and keep the account's
  usage. In `list --json` and `login --list --json` a row's `logins.default`
  carries `ended`: true where the end date refuses a switch to that login.

## What the dashboard names as next

"Best candidate", "next pick" and the order "Next best" name the accounts the
auto-switch run would take once the default login in use is at its limit.

- Beside a scheduler named in `TYCSWAP_AUTO_MANAGED_BY` an account whose model
  allocation lacks a model that a session on the default login runs is left out.
  Without that name the labels ignore allocations, as do the run the dashboard
  hosts and the `tycswap auto` loop.
- Unless the dashboard hosts the run, an account that does not run Mythos is
  left out while a Mythos session keeps the default login on accounts that do.
- With room left, an account left out for either reason follows the others, with
  a dash for its rank.
- The next account of the Fable store is never one allocated away from Fable.
- The labels stay where auto-switch does not move: while it is off, while a
  switch by hand holds it, and while an API-key account or no managed login is in
  use.
- A move before the limit can go to another account: it asks for more, such as
  a target below every threshold.
- "Switch now" and `tycswap switch --strategy best` ignore allocations. "Next
  best" in the TUI ignores allocations and the models of the sessions.

## Where the store is

| Platform | Store | Credentials |
|---|---|---|
| Linux, WSL | `$XDG_DATA_HOME/tycswap`, default `~/.local/share/tycswap` | files in the store |
| Windows (tray only) | `%USERPROFILE%\.tycswap` (`remote.lock`, `app.log`, `app.log.1` only) | none (leaves any Windows store alone) |

tycswap runs on Linux and in WSL; the Windows build is the remote tray alone
(`tycswap app --remote URL --token-file PATH`). Credential files are not
encrypted. A relative `XDG_DATA_HOME` is ignored. On Linux and WSL tycswap
refuses a store another user owns, and tries to make one that group or others
can write mode 0700; when the mode does not change, it warns and uses the
store.

| In the store | What it is |
|---|---|
| `sequence.json` | the accounts and their slots |
| `settings.json` | settings (`tycswap config`) |
| `credentials/`, `credentials-fable/` | each account's default and Fable login (files) |
| `fable/`, `mythos/`, `links/` | the Fable store, each account's own logins (including Mythos logins) and the per-session links of `tycswap start` |
| `cache/` | usage measurements and each account's model catalog answer |
| `statusline.json` | account label and quota for status lines, see below |
| `tycswap.log` | the log, rotated at 1 MB with three backups |
| `codex/` | the Codex accounts, with their own lock |
| `agy/` | the Antigravity (`agy`) accounts, with their own lock; quota is read via `agy usage --json` in a private `0700` temporary `HOME` with `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` (about 2–3 s per uncached call; verified on Linux/WSL; live desktop Linux keyring reads and writes require `secret-tool`: without it reads fall back to the token file and a switch stops) |

Every change made by hand adds a log line `<change> by <actor>`, for example
`... by cli(pid=1234,...)`.

## Environment

| Variable | Effect |
|---|---|
| `XDG_DATA_HOME` | parent of the store on Linux and WSL |
| `CLAUDE_CONFIG_DIR` | Claude Code's config home; tycswap reads and writes the login there |
| `CODEX_HOME` | the codex CLI's home, default `~/.codex` |
| `AGY_CLI_FORCE_FILE_TOKEN_STORAGE` | when `true`, matches `agy` by storing and reading only `~/.gemini/antigravity-cli/antigravity-oauth-token` without touching the OS keyring |
| `AGY_UNIFIED_LOGIN` | when `true` (or `1`, `yes`, `on`), the live Agy login is read from `~/.gemini/antigravity-cli/antigravity-oauth-token-unified` before `antigravity-oauth-token` (the OS keyring, when `agy` uses one, is still read first), and a switch writes that file too |
| `NO_COLOR`, `FORCE_COLOR` | colour off, colour on; `NO_COLOR` wins |
| `TYCSWAP_NO_PROMPT` | a nonempty value disables the automatic menu, missing-argument prompts and interactive start placement prompts. You can still run `tycswap menu` |
| `TYCSWAP_REMOTE_TOKEN_FILE` | path to the dashboard's `remote.token` for `tycswap app --remote` when `--token-file` is omitted |
| `TYCSWAP_PLACEMENT_BROKER` | path of a program that puts a placement question to the user for `tycswap start` |
| `TYCSWAP_SPEND_ARCHIVE_DIR` | Linux: an absolute folder of archived transcripts that the dashboard's Spend & Pace tab counts beside this box's own; unset, it counts this box's only |
| `TYCSWAP_AUTO_MANAGED_BY` | set for `tycswap web` or `tycswap app` to the name of the timer that runs `tycswap auto --once`: the dashboard then hosts no auto-switch engine of its own |

The sign-in commands (`tycswap add --login`, `tycswap login`) drop the variables
that make `claude` bypass the account login: `ANTHROPIC_API_KEY`,
`ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN`,
`CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR`, `CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR`.
`tycswap start` does not drop them: while one of them, `CLAUDE_CONFIG_DIR` or a
`CLAUDE_SECURESTORAGE_CONFIG_DIR` not of tycswap's making is set, or the command
has `--bare`, it makes no selection and launches as it is.
`tycswap start --mythos` refuses to launch then.

A Claude Code command whose only argument is `--version`, `-v`, `-V`, `--help`
or `-h` is no start: `tycswap start` runs it as it is, without a login choice, a
session link or a line in the log, also while starts are refused. The same holds
for a Claude Code command whose first argument is exactly one of its subcommands
that open no session: `auth`, `setup-token`, `mcp`, `plugin` or `plugins` (without
an argument `eval`), `update`, `upgrade`, `install`, `doctor`, `purge`,
`auto-mode`, `accept-program`, `gateway`, `self-hosted-agent-proxy`, `logs`,
`stop`, `kill` or `rm`. Every other subcommand and one after an option is a start.

So is a call of these subcommands with an option that is not on tycswap's list of
their own options, as `claude doctor -p`, `claude update --bg x` or
`claude mcp list --debug`: some of Claude Code's other options start a session
from behind a subcommand. A long option of the list counts as `--option=value`
too, short ones only one by one. A bare `--` ends the options, so
`claude mcp add srv -- npx -p pkg cmd` is no start; directly behind an option it
does not, since it can be that option's value.

Such a call acts on the login the caller is on. Inside a session that
`tycswap start` placed, that is the login the session runs on now, which can be
the shared Fable store; `claude auth login` and `claude auth logout` act on it
too. In a shell that outlived its session, whose link is gone or leads nowhere,
it is the default login. `--account` with such a subcommand is refused with exit
code 2; `tycswap login ID --lineage mythos` signs in an account's own login.

## MCP sign-ins and plugin secrets

Claude Code keeps an MCP server's OAuth sign-in, a server's client secret and a
plugin's sensitive options in the credentials file of the login a session runs
on (`mcpOAuth`, `mcpOAuthClientConfig`, `pluginSecrets`). A switch of the
default login leaves them in place. tycswap carries them nowhere else: the
default login, the Fable store and each account's own login have their own.

- A session reads those of the login it runs on. On the Fable store or on an
  own login, a server that was signed in on the default login shows as
  `Needs authentication`, and a plugin's MCP server whose secret is missing is
  left out of `claude mcp list` without a message. Such a server is signed in,
  and such an option set, once for each login it is used on.
- A server with a static `Authorization` header or a `headersHelper`, and a
  local server with its key in `env`, work on every login. claude.ai connectors
  follow the account a session runs on.
- tycswap does not copy a sign-in to another login: where a server's refresh
  token is good for one use, the second login's refresh is refused and its
  sign-in emptied.

## Exit status

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | an error tycswap reports |
| 2 | wrong usage |
| 130 | interrupted with Ctrl-C; `tycswap web` and `tycswap app` stop and end with 0 |

`tycswap auto --once` reports the tick: 0 switched, 1 error, 2 nothing to do or
auto-switch off, 3 wanted to switch and found no account. `tycswap start` ends
with the status of the command it launched.

## statusline.json

A status line can show the live account without running tycswap. The file is
rebuilt whole after every change of accounts, usage or logins and holds no
credential. Ignore it when `schemaVersion` is not 1.

```json
{"schemaVersion": 1, "producer": "tycswap", "producerVersion": "0.30.1", "writtenAt": 1784278800,
 "accounts": {"a@x.com|org-b": {"slot": 2, "label": "team", "plan": "Max",
   "usage": {"fetchedAt": 1784278700, "pollIntervalS": 180,
             "fiveHour": {"pct": 6, "resetsAt": 1784291400},
             "sevenDay": {"pct": 88, "resetsAt": 1784505600},
             "scoped": [{"name": "Fable", "pct": 12, "resetsAt": 1784448000}]}}},
 "logins": {"/home/u/.claude": "a@x.com|org-b"}}
```

- An account's key is `<email>|<organization uuid>`, with an empty organization
  for none.
- `plan` is the plan's display name, omitted when unknown.
- Only Linux and WSL publish `logins`. It maps each resolved login directory
  to its current account key and is omitted when empty. A status line resolves
  `CLAUDE_SECURESTORAGE_CONFIG_DIR`, else `${CLAUDE_CONFIG_DIR:-$HOME/.claude}`,
  and looks it up there; when it is missing, it takes the key from
  `oauthAccount` in `.claude.json`.
- `usage` is null until measured. Times are epoch seconds.
