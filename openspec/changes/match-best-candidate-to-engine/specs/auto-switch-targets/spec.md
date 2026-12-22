## Purpose

Says which accounts the dashboard ranks and labels as the next target of auto-switch for each store.

## ADDED Requirements

### Requirement: The dashboard ranks the candidates of the auto-switch run

For the default login, the Auto tab's ranking, the labels "Best candidate" and "next pick" and the
Accounts tab's order "Next best" SHALL be built from the accounts that the auto-switch run acting on
the box would take once the login in use is at its limit. An account with room that this run leaves
out SHALL follow them, without a rank or a label.
Source: owner, 2026-12-19: choice "Match engine" ("Best candidate"); the rest: lead's derivation.

#### Scenario: An account allocated to another model

- **WHEN** auto-switch runs as the scheduled run, the sessions on the default login run Opus, and the account that would rank first is allocated to Mythos only
- **THEN** the Auto tab lists that account after the candidates without a rank, and "Best candidate" and "next pick" name the first account the scheduled run would take

#### Scenario: Sessions of two models

- **WHEN** auto-switch runs as the scheduled run, an Opus and a Fable session run on the default login, whether the Fable store is usable or not, and the account that would rank first is allocated to Opus only
- **THEN** that account is listed after the candidates without a rank and a label
- Source: lead's derivation: all of it.

#### Scenario: An account that does not run a session's model

- **WHEN** the scheduled run restricts the default login to accounts that run Mythos because of a Mythos session on it, and an account with room does not run Mythos
- **THEN** that account is listed after the candidates without a rank and a label
- Source: lead's derivation: all of it.

#### Scenario: A left-out account at its limit

- **WHEN** an account that the scheduled run leaves out for its allocation is at its limit
- **THEN** its row says "at limit" and keeps its rank among the accounts at their limit
- Source: lead's derivation: all of it.

#### Scenario: No candidate at all

- **WHEN** the scheduled run would take no account for the default login
- **THEN** no account carries the "Best candidate" or the "next pick" label

#### Scenario: No session of a known model

- **WHEN** no session recorded as Opus, Fable or Mythos runs on the default login, and the account that would rank first has an explicit model allocation
- **THEN** that account keeps its rank and its labels, as the scheduled run takes it
- Source: lead's derivation: all of it.

#### Scenario: No account is left out

- **WHEN** no account has an explicit model allocation, and no session restricts the default login to accounts that run Mythos
- **THEN** the ranking, the labels and the order are the same as before this change

#### Scenario: The dashboard hosts the run

- **WHEN** the dashboard hosts the auto-switch run
- **THEN** the ranking, the labels and the order are the same as before this change

#### Scenario: Something holds every switch

- **WHEN** a switch by hand holds the default login, or auto-switch is off
- **THEN** the labels name the account that the run would take without that
- Source: lead's derivation: all of it.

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
- **THEN** the dashboard names the same next account as before this change
