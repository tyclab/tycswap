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
- Storing a new login removes the account's rejection entry along with the strike, at once. After
  `/login` inside a session the strike goes when tycswap stores that login.
- A switch by hand to a named account with a rejected login fails and names the sign-in command,
  for the default login also with force; a switch that chooses its target skips such an account;
  the dashboard row offers no switch to it.
- While an account's default login is rejected, its usage is read with its Fable login, or its
  Mythos login, so those logins stay in use and stay targets.
- `list`, `status` and the TUI name a rejected default login and its sign-in command also when only
  a rejection entry says so, and show the usage read with another login beside it.
- **BREAKING**: `tycswap switch N --force` no longer installs a stored login that is rejected.

## Capabilities

### New Capabilities

- `login-health`: what counts as a rejected login, what clears it, and what a rejected login is kept out of.

### Modified Capabilities

None. `disabled-accounts` keeps its requirement "The later sign-in stays stored" as it is: the
design says how removing an entry and that requirement work together.

## Impact

- `internal/store` (the one function, and removing an entry), `internal/usage` (a fetch that leaves
  the strike), `internal/autoswitch` (removing an entry from a state file), `internal/lifecycle` and
  `internal/transfer` (where a new login is stored; the withdrawal's target), `internal/switching`
  (the switches by hand), `internal/core` (the switch's own `add`, the idle Fable switch),
  `internal/reporting`, `internal/trayview` (the new key), `internal/cli`, `internal/tui`,
  `internal/web`.
- `list --json` and `status --json`: a row with `usageStatus` `relogin_required`, or
  `no_credentials` where the login file in use holds no tokens, can carry `usage`.
- `list --json`, `login --list --json` and the dashboard state: a row's `logins.default` has the
  new key `rejected`, true where a switch by hand to that login is refused.
- The usage cache's rows get the field `loginStoredAt`; a row without it is read as before.
- Not changed: the format of the auto-switch state files; what auto-switch does with a rejected login that is
  in use; the one sign-in notice; how an identity conflict of a Fable login is shown.
