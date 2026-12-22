# Spec Delta

## ADDED Requirements

### Requirement: A subcommand of Claude Code that opens no session is no start

Where the first argument of Claude Code is `auth`, `setup-token`, `mcp`, `update`, `upgrade`,
`install`, `doctor`, `purge`, `auto-mode`, `accept-program`, `gateway`,
`self-hosted-agent-proxy`, `logs`, `stop`, `kill` or `rm`, or is `plugin` or `plugins` with no
argument `eval`, tycswap SHALL run the call as it runs a call for the version: it is no start.
Source: owner, 2026-12-22: choice "All no-session"; the `eval` rule is the lead's.

#### Scenario: A login subcommand

- **WHEN** `tycswap start -- claude auth status`, `auth login` or `auth logout` runs on a box with start accounts
- **THEN** Claude Code runs with those arguments and the caller's environment, its exit code is returned, no login is chosen, no session link is made, and the log gets no line

#### Scenario: Each listed word, with further arguments

- **WHEN** a call whose first argument is one of the listed words runs with any further arguments, for example `mcp add --client-secret NAME URL`, `update`, `logs ID` or `plugin install NAME`
- **THEN** it runs as in "A login subcommand"

#### Scenario: Every start is refused

- **WHEN** `claude update`, `claude doctor` or `claude auth login` runs through `tycswap start` while every start account is disabled, or while a Claude settings file overrides authentication
- **THEN** Claude Code runs and its exit code is returned, and nothing is printed by tycswap

#### Scenario: Inside a session

- **WHEN** such a call runs inside a session that `tycswap start` placed
- **THEN** it gets that session's environment unchanged, with the session's link

#### Scenario: plugin eval

- **WHEN** `claude plugin eval ...`, `claude plugins eval ...` or a `plugin` call with the argument `eval` in any later position runs
- **THEN** the call is placed as a start, as before

#### Scenario: A subcommand that runs or reopens sessions

- **WHEN** the first argument is `agents`, `attach`, `respawn`, `daemon`, `import`, `remote-control`, `rc`, `self-hosted-runner` or `ultrareview`
- **THEN** the call is placed as a start, as before

#### Scenario: The word is not the first argument or not exact

- **WHEN** `claude --model opus mcp list`, `claude -p update`, `claude MCP`, `claude "mcp list"` or `claude config` runs
- **THEN** the call is placed as a start, as before

#### Scenario: Another command with such a word

- **WHEN** `tycswap start -- other-command update` runs as a placed start
- **THEN** nothing is launched, the exit code is 1, and the line says that `tycswap start` starts Claude Code

### Requirement: A background flag makes such a call a start

Where a call whose first argument is such a subcommand holds the argument `--bg` or `--background`
before a bare `--`, tycswap SHALL place it as a start: Claude Code reads that flag ahead of the
subcommand and starts a background session.
Source: review of this change, 2026-12-22, measured on Claude Code 2.1.355 (`claude update --bg x`).

#### Scenario: The flag behind the word

- **WHEN** `claude update --bg "the docs"`, `claude auth status --bg` or `claude mcp add srv --background x` runs through `tycswap start`
- **THEN** the call is placed as a start, as before

#### Scenario: The flag behind a bare `--`

- **WHEN** `claude mcp add srv -- cmd --bg` runs through `tycswap start`
- **THEN** it runs as a subcommand that opens no session

#### Scenario: Another spelling

- **WHEN** `claude update --bg=x`, `claude update --BG x` or `claude update -b x` runs through `tycswap start`
- **THEN** it runs as a subcommand that opens no session

### Requirement: `--account` with such a subcommand is refused

Where `tycswap start` gets `--account` with a subcommand that is no start, it SHALL launch
nothing, exit with code 2 and say that the call opens no session and runs on the login the
caller is on. For `auth` it SHALL name `tycswap login N --lineage mythos` with that account.
Source: review of this change, 2026-12-22; the refusal is the lead's ruling.

#### Scenario: A sign-in with an account named

- **WHEN** `tycswap start --account 2 -- claude auth login` runs
- **THEN** nothing is launched, the exit code is 2, and the line says that `claude auth` opens no session and runs on the login the caller is on, and names `tycswap login 2 --lineage mythos`

#### Scenario: Another subcommand with an account named

- **WHEN** `tycswap start --account 2 -- claude mcp list` runs, or the same with an account that is not on the roster
- **THEN** nothing is launched, the exit code is 2, and the line says that `claude mcp` opens no session and runs on the login the caller is on

#### Scenario: The version with an account named

- **WHEN** `tycswap start --account 2 -- claude --version` runs
- **THEN** Claude Code runs and nothing is printed by tycswap, as before

### Requirement: A dead session link is not handed on

Where a call that is no start inherits the variable of a tycswap session link that is gone or
leads nowhere, tycswap SHALL launch it without that variable, so that it runs on the default
login. This is the one change to the caller's environment. A link that leads to a login SHALL stay.
Source: review of this change, 2026-12-22: a write through a dead link makes a folder nobody reads.

#### Scenario: A shell that outlived its session

- **WHEN** `claude auth status`, `claude mcp list` or `claude --version` runs through `tycswap start` in a shell that inherited the link of a session that has ended, and the link is gone, leads nowhere or has a folder in its place
- **THEN** Claude Code is launched without the link's variable and with the rest of the environment unchanged, and nothing is made at the link's path

#### Scenario: A storage folder that is the caller's own

- **WHEN** such a call runs with a `CLAUDE_SECURESTORAGE_CONFIG_DIR` that is no tycswap session link, whether that folder exists or not
- **THEN** the variable is handed on unchanged

## MODIFIED Requirements

### Requirement: A call for Claude Code's version or help is no start

Where the command of `tycswap start` is Claude Code with the only argument `--version`, `-v`,
`-V`, `--help` or `-h`, tycswap SHALL run it with the caller's environment and return its exit
code. Whatever the roster, store and settings are, it SHALL choose no login, make no session link,
read no next-start request, write no log line and print only that a launch failed. No other start
requirement applies.
Source: lead's finding, 2026-12-22; owner, 2026-12-22: "yes" to the fix for the version call.

#### Scenario: The version is asked

- **WHEN** `tycswap start -- claude --version`, `-v` or `-V` runs, with or without `--account`, on a box with start accounts and a next-start request
- **THEN** Claude Code runs with that one argument and the caller's environment, its exit code is returned, no session link is made, the next-start request stays, and the log gets no line

#### Scenario: The help is asked

- **WHEN** `tycswap start -- claude --help` or `-h` runs on a box with start accounts
- **THEN** Claude Code runs with that one argument and the caller's environment, no session link is made, and the log gets no line

#### Scenario: Every start is refused

- **WHEN** `tycswap start -- claude --version` runs while every start account is disabled, or while the account store cannot be read
- **THEN** Claude Code runs and its exit code is returned, and nothing is printed by tycswap

#### Scenario: A further argument

- **WHEN** `tycswap start -- claude --version --debug`, `claude -p --help` or `claude agents --help` runs
- **THEN** the call is placed as a start, as before

#### Scenario: Another command asks for its version

- **WHEN** `tycswap start -- other-command --version` runs as a placed start
- **THEN** nothing is launched, the exit code is 1, and the line says that `tycswap start` starts Claude Code
