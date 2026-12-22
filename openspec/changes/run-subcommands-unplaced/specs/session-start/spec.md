# Spec Delta

## ADDED Requirements

### Requirement: A subcommand of Claude Code that opens no session is no start

Where the first argument of Claude Code is `auth`, `setup-token`, `mcp`, `update`, `upgrade`,
`install`, `doctor`, `purge`, `auto-mode`, `accept-program`, `gateway`,
`self-hosted-agent-proxy`, `logs`, `stop`, `kill` or `rm`, or is `plugin` or `plugins` with no
argument `eval`, tycswap SHALL run the call as it runs a call for the version: it is no start.
Source: owner, 2026-12-22: choice "All no-session"; the `eval` rule is the lead's.

#### Scenario: A login subcommand

- **WHEN** `tycswap start -- claude auth status`, `auth login` or `auth logout` runs on a box with start accounts, with or without `--account`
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
