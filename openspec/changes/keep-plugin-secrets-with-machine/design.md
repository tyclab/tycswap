# Design

## Context

See proposal.md for the motivation. `internal/ccfile` holds one list of the credentials file's
top-level keys that are the machine's (`SeatWideKeys`: `mcpOAuth`, `mcpOAuthClientConfig`). It is
an allow-list: every other key travels with the account. Every place that splices, strips or
compares credentials reads that list (`SpliceCredentials`, `SeatWidePart`, and their callers in
`internal/credstore`, `internal/store`, `internal/lifecycle`, `internal/oauth`).

Measured on Claude Code 2.1.355 in an empty home: `claude plugin configure` with a sensitive
option writes `pluginSecrets` into the credentials file; Claude Code's settings reference
describes it under "pluginConfigs".

## Goals / Non-Goals

**Goals:**

- A plugin's secret is on the machine after any switch, as an MCP login is.

**Non-Goals:**

- Rewriting stored logins that hold a captured copy. The next capture leaves it out, and a copy
  that is stored never reaches the live file after this change.
- Other keys of the credentials file.

## Decisions

1. **The test comes first and decides.** A test on the code before shows what a switch and a
   capture do with `pluginSecrets`. If the live value survives and no copy is stored, the reading
   was wrong: nothing is built and the change is withdrawn with that result.
2. **One more entry in the one list.** Every reader then treats the key as it treats the MCP
   keys. Alternative: a second list for plugins; rejected, the treatment is the same.

## Risks / Trade-offs

- [A plugin secret that was set while another account was active is in that account's stored
  login only] → it does not come back after this change; the owner sets it once more. Named in
  the CHANGELOG.
