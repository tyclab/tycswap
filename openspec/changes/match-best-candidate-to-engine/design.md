# Design

## Context

The scheduled run (`tycswap auto --once`) derives the models that the default login's sessions run
and drops a candidate whose explicit allocation lacks one of them (`scheduledDefault`,
`internal/cli/auto.go`). The looping run and the run hosted by the dashboard or the TUI derive no
session models and drop nobody for an allocation. The dashboard (`autoFacade.ranking`,
`internal/cli/webfacades.go`) computes the same session result in every mode but the hosted one,
and ranks every account that is eligible, has nothing held against its default login, has not ended
and is served by that result; it does not apply the allocation. For the Fable store it ranks the
Fable pool (`reporting.FablePool`), while the Fable store's run takes its candidates from that pool
less the accounts whose allocation leaves Fable out (`reporting.FableSwitchable`).

The page (`rankCandidates`, `internal/web/static/app.js`) puts the accounts of `auto.ranking` first
and gives every other account with room a rank and "eligible", the first row "next pick".

The dashboard already leaves out, as the run does: a disabled account, an API-key account, one
without a saved login, one held by a former session profile, a login that was rejected, has ended
or is in an identity conflict, an account whose usage is unknown or at a limit, one without a
counted model window, and the account in use. It already orders by the Fable reserve and the Opus
share as the run does. The no-start mark plays no part in either.

## Goals / Non-Goals

**Goals:** a label names only an account that the run acting on the box would take once the login
in use is at its limit.

**Non-Goals:**

- The looping and the hosted run keep taking an account whatever its allocation; that difference
  from the scheduled run stays and is named in the proposal.
- The TUI's "Next best" has no rank and no label and is not changed.
- A move before the limit has further conditions: a minimum improvement over the login in use, a
  hand-over only to an account below every threshold, an earlier reset for Opus alone. It can pass
  over the labelled account for another one. So can the move off a rejected Fable login, which
  orders by room, and the withdrawal of a disabled account's login, which has an order of its own.
  The labels do not follow these.

## Decisions

- **One function holds the allocation rule of the scheduled run**; the run's candidate filter and
  the dashboard's ranking both call it with the session result. The hosted mode has none, so it
  drops nobody and the ranking is today's.
- **Allocations count only beside a declared scheduler** (`TYCSWAP_AUTO_MANAGED_BY`). Where the
  dashboard hosts nothing and names none, the runs that can act are the one it would host, a loop
  and the TUI's, and none applies an allocation. The restriction to accounts that run Mythos was
  applied to the ranking in that state before this change and still is.
- **The Fable store's next account comes from the function the Fable store's run uses**, in every
  mode, since only `auto --once` runs it.
- **The page needs no new key.** An account with room that is missing in `auto.ranking` is one the
  run leaves out for a session's model. Its row stays visible after the candidates with a dash for
  rank and verdict; the tooltip of the dash says why. A row that already says why it is blocked
  ("at limit", "quarantined", a sign-in) keeps its words and its rank.
- **What stops every switch hides no label:** auto-switch turned off, the cooldown after a switch by
  hand, an API-key account in use and no managed login in use. The labels name the account the run
  would take without that. The cooldown after an automatic switch does not hold a move at the limit.
- **The tray keeps the dashboard's order**: both read `auto.ranking`.

## Risks / Trade-offs

- The ranking and the run read the session models at different moments → the label can lag one
  run behind; it follows at the next refresh.
- The run can find at the switch that a login cannot be used (a refresh the server rejects, or one
  that fails for the network) and take the next account; no list can know that before.
