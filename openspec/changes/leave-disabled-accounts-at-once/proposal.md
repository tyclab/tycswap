# Proposal

## Why

An owner disables an account to stop using it. Today a default login or a Fable store that sessions
use stays on the disabled account until nothing runs on it, and sessions on its Mythos login stay
while auto-switch is off. The Mythos sign-in of a disabled account is refused while its other two
are accepted, a renewal of its default login fails after the browser while that login is in use,
and `status`, `login --list`, `cvp`, `auto status` and `models --list` show a disabled account like
a working one.

## What Changes

- `disable` switches a default login or a Fable store that sessions use at once to an account with
  known room, the default login only to one that runs the models of its sessions. A login that
  nothing uses behaves as before, the emptied store included, except that an idle parked Fable store
  now moves too where an account can take it; until now `disable` returned an error there. A start
  holds no login since v0.36.0, so none has to be waited for.
- With no account that has room, the login stays; `disable` and the log say why, and `list` and the
  dashboard row mark the account as disabled and still in use.
- Linked sessions on the account's Mythos login move at once, also with auto-switch off: a Mythos
  session to another Mythos login, any other to the login its placement names, each only to a login
  with known room.
- `disable` says for each login what happened; its fixed line about the active account goes.
- A sign-in is accepted for all three logins of a disabled account. It is stored and not put to
  use. `tycswap login N` then names the Mythos login among the sign-ins of a disabled account.
- A backup of a login in use no longer replaces a stored login of a later sign-in, on every account;
  the login in use is then kept among the unclaimed logins.
- `status`, `login --list`, `cvp` and `models --list` mark a disabled account, in text and in JSON;
  `auto status` marks it in text.

## Capabilities

### New Capabilities

- `disabled-accounts`: what disabling moves and when, the sign-in of a disabled account, where the flag is shown,
  and for every account which of two sign-ins stays stored.

### Modified Capabilities

- `session-start`: a disabled account can sign in its own login where it could hold one enabled;
  until now only an enabled account could.

## Impact

- `internal/lifecycle` (disable, the withdrawal, the sign-in decision), `internal/switching` (the
  switch of a parked Fable store that a withdrawal makes), `internal/reporting` (status, list, the
  account snapshot, the linked sessions), `internal/oauth`, `internal/store` and
  `internal/credstore` (the end of a sign-in, the backup, the unclaimed logins), `internal/cclock`
  (the wait for a token refresh), `internal/cli` (the sign-in command, the Mythos placement, `login
  --list`, `cvp`, `auto status`, `models --list`, the terminal menu, the facades), `internal/web`
  (the row).
- The tests `TestDisablePreservesInUseStoresAndRetries` (renamed
  `TestDisableMovesLoginsUnderSessionsUnlessTheRegistryIsUnreadable`),
  `TestScheduledWithdrawalAfterLastClientExits` and `TestDisableActiveHint` hold today's rule and
  today's line, and change with them.
- The dashboard and the TUI disable through the same function, so they move the logins too.
- Not touched: the Codex and agy account stores, which have their own disabled flag.
