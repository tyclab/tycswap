# Proposal

## Why

The scheduled auto-switch run leaves out an account whose model allocation lacks a model the
sessions run. The dashboard's ranking does not apply that rule, and neither does what it names as
next for the Fable store. So the dashboard can label an account "Best candidate" that the
scheduled run never takes.

## What Changes

- The dashboard's ranking for the default login, its "Best candidate" and "next pick" labels and
  the order "Next best" follow the candidates of the auto-switch run that acts on the box. An
  account left out for its allocation is listed after them, unranked and unlabelled.
- The account the dashboard names as next for the Fable store is one that store's run would take.

## Capabilities

### New Capabilities

- `auto-switch-targets`: that the dashboard's ranking and labels follow the candidates of the auto-switch run.

### Modified Capabilities

None.

## Impact

- `internal/cli` (the dashboard's facades and the scheduled run's candidate rule),
  `internal/web/static/app.js` (the unranked rows).
- Not changed: the looping run of `tycswap auto` and the run hosted by the dashboard or the TUI,
  which read no session models and apply no allocation; the TUI's "Next best".
