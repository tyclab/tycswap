# Proposal

## Why

`tycswap start` treats every call of Claude Code as the start of a session. A call that only asks
for Claude Code's version or its help opens no session, yet it is placed like one: a start account
is chosen, a session link is made, and the log gets the line of a launched start with no hook line
after it. On a box whose `claude` command runs through `tycswap start`, every program that asks
`claude --version` writes such a line, and the call is refused where no start account can take a
start.

## What Changes

- A call of Claude Code whose only argument is `--version`, `-v`, `-V`, `--help` or `-h` runs
  unchanged: no login is chosen, no session link is made and no start line is written to the log.
  As before, no next-start request is read.
- Such a call runs also where a start is refused, for example while every start account is
  disabled.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `session-start`: a call for Claude Code's version or help is no start.

## Impact

- `internal/cli` (the start command), `docs/reference.md`, `CHANGELOG.md`.
- Not changed: every call with another or a further argument, which is placed as before, the
  subcommands of Claude Code included; a command that is not Claude Code, which is refused as
  before; how the dashboard asks for Claude Code's version.
