# Proposal

## Why

Claude Code keeps a plugin's sensitive options under `pluginSecrets` in the credentials file,
the file that also holds the login. tycswap keeps two keys of that file with the machine when it
switches accounts, the MCP server logins and their client secrets; every other key travels with
the account. `pluginSecrets` is not among the two, so a plugin configured once would lose its
secret at the next switch, get it back when that account returns, and a capture would store it
with the account. This is read from the code; the change starts with the test that shows it.

## What Changes

- `pluginSecrets` stays with the machine wherever the MCP server logins do: a switch carries the
  live value over, a capture leaves it out, and a stored login's own copy never comes back.

## Capabilities

### New Capabilities

- `machine-credentials`: which parts of Claude Code's credentials file belong to the machine and
  stay through a switch.

### Modified Capabilities

None.

## Impact

- `internal/ccfile` (the list of the machine's keys) and every reader of that list
  (`internal/credstore`, `internal/store`, `internal/lifecycle`, `internal/switching`,
  `internal/oauth`, and through it `internal/transfer` and `internal/reporting`), their tests,
  `CHANGELOG.md`.
- The two MCP keys are treated as before, except that a stash of the Fable store no longer holds
  them.
- Not changed: stored logins that already hold a copy of `pluginSecrets` are not rewritten until
  their next capture.
