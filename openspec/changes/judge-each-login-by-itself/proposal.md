# Proposal

## Why

A rejected login is recorded in several places: as a strike on the account's usage row, as an
entry in the auto-switch state of the default login or of the Fable store, and by a login file
without tokens. The readers differ: some read only the strike, some only the entries, some the
entries through a filter. Storing a new default login resets the strike; the entry goes only at a
later real auto-switch run, and storing a new Fable login clears nothing. So with auto-switch off a
signed-in account stays skipped by the readers of the entries.

A switch by hand to a named account, the plain rotation and the switch of the Fable store read no
login health. Usage of every account is fetched with its default login, and a row with a strike is
not fetched: the run of the Fable store then sees no usage for an account whose default login is
rejected, leaves its working Fable login, and the account stops being a target.

## What Changes

- One function says whether an account's login is rejected; every list, switch by hand and choice
  of a target asks it.
- Storing a new login removes the account's rejection entry along with the strike, at once.
- A switch by hand to a named account with a rejected login fails and names the sign-in command,
  for the default login also with force; a switch that chooses its target skips such an account;
  the dashboard row offers no switch to it.
- While an account's default login is rejected, its usage is read with its Fable login, or its
  Mythos login, so those logins stay in use and stay targets.
- `list`, `status` and the TUI name a rejected default login and its sign-in command also when only
  a rejection entry says so.
- **BREAKING**: `tycswap switch N --force` no longer installs a stored login that is rejected.

## Capabilities

### New Capabilities

- `login-health`: what counts as a rejected login, what clears it, and what a rejected login is kept out of.

### Modified Capabilities

None.

## Impact

- `internal/usage` (a fetch that leaves the strike), `internal/autoswitch` (removing an entry),
  `internal/lifecycle` and `internal/transfer` (where a new login is stored), `internal/switching`
  (the three switches by hand), `internal/reporting`, `internal/cli`, `internal/tui`, `internal/web`.
- Not changed: the format of the state files; what auto-switch does with a rejected login that is
  in use; the one sign-in notice.
