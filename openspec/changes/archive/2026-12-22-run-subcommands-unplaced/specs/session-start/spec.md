# Spec Delta

## ADDED Requirements

### Requirement: A subcommand of Claude Code that opens no session is no start

Where the first argument of Claude Code is `auth`, `setup-token`, `mcp`, `update`, `upgrade`,
`install`, `doctor`, `purge`, `auto-mode`, `accept-program`, `gateway`,
`self-hosted-agent-proxy`, `logs`, `stop`, `kill` or `rm`, or is `plugin` or `plugins` with no
argument `eval`, tycswap SHALL run the call as it runs a call for the version, but for the three
requirements below.
Source: owner, 2026-12-22: choice "All no-session"; the `eval` rule is the lead's.

#### Scenario: A login subcommand

- **WHEN** `tycswap start -- claude auth status`, `auth login` or `auth logout` runs on a box with start accounts
- **THEN** Claude Code runs with those arguments and the caller's environment, its exit code is returned, no login is chosen, no session link is made, and the log gets no line

#### Scenario: Each listed word, with further arguments

- **WHEN** a call whose first argument is one of the listed words runs with further arguments that hold no option but the subcommands' own, for example `mcp add --client-secret NAME URL`, `update`, `logs ID` or `plugin install NAME`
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

### Requirement: An option that is not the subcommand's own makes such a call a start

Where such a call holds, before the bare `--` that ends its options, an argument that begins with
`-` and is not on tycswap's list of these subcommands' own options, tycswap SHALL place it as a
start. A `--` directly behind an argument that begins with `-` does not end the options and is
not judged itself.
Source: two reviews, 2026-12-22: `claude update --bg x` and `claude doctor -p` start sessions (Claude Code 2.1.355).

#### Scenario: A background flag

- **WHEN** `claude update --bg "the docs"`, `claude auth status --bg` or `claude mcp add srv --background x` runs through `tycswap start`
- **THEN** the call is placed as a start, as before

#### Scenario: The print flag

- **WHEN** `claude doctor -p`, `claude update --print` or `claude mcp --model opus -p` runs through `tycswap start`
- **THEN** the call is placed as a start, as before

#### Scenario: A `--` that is an option's value

- **WHEN** `claude update --name -- --bg x` or `claude doctor -m -- --bg x` runs through `tycswap start`
- **THEN** the call is placed as a start, as before

#### Scenario: Another option of Claude Code, or one that is not known

- **WHEN** `claude update --model opus`, `claude mcp list --debug`, `claude update --bg=x`, `claude update -b x` or `claude doctor --no-such-option` runs through `tycswap start`
- **THEN** the call is placed as a start, as before

#### Scenario: The subcommands' own options

- **WHEN** `claude mcp add --transport http --scope user srv https://example.test/mcp`, `claude plugin configure NAME --values-stdin`, `claude auth login --console`, `claude auth status --json` or `claude mcp --help` runs through `tycswap start`
- **THEN** it runs as a subcommand that opens no session

#### Scenario: Behind the bare `--`

- **WHEN** `claude mcp add srv -- npx -y pkg --bg` runs through `tycswap start`
- **THEN** it runs as a subcommand that opens no session

### Requirement: `--account` with such a subcommand is refused

Where `tycswap start` gets `--account` with a call that its subcommand makes no start, also
where the caller brings its own login, it SHALL launch nothing, exit with code 2 and say that the
call opens no session and runs on the login the caller is on. For `auth` it SHALL name
`tycswap login N --lineage mythos` with that account.
Source: review of this change, 2026-12-22; the refusal is the lead's ruling.

#### Scenario: A sign-in with an account named

- **WHEN** `tycswap start --account 2 -- claude auth login` runs
- **THEN** nothing is launched, the exit code is 2, and the line says that `claude auth` opens no session and runs on the login the caller is on, and names `tycswap login 2 --lineage mythos`

#### Scenario: Another subcommand with an account named

- **WHEN** `tycswap start --account 2 -- claude mcp list` runs, or the same with an account that is not on the roster
- **THEN** nothing is launched, the exit code is 2, and the line says that `claude mcp` opens no session and runs on the login the caller is on

#### Scenario: The caller's own login with an account named

- **WHEN** `tycswap start --account 2 -- claude mcp list` runs with the caller's own `CLAUDE_CONFIG_DIR`
- **THEN** nothing is launched, the exit code is 2, and the line is the same

#### Scenario: A call that an option makes a start

- **WHEN** `tycswap start --account 3 -- claude update --bg x` runs
- **THEN** the call is placed as a start on account 3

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
`-V`, `--help` or `-h`, tycswap SHALL run it with the caller's environment, a dead session link's
variable aside, and return its exit code. It SHALL choose no login, make no session link, read
no next-start request, write no log line and print only that a launch failed. No other start
requirement applies.
Source: lead's finding and owner's "yes" to the fix for the version call, 2026-12-22.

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
