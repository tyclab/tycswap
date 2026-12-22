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

**Non-Goals:** the shared guard is not changed for `move`, `swap` and `add --slot`, which behave as before;
a Mythos login's folder is keyed by identity and does not move with a slot. What `remove` deletes of
the logins stays as it is, and so does the live login of the default profile.

## Decisions

- **A check of its own for `remove`**, called right before the shared guard at both places. It reads
  - the Mythos login: the live links on it, and the live processes of the default profile whose
    session record names it;
  - the Fable store, when the account owns its login: the live links on it, the live readers of a
    recovered store and the processes `FableStoreBusy` counts;
  - the default login, when the account owns it: the live links on it and the same list for the
    default login.

  A process whose own live link is on another login is left out: the link is what it runs on. So is a
  process known only from an IDE lock: a Claude process an IDE starts is in the session list by
  itself. `FableStoreBusy` keeps both.

  Alternative: extend the shared guard. Rejected: it would stop moves and swaps under Mythos sessions
  that a slot change does not touch.
- **Whose the default login is**: the account a switch backs it up for (`ResolveOwnerSlot`). That
  names none where the configuration file names an address outside the roster, which a removal itself
  can leave behind. `remove` then asks the saved default logins and the chain record. Where neither
  they nor the profile endpoint name the owner, it is only assumed: the last install or the account
  the configuration file names, and the active one where the profile holds a login at all. An active
  account with a base URL counts too: it keeps no login there, and its sessions run on the default
  profile all the same. The login counts for each of them, and the refusal says that its owner is not
  known. `ResolveOwnerSlot` stays: switches depend on it.
- **The refusal says what frees the login**, the switch first, since it ends no session, but no switch
  in a state that refuses it for every account; it then names only the end of what uses the login:
  - The default login cannot be switched under a session while no account can be read from the
    configuration file, nor where the profile holds no readable login to save. An account with a base
    URL keeps none there and can be switched.
  - The Fable store cannot be switched while readers of a recovered one are recorded: a live one keeps
    the login, and an ended one does while any session may use the store. The configuration file does
    not matter to this switch.

  For a session with a link of its own the switch is enough. For a process without one the switch of the
  Fable store alone may not be: the second step still asks for a proof for its other logins.
- **One list of processes**: `FableStoreBusy` becomes "the list is not empty", and `remove` leaves out
  of the same list what its own rule does not count.
- **For `remove` the shared guard's default-profile part goes.** It refuses under any process of the
  default profile where the configuration file names the account or cannot be read. A Fable session
  writes its account there, so the switch the refusal names would not free the account. `remove` asks
  by login instead. The guard's other parts (the former session profile, the claims and session
  groups of older versions) stay, at both places and at the deletion of the files.
- **Where that part refused, `remove` asks for a proof.** While the configuration file names the
  account's address, or no account can be read from it, a second step follows the first:
  - Only a live link of its own proves which login a process is on. A session record does not: it names
    a session, and two processes can run one session on two logins. Nor does a link to a folder that is
    none of the logins' own path, such as the default profile reached through a symlink.
  - A session whose link is on another account's Mythos login stops nothing. One on the default login or
    the Fable store does, unless a saved login, the chain record or the profile endpoint proves that
    login to be another account's. A store without a login has no known owner.
  - A process without a link may be on any of the three logins. It stops the removal unless both shared
    logins are proven to be other accounts' and the account has no Mythos login.

  It costs removals without a proven use: a `claude` started without tycswap stops the removal of the
  account the configuration file names, if that has a Mythos login or one of the shared logins is not
  proven to be another's, also on a box without any Fable login. Where the default login
  can be switched, as above, a switch to another account ends it, since it writes that one into the
  file. Where it cannot, only the end of the process does.

  Alternatives: a process's start environment, which names its login but holds secrets; a record that
  names its process, which changes what other callers read. Both are more than a rare refusal costs.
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
  gives that number to no account of this address; a recovery file goes by the same rule.
  Under another number than the account's, neither goes while an account left has the same address, as
  one in another organization does: a recovery file can be the only copy of its login.
- **A failure count, a hold and a Mythos choice made by hand carry a number only.** They go under
  every number no account has, which takes those an earlier `move` left; a hold under another number
  stays while an account left has the same address.
- **The Mythos state file is removed, not emptied**: it holds nothing but the choice, and one without
  a choice reads as damaged.
- **A usage read under way** does not write the row of the removed account again: the outcome of a
  reservation whose row is gone is dropped, and a plan is made only for a row that is there.
- **A file that cannot be read may still name the account**, so the cleanup of the usage cache and of
  the auto-switch states reports it. Every other reader still takes such a file as empty.
- **A failed cleanup does not undo the removal** and stops no other part: one warning each, on the
  command and in the log. The dashboard and the terminal UI show no warning; the log has it.
- **A switch that stays without an active account** says "the current login" in the number's place.

### Lock order

A tick, a switch by hand of the Fable store and a removal of the Fable store's account take the
store's state lock, then the roster lock, then Claude Code's locks of that store. A Mythos switch by
hand and a removal that ends its choice take the roster lock, then the Mythos state lock. The locks
of the usage cache and of the model-list answers are innermost. The cleanup after the span holds one
lock at a time, so it nests in no order.

### What stays, and why

- `lastSwitchTo` and its time in the two auto-switch states: they say when the store last switched,
  and a hold after a switch by hand is the store's, not the account's.
- `lastSeenLive`, `lastBlockedWithRoom` and `lastFableRoomWithoutLogin` there: what the last run saw.
  The next run writes them, while auto-switch runs; until then they only hold back a repeated report.
- A failure count, a hold or a Mythos choice made by hand under a number another account has: `move`
  and `swap` do not carry these records, so after one they can stand under the wrong account. The
  removal cannot tell and leaves them.
- Unclaimed logins: copies kept for recovery, whose owner is not certain.
- The chain record of the default login: it goes with the live login, which stays.
- Session records: `session-start` places a session whose record names a removed account anew.
- The ended quota history, without a live binding, until it ages out; the log.

## Risks / Trade-offs

- A session moved by the hook, `tycswap use`, a switch or an auto-switch run between the last check
  and the deletion → the second check runs inside the roster lock, which each of them takes. A start
  takes no lock: one that chose the account's login before the removal can still link to it after the
  second check. It then comes up on a login without credentials. The window is short; the start path
  is not changed here.
- A client started inside a session on the account's Mythos login that outlives that session has no
  link of its own. It is not seen while the configuration file names another account, and its login is
  then deleted under it.
- While the configuration file names another account a session record is believed, as before this
  change. A process that runs a session another process has recorded, or that an earlier run recorded on
  another login, is then taken for one on the recorded login.
- A launch linked to the default profile by another path, as through a symlink, that no session list has
  yet is not seen, and the removal goes through, as before this change → it ends when Claude Code
  registers the session.
- The owner of the default login or of the Fable store's is not known, as after a sign-in by hand, and
  the configuration file names another account since → the removal of the account that signed in goes
  through under its session, as before this change.
- Somebody signs in as the account inside a session on another account's Mythos login → the removal
  goes through under it: the folder says whose the login is. The login in that folder is not deleted.
- An API-key account is live and the configuration file names an OAuth account → that one's removal is
  refused beside any session on the default login, as before this change: a saved key proves no owner.
- Two accounts share an address, one leaves a recovery file under its old number, and the other, which
  has no saved default login, gets that number by `move` or `swap` → removing the other takes the file,
  whose name does not say whose it is. With a saved login the `move` or `swap` itself has dropped the
  file, as before this change.
- A process without a session record may use either login, so a `claude` started without tycswap stops
  the removal of the default login's account and of the Fable store's account until its status line
  has recorded it, then of the default login's alone, beside what the second step stops → the refusal
  names the process and says that it only may use the login.
- A cleanup that fails leaves a record behind → the warning names it; readers ignore an entry of an
  account that left the roster, and a later `add` under that number resets the strike as today.
- An auto-switch run that is judging the account while it is removed can still write its entry → the
  next run drops it.
- What read the roster before the removal can write a usage row after it: a pass that reserves the
  account or records why it skipped it, a model-catalog read that records a refused refresh, and a
  poll marked due (`MarkUsageDue`) → readers match a row by identity, so no other account inherits it.
