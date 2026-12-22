# Design

## Context

- **Strike.** A usage fetch that the server rejects adds a strike to the account's usage row. A
  row with a strike is not fetched again; a successful fetch resets the strike.
- **Entries.** The auto-switch run of the default login, the move of the idle default login for an
  Opus session, and the run of the Fable store write a rejection entry into their store's state
  file through one package function that takes the state lock itself. A real run removes an entry
  once the account's stored login differs from the one the entry names. Both states can also hold
  entries for an identity conflict.
- **Readers.** Seven places outside the auto-switch package read the entries as they are: the
  switch by strategy, the Auto tab's ranking and its quarantine list, the TUI, the policy pool, the
  withdrawal target (which also refills a parked Fable store) and the keep-alive of Fable logins.
  The account rows, the Fable pool, the Auto tab's Fable list and the Fable sign-in list read them
  through a filter that leaves out an entry whose login was replaced. Two readers in
  `internal/store` compare an entry's fingerprint with one login: whether the Fable store is
  usable, and `keepsStored`, which decides whether a stored login gives way to the one in use.
  The strike has its own readers: the collector, the rows, the catalog check, the import, the
  retired session profiles, the fallback of a Mythos session to the default login.
- **Where a new login is stored.** Five places reset the strike: two in `add`, two in `add-token`,
  one in the import. None removes an entry, and the Fable login's store path resets nothing.
- **Renewal.** Signing in the login of the account the default login is on stores the new login
  and then installs it with a forced switch. For a disabled account it is stored only.
- **Mythos.** The Mythos placement already sets the default login's strike aside for its own
  choice, but ranks on the cached usage. tycswap never refreshes a Mythos login.
- **Starts.** A start switches no shared login. The one switch a session makes is the hook's move
  of the idle default login for an Opus session; it reads the entries and the strike.
- **Locks.** The auto-switch run and a switch by hand take a store's state lock before the roster
  lock.

## Goals / Non-Goals

**Goals:** one read that every reader uses; a new login clears its rejection where it is stored.

**Non-Goals:** no auto-switch state file changes its format and no entry is migrated. What
auto-switch does with a rejected login that is in use stays: the store or the sessions move, and
with no target the Fable store is emptied. The one sign-in notice stays. Identity-conflict entries
are not removed by a sign-in; a real run releases them as today.

## Decisions

- **The rejection is cleared at its origin.** The five places that reset the strike, and the store
  path of a Fable login, also remove the account's rejection entry from that store's state. The
  filter alone would not do: it keeps an entry while the login file in use still names the old
  login, which would refuse the renewal's own forced switch.
- **The removal runs after the storing call has released the roster lock and before a switch puts
  the login to use**, under the state file's own lock, so it keeps the run's lock order. For
  a disabled account nothing follows it. The Fable store that is on the account takes its renewed
  login in the hold that stores it, as before; the entry then names neither login and stands for
  no reader until it is removed right after. A state file without such an entry is neither locked nor
  written. A removal that fails is logged; the sign-in stands. A switch by hand that first stores an
  unmanaged login in use holds the state lock already, so it removes the entry inside that hold.
- **A strike names no login**, so it ends with the login that drew it. Storing the login in use
  resets the strike where it is another login than the stored one, as after `/login` inside a
  session; a dead one draws it again at its next read. Storing a new login also writes the time
  into the usage row (`loginStoredAt`), and a failure of a read that began before that time is
  dropped, also where the row had no strike yet. Another reader's claim drops nothing: a read can
  outlast its claim of ten seconds, and its failure has to back the account off. Codex and Agy
  record through the same function; an Agy sign-in writes the time too.
- **A later sign-in stays stored.** `keepsStored` lets the stored login give way only to an entry
  that names that stored login. The entry removed at a sign-in named the replaced login, so
  removing it cannot make the new login give way: the login in use, when it leaves, goes to the
  unclaimed logins as `disabled-accounts` says. A new entry that names the new login still lets it
  give way.
- **One function**, in `internal/store`, which `internal/switching`, `internal/lifecycle`,
  `internal/reporting` and `internal/cli` import. It returns per account whether a login of one
  kind is rejected by the account's own signals, held by an identity conflict, or in use in a
  store whose login file holds no tokens. It reads the entries through the filter: an entry about
  a replaced login says nothing about the account's login. The readers that take an entry of
  either kind as "do not choose" keep doing so through it. `keepsStored` and the check of the
  Fable store's own login ask about one given login; they use the same file's read of the entries.
- **The auto-switch package keeps its own read** of the state it owns: it cannot import
  `internal/store`. A real run first removes the entries that name another account, no login, or a
  login that is no longer the stored one; a dry run passes over the same entries and removes none.
  Its effect differs from the function's in two cases: an entry that names the login in use, but no
  longer the stored one, and an entry that names no login stand for the function until the next
  real run removes them. The choice of a Mythos target asks the login file itself, which is the
  only signal a Mythos login has. The move of the idle
  default login gets its candidates from a caller that asked the function. A strike reaches the
  package as usage it cannot rank on.
- **The switches by hand ask for the account's own signals only.** A store's login file without
  tokens is what a switch repairs, so it does not refuse one. The dashboard row hides its two
  switches by the same answer, which its login state carries as `rejected`.
- **Usage with another login.** For an account whose default login is rejected, the collector
  fetches with its Fable login, else its Mythos login, through a reservation of its own, since the
  usual one skips a row with a strike, and records the numbers through a call that leaves the
  strike alone. The entry it returns still carries the sign-in state, so every reader of the
  default login sees a rejected login; a mark on it says that the numbers are another login's, and
  a reader for the Fable store or a list takes the numbers. For the login in use a strike or a
  login file without tokens changes the read, an entry does not: it can name the stored login while
  a newer one is in use. A rejected fetch with the Fable login
  writes the Fable store's entry through the existing function; one with the Mythos login records
  nothing.
- **Refreshes.** An expired Fable login is refreshed through the guarded calls the Fable run uses,
  so one that a session holds is left to Claude Code. A Mythos login is read only while its access
  token lasts.
- **Scheduled reads.** The run of the default login polls no account it cannot choose. A scheduled
  run with auto-switch on therefore reads one due account with a rejected default login itself,
  before the runs of the Fable store and of the Mythos login. An error there stops neither.

## Risks / Trade-offs

- The usage answer is assumed to be the account's, whichever of its logins asks → measured on the
  live box on 2026-12-22 (v0.38.0) for one account: tycswap, asking with its default login, showed
  5h 17 % and 7d 37 %; two sessions on its Fable login showed 5h 16 to 17 % and 7d 36 %.
- A usage fetch with the Fable or Mythos login counts against that login's rate limit → it runs
  only while the default login is rejected.
- A Mythos login that no session has used for hours has an expired access token → its account's
  usage goes stale until a session refreshes it.
- A forced switch no longer installs a rejected stored login → the refusal names the sign-in.
- A disabled account's rejected Fable login can still be in the store after its new login was
  stored; its entry is gone then → the next refresh of the login in use records it again, and the
  withdrawal moves it.
- The model catalog's check refreshes a stored login too and records a refusal without a claim → a
  sign-in stored between that refusal and its record gets a strike it did not draw; the next
  sign-in or `add` ends it. A usage read does not: it never refreshes the old login in use while
  the renewed one is stored, and its failure is dropped when a login was stored after it began.
- Claude Code rotates a login in use, and storing the rotated one ends a read under way like a new
  login → one failure of another process's read can be lost; the next read records its own.
