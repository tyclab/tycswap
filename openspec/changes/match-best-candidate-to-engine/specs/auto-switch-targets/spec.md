## Purpose

Says which accounts the dashboard ranks and labels as the next target of auto-switch for each store.

## ADDED Requirements

### Requirement: The dashboard ranks the candidates of the auto-switch run

For the default login, the dashboard's ranking on the Auto tab, its "Best candidate" and "next pick"
labels and the order "Next best" of the Accounts tab SHALL be built from the accounts that the
auto-switch run acting on the box would take at that moment. An account that this run leaves out
for its model allocation SHALL be listed after the candidates, without a rank and without a label.

#### Scenario: An account allocated to another model

- **WHEN** auto-switch runs as the scheduled run, the sessions on the default login run Opus, and the account with the most room is allocated to Mythos only
- **THEN** the Auto tab lists that account after the candidates without a rank, and "Best candidate" names the first account the scheduled run would take

#### Scenario: No candidate at all

- **WHEN** the scheduled run would take no account for the default login
- **THEN** no account carries the "Best candidate" or the "next pick" label

#### Scenario: No allocation

- **WHEN** no account has an explicit model allocation
- **THEN** the ranking, the labels and the order are the same as before this change

#### Scenario: The dashboard hosts the run

- **WHEN** the dashboard hosts the auto-switch run
- **THEN** the ranking, the labels and the order are the same as before this change

### Requirement: The dashboard names the Fable store's next account as its run would take it

The account that the dashboard names as next for the Fable store SHALL be one that the Fable
store's auto-switch run would take at that moment.

#### Scenario: The account with the most Fable room is allocated to Opus only

- **WHEN** the account with the most Fable room is allocated to Opus only and another account with Fable room is allocated to Fable
- **THEN** the dashboard names the account allocated to Fable as next for the Fable store

#### Scenario: No allocation

- **WHEN** no account has an explicit model allocation
- **THEN** the dashboard names the same next account as before this change
