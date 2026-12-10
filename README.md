<p align="center">
  <img src="docs/logo.svg" width="160" alt="tycswap: an octopus holding two login cards, arrows swapping them">
</p>

# tycswap

**One machine, several Claude Code, Codex and Antigravity (`agy`) logins, never a logout.**

tycswap keeps each login in a numbered slot, makes one of them live, switches to
another in place, and can do that by itself before the live one reaches a rate
limit. One Go binary for Linux, macOS and Windows.

`tycswap help` prints every command and the main flags. `tycswap start --help`,
`auto --help`, `config --help`, `codex --help`, `agy --help`, `app --help` and `web --help`
print the details of those commands. What the binary does not print is in
[docs/reference.md](docs/reference.md).

## Install

```bash
go install github.com/tyclab/tycswap/cmd/tycswap@latest
```

Or from a checkout: `make build` builds `./tycswap`, `make install` installs it.
Or take `tycswap_<version>_<os>_<arch>` from a
[release](https://github.com/tyclab/tycswap/releases) and check it against that
release's `SHA256SUMS`. The binaries are not code-signed.

It needs the Claude Code CLI, and on macOS the `security` command for the
Keychain. The macOS menu-bar app needs cgo; without it `tycswap app` serves the
dashboard alone.

## Daily use

| Job | Command |
|---|---|
| Store the login Claude Code has now | `tycswap add` |
| Add another account without logging out | `tycswap add --login` (add `--switch` to make it live) |
| See accounts, usage and who is live | `tycswap list`, `tycswap status` |
| Switch | `tycswap switch` (next), `tycswap switch <num\|email\|alias>` |
| Let it switch before a limit | `tycswap auto on`, `tycswap auto status`, `tycswap auto off` |
| Start a session on a login with room | `tycswap start` |
| See or sign in each account's Fable and Mythos login | `tycswap login --list`, `tycswap login` |
| Guided menu, tray, browser or terminal dashboard | `tycswap`, `tycswap app`, `tycswap web`, `tycswap tui` |
| Change a setting | `tycswap config` lists them, `tycswap config set KEY VALUE` |
| Codex (ChatGPT) accounts | `tycswap codex list`, `tycswap codex login`, `tycswap codex switch` |
| Antigravity (`agy`) accounts | `tycswap agy list`, `tycswap agy login`, `tycswap agy switch` |
| Move accounts to a file and back | `tycswap export <path>`, `tycswap import <path>` |
| Update | `tycswap upgrade` |

A switch takes effect on Claude Code's next message on Linux, WSL and Windows.
On macOS a running session can take about 30 seconds to notice it.

## Rules that protect your logins

- Never use `/logout` to change accounts. Use `tycswap switch`.
- A login lives on one machine. Every token refresh replaces the refresh token,
  so a copied store or an exported account works until the first machine
  refreshes; the other then shows `re-login needed`. A second machine gets its
  own `tycswap add --login`.
- The store holds credentials. On Linux, WSL and macOS tycswap refuses a store
  owned by another user and tries to make one that others can write private
  (mode 0700); when the mode does not change, it warns and uses the store.
  Windows checks neither.
- An export file (`tycswap export`, `tycswap codex export`, `tycswap agy export`) holds live,
  unencrypted login credentials. Keep it private like a password and delete it
  once imported.
- `tycswap purge` removes every stored account and login. An export keeps each
  account's default login only: it carries no Fable or Mythos login, so after a
  purge those need a new `tycswap login`.

## How a session gets its login

```mermaid
flowchart LR
    acc["Accounts in slots<br/>each can hold a default,<br/>a Fable and a Mythos login"]
    acc -- "switch, auto-switch" --> def["Default login<br/>Claude Code's own credential files"]
    acc -- "switch --store fable, auto --once" --> fab["Fable store<br/>a second live login"]
    acc -- "start --mythos" --> myt["One account's Mythos login"]
    plain["claude started directly"] --> def
    start["tycswap start"] -- "by the session's model" --> def
    start --> fab
    start --> myt
    use["tycswap use mythos, fable or default"] -. "moves a linked session" .-> start
```

- A session started as plain `claude` runs on the default login.
- `tycswap start` picks the login by the model the session runs. On Linux and
  WSL the session gets its own link, so `tycswap use` can move it later. On
  macOS and Windows a session keeps the login it started on.
- The Fable store is not available on macOS.
- Auto-switch moves the default login. It moves the Fable store only in the
  tick of `tycswap auto --once`, which a scheduler runs and the hook
  `tycswap start --started` runs when it releases a start hold; the
  `tycswap auto` loop and the dashboard's own checks leave the Fable store
  where it is. It moves between subscription accounts only, never onto or off
  an API-key account.
- `tycswap start` needs its hook in Claude Code's `settings.json`, so the
  session's link is bound when the session is up:
  `{"hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": "tycswap start --started", "timeout": 45}]}]}}`.
- A launcher script of your own calls `tycswap start -- /path/to/real/claude "$@"`
  once and returns its status. It never retries a nonzero result.
- Claude Code 2.1.339 and later stops a running session whose login changed to
  another account: it sends nothing ("This session belongs to another account")
  until its dialog is answered, and the dialog's first choice is to exit. Where
  tycswap switches or moves a login under running sessions, set
  `CLAUDE_CODE_DISABLE_ACCOUNT_DIALOG=1` in the `env` of Claude Code's
  `settings.json`, or in the environment `claude` starts from. A session reads
  it at its start, and then goes on in place after a move.

`tycswap start --help` has the full placement rules.

## Native tray adapter

`github.com/tyclab/tycswap/desktop/tray` gives other Go programs the native
icon, menu, tooltip and notifications. It starts no account store, dashboard or
credential flow. Pass an icon, `Name`, `Identifier` and a click callback to
`New`, then call `Run` from the main goroutine; callbacks must return promptly.

- `Identifier` is a letter followed by up to 100 letters, digits, `_`, `.` or
  `-`. `Name` is at most 100 UTF-16 units. Neither `Name` nor `Tooltip` holds NUL.
- On Windows a process holds one tray at a time.
- On Windows `OnSystemEvent` receives the package's `Event*` names on the UI
  thread, for the tray's own Windows session: suspend and resume
  (`resume-automatic` on every wake, `resume` once a user is present), display
  change, console and remote connect or disconnect, remote control, logon,
  logoff, lock, unlock.
  `session-events-unavailable` means session notifications could not be
  registered; power and display events still arrive.
- On Linux `OnActivate` runs when the tray host sends a primary click instead of
  opening the menu.

## Development and releases

`make help` lists the targets. A merge that adds an entry to
[CHANGELOG.md](CHANGELOG.md) releases itself; see
[docs/agents/releasing.md](docs/agents/releasing.md). Rules for changes are in
[AGENTS.md](AGENTS.md). The design document that older CHANGELOG entries cite
("DESIGN A136") is
[docs/DESIGN.md at 3690257](https://github.com/tyclab/tycswap/blob/3690257bc5cffdb421418ce041efaad370cf759b/docs/DESIGN.md).

## License

MIT. Behavioral design and CLI surface derived from claude-swap, © Onur
Cetinkol, MIT. tycswap began as a fork of
[dpemmons/cswap](https://github.com/dpemmons/cswap), the Go port of
[claude-swap](https://github.com/realiti4/claude-swap).
