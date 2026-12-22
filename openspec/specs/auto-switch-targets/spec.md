# auto-switch-targets Specification

## Purpose

Says which accounts the dashboard ranks and labels as the next target of auto-switch for each store.

## Requirements

### Requirement: The dashboard ranks the candidates of the auto-switch run

For the default login, the Auto tab's ranking, the labels "Best candidate" and "next pick" and the
Accounts tab's order "Next best" SHALL be built from the accounts that the auto-switch run acting on
the box would take once the login in use is at its limit. The tray SHALL list these candidates in
the same order.
Source: owner, 2026-12-19: choice "Match engine" ("Best candidate"); the rest: lead's derivation.

#### Scenario: An account allocated to another model

- **WHEN** auto-switch runs as the scheduled run, the sessions on the default login run Opus, and the account that would rank first is allocated to Mythos only
- **THEN** the Auto tab lists that account after the candidates without a rank, and "Best candidate" and "next pick" name the first account the scheduled run would take

#### Scenario: No candidate at all

- **WHEN** nothing stops every switch, and the scheduled run would take no account for the default login
- **THEN** no account carries the "Best candidate" or the "next pick" label

#### Scenario: No session of a known model

- **WHEN** no session recorded as Opus, Fable or Mythos runs on the default login, and the account that would rank first has an explicit model allocation
- **THEN** that account keeps its rank and its labels, as the scheduled run takes it
- Source: lead's derivation: all of it.

#### Scenario: No account is left out

- **WHEN** no account has an explicit model allocation, and no session restricts the default login to accounts that run Mythos
- **THEN** every account with room has a rank, in the order in which the run would take them

#### Scenario: The dashboard hosts the run

- **WHEN** the dashboard hosts the auto-switch run
- **THEN** no account is left out for its model allocation or for a session's model, as the hosted run takes accounts whatever these are

#### Scenario: No scheduler is declared

- **WHEN** the dashboard hosts no run and names no scheduler
- **THEN** no account is left out for its model allocation, as neither the run the dashboard would host nor the looping run applies one; a Mythos session on the default login still restricts the ranking to accounts that run Mythos
- Source: lead's derivation: all of it.

#### Scenario: Something holds every switch

- **WHEN** a switch by hand holds the default login, auto-switch is off, an API-key account is in use, or no managed login is in use
- **THEN** the labels name the account that the run would take without that
- Source: lead's derivation: all of it.

### Requirement: An account left out for a session's model has no rank

An account with room that the run leaves out for its model allocation, or because it does not run a
session's model, SHALL follow the candidates without a rank or a label. A row that says why its
account is blocked SHALL keep its words and its rank.
Source: lead's derivation from the owner's choice "Match engine", 2026-12-19.

#### Scenario: Sessions of two models

- **WHEN** auto-switch runs as the scheduled run, an Opus and a Fable session run on the default login, whether the Fable store is usable or not, and the account that would rank first is allocated to only one of the two
- **THEN** that account is listed after the candidates without a rank and a label

#### Scenario: An account that does not run a session's model

- **WHEN** the scheduled run restricts the default login to accounts that run Mythos because of a Mythos session on it, and an account with room does not run Mythos
- **THEN** that account is listed after the candidates without a rank and a label

#### Scenario: A left-out account at its limit

- **WHEN** an account that the scheduled run leaves out for its allocation is at its limit
- **THEN** its row says "at limit" and keeps its rank among the accounts at their limit

#### Scenario: A blocked account beside a left-out one

- **WHEN** one account with room is left out for a session's model, and others are quarantined, to be signed in again or of unknown usage
- **THEN** the rows of the others say so and keep their ranks after the accounts at their limit

### Requirement: The dashboard names the Fable store's next account as its run would take it

The account that the dashboard names as next for the Fable store SHALL be the one that the Fable
store's auto-switch run would take once the Fable login in use is at its limit.
Source: lead's derivation from the owner's choice "Match engine", 2026-12-19.

#### Scenario: The account with the most Fable room is allocated to Opus only

- **WHEN** the account with the most Fable room is allocated to Opus only and another account with Fable room is allocated to Fable
- **THEN** the dashboard names the account allocated to Fable as next for the Fable store

#### Scenario: No account is left

- **WHEN** every other account with Fable room is allocated away from Fable
- **THEN** the dashboard says that there is no account to take next for the Fable store

#### Scenario: No allocation

- **WHEN** no account has an explicit model allocation
- **THEN** the dashboard names the first account in the order of the Fable store's run, and none is left out for an allocation
