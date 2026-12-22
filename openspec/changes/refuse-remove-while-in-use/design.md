# Design

## Context

`remove` calls the shared live-session guard twice, before the confirmation and again inside the
roster lock. `move`, `swap`, `add --slot` and the deletion of account files call the same guard.
It reads the account's session profile and the owner of the default profile. The deletion runs
inside one span that holds the roster lock and, when the account owns the Fable store's login, the
Fable store's locks; that span empties the Fable store, deletes the saved logins and the Mythos
login's credentials, writes the roster and forgets the model-list answer. It touches neither the
usage cache nor an auto-switch state file.

Two existing functions say whether the Fable store is in use: its reader record, and the busy
check that the withdrawal of a disabled account's login uses, which also sees a start hold.
The Mythos state file holds no quarantine entries.

## Goals / Non-Goals

**Goals:** no removal under a running session; nothing left that a later account with the same
number would inherit.

**Non-Goals:** the shared guard is not changed, so `move`, `swap` and `add --slot` behave as before;
a Mythos login's folder is keyed by identity and does not move with a slot. The Mythos state file
is not touched. What `remove` deletes of the Mythos login stays as it is.

## Decisions

- **A check of its own for `remove`**, called at the two places where it calls the shared guard:
  linked sessions on the account's Mythos login, and the Fable store's two in-use functions when
  the store is on the account. Alternative: extend the shared guard. Rejected: it would stop moves
  and swaps under Mythos sessions that a slot change does not touch.
- **The cleanup runs after the deleting span has returned**, each part under its own lock: the
  usage row, then the quarantine entry of each of the two state files. Inside the span it would
  nest those locks under the roster lock and the Fable store's locks.
- **The active number is cleared in the roster write of the removal itself.**
- **A failed cleanup does not undo the removal.** It is reported like the model-list answer that
  cannot be forgotten today: a warning on the command and in the log.

## Risks / Trade-offs

- Between the last check and the deletion a session can still come up → the second check runs
  inside the roster lock, as the shared guard's second call does today.
- A cleanup that fails leaves a row behind → the warning names it; a later `add` under that number
  resets the strike as today.
