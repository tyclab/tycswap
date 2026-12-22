# Proposal

## Why

The scheduled auto-switch run leaves out an account whose model allocation lacks a model the
sessions run. The dashboard's ranking does not apply that rule, and neither does what it names as
next for the Fable store. So the dashboard can label an account "Best candidate" that the
scheduled run never takes. The Auto tab also says "next pick" of the first account with room when
the run has no candidate at all, for example while a Mythos session runs and no other account runs
Mythos.

## What Changes

- The dashboard's ranking for the default login, its "Best candidate" and "next pick" labels and
  the order "Next best" follow the candidates of the auto-switch run that acts on the box. An
  account with room that this run leaves out, for its allocation or because it does not run a
  session's model, is listed after them, unranked and unlabelled.
- The account the dashboard names as next for the Fable store is one that store's run would take.

## Capabilities

### New Capabilities

- `auto-switch-targets`: that the dashboard's ranking and labels follow the candidates of the auto-switch run.

### Modified Capabilities

None. What `login-health` says of "Next best" for a rejected and an ended login stays as it is.

## Impact

- `internal/cli` (the dashboard's facades and the scheduled run's candidate rule),
  `internal/web/static` (the unranked rows, the guide and the strategy button's tooltip),
  `docs/reference.md`.
- No JSON key is added. In the dashboard state `auto.ranking` and `auto.fable.ranking` leave out
  the accounts named above.
- Not changed: every auto-switch run; the looping run of `tycswap auto` and the run hosted by the
  dashboard or the TUI, which read no session models and apply no allocation; the TUI's "Next
  best"; `tycswap switch --strategy` and the dashboard's "Switch now", which are switches by hand.
