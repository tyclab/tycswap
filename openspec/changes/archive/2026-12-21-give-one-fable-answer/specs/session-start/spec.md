## ADDED Requirements

### Requirement: A parked Fable store refills from an account that runs Fable

The refill of a parked or recovered Fable store SHALL admit an account only where the one answer of
`model-eligibility` is yes, by a list, a plan or a force, and ask nothing else about its plan. That
force lets no Fable session come up on the account's own login.
Source: owner, 2026-12-19: "Allow forced"; a recovered store: lead's derivation (both use the same
function); the last sentence: derived from B6 (owner, 2026-12-19) and his "no force prohibits start"
(2026-12-20).

#### Scenario: A forced account

- **WHEN** the Fable store is parked, an account that runs Fable by a force on a plan that does not run Fable passes every other condition of the refill, no other account does, and a start account that runs Fable without a force can take the start
- **THEN** a Fable start refills the store from the forced account, and the process comes up on the start account's own login

#### Scenario: The model list offers no Fable

- **WHEN** the Fable store is parked, the only account that passes every other condition of the refill has the plan Max and a known model list that offers no Fable, Fable is not forced for it, and a start account that runs Fable without a force can take the start
- **THEN** the start is refused, and the store stays parked and empty

## MODIFIED Requirements

### Requirement: A Fable session comes up only on an account that runs Fable without a force

A Fable session's start SHALL take only a start account that runs Fable without a force: its model
list offers Fable, or is not known and its plan runs Fable. Where none can take the start, or
`--account N` names another account, the start SHALL be refused before the launch as any refused
start.
Source: derived from B6 (owner, 2026-12-19: "use opus is definitvl not one om em") and his "no
force prohibits start" (2026-12-20); the plan fallback: lead's derivation, v0.32.2's
`FableEntitlement`.

#### Scenario: A start account whose model list offers Fable can take the start

- **WHEN** a Fable session starts, the first start account in roster order can take the start and its model list does not offer Fable, and the second can take it and its model list offers Fable
- **THEN** the process comes up on the second account's own login

#### Scenario: A model list that is not known

- **WHEN** a Fable session starts and the one start account that can take the start has no known model list and a plan that runs Fable
- **THEN** the process comes up on that account's own login

#### Scenario: The account that runs Fable needs its sign-in

- **WHEN** a Fable session starts without `--account`, start accounts that do not run Fable without a force can take the start, and the one enabled start account that runs Fable without a force holds no signed-in own login
- **THEN** nothing is launched, the exit code is 1, and the line names `tycswap login ID --lineage mythos` for that account

#### Scenario: Only marked accounts offer Fable

- **WHEN** a Fable session starts without `--account` and every account that runs Fable without a force carries the mark, even if a disabled unmarked account that does not run Fable exists
- **THEN** nothing is launched, the exit code is 1, and the line names `tycswap start --allow ID` for the first Fable-eligible account

#### Scenario: No account runs Fable without a force

- **WHEN** a Fable session starts, no account runs Fable without a force, none runs it by a force and none that can take the start has an unknown answer
- **THEN** nothing is launched, the exit code is 1, and the line says that no start account runs Fable without a force and names `tycswap add --login`

#### Scenario: Only unknown answers

- **WHEN** a Fable session starts without `--account`, no account runs Fable without a force, none that can take the start runs it by a force, and an account that can take the start has an unknown answer
- **THEN** nothing is launched, the exit code is 1, and the line says of the first such account in roster order that it has no known model list, and names `tycswap cvp --check ID` for it

#### Scenario: The only start account for Fable runs it by a force alone

- **WHEN** a Fable session starts, one start account can take a start and runs Fable by a force while its model list does not offer Fable, and no other account runs Fable without a force
- **THEN** nothing is launched, the exit code is 1, and the line says that this account runs Fable by a force alone, that a force does not stand in for a Fable start, and names `tycswap add --login`

#### Scenario: --account names an account whose model list does not offer Fable

- **WHEN** a Fable session starts with `--account N`, and N can take a start and its model list does not offer Fable, no force being set
- **THEN** nothing is launched, the exit code is 1, and the line says that the model list of Account-N does not offer Fable

#### Scenario: --account names an account with unknown model list and non-Fable plan

- **WHEN** a Fable session starts with `--account N`, N has no known model list, its plan does not run Fable, and no Fable force is set
- **THEN** nothing is launched, the exit code is 1, and the line says that Account-N's plan does not run Fable

#### Scenario: --account names an account that runs Fable by a force alone

- **WHEN** a Fable session starts with `--account N`, and N can take a start and runs Fable by a force while its model list does not offer Fable
- **THEN** nothing is launched, the exit code is 1, and the line says that Account-N runs Fable by a force alone and that a force does not stand in for a Fable start
