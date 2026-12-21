# Design

## Context

- **Strike.** A usage fetch that the server rejects adds a strike to the account's usage row. A
  row with a strike is not fetched again, and a successful fetch resets the strike.
- **Entries.** The auto-switch run of the default login and the run of the Fable store write a
  rejection entry into their own state file through one package function that takes the state
  lock itself. A real run removes an entry once the account's stored login differs from the one
  the entry names. The default state also holds entries for an identity conflict.
- **Readers.** Seven places outside the auto-switch package read the entries as they are: the
  switch by strategy, the Auto tab's ranking and its quarantine list, the TUI, the policy pool, the
  withdrawal target and the keep-alive of Fable logins. The account rows, the Fable pool and the
  Fable sign-in list read them through a filter that leaves out an entry whose login was replaced.
- **Where a new login is stored.** Five places reset the strike: two in `add`, two in `add-token`,
  one in the import. None removes an entry, and the Fable login's store path resets nothing.
- **Renewal.** Signing in the login of the account the default login is on stores the new login
  and then installs it with a forced switch.
- **Mythos.** The Mythos placement already sets the default login's strike aside for its own
  choice, but takes only targets with known usage.
- **Locks.** The auto-switch run takes a store's state lock before the roster lock.

## Goals / Non-Goals

**Goals:** one read that every reader uses; a new login clears its rejection where it is stored.

**Non-Goals:** no state file changes its format and no entry is migrated. What auto-switch does
with a rejected login that is in use stays: the store or the sessions move, and with no target the
Fable store is emptied. The one sign-in notice stays. Identity-conflict entries stay untouched.

## Decisions

- **The rejection is cleared at its origin.** The five places that reset the strike, and the store
  path of a Fable login, also remove the account's entry from that store's state. Alternative: move
  every reader to the filtered read. Rejected: it changes seven readers to work around a record
  that the storing call can simply remove, and the filter keeps an entry while the login file in
  use still names the old login, which would refuse the renewal's own forced switch.
- **The removal runs after the storing call has released the roster lock and before the stored
  login is installed**, under the state file's own lock, so it keeps the run's lock order.
- **One function** returns, per account and login, whether it is out of use and why: rejected, or
  held by an identity conflict. The readers that take a quarantine entry of either kind as "do not
  choose" today keep doing so through it. It also returns, per account and login, whether its own signals say rejected, and per
  store whether its login file holds no tokens. It lives where `internal/switching`,
  `internal/lifecycle` and `internal/reporting` can call it.
- **The switches by hand ask for the account's own signals only.** A store's login file without
  tokens is what a switch repairs, so it does not refuse one.
- **Usage with another login.** For an account whose row carries a strike, the collector fetches
  with the account's Fable login, else its Mythos login, through a reservation of its own, since
  the usual one skips a row with a strike, and records the numbers through a call that leaves the
  strike alone. The strike keeps meaning "the default login is rejected": a reader for the default
  login gets the sign-in state as today. A reader for the Fable store sets the strike aside and
  reads the numbers, as the Mythos placement already does. A rejected fetch with the Fable login writes the Fable store's
  entry through the existing function; one with the Mythos login records nothing.

## Risks / Trade-offs

- The usage answer is assumed to be the account's, whichever of its logins asks → not proven here;
  the live check after the rollout compares the usage tycswap shows for one account with what a
  session on its Fable login shows.
- A usage fetch with the Fable or Mythos login counts against that login's rate limit → it runs
  only while the default login is rejected.
- A forced switch no longer installs a rejected stored login → the refusal names the sign-in.
