## ADDED Requirements

### Requirement: A parked Fable store refills from an account that runs Fable

Where the refill of a parked Fable store checks whether an account's plan runs Fable, it SHALL
check the one answer instead: an account for which the answer is yes, whatever decided it, passes.
Every other condition of the refill SHALL stay as it is.

#### Scenario: A forced account

- **WHEN** the Fable store is parked, and an account that runs Fable by force on a plan that does not run Fable passes every other condition of the refill
- **THEN** a Fable start refills the store from that account

#### Scenario: The model list offers no Fable

- **WHEN** the Fable store is parked, and the only account that passes every other condition of the refill has the plan Max and a known model list that offers no Fable
- **THEN** the store is not refilled from it
