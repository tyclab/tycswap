# Proposal

## Why

`remove` refuses while a session runs in the account's former session profile, and while any session
runs in the default profile and the configuration file there names the account's address. It does not
look at the sessions linked to the account's Mythos login, and deletes that login under them. For
the Fable store it refuses only while a reader of a recovered store is alive or a parked store is
busy, not while a session runs on an ordinary Fable store. A session on the default login goes
unseen once a Fable session has written another account into the configuration file.

It also leaves records that name the account: its usage row, its entry and its failure count in the
auto-switch states, the active number, the account a parked Fable store has ready, a Mythos choice
made by hand and what the release of a former session profile wrote. The readers of an entry ignore
one whose account left the roster, and a real auto-switch run of that store drops it; with
auto-switch off it stays in the file.

## What Changes

- **Breaking:** `remove` fails while a session uses the account's default login, the Fable store on
  the account or the account's Mythos login. It says which login is in use and names the sessions.
- `remove` no longer answers "is held by default" for a session proven to run on another
  account's login, or for an open IDE, where the configuration file names the account.
- After a removal none of those records names the account, and the roster records no active account
  when it was the active one.
- A cleanup that fails leaves the account removed. The command and the log say what stays; until now
  a model-list answer that stays was only logged, and a Mythos login in use that could not be read
  made the command fail after the removal.

## Capabilities

### New Capabilities

- `account-removal`: what stops a removal and what a removal cleans up.

### Modified Capabilities

None. The landed specs speak of a removal in four places, and each stays true: the no-start mark
goes with the roster entry, the quota history of the account ends, a session record that names a
removed account's login is placed anew, and `remove` can be the first command that writes an old
roster.

## Impact

- `internal/lifecycle` (remove), `internal/store` (who uses a login, the release records),
  `internal/reporting` (the sessions linked to a login), `internal/usage` and `internal/autoswitch`
  (removing what names the account).
- The command, the terminal menu, the terminal UI and the dashboard call the same function and show
  its sentence. `remove` has no `--json` form, and the tray does not offer it.
- Not changed: the guard that `move`, `swap` and `add --slot` share. `remove` asks it without its
  default-profile part.
