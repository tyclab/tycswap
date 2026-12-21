## RENAMED Requirements

- FROM: `### Requirement: An enabled OAuth account that can start or runs Mythos can hold an own login`
- TO: `### Requirement: An OAuth account that can start or runs Mythos can hold an own login`

## MODIFIED Requirements

### Requirement: An OAuth account that can start or runs Mythos can hold an own login

`tycswap login ID --lineage mythos` SHALL sign in the own login of an OAuth account, disabled or
not. It SHALL refuse, before a browser opens, one that does not run Mythos and whose known model
list has neither Fable nor Mythos. Only an account that runs Mythos SHALL have it offered, selected,
ranked or used as a Mythos login.
Source: owner, 2026-12-20: "then of course only fable"; 2026-12-21: "As v0.32.2"; 2026-12-19:
"Allow, store only"; refusal: lead's derivation, v0.32.2's `DecideSignIn`.

#### Scenario: An account that offers Fable and not Mythos

- **WHEN** the owner signs in the own login of an enabled OAuth account whose model list offers Fable and not Mythos
- **THEN** the sign-in is stored and the account can take a start

#### Scenario: An account whose model list offers neither model

- **WHEN** the owner asks for the own login of an enabled OAuth account whose known model list offers neither Fable nor Mythos and that does not run Mythos by a force
- **THEN** the command fails before a browser opens and no login is stored

#### Scenario: The terminal menu offers the sign-in

- **WHEN** the owner opens the terminal menu's sign-in of an own login while the roster holds an enabled OAuth account whose model list offers Fable and not Mythos
- **THEN** the menu offers that account

#### Scenario: Not offered as a Mythos login

- **WHEN** an account that does not run Mythos holds a signed-in own login
- **THEN** the dashboard and the tray offer no Mythos switch to it, `tycswap switch --store mythos ID` refuses it, and no Mythos session is placed on it

#### Scenario: An API-key account

- **WHEN** the owner asks for the own login of an API-key account
- **THEN** the command fails before a browser opens and no login is stored

#### Scenario: A disabled account that runs Mythos

- **WHEN** the owner asks for the own login of a disabled OAuth account that runs Mythos
- **THEN** the sign-in is accepted

#### Scenario: A disabled account that does not run Mythos

- **WHEN** the owner signs in the own login of a disabled OAuth account that does not run Mythos and whose model list offers Fable or is unknown
- **THEN** the sign-in is accepted and stored, the login is not offered as a Mythos login, and the account takes no start while it is disabled

#### Scenario: The terminal menu offers the sign-in of a disabled account

- **WHEN** the owner opens the terminal menu's sign-in of an own login while the roster holds a disabled OAuth account that runs Mythos or whose model list offers Fable
- **THEN** the menu offers that account
