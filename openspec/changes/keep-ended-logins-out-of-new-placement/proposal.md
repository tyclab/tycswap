# Proposal

## Why

A browser sign-in records an end date. Only the display reads it: the account rows, the Fable
login list and the Mythos login's state. A switch by hand, auto-switch, the refill of a parked
Fable store and a start treat an ended login as working until the server rejects it. The dashboard
offers no "Use for Fable" and no "Use for Mythos" on an ended login, but still offers "Switch" and
"Use saved login…" for an ended default login, and `list` and `status` do not say on the account's
own lines that it needs a sign-in.

## What Changes

- **BREAKING**: A switch by hand to a named account whose saved login has ended fails and names
  the sign-in command, for the default login also with `--force`, which until now installed it.
- **BREAKING**: `tycswap start` does not come up on an account's own login that has ended.
- Every other choice of a target skips an ended login: a switch that chooses its target, the
  auto-switch runs, the move of the idle default login, the refill of a parked Fable store, the
  withdrawal of a disabled account's logins and sessions, and the choice of a Mythos login.
- A store or Mythos login in use that has ended keeps serving, new sessions included, until the
  server rejects it. Nothing is moved on the date alone.
- The dashboard and the tray offer no switch to an ended default login, "Next best" names it as one
  to sign in again, and the menu's Mythos pickers and "Use for Mythos" offer no ended Mythos login.
  `list` and `status` name it and its sign-in command, for a disabled account as well, as the TUI
  does. A row's `logins.default` carries `ended` in JSON.

What this changes for accounts in use today, once logins end:

- A Fable session goes to the default login when the Fable store's account is full and only ended
  Fable logins have room.
- A Fable store whose login was rejected is emptied when only ended logins are left.
- Disabling the last account with a live sign-in empties the default login and the Fable store.
- An ended own login no longer lets auto-switch leave an account that is over its Opus share.
- Once every start account's own login has ended, every start is refused with the sign-in command.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `login-health`: adds when a login has ended and what it may be used for; the switches by hand,
  the dashboard row and the lists treat it as they treat a rejected one.
- `session-start`: an own login that has ended takes no start.
- `model-eligibility`, `disabled-accounts`: scenarios that name a target's login say that it has
  not ended.

## Impact

- `internal/store` (`loginhealth.go`, `mythoslogin.go`), `internal/switching` (the switches by
  hand), `internal/autoswitch` (the default store's run), the refill and the withdrawal in
  `internal/lifecycle`, the pools, lists and login states in `internal/reporting`, the start, the
  Mythos choice and the idle move in `internal/cli`, `internal/trayview`, `internal/tui`, the
  dashboard row in `internal/web`.
- Replaces the unshipped branch `fix/one-login-status`.
