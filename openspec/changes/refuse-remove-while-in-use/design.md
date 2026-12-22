# Design

## Context

`RemoveAccount` calls the shared live-session guard (`EnsureNoLiveSession`) twice, before the
confirmation and again inside the roster lock. `move`, `swap`, `add --slot` and the deletion of
account files call the same guard. It reads the account's former session profile, the claims and
session groups of older versions, and the live processes of the default profile, these only where the
configuration file names the account's address.

The deletion runs inside one span that holds the roster lock and, when the account owns the Fable
store's login, the Fable state lock and the Fable store's locks. That span empties the Fable store,
deletes the saved logins and the Mythos login's credentials, writes the roster, forgets the
model-list answer, ends the quota history and clears a Mythos selection that named the account. It
touches neither the usage cache nor an auto-switch state file.

What says today who uses a login:

- `FableStoreBusy` goes through the live processes of the default profile and passes over those whose
  session record names another login. A process without a record, an open IDE included, counts. The
  reader record of a recovered store is read beside it. A start holds no login since v0.36.0; one
  that prepares a parked or recovered store registers its own process as a reader.
- `LinksOnLogin` lists the live launch links on a login, also those whose session has no record yet.

The Mythos state file holds no quarantine entries, only the last choice made by hand, by number.

## Goals / Non-Goals

**Goals:** no removal under a running session; nothing left that a later account with the same
number would inherit.

**Non-Goals:** the shared guard is not changed, so `move`, `swap` and `add --slot` behave as before;
a Mythos login's folder is keyed by identity and does not move with a slot. What `remove` deletes of
the logins stays as it is, and so does the live login of the default profile.

## Decisions

- **A check of its own for `remove`**, called right before the shared guard at both places. Before,
  because a Fable session writes its account into the configuration file: the guard would answer with
  the default profile where the Fable store is meant. It reads
  - the Mythos login: the live links on it;
  - the Fable store, when the account owns its login: the processes `FableStoreBusy` counts, the live
    links on it and the live readers of a recovered store;
  - the default login, when the account owns it: the same list for the default login, and the live
    links on it. The owner is the one a switch backs the live login up for, not the account the
    configuration file names.

  Alternative: extend the shared guard. Rejected: it would stop moves and swaps under Mythos sessions
  that a slot change does not touch.
- **One list of processes**: `FableStoreBusy` becomes "the list is not empty", so the busy check and
  the names in the refusal cannot differ.
- **The active number, the release records of the former session profile, the Mythos selection and the
  Mythos choice made by hand** go inside the span: the roster lock guards the first three, and a
  Mythos switch by hand takes the choice's lock inside it.
- **The rest is cleaned after the span has returned**, one part after the other, each under its own
  lock only: the usage row, the default login's state, the Fable store's state, the parked store's
  ready account. Each reads its file first and takes no lock and
  writes nothing when nothing names the account.
- **A usage row is found by the identity it carries**, not by the number, so it also goes when an
  earlier `move` left it under another number, and an account that took the number meanwhile keeps
  its own. An auto-switch entry goes under the account's number, or with its address where the roster
  gives that number to no account of this address.
- **A usage read under way** does not write the row of the removed account again: the outcome of a
  reservation whose row is gone is dropped, and the plan that follows a reading is written to an
  existing row only.
- **A failed cleanup does not undo the removal** and stops no other part: one warning each, on the
  command and in the log.

### Lock order

A tick, a switch by hand of the Fable store and a removal of the Fable store's account take the
store's state lock, then the roster lock, then Claude Code's locks of that store. A Mythos switch by
hand and every removal take the roster lock, then the Mythos state lock. The locks of the usage cache and of the
model-list answers are innermost. The cleanup after the span holds one lock at a time, so it nests in
no order.

### What stays, and why

- `lastSwitchTo` and its time in the two auto-switch states: they say when the store last switched,
  and a hold after a switch by hand is the store's, not the account's.
- `lastSeenLive` and `lastBlockedWithRoom` there: what the last run saw; the next run writes them.
- Unclaimed logins: copies kept for recovery, whose owner is not certain.
- The chain record of the default login: it goes with the live login, which stays.
- Session records: `session-start` places a session whose record names a removed account anew.
- The ended quota history, without a live binding, until it ages out; the log.

## Risks / Trade-offs

- Between the last check and the deletion a session can still come up → the second check runs
  inside the roster lock, as the shared guard's second call does today.
- A process without a session record may use either login, so a `claude` started without tycswap, or
  an open IDE, stops the removal of the default login's account and of the Fable store's account → the
  refusal names the process.
- A cleanup that fails leaves a record behind → the warning names it; readers ignore an entry of an
  account that left the roster, and a later `add` under that number resets the strike as today.
- An auto-switch run that is judging the account while it is removed can still write its entry → the
  next run drops it.
- A usage pass that read the roster before the removal and reserves the account after it writes a row
  again → readers match a row by identity, so no other account inherits it.
