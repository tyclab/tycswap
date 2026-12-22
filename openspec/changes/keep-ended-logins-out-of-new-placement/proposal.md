# Proposal

## Why

A browser sign-in records an end date. Only the display reads it: the account rows, the Fable
login list and the Mythos login's state. A switch by hand, auto-switch, the refill of a parked
Fable store and a start treat an ended login as working until the server rejects it. The dashboard
offers no "Use for Fable" and no "Use for Mythos" on an ended login, but still offers "Switch" and
"Use saved login…" for an ended default login.

## What Changes

- A switch by hand to a named account whose saved login has ended fails and names the sign-in
  command, for the default login also with force.
- Every choice of a target skips an ended login: a switch that chooses its target, the auto-switch
  runs, the refill of a parked Fable store, the withdrawal of a disabled account's login, and a
  start's choice of an own login or of a new Mythos login in use.
- A store or Mythos login in use that has ended keeps serving, new sessions included, until the
  server rejects it. Nothing is moved on the date alone.
- The dashboard offers no switch to an ended default login; `list`, `status` and the TUI name it
  and its sign-in command, for a disabled account as well.
- **BREAKING**: `tycswap switch N --force` no longer installs a stored login that has ended.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `login-health`: adds what a login past its end date may be used for and where it is shown.

## Impact

- `internal/switching` (the switches by hand), the candidates of the three auto-switch runs, the
  refill and the withdrawal in `internal/lifecycle`, the start's choices in `internal/cli`,
  `internal/reporting`, `internal/tui`, the dashboard row in `internal/web`.
- Replaces the unshipped branch `fix/one-login-status`.
