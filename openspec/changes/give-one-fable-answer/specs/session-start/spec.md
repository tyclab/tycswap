## ADDED Requirements

### Requirement: A parked Fable store refills from an account that runs Fable

The conditions of the refill of a parked or recovered Fable store SHALL admit an account only where
the one answer of `model-eligibility` says that it runs Fable, whatever decided it: a model list, a
plan or a force. They SHALL ask nothing else about its plan. A force that lets an account refill the
store lets no Fable session come up on its own login.
Source: owner, 2026-12-19: choice "Allow forced"; the last sentence: derived from B6 (owner,
2026-12-19) and his "no force prohibits start" (2026-12-20).

#### Scenario: A forced account

- **WHEN** the Fable store is parked, an account that runs Fable by a force on a plan that does not run Fable passes every other condition of the refill, no other account does, and a start account that runs Fable without a force can take the start
- **THEN** a Fable start refills the store from the forced account, and the process comes up on the start account's own login

#### Scenario: The model list offers no Fable

- **WHEN** the Fable store is parked, the only account that passes every other condition of the refill has the plan Max and a known model list that offers no Fable, Fable is not forced for it, and a start account that runs Fable without a force can take the start
- **THEN** the start is refused, and the store stays parked and empty
