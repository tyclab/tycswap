# tycswap — Command Reference

## NAME

tycswap — multi-account switcher for Claude Code.

## SYNOPSIS

```
tycswap                                       interactive action menu (human terminal only)
tycswap menu [SECTION]                        open a guided menu
tycswap help                                  print the command list and options
tycswap list [--json] [--token-status]        list managed accounts
tycswap status [--json]                       show the active account
tycswap switch [--json]                       rotate to the next account
tycswap switch <NUM|EMAIL|ALIAS> [--json] [--force] [--yes]
                                            switch to a specific account
tycswap switch --strategy {best|next-available} [--json]
                                            pick the target by remaining quota
tycswap switch --store fable <NUM|EMAIL|ALIAS> [--json]
                                            switch the Fable store to an account's Fable login
tycswap switch --store fable --empty [--json] turn the Fable store off
tycswap add [--slot NUM] [--alias NAME]       snapshot the current login as an account
tycswap add --login [--switch] [--slot NUM] [--alias NAME] [-- LOGIN-ARGS...]
                                            log another account in beside the live one and store it
tycswap add --login --lineage fable [--slot NUM] [--switch] [-- LOGIN-ARGS...]
                                            sign an added account in again as its Fable login
tycswap add --login --lineage mythos [--slot NUM] [-- LOGIN-ARGS...]
                                            enroll an independent login for Mythos starts
tycswap models --list [--json]               show explicit model allocations
tycswap models ID SET | ID --derived         set or clear a comma-separated allocation
tycswap models ID --force mythos|fable|mythos,fable|none
                                            make an account serve Mythos or Fable, or clear that
tycswap add-token [TOKEN|-] [--email EMAIL] [--slot NUM] [--base-url URL]
                                            register a setup-token or API key
tycswap remove <NUM|EMAIL|ALIAS>              remove an account (prompts to confirm)
tycswap disable <NUM|EMAIL|ALIAS>             hold an account out of auto-rotation
tycswap enable <NUM|EMAIL|ALIAS>              return a disabled account to rotation
tycswap alias [<NUM|EMAIL|ALIAS> <NAME>]      set / list account aliases
tycswap alias <NUM|EMAIL|ALIAS> --unset       remove an account's alias
tycswap move <NUM|EMAIL|ALIAS> <SLOT>         assign an account to a slot (swaps if taken)
tycswap swap <A> <B>                          exchange two accounts' slot numbers
tycswap start [--account ID] [--] [command [args...]]
tycswap start --mythos [--account ID]
tycswap start --next {mythos|clear}
tycswap start --next show
                                            choose a startup login, then launch once
tycswap start --allow ID | --disallow ID | --list
                                            manage startup marks (Claude accounts)
tycswap fable --login                       the same as tycswap login --lineage fable
tycswap login [ID] [--lineage default|fable|mythos]
                                            sign in every login that needs it, one after another
tycswap login [ID] --list [--json]          each account's default, Fable and Mythos login
tycswap start --started                     bind a session's link, end its start hold (a SessionStart hook)
tycswap start --check                       place a linked session or check a direct session’s login
tycswap use <mythos|fable|default> [--session ID]  move a linked session to the selected login
tycswap cvp [--json] | --check [ID] [--json]
                                            show, or check now, each account's CVP grant and models
tycswap auto [--once] [--json] [--interval SECONDS] [--five-hour-threshold PCT]
           [--seven-day-threshold PCT] [--model-threshold PCT] [--cooldown SECONDS]
           [--dry-run]                      auto-switch when nearing rate limits
tycswap config [list] [--json]                show settings
tycswap config get <KEY> [--json]             read one setting
tycswap config set <KEY> <VALUE>              change one setting
tycswap config unset <KEY>                    clear one setting
tycswap config path                           print the settings.json path
tycswap export <PATH> [--account NUM|EMAIL] [--full]
                                            export accounts to a file ("-" = stdout)
tycswap import <PATH> [--force]               import accounts from a file ("-" = stdin)
tycswap tui                                    interactive dashboard
tycswap watch                                  interactive dashboard, live watch page
tycswap web --reuse                         open the running app dashboard
tycswap web [--port N] [--no-open] [--interval SECONDS]
                                            browser dashboard on 127.0.0.1
tycswap app [--open] [--headless] [--port N] [--interval SECONDS] [--no-update-check]
                                            the dashboard as a menu-bar / tray app
tycswap app --remote URL [--token-file PATH] [--open] [--no-update-check]
                                            the tray for a dashboard in a WSL distro
tycswap app [--remote URL --token-file PATH] --autostart on|off|status
                                            start the tray app at login
tycswap menubar                                macOS menu bar app (see tycswap app)
tycswap upgrade                                self-upgrade to the latest release
tycswap purge                                  remove all tycswap data (prompts to confirm)
tycswap migrate [--dry-run] [--json]           copy the claude-swap store into tycswap's, once
tycswap --version                              print the program name and version
tycswap codex list [--json] [--skip-api] [--token-status]
                                            list managed Codex accounts and their usage
tycswap codex status [--json]                 show the account the codex CLI is using
tycswap codex switch [<NUM|EMAIL|ALIAS>] [--strategy best]
                                            rotate, or activate a Codex account
tycswap codex add [--alias NAME]              store the current Codex login
tycswap codex login [--device-auth] [--alias NAME]
                                            run 'codex login', then store the result
tycswap codex remove <NUM|EMAIL|ALIAS> [-y]   forget a Codex account
tycswap codex alias <NUM|EMAIL> [NAME] [--unset]
                                            set / clear a Codex alias
tycswap codex disable|enable <NUM|EMAIL|ALIAS>
                                            hold out of / return to auto-rotation
tycswap codex swap <A> <B>                    exchange two Codex slot numbers
tycswap codex move <NUM|EMAIL|ALIAS> <SLOT>   assign a Codex account to a slot
tycswap codex export <PATH> [--account NUM|EMAIL]
                                            export Codex accounts ("-" = stdout)
tycswap codex import <PATH> [--force]         import Codex accounts ("-" = stdin)
tycswap codex purge [-y]                      remove all tycswap Codex data
tycswap codex import-codex-auth               re-run the codex-auth registry import
```

Every subcommand also accepts `--debug` (enable debug logging) and `-h` / `--help`,
the `tycswap codex` namespace and each of its verbs included.

Legacy flag spellings are equivalent to the verbs and remain supported:
`--list`, `--status`, `--switch`, `--switch-to <id>`, `--add-account`,
`--add-token [tok]`, `--remove-account <id>`, `--disable-account <id>`,
`--enable-account <id>`, `--export <path>`, `--import <path>`, `--tui`,
`--watch`, `--menubar`, `--upgrade`, `--purge`. `ls` is an alias for `list`,
`rm` for `remove`, `update` for `upgrade`. A verb, or the leading legacy flag,
must be the first argument; `tycswap --debug auto` is not accepted (place the
verb first).

## Account resolution: NUM | EMAIL | ALIAS

Commands that name an account accept any of three forms, resolved in this order:

- **NUM** — the account's slot number (`2`). Slot numbers are stable and need
  not be contiguous.
- **EMAIL** — the account's exact recorded email address (`bob@example.com`).
- **ALIAS** — a short display name previously set with `tycswap alias`
  (`dev`). An all-numeric string is never treated as an alias; it resolves as
  a slot number.

A form that matches no account raises `AccountNotFoundError`
(`No account found with identifier: <id>`), exit status 1.

---

## tycswap list

### Synopsis

```
tycswap list [--json] [--token-status] [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--json` | flag | off | Mutually exclusive with `--token-status`. |
| `--token-status` | flag | off | Cannot combine with `--json`. |
| `--debug` | flag | off | — |

### Description

Lists every managed account in slot order with its usage summary. For each
account `list` shows the slot number, email (and alias when set), the
organization tag (`[personal]` or the organization name), and status markers:
`(active)` for the current default login, `(Fable)` for an account that runs
Fable by its model catalog or a force (`tycswap models ID --force fable`; none
where only the plan decides; a force, read without the plan, shows over a plan
that runs Fable too), `(Mythos)` for an account that runs Mythos and `(CVP: <tier>)` for a CVP grant or `(CVP ?)` for an account
no catalog check has answered yet ([tycswap cvp](#tycswap-cvp)), `(disabled)` for an account held out
of auto-rotation, `at limit: <windows>` — the comma-separated labels of the
limiting windows (for example `5h`, `7d`, or a per-model name such as
`Fable 5`) — when a relevant rate-limit window is at or over its limit, and
`(over Opus share)` for an account whose week other models have used down to
what it keeps for Fable and Mythos (DESIGN A140). Under the usage of an
account that keeps part of its week for Fable and Mythos one more line says
how much and what other models may still use: `• 45% of the week kept for
Fable and Mythos (week 30%, Fable window 10%) · other models: 25% left`, or
`· over its Opus share`.
Accounts registered from an API key show `API key (no quota)`; one that
carries a base URL (`add-token --base-url`) shows `→ <host>` after its tag,
the host of the endpoint its requests go to (the whole URL is in `--json`).
`--token-status` adds an OAuth token expiry line per account.
The account's Fable and Mythos logins follow the other markers, as the login
model labels them (DESIGN A100, A104, A137): `(Fable login: in use)` on the
Fable store's account, `(Fable login)` on another account whose Fable login
the store can use, `(Fable login: sign in again)` on one whose Fable login the
Fable engine quarantined (`invalid_grant`, or `identity-conflict`) and that has
not been signed in again since, and `(no Fable login)` on one whose Fable
sign-in is needed; the same four for the Mythos login (`(Mythos login: in
use)` for the selected one, `sign in again` for a credential file without a
token, `no Mythos login` for none). A missing login is named only while its
sign-in is needed. `(active)` stays the default login's. After the accounts,
the line `status` prints names the accounts with Fable room but no Fable login
(DESIGN A112) or, without them, the accounts with a login to sign in and the
one command for them (A115, A137): `Account-7 needs a Fable sign-in: tycswap
login 7`, `Accounts 2 and 7 need a sign-in: tycswap login` (the lineage is
named while every such login is a Fable or every one a Mythos login).
When usage cannot be fetched the row reads `usage unavailable (<reason>)` where
`<reason>` is the last fetch error (for example `http-429`, `http-401`).

### Files

Reads `sequence.json`, per-account `configs/` and `credentials/`,
`live_lineage.json` and `cache/usage.json` from the backup root. Writes
nothing, except `live_lineage.json` when the profile endpoint names the live
credential's slot, and that slot's backup when it harvests a token Claude Code
refreshed itself (DESIGN A68).

### Exit status

`0` on success. `1` on a handled error. `2` on a usage error (for example
`--token-status` combined with `--json`).

### Output

Human output is a titled `Accounts:` block, one stanza per account.

With `--json`, exactly one indented JSON document is written to stdout:

```
{
  "schemaVersion": 1,
  "activeAccountNumber": <int|null>,
  "accounts": [ <account-row>, ... ]
}
```

While an account has a Fable login the document also carries
`fableAccountNumber`: the Fable store's account (int), or `null` while the
store is off or its account unknown (DESIGN A104). Without a Fable login it
is absent. While no account the Fable store can hold has room for Fable, it
also carries `fableRoomWithoutLogin`: the accounts (ints) that are enabled,
rotation-eligible, able to run Fable, not allocated away from it, have room
for Fable and hold no Fable login, present only when there is one (DESIGN
A112). The human list then ends its accounts with the line `status` prints
for them. Whatever the room, while an account has a Fable login it also carries
`fableWithoutLogin`: the accounts (ints) that need a Fable sign-in, the
enabled, rotation-eligible accounts able to run Fable and not allocated away
from it that hold no usable Fable login (none, or one that reads `sign in
again`), in roster order, present only when there is one (DESIGN A115). It is
independent of `fableRoomWithoutLogin`; while that one names accounts, the
human list prints its line instead of the sign-in sentence.

An `<account-row>` object contains these keys.

Always present:

| Key | Type | Meaning |
|-----|------|---------|
| `number` | int | Slot number. |
| `email` | string | Recorded email. |
| `organizationName` | string | Organization name, or `""`. |
| `organizationUuid` | string | Organization UUID, or `""`. |
| `isOrganization` | bool | `true` when `organizationUuid` is non-empty. |
| `active` | bool | `true` for the current default login. |
| `usageStatus` | string | One of the seven values below. |
| `usage` | object \| null | Usage windows when `usageStatus` is `ok`; otherwise `null`. |

Present only when applicable (additive, schemaVersion 1):

| Key | Type | Present when |
|-----|------|--------------|
| `alias` | string | An alias is set. |
| `disabled` | `true` | The account is disabled. |
| `startLogin` | `true` | The Claude account is marked for startup selection. |
| `mythos` | `true` | The Claude account runs Claude Mythos (DESIGN A106): its model catalog offers Mythos (A136), or it is forced (A138). |
| `mythosBy` | string | With `mythos`, what decided (DESIGN A138): `catalog`, or `forced` where the force changes the answer. |
| `cvp` | object | The account's last model catalog answer (DESIGN A136): `status` (`granted`, `none` or `unknown`), `checkedAt` (ISO-8601 UTC, seconds), `tier` with a grant (`Defense Access`), `reason` with an unknown answer, `failedAt` and `failure` for a later check that got no answer while a known one is kept. |
| `offered` | array of string | The model families a known catalog offers, sorted (`fable`, `haiku`, `mythos`, `opus`, `sonnet`; DESIGN A136). |
| `fableCapable` | `true` | The Claude account runs Fable by its model catalog or a force (DESIGN A136, A138). |
| `fableBy` | string | What decided Fable where the catalog or a force does: `catalog`, or `forced` (DESIGN A138); absent where only the plan decides. Read without the credential, a force without a known catalog reads `forced` here even over a plan that runs Fable. |
| `opusShare` | object | The account keeps part of its week for Fable and Mythos (DESIGN A140): `reserve` (week percent kept), `free` (week percent other models may still use; 0 when over), `over` (bool), `weekPct`, `window` (the Fable or Mythos window the reserve is kept for) and `windowPct`. Absent without a reserve, without a week or window reading, and with `autoswitch.fableReserve` 0. |
| `baseUrl` | string | An API-key account carries a base URL (DESIGN A46): the whole URL its requests go to. |
| `plan` | string | Claude Code recorded a plan name for the login (DESIGN A79), for example `Ultra`. |
| `atLimit` | `true` | A relevant window is at/over its limit. |
| `limitingWindows` | array of string | Emitted with `atLimit`; the windows at/over limit, in relevant-window order. |
| `usageFetchedAt` | string (ISO-8601 UTC) | `usage` is non-null and the measurement time is known. |
| `usageAgeSeconds` | number | Emitted with `usageFetchedAt`. |
| `usageRefresh` | object | A usage fetch was skipped and none has been attempted since: `skipReason` (string) says why, for example `owner holds an expired token; Claude Code refreshes it on next use`, and `skipAt` (string, ISO-8601 UTC, seconds) since when. The next attempted fetch, successful or failed, removes both. |
| `logins` | object | Every row (DESIGN A137): `{"default": {...}, "fable": {...}, "mythos": {...}}`, each `{"status": "ok" \| "in use" \| "none" \| "sign in again" \| "not applicable", "needed"?: true}`. `needed`: `tycswap login` asks for that login's sign-in. A default login reads `sign in again` while its refresh token is dead (`relogin_required`) or the engine's quarantine names its stored or live login, `needed` for an enabled account only; the Fable entry of an account without a Fable login reads `none` where its catalog or a force makes it run Fable or that sign-in is needed; a Mythos login reads `none` without a credential file and `sign in again` with one that holds no token. |
| `fableLogin` | object | The account has a Fable login (DESIGN A104): `{"live": bool, "status": "ok" \| "sign in again"}`. `live` is whether the Fable store holds it; `sign in again` means the Fable engine quarantined it (`invalid_grant`, or `identity-conflict`: it authenticates as another account) and it has not been signed in again since: a quarantine entry whose fingerprint is neither the stored Fable login's nor the Fable store's live login's names a replaced login and reads `ok` at once, before the engine releases it. |

The `usageStatus` enumeration:

| Value | Meaning |
|-------|---------|
| `ok` | Usage was fetched; `usage` is populated. |
| `token_expired` | The OAuth token is expired. |
| `api_key` | The account authenticates with an API key (no OAuth quota). |
| `keychain_unavailable` | The macOS Keychain could not be read. |
| `relogin_required` | The account must be logged in again. |
| `no_credentials` | No stored credentials. |
| `unavailable` | Usage could not be determined for any other reason. |

The `usage` object (present when `usageStatus` is `ok`) holds these keys, each
present only when its data exists in the source: `fiveHour` and `sevenDay`
(each `{pct, resetsAt?, countdown?, clock?}`), `spend`
(`{used, limit, pct, currency, resetsAt?, countdown?, clock?}`), and `scoped`
(an array of per-model weekly windows `{name, pct, resetsAt?, countdown?, clock?}`).
`pct` is a number; `resetsAt` is an ISO-8601 string; `countdown` and `clock`
are human strings recomputed at serialization time.

### Errors

| Message (exit 2) | Condition |
|------------------|-----------|
| `--token-status cannot be combined with --json` | Both flags given. |
| `--json can only be used with 'list', 'status', or 'switch'` | `--json` on a command that does not emit it (caught by the parser, not `list`). |

### Example

```
$ tycswap list
Accounts:
  1: alice@example.com [personal] (active)
     usage unavailable (http-429)

  2: dev (bob@example.com) [personal]
     usage unavailable (http-429)

  3: key@example.com [personal]
     API key (no quota)

  4: gw@example.com [personal] → gateway.example.com
     API key (no quota)

  5: carol@example.com [personal] (disabled)
     usage unavailable (http-429)
```

### See also

`tycswap status`, `tycswap switch`, [JSON OUTPUT CONTRACT](#json-output-contract).

---

## tycswap status

### Synopsis

```
tycswap status [--json] [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--json` | flag | off | — |
| `--debug` | flag | off | — |

### Description

Reports the current default login (the account Claude Code will use) and the
number of managed accounts. When the live account is not one tycswap manages, the
active record is reported as unmanaged. While an account has a Fable login it
also reports the Fable store (DESIGN A104) in one more line, `Fable store:
Account-N (<email>) · Fable 34% · 7d 61%` (the account's fullest Fable window
and its weekly window, each when known), `Fable store: Account-N (<email>) ·
Fable login: sign in again` while its login is quarantined, `Fable store: on,
its account unknown`, or `Fable store: off`. While no account the Fable store
can hold has room for Fable, a line under it names the accounts with Fable
room but no Fable login and the command that signs them in (DESIGN A112,
A137): `Account-11 has Fable room but no Fable login: tycswap login 11`, or
`Accounts 7, 11 and 12 have Fable room but no Fable login: tycswap login`.
Otherwise, in the same place and colour, it names the accounts with a login
to sign in, of any lineage, as `list` does (DESIGN A115, A137): `Account-7
needs a Fable sign-in: tycswap login 7`, or `Accounts 7, 11 and 12 need a
sign-in: tycswap login`. Never both lines. The relogin note under a dead
login's usage names the same command: `re-login needed — refresh token dead;
sign in again: tycswap login <n>`, or `… tycswap login <n> --lineage default`
for a disabled account, whose dead default login the walk does not ask for. The active account's line carries `(over
Opus share)` and its usage the share line, as in `list`; `status --json`'s
`active` object carries `opusShare` as list rows do (DESIGN A140).

On Linux and WSL, while auto-switch is on, a start login runs Mythos
or holds a Mythos login directory, and no start login has a ready Mythos
login, `status` and `list` end their Fable and Mythos lines with the warning
`No start login has a Mythos login of its own, so tycswap start switches or
holds the default login or the Fable store for every session on it. Give
Account-<n> one with <commands>.` in the same colour. The commands are those
the start login that needs the fewest is missing, in this order: `tycswap
enable <n>`, `tycswap models <n> --force mythos` (`--force mythos,fable` for
an account forced to Fable, whose force it keeps), `tycswap login <n>`. A box
where no account was ever signed in for Mythos is not warned (DESIGN A137). Their `--json` carry it as the top-level string
`ownStartLoginWarning`, and the dashboard's state carries the same field,
each present only while the warning holds; the dashboard shows it above the
accounts (DESIGN A126).

### Files

Reads `sequence.json`, the live `~/.claude.json` (or a custom `CLAUDE_CONFIG_DIR`
equivalent; a tycswap session pin is ignored — see ENVIRONMENT),
`live_lineage.json` and `cache/usage.json`. Writes nothing, except
`live_lineage.json` and the harvested backup as `list` does (DESIGN A68).

### Exit status

`0` on success; `1` on a handled error.

### Output

Human output is a `Status:` line plus a managed-account count and a usage
summary. With `--json`:

```
{
  "schemaVersion": 1,
  "totalManagedAccounts": <int>,
  "active": <active-object>
}
```

The `<active-object>` always contains: `number` (int, or `null` for an
unmanaged live account), `email`, `organizationName`, `organizationUuid`,
`isOrganization`, `managed` (bool), `usageStatus` (same enum as `list`), and
`usage` (object or `null`). The same additive keys `list` emits per row —
`alias`, `baseUrl`, `plan`, `atLimit`, `limitingWindows`, `usageFetchedAt`,
`usageAgeSeconds` — appear here under the same conditions. While the active
account carries a base URL, the human output adds `Endpoint: <host> (Claude
Code's settings.json)` and its `usageStatus` is `api_key`. When tycswap's
endpoint profile is still in Claude Code's `settings.json` under another login
(a `/login` made while the endpoint account was active), the human output adds
`Claude Code's settings.json still sends its requests to <host>
(env.ANTHROPIC_BASE_URL, env.ANTHROPIC_AUTH_TOKEN), over this login; a switch
to any account puts back what it held.`, managed or not: those keys take
precedence over that login.

While an account has a Fable login the document carries a top-level `fable`
object (DESIGN A104), whatever `active` is; without one it is absent:

| Key | Type | Meaning |
|-----|------|---------|
| `state` | string | `on`, `off` (the store holds no login) or `unusable` (its login is quarantined: `invalid_grant`, or `identity-conflict`). |
| `storeDir` | string | The Fable store's directory, the value `tycswap start` gives Fable sessions in `CLAUDE_SECURESTORAGE_CONFIG_DIR`. |
| `number` | int \| null | The Fable store's account; `null` while off or unknown. |
| `email`, `organizationName`, `plan`, `usageStatus`, `usage` | | That account's, in the shapes of `active`, while it is known (`plan` when recorded). The usage is the account's shared row, fetched with its default login, never with the Fable one. |
| `source` | string \| null | What named the account: `backup`, `chain` or `profile` (DESIGN A68); `null` while unknown. |
| `reason` | string | Present while the store is off or unusable: `the store is empty`, `Account-N's Fable login: sign in again`. |
| `roomWithoutLogin` | int array | Present while no account the Fable store can hold has room for Fable and an account has Fable room but no Fable login: those accounts, as `list`'s `fableRoomWithoutLogin` (DESIGN A112). |
| `withoutLogin` | int array | Present while an account needs a Fable sign-in, in every state: those accounts, as `list`'s `fableWithoutLogin`, independent of `roomWithoutLogin` (DESIGN A115). The dashboard's state carries the same object. |

### Errors

Handled errors (exit 1) surface as `Error: <message>` on stderr, or as the JSON
error envelope on stdout under `--json`.

### Example

```
$ tycswap status
Status: Account-1 (alice@example.com [personal])
  Total managed accounts: 4
  usage unavailable (http-429)
```

```
$ tycswap status --json
{
  "active": {
    "email": "alice@example.com",
    "isOrganization": false,
    "managed": true,
    "number": 1,
    "organizationName": "",
    "organizationUuid": "",
    "usage": null,
    "usageStatus": "unavailable"
  },
  "schemaVersion": 1,
  "totalManagedAccounts": 4
}
```

To extract the active account's email in a script:

```
$ tycswap status --json | jq -r '.active.email'
alice@example.com
```

### See also

`tycswap list`, `tycswap switch`.

---

## tycswap switch

### Synopsis

```
tycswap switch [--json] [--debug]
tycswap switch <NUM|EMAIL|ALIAS> [--json] [--force] [--yes] [--debug]
tycswap switch --strategy {best|next-available} [--json] [--debug]
tycswap switch --store fable <NUM|EMAIL|ALIAS> [--json] [--debug]
tycswap switch --store fable --empty [--json] [--debug]
tycswap switch --store mythos <NUM|EMAIL|ALIAS> [--json] [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--json` | flag | off | — |
| `--force` | flag | off | Only with `switch <NUM\|EMAIL\|ALIAS>`; activates without backing up the current login first. When the live credential already belongs to the target while `~/.claude.json` names another slot, it repairs the config instead, as without `--force` (DESIGN A68). |
| `--yes` / `-y` | flag | off | Only with `switch <NUM\|EMAIL\|ALIAS>`; answers the API-key confirmation below, for scripts. |
| `--strategy` | choice `best` \| `next-available` | unset | Only with bare `switch` (no target). |
| `--store` | `mythos` \| `fable` \| `default` | `default` | Only with `switch`. `fable` switches the Fable store (below) and takes an account or `--empty`, never `--strategy` or `--force`; with it the account, `--store fable` and the options come in any order. `default` is the switch without `--store`, whose account comes before its options. |
| `--empty` | flag | off | Only with `--store fable`: turns the Fable store off. |
| `--debug` | flag | off | — |

### Description

**Use for Mythos** selects an enabled, marked account with a ready independent
login and moves running linked Mythos sessions to it. Each move checks the session
binding and the client refresh lock. A refusal names the affected session. The
selection can succeed while a busy session stays on its current login. Repeat
the command to retry the pending moves and restart the switch cooldown.
On the dashboard, **Use for Mythos** tries each client's refresh lock
once and reports pending moves (HTTP 409 over the API), while an individual
session move on the dashboard or with `tycswap use` waits up to nine seconds.
A change of the selected Mythos login writes one INFO entry to `tycswap.log`
with its account number and the command, menu or dashboard actor.
An individual session move records the dashboard actor or `use` for the command.
The default and Fable stores have their own selections.
`list`, `status`, the dashboard and the tray show the selected account,
counted windows and linked session count. The dashboard fits the account summary
beside the header controls when space allows. Longer names, larger text or a
narrower window can move it below the controls. The usage bars remain visible.
Account names, quota limits and reset times wrap as needed, including when the
browser uses a larger default font. An aliased account shows its alias and
address. The Mythos detail can read
`counting 7d + Fable · at limit: Fable until Nov 28 09:59 · 0 linked sessions`.
The JSON `mythos` object in `list --json`, `status --json` and `/api/state`
reports `atLimit` and `limitingWindows`. With room these are `false` and `[]`.
Without a usable reading both are null. `resetsAt` is the latest reset among
the limiting windows, in UTC. It is null while the login has room or any
limiting window lacks a known reset. When available, `resetClock` gives the
same time in the host's local clock format. An unavailable session count is null.

Bare `tycswap switch` rotates to the next account in the sequence. `tycswap switch
<NUM|EMAIL|ALIAS>` activates a specific account. `--strategy best` takes
the account `autoswitch.strategy` ranks first, as the engine ranks its
targets (`best`: most weekly room; `soonest-reset`: below every bar first,
earliest weekly renewal first), the dashboard's *Best candidate* (DESIGN A99);
when the live account ranks first it stays (`already-best`). Quarantined
accounts and accounts at a counted limit are never targets, and the accounts
left to Fable work rank last. `--strategy next-available` rotates, skipping
accounts at a limit. Both strategies count the 5h and 7d windows and the per-model weekly
windows the default-session policy counts, the set the dashboard's *Counting
now* shows (DESIGN A98): while a live Fable session runs and some usable
account can serve it, an account whose Fable week is spent is at its limit
(`Skipping Account-2 (at Fable limit)`). In text mode a dimmed line names that
set with the dashboard's caption (`Counting 5h + 7d + Fable (live Fable
sessions)`) whenever a model window counts, and `best` adds the order it
ranks by (`Account order: soonest-reset`, or `… · account order:
soonest-reset` after the caption). No flag chooses the set: the
`--model` flag was removed (DESIGN A97) and exits 2.

Switching onto an **API-key account** is the one switch that asks first
(DESIGN A33). It replaces the subscription login with a managed key billed per
token, and a Claude Code session that is already running keeps its current
login until it is restarted, so the prompt says what changes, how many Claude
Code sessions are running, and waits for `y` (`Switch to API-key account #<n>?
[y/N]`). `--yes` answers it for scripts and still prints the notice. When
stdin is not a terminal and `--yes` is not given, the switch is refused at
once, without reading, with `Not a terminal — rerun with --yes to confirm the
switch to API-key account #<n>.`; an answer other than `y` (end of input
included) is `Cancelled: not switched to API-key account #<n>.` Both are
errors and exit 1. `--json` never prompts: with `--yes` it switches, without
it the switch is refused with the error below. The account already in use is
not asked about (`Already on`) unless `--force` is given. The rule sits in the
switch itself: the dashboard's *Switch* asks first, while the TUI and the
dashboard's *Force switch* do not ask and are refused with the error below,
which points here. The bare rotation and `--strategy` never land on an API-key
account: they skip it with `Skipping Account-<n> (API key — switch to it by
hand if you mean to)`, or the `--json` warning `Skipped Account-<n> (API key:
switching to it changes how Claude Code authenticates)`. After a switch onto
an API-key account the follow-up note says `Restart your Claude Code sessions:
one that is already running keeps its previous login until it is restarted.`
Every other switch is unaffected.

An API-key account that carries a **base URL** (`add-token --base-url`, DESIGN
A46) asks the same question, and the notice also names the whole URL: `This
account sends Claude Code's requests to <url>: the switch writes
env.ANTHROPIC_BASE_URL and env.ANTHROPIC_AUTH_TOKEN into Claude Code's
settings.json and removes env.ANTHROPIC_API_KEY, and a switch to another
account puts back what they held.`, and in place of the restart sentence above
it says `<n> Claude Code sessions are running; each takes the endpoint up when
it re-reads settings.json (at once in a trusted workspace), or when it is
restarted.` Its refusal without an approval reads
`Account-<n> authenticates with an API key at <host>. …`. Such a switch stores
no key in Claude Code's credential store (no `primaryApiKey`, no `Claude Code`
Keychain item): every login leaves it, the seat-wide keys stay, and
`<config home>/settings.json` (`~/.claude/` or `CLAUDE_CONFIG_DIR`) gets the
endpoint as `env.ANTHROPIC_BASE_URL` and the key as `env.ANTHROPIC_AUTH_TOKEN`,
and loses `env.ANTHROPIC_API_KEY`. Claude Code fills two headers
independently: `Authorization: Bearer` from `ANTHROPIC_AUTH_TOKEN` (else
`apiKeyHelper`), and `X-Api-Key` from `ANTHROPIC_API_KEY` (always with `-p`,
interactively once approved), else `apiKeyHelper` or a key passed on a file
descriptor (`CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR`), else a stored Console key;
a key in that second slot goes to the endpoint beside the bearer token. So the
switch empties the second slot where tycswap owns it and names it where it
does not: when `settings.json` sets `apiKeyHelper`, or `ANTHROPIC_API_KEY` is
set in the environment the switch runs in, it warns (printed, or as a
`--json` warning; names only) that Claude Code sends that key as `X-Api-Key`
to the endpoint, and leaves it alone. Before it writes, tycswap records what
the three keys held (or that they were absent) in
`<backup root>/claude-settings.prev.json`; a switch onto any other account,
`--force` and the fresh-machine activation included, restores exactly those
keys from the record and removes it, and leaves every other key of the file as
it is now, including changes made while the endpoint was in use. A switch from
one endpoint account to another keeps the first record, so the way back always
lands on the settings from before the first. Without a record (it was removed
by hand) a switch away still removes the two written keys when they hold
exactly an endpoint account's URL and key, and leaves them otherwise; a switch
onto an endpoint then does not record such a pair as the user's. A key or
login that is still readable after the switch took them off (a Keychain item
that cannot be deleted) fails the switch, which rolls back. Claude Code applies
the `env` block when it starts and again when a running session sees the file
change (in a trusted workspace), adding keys but never removing one, so the
follow-up differs by direction: after a switch onto an endpoint, `… A Claude
Code session that is already running takes this up when it re-reads
settings.json (at once in a trusted workspace); restart one that does not.`;
after a switch away, `Claude Code's settings.json no longer sends its requests
to an API-key account's endpoint. Restart your Claude Code sessions: one that
is already running keeps the endpoint and its key until it is restarted.` A
`settings.json` that is not a JSON object or is a symbolic link, a record that
is not one complete record (version 1, an entry for `env` and each of the
three keys, nothing after it), a stored URL that no longer validates, or an
API-key account without a base URL whose key is not an Anthropic key stops the
switch before anything is written; a switch that fails after it wrote either
file puts both back byte for byte (a link as the same link).

A switch onto a subscription account never requires restarting Claude Code to
be correct; the post-switch note is informational (see NOTES). The switch
cooperates with Claude Code's own credential lock, so it never interleaves
with a token refresh.

An explicit `switch ACCOUNT` can reclaim an idle former per-account `run`/`env`
profile. It checks the profile and stored config identities, then proves its
credential by the stored lineage or the OAuth profile endpoint before saving
the latest login and releasing the claim. Profile conversation files and MCP
logins stay in place. Running CLI or IDE sessions block the handoff; the error
names their PIDs and asks you to exit them and retry `tycswap switch ACCOUNT`.
Unreadable process records or unverified credentials remain held. In particular,
an expired access token with an unrecognized rotated refresh token may need a
fresh `tycswap add --login` before ownership can be established. `--force` does
not bypass these checks. A failed switch after the release leaves the account
available in its slot, with the verified credential saved for retry.

A switch changes only the `oauthAccount` key of `~/.claude.json`; every other
key stays as it is. With no live config (absent, blank or `null`) the file is
created holding `{"oauthAccount": …}` alone; a stored config is never written
whole. A live config that exists but cannot be read or is not a JSON object
stops the switch with a `ConfigError` naming the file, before any credential is
written, rather than being replaced. The same holds for `add-token`, which
rewrites `primaryApiKey` in that file.

The live credential's seat-wide keys belong to the seat and not to the
account: `mcpOAuth` (Claude Code's MCP server logins) and
`mcpOAuthClientConfig` (the client secret an MCP server was added with,
`claude mcp add --client-secret`), both keyed by server. They are carried over
the target account's stored credential, which loses any copy of its own, and
the outgoing account's backup is written without them. A switch onto an
API-key account keeps them as well: the login leaves the credentials file (or
the Keychain item) and the seat-wide keys stay in it alone, as on Claude Code's
own move onto an API key. Such a file, or `{}`, is no login. Claude Code
writes one when an MCP server is signed in to on an API-key seat, and tycswap
reads the managed key behind it as the live credential (for the switch-time
backup, `add`, `export`, `list` and `status` alike); with no managed key
behind it there is no live credential, and a switch away stops with
`Current account credential is empty (Keychain unreadable?); refusing to
overwrite its backup` instead of storing the file as the outgoing account's
credential. An account with a base URL is the exception: no credential is its
normal state, its stored key is its credential, and the switch away backs up
its config only. A live login whose tokens Claude Code cleared after a
rejected refresh (its `claudeAiOauth` has neither an access nor a refresh
token) is never stored: the switch away backs up the config only, keeps the
account's stored login and warns `The live login carries no tokens (…);
Account-<n>'s stored login was kept.`; `add` refuses it and asks for a new
sign-in; `export` takes the account's stored login instead and says so, and
`import` skips an entry holding one with a warning and imports the others
(DESIGN A130). A rollback restores the exact pre-switch credential (an API key
with the seat-wide keys left beside it).

A switch that moves the live account is a switch by hand: it leaves
`autoswitch.enabled` as it is and holds the engine for
`autoswitch.cooldownSeconds`, whatever the trigger (DESIGN A94; see `tycswap
auto`). The dashboard, the tray and the TUI switch the same way.

**The Fable store** (DESIGN A100). An account can hold a second, independent
sign-in, its *Fable login*, in `credentials-fable/`. The *Fable store*,
`<backup root>/fable/store/`, holds the one Fable login live there; Fable
sessions run with `CLAUDE_SECURESTORAGE_CONFIG_DIR` set to it. `switch --store
fable <id>` makes the account's Fable login the Fable store's live login: the
outgoing one goes back into its account's Fable login (one nothing else names
is taken for the account tycswap last installed there, with a copy in the
unclaimed stash; with no such account it goes into the stash only), and the
incoming one is installed with the store's own MCP server logins. It needs an
OAuth account with a Fable login on a plan that offers Fable. It never touches
the default login, `~/.claude.json`, the roster, `credentials/` or `configs/`,
and it holds the Fable store's engine only, for `autoswitch.cooldownSeconds`.
`switch --store fable --empty` puts the live Fable login back into its file
and leaves the store with its MCP server logins only, and no chain record:
the store is off, and
Fable sessions start on the default login. `switch --store fable <id>` turns
it on again. A box without Fable logins is unchanged. macOS has no Fable
store.

### Files

Reads and writes `sequence.json` (the active pointer), the live Claude Code
config/credentials, per-account `configs/`/`credentials/`, and
`live_lineage.json` (the live credential's attributed slot, DESIGN A68). A
switch that moves the live account stamps `lastSwitchAt`, `lastSwitchTo` and
`lastSwitchBy: "hand"` in `autoswitch_state.json` under
`.autoswitch_state.lock`, held across the switch. A switch onto or
away from an account with a base URL also writes Claude Code's
`settings.json` (the two `env` keys only) and `claude-settings.prev.json` in the
backup root. Acquires the backup-root and Claude Code credential locks.

`--store fable` reads the roster and writes only `fable/store/.credentials.json`
(atomically, 0600), the outgoing account's Fable login in `credentials-fable/`
(`.prev` kept) or the unclaimed stash there, `fable/live_lineage.json`
(removed by `--empty`), and
the hold in `fable/autoswitch_state.json` under `fable/.autoswitch_state.lock`.
It acquires the backup-root lock, then the Fable store's own Claude Code
credential-refresh lock (`fable/store.lock`) and storage-write lock
(`fable/store/.storage-write.lock`); not the default store's.

### Exit status

`0` on success (including a no-op "already active"); `1` on a handled error;
`2` on a usage error (for example `--strategy` without bare `switch`).

### Output

Human output is `Switched to Account-<n> (<email>)` (or `Already on ...`), then
a refreshed account list and the post-switch note. A config repair prints
`Repaired the live config for Account-<n> (<email>)` alone. With `--json`:

```
{
  "schemaVersion": 1,
  "switched": <bool>,
  "from": <ref|null>,
  "to": <ref>,
  "strategy": "<string>",
  "reason": "<string>",
  "message": "<string>",
  "warnings": [ <string>, ... ]
}
```

A `<ref>` is `{"number": <int|null>, "email": "<string>"}`. `from` is the
slot whose credential was live, also when `~/.claude.json` named another slot
(DESIGN A68). `switched` is `true` when `from` and `to` differ, and for a
config repair. `strategy` is `direct` for a named target, `rotation` for a
bare rotate, or `best` / `next-available`. `reason` is one of `switched`,
`already-active`, `activated`
(with `--force`), `config-repaired`, `unmanaged-account`, `only-one-account`,
`candidates-exhausted`, `no-valid-target`, `usage-unavailable`, or
`already-best`. `config-repaired` means the live credential already belonged to
the target but `~/.claude.json` named another slot of the same login. The live
credential and Claude Code's `settings.json` are left alone. The target's
identity is written into `~/.claude.json` and into the target's stored config.
The target's stored credential is refreshed from the live one when only its
access token has rotated, and `activeAccountNumber` becomes the target. `from`
and `to` are both the target (DESIGN A68).

`--store fable` prints `Switched the Fable store to Account-<n> (<email>).`,
`The Fable store is already on Account-<n>.`, or, with `--empty`, `The Fable
store is off now; Fable sessions start on the default login.`, and `The Fable
store holds no login; Fable sessions start on the default login.` when it held
none (also on a box without a Fable login, where nothing is created). With
`--json`:

```
{
  "schemaVersion": 1,
  "switched": <bool>,
  "from": <ref|null>,
  "to": <ref|null>,
  "reason": "switched" | "already-active" | "emptied",
  "store": "fable"
}
```

`from` is the account whose Fable login was live, null for an empty store or a
login no account could be named for. `to` is null for `--empty`, whose
`switched` is `true` when a login was taken off.

### Errors

| Message | Type / exit |
|---------|-------------|
| `No account found with identifier: <id>` | `AccountNotFoundError`, exit 1 |
| `argument --strategy: invalid choice: '<v>' (choose from 'best', 'next-available')` | usage, exit 2 |
| `--strategy can only be used with bare 'switch'` | usage, exit 2 |
| `--model was removed: auto-switch counts the models the sessions run.` (the one stderr line for any `--model`, DESIGN A97) | usage, exit 2 |
| `--force can only be used with 'import' or 'switch <num\|email>'` | usage, exit 2 |
| `--yes can only be used with 'switch <num\|email>'` | usage, exit 2 |
| `tycswap: error: --store fable takes an account or --empty` (one line) | usage, exit 2: `--store fable` with `--strategy`, `--force`, no account, or an account and `--empty` |
| `tycswap: error: unknown store: <x>` (one line) | usage, exit 2 |
| `tycswap: error: --store can only be used with 'switch'` / `--empty can only be used with 'switch --store fable'` (one line) | usage, exit 2 |
| `Account-<n> has no Fable login: tycswap login <n> --lineage fable` | `ValidationError`, exit 1; also `Account-<n> is an API-key account; the Fable store holds OAuth logins only`, `Account-<n>'s model catalog offers no Fable` and, without a known catalog, `Account-<n>'s plan offers no Fable` |
| `The Fable store needs a file-based credential store; macOS keeps Claude Code's login in the Keychain` | exit 1, macOS |
| ``Account-<n> authenticates with an API key. Switching to it changes how Claude Code authenticates, and every Claude Code session that is already running keeps its current login until you restart it. Confirm the switch to go ahead: `tycswap switch <n>` asks first.`` | `ValidationError`, exit 1: a switch onto an API-key account without an approval (`--json` without `--yes`) |
| `Not a terminal — rerun with --yes to confirm the switch to API-key account #<n>.` | `ValidationError`, exit 1: stdin is not a terminal and `--yes` was not given |
| `Cancelled: not switched to API-key account #<n>.` | `ValidationError`, exit 1: the prompt was answered with anything but `y` |
| ``Account-<n> authenticates with an API key at <host>. Switching to it changes how Claude Code authenticates and where it sends its requests, …`` | `ValidationError`, exit 1: the same refusal for an account with a base URL |
| `Account-<n> carries an invalid base URL (<why>). Re-add it with: tycswap add-token --base-url URL --slot <n>` | `SwitchError`, exit 1: the stored URL no longer validates; nothing written |
| `Account-<n>'s stored key cannot be written for its endpoint (<why>). …` | `SwitchError`, exit 1: the stored key is not one header-safe string |
| `Account-<n>'s key is not an Anthropic API key and the account has no base URL. …` | `SwitchError`, exit 1: an API-key account whose key would otherwise be written as an OAuth credential |
| `Cannot update Claude Code's settings: <file> is not a JSON object; refusing to rewrite it …` / `… <record> is corrupt …` | `ConfigError`, exit 1: Claude Code's `settings.json` or tycswap's record cannot be read; nothing written |

### Example

```
$ tycswap switch 2 --json
{
  "from": {
    "email": "alice@example.com",
    "number": 1
  },
  "message": "Switched to Account-2 (bob@example.com)",
  "reason": "switched",
  "schemaVersion": 1,
  "strategy": "direct",
  "switched": true,
  "to": {
    "email": "bob@example.com",
    "number": 2
  },
  "warnings": []
}
```

### See also

`tycswap auto`, `tycswap list`, `tycswap status`, [SETTINGS](#settings).

---

## tycswap add

### Synopsis

```
tycswap add [--slot NUM] [--alias NAME] [--debug]
tycswap add --login [--switch] [--slot NUM] [--alias NAME] [--debug] [-- LOGIN-ARGS...]
tycswap add --login --lineage fable [--slot NUM] [--switch] [--debug] [-- LOGIN-ARGS...]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--slot` | int | next free slot | Only with `add` or `add-token`. |
| `--alias` | string | none | Only with `add`. Letters/digits/`.`/`-`/`_`; not all-numeric. |
| `--login` | flag | off | Run `claude auth login` in a scratch profile and store that account instead of the live login. |
| `--switch` | flag | off | Only with `--login`: switch to the new account after storing it; with `--lineage fable`, switch the Fable store to it. |
| `--lineage` | `default` \| `fable` | `default` | Only with `--login`. `fable` stores the sign-in as the Fable login of the account it names (below); `default` is `add --login` without it. Also `--lineage=VALUE`. |
| `-- LOGIN-ARGS...` | strings | none | Only with `--login`: passed to `claude auth login` (`--email EMAIL`, `--sso`, `--claudeai`; `--console` is refused before Claude starts; subscription mode is selected explicitly). |
| `--debug` | flag | off | — |

### Description

Snapshots the account currently logged into Claude Code as a new managed
account, copying its credentials and `oauthAccount` config into the backup
root. `--slot` places it in a specific slot (swapping if occupied); `--alias`
sets a short display name at the same time.

The credentials are stored without the seat-wide keys `mcpOAuth` and
`mcpOAuthClientConfig` (see `tycswap switch`). A live credentials file holding
nothing else is no login: with a managed API key behind it, `add` refuses as
for any live API key (`Active login is an API-key account. Add it with
'tycswap --add-token sk-ant-api...' instead of --add-account.`); without one,
it reports `No credentials found for current account`.

The email of the login (`oauthAccount.emailAddress`, from the live
`~/.claude.json` or the scratch profile's) names the account's backup files, so
it must be one a file name can carry: one `@` between a non-empty local part
and domain, at most 254 bytes, and no whitespace, control character, `/`, `\`
or `< > : " | ? *`. Any address that passes (an apostrophe or a non-ASCII
letter included) is stored under its raw name; anything else is refused before
anything is written: `The logged-in account's email cannot name a store file:
"<email>". It needs …`.

When the current login's identity `(email, organizationUuid)` already belongs to
a managed account and no `--slot` is given, `add` refreshes that account's
stored credentials and config in place rather than allocating a second slot, and
reports `Updated credentials for Account <n> (<email> [<tag>]).`. This is the
supported way to repair an account whose refresh token has died (`usageStatus:
relogin_required`): run `tycswap add --login` and sign in as that account, or
log in with it in Claude Code and re-run `tycswap add`. When that account is the
live one, `add --login` also makes the new login the live one. The refresh also clears
any `tycswap auto` quarantine on that slot. Invalidating an idle session profile
also releases its credential claim, preserving its conversation history. A
running or unverifiable CLI or IDE session retains its credentials and claim;
its profile is marked for deferred invalidation instead. An account a retired session group
still holds is refused, naming the group: its stored login stays the group's
until the next auto-switch tick after its last session exits hands it back
(DESIGN A74, A78).

When other accounts are marked as start logins, saving a new account prints
`tycswap start --allow N` with its assigned slot. The dashboard's **Save current
login** shows the same hint. Refreshing an existing identity preserves its mark.

With `--login`, `add` stores a login the live one never sees. It creates a
private scratch profile (`login.*`, mode 0700) under the backup root and runs
`claude auth login [LOGIN-ARGS...]` with `CLAUDE_CONFIG_DIR` pointing at it,
replacing any `CLAUDE_CONFIG_DIR` the shell already carries (including one
naming a former session profile) and dropping any `CLAUDE_SECURESTORAGE_CONFIG_DIR`. The
terminal is handed to the login so the browser flow can be completed; no store
or roster lock is held while it runs. Claude Code ends its login with "Login
successful. Press Enter to continue…" and keeps running until then; `add`
checks the scratch profile twice a second and, as soon as it holds a complete
login, stores it and ends the login process (SIGTERM; on Windows it asks for
that Enter instead), so the window may close at any point after the browser
flow (DESIGN A82). A login that exits first is stored from what it left. The
`.claude.json` and `.credentials.json` it wrote are stored exactly as `add`
stores the live login: an identity already managed is refreshed in place,
otherwise the account takes `--slot` or the next free slot, with `--alias`
applied. The live login is untouched and `activeAccountNumber` stays on it: it
follows that account when `--slot` moves it, and is cleared when `--slot`
overwrites its record.
A Fable login stays with the account it was signed in as (DESIGN A101): an
account `--slot` moves takes its Fable login to the new slot (and the Fable
store's chain record when the store is on it); an account `--slot` overwrites
loses its Fable login, the Fable store emptied when it is on that
account, as for `remove`, but only once the new login was read and nothing
refused the add, so a refused add leaves the Fable store as it was; a new
account takes none, so a Fable login left under its slot and email goes.
`add` without `--login` and `add-token --slot` do the same.
A login as the live account itself is the exception: `add` then activates the
new login through the same path as `tycswap switch <n> --force`, which keeps a
safety copy of the replaced credential, so the live store and `list` hold the
renewed login. The live account is the one the live credential resolves to (as
`status` resolves it), not the one `~/.claude.json` names: a Fable-store session
writes its own account there (DESIGN A101).
With `--switch`, `add` then switches to the new account through the same path
as `tycswap switch <n>`, so the outgoing account's credentials are written back
as on any switch. Scratch cleanup runs on every exit path, including a failed
login and Ctrl-C. A failed cleanup retains the private directory with a
`.cleanup-pending` marker and reports a warning; the next `add --login` retries
it. Unmarked profiles may still be in use and are left alone. Cleanup failure
does not undo a successful save or change its exit status.

**`--lineage fable`** (DESIGN A101) signs an account that is already added in a
second time, as its *Fable login* (see `tycswap switch`, the Fable store): once
per account and box. The browser flow is the same scratch-profile login; with
`--slot N` it first prints `Sign in as <email of N> in the browser.` What it
stores is the account-only credential, in `credentials-fable/` under the roster
account the sign-in names (`.prev` kept), under the backup-root lock. Nothing
else is written: not `sequence.json`, `configs/`, `credentials/`, the live
credential or `~/.claude.json`. Nothing is stored, exit 1, when the sign-in
names no added OAuth account, is not account `N` of `--slot N`, is on a plan
without Fable, or is the account's default login or the live default credential
(the same refresh token). When the Fable store holds no login, the new Fable
login is installed there by a switch by hand (it holds the Fable store's engine
for the cooldown), and with `--switch` it always is. When the account is the
Fable store's live one, the new login replaces the store's under the Fable
store's locks, keeping the store's MCP logins, so a dead live login is repaired
by signing in again. `--alias` is refused with it; macOS refuses it before
Claude starts.

`--lineage mythos` enrolls a separate native sign-in for an enabled
subscription account that runs Mythos, on Linux, WSL and Windows; with
`--slot` it first prints `Sign in as <email> in the browser.`, as the Fable
sign-in does. Its credential
directory under `<backup root>/mythos/accounts/` is keyed by the email and
organization, so renumbering slots preserves the login. `--slot` checks the
identity selected in the browser. `--alias` and `--switch` apply to other
forms of this command. The new login becomes available for native Mythos
starts on this computer.

A plain `add` of the live login refuses when `~/.claude.json` names the Fable
store's account while the live credential resolves to another account: a Fable
session wrote that config, and the credential is not that account's.

### Files

Reads the live `~/.claude.json` and credentials store, or with `--login` the
scratch profile's `.claude.json` and `.credentials.json`. Writes
`sequence.json`, `configs/`, and `credentials/` (or the macOS Keychain). With
`--login`, creates and removes `<backup root>/login.*`; with `--switch`, also
writes the live login as `tycswap switch` does. With `--lineage fable`, writes
only `credentials-fable/` and, when it installs the login, the Fable store
(`fable/`). On macOS, where Claude Code
keeps a login's credential in the Keychain rather than in
`.credentials.json`, `--login` reads it from the item Claude Code creates for
the scratch directory (`Claude Code-credentials-<first 8 hex of the
directory's SHA-256>`) and deletes that item before removing the directory, on
success, failure and Ctrl-C alike, together with the API-key item
`Claude Code-<same hex>` that a managed `forceLoginMethod` of `console` can
still create. Only those two scratch items are deleted; shared Console keys and
the live login are untouched. Cleanup attempts serialize on
`<backup root>/.login-cleanup.lock`.

### Exit status

`0` on success; `1` on a handled error (for example no current login, an
invalid alias, a `--login` that did not complete, or `--switch` / `--lineage` /
`--` arguments without `--login`); `2` on a usage error (for example `--json`,
or a `--lineage` other than `default` or `fable`).

### Output

`Added Account <n>: <email> [<tag>]` on a new account, or `Updated credentials
for Account <n> (<email> [<tag>]).` when refreshing an already-managed identity
in place. With `--login`, a new account reads `Added Account <n>: <email>
[<tag>] (from login)`, preceded by whatever `claude auth login` prints; with
`--switch`, the switch's usual output follows. With `--lineage fable`:
`Stored the Fable login for Account-<n> (<email>).`, and `The Fable store now
uses Account-<n>.` when the Fable store took it. `add` has no `--json` mode.

### Errors

An invalid alias raises `ConfigError` (exit 1). A missing or unreadable Claude
config raises `ConfigError` (`Claude config file not found`,
`Permission denied reading Claude config`, or a wrapped read error).

With `--login`:

- `Error: --console is not supported by add --login; use tycswap add-token for API keys`
  — refused before launching Claude Code or creating a scratch profile.
- `Error: claude's login did not complete; nothing stored, the live login
  untouched` — the login exited non-zero, or left no `oauthAccount` or no
  `.credentials.json`.
- `Error: claude's login made an API key, which is a different auth axis: use
  tycswap --add-token` — the login produced an API key (a console login) rather
  than a `claudeAiOauth` subscription credential.
- `Error: 'claude' was not found on PATH. Install Claude Code first.`

With `--lineage fable` (exit 1, nothing stored):

- `Error: Account <email> is not stored yet: add it first with tycswap add --login.`
- `Error: This sign-in is <email>, not Account-<n> (<email of n>); nothing stored.`
- `Error: Account-<n>'s plan does not offer Fable. If it runs Fable, force it first: tycswap models <n> --force fable`
  — without a known catalog the plan names no Fable (or a Pro or Free plan)
  and nothing forces it; `Account-<n>'s model catalog offers no Fable model. If
  it runs Fable, force it first: …` with a catalog that lists none. For an
  account forced to Mythos the command is `tycswap models <n> --force
  mythos,fable`, which keeps that force. With
  `--slot` the refusal comes before Claude starts, as does `Account <email> is
  not stored yet` for an API-key account in that slot; without it the account
  is known only after the sign-in.
- `Error: This is Account-<n>'s default login, not a second sign-in; sign in again in the browser.`
  (`Mythos login` for a copy of its Mythos login.) Every lineage refuses a
  sign-in whose refresh token is another lineage's login of the same account,
  stored or live (DESIGN A137): a default sign-in of an added account, a Fable
  and a Mythos sign-in alike.
- `Error: --alias names a new account; a Fable login is stored for an account already added`
- `Error: The Fable store needs a file-based credential store; macOS keeps Claude Code's login in the Keychain`
- `tycswap: error: unknown lineage: <value> (default, fable or mythos)` (exit 2)

With `--lineage mythos` (exit 1, nothing stored, each a `ValidationError`):
`Account <email> is not stored yet: add it first with tycswap add --login.`,
`This sign-in is <email>, not Account-<n> (<email of n>); nothing stored.`,
`Account-<n> must be enabled and run Mythos.` and the copy refusal above.

Without `--login`:

- `Error: --switch goes with --login: the live login is already the one add
  stores`
- `Error: arguments after -- go with --login: they are claude's login
  arguments`
- `Error: --lineage goes with --login`

### Example (illustrative — requires a current Claude Code login to snapshot)

```
$ tycswap add --slot 3 --alias work
Added Account 3: me@example.com [personal]

$ tycswap add --login --alias second -- --email other@example.com
Added Account 4: other@example.com [personal] (from login)

$ tycswap add --login --lineage fable --slot 4
Sign in as other@example.com in the browser.
Stored the Fable login for Account-4 (other@example.com).
The Fable store now uses Account-4.
```

### See also

`tycswap add-token`, `tycswap switch`, `tycswap alias`, `tycswap remove`.

---

## tycswap add-token

### Synopsis

```
tycswap add-token [TOKEN|-] [--email EMAIL] [--slot NUM] [--base-url URL] [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `TOKEN` | positional string | read interactively if omitted | A lone `-` reads the token from stdin. A token given here is visible to other local users through `ps` and kept in shell history; `add-token` prints a warning and still uses it. Prefer the prompt or `-`. |
| `--email` | string | derived if possible | Only with `add-token`. |
| `--slot` | int | next free slot | Only with `add` or `add-token`. |
| `--base-url` | URL | none | Only with `add-token`; not empty. An absolute `https://` or `http://` URL with a host and no user info, query or fragment. |
| `--debug` | flag | off | — |

### Description

Registers an account from a setup token (`sk-ant-oat01-...`) or an API key
(`sk-ant-api03-...`) without an interactive Claude Code login. API-key accounts
are marked `kind: api_key` and carry no OAuth quota.

With `--base-url` the token is the API key of that endpoint (an LLM gateway or
proxy) and is stored as an API-key account whatever its shape, as long as it is
one run of printable ASCII; the record carries `baseUrl`. The URL is checked
before the token is asked for. A switch onto the account writes the URL and the
key into Claude Code's `settings.json` instead of storing the key as a managed
key, and a switch away puts back what those two settings held (see `tycswap
switch`). Re-adding the same email without `--slot` refreshes the key in place
and sets the URL exactly as given, so a refresh without `--base-url` removes
it; an endpoint key that is not shaped like an Anthropic key cannot be
refreshed without its URL (the cross-kind guard refuses it as an OAuth token).
A refresh changes the stored account only: for the account the live login
belongs to it adds `Account <n> is the live login; activate the new API key
with: tycswap switch <n> --force`.

### Files

Writes `sequence.json`, `configs/`, and `credentials/` (or the macOS Keychain).

### Exit status

`0` on success; `1` on a handled error.

### Output

`Added Account <n>: <email> [<tag>] (from token)`; `(from API key for <host>)`
with `--base-url`. A refresh in place says `Updated API key for Account <n>
(…).`, followed by `(endpoint <host>)` or `(endpoint removed)` when the URL is
set or dropped.

### Errors

Handled errors surface as `Error: <message>` (exit 1).

### Example (illustrative token)

```
$ tycswap add-token --email me@example.com
Token:
Added Account 6: me@example.com [personal] (from token)
$ tycswap add-token - --email me@example.com < token.txt
Added Account 7: me@example.com [personal] (from token)
$ tycswap add-token - --base-url https://gateway.example.com --email gw@example.com < gw-key.txt
Added Account 8: gw@example.com [personal] (from API key for gateway.example.com)
```

### See also

`tycswap add`, `tycswap remove`.

---

## tycswap remove

### Synopsis

```
tycswap remove <NUM|EMAIL|ALIAS> [--debug]
```

Legacy: `tycswap --remove-account <id>`. Alias: `tycswap rm <id>`.

### Options

Only `--debug`. The account identifier is required.

### Description

Permanently removes a managed account: its `sequence.json` entry, stored
config, and stored credentials. Prompts for confirmation on an interactive
terminal (`[y/N]`); any answer other than `y` cancels. Its Fable login and
that file's `.prev` go too (DESIGN A101). When the account is the Fable store's
live one, the store is emptied as by `switch --store fable --empty`, after
every check that can refuse the remove, so a refused remove leaves the store
on it; if emptying fails, nothing is removed and the error names why
(DESIGN A130).

### Files

Removes the account's `configs/`, `credentials/` and `credentials-fable/`
entries and its `sequence.json` record.

### Exit status

`0` on success or a cancelled prompt; `1` on a handled error.

### Output

`Removed Account-<n> (<email>).` on success; `Cancelled` when declined.

### Errors

`No account found with identifier: <id>` (`AccountNotFoundError`, exit 1).

### Example

```
$ tycswap remove 5
Are you sure you want to permanently remove Account-5 (carol@example.com)? [y/N] Cancelled
```

### See also

`tycswap disable`, `tycswap add`.

---

## tycswap disable

### Synopsis

```
tycswap disable <NUM|EMAIL|ALIAS> [--debug]
```

Legacy: `tycswap --disable-account <id>`.

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NUM\|EMAIL\|ALIAS` | positional | — | Required. The account to disable. |
| `--debug` | flag | off | — |

### Description

Disables selection of this Claude account across the default and Fable stores.
Direct switches, forced switches, and new managed starts on the disabled account
require it to be enabled again. Disabling an idle selected account immediately
moves its store to an eligible replacement, including with automatic switching
off. The default store accepts an ordinary Opus allocation and the secondary
store requires a Fable-compatible login. Without a replacement, the store keeps
the account backup and clears its selection. Disabling the same account again
retries a withdrawal.

A registered live session, IDE or managed startup hold keeps the login it is
using. A default change also writes shared Claude configuration, so any registered
native client holds it. The secondary credential store can change independently
when every registered process is known to use another store. Native clients that
start outside tycswap register themselves after launch and do not take tycswap's
locks. If ownership or process state cannot be verified, disable reports the
error and keeps the disabled mark.

### Files

Writes the `disabled` flag on the account's `sequence.json` record.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Disabled Account-<n> (<email>).` When the disabled account is also the active
login, a second line follows: `  It is the active account. Existing sessions keep their login. New managed starts cannot use it.`
An idle withdrawal also names the new selection or says that no eligible login is available. An enabled auto-switch tick retries a deferred withdrawal after the last client exits.

### Errors

`No account found with identifier: <id>` (`AccountNotFoundError`, exit 1).

### Example

```
$ tycswap disable 1
Disabled Account-1 (alice@example.com).
  It is the active account. Existing sessions keep their login. New managed starts cannot use it.
```

### See also

`tycswap enable`, `tycswap auto`.

---

## tycswap enable

### Synopsis

```
tycswap enable <NUM|EMAIL|ALIAS> [--debug]
```

Legacy: `tycswap --enable-account <id>`.

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NUM\|EMAIL\|ALIAS` | positional | — | Required. The account to enable. |
| `--debug` | flag | off | — |

### Description

Returns a disabled account to auto-rotation, clearing its `disabled` flag.

### Files

Clears the `disabled` flag on the account's `sequence.json` record.

### Exit status

`0` on success; `1` on a handled error.

### Output

For an account that was disabled:

```
Enabled Account-<n> (<email>).
  It is back in the rotation.
```

For an account that is already enabled:
`Account-<n> (<email>) is already enabled.`

### Errors

`No account found with identifier: <id>` (`AccountNotFoundError`, exit 1).

### Example

```
$ tycswap enable 5
Enabled Account-5 (carol@example.com).
  It is back in the rotation.
```

### See also

`tycswap disable`, `tycswap auto`.

---

## tycswap alias

### Synopsis

```
tycswap alias                                 list all aliases
tycswap alias <NUM|EMAIL|ALIAS> <NAME>        set an alias
tycswap alias <NUM|EMAIL|ALIAS> --unset       remove an alias
tycswap alias [...] [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--unset` | flag | off | Requires an account; takes no `NAME`. |
| `--debug` | flag | off | — |

### Description

With no arguments, lists every account that has an alias. With an account and a
name, sets the alias. With an account and `--unset`, removes it. A valid alias
is letters, digits, `.`, `-`, or `_`, and is not purely numeric (which would be
ambiguous with a slot number).

### Files

Writes the `alias` field on the account's `sequence.json` record.

### Exit status

`0` on success; `1` on a handled error (for example an invalid alias name);
`2` on a usage error.

### Output

- List: `Aliases:` followed by `  <n>: <alias> (<email>)` lines, or
  `No aliases set`.
- Set: `Set alias '<alias>' for Account <n>`.
- Unset: `Removed alias for Account <n>`.

### Errors

| Message | Exit |
|---------|------|
| `--unset does not take a NAME argument` | 2 |
| `NUM\|EMAIL is required with --unset` | 2 |
| `NAME is required (or pass --unset to remove the alias)` | 2 |
| `unrecognized arguments: <tok>` | 2 |
| Invalid alias name (`ConfigError`) | 1 |
| Corrupt or unreadable `sequence.json` (`ConfigError`, names the file and the repair/restart options) | 1 |

A corrupt roster refuses rather than reporting `No aliases set` (list) or
silently writing over it (set/unset): the roster's records may still be
hand-repairable, and every account's stored credential and config backup is
intact even though the roster naming it is not.

### Example

```
$ tycswap alias
Aliases:
  2: dev (bob@example.com)
```

### See also

`tycswap add`, [Account resolution](#account-resolution-num--email--alias).

---

## tycswap move

### Synopsis

```
tycswap move <NUM|EMAIL|ALIAS> <SLOT> [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NUM\|EMAIL\|ALIAS` | positional | — | Required. The account to move. |
| `SLOT` | positional int | — | Required. The destination slot; a positive integer. |
| `--debug` | flag | off | — |

### Description

Assigns an account to a specific slot number. If the target slot is occupied by
another account, the two accounts exchange slots. If the account is already in
the target slot, nothing changes.

### Files

Rewrites the affected `sequence.json` records and renames the per-account
`configs/`, `credentials/`, `credentials-fable/` and `sessions/` entries to
match the new slot numbers. A Fable login moves with its account, staged and
rolled back like its `credentials/` entry; when the account is the Fable
store's live one, `fable/live_lineage.json` is rewritten to its new number
(DESIGN A101).

### Exit status

`0` on success; `1` on a handled error; `2` on a usage error (missing
argument).

### Output

- Moved onto a free slot: `Moved <email> to slot <n>`.
- Swapped with an occupant: `Swapped Account <a> and Account <b>:` then a
  numbered two-line list.
- Already there: `Already in slot <n>: <email>`.

### Errors

| Message | Exit |
|---------|------|
| `the following arguments are required: NUM\|EMAIL\|ALIAS, SLOT` (or `SLOT`) | 2 |
| `unrecognized arguments: <tok>` | 2 |
| `No account found with identifier: <id>` | 1 |
| `Target slot must be a positive slot number, got: '<v>' (use \`swap\` to trade two accounts by identifier)` | 1 |

### Example

```
$ tycswap move 1 3
Swapped Account 1 and Account 3:
  1: key@example.com
  3: alice@example.com
```

### See also

`tycswap swap`.

---

## tycswap swap

### Synopsis

```
tycswap swap <A> <B> [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `A` | positional `NUM\|EMAIL\|ALIAS` | — | Required. The first account. |
| `B` | positional `NUM\|EMAIL\|ALIAS` | — | Required. The second account. |
| `--debug` | flag | off | — |

### Description

Exchanges the slot numbers of two accounts. Both accounts must exist.

### Files

Rewrites the two `sequence.json` records and renames the corresponding
`configs/`, `credentials/`, `credentials-fable/` and `sessions/` entries, the
Fable logins and the Fable store's chain record as for `move` (DESIGN A101).

### Exit status

`0` on success; `1` on a handled error; `2` on a usage error.

### Output

`Swapped Account <a> and Account <b>:` followed by two `  <n>: <email>` lines
in numeric order.

### Errors

| Message | Exit |
|---------|------|
| `the following arguments are required: NUM\|EMAIL\|ALIAS` | 2 |
| `unrecognized arguments: <tok>` | 2 |
| `No account found with identifier: <id>` | 1 |

### Example

```
$ tycswap swap 1 2
Swapped Account 1 and Account 2:
  1: bob@example.com
  2: alice@example.com
```

### See also

`tycswap move`.

---

## tycswap login

### Synopsis

```text
tycswap login [ID] [--lineage default|fable|mythos]
tycswap login [ID] [--lineage default|fable|mythos] --list [--json]
```

### Description

An account has up to three logins, each its own browser sign-in: the default
login, its Fable login and its Mythos login (DESIGN A100, A109). No login is
copied or moved between them. `login` signs in, one after another, every
login whose sign-in is needed (DESIGN A137), in roster order and within an
account default, Fable, Mythos:

- a **default login** of an enabled account whose refresh token is dead: its
  usage reads `relogin_required`, or the engine's quarantine names its stored
  or live login (a disabled account's reads `sign in again` and is not asked,
  as its Fable and Mythos logins are not);
- a **Fable login** of the accounts `status` names as needing a Fable sign-in
  (DESIGN A115), only while some account has a Fable login;
- a **Mythos login** of an enabled OAuth account that runs Mythos and is
  allocated it, whose Mythos login has no credential file (`none`) or one
  without a token (`sign in again`), on Linux, WSL and Windows, only while
  some account has a Mythos login directory.

With `ID` only that account's logins are asked; with `--lineage` only that
lineage's; with both that login, also while it is healthy (a renewal).
Nothing needed prints `No login needs a sign-in. To sign one in anyway:
tycswap login ID --lineage default|fable|mythos` (`No Fable login`, `of
Account-<n>` as given) and exits 0. A login that reads `sign in again` or
`none` but is not asked for (a disabled or allocated-away account's) names
that command as its remedy wherever it shows: `tycswap login <n> --lineage
default|fable|mythos`.

First it prints what is needed, one line per login with its label, and the
count:

```
3 sign-ins needed:
  Account-2 (bob@example.com): default login: sign in again
  Account-2 (bob@example.com): no Fable login
  Account-4 (dan@example.com): no Mythos login
```

Without a terminal on stdin and stdout it then refuses (`tycswap login needs a
terminal on stdin and stdout: it asks before each browser sign-in`, exit 1).
Before each sign-in it prints `Sign-in <i> of <count>: <lineage> login of
<email> (Account-<n>).` and asks `Enter to open the browser, s to skip, q to
stop:`; the answer is read a byte at a time and the end of input is `q`. Enter
runs the sign-in of that lineage for that account in the same process: `add
--login --lineage fable|mythos --slot <n>`, or for a default login `add
--login`'s renewal of Account-<n>, which refuses another account's sign-in
(`This sign-in is <email>, not Account-<n> (<email>); nothing stored.`) and
never displaces one. Each passes `--email <address>` to `claude auth login`, so
the browser form is filled in, and prints `Sign in as <email> in the
browser.` A failed sign-in prints its error and the step is offered again:
`Enter to try again, s to skip, q to stop:`. At the end:

```
Signed in: <lineage> login of <email> (Account-<n>), ….
Skipped: <lineage> login of <email> (Account-<n>), ….
Failed: <lineage> login of <email> (Account-<n>): <the last attempt's error>
Still missing: <k> sign-ins. Run tycswap login [N] again for the rest.
```

each line only when it has a login; with nothing missing the last line is
`Every login asked for is signed in.` The command to go on is `tycswap login
N` when the logins left are one account's. Exit `0` unless a login was left
failed. Ctrl-C during a sign-in ends the command after its cleanup with
`Sign-ins stopped. Run tycswap login again for the rest.` and exit 130.

`--list` prints one line per account: number, email, and `default: <status>`,
`Fable: <status>`, `Mythos: <status>` (`ok`, `in use`, `none`, `sign in
again`, `not applicable`, with ` (needed)` where `login` would ask), then
`<k> sign-ins needed: tycswap login [N]` or `No login needs a sign-in.`
`--json`:

```json
{
  "schemaVersion": 1,
  "accounts": [
    {"number": 2, "email": "bob@example.com", "logins": {"default": {"status": "sign in again", "needed": true}, "fable": {"status": "none", "needed": true}, "mythos": {"status": "not applicable"}}}
  ],
  "needed": 2
}
```

`tycswap fable --login` is `login --lineage fable`; `add --login --lineage
fable|mythos --slot <n>` stays the single sign-in.

### Errors

| Condition | Exit |
|-----------|------|
| `--json` without `--list`, `--lineage` without or with an unknown value, a second positional argument, an unknown option | `2`, `tycswap login: error: …` |
| unknown account | `1`, `Error: …` |
| logins to ask, no terminal | `1`, after the list of what is needed |
| a sign-in left failed | `1` |

## tycswap fable

### Synopsis

```text
tycswap fable --login
```

### Description

`--login` (DESIGN A114) is `tycswap login --lineage fable` ([tycswap
login](#tycswap-login), A137): the walk over the Fable logins that need a
sign-in, the accounts `status` names (enabled, rotation-eligible, running Fable,
not allocated away from it, with no usable Fable login, and only while some
account has a Fable login). With none it prints `No Fable login needs a
sign-in. To sign one in anyway: tycswap login ID --lineage fable` and exits 0.

The Fable marks are removed (DESIGN A138): `fable --allow ID`, `fable
--disallow ID` and `fable --list` exit 2 with `tycswap: error: tycswap fable
--allow was removed: tycswap cvp shows what each account is offered, tycswap
models ID SET excludes a model, tycswap models ID --force mythos|fable|mythos,fable
sets what is forced.` (the form named as typed) and write nothing.

An account runs Fable (`Store.FableCapable`, which the Fable sign-in, the
Fable store's switch and pool and the default login's reservation read) by
one order: an API-key account never does; a known model catalog ([tycswap
cvp](#tycswap-cvp), DESIGN A136) decides, by whether it lists a
`claude-fable-…` model; without one the plan decides as before (A107: Max or
Ultra runs it, Pro and Free do not, another plan is unknown, which is no); a
force (`tycswap models ID --force fable`, the roster's `fableContinue: true`)
wins over both. The plan is the account's default login's `subscriptionType`,
else the roster's. `tycswap cvp` shows the answer and what decided it.

### Errors

| Condition | Exit |
|-----------|------|
| no option, an unknown option or a positional argument | `2`, `tycswap fable: error: …` |
| `--allow`, `--disallow` or `--list` | `2`, the line above |
| `--login` with accounts to ask and stdin or stdout not a terminal: what is needed on stdout, then `tycswap login needs a terminal on stdin and stdout: it asks before each browser sign-in` | `1`, nothing asked or started |
| `--login` on macOS: `The Fable store needs a file-based credential store; macOS keeps Claude Code's login in the Keychain` | `1` |

## tycswap start

### Synopsis

```text
tycswap start [--account ID] [--] [command [args...]]
tycswap start --allow ID
tycswap start --disallow ID
tycswap start --list
tycswap start --next {mythos|clear|show}
tycswap start --started
tycswap start --check
```

### Description

`start --mythos` opens a new native Claude conversation on Mythos. Use
`--account ID` to choose a specific independent login. **Start a session… →
Start on Mythos…** in the terminal menu offers any login with room and the
ready accounts.

On Linux and WSL a linked Mythos start, fresh or a resume (`--resume`, the
picker, `--continue`, `--fork-session`, `--from-pr`), begins on a start
login: while auto-switch is on and the login it would get (the ranked choice
with room, for a resume its recorded login) is no start login, it takes the
best start login with room (`Starting on start login Account-N.`), else,
while another ready Mythos login has room and asks no allocation question,
one at its limit, the selected login if it is one (`Starting on start login
Account-N, which is at its limit; auto-switch moves the session to a Mythos
login with room once it is up.`). The start logins are the accounts marked
with `start --allow`; while no account is marked, the accounts whose model
catalog offers Mythos (`tycswap cvp`: `Mythos: yes, offered`). An account
that serves Mythos only by force is none: a session that comes up there runs
Opus. A resume whose recorded login has room does so with auto-switch off
too. `--account` of a start login at its limit starts there while another
login has room, with auto-switch off too (`…, which is at its limit.`). A
start login allocated away from Mythos is not taken; a resume recorded on a
start login starts there. A resume whose recorded login is at its limit
starts as a fresh start does: on the login with room (`Account-N's Mythos
login, where this session last ran, is at its limit; resuming on
Account-M.`), a start login or the default login's fallback. When the Mythos
placement is exhausted, the launcher offers the Opus choice below and reports
the first known return. A direct resume reports its recorded login's return.
A resume of another model (`--model fable`, `opus`, …) whose
recorded Mythos login has no room for it starts as a new session of that
model does, on Windows too (`… is at its limit; resuming on the login a new
Fable session gets.`).
A resume whose recorded login is gone (its account disabled or removed, the
login signed out) starts where a new session of its model does, on Windows
too: a Mythos session on the login a fresh start gets (`Account-N's Mythos
login, where this session last ran, is unavailable; resuming on
Account-M.`), any other model on the default login (`… resuming on the
default login.`).
The session's SessionStart hook moves it on, also
in print mode: a resume to its recorded login while that has room, else to
the selected login with room. Nothing moves it before that hook
(DESIGN A120).

`start --next mythos` requests Mythos for the next bare native Claude start on
this box on Linux, WSL or Windows. On macOS the control reports that independent
starts are unavailable. An explicit model, resume, or command with arguments leaves the request
pending. Two concurrent bare starts can claim it only once. Use
`start --next clear` to cancel. **Start a session… → Next start: Mythos
on|off** in the terminal menu changes the same request. If the saved
request is unreadable, a bare start reports its path and continues normally.
Use `--next clear` or `--next mythos` to replace a damaged request.

A Mythos start without `--account` that is no resume bound to its recorded
login (a linked resume off a recorded login at its limit is none) and finds
no ready Mythos login with room starts on the default login
as it is, when that login's account runs Mythos, is an enabled OAuth account
allocated Mythos, has a live refresh token and Mythos room in the cached usage
(no usage row counts as room, as start's ranking reads it) (DESIGN A137):
`tycswap start: No Mythos login has room; starting on the default login,
Account-<n>.`, also in `tycswap.log`. The account is the one the default
credential names, by the backup that holds it, the chain record or the
profile; one that only `~/.claude.json` or the last install names is no
evidence of whose login it is (A100), and the start is refused. A
`CLAUDE_SECURESTORAGE_CONFIG_DIR` naming the Fable store, inherited from a
Fable session, is removed, as on the default login's own path. Nothing is
switched or held, and the session's family is Mythos, so the default login
stays on accounts that run Mythos while it lives (A106). On a box where no account was
ever signed in for Mythos the same holds; there a start whose default login's
account does not run Mythos with room goes on as before (`start --mythos` is
refused, another Mythos start selects on the default login).

Otherwise, if every eligible independent login is at a known limit, explicit
and queued Mythos starts report `no available Mythos login has quota for
mythos`. When at least one return time is known, the message names the first
eligible login to regain quota, for example `Account-8 returns Nov 28 09:59`.
A start that could have fallen back then also names the accounts with Mythos
room whose Mythos login needs a sign-in: `; Account-4 has Mythos room but its
Mythos login needs a sign-in: tycswap login 4` (`Accounts 4 and 6 have Mythos
room but their Mythos logins need a sign-in: tycswap login`). With
`--account`, only that login counts. A terminal or configured placement broker
offers **Open with Opus**. Accepting runs the normal Opus start with the same
conversation ID and other Claude arguments. The provider enforces usage limits
when the session sends a message. Cancelling, an unanswered question, or a
failed launch leaves the queued request in place. A successful alternative
launch consumes the original request once.

`tycswap start --next show` prints `mythos` for a queued request or `none` for
an empty queue, then exits 0. It reads the saved request without consuming it
or taking the writer lock. On hosts without independent Mythos starts it
prints `none`. An unreadable request produces the same diagnostic as a bare
start on stderr, leaves stdout empty and exits 1.

The management forms set, clear or list the operator's startup marks. They are
exclusive with each other and with launching. IDs use the ordinary account
resolution above. Marks are an optional boolean `startLogin` in Claude account
records; absent or non-boolean values mean false. They follow the same identity
through re-login, re-add, slot changes and a forced import over that identity.
Alias and disabled metadata survive those refreshes too. A different identity
reusing a slot, or a newly imported identity, starts unmarked. Marks do not
change disabled state or imply model access. `--started` is the release of a
start hold, run by a Claude Code SessionStart hook (see [Start hold](#start-hold)).
`--check`, run by the status line, names a session on the wrong store (see
[Status-line check](#status-line-check)).

The launch form defaults to the real Claude executable. Parse only the prefix
before `--` or the first command; every remaining argument is passed unchanged.
With auto-switch on, no marks or a marked current login cause no switch and no
cooldown stamp, except for the idle Opus allocation case below. Otherwise only
marked rotation-eligible subscription accounts
are candidates. An explicit `--account ID` is the sole candidate and bypasses
the mark and auto-on requirements; disabled, API-key, quarantined, unsafe-owner
and incompatible-model targets still cannot be selected. Selection uses cached
usage only, with no usage API request, and the engine's counted-model policy.
Accounts below every counted bar rank first, then unknown or above-bar accounts
that are below 100%; within these tiers, lowest binding usage wins with sequence
order for ties. Accounts at a limit (a known counted window at 100%) come last,
in sequence order: a start login is used even at its limit, and the start hold
below keeps auto-switch from moving it before the session is up (DESIGN A105).
Missing required model coverage excludes a target. Guarded credential
preparation may refresh a near-expiry login or release an eligible idle legacy
profile.

A set `CLAUDE_CONFIG_DIR` (including empty), `--bare` in the child arguments,
or any variable in the existing Claude auth-override contract skips selection.
The inherited environment and arguments are passed unchanged, even with an
explicit `--account`, less an inherited `TYCSWAP_START_HOLD`.
`CLAUDE_SECURESTORAGE_CONFIG_DIR` counts as an override unless it names the
Fable store, a managed independent Mythos login, or a managed session link on
Linux or WSL. A nested native launch receives a fresh link of its own. An
unmanaged child of a linked session inherits its resolved login directly.
Marks are managed independently of these launch-only overrides.

Without an override, an explicit UUID resume of a session recorded on an
independently enrolled login uses that same identity, including after a
native model change; on Linux and WSL a Mythos resume may begin on a start
login and return to it at its SessionStart hook (A120). If the recorded
login is disabled or removed, the resume stops. A one-time allocation question names the model being resumed
or explicitly requested. For a shared Opus or Fable login at its limit, this
question reports the cached exhaustion. Approval opens the conversation on
the verified account with its original arguments. Other starts pick the credential store by model
family. The settings it reads are, in this order, the `--settings`
value (`--settings X` or `--settings=X`, the last one: JSON when it starts
with `{`, else a file relative to the working directory),
`<cwd>/.claude/settings.local.json`, `<cwd>/.claude/settings.json` and
`~/.claude/settings.json`. The first source that names a model answers:

1. `--model X` or `--model=X` (the last one);
2. `ANTHROPIC_MODEL`;
3. `env.ANTHROPIC_MODEL` of the settings, in their order (Claude Code applies
   a settings `env` block as environment);
4. for `--resume ID`, `-r ID` or `--resume=ID` with a UUID, the session's
   record in `default_models.json`, else the last assistant line in the last
   1 MiB of `~/.claude/projects/*/ID.jsonl` (no symlink out of `projects/`);
5. the `model` key of the settings, in their order.

A bare `--resume`, `--continue` and `-c` give no model of their own. Aliases,
full ids (with `[1m]`) and a provider's id such as
`us.anthropic.claude-fable-5-2-v1:0` count alike. Not read, so a session that
runs Fable by one of these starts on the default login with no notice: no
model named anywhere, `--model default` or a settings `model` of `default`
(Claude Code takes the login's own default), `ANTHROPIC_DEFAULT_MODEL` and
`ANTHROPIC_DEFAULT_<FAMILY>_MODEL` (`--model opus` with
`ANTHROPIC_DEFAULT_OPUS_MODEL` naming a Fable model reads as Opus), managed
settings, and a wrapper command (`tycswap start -- bash -lc "claude --model
fable"`: only the child's own arguments are read).

For direct launches, the child environment in this table names the chosen store. A linked launch uses its session link to reach the same store.

| Family | Fable store | Child environment | Selection | Notice on stderr |
| --- | --- | --- | --- | --- |
| Fable | on and usable, a marked account with a usable Fable login | `CLAUDE_SECURESTORAGE_CONFIG_DIR=<backup root>/fable/store` | Fable store only | the selection's own, starting `Fable store: ` |
| Fable | on and usable, marks but none with a usable Fable login | that variable removed if it named the store | runs | `tycswap start: no start login has a Fable login; starting on the default login.` |
| Fable | on and usable, no account it can hold with room for Fable, the default login's account with room, no `--account` | that variable removed if it named the store | runs | `tycswap start: Fable store: no Fable login has room (first back: Account-<n> at <time>); starting on the default login.`, then the accounts with Fable room but no Fable login (see below) |
| Fable | on and usable, a session with a link of its own (Linux, WSL), no `--account`, the store's account no start login or one at its limit, the default login's account a start login with room | that variable removed if it named the store | none on either login: nothing is switched or held | `tycswap start: Fable store: Account-<n> is no start login; starting on the default login.` or `… start login Account-<n> is at its limit; …` |
| Fable | on and usable, no marks, or auto-switch off without `--account` | `CLAUDE_SECURESTORAGE_CONFIG_DIR=<backup root>/fable/store` | keeps the current Fable login | none |
| Fable | on and usable, as in the four rows above, with accounts that need a Fable sign-in | as in that row | as in that row | after that row's notice, unless it ended in the accounts with Fable room but no Fable login: `tycswap start: Accounts 1 and 4 need a Fable sign-in: tycswap login` (see below) |
| Fable | off or unusable, with Fable logins | that variable removed if it named the store | runs | `tycswap start: the Fable store has no usable login (<reason>); starting on the default login.` |
| other, none, or no Fable login | – | that variable removed if it named the store | runs | none |

On the Fable store the candidates are the marked accounts that are enabled
and eligible, whose plan offers Fable, that hold a Fable login and are not
quarantined in `fable/autoswitch_state.json`; the current account is the Fable
store's live one. They rank as above, counted on the Fable windows, and a
switch moves the Fable store only (`tycswap start: Fable store: Switched to
start login Account-<n>.`, logged `Switched the Fable store to account <n> by
start`), stamped in `fable/autoswitch_state.json`. A selection there that
fails otherwise says so and the session starts on the Fable store where it
sits. `--account ID` selects the requested account on the store serving the
child. A fallback selects the default login and prints the notice above.

A session with a link of its own (native Claude on Linux and WSL), without
`--account`, takes a login that already sits on a start login below its
limits, since other Fable sessions run on the store: the store itself, else
the default login, counted on its 5-hour and weekly windows. On the default
login the session only comes up: `start` runs no selection there, switches
and holds nothing and asks no allocation question, and the SessionStart hook
places the session by the Fable placement rule, on the Fable store when
that has room. With neither login on a start login with room the session
comes up on a start login's own login (below, DESIGN A125), and without one
the selection above runs. A start without a link is as above (DESIGN A122).

A start with a link of its own, without `--account`, whose selection on the
default login or the Fable store would switch or hold that login, comes up on
a start login's own login instead: the ready Mythos login of an account
marked as a start login, one below its limits first, else the first in
sequence order (`tycswap start: Account-<n> is no start login; starting on
start login Account-<m>'s Mythos login.`, with `start login Account-<n> is at
its limit`, `Account-<n> does not run Mythos` for a Mythos session, or
the `Fable store: ` prefix as the reason). `start` switches and holds
nothing there and asks no allocation question; the SessionStart hook places
the session on the default login, the Fable store or a Mythos login by its
model. With no such login ready the selection runs as described above
(DESIGN A125). When a start login runs Mythos or holds a Mythos login
directory, on a box where some account has one, the selection is preceded by `tycswap start: <reason>; no
start login has a Mythos login of its own, so this start may switch or hold
the default login for every session on it. Give Account-<n> one with
<commands>.` (the commands of the warning in `tycswap status`), with `the
Fable store` and the `Fable store: ` reason on the
Fable store, and goes to `tycswap.log` as `start: <line>`; the selection's own
line (`Switched to start login Account-<n>.`) follows (DESIGN A126).

A native start whose model reads as Opus by the order above (`--model`,
`ANTHROPIC_MODEL`, a settings `env.ANTHROPIC_MODEL`, a resume's record or
transcript, a settings `model`) on the ordinary default route, with its own
session link and no placement override, makes one exception (A133, A134).
With auto-switch on and a marked, enabled current account whose explicit model
list excludes Opus, it may switch the default login to an ordinary eligible
start login with known positive Opus room. Native and IDE consumers, uncertain
ownership and other live pending default links prevent this move, without a
notice. Verified independent consumers do not. Selection uses the existing
Opus ranking and rechecks eligibility after credential preparation, then
stamps the normal cooldown. When that recheck finds the default login no
longer idle, or the current account or auto-switch changed, the start says
`Could not select a start login: idle Opus start eligibility changed;
continuing with the current login.` Failure retains the actual-credential
allocation question or refusal before launch; it does not redirect to an own
login. No model list or mark is changed. A new consumer can still appear after
the last check; a start that never registers, or registers after the cooldown
ends, has no permanent pin.

Before that selection, a Fable session without `--account`, fresh or a resume
whose saved link names the Fable store, follows the Fable placement rule
(DESIGN A112). The Fable store serves it while an account the store can hold
has room for Fable: its live account (an unknown one counts as room) or an
account the Fable tick may switch it to. Otherwise the session starts on the
default login when that login's current account, resolved from its
credential and enabled, has room for Fable; else on the Fable store, as
before. Room is no 5h, 7d or Fable window at 100 % in the cached usage; an
account without a reading has room, and nothing is fetched. `first back`
names the account whose limit ends first among those the store can hold, and
is left out when no reset is known. The notice then names each account with
Fable room but no Fable login, as `status` does: `Account-11 has Fable room
but no Fable login: tycswap login 11`. With an
account in the Fable pool that has room the selection above runs as before,
a marked login at its limit included.

A start that reaches the selection on the Fable store, wherever it then
starts, names after that selection's notices the accounts that need a Fable
sign-in, the set `status` names (DESIGN A115): `tycswap start: Account-7 needs
a Fable sign-in: tycswap login 7`, or `Accounts 7, 11 and 12 need … tycswap
login`. It
is printed once, on stderr only, never to `tycswap.log`, and not when the
placement rule's notice already ended in the accounts with Fable room but no
Fable login. A start of another model, and a Fable start with the store off or
unusable, prints no such line.

Every start that gets this far writes one INFO line to `tycswap.log` before it
launches or gives up (DESIGN A132): `start: session <id>, family <family>,
login <login>; <notices>; <question>; selection took <s>, the start <s>;
<outcome>`. The session is the one `--session-id` or `--resume` names, else
`new`; the family the one start read for it, else `any`; the login `the
default login, account N`, `the Fable store`, `account N's own login`, `a
recovered Fable login`, `unchanged, <reason>` or `the current login`; the
notices every `tycswap start:` line it printed, joined by ` / `, or `no
notice`; the question `no allocation question` or `allocation question
answered use|wait|unanswered after <s>`; the selection's time without the
question's; the outcome `launching` or `not launched, exit <code>`. Putting
the allocation question first writes `start: session <id>, family <family>;
asking the allocation question, waiting for the answer`. Ctrl-C, `SIGTERM` or
`SIGHUP` during the start writes its line with the waits so far and `ended
by interrupt|terminated|hangup`. These lines are written only into a store
that has a log.

Every other variable passes unchanged, but `TYCSWAP_START_HOLD` (below) and
`TYCSWAP_START_FAMILY` ([tycswap mythos](#tycswap-mythos)). The
store's state comes from its files only (no network); a live Fable login whose account is unknown counts as
usable. A box without a Fable login passes the environment unchanged, less a
variable naming the Fable store. macOS has no Fable store and never sets the
variable. A session keeps the store it started on: `/model` does not move it,
and Fable subagents of another session run on that session's store.

Unavailable selection, including an unknown or ambiguous explicit account,
unreadable store/settings, lock or credential failure, prints one sanitized
diagnostic on stderr and runs the command once on the current login. No marks
and a current marked login are silent. A completed switch followed by a failed
cooldown stamp is reported; it is not rolled back. There are no stdout
selection diagnostics. Malformed tycswap syntax exits 2 without launching.
Executable launch errors exit nonzero (127 when not found); no failure retries
the child. Otherwise the child's actual exit status is returned.

The startup choice is best effort: cached usage can be stale, other sessions
share the default login, and another switch can occur before the child reads
credentials. Actual start switches stamp `lastSwitchAt` and `lastSwitchTo` and
clear engine active-memory state. Proactive and reserved moves honor cooldown;
at-limit, failover and model-missing moves wait only for a start hold.
State-lock serialization prevents two starts from switching to the same
already-live target, but an off/manual-switch or roster write racing after the
final recheck can still win or lose. A start login current and at its limit
when `start` looks but moved before its recheck is reported as a selection
change and the command runs on the current login. No strict startup-latency
bound is promised.

### Start hold

When `start` settles on a login at a limit while auto-switch is on, by
switching to it or because it is already current, it records a start hold in
`autoswitch_state.json` under `.autoswitch_state.lock`, in the same write as
the switch stamp: `"startHolds": {"<token>": <expiry>}`, the token 32 hex
digits, the expiry epoch seconds 30 s on. The child gets
`TYCSWAP_START_HOLD=<token>`; a session without a hold gets no such variable,
and an inherited one is removed. The notice after such a switch reads
`tycswap start: Switched to start login Account-<n>, which is at its limit;
auto-switch moves on once the session is up.`; after any other switch it
stays `tycswap start: Switched to start login Account-<n>.` A hold that
cannot be written reads `tycswap start: Could not hold auto-switch for the
starting session: <error>` and the child gets no token. With auto-switch off,
`--account` at its limit switches as asked, with no hold. A login with room
gets no hold: `start` is then as before. A Fable session's start login on the
Fable store at a limit gets its hold in `fable/autoswitch_state.json`, which
holds the Fable store's check, under the same token when the default login
holds one too: the child gets one token.

While a hold runs, every engine (the timer's and the status line's
`auto --once`, the loop, the dashboard's) makes no switch, whatever the
trigger, and reports `no-switch`, reason `cooldown`, detail `a session is
starting; held for another <n>s`. A switch by hand is not held. Each write by
`start` or `--started` drops the holds that have ended; a hold that ends more
than 30 s from now holds nothing.

`tycswap start --started` ends the session's hold. Add it to Claude Code's
settings as a SessionStart hook:

```json
{"hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": "tycswap start --started", "timeout": 45}]}]}}
```

Without `TYCSWAP_START_HOLD`, `TYCSWAP_START_FAMILY` and a session link it
exits at once and opens nothing; with the family only, it records it and does
nothing else ([tycswap mythos](#tycswap-mythos)). In a linked session it binds
the link to the session and places it as its status line would, by the model
the hook names, else by `TYCSWAP_START_FAMILY` (Claude Code names no model
in print mode): a Mythos session leaves its start login here and a Fable
session on the default login goes to the Fable store, in print mode too
(DESIGN A120, A122). While Claude Code refreshes that login's token the move
waits, at most 9 s (A123). A session of another family that came up on a
Mythos login leaves it here also for a login at its limit, and one tick of
both stores then follows, as after a start hold (A125). It reads the
hook's JSON on stdin unless stdin is a terminal (unreadable or empty input
counts as `startup`) and does nothing for `source` `clear` or `compact`. It
removes its token and the ended holds under each state file's lock, the
default store's and the Fable store's; a token that is no longer there (its
hold ended, or released before) changes nothing else. It then waits while
another session is starting (it reads both state files every 100 ms, for at
most 30 s), and runs one
tick of the default store and the Fable store, as `auto --once` does, without
its group retirement and Codex tick. It prints nothing on stdout, since a
hook's stdout goes into the session, and exits 0 whatever happens; problems go
to `tycswap.log`, and so does one INFO line once it is done: `start --started:
session <id>, family <family>; waited <s> for other starts' holds, <s> for the
tick, <s> for the placement; done`, or `ended by <signal>` when a signal (Claude
Code's hook timeout) ends it during a wait (DESIGN A132). Without the hook a hold ends after
30 s and the login moves at the next check; the session's first request can
hit the limit.

`list`, the dashboard (a `start login` chip) and the tray show the mark;
neither the dashboard nor the tray sets it (DESIGN A140). List JSON adds
`startLogin: true` only for marked rows; dashboard Claude rows carry the
boolean, and Codex rows omit it.

### Status-line check

`tycswap start --check` reads the status-line JSON Claude Code passes on stdin
(`session_id`, `model.id`) unless stdin is a terminal, and prints at most one
line on stdout. With a session link, it compares the reported model with the
bound login, tries a guarded move and reports a refusal or a pending
`/model` command. `auto --observe` uses the same placement rules. A linked
Fable session without a held `use` choice follows start's Fable placement
rule (DESIGN A112): it moves from the Fable store to the default login while
no Fable login has room and the default login's account has, and back once
the Fable store's account has room again.
An automatic move encountering a native refresh defers until a later
observation or tick. An allocation question runs outside the observer or
hook process. An affirmative answer triggers a fresh eligibility check.

For a session with a direct login, the check uses the following messages.

| Session | Line |
| --- | --- |
| Fable on the default login, the Fable store usable | `⚠ Fable session on the default login. Use the Fable store with an account approved for Fable.` |
| Fable on the default login, the Fable store usable, while `start` sends Fable sessions to the default login (start logins marked, auto-switch on, none of them with a usable Fable login) | `⚠ Fable session on the default login (no start login has a Fable login). Use the Fable store with an account approved for Fable.` |
| Fable on the default login, the Fable store usable, while `start` sends Fable sessions to the default login because no Fable login has room (DESIGN A112) | `⚠ Fable session on the default login (no Fable login has room). Use the Fable store with an account approved for Fable.` |
| Opus, Mythos, Sonnet or Haiku on the Fable store | `⚠ <Family> session on the Fable store. Use the default login with an account approved for <Family>.` |

A direct session runs on the Fable store when `CLAUDE_SECURESTORAGE_CONFIG_DIR`
names it, else on the default login; its family is that of `model.id` (an
alias or a `claude-<family>-…` id; a provider's id or an unknown model prints
nothing). The check reports placement using the family name and the active store.
Any other session, a box without a Fable
login, a Fable session on the default login while the Fable store is off or
unusable (where `start` puts it), and every session under one of `start`'s
overrides (`CLAUDE_CONFIG_DIR`, an auth override such as `ANTHROPIC_API_KEY`,
or a `CLAUDE_SECURESTORAGE_CONFIG_DIR` of your own; see above) print nothing. The launcher and the status line use the same fallback check. It exits 0
whatever happens, creates nothing, takes no lock, makes no network request and
logs nothing of its own. While the Fable store is usable, auto-switch does not
follow a Fable session on the default login (DESIGN A108): it runs on whatever
account the default login's other sessions need until it is resumed on the
Fable store, and the counting caption says so: `1 Fable session on the
default login not followed (start --check names it)`.

When a model allocation or Fable capability change removes the selected
account from Fable, tycswap saves its independently signed-in login and parks
the idle Fable store. With a native client still using it, the client keeps
its identity and new managed Fable starts wait. A new native Fable start can
refill a parked store with an enabled startup account whose plan supports new
Fable sessions, whose allocation includes Fable and whose known quota has room.
Without an eligible login the command explains the wait and exits. Enabled
auto-switch ticks record a ready account when quota becomes available. Both
`status` and `auto status` show this choice. The shared credential stays empty
until the next native start rechecks eligibility.

The recovered process keeps one account until exit. Its SessionStart hook
records that identity for UUID resumes. A resume waits if its account is
unavailable. Explicitly emptying the idle store with
`tycswap switch --store fable --empty` turns this recovery off.

### Launchers

Use an explicit verified real path for a manual launcher:

```sh
claude() { tycswap start -- /absolute/path/to/real/claude "$@"; }
```

The real path must not resolve to the launcher, including through symlinks.
If tycswap is installed, invoke it once and return its status. Otherwise execute
the real command once. Never retry after a nonzero result: that result can be
the child's own exit code. If `start` cannot safely resolve its default Claude
executable, it reports a launch error.

POSIX replaces tycswap with the child; Windows spawns and waits with inherited
standard streams and returns the child status. Windows console Ctrl+C behavior
requires native Windows integration validation; cross-vet is insufficient.

---

A direct independent session keeps its first recorded account identity across observations. A linked session updates its binding on a committed move. A resume uses the saved binding and rechecks the requested model’s available quota.

## tycswap use

The tray’s **Sessions…** opens the Sessions tab of the local or remote dashboard
through its one-time launch URL. The Sessions tab and terminal menu show
**Move to Mythos login**, **Move to Fable store** and **Move to default login** for a running
linked session with a usable destination. The displayed choices come from the
same placement checks as an explicit UUID. A click checks the current binding
again, including any client refresh in progress. A legacy session without a
link has no move actions.

The terminal picker shows the dashboard’s session title, the first eight characters
of its ID, its login and account, and its folder. A session without a title appears
as `session <short ID>`. Choosing a row passes the full ID to `tycswap use --session`.

```text
tycswap use <mythos|fable|default> [--session ID]
```

Moves a running linked Linux or WSL session to the requested login. The
default target session comes from the caller's session link. `--session`
accepts the UUID from the SessionStart hook and also works outside the
session. `use` changes that one link. Claude chooses its model separately.

After `use mythos` or `use fable`, the status line holds placement and shows
`Mythos login ready: /model claude-mythos-5-2` or
`Fable login ready: /model fable` until Claude reports that family.
`use default` selects the shared default login. A successful command exits
0. An unavailable login, missing binding, or busy source refresh lock exits
1 with a reason. A busy-lock message includes the lock’s last-modification
age when available. Invalid arguments are a usage error. An explicit choice
consents to an allocation exception for this move. Login readiness, known
quota and ownership checks still apply.

Managed native starts on Linux and WSL receive
`CLAUDE_SECURESTORAGE_CONFIG_DIR=<backup root>/links/<token>`.
`start --started` binds the link to the session UUID, process and selected
store, and places the session as the status line would (DESIGN A120, A122,
A125). An in-session `/resume` or `/clear` passes the process's link to the
session now running in it once Claude Code's session registry names that
session for the process: the hook binds it, else the next status line does,
and the session that held the link keeps its record as an ended session's;
`tycswap.log` says `Session <id> took over the link of session <id>`. A
nested client that inherited the link never takes it (DESIGN A109).
A resume gets a fresh link. If the same session is still open in another
terminal, the resumed copy takes over once Claude Code registers its process.
Its hook or next status line moves it to the login with room. The earlier
terminal keeps running on its existing login. The dashboard shows both
logins, and its move actions and `tycswap use --session ID` act on the
resumed copy. The scheduled tick removes links for
ended processes and moves eligible Mythos sessions when another ready
Mythos login has room. After a real Fable store tick it also gives each
linked Fable session without a held `use` choice the placement the status
line gives it (DESIGN A112). Link setup failure falls back to direct launch with
a notice. Machines without managed Claude accounts, native Windows and
macOS use direct launches. A session already running on a direct login
keeps its original status-line behavior. See [DESIGN A109](DESIGN.md#a109-session-links-for-native-claude-on-linux-and-wsl).

## tycswap mythos (removed)

### Synopsis

```text
tycswap mythos ...
```

### Description

`tycswap mythos` is removed with the Mythos mark (DESIGN A138): every form
exits 2 with `tycswap: error: tycswap mythos --allow was removed: tycswap cvp
shows what each account is offered, tycswap models ID SET excludes a model,
tycswap models ID --force mythos|fable|mythos,fable sets what is forced.` (the
form named as typed) and writes nothing. An account runs Mythos when its last known model catalog
lists a `claude-mythos-…` model ([tycswap cvp](#tycswap-cvp), DESIGN A136), or
when it is forced (`tycswap models ID --force mythos`, the roster's `mythos:
true`, which earlier versions wrote as a mark). A `mythos: false` of an earlier
version decides nothing and is dropped at the record's next write. Without a
known catalog answer and without a force the account is treated as not
running Mythos; nothing that deletes state (the Mythos selection) acts on such
an unknown answer. Every reader below takes that one answer; "marked" in this
section means an account that runs Mythos.
For quota, Mythos counts the reported 5-hour and weekly windows and any
scoped window whose name contains `mythos` (case-insensitive). When the
account reports no such window, Mythos counts its Fable window. Claude Code
checks Mythos access on every request against the live login, so a Mythos
session fails while the shared login sits on an account without it (DESIGN A106).

What the removed forms did is elsewhere: `tycswap cvp` shows which accounts
run Mythos and what decided, `tycswap models ID --force` forces an account
([tycswap models](#tycswap-models)). The force, the optional boolean `mythos:
true` in the Claude account record, follows the identity like the start
login's mark: re-add, re-login, move, swap and a forced import over that
identity keep it, a new identity starts without it, and export carries none.

`mythos` is a model family: the status line records a session on
`claude-mythos-…` (a change from Fable to Mythos is news and runs a tick).
While a live default-store session is recorded as Mythos (it counts while
its process lives, idle or not; closing it lifts the restriction) and Mythos
can be served, the scheduled tick (`auto --once`, `--observe`, `start
--started`) keeps the default login on the marked accounts. Mythos can be
served while a marked account of the pool (enabled, eligible, not
quarantined, or the live one) is below the 5-hour, weekly and counted-model
bars on the reading the engine decides on (an absent 5-hour window is room,
an absent weekly one is not), or the live account is marked and not at a hard
limit:

- An unmarked account is no target. A tick that finds no marked target says
  `no-compatible-model-target`, detail `no qualifying target that runs
  Mythos; keeping the current account`, and stays.
- A live account that is not marked hands over at once, whatever the
  cooldown of the engine's own switch, to a marked account below every bar
  (trigger `model-missing`); without one it stays and says
  `model-missing-no-target`, detail `the active account does not run Mythos
  (its model catalog or a force decides); no account that does is below every
  bar`. A switch by hand holds it for `autoswitch.cooldownSeconds`, as it
  holds every trigger.
- The Fable reservation's hand-over (`reserved`) takes marked accounts only.
- When Mythos cannot be served (no account marked, or every marked one over
  its bars and the live one, if marked, at a hard limit), nothing is
  restricted: the tick is the one without the session, and its `poll` event
  names `Mythos` in `unservable`. Once a marked account is below its bars
  again, the next tick restricts again.

`switch --strategy best` and the dashboard's *Next best* rank the marked
accounts only, as the engine does; `next-available` and a switch by hand are
not restricted. `auto.counting` carries `mythos`, the marked accounts, while
a Mythos session runs, and its caption says it: `live Mythos session: only
accounts 2, 5`, `Mythos not served: accounts 2, 5, which run it, have no
room`, or `Mythos not served: no account runs it (its model catalog or a force
decides)`.

`tycswap start` reads the session's model as for the store
([tycswap start](#tycswap-start)). For a Mythos session the candidates are the
accounts that run Mythos, ranked as start ranks (room first, then at a
limit, with a start hold); the start-login marks do not apply to it. With no
account marked it selects as for any session, after one notice:
`tycswap start: no account runs Mythos (tycswap cvp; tycswap models ID --force
mythos); selecting a start login as for any session.`, the force naming `, or
--force mythos,fable for an account forced to Fable` after `mythos` while an
account is. Every other session's
candidates and its current start login are also only marked accounts while a
Mythos session runs. The child of a Mythos session gets
`TYCSWAP_START_FAMILY=mythos`; any other child gets no such variable, an
inherited one removed, on the override paths too. `start --started` records
that family for the hook's `session_id` (not for `clear` or `compact`, and not
on a box without a store) before its tick, so the session counts before its
first status line; without a start hold it records and does nothing else.

The dashboard's Claude rows carry `mythos: true` when the account runs
Mythos, with a `Mythos` chip whose title says whether the catalog or a force
decided, and `mythosBy` as list JSON has it; the dashboard has no control
that sets it. `list` shows `(Mythos)`,
list JSON `mythos: true` on marked rows only, and the tray `Mythos` in the
row's tag. Not covered: Mythos sessions on the Fable store, the long-running
`tycswap auto` loop and hosted engines (they follow no session).

---

## tycswap models

`tycswap models --list [--json]`, `ID SET` and `ID --derived` show and set an
account's model allocation (DESIGN A125). `tycswap models ID --force
mythos|fable|mythos,fable|none [--json]` is the one override of the model
catalog (DESIGN A138): the account serves the families named although its
catalog does not offer them (Fable also over its plan), `none` clears it. The
set named is the set forced: `--force mythos` on an account forced to Fable
removes that force, `--force mythos,fable` keeps both, and every hint that
names `--force` names the account's whole set. It writes
the roster's `mythos: true` and `fableContinue: true`, the keys earlier
versions wrote as marks (so an existing `true` is a force), under the roster
lock, only when the record changes, and drops a `false` there. An API-key
account is refused (`Account-<n> is an API-key account; it runs neither
Mythos nor Fable.`, exit 1). When the force taken away leaves an account whose
login is the Mythos selection not running Mythos on a known catalog answer,
the selection is removed; on an unknown answer nothing is. `--force` goes with
an account alone (exit 2 with a set, `--derived` or `--list`), `--json` with
`--list` or `--force` (else exit 2, `--json goes with --list or --force`).

It says what it did, one line per family the account is forced to serve now
and per force it removed, in this order: `Account-3 is forced to serve
Mythos.`, `Account-3 is no longer forced to serve Fable.`, or `Account-3 is
forced to serve nothing.` when it forces nothing and removed nothing. A
removed Fable force that takes the Fable store's account off Fable adds `The
Fable store ran on Account-3, which no longer runs Fable: its Fable login was
taken out and the store is parked.`, or, while a session uses that login,
`The Fable store runs on Account-3, which no longer runs Fable: the store is
parked, and its running sessions keep that login.` A dropped Mythos selection
adds `Account-3's Mythos login is no longer selected: the account does not run
Mythos.`; a removed Mythos force that leaves the account's selected Mythos login
on no known catalog answer keeps it and adds `Account-3's Mythos login stays
selected but cannot be verified until its model catalog is known: tycswap cvp
--check 3`. `--json` is `{"schemaVersion": 1, "number": 3, "forced":
["mythos"], "removed": ["fable"], "fableStore"?: "emptied" | "parked",
"mythosSelection"?: "dropped" | "unverifiable"}`. `--list` adds
`forced: fable, mythos` where a force changes the answer, its JSON `forced`.
To keep a model off an account, its allocation excludes it: `tycswap models
ID SET`.

---

## tycswap cvp

### Synopsis

```text
tycswap cvp [--json]
tycswap cvp --check [ID] [--json]
```

### Description

Shows each account's model catalog answer: its Cyber Verification Program
grant and the model families it is offered, and whether it runs Mythos and
Fable and what decided. An account whose catalog offers Mythos runs Mythos,
and a known catalog decides whether it runs Fable; a force (`tycswap models
ID --force mythos|fable|mythos,fable`) makes an account serve a family its catalog does not
offer ([tycswap fable](#tycswap-fable), DESIGN A136, A138).

A check asks Claude Code's model selector, `GET
https://api.anthropic.com/api/model_selector/cc`, with the account's access
token (`Authorization: Bearer`, `anthropic-beta: oauth-2025-04-20`,
`anthropic-client-platform: claude_code_cli`). The answer lists the models
the account is offered and, on the models a grant covers, `program_badge`
(`"message": "CVP: Defense Access"`), the text Claude Code shows on its
start screen. A badge whose message starts with `CVP:` is `granted` (the
tier is the rest of the message), a catalog without one, another badge
included, `none`; a catalog without models (`model catalog: no models`), a
failed request (HTTP status, timeout, network, a redirect, which is never
followed, or a body without the catalog), no token, or a catalog for
another organization than the account's recorded one is `unknown` with the
reason. The token is the one the usage fetch takes, refreshed only where
the fetch would refresh it (the live login's while nothing owns it and it is
the slot's backup lineage, an inactive backup's while no session runs on
it); a live credential that is not the slot's backup lineage gives no token,
and a refresh answered `invalid_grant` marks the login dead as the usage
fetch does, so it is not refreshed again. Status, tier, model ids, time and
reason are kept in `cache/cvp.json` by account identity, so an answer
follows its account across slots; neither the token nor the body is logged
or kept. A known answer (`granted`, `none`) is replaced only by another
known answer: an unknown one leaves it, at any age, with the failure noted,
and the check is retried after an hour. A `cvp.json` of a newer schema is
left as it is; `tycswap remove` drops the removed account's answer. One
check runs at a time on the box.

Checks run by themselves: each round of the scheduled tick (`auto --once`,
also while auto-switch is off), of the `tycswap auto` loop and of the
dashboard's engine checks every due account, one after the other, after the
Codex tick (none in a dry run, none while another process checks): accounts
never checked first, then the oldest answer or failed check among those due:
a known answer a day old, an unknown one or a failed check an hour old. A
round stops at the first check the network gave no answer (no connection, a
timeout, a token refresh without a verdict), so an offline box sends one
request a round. `tycswap add`, `tycswap add --login` and `tycswap enable`
check the account they stored or enabled at once and print `Model catalog of
Account-N: CVP granted (Defense Access)`, `no CVP grant` or `unknown:
<reason>`; when another check still runs after five seconds they print `Model
catalog of Account-N: not checked, another check is running; tycswap cvp
--check N checks it`. Disabled accounts are checked too; API-key accounts
never are (DESIGN A138).

Without `--check` the command lists every account: its number, email, `CVP:
<tier>`, `CVP: none` or `CVP: unknown (<reason>)` with the answer's time
(UTC) and age (`checked 2026-11-30 12:00 UTC (2d ago)`), the families
offered (`offers fable mythos opus`) and a failed check with its time and
age (`last check failed 2026-12-02 12:00 UTC (5m ago): <reason>`), or `CVP:
not checked yet` / `CVP: not checked (API-key account)`, then `Mythos: yes,
offered`, `yes, forced`, `no` or `unknown` (no known catalog, nothing
forced), and `Fable: yes, offered`, `yes, forced`, `no`, `yes|no, plan
<plan>` (no known catalog), `no, API key` or `unknown`. `--check` checks every checkable account,
or only the one ID names, then lists the same rows for them; it waits up to a
minute for a check in progress. `--json` writes `{"schemaVersion": 1,
"accounts": [{"number", "email", "mythos", "mythosBy"?, "fable", "fableBy", "cvp": {"status",
"tier"?, "checkedAt"?, "reason"?, "failedAt"?, "failure"?}, "offered"?}]}`.
A store without a roster lists no account and exits 0.

Exit codes: 0 done; 1 for an unknown or ambiguous ID, a store error, or
another check still running after a minute; 2 for a usage error (an ID
without `--check`, a second ID, an unknown option).

`list` marks a grant `(CVP: <tier>)` and an unknown answer `(CVP ?)`; list
JSON and the dashboard's rows carry `cvp`, `offered`, `fableCapable` and
`fableBy` (see [tycswap list](#tycswap-list)); the dashboard shows a `CVP`
chip with the tier as its title, or `CVP ?` with the reason, and a `runs
Fable` chip that says whether the catalog or a force decided; the tray adds
`runs Fable` and `CVP: <tier>` to the row's tag, and `over Opus share` for
an account over its share (DESIGN A140), its menu line `keeps 45% for Fable`
for one within it; the terminal dashboard's account rows mark an account
over its share `(over Opus share)`, its card adding the share line.

---

## tycswap run, env, map, unmap (removed)

### Synopsis

```
tycswap run|env|map|unmap [ARGS...]
```

### Description

Removed on the operator's ruling of 2026-11-10 (DESIGN A92). Every Claude
session uses the shared default login, which tycswap switches; nothing pins a
terminal, shell or directory to one account any more. Each of the four names
exits `2` before reading the store, with

```
tycswap: error: tycswap run was removed: every Claude session uses the shared default login, which tycswap switches. Start plain claude; claude --resume <id> continues a former profile's conversation there.
```

on standard error (the name is the one given) and nothing on standard output.
When `CLAUDE_CONFIG_DIR` names a former profile, `Start plain claude` reads
`CLAUDE_CONFIG_DIR still names a former tycswap profile: unset it first (unset
CLAUDE_CONFIG_DIR; fish: set -e CLAUDE_CONFIG_DIR; PowerShell: Remove-Item
Env:CLAUDE_CONFIG_DIR), then start plain claude` instead.

A profile `run` or `env` created stays under `<backup root>/sessions/`. While a
Claude session still runs in it, it keeps its account (`accounts-in-use`, A89).
In a shell whose `CLAUDE_CONFIG_DIR` still names one, tycswap's own commands
work on the default login (see ENVIRONMENT), but `claude`, plain or through
`tycswap start`, which passes the environment on unchanged, still uses that
profile until `CLAUDE_CONFIG_DIR` is unset.

The leftovers retire on their own, on each scheduled round of `tycswap auto`
or the app (not a dry run, not a status line's tick). For every account,
disabled ones included, whose profile no Claude process uses:

- Its conversations (`projects/`) are copied into the default profile's
  `projects/` where missing, once (`.tycswap-history-copied` in the profile
  records it), so `claude --resume <id>` finds them on the default login.
  Nothing in the default profile is replaced (a namesake of another size is
  logged with both paths and sizes); the profile keeps its copy.
- On the live account, the profile's login is dropped and its claim released
  when the login is empty, the live login's own lineage, or stale (the stored
  login was rewritten while the profile ran). The stored login and the live
  credential are never written. Another lineage keeps its claim, and the
  account stays held (`conflicting credential owners`) until it is signed in
  again with `tycswap add --login`.
- On any other account, a stale profile login is dropped the same way, and so
  is one of another lineage that expires no later than the stored login
  (unless that stored login is known dead), without asking the token or
  profile endpoint; one whose expiry or the stored login's cannot be read is
  held without a request. Otherwise the verified release of `tycswap switch`
  saves the profile's login into the slot and releases the claim. A login
  whose access token expired is verified by refreshing its own token, written
  back into the profile first; a refused refresh drops it and keeps the
  stored login. A refreshed login the profile cannot store is saved into the
  slot when the token response names the account, else kept in
  `.creds-<n>-<email>.enc.recovered` (0600) beside the slot's stored login,
  which the warning names and the slot's next stored login removes. A
  release that cannot verify the login (a 401 or 403 from the identity
  check, or an identity naming another account) is stored as the account's
  ownership reason until the login changes, and that login is not asked
  about again; a refresh or identity check that failed in transport (no
  answer, a timeout, a 429, a server error) is tried again after the usage
  failure backoff, 30 seconds doubling to 10 minutes.

A held profile is logged once per login as
`Account-<n> profile retirement held: <reason>` (later rounds at debug level)
and tried again when its login changes. An interrupted release finishes on the
next round.

### Exit status

`2`.

---

## tycswap recovery (removed)

### Synopsis

```
tycswap recovery record [ARGS...]
```

### Description

Removed on the operator's ruling of 2026-11-17 (DESIGN A95) with the rest of
the handover after a limit: the dashboard's *Continue after a limit* card, its
*Continue in Codex…* button, the `/api/recovery/*` routes, the tray's
*Session at limit* item and `autoswitch.handoverWaitMinutes`. Only `record`,
the lifecycle hook a former session group installed (DESIGN A78), still
answers. It prints, before reading the store,

```
tycswap: error: tycswap recovery was removed: a session parked on a limit goes on when the login has room.
```

on standard error and nothing on standard output. Any other `tycswap recovery`
is an unrecognized argument (exit `2`). The `recovery/` directory the feature
wrote in the backup root is left as it is and never read.

### Exit status

`0`, so a session that still runs the hook is not blocked.

---

## tycswap auto

### Synopsis

```
tycswap auto [--once] [--json] [--interval SECONDS] [--five-hour-threshold PCT]
           [--seven-day-threshold PCT] [--model-threshold PCT] [--cooldown SECONDS]
           [--dry-run] [--debug] [--observe]
tycswap auto on [--if-unset]
tycswap auto off
tycswap auto status [--json]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--once` | flag | off (loop) | Runs a single tick; the exit status is the tick outcome. |
| `--json` | flag | off | Emit JSONL events (compact) instead of human lines. |
| `--interval` | float seconds | `autoswitch.intervalSeconds` (60) | Clamped to 15–3600. |
| `--five-hour-threshold` | float percent | `autoswitch.fiveHourThreshold` (85) | Clamped to 50–100. |
| `--seven-day-threshold` | float percent | `autoswitch.sevenDayThreshold` (97) | Clamped to 50–100. |
| `--model-threshold` | float percent | `autoswitch.modelThreshold` (95) | Clamped to 50–100; applies to every model window session following counts. |
| `--cooldown` | float seconds | `autoswitch.cooldownSeconds` (300) | Clamped to 0–86400. |
| `--dry-run` | flag | off | Evaluate and report but never switch. |
| `--debug` | flag | off | — |
| `--observe` | flag | off | Implies `--once`. Reads Claude Code's status line JSON on stdin; see below. |
| `on` / `off` | verb | — | First argument only. Turns auto-switch on or off: writes `autoswitch.enabled`, prints `Auto-switch on.` / `Auto-switch off.` and logs `Auto-switch turned on (cli)` / `off (cli)`; exit 0. |
| `--if-unset` | flag | off | With `on` only: write the key only when `settings.json` does not set it yet. Prints `Auto-switch on.` when it wrote, else `Auto-switch left as it was: on.` / `off.`; exit 0 either way. |
| `status` | verb | — | First argument only. Prints `Auto-switch: on` or `Auto-switch: off`; with `--json`, `{"schemaVersion":1,"enabled":true}`; exit 0. While an account keeps part of its week for Fable and Mythos it adds `Fable reserve: 50% of an account's Fable or Mythos window room is kept in its week; other models fill the rest` and one line per such account, `  Account-1: 45% of the week kept for Fable and Mythos (week 70%, Fable window 10%) · over its Opus share`; `--json` adds `opusShare`, `{"share": 50, "accounts": [{"number", "reserve", "free", "over", "weekPct", "window", "windowPct"}]}` (DESIGN A140). |

Command-line values override the corresponding `settings.json` values for this
run only, then are re-clamped to the ranges above. After `on`, `off` or
`status` only the arguments listed with them are accepted; anything else is a
usage error.

### Description

**On and off** (DESIGN A83). Auto-switch runs only while `autoswitch.enabled`
is true, and it is false until something turns it on: `tycswap auto on`, the
tray's or the dashboard's Start, or a provisioner's `tycswap auto on
--if-unset`, which never overrides a choice already made. Every tick reads the
key first, also in the loop and in the app's engine. While it is off, a tick
asks for no usage and switches nothing, emits one `no-switch` event with reason
`disabled` (`auto-switch is off; tycswap auto on turns it on`), and `--once`
exits 2; the Codex tick does not run either. A real `--once` that finds it off
returns before the session policy's process scan and builds no Codex engine,
but still retires a former session group (see below), which never moves the
default login. The loop and `--once` print `Auto-switch is off; tycswap auto
on turns it on.` once on stderr, and the loop's `Auto-switch running` banner
shows only while it is on. A `--dry-run` tick says `warning: auto-switch is
off; this dry run shows what it would do` and then decides as usual, for both
engines. `tycswap auto off`, the tray's toggle and the dashboard's Stop turn it
off.

Watches the active account's usage and proactively switches before one of its
windows reaches its limit. In loop mode it polls every interval; in `--once` mode it
evaluates a single tick and exits with the outcome as the status code — the
form intended for cron. Switching proactively (while the old account is still
valid) is what keeps the change safe under the macOS Keychain propagation
latency.

Before polling, a real tick returns verified unused former `run`/`env`
profiles of its candidates to their account slots through the same locked
release as an explicit switch. Each scheduled round (`auto --once`, each
interval of the loop, the app's hosted loop; whether auto-switch is on or
off, never a dry run or a status line's tick) retires every former profile
no Claude process uses, of every account, disabled and live ones included:
see [tycswap run, env, map, unmap (removed)](#tycswap-run-env-map-unmap-removed).
A running or unverifiable profile keeps its login and claim. If these
profiles hold the remaining alternatives, the tick emits `no-switch` with
reason `accounts-in-use` and account-specific details, rather than
`all-exhausted`, and retries at the ordinary cadence; a `reserved` or
`model-missing` hand-over says only its own `…-no-target`. Web account rows
include `ownershipBlockReason` when held. An idle profile awaiting release
counts as eligible until a release refuses its login; the reason is then
stored and shown until that login changes. A target that becomes unavailable
during guarded preparation reports `no-switch` with reason
`account-unavailable` and the ownership detail.

Auto-switch rotates between subscription accounts only (DESIGN A33). An
API-key account is never a target, not even when every subscription account
is at its limit (the tick reports `all-exhausted` instead), and when one is
active the engine leaves it alone with the `no-switch` reason `active-api-key`:
moving onto or off an API key changes how Claude Code authenticates, which a
running session does not pick up, so only the user makes that switch.

**One bar per window** (DESIGN A34). The 5h window, the 7d window and each
per-model weekly window session following counts are judged against bars of
their own: `autoswitch.fiveHourThreshold` (85), `autoswitch.sevenDayThreshold`
(97) and `autoswitch.modelThreshold` (95). The 5h window bursts (a fan-out of
parallel subagents can fill it between two polls), so its bar is the lowest;
the weekly windows creep, so they can run close to full. A bar of 100 means
"never move proactively on this window"; only an actual at-limit does. A tick
moves when a window has reached its own bar, and when more than one has, the
costliest names the move: the 7d window, then a counted model week, then the
5h window. The proactive checks (landing below the bar, beating the active
account by `autoswitch.hysteresisPct`) are made on that window alone; a
candidate that reports no window of that class is judged on its weekly figure,
except on a 5h move: a candidate without a 5h window has no 5h limit and is a
target when it is below every bar of its own (DESIGN A96).
Whatever the trigger, a candidate whose week, or a counted model week, is
spent is never a target. The startup line names the 5h and 7d bars (`Auto-switch
running: 5h 85% · 7d 97%, every 60s`); the poll line carries the
7d bar (`(7d bar 97%)`); the `below-threshold` reason names the window closest
to its own bar (`7d 50% < 97%`), and a switch names the window that made it
(`(proactive, 5h)`). The poll cadence escalates on the lowest bar in force (the
model bar only while a model window is counted), so from 15 points
under the 5h bar the active account is fetched more often. A `settings.json`
that still carries the single `autoswitch.threshold` seeds the 7d bar.

Which accounts qualify as targets is governed by the bars, hysteresis,
cooldown, and quarantine rules; the order in which qualifying targets are
tried is governed by `autoswitch.strategy` — earliest weekly renewal first
(`soonest-reset`, the default) or most headroom first (`best`). See
[SETTINGS](#settings) for the ordering rules.

**A login without a counted model's window hands over** (DESIGN A73). When the
active account reports usage but no window for a counted model, while
another account reports one (a Pro login when Fable is counted),
the tick moves to an account that reports it and is below every bar: the
`switch` line names the `model-missing` trigger and no window, and with no such
account the tick reports `no-switch` with reason `model-missing-no-target` and
stays. The cooldown of the engine's own switch does not hold this move (a
switch by hand's does, DESIGN A94): the sessions that run the model
cannot run at all until the login moves (DESIGN A77).

**The default login follows its sessions' models** (DESIGN A76, A97). A
`--once` tick counts the per-model windows of the model families the default
profile's live sessions run, as recorded by `--observe` from their status
lines; with no records nothing is counted. No setting or flag replaces that
set: `autoswitch.model` and `--model` were removed (DESIGN A97). The loop and
the dashboard's or the TUI's hosted engine never follow sessions and count 5h
and 7d only.

**A derived model nobody can serve is not counted** (DESIGN A91). A model
counted this way stays counted only while some account the tick may use (enabled,
rotation-eligible and not quarantined, or the live account) is below the
model bar on that model's window and below the 5h and 7d bars, judged on the
cached reading the engine still decides on: younger than 5 minutes, or up to
an hour old while the engine extends its trust (failed fetches, a next poll
not yet due); a sentinel (no credential, an expired token an owner holds)
serves nothing. An absent 5h window is room.
A dropped model is named in the `poll` event as `unservable` (`not counted: Fable
(no usable account can serve it)` on the human line), and the tick decides on
5h and 7d. A live Mythos session restricts the login to the accounts marked
for Mythos while one of them has room, and names `Mythos` there otherwise
([tycswap mythos](#tycswap-mythos)). `list`, `status`, `start` and the dashboard's at-limit marks count
the same models.

**A window whose reset has passed reads 0 %** (DESIGN A91). The engine, the
policy, `start`, the at-limit marks of `list`, `status`, the TUI and the
dashboard, and the dashboard's and tray's rows read a cached window whose
`resets_at` lies in the past as renewed: 0 % with its next reset unknown (no
`resetsAt`, sorted with the unknown renewals under `soonest-reset`). An
account at 100 % before its reset is a target again without waiting for its
next fetch while its last reading is still trusted, in practice younger than
5 minutes, since an account parked at its limit falls due for a poll at that
reset; otherwise it becomes one after that fetch.

**The default login leaves Fable-capable accounts to Fable work** (DESIGN
A77, A91). While every live default session has a
recorded model, none of them Fable, the scheduled tick reserves every account
that can continue Fable (its plan, or a recorded `fableContinue` capability)
and still has Fable room: it reports a Fable window under
`autoswitch.modelThreshold`, or one whose reset time has passed. An account
whose Fable week is spent is never reserved. Under either strategy a
reserved account sorts after every qualifying account that cannot,
within the same bar tier, and is taken only when nothing else is left. When the
active account is reserved and every window is under its bar, the tick hands
over to an account that cannot run Fable as soon as one is below every bar:
the `switch` line names the `reserved` trigger and no window
(`Switched Account-5 -> Account-2 (b@example.com) (reserved)`), the cooldown
applies as to a proactive move, and with nothing to hand over to the tick
reports `no-switch` with reason `reserved-no-target` and stays. A live session without a recorded model (one that has not
drawn its status line yet, or draws none, as a headless run) or a Fable
session reserves nothing, and when a Fable session appears on a login without
a Fable window the `model-missing` move follows at once. All default sessions
share one login: while one of them runs Fable, every one of them runs on a
Fable-capable account. Subagents run on their main session's login, and only
the main session's model is recorded.

**The Fable store's tick** (DESIGN A102). While auto-switch is on and the
Fable store is on (it has Fable logins and holds one, see `tycswap switch`),
`--once` runs a second tick after the default one, for the Fable store. With
auto-switch off there is no second tick; a real `--once` run still stores a
login Claude Code rotated in the Fable store as that account's Fable login,
and does nothing else there. The tick
harvests the store's rotated login first, then decides as the default tick
does over the *Fable pool*: the accounts that are enabled and
rotation-eligible, can run Fable, hold a Fable login and are not quarantined
in `fable/autoswitch_state.json` (the default store's quarantine does not
exclude). It counts every Fable window the accounts report, always, with no
reservation, and reads the same usage rows, fetched with the default login.
A switch installs the target's Fable login in the Fable store
(`EngineSwitchFable`); the default login, the roster and `~/.claude.json`
are untouched. It keeps its own cooldown and hold: a switch of the Fable
store by hand holds only this tick, a default one only the default tick. A
Fable login the server rejects (`invalid_grant`) is quarantined in the
Fable state file only, and a new Fable login releases it
(`credentials-replaced`). A real Fable tick also refreshes at most one idle
Fable login, the one refreshed longest ago, when that was more than 14 days
ago (its `expiresAt` less 8 hours), so its refresh token does not expire
unused, and logs `Kept the Fable login of account <n> alive`. Before it
decides, a real Fable tick checks the store's live login itself, whose usage
is the default login's: once its access token has expired, it refreshes it
in the store under the store's Claude Code locks (`RefreshFableLiveGuarded`),
and a refresh the server rejects quarantines it in the Fable state file. A
live login quarantined so is left at once: the store moves to the account the
cached usage ranks first among those with a usable Fable login (`switch`,
trigger `failover`, logged `by engine:failover`), or, with none, it is emptied
(`no-switch`, reason `no-viable-target`; `tycswap start` then sends Fable
sessions to the default login and says so). A switch of the Fable store by
hand holds that move for the cooldown, as it holds the tick; the quarantined
login already counts as unusable for `start`. The default login is never read
or written. `--dry-run` runs both ticks dry. After a real Fable tick, each
live linked Fable session without a held `use` choice gets the status line's
placement (DESIGN A112), actor `tick`, in either direction, with one try of
its refresh lock: a busy one defers the move to a later tick, and a move
that needs an allocation decision is left alone. The tick prints no event
for it; `tycswap.log` names the move. The loop and
the dashboard's hosted engine run no Fable tick. A dead default login leaves
the account's usage unknown, so neither store takes it until it is signed in
again.

**Beside the Fable store the default store leaves it its accounts** (DESIGN
A102). While the Fable store is usable, the scheduled tick counts only the
sessions recorded on the default store, a Fable session among them not
(DESIGN A108; `tycswap start --check` names it), and always reserves the Fable pool's
accounts with Fable room and the Fable store's live account, whatever the
sessions run: the default login fills the accounts whose Fable week is
spent. An account with Fable room but no Fable login is not reserved. An
account whose Mythos login a live session uses is reserved too, and ranks
last, after the Fable store's account (DESIGN A131): the default login on
either hands over only to an account of a lower rank below every bar, never
between two accounts whose Mythos logins are in use, and otherwise reports
`reserved-no-target` and stays. With
the Fable store off or unusable, or without Fable logins, the reservation
above applies unchanged.

**Each account keeps part of its week for Fable and Mythos** (DESIGN A140).
An account that runs Fable or Mythos (its model catalog, a force or its plan;
not an API key, not one an explicit allocation keeps off both) and whose Fable
or Mythos window has room keeps `autoswitch.fableReserve` (50) × (100 −
window %) / 100 of its week: at Fable 0 % half its week, at 50 % a quarter,
with the window at `autoswitch.modelThreshold` nothing. The window is the one
A111 meters the family by, and of two families the one with more room. The
account is within its Opus share while its week headroom is greater than that,
over it otherwise; an account without a week or window reading is ranked as
before, never as over. Where the tick reserves (above) and no session on the
default login runs Fable or Mythos, the default login ranks accounts, best
first: without a reserve; within their share; within it and the Fable store's
account, then the one whose Mythos login is in use; over their share last
(rank 4), within each bar tier. A default login on an account over its share
whose Fable or Mythos login can use what it keeps (a Fable login in the Fable
pool, or a ready Mythos login while Mythos has room) hands over with the
`reserved` trigger, the cooldown and A131's recheck to an account of a better
class below every bar: `Switched Account-1 ->
Account-2 (b@example.com) (reserved: Account-1 is over its Opus share: week
70%, Fable 10%, 45% kept for Fable and Mythos)`, the JSON `switch` event
carrying that as `detail`. With none it stays: `reserved-no-target`, `the
active account is over its Opus share: …; no account within its Opus share is
below every bar`. An account over its share without such a login is not
left: only a session on the default login reaches its Fable or Mythos room.
An account within its share hands over only where the
reservation above would leave it (to an account without a reserve: `… is
within its Opus share: …; no account without a Fable reserve is below every
bar`); one it leaves to the default login, such as an account with Fable
room but no Fable login beside a usable Fable store, ranks after the free ones
and is not left. A switch by strategy, *Switch now*, *Next best* and
`auto.ranking` rank by the same classes, within each bar tier; with
`autoswitch.fableReserve` 0 they still take the Fable store's account and one
whose Mythos login is in use after the other reserved accounts. An idle Opus
start takes the accounts over their share, the Fable store's and a busy
Mythos login's last, in that order; among the others the bar tier decides
before the class, so a login below every bar is taken before one over a bar.
The markers, lines and chips show an account's share also where no tick
applies the rule (a Fable or Mythos session on the default login, the
long-running loop) and where the account is not left. With
`autoswitch.fableReserve` 0 the tick decides as without the rule.

**Retired session groups give their account back** (DESIGN A78). Session
groups and `tycswap claude` are gone. A scheduled tick that is not a dry run
(not a status line's `--observe` tick), also while auto-switch is off (DESIGN
A83), retires each former group once no
session runs in its profile: its login goes back to the account's slot through
the verified release (an unfinished group switch is reconciled first, and a
login whose access token expired is refreshed on a later tick, so its
ownership can be verified), its conversations are copied into the default
profile where missing, so `claude --resume` continues them, and its control
files go; the profile directory stays. A released account is reported with the
`group-release` event. A login the server rejects (`invalid_grant`) is dead:
it is dropped with its claim, and the account's stored login stays as it was.
A login whose ownership cannot be verified otherwise keeps its claim, so no
rotation takes it, and is retried on the next tick.

**`--observe`** (DESIGN A75) is the status line's trigger. It reads the JSON
Claude Code passes its status line. When a `rate_limits` five-hour or weekly
window there is within 15 points of its bar, it marks the active account's
usage poll due and runs one tick, which fetches it at once instead of on its
poll plan; one observation per 15 seconds passes across every session, and a
backoff or a recent 429 still holds.
Below the margin it exits 2 without a tick, unless the session's model is new
or changed (below). A spend limit and an absent window (Ultra accounts have no
five-hour limit) never count. In the default profile it also records the model
family the session runs, and when that is news (the session's first status
line, or a model change) it runs one tick at once on the cached usage, without
taking the 15-second slot, so the login follows the session's model before the
next timer tick (DESIGN A77); in a retired group's profile it marks that
group's account instead. Run by a session on the Fable store, it records the
session's store as `fable` (a change of store is news, as a change of model
is) and marks the Fable store's live account due instead of the default
login's (DESIGN A102). flakelab's status line command passes
its input to `tycswap auto --observe` in the background. While auto-switch is
off, `--observe` still records the session's model but marks no account due,
runs no tick, prints the one `no-switch` `disabled` line and exits 2; with
`--dry-run` it decides as any dry run does.

**Codex accounts.** When `autoswitch.codexEnabled` is true (the default) and
tycswap holds Codex accounts, or an un-imported codex-auth registry exists, `tycswap
auto` also runs a Codex engine in the same process, while auto-switch is on. It is a second, small
engine, not a mode of the Claude one: each tick reads every Codex account's
usage and, when the active account's worse window (5h or weekly) is at or above
the Codex threshold, switches to the enabled OAuth account with the lowest
worse window that is below the threshold and at least `autoswitch.hysteresisPct`
below the active account. The Codex threshold is `autoswitch.codexThreshold`,
or the effective `--seven-day-threshold` / `autoswitch.sevenDayThreshold` when
that is 0 (DESIGN A34); at 100 it moves only off an account at its limit. An
account with no measurement is never switched away from. Cooldown, quarantine
and the counted model windows apply to Claude only; Codex API-key accounts are never targets,
as Claude ones are not. `--dry-run` applies to both engines.

The dashboard's Auto tab (`tycswap web`) runs the same Codex engine beside its
Claude one (DESIGN A47).

With `--once`, the Codex tick runs after the Claude tick, and the exit status
is the Claude tick's outcome. In loop mode the Codex engine ticks on its own
goroutine, once at launch and then every interval, so a slow Codex fetch never
delays a Claude switch; a Codex failure never stops the loop.
A Codex switch rewrites `~/.codex/auth.json`, so it affects the next codex
session started, not one already running.

### Files

Reads `sequence.json`, `settings.json`, `cache/usage.json`. `on` and `off`
write `autoswitch.enabled` in `settings.json` under `.settings.lock`, as
`tycswap config set` does. Reads and writes
`autoswitch_state.json` (cooldown, quarantine, the active account's failover
count and idle-hold start, and reads `tycswap start`'s start holds) under
`.autoswitch_state.lock`.
Reads and writes `live_lineage.json`, and harvests a token Claude Code
refreshed itself into the live slot's backup, as `list` does; `--dry-run`
writes neither (DESIGN A68). The Fable tick reads and writes
`fable/autoswitch_state.json` under `fable/.autoswitch_state.lock`,
`fable/live_lineage.json`, the Fable logins in `credentials-fable/` and the
Fable store's `.credentials.json`, as `tycswap switch --store fable` does;
`--dry-run` writes none of them.
A real switch writes the same files `tycswap switch` does. The Codex engine
reads and writes the files `tycswap codex switch` does.

### Exit status

Loop mode returns `0` on a clean stop. `--once` returns the tick outcome:

| Code | Outcome |
|------|---------|
| `0` | Switched (or, in `--dry-run`, would have switched). |
| `1` | Error (network trouble, lock contention, transient freshen failure). |
| `2` | No action needed (below threshold, cooldown, idle), or auto-switch is off (`no-switch` `disabled`). |
| `3` | Blocked: a switch was wanted but no viable target exists / all exhausted. |

With the Fable store's tick (DESIGN A102) the status is the more significant
of the two outcomes: `1` if either tick errored, else `0` if either switched,
else `3` if either was blocked, else `2`.

A construction or configuration error before the first tick exits `1`.

### Output

Human mode prints one timestamped line per event, colored by kind. `--json`
prints one compact JSON object per event on its own line (JSONL). Every event
object carries `schemaVersion` (1), `event` (the kind), `ts` (RFC3339 UTC with
a `Z` suffix), plus per-kind fields:

| `event` | Fields |
|---------|--------|
| `poll` | `active` (`{number,email}` or null), `headroomPct` (`{num: float|null}`), `threshold` (float: the 7d bar), `fetchErrors` (`{num: msg}`, optional), `windowsPct` (`{num: {label: float}}`, optional), `unservable` (`[name]`, optional: derived models not counted because no usable account can serve them, DESIGN A91) |
| `switch` | `trigger` (`proactive`\|`at-limit`\|`failover`\|`reserved`\|`model-missing`), `axis` (`5h`\|`7d`\|`model`: the window that made the tick move; empty under `failover`, where usage was unreadable, and under `reserved` and `model-missing`, where the account decided), `from` (ref), `to` (ref), `warnings` (array), `dryRun` (bool), `detail` (string, a `reserved` hand-over off an account the Opus share ranks, DESIGN A140; absent otherwise) |
| `group-release` | `group` (`fable`\|`opus`), `released` (`{number,email}`): a retired group's account returned to its slot |
| `no-switch` | `reason` (string), `detail` (string); `accounts-in-use` when held profiles prevent rotation, `account-unavailable` when guarded target preparation loses availability; under `active-usage-unknown` and `active-idle`, `detail` ends in ` · <skip reason>` while the active account's `list --json` row carries `usageRefresh.skipReason`; `disabled` while auto-switch is off, then the tick's only event |
| `account-quarantined` | `number`, `email`, `reason` |
| `account-unquarantined` | `number`, `email`, `reason` |
| `all-exhausted` | `earliestResetAt` (string or null) |
| `sleep` | `seconds` (float), `until` (string) |
| `error` | `message` (string), `transient` (bool) |
| `config-warning` | `message` (string) |
| `blocked-with-room` | `accounts` (slot strings): the live account is over a bar and the tick was blocked while these enabled, eligible accounts are below their 5h and 7d bars, kept out by a counted model window or an ownership hold; once per change of the set, never for a hysteresis or cooldown hold (DESIGN A91, see LOG) |
| `live-login-changed` | `from`, `to` (slot strings): the live login changed without a tycswap switch, reported once per change (see LOG) |

Every event of the Fable store's tick (DESIGN A102) carries `"store":
"fable"` beside its own fields, and its human line starts with `Fable store:
`; the default tick's events carry no `store`.

The Codex engine reports a tick only when it switched or failed, or on every
tick under `--dry-run`. Its human line carries the same `HH:MM:SS` prefix as
the Claude events and is coloured the same way (a switch accented, an error in
yellow, anything else dimmed): `<HH:MM:SS>  codex: <detail>` (`codex:
<outcome>` when there is no detail), with ` — restart codex (pid <pids>) for it to take effect`
appended when codex processes are running. `<detail>` is one of `switched <a>
(<pct>%) -> <b> (<pct>%)`, `would switch <a> (<pct>%) -> <b> (<pct>%)`, `account
<n> at <pct>% (below threshold)`, `account <n> at <pct>% and no better
candidate`, `account <n> usage unknown`, `no managed account active`, `no
rotatable accounts`, `snapshot failed (<error>)`, or `switch failed: <message>`.
Under `--json` it is one compact line, `{"schemaVersion": 1, "event": "codex",
"ts": "<RFC3339 UTC, Z suffix>", "outcome": ..., "detail": ..., "switchedTo":
<num>|null, "runningPids": [...]}`; `ts` has the format of the Claude events'
`ts`, and `outcome` is `ok`, `switched`, `blocked`, `no-accounts`, or `error`.

A handled error in `--json` mode is emitted as the compact error envelope
(see JSON OUTPUT CONTRACT) on stdout.

### Errors

| Message | Exit |
|---------|------|
| `argument --interval: invalid float value: '<v>'` (and each `--*-threshold`, `--cooldown`) | 2 |
| `argument --interval: expected one argument` (and the others) | 2 |
| `--model was removed: auto-switch counts the models the sessions run.` (the one stderr line for `--model`, DESIGN A97) | 2 |
| `unrecognized arguments: <tok>` (including the removed `--threshold`, and anything after `on`, `off` or `status` they do not take) | 2 |
| A `ClaudeSwitchError` before the loop | 1 |

### Example

```
$ tycswap auto --once --json
{"active":{"email":"alice@example.com","number":1},"event":"poll","fetchErrors":{"1":"http-429","2":"http-429","5":"http-401"},"headroomPct":{"1":null,"2":null,"3":null,"5":null},"schemaVersion":1,"threshold":80.0,"ts":"2026-07-17T20:52:55Z"}
{"detail":"1/3 before failover","event":"no-switch","reason":"active-usage-unknown","schemaVersion":1,"ts":"2026-07-17T20:52:55Z"}
$ echo $?
2
```

A cron entry that checks every five minutes and appends output to a log (it
does nothing until `tycswap auto on` has run once):

```
*/5 * * * * tycswap auto --once --json >> tycswap-auto.log 2>&1
```

cron runs with a minimal `PATH`; the entry finds `tycswap` only when its install
directory is on cron's `PATH`. Either set a `PATH=` line at the top of the
crontab that includes that directory, or place `tycswap` in a directory cron
already searches.

### See also

`tycswap switch`, `tycswap codex switch`, [SETTINGS](#settings), [SIGNALS](#signals).

---

## tycswap config

### Synopsis

```
tycswap config [list] [--json] [--debug]
tycswap config get <KEY> [--json] [--debug]
tycswap config set <KEY> <VALUE> [--debug]
tycswap config unset <KEY> [--debug]
tycswap config path [--debug]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--json` | flag | off | Only with `list` or `get`. |
| `--debug` | flag | off | — |

`KEY` is a dotted settings key (see SETTINGS). The default action with no
positional is `list`.

### Description

Reads and edits `settings.json` in the backup root. `list` shows every key with
its effective value and whether it is explicitly set; `get` reads one key; `set`
validates and stores one key (writing only that key, never freezing the other
defaults into the file); `unset` removes one key; `path` prints the settings
file path. Values are validated strictly on `set`: an out-of-range or mistyped
value is rejected rather than silently clamped.

### Files

Reads and writes `settings.json`.

### Exit status

`0` on success; `1` on a handled error (`ConfigError` — unknown key, out of
range, wrong type, corrupt file); `2` on a usage error.

### Output

- `list` (human): aligned `key  value` rows; unset keys are tagged `(default)`.
- `list --json`:
  ```
  {"schemaVersion":1,"path":"<settings.json>","settings":[{"key":"<k>","value":<v>,"isSet":<bool>},...]}
  ```
- `get` (human): the bare value; `get --json`:
  `{"schemaVersion":1,"key":"<k>","value":<v>,"isSet":<bool>}`.
- `set`: `<key> = <value>`.
- `unset`: `<key> unset (default: <default>)`, or the stderr notice
  `<key> is not set; nothing to do` (exit 0) when it was not set.
- `path`: the absolute settings file path.

### Errors

| Message | Exit |
|---------|------|
| `argument {list,get,set,unset,path}: invalid choice: '<a>' (...)` | 2 |
| `the following arguments are required: KEY` (or `KEY, VALUE`, `VALUE`) | 2 |
| `unrecognized arguments: <tok>` | 2 |
| `--json can only be used with list or get` | 2 |
| `unknown setting "<key>"\nValid keys: ...` (the key quoted, control characters escaped) | 1 |
| `<key> must be between <lo> and <hi>` | 1 |
| `<key> expects an integer, got "<v>"` / `expects a number, got "<v>"` | 1 |
| `<key> expects true or false (or 1/0, yes/no), got "<v>"` | 1 |
| `<key> must be one of: <choices>` | 1 |

### Example

```
$ tycswap config set autoswitch.sevenDayThreshold 80
autoswitch.sevenDayThreshold = 80
$ tycswap config get autoswitch.sevenDayThreshold
80
$ tycswap config set autoswitch.sevenDayThreshold 40
Error: autoswitch.sevenDayThreshold must be between 50 and 100
$ echo $?
1
```

### See also

[SETTINGS](#settings), `tycswap auto`.

---

## tycswap export

### Synopsis

```
tycswap export <PATH> [--account NUM|EMAIL] [--full] [--debug]
```

Legacy: `tycswap --export <path>`.

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `PATH` | positional string | — | `-` writes to stdout. |
| `--account` | string `NUM\|EMAIL` | all accounts | Only with `export`. Limits the export to one account. |
| `--full` | flag | off | Only with `export`. Embeds the entire `~/.claude.json` per account instead of just `oauthAccount`. |
| `--debug` | flag | off | — |

### Description

Serializes managed accounts (with their credentials) to a `.tycswap` JSON file
for transfer to another machine. By default each account carries only its
`oauthAccount` config; `--full` embeds the whole per-account config. An import
reads only the `oauthAccount` of either form. The active
account is read from the live vault for the freshest tokens. The active account
is the one the live credential resolves to (backup, chain record, profile), not
the one `~/.claude.json` names, which a Fable session rewrites with its own
account; when `~/.claude.json` names another account, the active account's
stored config is exported. While Fable logins exist, a live credential no
evidence attributes makes no account active, and each account is exported from
its backup (DESIGN A101). In a bulk export, a
single broken account is skipped with a stderr warning; a named single-account
export treats the same condition as a hard failure. A missing `oauthAccount` is
always fatal. Each account's credentials are exported without the seat-wide
keys `mcpOAuth` and `mcpOAuthClientConfig` (Claude Code's MCP server logins and
client secrets, which belong to the seat and never leave the machine). A live
credentials file holding nothing but those keys is no login, so an active
API-key account exports its managed key. An account with a base URL is
exported from its backup even while it is active (Claude Code's credential
store holds nothing for it then), with its key and its `baseUrl`. An export
never carries a Fable login: it reads the default logins only (DESIGN A101).

### Files

Reads `sequence.json`, `configs/`, `credentials/` (or Keychain). Writes the
`.tycswap` file (or stdout). Never reads `credentials-fable/` or `fable/`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Exported <n> account(s) to <path>`. The file is a JSON envelope:

```
{
  "version": 1,
  "exportedAt": "<ISO-8601 UTC>",
  "exportedFrom": "<platform>",
  "swapVersion": "<version>",
  "encrypted": false,
  "activeAccountNumber": <int|null>,
  "accounts": [ { "number", "email", "uuid", "organizationUuid",
                  "organizationName", "added", "credentials", "config",
                  "kind"?, "alias"?, "baseUrl"? }, ... ]
}
```

`encrypted` is always `false`. `credentials` is an OAuth object or a raw
API-key string; `config` is `{"oauthAccount": ...}` (default) or the full
config (`--full`). `kind`, `alias` and `baseUrl` are omitted when empty.

### Errors

Handled errors surface as `Error: <message>` (`TransferError` or a credential
error), exit 1. A corrupt or unreadable `sequence.json` surfaces a
`ConfigError` naming the file and the repair/restart options instead of the
`TransferError` an absent or empty roster reports (`no accounts to
export — run tycswap --add-account first`).

### Example

```
$ tycswap export backup.tycswap
Exported 4 account(s) to backup.tycswap
```

### See also

`tycswap import`, [COMPATIBILITY](#compatibility).

---

## tycswap import

### Synopsis

```
tycswap import <PATH> [--force] [--debug]
```

Legacy: `tycswap --import <path>`.

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `PATH` | positional string | — | `-` reads from stdin. |
| `--force` | flag | off | Only with `import` (or `switch <id>`). Overwrites an existing matching local account in place. |
| `--debug` | flag | off | — |

### Description

Reads a `.tycswap` envelope and writes its accounts into the local store. It
validates every account first (path-traversal defence, credential shape,
duplicate-identity and alias-collision checks) with zero writes, so a malformed
account late in the file never half-imports an earlier one. Each account is then
matched on its `(email, organizationUuid)` identity: an existing match is
skipped, or overwritten with `--force`; a new identity gets a freshly allocated
slot. Only a destination with no prior preference inherits the file's
`activeAccountNumber`. Encrypted exports are rejected.

An import never writes a Fable login. It replaces no slot's identity:
`--force` overwrites the slot of the same identity, whose Fable login stays
its own. A new account lands in a slot the roster does not hold; a Fable login
left under that slot and email (by an older tycswap) is not its own and is
deleted. The other Fable logins in `credentials-fable/` stay as they are
(DESIGN A101).

Only the account identity is imported: each account's `config` is reduced to
its `oauthAccount`, also from a `--full` export, because every other key of
`~/.claude.json` is machine-local and some (`mcpServers`, allowed tools, hooks)
name commands to run. An account whose `config` has no `oauthAccount` object is
refused. `organizationName`, `uuid`, `added` and the string members of
`oauthAccount` are stored without control characters (C0, DEL, C1, ESC); an
`organizationUuid` holding one is refused, since it is part of the identity.
Keys are matched exactly (`CREDENTIALS` or `ACCOUNTS` are not the
members `credentials` and `accounts`), and the credentials stored are the bytes
of the member that was validated, without the seat-wide keys `mcpOAuth` and
`mcpOAuthClientConfig`: an older export may carry the exporting seat's MCP
server logins and client secrets, and a member that does is stored re-encoded
compact without them. Input over 8 MiB is refused before parsing.

A `baseUrl` (DESIGN A46) is checked the way `add-token --base-url` checks it:
a string, an absolute `https://` or `http://` URL with a host and no user
info, query or fragment (`invalid baseUrl for <email>: …`). It needs API-key
credentials (`baseUrl for <email> needs API-key credentials (a raw key
string)`), which are then the endpoint's key whatever their shape, as long as
they are one string of printable ASCII (`API-key credentials for <email> must
be the endpoint's key as one string`). The record gets `baseUrl` after `kind`
and `alias`. Every one of these refusals is made before anything is written.

### Files

Reads the `.tycswap` file (or stdin). Writes `sequence.json`, `configs/`,
`credentials/` under one lock spanning the write pass, and deletes a Fable
login left in `credentials-fable/` under a new account's slot and email.

### Exit status

`0` on success (including an all-skipped import); `1` on a handled error.

### Output

Per-account lines (`Imported ...`, `Overwrote ...`, `Skipped <email> (already
exists, use --force)`) then a summary
`Done: <i> imported, <o> overwritten, <s> skipped`.

### Errors

| Message | Type |
|---------|------|
| `export file is not valid JSON: <detail>` | `TransferError` |
| `export file must be a JSON object` | `TransferError` |
| `unsupported export version: <v> (expected 1)` | `TransferError` |
| `encrypted exports are not supported in this version — decrypt before piping (e.g. gpg -d backup.gpg \| tycswap --import -)` | `TransferError` |
| `export file has no accounts to import` | `TransferError` |
| `<path> is larger than 8 MiB; refusing to import it` (`stdin` for `-`) | `TransferError` |
| `config for <email> is missing oauthAccount` | `TransferError` |
| `invalid or missing email in imported account: <repr>`: not a plain address, longer than 254 bytes, or holding any whitespace or control character (a trailing newline included) | `TransferError` |
| `invalid slot number in imported account (<email>): <repr>`: not an integer from 1 to 999999 | `TransferError` |
| `invalid alias for <email>: <repr> contains whitespace or a control character` or `longer than 64 bytes` | `TransferError` |

All are exit 1, and every account is validated before anything is written.

### Example

```
$ tycswap import backup-acct2.tycswap
Skipped bob@example.com (already exists, use --force)
Done: 0 imported, 0 overwritten, 1 skipped
```

### See also

`tycswap export`, [COMPATIBILITY](#compatibility).

---

## tycswap menu

`tycswap menu [SECTION]` opens the action menu; with SECTION it opens that
section first, then the top screen. SECTION is one of `main`, `accounts`,
`switch`, `start`, `login`, `add`, `manage`, `sessions`, `auto`, `transfer`,
`dashboards`, `update`, `commands`, or the dashboard's `login` and `login:N`,
which open Sign in. Another value exits 2. Bare `tycswap` opens the same menu
when stdin, stdout and stderr are terminals, `TERM` is not `dumb`, and
`TYCSWAP_NO_PROMPT`, `CLAUDECODE` and `CODEX_THREAD_ID` are unset. Scripts
retain the no-command usage error. Complete commands, existing defaults and
JSON output retain their behavior.

The terminal menu uses flakelab's pure-zsh prompt library, embedded in the
binary with its license. With zsh on PATH, choices and editable input use that
library; installations without zsh use the Go renderer. Answers remain visible,
and an action prints its shell-quoted command on stderr before executing it.
Tokens still use the existing hidden-input prompt and are never echoed as arguments.

The same human-terminal gate enables questions for missing arguments in
`remove`/`rm`, `disable`, `enable`, `swap`, `move`, `alias --unset`, and
`alias ACCOUNT`; the Codex account commands also prompt for missing required
arguments. `config get`, `config set` and `config unset` ask for a missing key
and, for `set`, value. Account choices are restricted to the command's provider
and checked again before execution. Escape cancels a choice; Ctrl-C cancels
line input; cancellation exits 130 without executing the command.
Help, unknown flags, JSON, agent shells and redirected invocations do not enter
these prompts. Bare `add` still saves the current login, bare `switch` still
rotates, bare Claude `alias` still lists aliases, and `codex alias ACCOUNT`
still clears that alias. Explicit arguments remain the unattended interface.

Type to filter choices; arrows move; Enter selects; Escape returns.

**The status header.** Above the top screen, on stderr, each time it shows:

```
tycswap x.y.z · auto-switch on · 8 accounts
  default  #11 name@example.com     7d 12% · Fable 40%
  Fable    #11 name@example.com
  Mythos   #8  other@example.com    at limit: Mythos · back Dec 5
  ! 3 logins need a sign-in: Mythos on 7, 11, 12
```

The first line names the version (after *Install the latest release*, the
version of the installed binary), whether auto-switch is on, and the number
of accounts (`· <m> Codex` with Codex accounts; no count while the roster
cannot be read). One line per live login: the default login (the active
account), the Fable store and the selected Mythos login, with the account
number, the address and the windows `list` shows as of now (5h, 7d, then
each per-model window, from the last good reading; a window whose reset has
passed reads 0 %), with `list`'s age note (`· 20m ago`) for a reading older
than three minutes and `usage not known (last read 3d ago)` for one older
than an hour, the oldest reading auto-switch trusts; or at a limit `list`'s
`at limit:` with the limiting windows and when they renew (a time today,
else the date; no time while a limiting window reports none); a usage state
reads as in `list` (`re-login needed — …: tycswap login N`); an account shown
above shows only a limit. Then one line per condition that needs action: `!
<k> logins need a sign-in: <lineage> on <accounts>` (the logins `tycswap
login` would ask for), `! Update waiting: tycswap <version> (Update and
version…)` from the last stored update check, except on a build from a
checkout (`0.0.0-dev` or a `git describe` version), `! No account yet: Add
account… signs one in`, `! accounts unavailable: <error>` for a roster that
cannot be read. The header reads only stored and cached state: no usage
fetch, no token refresh, no profile request, no release check, no store
lock, no write (not even the organization fields `list` fills in), and on
macOS no Keychain item per account. Each line is cut to the terminal's width
with `…`.

**The top screen.** Each entry names the action; its command follows as the
hint.

| Entry | Hint | What it holds |
|-------|------|---------------|
| Accounts and usage | list, status | `list`, `list --token-status`, `status`, `login --list`, `cvp`, `cvp --check [N]`, `models --list`, `start --list`, `alias`, `codex list` (`--token-status`, `--skip-api`), `codex status` |
| Switch account… | switch (default, Fable, Mythos) | `switch --strategy best`, `switch --strategy next-available`, `switch`, `switch N` and `switch N --force` (*Use its saved login, even if the live login is newer*), `codex switch [--strategy best]`, `switch --store fable [--if-idle] N`, `switch --store fable --empty`, `switch --store mythos N` |
| Start a session… | start, next start | `start`, `start --mythos [--account N]`, `start --account N`, `start -- COMMAND ARGS`, *Next start: Mythos on/off* (`start --next mythos\|clear`), `start --next show` |
| Sign in… (*k* needed) | login | `login`, `login N`, `login N --lineage L`, *Fable logins…* (`fable --login` or `add --login --lineage fable --slot N`), *Mythos logins…* (`add --login --lineage mythos --slot N`), `login --list` |
| Add account… | add, add-token, codex | `add --login` (alias, slot, switch to it, the address to sign in as), `add` (alias, slot), `add-token` (email, API endpoint, slot), `codex login` (alias, device code), `codex add` (alias), `codex import-codex-auth` |
| Manage an account… | alias, move, models, marks, remove | per account: switch to it, use its saved login, sign in again, sign in for Fable or Mythos, use for Mythos, set or remove the alias, move, swap, disable or enable, preferred models, clear them, force a model the provider does not offer, make it a start login or stop, remove; a Codex account: switch, alias, move, swap, disable or enable, remove |
| Sessions… | use | `use mythos\|fable\|default --session ID` for a running linked session |
| Auto-switch: on\|off… | auto, settings | `auto on`, `auto off`, `auto status`, `auto --once`, `auto --once --dry-run`, `auto` in this terminal, every setting (`config set`, `config unset`; a boolean reads on/off), `config get`, `config list`, `config path` |
| Import / export… | export, import, purge | export (Claude or Codex, all or one, `--full`: `export PATH [--account N] [--full]`), import (keep or replace: `import PATH [--force]`), `migrate` after `migrate --dry-run`, `purge`, `codex purge --yes` |
| Dashboards… | tui, web, tray | `tui`, `watch`, `web --reuse`, `web` (port, interval, `--no-open`), the tray app in the background, `app` in this terminal (`--open`, port, interval), `app --autostart on\|off\|status` |
| Update and version… | upgrade | `upgrade`, `--version`, `help`, `COMMAND --help` (`help` for the commands the main parser reads, such as `remove`) |
| All commands… | every command and option | the command browser: every command, its options and its help |
| Close | | |

Every list ends with *Back*, the top screen with *Close*. The account rows of *Manage an account…* and
the other account choices carry `list`'s markers in `list`'s order: the
alias and address, `[org · plan]`, the endpoint host, `(active)`, `(start
login)`, `(Fable)`, `(Mythos)`, `(CVP: tier)`, `(disabled)`, `at limit: …`,
and the Fable and Mythos login labels. *Force a model the provider does not
offer…* says when it is needed, shows what is forced now, offers the whole
set (Mythos only, Fable only, Mythos and Fable, Nothing) with `(now)` on the
current one, and the line above its confirmation names the force a choice
removes, since `models ID --force` replaces the set. A disabled account's
*Switch to it* says to enable it first.

An entry that does not apply on the platform stays and says why in one line
when chosen: *Sessions…* off Linux and WSL, every Fable and Mythos entry on
macOS, which keeps Claude Code's login in the Keychain.

**One interaction style.** Before every command that changes state or signs
in the menu asks once, *Cancel* first, then *Continue*: a short question
with the action and the account first (`Switch to Account-2?`), the address
and what the command does on the lines above it. A command that asks its own
question is not asked about first where no option answers it (`remove`,
`purge`, the sign-in walk of `login` and `fable --login`, saving into a slot
another account holds), and gets the option that answers it where one exists
(`--yes` for `codex remove`, `codex purge` and a switch onto an API-key
account). After a command that prints, it waits for Enter (`Enter: back to
the menu`); a command that exits non-zero shows `failed (exit N)`, one
stopped with Ctrl-C `stopped (exit 130)`, before that prompt; *Check once
now* and the dry run show what their exit status means (`no switch needed
(exit 2)`, `blocked: no account to switch to (exit 3)`). `tui` and `watch`
return to the menu when quit and wait only after a failure. The terminal is
put back as it was after every command. A sign-in that opens the browser at
once says so. While a command runs, Ctrl-C stops the command and the menu
stays. A session started from the menu runs in the menu's process with the
`CLAUDE_SECURESTORAGE_CONFIG_DIR` and `CLAUDE_CONFIG_DIR` tycswap was started
with; the menu closes with the session's exit code. On a store without an
account every screen opens, and a choice of account offers *Add account…* in
its place; a roster that cannot be read is said instead.

*All commands…* lists commands by name and purpose. Choose a command
to see its options or its CLI help. Select options, then choose *Run*: the
command runs as its guided entry does, with the same question, pause and
failure line; *Force a model the model catalog does not offer* opens the
force entry of *Manage an account…*. Account, setting and model inputs use
named choices. For native login or launch arguments
after `--`, enter one literal argument at a time. File transfers use a source
or destination path. For `start --check`, select a saved Claude status-line JSON
file. The check reads the file on stdin in the current login environment.
Tokens go directly to the command's hidden prompt.

The selected account's identity is checked again before dispatching an action.
Settings use the shared setting definitions and validation. The tray
can remain running; closing the menu never stops it. *Start the tray app*
retains the background launcher and single-instance checks.

`POST /api/accounts/setup` takes an empty JSON object, or `{"section": S}`
with S one of `main`, `add`, `manage`, `transfer` (the terminal runs
`tycswap menu S`), `login` or `login:N` (it runs `tycswap login` or
`tycswap login N`, DESIGN A137; N digits only), and uses the same API
authentication, CSRF and origin checks as account mutations. It sends a fixed
setup request to one connected Windows tray advertising that capability
(`Menu requested in the tray. Continue in the terminal window.`, `Sign-in
requested in the tray. …` for `login` and `login:N`), or opens a local desktop
terminal. No executable, arguments or credentials are accepted from the
request. A missing desktop is reported as unavailable, naming the command to
run by hand: `tycswap login` or `tycswap login N` for a sign-in, `tycswap menu
add` for a menu section.
On WSL and Linux, the terminal starts the configured login shell before the
menu so provider executables installed in user directories remain on PATH.

## tycswap tui

### Synopsis

```
tycswap tui [--debug]
```

Legacy: `tycswap --tui`. A bare `tycswap` opens the interactive action menu;
`tycswap tui` opens this live dashboard.

### Description

Opens the full-screen interactive dashboard (accounts, usage, live switching,
an auto-switch screen). Requires an interactive terminal on both stdin and
stdout; a bare `tycswap` invoked from a pipe or non-interactive context prints the
`no command given` usage error instead of starting anything.

A keybinding bar at the bottom of each screen lists the keys available there:
on the dashboard, `s` switch accounts, `w` watch, `c` settings, `q` quit; on
the switch screen, `enter` switch, `b` best pick, `esc` back; on the watch
screen, `s` switch (`enter` confirm while a target is selected), `esc` back;
on the auto-switch screen, `l` go live / dry-run, `t` threshold (the 7d bar;
with `←`/`→` to adjust and `enter` to finish while adjusting), `esc` back; on the settings
screen, `enter` edit (toggle for a bool, next choice for a choice), `u` reset
to default, `esc` back (`enter` save and `esc` cancel while a value is being
typed).

A switch onto an API-key account (from the switch screen, the watch screen or
an account's menu) is not asked about here: the switch is refused without an
approval and the failure shows why (DESIGN A33), naming `tycswap switch <n>`,
which asks first.

The Settings screen (`c`, or the menu's "Settings…" row) shows every key of
`settings.json` (see [SETTINGS](#settings)) under its section, with its
effective value and a `(default)` marker on a key that is not set, as
`tycswap config list` prints them (which lists the dotted keys without
section headers); the highlighted key's help text, kind, range or choices,
and default are shown below the rows. `enter` edits the
highlighted key with a control matching its kind: a bool toggles and a
choice cycles, saved at once; a number opens an inline input over
the current value. A typed value is validated the way `tycswap config set`
validates it — out of range, wrong type or empty is refused with the same
message, shown under the rows, and nothing is written. `u` removes the key so
its default applies again (`<key> unset (default: <value>)`), or reports
`<key> is not set; nothing to do`. Every change is written to `settings.json`
at once through the same validated path `tycswap config set` and `unset` use,
one at a time (a second change while one is still being written is refused
with "Another action is still running"); a saved value is confirmed with the
line `tycswap config set` prints (`autoswitch.sevenDayThreshold = 80`), and a
write that fails opens the same output dialog other failed actions open. The
rows follow the file: a key changed from another `tycswap` instance or by
`tycswap config set` in a terminal shows on the next poll. A saved
`autoswitch.sevenDayThreshold` moves the threshold tick on the dashboard's
usage bars at once.

The auto-switch engine reads `settings.json` when it starts and does not
re-read it while it runs — `tycswap config set` does not reach a running
`tycswap auto` either — so the screen notes for every key that the change
applies when the engine next starts. In the TUI that is the next time the
auto-switch screen is opened (it starts its engine from the file), for a
`tycswap auto` process its next launch, and for the engine `tycswap web`
runs its next start from that dashboard. Outside the engine, the at-limit
markers count the models the live sessions run, read afresh on every poll
(DESIGN A91, A97). The auto-switch
screen's own `t` threshold adjustment moves the 7d bar, the account's whole
budget, and nothing else (DESIGN A34); it remains session-only and is never
written to the file; its hint says so and points at Settings for a change
that should persist. The screen's summary line names every bar in force
(`switch at 5h 85% · 7d 97%`; the engine it starts counts no model window,
so no model bar shows, DESIGN A97), marks the 7d bar `(session)` once the adjustment moved it,
and logs `— 7d threshold set to <n>% for this session —`. The *Next best*
panel ranks the way the engine decides: a row counts as at threshold when any
of its windows has reached the bar that governs it, and `best` orders by the
weekly figure (the 7d window, or a counted model window when that is fuller),
not by the fullest window.

When a Codex store or a codex-auth registry is present, the dashboard's Codex
rows follow the Claude rows, each tagged `⟨codex⟩` after its workspace tag, on
the full card and the compact row alike; the remove and disable menu labels
carry the tag too. Claude rows keep their bare slot number as their id; Codex
rows are addressed by key (`codex:1`). Switch, disable / enable, and remove act
on the row's own provider and name the resolved slot: `Switched to Codex
account <n>: <email>`, `Disabled Codex account <n>`, `Enabled Codex account
<n>`, `Removed Codex account <n>`. When codex sessions are still running after a
Codex switch, a second warning lists them: `codex is running (pid <pid>[,
<pid>...]) — restart it for the new account to take effect.` Adding an account
stays Claude-only (use `tycswap codex add` or `tycswap codex login`). The
auto-switch screen's candidate list shows Claude rows only, since that engine
switches Claude; the Codex engine runs inside `tycswap auto` and in `tycswap
web`'s Auto tab.

The dashboard's menu nests: "Add account…", "Disable / enable account…" and
"Remove account…" each open a submenu, and `esc` or `←` returns to the
level above. The two submenus that list accounts show one row per managed
account, and those rows track the roster as it changes: an account removed,
added, renamed, or disabled from another `tycswap` instance or by the
auto-switch engine appears, disappears, or relabels itself on the next
poll, rather than at the next visit to the submenu. A remove row also
carries the account's state, in the account card's colors — `● active` for
the account currently signed in, `(disabled)` in the warning color for one
held out of rotation.

While either of those submenus is open, the accounts monitor above it shows
only the active account's card, without the per-account rows it shows on
every other screen. The submenu is already listing the roster; the card
above states which account the terminal is signed in to now, which is what
the list itself cannot say about the row the cursor happens to be on.

Selecting an account in either submenu acts on the roster as it is at that
moment, not as it was when the submenu was drawn. An account that has left
the roster in between is reported and nothing is done — including on the
disable path, which has no confirmation step. The removal confirmation
names an account by email; if the slot changes hands while that
confirmation is on screen, answering it removes nothing and reports who
holds the slot instead. Two accounts sharing an email are told apart by
organization, which is the only thing that distinguishes them. A completed
removal or disable reports itself; both previously completed without
acknowledgement.

Disabled Claude accounts appear in the switch and watch lists. Enable the
account before selecting it. The auto-switch screen's ranked
"Next best" candidates panel excludes disabled accounts entirely — an
account held out of automatic rotation never appears in a ranking of
automatic-switch targets. A quarantined account (one the auto engine has
sidelined for a dead or identity-mismatched stored credential; see
`tycswap auto` below) is not excluded the same way: the panel keeps its row
but labels it "quarantined (<reason>)" in place of a usage figure, rather
than ranking it as a target, since quarantine is transient and clears
itself once the account's stored credential is replaced. Recovery is
logging in with the account and running `tycswap add`.

A candidate with a readable usage figure lists every rate-limit window the
account reports, not only the one it is ranked by, laid out as one shared
table rather than repeated per row: a header line names each window once,
in a fixed relative order — `5h` before `7d` before every per-model weekly
window — regardless of which candidate's row happens to report one first.
The per-model columns follow those two, ordered by name. No part of the
header depends on the ranking: were a column's place decided by which
candidate happens to report it first, an account reporting only a `7d` figure
ranked ahead of one reporting both would print `7d` before `5h`, and two
accounts reporting different models would swap their columns as they
re-ranked — the header reshuffling itself from one poll to the next with no
resize and nothing about any account changed, which no other usage display in
`tycswap` does, since the account card, the minimized account line, and
`tycswap list` all read `5h` before `7d` always. Every candidate below the header supplies only its own figures
under those headings. A candidate that does not report a given column's
window shows an em dash there, in plain muted text rather than an empty
cell — plain, never the dimming an unmatched window's own figure carries
and never the color an exhausted one's would, so a missing figure is never
mistaken for either.

A quarantined, sentinel, or usage-unknown candidate reports no window at
all and so occupies no column: its row carries the reason in place of the
figures, starting right after that row's OWN email and running to the row's
own width budget from there — not a column shared with the window rows, so
two labeled rows can start their reasons at different columns when their own
emails differ in length. What IS shared, and laid out against the SAME
width on every row, is how far the identity column as a WHOLE may narrow: a
labeled row's own reason may narrow it only as far as the reason's own
guaranteed floor requires, never by its full length: a single long reason
(the re-login sentinel's note runs to 82 characters) narrowing the shared
column on behalf of its own full text would buy itself room out of every
OTHER candidate's email, on the panel and the monitor alike. The floor a
reason is guaranteed is its classifying first word plus a trailing
ellipsis — "quarantined…", "re-login…", "usage…" — since "quarantined",
"re-login", or "usage" is the reason's classification, and a cut landing
inside that word ("quarantin…") would state nothing a reader could act on;
the reason never clips shorter than that, or the whole reason when it is
already shorter. A reason with no word to keep — an unrecognized state
identifier the store reported verbatim, carrying no mapped wording of its
own — has no classification to protect, so it may clip inside itself once
it runs past twelve columns; a prefix of an identifier still identifies it
as well as anything short of the whole does. Down to that floor, and no
further, does a labeled row's
reason narrow the shared identity column; a reason that still does not fit
past that point clips ITSELF instead, in its own color — the warning color
for a quarantine reason, muted for a sentinel or "usage unknown" — never the
plain muted marker a narrowed email carries. Because the reason is drawn
against that row's OWN email rather than the widest one on the panel, a row
whose own email is shorter than the panel's widest is charged nothing for
the difference and states more of its reason than the shared floor alone
guarantees. In practice this means a labeled row spends its OWN email first
as the terminal narrows — clipping toward its own bare ellipsis while its
reason stays whole — and only once its own email is fully spent does the
reason itself begin to clip, toward its floor. The shared identity column
every OTHER row's email draws from is a separate, later concession: it
narrows only once even the widest reason's floor no longer fits beside a
full shared column, and even then it costs a row nothing until its own
email would not have fit the narrower column anyway. A width too narrow to
hold even a table's widest floor
is not a width this table renders a reason row at all — it is a width at
which the table gives up, in its entirety, the same way it gives up when a
readable row's slot number and fully-narrowed email do not fit: never a row
stating half a reason, never a row stating none.

A cell holds two figures: the utilization percentage, right-aligned, and
beside it, in its own aligned sub-column, the reset countdown, left-aligned.
Each column is exactly as wide as its widest FIGURE, so a percentage always
sits under its heading regardless of how many digits it or its neighbors
carry — and a column costs what its numbers cost, never what its window is
called. A utilization past 999%, in either direction, prints as `>999%` or
`<-999%` rather than the true figure, so one absurd measurement never sets
the width every account on the row pays for; the ranking, the severity
color, and whether a window counts as exhausted are unaffected and still
read the real, unbounded number. The
account card and `tycswap list` do not share a column with any other account
and always print the real figure, however large. A heading too wide for the
room it sits over is shortened instead, and
every heading on the row is shortened together, never past the point at which
two different models would read alike: an ambiguous heading is terse, a
colliding one is false. So the same three accounts cost the same width whether
their model is called `Fable` or `claude-opus-4-5-20251101`. On this panel a
heading never shortens past four columns — a whole syllable — because the
panel's own per-line fallback (below) always spells a model's name in full,
and a heading trimmed any further would name a window worse than that
fallback does. The countdown is recomputed from the window's reset
timestamp at render time, never served from the countdown string the
measurement was fetched with — a stored string is correct only at fetch time
and drifts as the measurement ages — and reads `now` once the reset has
elapsed, or nothing when the reset timestamp is absent or unparseable. It
keeps the wording `tycswap tui` uses everywhere else (`2d 4h`, `6d`, `now`),
minus the leading "resets": the column heading above it already names the
window, so the cell does not repeat it on every row.

Which windows count toward a row's rank — and toward the auto engine's own
pick — is a narrower set: `5h` and `7d` only, since the engine the TUI
starts does not follow sessions (DESIGN A97). Every per-model
window still gets a column — so it can be watched — but never moves any
row's rank. Emphasis is per cell, not per row,
since which window binds a candidate's rank varies from row to row within
one column, and it reads three ways, not two. Severity color states what a
figure MEANS, and every COUNTED figure carries it — the same color the
account card's bars, the monitor's own per-row fallback line, and
`tycswap list` already show a used-up window in — whether or not that figure
happens to be the one the row is ranked by. A window that has run out — at
or over its limit — carries that same severity color too, whether or not it
counts: an EXHAUSTED figure is the single most important number on its row,
the one that says the account cannot serve that window at all, and it never
fades into the muted background merely because nothing presently counts it.
Bold states a third, separate fact: which figure the ranking and the engine
act on. Only the binding window — the counted window with that row's
highest percentage — renders bold; a counted window that is not binding
carries the identical severity color, not bold, and neither does an
exhausted-but-uncounted one, since bold marks the ranking figure and an
uncounted window is never that. Only a window that is BOTH uncounted and
short of its limit carries neither color nor bold: muted and dim. This
third level matters most on the dashboard's accounts monitor, whose columns
are never counted at all — its ranking axis is always the bare `5h`/`7d`
pair — so without it a per-model window that had
run completely out would read there exactly as one sitting at 40% does; the
per-row layout the table replaces has always flagged that case outright (as
`Fable (!)`, further below), and the table states the same fact in color
rather than in nothing. A countdown beside a cell always stays
muted and never bold, whichever cell it sits beside and whichever of the
three levels its own figure carries, since a reset time is supporting
detail and never the ranking figure itself.

An account that reports two windows under the same display name — two
per-model weekly windows sharing a name is the practical case — gets two
columns of that name, not one shared column: the table never merges same-
label figures from one row into a single cell. A merge would have to pick
which of the two figures a reader sees and which one is silently dropped,
the row's ranking figure among the candidates for dropping, so the table
gives every reported window its own column instead, at the cost of a
repeated heading exactly when, and only when, an account repeats a label.
Whichever windows a row reports and however its labels land, one fact never
varies: the cell carrying the row's ranking figure is on the table, and it
is the row's one bold cell.

A column heading is always muted, and additionally dim when its window is
uncounted on the engine's axis, so a dimmed heading and the
header's own `Next best · counting 5h, 7d` note always agree about which
columns matter to the ranking.

No line of the table ever wraps, regardless of terminal width. A table that
does not fit narrows one reduction at a time, re-measuring after each: the
column headings shorten first, all together, down to the narrowest spelling
that still tells two different models apart — a heading names a column
whose figures are on the screen regardless of how it is spelled, so it gives
ground before anything a reader cannot infer some other way does. Once every
heading is at its narrowest, the countdowns give way next: uncounted
columns first, then counted ones, rightmost column first within each, with
the ranking figure's own countdown held back to last on this panel — the
same order this panel's per-line layout gives them up in. Then the row's
email narrows toward a bare ellipsis, because a row's figures are what the
row is there to show and the slot number alone still identifies it once the
email is gone; a labeled row's reason concedes the other way around, itself
first and this shared column only once its own floor is reached (above).
Only past that does a whole column go.

Three kinds of column never go at all. A counted one — some row's rank may
rest on exactly that column, and dropping it would hide that row's ranking
figure to make room for a column that matters less to every other row. The
column carrying any row's own ranking figure, or, for a row nothing counts on
at all, its highest figure — so no account is ever left a line of bare dashes.
And, on the accounts monitor, a column some account has exhausted (used up, at
or over 100%) in: a window that has run out is the single most important
figure on that row, and that monitor's own per-line layout states it
unconditionally, so the table does too. This panel does not pin an exhausted
per-model column, because its own per-line layout drops that figure at every
width as well; pinning it here would cost the whole panel its table to protect
something the layout replacing it then discards.

Among the columns that CAN go, the one the FEWEST accounts report goes first —
a model one account reports before a model three do — and all the columns of
one model name go together or not at all, so an account that does report that
model is never shown a dash under a heading it belongs under. A table that has
dropped columns says so, once, at the end of its heading row: a muted `+2`.

The width below which no table can exist at all is not a fixed column count
and is not guesswork: it is the width of the fully narrowed table — every
droppable column gone, every heading at its shortest, every email down to
its ellipsis — and it moves with the data, more pinned columns, longer
labels, a longer reason or a wider slot number all pushing it out. Below
it the panel never attempts a table; laying out each candidate on its own
line is the only option there is.

At or above that width a table CAN be built, but building one is not
reason enough to show it. Comparing the two layouts at the SAME width
turns out not to be safe on its own: a table and a candidate's own line
each grow more informative as the terminal widens, but not always at the
same pace, so a bare side-by-side comparison taken at one width can favor
the per-line layout, then the table, then the per-line layout again as the
terminal keeps growing — measured, not hypothesized: on real rosters the
naive comparison can cost several figures on a panel exactly one column
WIDER, the opposite of what widening a terminal is supposed to do. So the
panel instead prices the table against a FIXED target: what each
candidate's own line would state at the width the table itself needs to
show everything it has, never at the narrower width actually on screen.
Because a candidate's own line only ever gains detail as it is given more
room, that fixed target already states at least as much as comparing at
the render width would demand, and it does not move as the terminal is
resized — which is what keeps the comparison well behaved as the terminal
grows: once a wider terminal earns the table, every terminal wider still
keeps it.

The fixed target depends on neither the width of the terminal nor on
anything that changes between two polls of the same terminal. It does not
depend on how long any one candidate's reason is: sizing it by the widest
reason on the panel would let one account's own text — not even shown at
the width in question — decide whether every OTHER account gets the
table, so a reason costs nothing beyond its own row. Nor does it read a
clock: every reset countdown priced into it is stated at the widest a
countdown's wording can ever be, never at how much time a window actually
has left, so the choice between the table and the per-line layout is the
same at every moment a terminal holds still — a countdown ticking down
between two polls narrows what a chosen layout draws; it never flips which
layout is chosen.

Held to that fixed target, the panel counts what each layout actually puts
on the screen: how many utilization figures survive whole, how many reset
countdowns survive whole, and, for a quarantined, sentinel, or
usage-unknown row, how many characters of its reason survive the cut. The
table is drawn only when it states no fewer of each of those than the
per-line layout would; the moment it states fewer of any one of them, the
whole panel falls back instead, to laying out every candidate on its own
line — `5h 12% (resets 3h 20m) · 7d 88% (resets 2d 4h) · Fable 40%
(resets 6d)`, narrowing on its own down to a bare slot number, a labeled
row narrowing its email before its reason. A tie goes to the table: where
both layouts would state the same figures, the same resets and the same
reasons, the table's aligned columns are pure gain the reader pays nothing
for. The choice is a property of the whole panel, never of one row: at a
given width every candidate goes through the table or every candidate goes
through the per-line layout.

The reason a wider shared table can still lose this comparison is
structural, not a defect in how it narrows. Its columns are the union
across every candidate, so a row pays the width of every OTHER candidate's
windows too — including an em dash under a column it has nothing to
report there — while a candidate's own per-line layout pays only for what
that candidate has. On a roster where accounts report different per-model
windows, the table can therefore end up stating the same figures spread
over more columns, and buys the room by shedding countdowns a candidate's
own line still affords. No reordering of what narrows first changes that;
it is the price a shared column pays for lining every account's figures up
under one heading, and it is why the comparison, not the width alone,
decides which layout a reader sees.

One thing this comparison deliberately leaves out: how much of a
candidate's own identity — the alias or email — is on the screen. A
shared table buys its column alignment out of that very cell, so weighing
identity in the same comparison would refuse the table at exactly the
widths where lining every account's figures up under one heading is what
it is for; the slot number still names the account for `tycswap switch`
either way. Identity is measured, not compared, and it is the one respect
in which the panel does not simply give back more of everything as the
terminal widens: at the exact width where the panel switches into table
mode, the visible email can be SHORTER than it was one column narrower, in
the per-line layout the panel just left behind.

The dashboard's always-visible accounts monitor (the panel above the menu on
the main screen) lays its non-active accounts out through this same table,
so a window reads the same way in both places. Each row's label cell carries
the account's identity exactly as it always has: the alias form
`alias (email)` when an alias is set, else the bare email, then `[tag]`,
then a `(disabled)` marker in the warning color when the account is
disabled. Which windows count stays `5h` and `7d` here — the axis this
monitor has always used — so a per-model
window is always an uncounted column: muted and dim short of its limit, but
carrying its full severity color, the same as a counted figure, from the
moment it runs out — an exhausted per-model window is the one figure on
that row a reader most needs to see, on this axis or any other. A sentinel
state or an account with no usable measurement carries its reason the same
way a candidate's does on the panel: the row's own email narrows first,
down to a bare ellipsis, then the reason itself narrows toward its own
floor, and only past that point does the shared label cell narrow in turn.
The table is laid out once across every non-active
account, so its columns still line up above and below the active account's
own full card wherever
that account falls in roster order — the active account is not moved to
the top, and its card can visually split the table into two blocks that
still share one column layout.

Narrowing inside a table follows the identical ladder wherever a table is
built, but the monitor's fallback is its own long-standing one-line-per-account
shape, not the panel's: only `5h` and `7d` appear, a reset countdown appears
only once that window has reached 100%, and a per-model window appears only
once it too has reached 100% (as `Fable (!)`). Because that fallback never
names a per-model window until it has run out, a heading on this table may
shorten all the way to two columns — the width of `5h`/`7d` and of a
percentage — rather than stopping at the panel's four-column syllable floor:
there is no fuller naming here for a shorter heading to fall short of.

Which shape renders is decided by the identical priced comparison the panel
makes, not by fitting alone: below the width at which a table can exist at
all, the monitor shows every account on its own mini line, the same shape
it has always used. At or above that width, existence is necessary but not
sufficient — the monitor prices the fully-shed table against what the mini
lines would state, and shows the table only where it states no fewer
utilization figures, reset countdowns, and characters of a sentinel or
unusable account's reason than the mini lines would. On this surface that
comparison is close to a formality rather than a real contest: the mini
line's own long-standing contract already states nothing the table's
protected columns do not also guarantee, so a terminal wide enough for the
table almost never finds the mini lines ahead on any count — unlike the
panel, where the comparison regularly decides things. Table mode does not
imply the full picture even so: the table can already have dropped an
uncounted column's countdown, or the column itself, and still be the one
shown, so a terminal only wide enough for a heavily-shed table still
renders in table mode with a countdown or a per-model column missing. Only
once the fully-shed table — its label narrowed to a bare ellipsis, every
droppable column gone, every heading at its shortest — no longer states at
least what the mini lines would, does the monitor fall back, in its
entirety, to this narrower shape rather than wrapping or clipping the
table. That narrower shape is itself held to the terminal's width: it clips
its own line, like everything else on the monitor, rather than running off
the screen. The one thing this comparison leaves out, here as on the
panel, is how much of an account's own alias or email is on the screen:
the table can show a shorter one at the width where it takes over than the
mini line showed one column narrower.

The dashboard also caps how many lines this monitor may use when the
terminal is too short for both it and the menu below, dropping trailing
accounts behind a muted "· N more accounts" note. This is a SECOND,
independent price, layered on top of the comparison above: that first
comparison decides table against per-row shape by what each states at the
FULL content width; the height cap, only when the monitor does not fit the
terminal's height at all, prices the same two shapes again under a fixed
LINE budget instead, counting accounts shown rather than figures,
countdowns, or reason characters, and can still choose the per-row shape
even where the first comparison favored the table. The table's column
header is bound to the first non-active account's row for that cap: a
budget too small for that row drops the header along with it, so the
monitor never shows a header naming columns with no row visible under it,
and never drops the header while a row it describes is still shown.

That header spends a line the monitor's per-row, one-line-per-account shape
does not, and at a tight budget a line is an account, so the cap prices the
SAME budget in both shapes and keeps whichever shows more of them. The
table wins unless the per-row shape fits strictly more accounts at that
budget, or fits exactly as many while also keeping the muted "· N more
accounts" note where the table's own attempt loses it — in either case the
monitor renders in the per-row shape instead, buying back the line the
header cost. A budget too tight for either shape to keep
the note at all renders as the table regardless (with its lone-header
rescue, above): the column header naming what is on screen is what is left
to show, in place of a count of what is not.

### Files

Reads and writes the same files the underlying commands do while the dashboard
is open.

### Exit status

`0` on a clean quit; `1` when a terminal is unavailable.

### Output

Full-screen terminal UI (no JSON). `--json` does not apply.

### Errors

| Message | Condition | Exit |
|---------|-----------|------|
| (terminal error, no dashboard opened) | stdin or stdout is not an interactive terminal (`tycswap tui` from a pipe or redirect). | 1 |
| `no command given — try 'tycswap help'` | A bare `tycswap` (which would open the action menu) in a non-interactive context. | 2 |

### Example (illustrative — requires an interactive terminal)

```
$ tycswap
# ... full-screen dashboard ...
```

### See also

`tycswap watch`, `tycswap list`.

---

## tycswap watch

### Synopsis

```
tycswap watch [--debug]
```

Legacy: `tycswap --watch`.

### Description

Opens the same interactive dashboard as `tycswap tui`, starting on the live watch
page.

### Files

As for `tycswap tui`.

### Exit status

As for `tycswap tui`: `0` on a clean quit; `1` when a terminal is unavailable.

### Output

As for `tycswap tui`: a full-screen terminal UI (no JSON).

### Errors

As for `tycswap tui`: a terminal error (exit 1) when stdin or stdout is not an
interactive terminal.

### Example (illustrative — requires an interactive terminal)

```
$ tycswap watch
# ... dashboard on the watch page ...
```

### See also

`tycswap tui`.

---

## tycswap web

### Synopsis

```
tycswap web [--port N] [--no-open] [--interval SECONDS] [--debug]
```

### Options

| Option | Meaning |
|--------|---------|
| `--port N` | Listen on this loopback port (0–65535; default `0`, any free port). |
| `--no-open` | Print the URL only; do not open a browser. |
| `--interval SECONDS` | Live-state poll interval (1 to 3600; default `5`). |
| `--debug` | Log server errors to stderr. |

### Description

Serves a dashboard in the browser on `127.0.0.1` and opens it. It has five
tabs:

- **Dashboard**: the active account and its 5h, 7d and model windows in the
  header, summary tiles, and the account table with switch, force switch
  (no backup), enable/disable, alias, move, swap and remove per row; a
  strategy switch (`best`, `next-available`), *Add current login* as the
  Accounts card's main button, *Add token* (a setup-token or API key; it is
  sent once and never shown or logged; an optional *Base URL* makes it that
  endpoint's key, as `add-token --base-url` does), and an optional *Token
  status* column. An API-key row with a base URL shows `→ <host>`, and the
  header chip and the red notice name the host while it is active. *Switch*
  onto an API-key account asks first, saying that it changes how Claude Code
  authenticates, is billed per token, and that running sessions keep their
  old login until restarted (and, with a base URL, where the requests go and
  which two settings carry them there); the request then carries
  `confirmAuthChange=1`. *Force switch* does not ask that and is refused for an
  API-key account. While an API-key account is active a red notice says
  auto-switch leaves it alone. When Claude Code is signed in with an account
  that is not stored yet, a callout above the table names it and offers
  *Add current login*;
  a line under the table says how to add another account and warns against
  `/logout`. Above the accounts, a notice names any authentication override
  that makes Claude Code ignore the stored login: `ANTHROPIC_API_KEY`,
  `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_BASE_URL`
  in the environment `tycswap web` runs in, or `apiKeyHelper` /
  `env.ANTHROPIC_*` / `env.CLAUDE_CODE_OAUTH_TOKEN` in Claude Code's
  `settings.json` (names only, never a value). An **Updates** card (or a
  quiet "Everything is up to date · checked 3m ago" line) shows what can be
  updated — a newer tycswap release, a newer Claude Code from the installer
  Claude Code was set up with — with *Install update* / *Update Claude Code*
  after a confirmation, the installer's output, and what the last check could
  not read; the header carries a pill with the count on every tab while
  something waits. The server checks at start and every six hours; *Check
  now* checks again. The Accounts and the Updates card fold to their heading;
  the choice is remembered in `ui_prefs.json` under the backup root. When
  `tycswap web` starts on a machine with Codex accounts (a slot in the Codex
  store, or a codex-auth registry not yet imported), the table lists them
  under a *Codex* heading after the Claude rows: slot, a `codex` chip, name,
  email and workspace, the 5h and 7d windows (no model window), *Switch*
  (disabled on the active row and on an API-key login) and a menu with
  *Disable* / *Enable* and *Remove* — the terminal dashboard's actions on a
  Codex row. A Codex switch that leaves codex sessions running says `codex is
  running (pid <pid>[, <pid>...]) — restart it for the new account to take
  effect.` *+ Add current Codex login* stores the account the codex CLI is
  signed in with, as `tycswap codex add` does, and the card counts `<n>
  Claude · <m> Codex`. The header, the summary tiles and *Next best* stay on
  the Claude accounts. While an account has a Fable login (DESIGN A104) the
  header adds a line under the active account, `Fable: #N <name>` (with a
  *Fable login: sign in again* chip while the store's login is quarantined),
  or `Fable store off` with the command that turns it on as its tooltip; the
  Fable store's row carries a `Fable` chip, a row with another usable Fable
  login a `Fable login` chip, and one to sign in again a warning chip whose
  tooltip is the command (`tycswap login N`, with `--lineage <lineage>` where
  the login is not needed, as for a disabled account). The chips come from the row's
  `logins` (DESIGN A137): `Fable login: in use`, `Fable login`, `Fable login:
  sign in again`, `no Fable login` while needed, the same for the Mythos login,
  and `default login: sign in again` for a dead default login; a row with a
  login to sign in has **Sign in…** in its actions and its ⋯ menu (`POST
  /api/accounts/setup` with `{"section": "login:N"}`), which opens a terminal
  running `tycswap login N`. A
  row with a usable Fable login has *Use for Fable*, `POST
  /api/switch/{key}?store=fable`; on the Fable store's own row it reads *Fable
  here* and is disabled. The menu of a row without a Fable login names that
  command. From the state's `fable.withoutLogin` (DESIGN A115), the Fable line
  adds a warning chip `N need a Fable sign-in` (`1 needs a Fable sign-in`)
  whose tooltip is the whole instruction, a warning notice above the accounts,
  beside the auth-overrides notice, names those accounts as the page names
  them (`#7 alias · email`), every account with a login to sign in:
  `<accounts> need a sign-in. In a terminal: tycswap login`, with **Sign in…**
  (`{"section": "login"}`); the header chip's tooltip ends `In a terminal:
  tycswap login` (`tycswap login N` for one), and a row
  of the set without a Fable login carries a `no Fable login` warning chip
  whose tooltip is that command; a row whose Fable login reads *sign in again*
  keeps its own chip. Chip and notice go when the set empties. *Switch*,
  *Switch now* and the *Best candidate* stay the default store's. A Claude
  row that keeps part of its week for Fable and Mythos (its `opusShare`,
  DESIGN A140) carries a `keeps 45% for Fable` chip, or a warning chip `over
  Opus share`, whose tooltip gives the week, the window and the reserve, and
  its 7d bar a mark where other models stop filling the week. The rows have
  no start-login toggle and no model editor: `tycswap start --allow|--disallow`
  and `tycswap models ID SET|--derived` set those, and `POST
  /api/accounts/{key}/start-login/allow|disallow` and `POST
  /api/accounts/{key}/models` answer 404.
- **Auto** (DESIGN A93): the heading `Auto-switch` with an `on` or `off`
  chip and one *Auto-switch* switch, `autoswitch.enabled`: on is
  `POST /api/auto/start`, off `POST /api/auto/stop` (DESIGN A83). The line
  under it says who checks: with `TYCSWAP_AUTO_MANAGED_BY` set, `checked by
  <owner>, last check <time ago>` (from `lastSeenAt` in
  `autoswitch_state.json`); with the engine hosted in this process, `checked
  every <interval> s by this dashboard`; while off, `not checked while off`
  (with the last check under an owner). The tab badge says `on` or `off` with
  the same line as its tooltip. `Counting now: <caption>` is the state's
  `auto.counting.caption` (DESIGN A91, A97). Tiles name the *5-hour threshold*, *Weekly
  threshold*, *Model threshold* and *Account order* in force, and on a
  machine with Codex accounts *Codex auto-switch* (on or off, its *Codex
  threshold*, the last tick). The *Next best* ranking with each account's
  verdict, which marks a row *at threshold* when any of its windows has
  reached its own bar, takes the order the engine ranks its targets in, the
  state's `auto.ranking` (DESIGN A99), and names the bars in force (`switch at 5h
  85% · 7d 97%`, plus the model bar while model windows count); its first is
  the *Best candidate* tile and where *Switch now · Best* goes. The accounts
  the engine could not take (at a limit, quarantined, without usage) follow:
  those whose counted full windows all reset in less than five hours lead
  them. The quarantine; a link to the Settings tab. While an account has a
  Fable login, a line `Fable store: <auto.fable.caption> · next #M` says what
  the Fable store's checks count and the account they would take next while
  a scheduler runs the checks (`auto.owner`) with auto-switch and the Fable
  store on; with the store off it reads `Fable store: off; tycswap switch
  --store fable <account> turns it on`, with auto-switch off `Fable store: not
  checked while off`, and otherwise `Fable store: this dashboard's checks do
  not move it; a scheduler running tycswap auto --once does`, since only
  `auto --once` runs a Fable tick, and only while both are on (DESIGN A102).
  The page starts no dry run (`tycswap auto --dry-run` does) and has no event
  log: a scheduler's ticks print to its journal.
- **Settings**: the `settings.json` keys `tycswap config` knows
  (`autoswitch.enabled`, `fiveHourThreshold`, `sevenDayThreshold`,
  `modelThreshold`, `fableReserve`, `intervalSeconds`, `codexEnabled`, `codexThreshold`,
  `cooldownSeconds`, `hysteresisPct`, `strategy`, `unhealthyTicks`), each
  under the registry's name (*5-hour threshold*, *Weekly threshold*, …), with
  a control of its type (number with range, switch, select), its default and
  the value in effect, *Save* and *Reset* per key, validated as `config set`
  validates, and a line saying when a saved value takes effect.
  *Poll interval* is listed only while no `TYCSWAP_AUTO_MANAGED_BY`
  owner is named, since `auto --once` never reads it. With an owner, a saved
  value applies at the scheduler's next check; otherwise an engine reads the
  settings when it starts, so a running one keeps what it started with, and
  `autoswitch.codexEnabled` and `codexThreshold` take effect when the hosted
  engine (on a machine with Codex accounts) or `tycswap auto` next starts;
  the TUI's engine never reads them. The tab's badge counts the keys set away
  from their default.
- **Guide**: what the tool is, slots and the active account, the 5h / 7d /
  model windows and their thresholds (a scheduler's checks follow the
  sessions; checks the dashboard runs itself count 5h and 7d only), getting started, switching by hand, Auto
  mode, the settings, sessions, updates, Codex accounts, a command cheat-sheet,
  troubleshooting and where the data lives.
- **Sessions**: running Claude Code sessions grouped by directory, with
  status (busy, waiting, idle), title from the transcript, and *Stop*. The
  list includes sessions still running in a former `tycswap run`/`env`
  profile (found under the backup root and marked with the slot they run
  as). Only a session file named after the pid it carries
  (`sessions/<pid>.json`, as Claude Code writes it) is listed, and one that
  records `procStart` only while that PID still has that start time
  (`/proc/<pid>/stat` field 22, in this PID namespace), so a reused PID does
  not list a dead session. Stop sends
  SIGTERM, or TerminateProcess on Windows, and only to a PID that is listed
  as a Claude Code session at that moment and whose process start time
  (Linux `/proc/<pid>/stat`, macOS `kinfo_proc`, Windows `GetProcessTimes`
  on the handle that is then terminated) matches the session file's
  `startedAt` within 20 seconds; a PID the system has since given to
  another process answers 409 and is not signalled. `claude --continue` in
  that directory resumes the session. IDE instances are listed below.

Choose **Interactive menu… → Import / export…** to transfer accounts. The dashboard
opens a terminal menu; the existing export/import commands read and write local files.

The update check compares the running version with the latest release, read
where `tycswap upgrade` reads it (the redirect of `<ReleasesURL>/latest`),
and the installed Claude Code (`claude --version`, found on `PATH` or where
its installers put it) with
the release source for its installer: the native release channel for native
or unknown installs, native latest for WinGet, npm's `dist-tags` for an npm
install, and the cask's formula for Homebrew. Native and unknown installs
use `autoUpdatesChannel` from the user's `settings.json` under
`CLAUDE_CONFIG_DIR` or `~/.claude` (`stable` or `latest`; absent means `latest`).
Project and managed policies still apply in the installer. *Install
update* runs `tycswap upgrade`'s own path (`go install` for a go-installed
binary in a Go bin directory, the next release downloaded over a release
build it can replace; a checkout build, a go-installed binary on Windows or
outside a Go bin directory, a package manager's binary, or a release build it
cannot replace is shown how to upgrade instead of a button, decided once when
the dashboard starts); *Update Claude Code* runs the installer's own
command (`claude update`, `npm install -g @anthropic-ai/claude-code@latest`,
`brew upgrade --cask <cask>`, `winget upgrade`). A missing Claude Code is
named with the install line to type, never installed from the page. A check
that fails keeps what the check before it found and names the error (for
tycswap, the reasons under `tycswap upgrade`'s Errors); the
card never says everything is up to date while something could not be
checked. The running `tycswap web` keeps its version until it is started
again; running Claude Code sessions keep theirs until restarted. After a
Claude Code update, the installed version must reach the advertised release
before the dashboard reports success; a no-op or unverifiable result reports
an error and keeps the installer's output.

The page updates live: a state document arrives on connect, on every poll
tick, after every action, after each batch of engine events (which the tray
turns into notifications) and whenever an
update check has learnt something. Each
account row in it carries the fields of a `tycswap list --json` row plus
`provider` and `key`; its `usageRefresh` object also carries `error` (the
cached fetch-failure classification, for example `http-429`) and `nextAt`
(ISO-8601 UTC, the later of the next planned poll and the failure backoff)
beside `skipReason` and `skipAt`, each key only when set and the object only
when one is; with `?tokenStatus=1` every row also carries
`tokenStatus`, its own token-status string (`""` when there is none), and
the document has no top-level `tokenStatus`. The document also carries
`currentLogin` (`{"email", "saved"}` for the login Claude Code has; `saved`
is whether a stored account is the active one; null when there is none),
`authOverrides` (`{"env": [...], "settings": [...], "settingsPath"}`, names
only), `updates` (`available`, `checking`, `checkedAt`, `app` with `current`,
`latest`, `available`, `installed`, `hint`, `error`; `claudeCode` with
`installed`, `latest`, `state` = `checking` | `missing` | `update` | `latest`
| `unknown`, `method`, `command`, `detail`, `available`, `error`) and `ui`
(`{"folded": {"<card>": true}}`). A Codex account's row (DESIGN A47) has
the same fields with `provider` `codex` and `key` `codex:<n>`: `orgName` is
its workspace, `usage` holds `fiveHour` and `sevenDay` only, an API-key login
is `switchable: false`, and it never carries `atLimit`, `baseUrl` or
`tokenStatus`; the Codex rows follow the Claude rows, and `activeNumber` and
`currentLogin` stay Claude's. `auto.codex` is the Codex engine, null on a
machine that had no Codex accounts when `tycswap web` started:
`{"enabled", "running", "threshold", "lastTick"}`, `lastTick` being null or
`{"at", "outcome", "detail", "switchedTo", "runningPids"}` (`outcome` `ok`,
`switched`, `blocked`, `no-accounts` or `error`; `switchedTo` null unless it
switched). `auto.lastTickAt` is when a real tick last saw the live login
(epoch seconds, null before one did). `auto.counting` is what auto-switch
counts now (DESIGN A91, A97): `{"mode", "models", "sessions",
"unservable", "reserved", "caption"}`, `mode` `sessions` (`models` derived from the
model families the live default sessions run, in `sessions`, minus
`unservable`, with the accounts left to Fable work in `reserved`, and, while a
Mythos session runs, the marked accounts in `mythos`, DESIGN A106; while the
Fable store is usable, the live Fable sessions on the default login the count
does not follow in `fableOnDefault`, absent when none, DESIGN A108; while the
Opus share orders the accounts, `fableReserve` with the setting, `reserved`
the accounts within their share and `overShare` those over it, DESIGN A140) or `hosted`
(an engine hosted in this process, which does not follow sessions and counts
5h and 7d only); `caption` says it in one line, e.g. `counting 5h + 7d; Fable not
counted: no usable account can serve it`, or, while the Opus share applies,
`counting 5h + 7d; no live Fable session — accounts kept for Fable and
Mythos: 1, 3; over their Opus share: 2`. `auto.ranking` is the order the
engine would take the other accounts in over what `auto.counting` counts,
best first (`autoswitch.strategy`, the engine's `sortQualifying`; an account
at a counted limit, quarantined or without usage is left out; DESIGN A99).
When a shared Mythos session uses different meter names across accounts,
`auto.counting.modelsByAccount` gives the counted names for rows that differ
from `auto.counting.models`, keyed by account number.
While an account has a Fable login (DESIGN A104) the document carries `fable`,
the object `status --json` carries, `withoutLogin` included (DESIGN A115);
each Claude row with a Fable login
carries `fableLogin` as in `list --json`; and `auto.fable` is the Fable
store's engine: `{"lastTickAt", "caption", "ranking", "quarantine",
"heldUntil"?}`, read from `fable/autoswitch_state.json` (`lastTickAt` epoch
seconds or null, `quarantine` as `auto.quarantine`, less the entries of logins
signed in again since), `caption` `Counting 5h +
7d` and every Fable window an account reports, `ranking` the order a Fable
tick would take the Fable pool in (DESIGN A102), and `heldUntil` (epoch
seconds) while a switch of the Fable store by hand holds its engine. A
session of the default profile whose status line recorded its store in
`default_models.json` carries `store`, `fable` or `default`; the Sessions tab
then shows *Fable store* or *default login*, and nothing for a session
without a record. Without a Fable login none of these keys is present and the
document is v0.15.1's.
An engine event is `{"at", "kind", "message", "account",
"fields"}`; a Codex tick's also carries `"provider": "codex"` (the Claude
engine's carry no `provider`), its `kind` is `switch`, `error`,
`all-exhausted` or `no-switch` for the outcomes switched, error, blocked and
the rest, and its `fields` are `tycswap auto --json`'s (`outcome`, `detail`,
`switchedTo`, `runningPids`). Alias, move, swap, export and import of Codex
accounts stay with `tycswap codex`.

The URL printed at start carries a one-time token. On macOS and Linux,
WSL included, the browser is handed a `file://` URL of a 0600 redirect page
under a private 0700 directory of the user's own (`$XDG_RUNTIME_DIR/tycswap`,
else `tycswap/` in the user cache directory, never the shared temp
directory; the page is removed 30 seconds later while the server runs), so
the token never appears on a command line; the launcher chain is `wslview`,
`xdg-open`, `sensible-browser` (`open` on macOS), each looked up on `PATH`
and started directly, without a shell. On WSL this relies on `wslview`, or
an `xdg-open` that translates Linux paths, to reach the Windows browser. On
Windows the URL goes to the default browser directly (ShellExecuteW, then
`rundll32 url.dll,FileProtocolHandler`, then `cmd /c start`). When no
launcher starts, or the redirect page cannot be written, `tycswap web` says
`Could not open a browser; visit the URL above.` and hands nothing to a
launcher: the printed URL is the way in.

**Security model.** The server listens on a loopback address only and
refuses any other before it accepts a connection. Each start mints three
independent 128-bit secrets:

1. the *launch token* in the printed URL, redeemed once by `GET /?token=`,
   which sets the session cookie and redirects to `/#csrf=<CSRF token>`; a
   second use answers 403;
2. the *session cookie*, HttpOnly, SameSite=Lax, Path=/, named
   `tycswap_session_<port>` so dashboards on different ports never share
   one;
3. the *CSRF token*, handed to the page once in that redirect's URL
   fragment. A fragment is never sent to any server; the page moves it into
   `sessionStorage` and drops it from the address bar and the history
   entry. The page itself, which the cookie alone fetches, never contains
   the token.

Every `/api` request needs the cookie and the CSRF token in `X-CSRF-Token`,
reads included, so a cookie that reached another loopback port is useless on
its own: the page it can fetch holds no token. The event stream, which
cannot send headers, takes the token as `?csrf=`; no other route accepts it
in the URL. A reload keeps the token (`sessionStorage` survives it); a new
tab or window does not have it and shows "no session": open a fresh URL
from `tycswap web`. Every request other than GET
and HEAD also needs an `Origin` that is absent or equal to the dashboard's own
and a `Sec-Fetch-Site` that is absent, `same-origin` or `none`. A `Host`
other than `127.0.0.1:<port>` or `localhost:<port>` answers 421. The page and
its static files need the cookie. Every response carries a strict
Content-Security-Policy (self only, no inline script or style),
`X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`,
`Referrer-Policy: no-referrer` and `Cache-Control: no-store`. Credentials
never appear in any response.

**Remote token.** The dashboard of `tycswap app` (not `tycswap web`) also
accepts `Authorization: Bearer <token>` with the token it wrote to
`<backup_root>/remote.token` at start, in place of the cookie and CSRF pair on
every `/api` route and the event stream; never on the page or its static
files, and never with a cookie set in return. The `Origin` and
`Sec-Fetch-Site` rules still apply when a request carries those headers. It
is how `tycswap app --remote` drives the dashboard (DESIGN A45).

**API.** All bodies are JSON; a success is `{"ok": true, "result": {...}}`
and an error `{"error": "<message>"}` with the status below. An account
`{key}` is the row's `key`, `<provider>:<ref>` (for example `claude:2`,
`claude:work`, `claude:me@example.com`, `codex:1`); a bare slot is refused
with 400, because slot numbers are per provider. A `codex:` key reaches the
Codex accounts on the routes that take one (switch, enable, disable, remove)
and answers 503 when `tycswap web` started without Codex accounts; the other
account routes take Claude keys only and answer 404 for a `codex:` key, as
for an unknown provider.

Statuses every route shares: `401` without the session cookie; `403` without
the CSRF token, with `?csrf=` anywhere but the event stream, or with a
cross-origin `Origin` or `Sec-Fetch-Site` on a non-GET request; `421` for a
foreign `Host`; `400` for a malformed JSON body and `413` for one over 64 KiB;
`503` when the facade behind the route is not wired into this build; `405`
for the wrong method. Errors from the switcher map by kind: not found `404`,
validation `400`, the store lock `409`, Claude Code holding its lock `423`,
anything else `500`.

| Route | Body | Does | Route's own statuses |
|-------|------|------|----------------------|
| `GET /api/state[?tokenStatus=1]` | | the state document | `200` |
| `GET /api/events?csrf=<t>[&tokenStatus=1]` | | Server-Sent Events: `state` frames, `auto` frames (one engine event each; a Codex tick's carries `"provider": "codex"`), a `: ping` every 15 s | `200`, then a stream |
| `POST /api/launch` | | a one-time dashboard URL, `{"url": "http://127.0.0.1:<port>/?token=<t>"}`: the unused start URL, else a fresh one; for a remote tray, with the bearer token only | `403` with the cookie and CSRF pair, or without a remote token configured |
| `POST /api/switch` | `{"strategy": "best"\|"next-available"}` | `tycswap switch --strategy`, counting what it counts (DESIGN A98); a `models` field is ignored (DESIGN A97) | `400` missing or unknown strategy |
| `POST /api/switch/{key}[?force=1][&confirmAuthChange=1]` | | `tycswap switch <id> [--force] [--yes]`; `confirmAuthChange=1` records the user's yes to a switch onto an API-key account, which the page asks for first (DESIGN A33). A `codex:` key is `tycswap codex switch <id>` and answers `{"number", "email", "runningPids", "alreadyActive"}` | `400` bare key, an API-key target without `confirmAuthChange`, or `force` / `confirmAuthChange` with a `codex:` key; `404` unknown provider; `503` `confirmAuthChange` without account operations, or a `codex:` key without Codex accounts; `409` a `codex:` key while the Codex store stays busy for 10 s |
| `POST /api/switch/{key}?store=fable[&empty=1]` | | `tycswap switch --store fable <id>`, a switch of the Fable store by hand that holds its engine for `autoswitch.cooldownSeconds`; with `empty=1`, on any key, `tycswap switch --store fable --empty`. Answers the switch's JSON (`"store": "fable"`); the default login, the roster and `.claude.json` are not written (DESIGN A104) | `400` another `store` value, the empty `store=` included, a `codex:` key, or `force` / `confirmAuthChange`; the Fable switch's own refusals (an account without a Fable login, a plan without Fable) by kind; `503` without the Fable seam |
| `POST /api/accounts/add` | `{"provider": "claude"\|"codex"}` (optional) | `tycswap add`; answers `{"ok": true, "result": {"number", "email", "refreshed"}}`, the account the live login is now (`refreshed`: it was that account already). The tray's *Add current login* is the same call. With `codex`, `tycswap codex add`, answering `{"number", "email"}` | `500` `Claude Code has no subscription login on this computer. …` when Claude Code has no live login, before anything is stored; `400` unknown provider; `503` `codex` without Codex accounts; `409` `codex` while the Codex store stays busy for 10 s |
| `POST /api/accounts/add-token` | `{"token", "email", "slot", "alias", "baseUrl"}` | `tycswap add-token [--base-url]` (the token is never echoed or logged); `503` with a `baseUrl` when the facade cannot store one | `400` empty token, the token `-`, or a slot that is not a whole number >= 1; `404` alias given with neither slot nor a findable email (the account was added) |
| `POST /api/accounts/{key}/enable`, `/disable`, `/remove` | | `tycswap enable`, `disable`, `remove -y`; for a `codex:` key `tycswap codex enable`, `disable`, `remove -y`, holding the Codex store lock throughout | `400` bare key, `404` unknown provider, `503` a `codex:` key without Codex accounts, `409` the Codex store stayed busy (a Codex switch or a token refresh held it) for 10 s |
| `POST /api/switch/{key}?store=mythos` | | Select the independent Mythos login and move its linked sessions | A refusal identifies an unavailable account or a pending move |
| `POST /api/sessions/{id}/use` | `{"store":"mythos"}` | Move one linked session to `mythos`, `fable` or `default` | Reports the move guard’s refusal |
| `POST /api/sessions/next-start` | `{"model":"mythos"}` | Request the next bare start. An empty string clears it | Missing or unsupported model is refused |
| `POST /api/accounts/{key}/alias` | `{"alias": "<name>"}` (empty unsets) | `tycswap alias` | `400` bare key, `404` a `codex:` key or an unknown provider |
| `POST /api/accounts/{key}/move` | `{"slot": "<n>"}` | `tycswap move` | `400` missing slot or bare key, `404` a `codex:` key or an unknown provider |
| `POST /api/accounts/swap` | `{"a": "<key>", "b": "<key>"}` | `tycswap swap` | `400` missing or bare keys, `404` a `codex:` key or an unknown provider |
| `POST /api/sessions/{pid}/stop` | | stop a listed Claude Code session, after verifying the process start time | `400` bad pid, `404` not listed (or gone before the lock), `409` the pid now belongs to another process or cannot be verified, `500` the signal failed |
| `GET /api/settings`; `POST /api/settings/{key}`; `DELETE /api/settings/{key}` or `POST /api/settings/{key}/unset` | `{"value": ...}` | `tycswap config list\|set\|unset`; each listed key carries `label` (the registry's name) and `applies`, a sentence saying when a saved value takes effect. The list leaves out `autoswitch.intervalSeconds` while an owner is named (DESIGN A93) | `400` unknown key (`autoswitch.model` among them, DESIGN A97), value out of range, or missing value |
| `POST /api/auto/start` | `{}` | the Auto-switch switch turned on: make sure an engine is hosted (and the Codex engine beside it on a machine with Codex accounts), then turn `autoswitch.enabled` on and wake the engine; with `TYCSWAP_AUTO_MANAGED_BY` set, only write the setting | `400` `{"dryRun": true}` (the dashboard starts no dry run; `tycswap auto --dry-run` does), or a previous engine still stopping |
| `POST /api/auto/stop` | | the switch turned off: turn `autoswitch.enabled` off and leave the engine hosted, idling | `400` nothing hosted, no owner and the setting already off |
| `POST /api/updates/check` | | check for a newer tycswap release and a newer Claude Code now, in the background; the result arrives with the state (in `tycswap app` with a tray, the tray's checks, DESIGN A44) | `202` at once; `503` without the updates host |
| `POST /api/updates/apply` | `{"target": "app"\|"claude-code"}` | run one update after the page asked: `tycswap upgrade`'s path, or Claude Code's own installer; answers `{"message", "output"}`, on failure `{"error", "output"}` | `400` missing or unknown target, nothing known to update, or the installer's refusal (its last line); `409` another update is still running |
| `POST /api/ui/folded` | `{"card": "accounts-card"\|"updates-card", "folded": bool}` | remember a folded card in `ui_prefs.json`, then broadcast | `400` unknown card; `503` without view preferences |

### Files

Reads and writes what the CLI commands behind each action do (the backup
root's `sequence.json`, `settings.json`, `autoswitch_state.json`, the
credential stores, Claude Code's files; with Codex accounts, the Codex store
under `<backup root>/codex/` and the codex CLI's `auth.json`, as `tycswap
codex` does). Reads and writes the backup root's
`ui_prefs.json` (the folded cards) and `cache/update_check.json` (the release
check's cache, shared with the passive notice); reads Claude Code's
`settings.json` for the auth overrides and runs `claude --version`. Writes a 0600
`tycswap-dashboard-*.html` redirect page under `$XDG_RUNTIME_DIR/tycswap`
(else `tycswap/` in the user cache directory, created 0700) on macOS and
Linux. Reads `sessions/*.json` and transcripts under the Claude config
directory and under each session profile in `<backup root>/sessions/`.

### Exit status

`0` when the server ends cleanly, a stop by SIGINT or SIGTERM included (as
`tycswap app`; it was `130` before DESIGN A48); `1` when the switcher cannot be
built or the port cannot be bound; `2` for a usage error.

### Output

On stderr: `Dashboard: http://127.0.0.1:<port>/?token=<launch token>`, then
`Press Ctrl-C to stop.`; `Could not open a browser; visit the URL above.` when
no launcher started or the redirect page could not be written (`--debug`
adds the reason on the next line).

### Errors

`argument --port: invalid int value: '<v>' (0-65535)`, `argument --interval:
invalid number of seconds: '<v>' (1-3600)`, `unrecognized
arguments: <tok>` (exit 2); the bind error (exit 1), for example when the
port is taken.

### Example

```
$ tycswap web --port 8765
Dashboard: http://127.0.0.1:8765/?token=<one-time token>
Press Ctrl-C to stop.
```

### See also

`tycswap tui`, `tycswap auto`, `tycswap config`.

**Not yet in the dashboard** (follow-ups): `add --login` and `codex login` as
a cancellable job. The tray is `tycswap app`, and its
remote mode uses the bearer token and `POST /api/launch` above.

---

## tycswap app

### Synopsis

```
tycswap app [--open] [--headless] [--port N] [--interval SECONDS] [--no-update-check] [--debug]
tycswap app --remote URL [--token-file PATH] [--open] [--no-update-check] [--debug]
tycswap app [--remote URL --token-file PATH] --autostart on|off|status
```

A bare `tycswap` opens the interactive action menu, including when the tray
is already running. Its **Dashboards… → Start the tray app** action starts `tycswap app` detached,
with output appended to the app log. `tycswap app` itself runs in the foreground.
On Windows a click on the icon opens the daily view (DESIGN A84) instead of
the menu below. Under the brand name, a list: per account its name, the plan
in a small label, `not rotated` for an account excluded from rotation and, in
the dashboard's words, a reading that failed (`token expired`, …); one column
per limit (5-hour, weekly, each reported model window) with the share and a
bar, both in the limit colour when the share shown is at or over that
window's auto-switch threshold (a Codex row's: the Codex engine's), and under
it the reset as clock
time and time left (`15:04 · 3h 52m` for the 5-hour window, `Today 15:04`,
`Mon 15:04` or `Mon 2 Jan` for the others); `—` where the account reports no
such window or its plan cannot run Fable; a **Switch** button, **In use** on
the active account. Both the panel and menu use the dashboard’s **Best** order.
The active Claude account leads the engine’s ranked candidates, then the
remaining Claude accounts follow in dashboard order. Codex rows appear last,
in the order the dashboard sends. The Fable and Mythos labels identify their
active logins. One line under the list says what the last action did,
or why the engine is out of reach, which disables Switch and Auto-switch;
Start at login and pending local update actions stay usable.
The footer holds **Quit**, **Check for updates…**, **Update tycswap** and **Update Claude** while
one waits, **Sessions…**, the **Auto-switch** and **Start at login** switches and **Open
dashboard**. **Check for updates…** starts the dashboard's update check and
opens its Updates section without installing anything. In remote mode it checks
the server's installation and is unavailable while that server is unreachable.
Manual checks still work with `--no-update-check`; package-managed builds keep
their update instructions. Tab walks the Switch buttons, then the footer; Space or Enter
presses; Esc closes. The panel has no settings and no Add account: those are
in the dashboard and `tycswap config` / `tycswap add`. **Add account…** in
the dashboard and the Linux and macOS menus opens browser setup in a
terminal with the existing provider login flow: a new tab in the current
Windows Terminal window when `wt.exe` is on the PATH, else a console through
PowerShell `Start-Process` (DESIGN A81). Remote Windows trays use the distro
in their WSL token-file path; a web setup request can be delivered to one
connected tray over authenticated SSE. Requests are not replayed after
reconnection.

### Options

| Option | Meaning |
|--------|---------|
| `--open` | Also open the dashboard in the browser at start. |
| `--headless` | No tray icon: serve the dashboard only, like `tycswap web --no-open`. Not with `--remote`. |
| `--no-update-check` | Disable scheduled checks for a newer tycswap (90 s after start, then every 6 h) or Claude Code (30 s after start, then every 6 h). Manual checks remain available. |
| `--port N` | Fixed dashboard port on `127.0.0.1` (0–65535; default `0`, any free port). Not with `--remote`. |
| `--interval SECONDS` | Live-state poll interval (1 to 3600; default `5`). Not with `--remote`. |
| `--debug` | Log errors to stderr; with `--remote`, every call's status and every end of the event stream. |
| `--remote URL` | Be the tray for the dashboard at `URL`, which must be `http://127.0.0.1:<port>` or `http://localhost:<port>` and nothing else. |
| `--token-file PATH` | The `remote.token` that dashboard's app wrote. Default `$TYCSWAP_REMOTE_TOKEN_FILE`; required with `--remote`, refused without it. |
| `--autostart MODE` | `on` registers start at login, `off` removes it, `status` shows it; then exits. With `--remote` the entry carries the remote arguments. On Windows a scheduled task named like the entry owns start at login where one exists: `on` and `off` enable and disable it and remove a `Run` value of that name, `status` reads it (DESIGN A85). |

### Description

Runs the dashboard of `tycswap web` as a menu-bar (macOS) or notification-area
(Windows, Linux StatusNotifierItem) application that starts minimized. The
icon's title (macOS) or tooltip is the active account and its fullest counted
window, `#<slot> · <pct>%`, led by `⟳` while auto-switch runs and replaced by
`⚠` while a remote engine is out of reach. The menu:

- the product name, the version, auto-switch on or off and the installed
  Claude Code; *Open dashboard*, which opens a one-time dashboard URL;
- **Updates**, while one waits: *Install tycswap X…* (a dialog first; the app
  restarts itself after the install) or, for a build the tray cannot upgrade,
  *tycswap X is available…* with the command; *Update Claude Code X → Y…*;
- **Accounts**: one row per account with its windows and a usage bar, the
  active one marked; a click switches (an API-key account asks first; one
  with a base URL shows `→ <host>`, and the question names the whole URL,
  DESIGN A46) and leaves auto-switch as it is: like every switch by hand it
  holds the engine for `autoswitch.cooldownSeconds` (DESIGN A94); more than
  ten accounts move into *All N accounts* ▸, beside
  the active one; *Sessions…* opens the dashboard’s Sessions tab; *Add
  current login* stores the login Claude Code has;
- **Automation**: *Auto-switch* (on or off; its second line names the
  threshold of each window; it writes `autoswitch.enabled`, so it also turns
  off a timer's ticks, and the app's engine follows it from launch; a click
  sets the opposite of the state the row showed, and one made while a change
  is still in flight is dropped, DESIGN A94). The thresholds are set with
  `tycswap config`, in the TUI and on the dashboard;
- **App**: Claude Code's state when nothing is to update; *Start at login*;
  *Check for updates…*; *Quit tycswap*.

The tray shows the dashboard's state and drives its engines (DESIGN A47): on
a machine with Codex accounts they follow under a **Codex** heading (more than
ten in *All N Codex accounts* ▸), a click switches one by its key and the
notification `Switched Codex to account #<n>` names the codex sessions still
on the old account, the Codex engine's switch is `Auto-switched Codex to
account #<n>`, *Auto-switch*'s second line adds `codex <bar>%`, and turning
auto-switch on, or resuming it, starts the Codex engine beside the Claude
one; the title, the icon and the threshold alert stay with the Claude
account, and the tooltip adds the active Codex account.

Notifications: a switch or quarantine by auto-switch, the active account
reaching a window's threshold (once, again after it falls ten points below),
a new release or Claude Code version (once per version), the outcome of every
click. A badge on the icon (a dot on Windows and Linux, the count on macOS)
means an update waits. On macOS the menu stays open after a click and shows
the outcome in place; *Open dashboard* and *Quit* close it.

*Start at login* is `--autostart` from the tray. On Windows, where a
scheduled task `\io.github.tyclab.tycswap` (`\….remote` for a remote tray)
exists, the switch shows and changes that task's enabled state and removes a
`Run` value of the same name; otherwise it is the `Run` value. The tray reads
the state at most every 30 seconds, and again at once after a click on the
switch (DESIGN A85).

The app holds `app.lock` for its lifetime: a second app exits 1 with `tycswap app
is already running on this machine`, and `tycswap purge` refuses. Without a
tray (`--headless`, a Linux session without a StatusNotifierWatcher, a macOS
build without cgo) it serves the dashboard alone, prints `Remote token: <path>
(for tycswap app --remote)` and checks for updates on the dashboard's own
schedule unless `--no-update-check`. Unless `TYCSWAP_AUTO_MANAGED_BY` names
another scheduler, the app hosts its engine from launch to exit: it switches
while `autoswitch.enabled` is on and idles while it is off, so `tycswap auto
on` from a shell takes effect without touching the app. Quitting ends it
without turning auto-switch off.

**Remote mode.** With `--remote` the app is a tray for the dashboard of an app
running elsewhere on the same machine — the one in a WSL distro, reached from
Windows through WSL2's localhost forwarding. It sends `Authorization: Bearer
<token>` with the token read from `--token-file` (read again after a 401),
follows the dashboard's event stream (reconnecting with backoff from 1 s to
30 s; silence for a minute counts as a dead stream), follows no redirect and
uses no proxy. It stores nothing and runs no engine: switches and
auto-switch act on the distro's engine; *Open dashboard*
asks `POST /api/launch` for a one-time URL and opens it only when it is the
engine's own loopback address. It has no Claude Code row and no *Add current
login*, refuses a switch onto an API-key account (use the dashboard), and holds
`remote.lock` instead of `app.lock`. Without a tray it exits 1.

### Files

| Path | Role |
|------|------|
| `<backup_root>/app.lock` | Held by the local app while it runs. |
| `<backup_root>/remote.lock` | Held by a remote tray while it runs. |
| `<backup_root>/remote.token` | The running app's token for a remote tray, 0600, written at start and removed at exit. |
| `<backup_root>/ui_prefs.json` | `folded`: the dashboard's folded cards. An `autoSwitch` key an older app left there seeds `autoswitch.enabled` once and is removed (DESIGN A83). |
| `<backup_root>/app.log` | The background app's output (`~/Library/Logs/tycswap.log` on macOS), rotated to `.1` past 5 MiB. |
| `~/Library/LaunchAgents/io.github.tyclab.tycswap.plist` | Start at login on macOS (`….remote.plist` for a remote tray). |
| `${XDG_CONFIG_HOME:-~/.config}/autostart/io.github.tyclab.tycswap.desktop` | Start at login on Linux. |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, value `io.github.tyclab.tycswap` | Start at login on Windows (`….remote` for a remote tray). |
| Scheduled task `\io.github.tyclab.tycswap` (`\….remote`) | Start at login on Windows where a provisioner registered it; it takes the `Run` value's place (DESIGN A85). |

### Exit status

`0` when the app is quit from its menu or stopped with Ctrl-C / SIGTERM, after
an update restart handed over to the new binary, and for `--help` and
`--autostart`; for the menu's **Start the tray app**, when the background app took its lock,
is still starting after eight seconds, or was already running. `1` when another
app runs (`tycswap app`), `--autostart` cannot register, remove or read the
entry, the dashboard cannot start, the background start's child exits before taking
its lock or cannot be spawned, the update restart fails, or remote mode finds
no tray. `2` on a usage error.

### Output

To stderr: `Dashboard: <url>` (the one-time URL) when stderr is a terminal or
`web --reuse` cannot reach the app, otherwise `Dashboard:
http://127.0.0.1:<port>/ (open it with tycswap web --reuse)` (DESIGN A135),
then `Running in the menu bar
/ tray. Quit from its menu or press Ctrl-C.`, or, without a tray, `Running
without a tray (--headless). Press Ctrl-C to stop.` / `No system tray is
available here; running the dashboard server only. Press Ctrl-C to stop.` and
`Remote token: <path> (for tycswap app --remote)`. With `--remote`: `Remote
engine: <url> (token from <path>)`. The menu’s **Start the tray app** action, to stdout: `tycswap is running in the background — its icon is in the menu bar /
tray.` and `Log: <path>`. `--autostart`: `Start at login: on` or `off`; where a logon
task owns start at login the line names it, `Start at login: on (logon task
io.github.tyclab.tycswap.remote)`.

### Errors

| Message | Condition | Exit |
|---------|-----------|------|
| `tycswap app is already running on this machine (its icon is in the menu bar / tray). Quit it first.` | Another app holds `app.lock`. | 1 |
| `tycswap app --remote is already running on this machine …` | Another remote tray holds `remote.lock`. | 1 |
| `remote mode needs a tray; run tycswap app in the distro instead` | `--remote` where no tray is available. | 1 |
| `tycswap is already running — its icon is in the menu bar / tray.` (stdout) | Start the tray app while an app runs; nothing is started. | 0 |
| `tycswap stopped right after starting (…).` and the end of the log | The background child exited before taking its lock. | 1 |
| `Error: …` | `--autostart` could not register, remove or read the entry. | 1 |
| `Error: logon task \<name>: schtasks <verb> (exit <code>): <message>` | `--autostart` could not read (`/Query`) or change (`/Change`) the logon task; `<message>` is the tool's. A click on the tray's switch reports the same text. | 1 |
| `argument --remote: expected http://127.0.0.1:<port> or http://localhost:<port> …` | `--remote` is not plain http on loopback with a port. | 2 |
| `argument --remote: not allowed with --headless (…)` | `--remote` with `--headless`, `--port` or `--interval`. | 2 |
| `argument --remote: needs --token-file PATH or TYCSWAP_REMOTE_TOKEN_FILE …` | No token file. | 2 |
| `argument --token-file: only meaningful with --remote` | `--token-file` without `--remote`. | 2 |

### Example

```
$ tycswap menu
# Choose Dashboards… → Start the tray app
tycswap is running in the background — its icon is in the menu bar / tray.
Log: /home/me/.local/share/tycswap/app.log
```

In a WSL distro, the engine for the Windows tray (a systemd user service
running this command is the lasting way; see the README):

```
$ tycswap app --headless --port 7337
Dashboard: http://127.0.0.1:7337/?token=<one-time token>
Running without a tray (--headless). Press Ctrl-C to stop.
Remote token: /home/me/.local/share/tycswap/remote.token (for tycswap app --remote)
```

On Windows, for that engine in the distro `Ubuntu`:

```
> tycswap.exe app --remote http://127.0.0.1:7337 --token-file \\wsl.localhost\Ubuntu\home\me\.local\share\tycswap\remote.token --autostart on
Start at login: on
```

### See also

`tycswap web`, `tycswap tui`, DESIGN A35–A45.

---

## tycswap menubar

### Synopsis

```
tycswap menubar
```

Legacy: `tycswap --menubar`.

### Description

The Python tool's macOS menu bar app, which is not ported. The menu-bar / tray
application is `tycswap app`; `menubar` is not an alias of it. On macOS the
command says so; on every other platform it reports that the menu bar is
macOS-only and names `tycswap app`. Either way it exits 1.

### Files

None. `tycswap menubar` touches no files.

### Exit status

Always `1`.

### Output

- macOS: ``Menu bar mode is `tycswap app` in this build.`` (stderr)
- Other platforms: ``The menu bar is only available on macOS; the tray app is `tycswap app`.`` (stderr)

### Errors

| Message | Condition | Exit |
|---------|-----------|------|
| ``Menu bar mode is `tycswap app` in this build.`` | Invoked on macOS. | 1 |
| ``The menu bar is only available on macOS; the tray app is `tycswap app`.`` | Invoked on any non-macOS platform. | 1 |

### Example

```
$ tycswap menubar
The menu bar is only available on macOS; the tray app is `tycswap app`.
$ echo $?
1
```

### See also

`tycswap app`, `tycswap tui`.

---

## tycswap upgrade

### Synopsis

```
tycswap upgrade
```

Legacy: `tycswap --upgrade`. Alias: `tycswap update`.

### Description

Self-upgrades to the latest tycswap release. It runs before the switcher is
constructed, so upgrading never touches config or credentials. What it does
depends on how the binary was built, read from its build info and the
version linked into it (build flags play no part: Go does not record
`-buildvcs` and drops `-ldflags` whenever `-trimpath` is set), and on where it
is:

| Build | Recognised by | `upgrade` |
|-------|---------------|-----------|
| A checkout build (`make build`, `make install`, `go build` in a clone) | a VCS stamp in the build info; also anything that is none of the two below | prints `tycswap was built from a checkout: git pull && make install`, exits 1 |
| `go install github.com/tyclab/tycswap/cmd/tycswap@<version>` | a module version that is not a pseudo-version, no VCS stamp | in a Go bin directory (`$GOBIN` when it is set, then `$GOPATH/bin`, then `$HOME/go/bin`) re-runs `go install …@latest` (on Windows, where the running executable is locked, prints that command); elsewhere prints how to upgrade by hand. Never downloads |
| A release build (the binaries a release publishes) | no module version, no VCS stamp, and a release tag (`vX.Y.Z`, or a pre-release such as `vX.Y.Z-rc.1`) linked into `internal/version` | see below |

A release build, its path resolved through symbolic links, is a package
manager's when it lies in the Nix store, a Homebrew `Cellar`, Scoop's `apps`
or `WindowsApps`, or was started through a symbolic link: `upgrade` says so
and leaves it to the package manager. One this process can replace — it can
write the directory and the file and owns the file (on Windows: the file is
not read-only) — gets the newest release downloaded over it: `upgrade` refuses
a `ReleasesURL` that is not https, reads the latest release's tag from the
redirect of `<ReleasesURL>/latest` (one request that does not follow it; the
`Location` path ends in `/releases/tag/<tag>`; GitHub's API, which allows a
network 60 unauthenticated requests an hour, is not asked), compares it with
its own version (nothing to do when it is not newer), downloads
`SHA256SUMS` and `tycswap_<tag>_<os>_<arch>[.exe]` from
`<ReleasesURL>/download/<tag>/` over https only (redirects included; at most
256 MiB) into a temporary file next to the binary, refuses the build unless
`SHA256SUMS` has exactly one line for that file and its sha256 matches, marks
it executable and renames it over the binary. On Windows the running `.exe`
is first renamed to `<name>.exe.old` (and put back if the second rename
fails); `tycswap app` removes the `.old` file when it next starts. Any other
release build gets manual guidance. Deciding this writes nothing: it takes
stat and access checks, not a probe file.

Packagers can point both at another place at link time; the defaults are
tycswap's own module and releases:

| Variable | Default |
|----------|---------|
| `github.com/tyclab/tycswap/internal/update.ModulePath` | `github.com/tyclab/tycswap/cmd/tycswap` (what `go install …@latest` installs) |
| `github.com/tyclab/tycswap/internal/update.ReleasesURL` | `https://github.com/tyclab/tycswap/releases` (its `latest` must redirect to `…/releases/tag/<tag>`, as GitHub's does: the update check's and `upgrade`'s source of the latest tag; where a download upgrade fetches `download/<tag>/…`; shown in manual guidance) |

```
go build -ldflags "-X github.com/tyclab/tycswap/internal/update.ModulePath=example.com/fork/cmd/tycswap \
  -X github.com/tyclab/tycswap/internal/update.ReleasesURL=https://example.com/fork/releases" ./cmd/tycswap
```

### Files

None of tycswap's data files. On a `go install` upgrade, the Go toolchain
replaces the binary; on a download upgrade, `upgrade` does (a temporary
`.tycswap-upgrade-*` file next to it, and on Windows `<name>.exe.old`).

### Exit status

The exit status of the `go install` subprocess on a `go install` layout; `0`
after a download upgrade or when the newest release is not newer; `1` when
only guidance was printed (checkout build, a package manager's binary, a
binary this process cannot replace, a module build outside a Go bin
directory, Windows with a `go install` layout, `go` missing from PATH) or a
download upgrade was refused or failed (nothing is replaced then).

### Output

For a checkout build:

```
tycswap was built from a checkout: git pull && make install
```

After a download upgrade: `Updated tycswap <old> → <new> (<path>).`; when the
newest release is not newer: `tycswap <version> is the latest version.`

A release build a package manager installed (`<manager>` is `Nix (it is in
the Nix store)`, `Homebrew, which installed it`, `Scoop, which installed it`,
`the Microsoft Store, which installed it` or `the package manager that
installed it`):

```
This tycswap was installed by a package manager: update it with <manager>.
  binary: <path>
```

A release build this process cannot replace:

```
Could not upgrade this binary in place: this process cannot replace it (its directory or the file
cannot be written, or it belongs to another user).
  binary: <path>
To upgrade manually, download the build for this machine from:
  https://github.com/tyclab/tycswap/releases
```

A `go install` build outside a Go bin directory:

```
Could not detect a `go install` layout (looked for $GOBIN, $GOPATH/bin, $HOME/go/bin).
  binary: <path>
To upgrade manually, run:
  go install github.com/tyclab/tycswap/cmd/tycswap@latest
Or download a release from:
  https://github.com/tyclab/tycswap/releases
```

On Windows: `To upgrade tycswap on Windows, run:` followed by the
`go install` command.

### Errors

`Detected a go install layout but \`go\` is not on PATH. Run the upgrade
manually from a shell where it is available.` (exit 1).

A download upgrade that cannot go ahead says why, then `To upgrade manually,
download the build for this machine from:` and the releases URL (exit 1):
`Could not read the newest release: …` (`GitHub is limiting requests from this
network; try again later` for its `403` or `429`, with `(after HH:MM)` in local
time when the answer carries `Retry-After` or `x-ratelimit-reset`; `no release
found at <url>` for a `404` or a redirect that names no tag; `<url>: HTTP
<code>` for any other answer), `… SHA256SUMS has no line for <file>;
refusing to install an unverifiable build.` (also for no `SHA256SUMS`, several
lines or a malformed hash), `Checksum mismatch for <file> (got …, want …) —
refusing to install it.`, `The release downloads at <url> are not https;
refusing.`, `Download of <file> failed: …` (also for a non-https redirect and
a file over 256 MiB), `Cannot write to <dir> (…).`

### Example

```
$ tycswap upgrade                # built with make install in a clone
tycswap was built from a checkout: git pull && make install
$ echo $?
1
```

### See also

The passive update notice under NOTES.

---

## tycswap purge

### Synopsis

```
tycswap purge [--debug]
```

Legacy: `tycswap --purge`.

### Description

Removes all tycswap data — the backup directory's contents and every stored account
credential file. An empty `.lock` file remains in the directory so concurrent
commands continue to share the same lock. It never touches an old claude-swap store that
`tycswap migrate` copied from. It does not affect the current Claude Code login. Prompts for
confirmation (`[y/N]`) on an interactive terminal; any answer other than `y`
cancels. The passive update notice is suppressed for this command.

While `tycswap app` runs (it holds `<backup_root>/app.lock`; a lock that
cannot be read counts as held), `purge` refuses before the prompt and deletes
nothing: the tray would go on showing accounts that no longer exist. Quit the
app from its menu first.

Live sessions in legacy or retired group profiles also block purge. So does
any live Claude session under `~/.claude/sessions` while the Fable store holds a
login: purge deletes the Fable store, and a session's record does not name the
store it runs on (`Claude session(s) running (PID <pids>) may use the Fable
store, which purge deletes. Exit them first, then retry --purge.`, DESIGN
A101). Unreadable process records are refused. The command checks these conditions
again after confirmation, under the account lock, before deleting credentials
or profiles.

Each account's email in `sequence.json` names the credential file to unlink
(and, on macOS, the Keychain item to delete), so it must be one a file name
can carry, the rule `add` applies (one `@`, at most 254 bytes, no whitespace,
control character, `/`, `\` or `< > : " | ? *`). A slot whose email is anything
else is refused before the prompt and before anything is removed: `Slot <n> has
an email that cannot name a store file: "<email>". purge builds credential
file names from it and refuses; fix the record in <sequence.json> or remove
<store> by hand.`

### Files

Removes the backup root's data, `credentials-fable/` and `fable/` (the Fable
logins, the Fable store, its state and chain record) among it, retaining its
coordination locks (and, on macOS, each account's
Keychain backup and its retained `.prev` generation under service `tycswap`,
plus the session profiles' entries).

### Exit status

`0` on success or a cancelled prompt; `1` on a handled error.

### Output

A warning block naming the backup directory, then the prompt. `Cancelled` when
declined.

### Errors

A filesystem or Keychain removal failure surfaces as `Error: <message>`
(`ClaudeSwitchError`), exit 1.

| Message | Meaning |
|---------|---------|
| `Live session-mode Claude instance(s) found: <dir> (PID <n>) …` | A session profile has a running instance; exit it first. |
| `tycswap app is running; quit it from the menu bar / tray before purging` | The tray application holds `app.lock` (`ValidationError`); nothing was removed. |
| `Slot <n> has an email that cannot name a store file: "<email>" …` | A `sequence.json` record's email would not be a safe file name (`ValidationError`); nothing was removed. |

### Example

```
$ tycswap purge
This will remove ALL tycswap data from your system:
  - Backup directory contents: ~/.local/share/tycswap
  - All stored account credential files

Note: This does NOT affect your current Claude Code login.
Empty coordination files remain in the backup directory.

Are you sure you want to purge all data? [y/N] Cancelled
```

### See also

`tycswap remove`, `tycswap app`.

---

## tycswap migrate

### Synopsis

```
tycswap migrate [--dry-run] [--json]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--dry-run` | flag | off | Report what would be copied; write nothing. |
| `--json` | flag | off | Emit the report (or the error envelope) as one JSON document on stdout. |
| `-h`, `--help` | flag | off | Print the usage line. |

### Description

Copies the store tycswap was forked from into tycswap's own store, once. The
old store is the first of these that exists and holds data:

| Platform | Old store |
|----------|-----------|
| Linux / WSL | `$XDG_DATA_HOME/claude-swap/` when `XDG_DATA_HOME` is set (absolute), else `~/.local/share/claude-swap/`; then `~/.claude-swap-backup/` |
| macOS, Windows | `~/.claude-swap-backup/` |

The copy runs when tycswap's store is absent or empty (nothing but lock files,
`cache/`, `tycswap.log*`, `.migrations.json`, or a `codex/` holding only the
same), or when it holds part of this same copy. Before anything is written,
every other path in the new store must be one the copy writes, of the same
kind, a file byte for byte the old store's (after the renames below) and a
symlink with the same target; anything else refuses the run and changes
nothing: a path that is not from the old store is `the tycswap store is not
empty: <store> holds <path>, which is not part of a copy of the old store …`,
a path with other content is `the tycswap store differs from the old store:
<path> already exists in <store> with other content than the old store's …`. It holds the new
store's `.lock` while it copies. Directories are created 0700 and files written
0600 by temp file and rename; symlinks (a session profile's links into
`~/.claude`) are copied as links, never followed; lock files are skipped.
`claude-swap.log*` is copied as `tycswap.log*` and `.cswap-*` marker files as
`.tycswap-*`; every other name and the layout are unchanged. On macOS the
Keychain items are copied to the new service names: per-account backups
(`claude-swap` → `tycswap`, including the `.prev` generation and the
`account-None` alias), Codex snapshots (`claude-swap-codex` → `tycswap-codex`),
and each session profile's `Claude Code-credentials-<hash>` entry, whose hash
follows the profile's new path. An item too large for the `security` command's
stdin line (over about 2 KB; the old tool stored such items on the command
line) is written to the file tycswap reads for it instead, mode 0600: a
per-account backup to `credentials/.creds-<n>-<email>.enc` (its `.prev`
generation to `.enc.prev`), a Codex snapshot to `codex/credentials/<key>.json`,
a session profile's credential to `sessions/<n>-<email>/.credentials.json`
(replacing the profile's seed copy, since a profile serves the Keychain value
first; a backup or snapshot whose file the old store already has is left to
that file, which is served first, and the item is not copied). The report
lists such an item as `Keychain <service> / <account> -> file <path> (too
large for the Keychain)`, and in `--json` its `keychain` entry carries `file`.

The old store and the old Keychain items are only read: `migrate` never moves,
modifies or deletes them, because another tool may still use them. Remove them
yourself once nothing does. A copy interrupted part-way is resumed by running
`migrate` again: it copies what is missing, verifies byte for byte what is
already there (reported as `<n> path(s) already copied, verified byte for
byte`, and in `--json` as `resumed` and `verified`), removes a temp file the
interrupted run left, and keeps the log, cache and migrations ledger the new
store wrote since. Keychain items already copied are verified the same way;
one with other content is a conflict. A rerun after a complete copy is a
no-op. If a command changed the new store in between (for example
`sequence.json`), the rerun refuses as above; move the file aside or remove the
store (`tycswap purge`) and run `migrate` again.

Until the copy is made, every other command prints one line on stderr while
tycswap's store is empty and an old store exists (not in `--json` mode):

```
a claude-swap store exists at <path>; `tycswap migrate` copies it once
```

### Files

Reads the old store; writes `<backup_root>/` (see FILES). macOS: reads the
`claude-swap`, `claude-swap-codex` and old session-profile Keychain services;
writes `tycswap`, `tycswap-codex` and the new session-profile services.

### Exit status

`0` on a completed copy or dry run; `1` when there is no old store, the
tycswap store is not empty, or the copy fails; `2` on a usage error.

### Output

Human: the source and destination, the directory/file/symlink counts, one line
per top-level entry, every renamed entry, every Keychain item, and a closing
note. `--json`:

```json
{
  "schemaVersion": 1,
  "from": "/home/me/.local/share/claude-swap",
  "to": "/home/me/.local/share/tycswap",
  "dryRun": false,
  "dirs": 6,
  "files": 14,
  "symlinks": 3,
  "entries": [{"from": "claude-swap.log", "to": "tycswap.log", "kind": "file"}],
  "skipped": [".lock"],
  "keychain": [{"fromService": "claude-swap", "toService": "tycswap", "account": "account-1-alice@example.com"}]
}
```

### Errors

| Condition | Exit |
|-----------|------|
| `No old store to copy (looked in <paths>).` (`MigrationError`) | 1 |
| `the tycswap store is not empty: <path> already holds data; migrate copies only into an empty store, and never merges` (`MigrationError`) | 1 |
| `Copy from <old> to <new> failed: <cause>` (`MigrationError`) | 1 |
| `unrecognized arguments: <tok>` | 2 |

### Example

```
$ tycswap migrate --dry-run
Would copy /home/me/.local/share/claude-swap
  to /home/me/.local/share/tycswap
  6 directories, 14 files, 3 symlinks
  cache/ (2 files)
  configs/ (4 files)
  credentials/ (4 files)
  sequence.json
  sessions/ (1 files)
  tycswap.log
  renamed claude-swap.log -> tycswap.log
Dry run: nothing was written.
```

### See also

`tycswap purge`; FILES.

---

## tycswap codex

### Synopsis

```text
tycswap codex [--debug] <verb> [args]
tycswap codex -h | --help
tycswap codex <verb> -h | --help
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `-h`, `--help` | flag | off | Before the verb: prints the verb list, examples, and notes. After a verb: prints that verb's usage line. |
| `--debug` | flag | off | Accepted before or after the verb. Enables debug logging. |

A verb is required. Value flags accept both `--flag value` and `--flag=value`.
`--debug` writes debug records to `<backup_root>/tycswap.log` and to stderr
for the Codex network client, process detection, and the codex-auth import.

### Description

The `codex` namespace manages Codex (ChatGPT) accounts. It is a second provider
beside Claude: every verb below acts on Codex accounts only, and bare `tycswap
list`, `tycswap switch`, and the other top-level verbs keep acting on Claude
accounts. Codex slot numbers are a separate sequence from Claude slot numbers.

Two rules govern every verb. The live `auth.json` decides which account is
active: tycswap reads its identity and matches it to a slot, and the store's own
record of the active account is intent only. The active account is never
refreshed from its stored snapshot, because the codex CLI holds the same refresh
token and keeps the live file current; inactive accounts are refreshed from
their snapshots and a rotated token is written back before it is used.

Every verb except `import-codex-auth` first runs the one-time codex-auth import:
when tycswap holds no Codex account and `~/.codex/accounts/registry.json` exists,
its accounts are copied into tycswap's store (see `tycswap codex import-codex-auth`).
The import prints `Imported <n> Codex account(s) from <path> (the original is
left untouched).` and, when rows had no usable auth file, `Skipped <n>
account(s) with no usable auth file.` A registry whose schema is newer than 4
prints `codex-auth registry uses schema <n>, which this version of tycswap does
not understand — not importing.` and imports nothing; the verb then runs as
usual. Under `--json` these notices go to stderr, so stdout holds only the JSON
document.

**Account resolution.** A verb that names an account accepts the slot number,
the email, or the alias. The identifier is trimmed and compared
case-insensitively against all three at once; this differs from the Claude
resolution order above. An identifier that matches nothing raises `No Codex
account matches '<id>'`.

This namespace is a Go-side extension relative to the Python reference pinned in
`docs/port-spec/`; it ports claude-swap PR #252 (DESIGN Amendment A22).

### Files

Reads and writes the Codex store under `<backup_root>/codex/` (`sequence.json`,
`credentials/`, `cache/`, `.lock`) and the codex CLI's live
`$CODEX_HOME/auth.json` (`~/.codex/auth.json` when `CODEX_HOME` is unset),
written 0600 with an existing file's group and world bits dropped, inside a
`~/.codex` created 0700 when it does not exist yet. Reads
codex-auth's `~/.codex/accounts/` during the import and never writes it.
Mutations run under `<backup_root>/codex/.lock`, which is separate from the
Claude lock, so a Codex operation never blocks a Claude one. `export` and
`purge` take no store lock, like the Claude ones; `import` runs its writes
under it, as the Claude `import` does (DESIGN A22).

### Exit status

`0` on success. `1` on a handled error. `2` on a usage error (unknown verb,
unknown flag, missing or extra argument, invalid `--strategy`). `130` on
Ctrl-C. `tycswap codex login` exits with the codex CLI's status when `codex
login` fails.

### Output

Human output per verb, below. Only `list` and `status` accept `--json`; each
writes one indented JSON document to stdout carrying `schemaVersion`.

### Errors

Handled errors print a red `Error: <message>` to stderr and exit 1. Under
`--json` the error is instead the standard error envelope on stdout (see [JSON
OUTPUT CONTRACT](#json-output-contract)), with the same exit code. An invalid
alias is reported the same way. A mutation that cannot take the store lock
reports `Another tycswap process is using the Codex store; try again.`

### Example

```text
$ tycswap codex list
* 1. alice@example.com [personal]  5h 12%  7d 40%
  2. alice@example.com [Example Team] (work)  7d 3%
```

### See also

`tycswap codex list`, `tycswap codex switch`, `tycswap auto`,
[COMPATIBILITY](#compatibility).

---

## tycswap codex list

### Synopsis

```text
tycswap codex list [--json] [--skip-api] [--token-status]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--json` | flag | off | May be combined with `--token-status`. |
| `--skip-api` | flag | off | Serves cached usage only; no network. |
| `--token-status` | flag | off | Adds token diagnostics; never prints a token. |

### Description

Lists every managed Codex account in slot order with its usage summary. Usage is
served through the same cache the Claude side uses (serve TTL, cross-process
fetch leases, failure backoff, `Retry-After` handling), so two consecutive
listings cost one round of requests. Windows are classified by their declared
length, not their position in the response: a window of one day or longer is
the weekly (`7d`) window and a shorter one is the `5h` window. A plan that
reports only one window shows only that window.

Workspace names for Business, Enterprise, and Edu accounts ride along with a
usage fetch. A request is made only for a user who holds more than one stored
account, at least one of them on a workspace plan and still unnamed; a failed
request leaves stored names untouched.

`--token-status` adds one line per account: its access-token expiry, whether a
refresh is due, whether a refresh token is present, and the last refresh time.

### Files

Reads `codex/sequence.json`, the stored snapshots, `codex/cache/`, and the live
`auth.json`. Writes the usage cache, refreshed snapshots of inactive accounts,
and workspace names in `codex/sequence.json`.

### Exit status

`0` on success; `1` on a handled error; `2` on a usage error.

### Output

One line per account:

```text
<marker> <n>. <email> [<workspace|personal>][ (<alias>)][ [disabled]][  <usage>]
```

`<marker>` is `*` for the active account and a space otherwise. `<usage>` is
`5h <pct>%  7d <pct>%` for the windows the account reports, or the fetch
sentinel when there is no measurement: `api key`, `http <status>`, `network`,
`bad-response`, `MissingAuth`. An empty roster prints `No Codex accounts. Run
'tycswap codex add' or 'tycswap codex login'.`

`--token-status` adds, per account, `      token: <state>` for an account that
is not an OAuth login (`api key`, `no credentials`), otherwise
`      token: <valid|refresh due>, expires in <duration>[, NO refresh token];
last refresh <time|never>`. `<duration>` reads `6d 4h`, `3h 12m`, `12m`,
`expired`, or `unknown`.

With `--json`:

```json
{
  "schemaVersion": 1,
  "provider": "codex",
  "activeNumber": "<num>|null",
  "accounts": ["<codex-row>"],
  "tokenStatus": ["<token-status>"]
}
```

`tokenStatus` is present only with `--token-status`. Slot numbers are strings
in this payload. A `<codex-row>` holds:

| Key | Type | Meaning |
|-----|------|---------|
| `number` | string | Slot number. |
| `email` | string | Recorded email. |
| `workspace` | string | Workspace name, or `""` for a personal account. |
| `alias` | string | Alias, or `""`. |
| `active` | bool | `true` for the account the live `auth.json` holds. |
| `disabled` | bool | `true` when held out of auto-rotation. |
| `kind` | string | `oauth` or `api_key`. |
| `usage` | object \| null | The last good measurement in the `tycswap list --json` usage encoding: `fiveHour` and `sevenDay` (present when reported) and `spend` (when the account has credits). |
| `sentinel` | string \| null | Why there is no fresh measurement (values above). |
| `fetchedAt` | number \| null | When `usage` was measured, POSIX seconds. |
| `ageSeconds` | number \| null | Age of `usage`. |
| `plan` | string \| null | The plan reported with `usage`. |

A `<token-status>` object holds `number` and `state` (`oauth`, `api key`, or
`no credentials`); an `oauth` entry adds `expiresAt` (POSIX seconds or null),
`expiresInSeconds`, `refreshDue`, `hasRefreshToken`, and `lastRefresh`.

### Errors

Handled errors print `Error: <message>` to stderr, exit 1; under `--json`, the
error envelope on stdout.

### Example

```text
$ tycswap codex list
* 1. alice@example.com [personal]  5h 12%  7d 40%
  2. alice@example.com [Example Team] (work)  7d 3%
  3. bob@example.com [personal] [disabled]  http 429
```

### See also

`tycswap codex status`, `tycswap list`.

---

## tycswap codex status

### Synopsis

```text
tycswap codex status [--json]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--json` | flag | off | — |

### Description

Reports the account the codex CLI is using, read from the live `auth.json`, and
the number of managed Codex accounts. The usage lines are rendered by the same
code as `tycswap status`, so the two blocks have the same layout.

### Files

Reads the live `auth.json`, `codex/sequence.json`, and `codex/cache/`; may
refresh and write inactive accounts' snapshots and the usage cache.

### Exit status

`0` on success; `1` on a handled error.

### Output

Human output is `Status: Codex-<n> (<email> [<workspace|personal>])`, then
`  Total managed Codex accounts: <n>`, then the usage lines. When the live login
matches no managed account it is `Status: No active Codex account`.

With `--json`:

```json
{
  "schemaVersion": 1,
  "provider": "codex",
  "active": {
    "number": 1,
    "email": "<email>",
    "workspace": "<name or empty>",
    "alias": "<alias or empty>",
    "plan": "<plan>",
    "managed": true,
    "usageStatus": "<status>",
    "usage": "<object|null>"
  },
  "totalManagedAccounts": 3
}
```

`number` is an integer here, unlike the string slot numbers of `list --json`.
`usageStatus` and `usage` use the `tycswap status` encoding (`fiveHour`,
`sevenDay`, camelCase sub-keys). With no active Codex account the document is
`{"schemaVersion": 1, "provider": "codex", "active": null}`, without
`totalManagedAccounts`.

### Errors

Handled errors print `Error: <message>` to stderr, exit 1; under `--json`, the
error envelope on stdout.

### Example

```text
$ tycswap codex status --json
{
  "schemaVersion": 1,
  "provider": "codex",
  "active": null
}
```

### See also

`tycswap codex list`, `tycswap status`.

---

## tycswap codex switch

### Synopsis

```text
tycswap codex switch
tycswap codex switch <NUM|EMAIL|ALIAS>
tycswap codex switch --strategy best
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NUM\|EMAIL\|ALIAS` | positional | — | Optional. |
| `--strategy` | choice | — | Only `best`. Takes precedence over the positional. |

### Description

Bare `switch` rotates to the next rotatable account after the active one; when
no rotatable account is active it activates the first one. A rotatable account
is enabled and is not an API-key login. With an identifier it activates that
account. `--strategy best` activates the rotatable, non-active account whose
worse window (5h or weekly) is lowest, skipping accounts with no measurement.

The switch runs under the store lock end to end: it stores the live login into
the slot its own identity matches, then writes the target's snapshot to
`auth.json`. If the write fails, the previous `auth.json` is put back. After the
switch tycswap looks for running `codex` or `codext` processes by executable name.
Naming the account that is already live stores the live login and writes
nothing, so a refresh token rotated by codex since the last capture is kept.

### Files

Reads and writes the live `auth.json`, the stored snapshots, and
`codex/sequence.json`, under `codex/.lock`.

### Exit status

`0` on success; `1` on a handled error; `2` on a usage error.

### Output

`Switched to Codex account <n>: <email>`. When codex processes are running, a
second line follows: `codex is running (pid <pid>[, <pid>...]) — restart it for
the new account to take effect.` A running session keeps its old account until
it is restarted. When the named account is already live the only line is
`Codex account <n> is already active: <email>`, and no restart warning follows.

### Errors

| Message (exit 1) | Condition |
|------------------|-----------|
| `No Codex account matches '<id>'` | The identifier resolves to nothing. |
| `Codex account <n> has no stored credentials` | The target has no snapshot. |
| `Failed to activate Codex account: <err>` | Writing `auth.json` failed; the previous file was restored. |
| `No rotatable Codex accounts` | Bare `switch` with no enabled OAuth account. |
| `Only one rotatable Codex account — nothing to rotate to` | Bare `switch` when the active account is the only candidate. |
| `No Codex account with a known measurement to switch to` | `--strategy best` found no measured candidate. |
| `Another tycswap process is using the Codex store; try again.` | The store lock is held. |

### Example

```text
$ tycswap codex switch work
Switched to Codex account 2: alice@example.com
codex is running (pid 4242) — restart it for the new account to take effect.
```

### See also

`tycswap codex list`, `tycswap switch`.

---

## tycswap codex add

### Synopsis

```text
tycswap codex add [--alias NAME]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--alias` | string | none | Validated like `tycswap alias`. |

### Description

Stores the account the codex CLI is logged in as: it reads the live `auth.json`,
creates or updates the slot keyed by the account's identity (user id and ChatGPT
account id), writes the snapshot, and records the account as active. An account
already stored keeps its slot; a new one takes the lowest free slot number.

### Files

Reads the live `auth.json`. Writes `codex/sequence.json` and the snapshot, under
`codex/.lock`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Added Codex account <n>: <email> [<workspace|personal>]`.

### Errors

| Message (exit 1) | Condition |
|------------------|-----------|
| `No Codex login found. Run 'tycswap codex login' (or 'codex login') first.` | No readable `auth.json`. |
| `The current Codex login carries no account id, so it cannot be told apart from another account. API-key logins are not switchable.` | The login has no ChatGPT account id. |
| `Another tycswap process is using the Codex store; try again.` | The store lock is held. |

### Example

```text
$ tycswap codex add --alias home
Added Codex account 1: alice@example.com [personal]
```

### See also

`tycswap codex login`, `tycswap add`.

---

## tycswap codex login

### Synopsis

```text
tycswap codex login [--device-auth] [--alias NAME]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `--device-auth` | flag | off | Passed to `codex login`. |
| `--alias` | string | none | As for `tycswap codex add`. |

### Description

Runs `codex login` (with `--device-auth` when given), then stores the resulting
account as `tycswap codex add` does. Before `codex login` replaces
`~/.codex/auth.json`, the live login is written back into its slot under the
store lock (when it is a managed account), so the outgoing account's newest
rotated tokens are kept. The `codex` binary is resolved on `PATH` and
executed directly, without a shell, so a shell function named `codex` does not
add flags to the login.

### Files

As `tycswap codex add`; `codex login` itself writes the live `auth.json`.

### Exit status

`0` on success; `1` when `codex` is not on `PATH`, cannot be started, or is
killed by a signal, or on a handled error; the codex CLI's status when `codex
login` exits non-zero.

### Output

The codex CLI's own login output, then `Added Codex account <n>: <email>
[<workspace|personal>]`.

### Errors

| Message | Exit | Condition |
|---------|------|-----------|
| `The 'codex' CLI is not on PATH. Install it, or run 'tycswap codex add' after logging in another way.` | 1 | No `codex` binary. |
| `codex login did not complete.` | codex's status, or 1 | `codex login` exited non-zero, could not start, or was killed. |

Both messages are printed in red on stderr without an `Error:` prefix.

### Example

```text
$ tycswap codex login --device-auth --alias work
...
Added Codex account 2: alice@example.com [Example Team]
```

### See also

`tycswap codex add`.

---

## tycswap codex remove

### Synopsis

```text
tycswap codex remove <NUM|EMAIL|ALIAS> [-y|--yes]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NUM\|EMAIL\|ALIAS` | positional | — | Required. |
| `-y`, `--yes` | flag | off | Skips the confirmation prompt. |

### Description

Forgets an account: removes its slot and deletes its stored snapshot, including
the Keychain item on macOS. Removing the active account prints `Warning: Codex
account <n> (<email>) is currently active` first; the live `auth.json` is not
changed. Without `--yes` it prompts `Are you sure you want to permanently remove
Codex account <n> (<email>)? [y/N]`; any answer other than `y` prints
`Cancelled`.

### Files

Writes `codex/sequence.json`; deletes the snapshot.

### Exit status

`0` on success or a cancelled prompt; `1` on a handled error.

### Output

`Removed Codex account <n>`, naming the resolved slot number, printed only when
the account was removed. A declined prompt prints `Cancelled` and nothing else.

### Errors

`No Codex account matches '<id>'`, exit 1. `Another tycswap process is using the Codex store; try again.`, exit 1, when the Codex store lock is held for 10 s (a Codex switch or a token refresh, in this or another process; DESIGN A48).

### Example

```text
$ tycswap codex remove 3 --yes
Removed Codex account 3
```

### See also

`tycswap codex disable`, `tycswap codex purge`.

---

## tycswap codex alias

### Synopsis

```text
tycswap codex alias <NUM|EMAIL> [NAME]
tycswap codex alias <NUM|EMAIL> --unset
```

The account may also be named by its current alias.

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NAME` | positional | empty | Validated like `tycswap alias`. |
| `--unset` | flag | off | Clears the alias. |

### Description

Sets an account's alias. `--unset`, or omitting `NAME`, clears it. There is no
listing form; `tycswap codex list` shows aliases.

### Files

Writes `codex/sequence.json`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Codex account <n> is now '<alias>'`, or `Cleared alias for Codex account <n>`.

### Errors

`No Codex account matches '<id>'` or the alias validation message, exit 1.

### Example

```text
$ tycswap codex alias 2 work
Codex account 2 is now 'work'
$ tycswap codex alias 2 --unset
Cleared alias for Codex account 2
```

### See also

`tycswap alias`.

---

## tycswap codex disable

### Synopsis

```text
tycswap codex disable <NUM|EMAIL|ALIAS>
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NUM\|EMAIL\|ALIAS` | positional | — | Required. |

### Description

Holds an account out of rotation: bare `tycswap codex switch`, `--strategy best`,
and the Codex side of `tycswap auto` skip it. It stays switchable by name.

### Files

Writes `codex/sequence.json`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Codex account <n> disabled`, naming the resolved slot number.

### Errors

`No Codex account matches '<id>'`, exit 1. `Another tycswap process is using the Codex store; try again.`, exit 1, when the Codex store lock is held for 10 s (a Codex switch or a token refresh, in this or another process; DESIGN A48).

### Example

```text
$ tycswap codex disable work
Codex account 2 disabled
```

### See also

`tycswap codex enable`.

---

## tycswap codex enable

### Synopsis

```text
tycswap codex enable <NUM|EMAIL|ALIAS>
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `NUM\|EMAIL\|ALIAS` | positional | — | Required. |

### Description

Returns a disabled account to rotation.

### Files

Writes `codex/sequence.json`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Codex account <n> enabled`, naming the resolved slot number.

### Errors

`No Codex account matches '<id>'`, exit 1. `Another tycswap process is using the Codex store; try again.`, exit 1, when the Codex store lock is held for 10 s (a Codex switch or a token refresh, in this or another process; DESIGN A48).

### Example

```text
$ tycswap codex enable 2
Codex account 2 enabled
```

### See also

`tycswap codex disable`.

---

## tycswap codex swap

### Synopsis

```text
tycswap codex swap <A> <B>
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `A`, `B` | positional | — | Each a slot number, email, or alias. |

### Description

Exchanges two accounts' slot numbers. Only `codex/sequence.json` changes:
snapshots are keyed by account identity, so renumbering never moves a secret.

### Files

Writes `codex/sequence.json` under `codex/.lock`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Swapped Codex slots <a> and <b>`.

### Errors

| Message (exit 1) | Condition |
|------------------|-----------|
| `Cannot swap an account with itself` | Both arguments name one account. |
| `No Codex account matches '<id>'` | An argument resolves to nothing. |
| `Another tycswap process is using the Codex store; try again.` | The store lock is held. |

### Example

```text
$ tycswap codex swap 1 2
Swapped Codex slots 1 and 2
```

### See also

`tycswap codex move`, `tycswap swap`.

---

## tycswap codex move

### Synopsis

```text
tycswap codex move <NUM|EMAIL|ALIAS> <SLOT>
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `SLOT` | positional | — | A positive integer. |

### Description

Assigns an account to a slot number. When the slot is taken, its occupant moves
to the account's old number. Only `codex/sequence.json` changes.

### Files

Writes `codex/sequence.json` under `codex/.lock`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Moved Codex account <from> to slot <to>`, with ` (swapped with its occupant)`
appended when the slot was taken, or `Codex account is already in slot <n>`.

### Errors

| Message (exit 1) | Condition |
|------------------|-----------|
| `'<slot>' is not a valid slot number` | `SLOT` is not a positive integer. |
| `No Codex account matches '<id>'` | The account resolves to nothing. |
| `Another tycswap process is using the Codex store; try again.` | The store lock is held. |

### Example

```text
$ tycswap codex move 3 1
Moved Codex account 3 to slot 1 (swapped with its occupant)
```

### See also

`tycswap codex swap`, `tycswap move`.

---

## tycswap codex export

### Synopsis

```text
tycswap codex export <PATH> [--account NUM|EMAIL]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `PATH` | positional | — | `-` writes to stdout. |
| `--account` | string | all accounts | Limits the export to one account. |

### Description

Writes Codex accounts, with their live OAuth tokens, to a JSON file. An export
that cannot log in is not a backup, so the file is as sensitive as the stored
credentials: it is created with mode 0600 before any token is written (an
existing file is narrowed to 0600 before it is overwritten), and it carries a
`warning` field saying so. Accounts without a stored snapshot are
left out. The format is separate from the Claude `.tycswap` format, and a
`provider` field lets an import refuse a file from the other provider.

### Files

Reads `codex/sequence.json` and the snapshots. Writes `PATH`, creating parent
directories. Takes no store lock.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Exported <n> Codex account(s) to <path>`; nothing else when `PATH` is `-`. The
file:

```json
{
  "version": 1,
  "provider": "codex",
  "warning": "This file contains live OAuth tokens for the accounts below. Anyone who can read it can use those accounts. Keep it private and delete it once imported.",
  "accounts": [
    {
      "accountKey": "<user id>::<account id>",
      "email": "<email>",
      "plan": "<plan>",
      "workspaceName": "<name>",
      "alias": "<alias>",
      "disabled": false,
      "authMode": "chatgpt",
      "auth": {}
    }
  ]
}
```

`auth` is the account's `auth.json` payload.

### Errors

| Message (exit 1) | Condition |
|------------------|-----------|
| `No Codex accounts to export` | The roster, or the `--account` selection, is empty. |
| `No Codex accounts with stored credentials to export` | No selected account has a snapshot. |
| `No Codex account matches '<id>'` | `--account` resolves to nothing. |

### Example

```text
$ tycswap codex export ~/codex.json
Exported 2 Codex account(s) to ~/codex.json
```

### See also

`tycswap codex import`, `tycswap export`.

---

## tycswap codex import

### Synopsis

```text
tycswap codex import <PATH> [--force]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `PATH` | positional | — | `-` reads from stdin. |
| `--force` | flag | off | Overwrites accounts already stored. |

### Description

Reads a `tycswap codex export` file into the store. Accounts are matched by
`accountKey`; an account already stored is skipped unless `--force` is given.
Rows without an `accountKey` or an `auth` object are skipped, and so is a row
whose `auth` payload carries an identity that is not the row's `accountKey`
(a payload with no decodable identity, such as an API-key login, is taken as
labelled). An `alias` goes through the same rule as `tycswap codex alias`; an
alias that rule rejects is dropped, the row is still imported. Before anything
is written every importable row is checked, and one bad row refuses the whole
file: a non-empty `email` must be one a file name can carry (the rule `add`
applies: one `@`, at most 254 bytes, no whitespace, control character, `/`,
`\` or `< > : " | ? *`), an
`alias` may hold no control character and at most 64 bytes, and `accountKey`
no control character. `plan` and `workspaceName` are stored without control
characters. A file whose
`provider` is present and not `codex`, or whose `version` is newer than 1, is
refused whole, as is a document larger than 8 MiB. Import does not change the
live `auth.json`.

### Files

Reads `PATH`. Writes `codex/sequence.json` and the snapshots under
`codex/.lock`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Imported <n> Codex account(s)`.

### Errors

| Message (exit 1) | Condition |
|------------------|-----------|
| `Cannot read <path>: <err>` | The file cannot be read. |
| `<path> is not valid JSON: <err>` | The file does not parse. |
| `<path> is not a tycswap export` | The document is not a JSON object. |
| `<path> is a '<provider>' export, not a Codex one` | `provider` names another provider. |
| `<path> uses export version <v>, newer than this tycswap understands` | `version` is above 1. |
| `<path> contains no accounts` | `accounts` is missing or empty. |
| `<path> is larger than 8 MiB; refusing to import it` | The document exceeds the import size limit. |
| `invalid email in imported account: "<email>"` | A row's email is one a file name cannot carry. |
| `invalid alias for <key>: …` | A row's alias holds a control character or exceeds 64 bytes. |
| `invalid accountKey in imported account: …` | A row's accountKey holds a control character. |

### Example

```text
$ tycswap codex import ~/codex.json
Imported 2 Codex account(s)
```

### See also

`tycswap codex export`, `tycswap import`.

---

## tycswap codex purge

### Synopsis

```text
tycswap codex purge [-y|--yes]
```

### Options

| Option | Type | Default | Constraints |
|--------|------|---------|-------------|
| `-y`, `--yes` | flag | off | Skips the confirmation prompt. |

### Description

Deletes every Codex snapshot tycswap holds, including the Keychain items on macOS,
then removes `<backup_root>/codex/`. The codex CLI's own login in `~/.codex` is
left alone. Without `--yes` it prompts; any answer other than `y` prints
`Cancelled`. `tycswap purge` removes the Codex store with the rest of the backup
root.

### Files

Removes `<backup_root>/codex/` and the Keychain items under service
`tycswap-codex`. Takes no store lock.

### Exit status

`0` on success, a cancelled prompt, or nothing to remove; `1` on a handled
error.

### Output

`No tycswap Codex data to remove.` when there is none. Otherwise the prompt
`Remove <n> managed Codex account(s) and all tycswap Codex data? Your ~/.codex
login is left alone. [y/N]`, then `Removed <n> Codex account(s) and <path>`.

### Errors

| Message (exit 1) | Condition |
|------------------|-----------|
| `refusing to purge: the Codex store root is empty` | The store root resolves to an empty path. |
| `refusing to purge <root>: it contains the codex login at <CODEX_HOME>` | The store root, with symlinks resolved on both sides, is `CODEX_HOME` or contains it, so the removal could reach the live login. A root or home that cannot be resolved is refused the same way. |

### Example

```text
$ tycswap codex purge --yes
Removed 2 Codex account(s) and ~/.local/share/tycswap/codex
```

### See also

`tycswap codex remove`, `tycswap purge`.

---

## tycswap codex import-codex-auth

### Synopsis

```text
tycswap codex import-codex-auth
```

### Description

Re-runs the codex-auth import by hand, whether or not tycswap already holds Codex
accounts. It reads `~/.codex/accounts/registry.json` (schema 2, 3, or 4) and the
matching `<key>.auth.json` snapshots beside it, and upserts each account into
tycswap's store with its email, plan, workspace name, and alias. Plan names from
a schema below 4 are normalized to schema 4 names; schema 4 plans are taken as
they are, and a plan that is not a string becomes empty. Schema 2 rows carry no account key and
are skipped. A row whose auth file is missing or unreadable is skipped, and so
is a row whose auth file carries an identity that is not the row's account key.
An alias goes through the same rule as `tycswap codex alias`; one that rule
rejects is dropped and the row is still imported. The registry's active account
becomes tycswap's recorded active account when it is stored. `~/.codex/accounts/`
is never written. A registry with a schema newer than 4 imports nothing.

### Files

Reads `~/.codex/accounts/`. Writes `codex/sequence.json` and the snapshots
under `codex/.lock`.

### Exit status

`0` on success; `1` on a handled error.

### Output

`Imported <n>, skipped <m>.` A registry whose schema is newer than 4 first
prints the unsupported-schema warning (see `tycswap codex`), then `Imported 0,
skipped 0.`

### Errors

Handled errors print `Error: <message>` to stderr, exit 1.

### Example

```text
$ tycswap codex import-codex-auth
Imported 2, skipped 0.
```

### See also

`tycswap codex`, `tycswap codex import`.

---

## tycswap help

### Synopsis

```
tycswap help
tycswap -h | --help
```

### Description

Prints the usage line, the command list, the visible options, and the flag
examples. `-h` / `--help` after any subcommand prints that subcommand's usage
line instead.

### Files

None. `tycswap help` touches no files.

### Exit status

`0`.

### Output

The full help text (usage line, `Commands:` block, `options:` block, examples,
and the legacy-spelling note).

### Errors

None. `tycswap help` cannot fail.

### Example

```
$ tycswap help
usage: tycswap <command> [args] [options]

Multi-Account Switcher for Claude Code

Commands:
  tycswap                            open the interactive action menu
  tycswap help                       show this help
  tycswap list                       list managed accounts
  ...
Aliases: ls=list  rm=remove  update=upgrade
  ...
```

### See also

`tycswap --version`.

---

# Global reference

## ENVIRONMENT

tycswap reads the following environment variables.

| Variable | Effect |
|----------|--------|
| `TYCSWAP_PLACEMENT_BROKER` | Absolute path to a trusted question broker. With `--ask` it accepts a JSON question, options and optional context on stdin and returns a confirmed JSON answer on stdout. An unattended Mythos start can ask the operator to use an eligible account outside its allocation for this placement. Each start owns its own question. The question names the account by alias or email, and its inbox context identifies the session or requesting process. An explicit “Use this time” answer lets tycswap check the identity, known shared and model quota limits, and allocation again before launch. A missing broker, cancellation or expiry ends this invocation. |
| `CLAUDE_CONFIG_DIR` | Overrides the Claude Code config home: the global config is `<dir>/.claude.json` and credentials are `<dir>/.credentials.json`. `tycswap start` skips startup selection and passes any set value unchanged, even empty. For every other command the effect depends on the value: a former session profile — a value inside `<backup_root>/sessions/`, as `tycswap env` set it before its removal — is ignored, and the command operates on the default login and prints `CLAUDE_CONFIG_DIR names a retired tycswap profile; operating on the default login. Unset it so plain claude stops using that profile: unset CLAUDE_CONFIG_DIR (fish: set -e CLAUDE_CONFIG_DIR; PowerShell: Remove-Item Env:CLAUDE_CONFIG_DIR).` to stderr (where `TYCSWAP_DEFAULT_PROFILE_DIR` names a custom default it is restored, and the notice says to set `CLAUDE_CONFIG_DIR` back to it); a custom value outside `<backup_root>/sessions/` is honored. |
| `XDG_DATA_HOME` | On Linux/WSL, selects the backup-root parent: `<XDG_DATA_HOME>/tycswap` (and, for `tycswap migrate`, the old store `<XDG_DATA_HOME>/claude-swap`). Ignored when unset, empty, or non-absolute; a leading `~` is expanded. |
| `HOME` | The user's home directory; the base for `~/.claude.json`, `~/.claude/`, `~/.local/share`, `~/.tycswap`, the old `~/.claude-swap-backup` (read only by `tycswap migrate`), and `~/go/bin`. |
| `WSL_DISTRO_NAME` | When non-empty, the platform is detected as WSL (which uses the Linux/WSL backup-root layout). |
| `CONTAINER`, `container` | When either is non-empty, the root-user guard is bypassed (running as root is permitted in a container). |
| `NO_COLOR` | When present (even empty), disables ANSI color. Highest color precedence. |
| `FORCE_COLOR` | When present, forces color on (unless `NO_COLOR` is also present). |
| `TERM` | `TERM=dumb` disables color on a TTY. |
| `TYCSWAP_REMOTE_TOKEN_FILE` | `tycswap app --remote`: the token file when `--token-file` is not given. |
| `XDG_CONFIG_HOME` | On Linux, where `tycswap app --autostart on` writes its `autostart/` entry (default `~/.config`). |
| `CODEX_HOME` | The codex CLI's home, resolved as the codex CLI resolves it: the live login is `<CODEX_HOME>/auth.json` and codex-auth's registry `<CODEX_HOME>/accounts/registry.json`. Defaults to `~/.codex`. |
| `GOBIN`, `GOPATH` | Consulted by `tycswap upgrade` and the passive update notice to detect a `go install` layout: a binary in `$GOBIN` (checked first, when set), `$GOPATH/bin` or `$HOME/go/bin`. |
| `HTTPS_PROXY`, `HTTP_PROXY` (and lowercase) | The proxy for OAuth, usage, Codex and update requests, as Go reads them. When neither is set, the system's proxy is used instead: `scutil --proxy` on macOS, the user's Internet Settings on Windows (a PAC script is not evaluated). Loopback is never proxied. |
| `NO_PROXY` (and `no_proxy`) | Hosts that go direct, comma-separated, as Go reads them. With the system's proxy it also accepts `<local>`, globs such as `*.example.com` and CIDR blocks, and an entry covers the host itself as well as its subdomains. |

Color precedence: `NO_COLOR` present → off; else `FORCE_COLOR` present → on;
else non-TTY → off; else `TERM=dumb` → off; else on. The result is computed once
per process and cached.

**Authentication-override variables (scrubbed).** The following make `claude`
bypass account OAuth. `tycswap add --login` scrubs them from the login's
environment, and `tycswap start` skips selection while one is set:

- `ANTHROPIC_API_KEY`
- `ANTHROPIC_AUTH_TOKEN`
- `CLAUDE_CODE_OAUTH_TOKEN`
- `CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR`
- `CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR`
- `CLAUDE_SECURESTORAGE_CONFIG_DIR` (not an override, but it moves Claude Code's credential storage, DESIGN A56)

A `CLAUDE_SECURESTORAGE_CONFIG_DIR` that names the Fable store
(`<backup root>/fable/store`, compared cleaned and, on Windows, without regard
to case) is what a Fable-store session's children inherit: a tycswap command
other than `start` unsets it for its own process before it does anything, so
it acts on the default login under the default store's locks (DESIGN A100).
The same normalization applies to a managed independent Mythos login and,
on Linux and WSL, to the resolved target of a managed session link. A
user-supplied storage override passes through.

## FILES

The **backup root** is platform-dependent:

| Platform | Backup root | Credential store |
|----------|-------------|------------------|
| Linux / WSL | `${XDG_DATA_HOME:-~/.local/share}/tycswap/` | file-based, under the backup root |
| macOS | `~/.tycswap/` | login Keychain, service `tycswap` (Codex: `tycswap-codex`) |
| Windows | `~/.tycswap/` | file-based, under the backup root |

Only the root is tycswap's own: the layout inside it is the one claude-swap
uses, unchanged (`sequence.json`, `settings.json`, `mappings.json`,
`credentials/`, `configs/`, `cache/`, `sessions/<n>-<email>/`,
`codex/{sequence.json,registry.json,credentials/,cache/}`, `.lock`), except
that the log is `tycswap.log` and the per-profile marker files are named
`.tycswap-*`. tycswap never reads or writes the old claude-swap store
(`${XDG_DATA_HOME:-~/.local/share}/claude-swap/` or `~/.claude-swap-backup/`)
except to copy it, once, in `tycswap migrate`.

The store root must be owned by the user running tycswap and not writable by
group or other. Every command except `--help` and `--version` checks this
first (POSIX; not on Windows). A root owned by someone else is refused with
exit 1 and `Error: refusing to use the tycswap store <path>: it is owned by
uid <n>, not by you (uid <m>) …`. A root writable by group or other is made
0700; when its mode does not change (a filesystem without POSIX modes, such
as a Windows drive under WSL, reports 0777 for your own directories), the
command runs and stderr carries one line: `warning: the tycswap store <path>
is writable by group or other (mode <mode>) and chmod 700 did not change
that; … otherwise run: chmod 700 '<path>'`. A missing root is created 0700, and so is every directory
tycswap creates (also a missing `~/.claude`); existing directories keep their
modes. The store lock `.lock` (and `codex/.lock`) is opened without following
a symlink and without truncation, created 0600. A stale Claude Code
credential or config lock directory is broken by renaming it aside and
re-checking its age before it is removed, so two waiters cannot both take it.
A lock counts as stale after Claude Code's own staleness for it: 60 s for the
credential-refresh lock, 15 s for the storage-write lock a switch also holds
(`.storage-write.lock` under `CLAUDE_SECURESTORAGE_CONFIG_DIR`, else the config
home; the credential-refresh lock is that directory plus `.lock`), 10 s for the
config lock. Ctrl-C releases every one the process holds.

Inside the backup root:

| Path | Contents |
|------|----------|
| `sequence.json` | The account registry: `activeAccountNumber`, `lastUpdated`, the `sequence` array of slot numbers, and an `accounts` map keyed by slot (`email`, `uuid`, `organizationUuid`, `organizationName`, `added`, and optional `alias`, `startLogin: true`, `mythos` (a boolean, the operator's explicit word, DESIGN A106, A136), `plan` (the plan name Claude Code recorded for the login, written by `add` and refreshed by a switch, DESIGN A79), `kind: "api_key"`, `disabled: true`, and with `kind: "api_key"` a `baseUrl`, the endpoint the key is for). |
| `settings.json` | Settings (see SETTINGS). |
| `claude-settings.prev.json` | Present while an API-key account with a base URL is active (DESIGN A46): what the three keys of Claude Code's `settings.json` the switch owns, `env.ANTHROPIC_BASE_URL` and `env.ANTHROPIC_AUTH_TOKEN` (written) and `env.ANTHROPIC_API_KEY` (removed), held before (`{"version": 1, "settingsPath", "keys": {"<key>": {"present", "value"?}}}`, including whether `env` existed), mode 0600. A switch onto any other account restores them from it and removes it; one that is not a complete record (version 1, an entry for `env` and each key, nothing after it) is corrupt and stops the switch. `tycswap purge` deletes it and says so first. |
| `mappings.json` | Directory→account mappings of the removed `tycswap map`; no longer read (DESIGN A92). |
| `autoswitch_state.json` | `tycswap auto` cooldown, quarantine, failover-count, idle-hold and model-name-check state, and `tycswap start`'s start holds (`startHolds`, token → expiry, DESIGN A105), guarded by `.autoswitch_state.lock`. |
| `configs/` | Per-account config snapshots, `.claude-config-<n>-<email>.json`. `<email>` is the account's email as `add` accepts it (one `@`, at most 254 bytes, no whitespace, control character, `/`, `\` or `< > : " | ? *`), so the name is a single path component. |
| `credentials/` | Per-account credential files, `.creds-<n>-<email>.enc` and the retained previous generation `.creds-<n>-<email>.enc.prev` (file backend; `<email>` as for `configs/`). macOS stores these in the Keychain instead, except a credential too large to reach the `security` command over stdin (a command line over 4032 bytes, so a credential over about 2 KB, for example one carrying many `mcpOAuth` tokens), which stays in this file (mode 0600) rather than on a command line. The live Claude Code credential falls back to `.credentials.json` the same way. |
| `sessions/` | Former per-account profiles of the removed `tycswap run` / `tycswap env`, `<n>-<email>` (the `@` in the email replaced by `_`); kept for their history (DESIGN A92). |
| `.session-record-warnings/` | One warning marker per damaged session ID, so repeated commands can skip that record and continue processing its healthy siblings. |
| `links/` | Linux and WSL session links to credential directories. Each linked process has its own entry, retired by the tick after exit (DESIGN A109). |
| `default_models.json` | Per-session model family, observation time, store and optional link binding (DESIGN A76, A100, A109). Ended ordinary records expire after a day. An independent Mythos identity remains available for resume. |
| `observe_state.json` | The time of the last near-bar observation that ran a tick, for the 15-second slot (DESIGN A75). |
| `groups/` | What retired session groups left (DESIGN A78): `claims.json` (also the former `run` profiles' claims, and under `held` each refused profile release as `{"<n>": {"reason", "digest"}}`, the digest being the SHA-256 of the account-only profile login it was refused for; absent when none, DESIGN A92), and per group a `profile/` directory kept for its history, plus `retired.json` once the group is retired. |
| `recovery/` | `state.json` and `state.json.lock` of the removed handover after a limit (DESIGN A95); no longer read or written, and not deleted. |
| `cache/usage.json` | Cached usage measurements. |
| `cache/cvp.json` | Each account's last model catalog answer by identity digest (`{"schemaVersion": 1, "accounts": {<digest>: {status, tier?, models?, checkedAt, reason?, failedAt?, failure?}}}`, DESIGN A136), written under `cache/cvp.lock`; `cache/cvp-check.lock` lets one check run at a time on the box. |
| `live_lineage.json` | The chain record of the default login's live credential (DESIGN A68): `{"schemaVersion": 1, "fingerprint": "<sha256>", "slot": "<n>", "identity": {"uuid", "email", "orgUuid"}, "seenAt": <epoch-seconds>}`, mode 0600. Written without a lock (last writer wins) when the profile endpoint names the slot of the default login's live credential, and only when the record changes; a dry run or a store-only read never writes it, and a group scope's own login never reads or writes it. A derived cache: a missing or malformed file reads as absent, and a record whose slot the roster no longer maps to its identity is ignored. |
| `credentials-fable/` | The accounts' Fable logins (DESIGN A100): `.creds-<n>-<email>.enc` and `.enc.prev`, the format of `credentials/`, always files, mode 0600; the Fable store's unclaimed stash. Absent until the first Fable login. |
| `fable/` | The Fable store's scope (DESIGN A100), absent until the first Fable login: `autoswitch_state.json` (+ `.autoswitch_state.lock`), its engine state, hold and `tycswap start`'s start holds, the root file's schema; `live_lineage.json`, its chain record, the root record's schema; `store/`, the Fable store itself, whose `.credentials.json` (0600) holds the live Fable login and the store's own `mcpOAuth`/`mcpOAuthClientConfig`, beside Claude Code's `store/.storage-write.lock/` and `store.lock/`. |
| `statusline.json` | Label and quota per account for Claude Code status lines (see STATUS LINE STATE). Derived: never copied by `tycswap migrate`. |
| `.statusline.lock` | Held while `statusline.json` is rebuilt. No data. |
| `cache/update_check.json` | Last passive update-check result (`{"timestamp": <epoch-seconds>, "data": <latest-version>}`). |
| `tycswap.log` | Rotating log file, 1 MB per file, 3 backups (`tycswap.log.1`, `.2`, `.3`). `tycswap migrate` copies an old `claude-swap.log*` under this name. |
| `codex/sequence.json` | The Codex slot registry: `accounts` keyed by slot (`account_key`, `email`, `plan`, `workspaceName`, `alias`, `added`, `disabled`, `authMode`), `activeAccountKey`, `lastUpdated`. No secrets. |
| `codex/credentials/` | Per-account Codex `auth.json` snapshots, `<file key>.json`, mode 0600, keyed by account identity. macOS stores these in the Keychain under service `tycswap-codex` instead, except a snapshot too large to reach the `security` command over stdin, which stays in this file (mode 0600) rather than on a command line; reads and deletes cover both places. |
| `codex/cache/` | The Codex usage cache (the same usage table format as `cache/usage.json`). |
| `codex/.lock` | The Codex store's lock, separate from the Claude lock. |
| `ui_prefs.json` | The dashboard's folded cards (`{"version": 1, "folded": {…}}`). An `autoSwitch` key an older `tycswap app` left there seeds `autoswitch.enabled` once and is removed (DESIGN A83). |
| `app.lock`, `remote.lock` | Held by `tycswap app` and by `tycswap app --remote` while they run; `tycswap purge` refuses while `app.lock` is held. |
| `remote.token` | The running `tycswap app`'s token for a remote tray, 0600, removed when it stops. |
| `app.log` | The output of `tycswap app` started in the background (on macOS `~/Library/Logs/tycswap.log`), rotated to `app.log.1` past 5 MiB. |
| `.settings.lock` | Held while `settings.json` is read, changed and written back, so concurrent commands cannot lose an update. No data; skipped by `tycswap migrate`, as is the `.mappings.lock` older versions left. |

Claude Code's own files that tycswap reads and writes:

| Path | Role |
|------|------|
| `~/.claude.json` (or `<CLAUDE_CONFIG_DIR>/.claude.json`, or the legacy `<config_home>/.config.json` when present) | The global config; the active `oauthAccount` lives here. |
| `~/.claude/.credentials.json` (file backend) | The active OAuth credentials, and the seat's MCP server logins and client secrets (`mcpOAuth`, `mcpOAuthClientConfig`), which it holds alone on an API-key seat. |
| `~/.claude/settings.json` (or `<CLAUDE_CONFIG_DIR>/settings.json`) | Claude Code's own settings. While an API-key account with a base URL is active, tycswap writes two keys there, `env.ANTHROPIC_BASE_URL` and `env.ANTHROPIC_AUTH_TOKEN`, and removes `env.ANTHROPIC_API_KEY`; it puts back what the three held when it is not. Every other key is left as it is; the file is written atomically and keeps its mode (a new one is 0600); one that is not a JSON object, or is a symbolic link (a dotfile manager's), is never rewritten: the switch onto such an account is refused instead. The dashboard reads it for the auth-overrides notice, which leaves the two written keys out while the record says they are tycswap's and their account is the active one. |

The codex CLI's files that tycswap reads and writes:

| Path | Role |
|------|------|
| `~/.codex/auth.json` (or `<CODEX_HOME>/auth.json`) | The live Codex login; it decides which Codex account is active. `tycswap codex switch` rewrites it. |
| `~/.codex/accounts/` | codex-auth's registry and snapshots; read during the import, never written. |

## STATUS LINE STATE

`<backup root>/statusline.json` lets a Claude Code status line show the live
account's label and quota without running tycswap (DESIGN A54). It is rebuilt
whole, atomically and mode 0600 (not on Windows), after every `sequence.json`
write (switches included) and every usage merge or poll-plan change, and when
a login's account changes without either: a Fable store switch or emptying, a
login the profile endpoint re-attributes (its chain record written), and a
Mythos sign-in (DESIGN A113). A failure to write it is logged and never fails
the operation.

```json
{"schemaVersion": 1, "producer": "tycswap", "producerVersion": "0.7.8", "writtenAt": 1784278800,
 "accounts": {"a@x.com|org-b": {"slot": 2, "label": "team",
   "usage": {"fetchedAt": 1784278700, "pollIntervalS": 180,
             "fiveHour": {"pct": 6, "resetsAt": 1784291400},
             "sevenDay": {"pct": 88, "resetsAt": 1784505600},
             "scoped": [{"name": "Fable", "pct": 12, "resetsAt": 1784448000}]}}},
 "logins": {"/home/u/.claude": "a@x.com|org-b"}}
```

- **Key.** `<emailAddress>|<organizationUuid>`, a null organization as `""`.
  Find the session's key in `logins` (below), else from the session's
  `${CLAUDE_CONFIG_DIR:-$HOME}/.claude.json` `oauthAccount`, which every
  session on the box rewrites with its own. API-key accounts are found under
  `<email>|`.
- **Logins** (DESIGN A113). Present on Linux and WSL while some login's
  account is known. Each key is the physical directory of a login a session
  link can point at, symlinks resolved: the default login
  (`$HOME/.claude`), the Fable store (`<backup root>/fable/store`) and each
  independent Mythos login (`<backup root>/mythos/accounts/<digest>`). Each
  value is the `accounts` key of the account whose credential that login
  holds now, resolved from the credential (a backup or the chain record
  holding it) or, for a Mythos login, from the one account its directory is
  named for; never from `~/.claude.json`. A login whose account is not known
  is absent, and a value is always a key of `accounts`. A status line
  resolves `CLAUDE_SECURESTORAGE_CONFIG_DIR`, else
  `${CLAUDE_CONFIG_DIR:-$HOME/.claude}`, to its physical directory (`cd -P --
  "$dir" && pwd -P`), looks that up in `logins`, and falls back to
  `oauthAccount` in `.claude.json` when it is absent.
- **Accounts.** One per identity (the lower slot on a duplicate). `label` is
  the alias, else the organization name, else the email, control characters
  stripped; Claude.ai's placeholder "<email>'s Organization" counts as no
  organization name (DESIGN A79). `plan` is the plan name Claude Code
  recorded for the login, present when known. No key, token or credential is
  ever written.
- **Usage.** null until measured. Every time is an integer epoch; a window or
  `resetsAt` not reported is null. `pollIntervalS` is 600 when no poll is
  planned; treat the data as stale when `now - fetchedAt >= 2 * pollIntervalS`.
- **Compatibility.** Ignore the file when `schemaVersion` is not 1.

## LOG

`<backup_root>/tycswap.log` (FILES) records every change made by hand: after
the change succeeded, the command, screen or route that made it adds one INFO
line `<change> by <actor>` beside the change's own line.

- **Changes.** `Disabled account <id>`, `Enabled account <id>`, `Switched to
  account <n>`, `Set <key>=<value>`, `Unset <key>`, the Codex ones as `Codex
  account`, and from the dashboard `Set alias '<alias>' for account <n>` and
  `Removed alias for account <n>`; the `<id>` is the identifier the caller
  gave. A refused change, a switch onto the active account (without
  `--force`), an unset of a key that is not set and an alias change that
  changes nothing write none; a disable of an account already disabled is
  still recorded.
- **Actors.** `cli(pid=<pid>,parent=<program>)` for a command (also run from
  `tycswap menu`; `parent` only where `/proc` exists), `tui`, `tray`,
  `dashboard(cookie|bearer,<remote address>)` for the API, `start`, and
  `engine:<trigger>` for an auto-switch, on its own line after the switch
  layer's unchanged `Switched from account <from> to <to>`. The Fable
  store's switches read `Switched the Fable store to account <n> by
  <actor>`, one line per move: `engine:<trigger>` for its engine, and for a
  switch by hand the command's (`switch --store fable`, `add --login
  --lineage fable`) or the dashboard's actor. Emptying it reads
  `Emptied the Fable store by <actor>` alike, `by hand` when `remove` or
  `add --slot` empties it. Every other line of its engine starts with
  `Fable store: ` (DESIGN A102).
- **Logins made elsewhere.** Every real tick (`auto` without `--dry-run`)
  records the live slot it saw and when (`lastSeenLive`, `lastSeenAt` in
  `autoswitch_state.json`; the dashboard's *Last tick*). When the live slot
  differs from the previous tick's and no tycswap switch since then explains
  it (the engine's or `start`'s stamp, or the roster's `activeAccountNumber`
  written at or after then), it emits `live-login-changed` and logs `Live
  login changed from account <from> to <to> without a tycswap switch`, once
  per change.
- **Blocks the bars do not explain.** A real tick that ends blocked while
  the live account is over a bar, and accounts below their 5h and 7d bars
  were kept out by a counted model window or an ownership hold, emits
  `blocked-with-room` and logs the warning `Blocked on Account-<n> although
  <a>, <b> are below their 5h and 7d bars`, once per set of accounts: the
  set is kept as `lastBlockedWithRoom` in `autoswitch_state.json`, and a tick
  without such a block clears it.
- **Fable room without a Fable login.** A real Fable tick, while no account
  the Fable store can hold has room for Fable, logs the warning `Fable store:
  no Fable login has room; Account-<n> has Fable room but no Fable login:
  tycswap login <n>` (`Accounts <n>, <m> and <k> have … tycswap login` for several)
  once per set of accounts: the set is kept as
  `lastFableRoomWithoutLogin` in `fable/autoswitch_state.json`, and a tick
  with room clears it (DESIGN A112).
- **A config naming another account.** When `~/.claude.json` names one
  account and the default login's credential is another's, the resolver
  takes the credential's and logs `live config names slot <x> (…) but the
  live credential is slot <y>'s (by …); using <y>` at DEBUG, once per
  process. Sessions on the Fable store or a Mythos login write their account
  there, and the credential decides in every case (DESIGN A68, A127).
- **Stale temporary files.** Every scheduled real round (`auto --once`, on
  or off, the `auto` loop and the app's hosted loop; never a dry run or a
  status line's tick) removes the `.atomic-*.tmp` files older than an hour
  that writes killed before their rename left under `<backup_root>`,
  following no symlink inside it, and logs `Removed <n> stale temporary files` at INFO
  when it removed any (DESIGN A128).

## SETTINGS

`settings.json` holds one section, `autoswitch`, plus a `schemaVersion` (1).
Every key, with its type, range, default, and meaning:

| Key | Type | Range | Default | Meaning |
|-----|------|-------|---------|---------|
| `autoswitch.enabled` | bool | — | false | Auto-switch on or off (DESIGN A83). Every tick reads it first; false, a tick looks at no account and reports `no-switch` `disabled` (`auto --once` exits 2). Written by `tycswap auto on` / `off`, the tray's toggle and the dashboard's Auto-switch switch; `tycswap auto on --if-unset` writes it only when absent. Seeded once from an older app's remembered choice. |
| `autoswitch.fiveHourThreshold` | float (percent) | 50–100 | 85 | Switch when the **5h** window reaches this percent. The lowest bar on purpose: this window bursts (a fan-out of parallel subagents can fill it from 85 to 100 between two polls), and the margin is what lets the next poll act before it stops a task midway. |
| `autoswitch.sevenDayThreshold` | float (percent) | 50–100 | 97 | Switch when the **7d** window reaches this percent: the account's whole budget. A week creeps rather than bursts, so it can be squeezed nearly full. The TUI's `t` adjustment moves this bar for one run. A file that still carries the single `autoswitch.threshold` seeds it. |
| `autoswitch.modelThreshold` | float (percent) | 50–100 | 95 | Switch when a **per-model weekly** window reaches this percent. Weekly too, so also high. Applies to every model window session following counts (DESIGN A76, A91). |
| `autoswitch.fableReserve` | float (percent) | 0–100 | 50 | The share of an account's room in its Fable or Mythos window kept in its week for Fable and Mythos: other models fill the week only while its headroom is greater than this × (100 − window %) / 100, then the default login moves on (DESIGN A140). 0 turns the rule off. The scheduled tick reads it at every tick. |
| `autoswitch.intervalSeconds` | float (seconds) | 15–3600 | 60 | Poll interval for the `tycswap auto` loop and an engine hosted in the dashboard; `auto --once` never reads it, so the dashboard leaves it out while a scheduler owns the ticks (DESIGN A93). |
| `autoswitch.codexEnabled` | bool | — | true | Also auto-switch Codex accounts wherever auto-switch runs (`tycswap auto`, `auto --once`, the dashboard). A no-op without Codex accounts. |
| `autoswitch.codexThreshold` | float (percent) | 0–99.9 | 0 | Codex-only switch threshold; 0 = same as the weekly threshold, `autoswitch.sevenDayThreshold` (DESIGN A34). |
| `autoswitch.cooldownSeconds` | float (seconds) | 0–86400 | 300 | Minimum seconds between proactive switches; after a switch by hand, no switch at all for this long (DESIGN A94). |
| `autoswitch.hysteresisPct` | float (percent) | 0–50 | 10 | A switch target must beat the active account by at least this many percent. |
| `autoswitch.strategy` | choice | `best`, `soonest-reset` | `soonest-reset` | How auto-switch orders qualifying targets: `soonest-reset` (earliest weekly renewal) or `best` (most headroom). See below. |
| `autoswitch.unhealthyTicks` | int | 1–100 | 3 | Consecutive failed polls before an account is treated as unhealthy. |

Reads are forgiving: a missing file, a bad type, or an out-of-range value
degrades to the (clamped) default without error, and a key tycswap does not
know is ignored on read and kept by every write.
`autoswitch.includeApiKeyAccounts` is such a key since DESIGN A33 removed it:
a file that still carries it loads as if it did not, and `config set`, `get`
and `unset` refuse it as an unknown setting. `autoswitch.handoverWaitMinutes`,
removed with the handover after a limit (DESIGN A95), and `autoswitch.model`,
removed with the choice of counted models (DESIGN A97: no setting chooses
the counted model windows), are read and refused the same way, but every
write (`config set` and `unset`, the TUI's and the dashboard's Settings) drops
them from the file. `autoswitch.threshold`, the
single bar before DESIGN A34, is no key either, but it still counts: a file
that carries it seeds `autoswitch.sevenDayThreshold` (the new key wins where
both are present), `config` reports the 7d bar as set, and `config unset
autoswitch.sevenDayThreshold` removes both keys. Writes via `tycswap config set`
are strict: an out-of-range or mistyped value is rejected with a `ConfigError`.
A whole-number float is stored and shown without a fractional part
(`80.0` → `80`). The TUI's Settings screen (`c` on the dashboard; see
`tycswap tui`) and the browser dashboard's Settings tab edit the same file
through the same validation.

**`autoswitch.strategy` ordering.** The strategy governs only the order in
which already-qualifying candidates are offered to `tycswap auto`; it changes
none of the qualification gates. Known and positive headroom and quarantine
exclusion apply identically under both values and for every trigger
(`proactive`, `at-limit`, `failover`). The cooldown (except after a switch by
hand, which it holds for every trigger, DESIGN A94), the threshold-landing
check and the hysteresis check apply only under the `proactive`
trigger — an `at-limit` or `failover` tick must leave the active account
regardless, so refusing every imperfect target would strand it — and a
qualifying candidate reached by either of those two triggers may therefore
sit at or above a threshold. The landing and hysteresis checks are made on the
**window that triggered the tick**, the 5h, the 7d or a counted per-model
week, since each has a threshold of its own (DESIGN A34). On a tick the 5h
window triggered, a candidate that reports no 5h window skips both checks and
needs only to be under every one of its own bars (DESIGN A96). Whatever the
trigger, a candidate whose weekly budget is already spent (the 7d window or a
counted model window) is never a target.

- `best` orders candidates by **weekly** headroom, most remaining first;
  accounts tied on it keep sequence order. An account reporting no weekly
  window at all falls back to its binding headroom. Ranking by the binding
  figure would send work to whichever account happened to be resting its 5h
  window rather than to the one with budget to spare (DESIGN A34).
- `soonest-reset`, the setting's default, orders candidates by *renewal
  time*, in two tiers. The first tier holds every candidate under **every
  one of its own bars** — its 5h utilization below
  `autoswitch.fiveHourThreshold`, its 7d below
  `autoswitch.sevenDayThreshold`, each counted model window below
  `autoswitch.modelThreshold` — and ranks by the latest parseable
  `resets_at` among the account's weekly-scope windows: the 7-day window
  plus every counted per-model scoped window. The 5h
  window is never part of the renewal, since it is not weekly. A window
  whose `resets_at` is absent or unparseable is skipped; an account with no
  parseable weekly `resets_at` at all has an *unknown* renewal. Within this
  tier, a known renewal sorts before an unknown one; among known renewals
  the earliest sorts first; ties — an equal renewal, or two unknown renewals
  — fall back to headroom descending, then to sequence order. The second
  tier holds every candidate at or above one of its bars and ranks by
  headroom descending, as a last resort. Under `proactive` the
  threshold-landing gate above judges only the triggering window, so the
  second tier holds only candidates over a bar of a different window; under
  `at-limit` and `failover` it holds any candidate over one of its bars.
  Every first-tier candidate sorts before every second-tier candidate — a
  candidate at or above one of its bars is never preferred over one below
  all of them merely for an earlier renewal.

The default is `soonest-reset` (DESIGN A32). A settings file without the key,
or with a value outside the two choices, orders by earliest renewal; a file
that sets `best` keeps it, since loading the settings never rewrites the file.

```
$ tycswap config set autoswitch.strategy best
autoswitch.strategy = best
```

**Counted model windows** (DESIGN A76, A91, A97). A scheduled tick counts
the scoped weekly windows whose display name contains a model family the
default login's live sessions run, compared case-insensitively (a `fable`
session counts `Fable 5`; see `tycswap auto`). No setting or flag names them:
`autoswitch.model` and `--model` were removed. The `--strategy` command-line flag and the
usage-aware `switch`/`auto` strategies accept `best` and `next-available` — a
separate vocabulary from the persisted `autoswitch.strategy` setting, which
accepts `best` and `soonest-reset`.

`tycswap tui`'s auto-switch screen (above) lists every per-model weekly
window an account reports in its "Next best" candidates panel, but the
engine it starts does not follow sessions, so no such window counts toward
a row's binding percentage and rank there. An uncounted window renders muted for
visibility alone while it still has room left, so a user can watch a
model's weekly window climb; once it runs out it carries its usual severity
color, the same as any other exhausted window (above).

## EXIT STATUS

| Code | Meaning |
|------|---------|
| `0` | Success. For `switch`, includes a no-op "already active". |
| `1` | A handled domain error (a `ClaudeSwitchError`: config, switch, session, credential, lock, transfer, or migration). Also printed for guidance-only `upgrade`. |
| `2` | A usage error: an unknown flag, a bad value, a missing required argument, or an illegal flag combination (the argument-parser surface). |
| `3` | `tycswap auto --once` only: blocked — a switch was wanted but no viable target exists / all accounts exhausted. |
| `130` | Interrupted by SIGINT (Ctrl-C). `tycswap web` and `tycswap app` exit `0` instead (see [SIGNALS](#signals)). |

For `tycswap auto --once` the status is the tick outcome: `0` switched, `1` error,
`2` no action, `3` blocked. `tycswap start` on success is replaced by (or, on
Windows, waits for) the launched command and exits with its status. `tycswap
run`, `env`, `map` and `unmap` are removed and exit `2`, and so does `tycswap
recovery` (`recovery record` exits `0`). `tycswap menubar`
always exits `1` in this build.

## JSON OUTPUT CONTRACT

`--json` is accepted by `list`, `status`, `switch` (and `switch <id>`),
`config list`, and `config get`; `tycswap auto --json` emits JSONL. Every JSON
payload carries `"schemaVersion": 1`.

`tycswap codex list --json` and `tycswap codex status --json` also carry
`schemaVersion` 1, add `"provider": "codex"`, and are documented under those
commands. Both use the camelCase usage encoding of `tycswap list` / `tycswap
status`. Slot numbers are strings in the `list` payload (`number`,
`activeNumber`) and an integer in the `status` payload. Errors under `--json`
in the `codex` namespace use the same error envelope as every other verb. The
Codex line in `tycswap auto --json` is described under `tycswap auto`.

- **One document per command.** `list`, `status`, `switch`, and `config`
  write exactly one indented (2-space) JSON document to stdout.
- **JSONL for `auto`.** `tycswap auto --json` writes one compact JSON object per
  event, one per line.
- **Additive rule.** Under schemaVersion 1 the schema only grows: optional keys
  (`alias`, `disabled`, `startLogin`, `mythos`, `mythosBy`, `cvp`, `offered`, `fableCapable`, `fableBy`, `atLimit`, `limitingWindows`, `usageFetchedAt`,
  `usageAgeSeconds`, and the window sub-keys `resetsAt`, `countdown`, `clock`)
  are present only when they apply and omitted otherwise; no existing key
  changes type or meaning. Consumers must ignore unknown keys and, for `auto`,
  unknown `event` kinds.
- **Error envelope.** A handled error under `--json` is emitted as:
  ```
  {
    "schemaVersion": 1,
    "error": { "type": "<ErrorClass>", "message": "<text>" }
  }
  ```
  On the main commands the envelope is indented on stdout; for `tycswap auto` it
  is compact on stdout. `<ErrorClass>` is one of `ConfigError`, `SwitchError`,
  `SessionError`, `ValidationError`, `AccountNotFoundError`, `CredentialError`,
  `CredentialReadError`, `CredentialWriteError`, `LockError`,
  `ClaudeCodeLockTimeout`, `TransferError`, `MigrationError`, or
  `MigrationIncomplete`.
- **`auto` event kinds** and their fields are enumerated under `tycswap auto`
  above (`poll`, `switch`, `no-switch`, `account-quarantined`,
  `account-unquarantined`, `all-exhausted`, `sleep`, `error`,
  `config-warning`). Every event also carries `event` and `ts` (RFC3339 UTC,
  `Z` suffix).

## SIGNALS

| Signal | Effect |
|--------|--------|
| `SIGINT` (Ctrl-C) | Prints a dimmed cancellation note (to stderr under `--json`, otherwise stdout) and exits `130`. During `tycswap auto` the note reads `Auto-switch stopped`; elsewhere `Operation cancelled`. `tycswap web` and `tycswap app` take the signal over: the server stops, the deferred cleanup runs and they exit `0` without a note (DESIGN A48). |
| `SIGTERM` | During the `tycswap auto` loop, stops the loop cleanly and exits `0` (the systemd-stop path). `tycswap web` and `tycswap app` stop their server and exit `0` the same way. Other commands take the default action. On Windows a console's close, logoff and shutdown count as `SIGTERM`. |
| `SIGHUP` | Takes the default action (not on Windows). |

Any of these that arrives while a token refresh is in flight waits until the
refreshed login is stored, at most the refresh's own bounds (5 s to send, 30 s
for the reply), then has the effect above; a command that ends meanwhile
waits for it the same way. A signal tycswap was started with ignored
(`nohup`, `trap '' HUP`) stays ignored (DESIGN A129).

## COMPATIBILITY

- The on-disk formats are shared with claude-swap (Python): `sequence.json`,
  `settings.json`, the per-account `configs/` and
  `credentials/` files, `cache/usage.json`, and the log format are read and
  written identically. The store root is not shared: tycswap keeps its own
  (see FILES), and `tycswap migrate` copies a claude-swap store into it once.
- The export file format is identical; tycswap names its exports `.tycswap`,
  and `import` reads any export, including an old `.cswap` file, byte-for-byte. Exports are always written with
  `"encrypted": false`, and an export marked `"encrypted": true` is rejected on
  import by both.
- The command grammar, `--json` schemas, exit codes, and the Claude Code
  credential-lock protocol are preserved. The legacy `--flag` spellings work
  alongside the memorable verbs.
- This implementation defines these behaviors differently from claude-swap
  (Python):
  - It ships as a single static binary; there is no Python runtime.
  - The macOS menu bar app is not included (`tycswap menubar` exits 1); the
    menu-bar / tray app is `tycswap app`; a bare `tycswap` opens the action
    menu, and `tycswap tui` opens the live dashboard.
  - `tycswap upgrade` and the passive update notice use this repository's releases
    and `go install`, not PyPI/uv/pipx. Pre-release builds do receive update
    notices.
  - `tycswap run`, `map` and `unmap` are removed (DESIGN A92): every session
    shares the default login, and `mappings.json` is not read.
  - `tycswap list` / `tycswap status` (human and `--json`) and the TUI surface an
    at-limit marker that folds in the per-model weekly windows the default
    login's live sessions count (DESIGN A91). The additive `--json` fields `atLimit` and
    `limitingWindows` are present only when an account is at limit.
  - The `tycswap codex` namespace, the Codex engine in `tycswap auto`, and the
    `autoswitch.codexEnabled` / `autoswitch.codexThreshold` settings port
    claude-swap PR #252, which the pinned Python reference does not contain.
    The Codex store (`codex/`), the Codex export format (`version` 1,
    `provider: "codex"`), and the Codex `--json` field names follow that PR, so a
    Codex store written by either implementation reads in the other. tycswap
    deviates from the PR where the PR is inconsistent with the rest of the
    CLI (`schemaVersion` and the camelCase usage encoding in the `--json`
    payloads, the error envelope, `--debug`, the `tycswap auto` event line);
    DESIGN Amendment A22 lists the deviations.

## NOTES

- **macOS Keychain propagation (~30 s).** On macOS, a running Claude Code
  process reads credentials through a Keychain cache and may take up to about 30
  seconds to observe a just-switched account. `tycswap switch` on macOS prints
  `Restart Claude Code to apply immediately — otherwise the session can take up
  to ~30 seconds to pick up the new account.` Restarting Claude Code applies the
  change at once. `tycswap auto` switches proactively (while the old account is
  still valid) so this latency is harmless.
- **A switch never requires a restart to be correct.** On the file-credential
  platforms (Linux, WSL, Windows) the new account is active on the next message;
  `tycswap switch` prints `New account is active on your next message — no restart
  needed.` The restart advice on macOS is only about applying the change sooner
  than the Keychain cache would.
- **Same account in two places can drift.** An account held as both the default
  login and a former session profile can make one copy's token go stale if the
  server rotates it, because each profile refreshes independently. If a session
  in such a profile later fails to authenticate, exit it and resume its
  conversation with plain `claude --resume` on the default login. `tycswap list`
  flags two slots that report identical usage and reset times as possibly the
  same account.
- **Inactive-account refreshes hold the store lock.** When `list`, `status`
  or the dashboard refresh an inactive account's expired token, the store lock
  is taken before the request, the account is re-checked (still inactive, no
  live session) and its backup re-read; if the backup's refresh token changed
  meanwhile (another process refreshed it, or a switch wrote it back) the
  newer credential is used and nothing is refreshed. A busy lock skips the
  refresh for that pass. The Codex side has worked this way from the start.
  A refresh request that cannot be sent within 5 s is dropped; once sent, its
  reply is waited for up to 30 s, since the server may already have replaced
  the refresh token (DESIGN A129). The log names every refresh whose request
  went out (INFO) and warns when a sent one got no reply: a later `re-login
  needed` for that account comes from it.
- **The active account's refresh holds the locks too.** When no Claude Code
  client or session runs on the active account and its token expired, `list`,
  `status`, the tick or the dashboard refresh it under the store lock and
  Claude Code's credential, config and storage-write locks, the locks a
  switch takes. The login is read again under them; if it changed, a client
  or session started, or it is no longer the slot's login, nothing is sent.
  A busy lock skips the refresh for that pass, and the active row reads
  `token expired` with the reason (`refresh skipped: …`). The refreshed login
  is stored before the locks are released: first in Claude Code's credential
  store, then in the account's slot; a slot that could not take it gets it on
  the next pass. If Claude Code's credential store cannot take it, nothing is
  written and the row says to sign the account in again with `tycswap login N
  --lineage default`. A Claude Code that starts during the refresh tries its credential lock
  for 5 to 10 s and then goes on without refreshing, as it does while another
  Claude Code refreshes. Ctrl-C, `SIGTERM` and `SIGHUP` wait until a refresh
  in flight has stored its login (see [SIGNALS](#signals)).
- **At-limit is independent of `usageStatus`.** `atLimit` reflects a relevant
  rate-limit window (including a per-model weekly window the live sessions count)
  being at or over its limit. An account can be `usageStatus: "ok"` and still
  `atLimit: true` when a scoped weekly window is exhausted even though the
  account-wide 7d window has room; conversely `atLimit` is absent whenever no
  window is at its limit. Treat the two fields as orthogonal.
- **macOS Keychain unavailable.** When the login Keychain is locked or busy,
  tycswap does not misreport the active account as having no credentials. A read of
  the active account's OAuth credential is retried briefly and, on continued
  failure, surfaces as `usageStatus: "keychain_unavailable"` (human line
  `keychain unavailable — locked or in use; try again`) rather than
  `no_credentials`. Backup-store credential reads and writes fall back to
  file-based storage for the rest of the process run, so a flaky Keychain never
  blocks a switch.
- **Auto-switch quarantine.** During a real (non-`--dry-run`) `tycswap auto` tick,
  a slot whose token cannot be freshened is quarantined: excluded from the
  auto-switch candidate pool until recovered. A quarantine is raised for
  `invalid_grant` (the stored refresh-token lineage is dead) or
  `identity-conflict` (the stored credential now authenticates as a different
  account or organization); the `account-quarantined` event carries the slot
  `number`, `email`, and this `reason`, and its human line is `Account-<n>
  (<email>) quarantined: <reason>. Sign it in again with 'tycswap login <n>
  --lineage default'.` The state persists in `autoswitch_state.json`. A
  Fable login's quarantine (the Fable tick's, in `fable/autoswitch_state.json`)
  reads `Fable store: Account-<n> (<email>) quarantined: <reason>. Sign its
  Fable login in again with 'tycswap login <n> --lineage fable'.` Both name
  the lineage, which signs the login in whether or not the walk asks for it.
  Quarantine affects only `tycswap auto`; a direct `tycswap switch <n>` still
  activates a quarantined account. A quarantine is released automatically at the
  next real tick once the slot's recorded email changes (`account-replaced`) or
  its stored credential fingerprint changes (`credentials-replaced`) — which is
  exactly what re-running `tycswap add --slot <n>` (or `tycswap add-token ... --slot
  <n>`) after logging the account back in produces; an `account-unquarantined`
  event is then emitted.
- **Passive update notice.** After most commands, a muted one-line update notice
  may be printed to stderr when a newer tycswap release (from the redirect of
  `<update.ReleasesURL>/latest`, see `tycswap upgrade`) is known, with what
  `tycswap upgrade` would do: a checkout build is told to
  `git pull && make install`, a
  package manager's binary to update it with that package manager, any other
  to run `tycswap upgrade`. It is suppressed in
  `--json` mode and after `purge` and `upgrade`, and it never affects the exit
  status.

## BUILD-TIME BRANDING

The names and the colour tycswap shows outside its data store live in
`internal/brand` as package variables, so a packager can rebrand a build at
link time with `-ldflags -X` and no source patch:

| Variable | Default | Used for |
|----------|---------|----------|
| `github.com/tyclab/tycswap/internal/brand.Name` | `tycswap` | the command name the dashboard prints in its hints |
| `github.com/tyclab/tycswap/internal/brand.DisplayName` | `tycswap` | page title and header of the dashboard |
| `github.com/tyclab/tycswap/internal/brand.SessionCookie` | `tycswap_session` | name of the dashboard's session cookie |
| `github.com/tyclab/tycswap/internal/brand.RedirectFilePrefix` | `tycswap-dashboard-` | prefix of the 0600 redirect page `tycswap web` writes under the user's runtime or cache directory |
| `github.com/tyclab/tycswap/internal/brand.AccentColor` | `#5aa2ff` | the dashboard accent: links, focus rings, active tab, primary buttons, the switch target |

```
go build -ldflags "-X github.com/tyclab/tycswap/internal/brand.DisplayName=Example \
  -X github.com/tyclab/tycswap/internal/brand.AccentColor=#12356f" ./cmd/tycswap
```

An override that does not fit its shape is replaced by the default rather than
used: `Name` is lower-case letters, digits and `-`; `DisplayName` letters,
digits, spaces, `.` and `-`; `SessionCookie` letters, digits and `_`;
`RedirectFilePrefix` letters, digits, `.`, `_` and `-`; `AccentColor` a
`#rrggbb` colour. Each is at most 64 characters.

## See also

Project overview: `README.md`. Architecture and design decisions:
`docs/DESIGN.md`.

### Externally managed dashboard auto-switch

`TYCSWAP_AUTO_MANAGED_BY` names an external scheduler of ticks (a systemd timer
running `tycswap auto --once`) for `web` or `app`, and now only means "do not
host an engine here" (DESIGN A83). Start (`POST /api/auto/start`, the tray's
toggle) writes `autoswitch.enabled` on and starts nothing, since the
scheduler's ticks now run; Stop writes it off. `auto.running` reports the
setting, `auto.owner` names the scheduler, `auto.hosted` is false,
`auto.available` is always true (it stays for older clients; `auto.managedBy`
and `auto.dryRun` are gone, DESIGN A93). The Auto tab
says `checked by <owner>, last check <time ago>`, and the Settings tab says
a saved value applies at the next scheduled check and leaves out *Poll
interval* (DESIGN A93). The app does not start an engine at launch.

State documents carry a process-local monotonic `sequence`. Successful
mutations carry `stateSequence`: documents with a lower sequence began
before the mutation completed and must not replace the resulting choice.

Session groups are retired (DESIGN A78): `tycswap groups` answers only the
`guard` hook older group sessions call, and every other verb exits 1 saying so.
Import/export guides
provider, account scope and file selection; exports require a new file and a token
warning confirmation. The Interactive menu action of the dashboard and the Linux and macOS tray menus opens this same menu.
`web --reuse` opens the running local or remote tray dashboard through its authenticated
launch API; it starts a background app only if no app holds the relevant lock.
`add --login` activates a renewed login when that account is already active, with or without `--switch`.
