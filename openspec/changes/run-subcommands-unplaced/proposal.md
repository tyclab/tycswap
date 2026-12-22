# Proposal

## Why

`tycswap start` places every call of Claude Code as a session start, its subcommands included.
A subcommand that opens no session then runs on a start account's own login and not on the
login the caller is on. `claude auth login` and `claude auth logout` act on that start account's
login, `claude mcp login`, `claude mcp add --client-secret` and `claude plugin configure` store
their secrets beside it, and `claude auth status` and `claude doctor` report on it. While no
start account can take a start, `claude update`, `claude doctor` and `claude auth login` are
refused with the starts, although they are what repairs the box. Each such call also leaves a
start line in the log and a session link, and can ask the allocation question.

## What Changes

- A subcommand of Claude Code that opens no session runs as a version or help call runs since
  v0.42.1: unplaced, with the caller's environment, no login chosen, no session link, no log
  line, also while starts are refused. These are `auth`, `setup-token`, `mcp`, `plugin` and
  `plugins` (not `plugin eval`), `update`, `upgrade`, `install`, `doctor`, `purge`, `auto-mode`,
  `accept-program`, `gateway`, `self-hosted-agent-proxy`, `logs`, `stop`, `kill` and `rm`.
- It is recognised by the first argument alone, compared exactly with that list.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `session-start`: a subcommand of Claude Code that opens no session is no start; the version and
  help requirement names `claude agents --help` as its placed example instead of
  `claude mcp --help`.

## Impact

- `internal/cli` (the start command), `docs/reference.md`, `docs/agents/session-start.md`,
  `CHANGELOG.md`.
- Not changed: the subcommands that run or reopen sessions (`agents`, `attach`, `respawn`,
  `daemon`, `import`, `remote-control`, `rc`, `self-hosted-runner`, `plugin eval`) and
  `ultrareview`, which stay placed; a subcommand after an option (`claude --model opus mcp`),
  which stays placed; secrets that earlier calls stored beside a start account's own login.
