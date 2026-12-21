## Purpose

Says which account runs Fable, what decides it, and where that answer is shown and used.

## ADDED Requirements

### Requirement: One answer says whether an account runs Fable

tycswap SHALL answer whether an account runs Fable by the first of this requirement's scenarios
whose condition holds, in their order, and SHALL name the reason that scenario gives. Every decision
and every list SHALL use that answer and that reason.
Source: owner, 2026-12-19: the step "one Fable answer" of his choice "New order"; v0.36.0 (the order
of the full rule).

#### Scenario: 1, an API-key account

- **WHEN** the account is an API-key account
- **THEN** it does not run Fable; the reason is the API key

#### Scenario: 2, the model list offers Fable

- **WHEN** no earlier scenario holds and the account's stored model list is known and offers Fable
- **THEN** it runs Fable; the reason is the model list, also when Fable is forced for it

#### Scenario: 3, the model list offers no Fable and Fable is forced

- **WHEN** no earlier scenario holds, the stored model list is known and the owner has forced Fable
- **THEN** it runs Fable; the reason is the force

#### Scenario: 4, the model list offers no Fable

- **WHEN** no earlier scenario holds and the stored model list is known
- **THEN** it does not run Fable; the reason is the model list, whatever its plan

#### Scenario: 5, no model list and a plan that runs Fable

- **WHEN** no earlier scenario holds and the recorded plan is Max, Ultra or a name that begins with `max_`
- **THEN** it runs Fable; the reason is the plan, also when Fable is forced for it

#### Scenario: 6, no model list and Fable is forced

- **WHEN** no earlier scenario holds and the owner has forced Fable
- **THEN** it runs Fable; the reason is the force

#### Scenario: 7, no model list and a plan that does not run Fable

- **WHEN** no earlier scenario holds and the recorded plan is Pro or Free
- **THEN** it does not run Fable; the reason is the plan

#### Scenario: 8, nothing is known

- **WHEN** no earlier scenario holds
- **THEN** the answer is unknown, and the account is treated as not running Fable

### Requirement: The Fable answer reads no stored login

The recorded plan SHALL be the roster entry's `plan` field where the entry has one, also an empty
one; else the plan in the live configuration where that names the account's address and
organization, else the plan in the configuration saved for the account. The answer SHALL NOT read
the credentials of a stored login, and SHALL be the same when those cannot be read.
Source: the lead's design of the step "one Fable answer"; that an account whose plan only its stored
login names is unknown until its model list is known: owner, 2026-12-21: choice "Accept".

#### Scenario: The plan comes from the roster

- **WHEN** an account without a known model list has the plan Ultra in its roster entry and its stored login cannot be read
- **THEN** it runs Fable; the reason is the plan

#### Scenario: An entry with an empty plan

- **WHEN** an account without a known model list has an empty `plan` field in its roster entry and Fable is not forced for it
- **THEN** the answer is unknown, whatever its stored login's credentials name

#### Scenario: Auto-switch and the list agree

- **WHEN** an account without a known model list has the plan Ultra in its roster entry, is enabled, holds a signed-in Fable login and no rejection is recorded for it
- **THEN** the auto-switch run of the Fable store counts it as a candidate and `list` marks it with "(Fable)"

### Requirement: Every surface shows the one Fable answer

`list` (the tag "(Fable)"), `list --json` and the dashboard state (`fableCapable`, present and true
only for yes, and `fableBy`), the dashboard's "runs Fable" chip and its tooltip, `cvp`,
`login --list` and the Opus share SHALL show the one answer, and those that name a reason SHALL name the
one reason. `models --list` SHALL name a Fable force only where the force is the reason.
Source: the lead's design of the step "one Fable answer"; that `fableBy` changes from `forced` to
`plan` where the plan already runs Fable, `schemaVersion` staying 2: owner, 2026-12-21: choice
"Accept".

#### Scenario: A plan that runs Fable and no model list

- **WHEN** an account without a known model list has the plan Ultra in its roster entry and Fable is not forced for it
- **THEN** `list` marks it with "(Fable)", `list --json` and the dashboard state carry `fableCapable: true` and `fableBy: "plan"`, and the chip's tooltip names the plan

#### Scenario: Forced, and the plan already runs Fable

- **WHEN** an account without a known model list has the plan Max in its roster entry and Fable is forced for it
- **THEN** `list --json` and the dashboard state carry `fableBy: "plan"`, `cvp` names the plan, and `models --list` names no Fable force for it

#### Scenario: Forced, and the model list offers no Fable

- **WHEN** an account's model list is known and offers no Fable, and Fable is forced for it
- **THEN** `list --json` and the dashboard state carry `fableCapable: true` and `fableBy: "forced"`, `cvp` names the force, and `models --list` names the Fable force for it

#### Scenario: A missing Fable login of an account that runs Fable by plan

- **WHEN** an account without a known model list has the plan Ultra in its roster entry and holds no Fable login
- **THEN** `list --json` and `login --list` carry its Fable login with the status of a missing login, not of one that does not apply

#### Scenario: The Opus share of an account that runs Fable by plan

- **WHEN** an account without a known model list has the plan Ultra in its roster entry and no model allocation
- **THEN** its Opus share counts Fable among the models it serves

### Requirement: The tray shows the Fable cell unless the answer is no

For an account whose usage reports a Fable window, the tray SHALL show the Fable cell when the one
answer is yes or unknown, and SHALL leave it out when the answer is no. An account whose usage
reports no Fable window has no Fable cell, whatever the answer.
Source: the lead's design of the step "one Fable answer".

#### Scenario: The model list offers no Fable

- **WHEN** an account's usage reports a Fable window, its model list is known and offers no Fable, and Fable is not forced for it
- **THEN** the tray shows no Fable cell for it, whatever its plan

#### Scenario: Forced on a plan that does not run Fable

- **WHEN** an account's usage reports a Fable window, it has no known model list, its roster entry has the plan Pro and Fable is forced for it
- **THEN** the tray shows its Fable cell

#### Scenario: Nothing is known

- **WHEN** an account's usage reports a Fable window, it has no known model list, its roster entry names no plan and Fable is not forced for it
- **THEN** the tray shows its Fable cell
