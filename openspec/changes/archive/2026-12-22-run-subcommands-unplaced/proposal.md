# Proposal

## Why

`tycswap start` places Claude Code's subcommands as session starts.
A subcommand that opens no session then runs on a start account's own login and not on the
login the caller is on. `claude mcp add --client-secret` and `claude plugin configure` store
their secrets beside that start account's login, and `claude auth status` and `claude doctor`
report on it; by the documentation and the store test, `claude auth login` and
`claude auth logout` act on it and `claude mcp login` stores its secrets beside it. While no
start account can take a start, `claude update`, `claude doctor` and `claude auth login` are
refused with the starts, although they need no start account. Each such call also leaves a
start line in the log and a session link, and can ask the allocation question.

## What Changes

- A subcommand of Claude Code that opens no session runs as a version or help call runs since
  v0.42.1: unplaced, with the caller's environment, no login chosen, no session link, no log
  line, also while starts are refused. These are `auth`, `setup-token`, `mcp`, `plugin` and
  `plugins` (not `plugin eval`), `update`, `upgrade`, `install`, `doctor`, `purge`, `auto-mode`,
  `accept-program`, `gateway`, `self-hosted-agent-proxy`, `logs`, `stop`, `kill` and `rm`.
- It is recognised by the first argument, compared exactly with that list. With an option that
  is not on a second list, that of these subcommands' own options, it is a start: `-p`,
  `--print`, `--bg` and `--background` open a session from behind the subcommand.
- `--account` with such a subcommand is refused with exit code 2.
- A call that is no start, the version and help call included, runs without the variable of an
  inherited session link that is gone or leads nowhere.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `session-start`: a subcommand of Claude Code that opens no session is no start; with an
  option that is not its own it is one; `--account` with it is refused; a dead session link is
  not handed on. The version and help requirement names the dead link as its exception and
  `claude agents --help` as a placed call instead of `claude mcp --help`.

## Impact

- `internal/cli` (the start command), `docs/reference.md`, `docs/agents/session-start.md`,
  `CHANGELOG.md`.
- Not changed: the subcommands that run or reopen sessions (`agents`, `attach`, `respawn`,
  `daemon`, `import`, `remote-control`, `rc`, `self-hosted-runner`, `plugin eval`) and
  `ultrareview`, which stay placed; a subcommand after an option (`claude --model opus mcp`),
  which stays placed; secrets that earlier calls stored beside a start account's own login.
