# Spec Delta

## Purpose

Which parts of Claude Code's credentials file belong to the machine and not to the account that
is signed in, and what tycswap does with them when it switches, captures or signs in a login.

## ADDED Requirements

### Requirement: Plugin secrets stay with the machine

tycswap SHALL treat `pluginSecrets` of Claude Code's credentials file as the machine's, as it
treats the MCP server logins (`mcpOAuth`) and their client secrets (`mcpOAuthClientConfig`): a
switch carries the live value over, and a stored login brings none of its own.
Source: owner, 2026-12-22: choice "Test and fix".

#### Scenario: A switch keeps the plugin secrets

- **WHEN** the live credentials file holds `pluginSecrets` and the owner switches to another account whose stored login holds none
- **THEN** the live file holds the same `pluginSecrets` after the switch, beside the other account's login

#### Scenario: A stored copy does not come back

- **WHEN** the stored login of the account switched to holds a `pluginSecrets` of its own, and the live file holds another one or none
- **THEN** the live file holds the live value after the switch, or none, and never the stored one

#### Scenario: A capture leaves them out

- **WHEN** tycswap captures the live login while the live file holds `pluginSecrets`
- **THEN** the stored login holds no `pluginSecrets`

#### Scenario: The MCP keys are treated as before

- **WHEN** a switch or a capture runs with `mcpOAuth` and `mcpOAuthClientConfig` in the live file
- **THEN** both are carried over or left out exactly as before this change
