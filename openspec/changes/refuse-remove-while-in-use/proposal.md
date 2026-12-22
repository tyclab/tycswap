# Proposal

## Why

`remove` refuses while a session runs in the account's session profile, and while the account
holds the default profile with a live session. It does not look at the sessions linked to the
account's Mythos login, and deletes that login under them. For the Fable store it refuses only in
part: while a reader of a recovered store is alive or a parked store is busy, not while a session
runs on an ordinary Fable store. It also leaves the account's usage row, its quarantine entries
and the active number behind.

## What Changes

- `remove` fails while a linked session runs on the account's Mythos login, or while the Fable
  store is on the account and is in use. It says which login is in use and names the sessions.
- After a removal no usage row and no quarantine entry names the account, and the roster records
  no active account when it was the active one.

## Capabilities

### New Capabilities

- `account-removal`: what stops a removal and what a removal cleans up.

### Modified Capabilities

None.

## Impact

- `internal/lifecycle` (remove), `internal/usage` and `internal/autoswitch` (removing a row and an
  entry).
- Not changed: the guard that `move`, `swap`, `add --slot` and the deletion of account files share.
