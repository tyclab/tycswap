## MODIFIED Requirements

### Requirement: The Fable answer reads no stored login

The recorded plan SHALL be the roster entry's `plan` field where it has one, also an empty one; else
the plan in the live configuration where that names the account's address and organization, else in
the one saved for the account. The answer SHALL NOT read a stored login's credentials.
Source: the lead's design; a plan only the stored login names counts as unknown: owner, 2026-12-21:
choice "Accept"; "has not ended" in the last scenario: owner, 2026-12-19: choice "No new placement".

#### Scenario: The plan comes from the roster

- **WHEN** an account without a known model list has the plan Ultra in its roster entry and its stored login cannot be read
- **THEN** it runs Fable; the reason is the plan

#### Scenario: An entry with an empty plan

- **WHEN** an account without a known model list has an empty `plan` field in its roster entry and Fable is not forced for it
- **THEN** the answer is unknown, whatever its stored login's credentials name

#### Scenario: Auto-switch and the list agree

- **WHEN** an account without a known model list has the plan Ultra in its roster entry, is enabled, holds a signed-in Fable login that has not ended and no rejection is recorded for it
- **THEN** the auto-switch run of the Fable store counts it as a candidate and `list` marks it with "(Fable)"
