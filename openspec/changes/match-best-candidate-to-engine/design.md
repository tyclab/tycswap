# Design

## Context

The scheduled run (`tycswap auto --once`) derives the models that the default login's sessions run
and drops a candidate whose explicit allocation lacks one of them. The looping run and the run
hosted by the dashboard or the TUI derive no session models and drop nobody for an allocation. The
dashboard computes the same session result in every mode but the hosted one, and ranks every
account that is eligible, not quarantined and served by that result; it does not apply the
allocation. For the Fable store it ranks the Fable pool as it is, while the Fable store's run
takes its candidates from that pool less the accounts whose allocation leaves Fable out.

## Goals / Non-Goals

**Goals:** a label names only an account that the run acting on the box would take.

**Non-Goals:** the looping and the hosted run keep taking an account whatever its allocation; that
difference from the scheduled run stays and is named in the proposal. The TUI's "Next best" has no
rank and no label and is not changed.

## Decisions

- **One function holds the allocation rule of the scheduled run**; the run's candidate filter and
  the dashboard's ranking both call it. In the hosted mode no session models exist, so it drops
  nobody and the ranking is today's.
- **The Fable store's next account comes from the function the Fable store's run uses.**
- **A row left out for its allocation stays visible** after the candidates, so the owner sees why
  an account with room is not taken.

## Risks / Trade-offs

- The ranking and the run read the session models at different moments → the label can lag one
  run behind; it follows at the next refresh.
