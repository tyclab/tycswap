# Spec Delta

## ADDED Requirements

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

- **WHEN** `tycswap start -- claude --version --debug`, `claude -p --help` or `claude mcp --help` runs
- **THEN** the call is placed as a start, as before

#### Scenario: Another command asks for its version

- **WHEN** `tycswap start -- other-command --version` runs as a placed start
- **THEN** nothing is launched, the exit code is 1, and the line says that `tycswap start` starts Claude Code
