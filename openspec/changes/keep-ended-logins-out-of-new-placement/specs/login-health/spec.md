## ADDED Requirements

### Requirement: A switch by hand to a named account does not take an ended login

A switch by hand that names an account SHALL fail, change nothing and name the sign-in command for
the login concerned when the account's saved login of that kind is past the end date its sign-in
recorded: its default login, with or without force, its Fable login for the Fable store, its Mythos
login for the Mythos login in use. A saved login without an end date never counts as ended, and the
end date of the store's login file SHALL NOT decide it.

#### Scenario: The default login, by name

- **WHEN** the owner switches the default login to another account whose saved default login has ended, with or without force
- **THEN** the switch fails, names the sign-in command for that account's default login, and the default login is unchanged

#### Scenario: The Fable store and the Mythos login

- **WHEN** the owner switches the Fable store, or the Mythos login in use, to an account whose saved login of that kind has ended
- **THEN** the switch fails, names the sign-in command for that login, and nothing is switched

#### Scenario: The account the default login is already on

- **WHEN** the owner switches, without force, to the account the default login is on
- **THEN** the answer is "already on" that account, whatever the state of its login

#### Scenario: The ended login in use is renewed

- **WHEN** the default login is on an enabled account whose login has ended, and the owner signs that login in again
- **THEN** the new login is stored and becomes the login in use

#### Scenario: A login that ends tomorrow, or records no end date

- **WHEN** the owner switches to an account whose saved login ends on a later day, or records no end date
- **THEN** the switch runs as before this change

### Requirement: No choice of a target takes an ended login

Every choice of a target SHALL skip an account whose saved login for that store has ended: a switch
by hand that chooses its target, the three auto-switch runs, the refill of a parked Fable store,
the withdrawal of a disabled account's login, and a start that chooses a start account's own login
or a new Mythos login in use. Skipping SHALL NOT fail the run.

#### Scenario: The switch chooses its target

- **WHEN** the owner runs `tycswap switch` without a target and the next account in order has a saved default login that has ended
- **THEN** that account is skipped with a line that says it needs a sign-in, and the account after it is considered

#### Scenario: Auto-switch

- **WHEN** an auto-switch run looks for a target and the best-ranked account's saved login for that store has ended
- **THEN** it takes the next account, and the run does not fail

#### Scenario: A parked Fable store

- **WHEN** a Fable start would refill a parked Fable store and the only account that could refill it holds a Fable login that has ended
- **THEN** the store is not refilled from it

#### Scenario: A start account's own login

- **WHEN** a start would come up on a start account's own Mythos login, and that login has ended
- **THEN** the start does not come up on it and goes on as if that account had no own login

#### Scenario: Every candidate has ended

- **WHEN** an auto-switch run looks for a target and every candidate's saved login for that store has ended
- **THEN** it finds no target, as when no candidate has room

### Requirement: An ended login in use keeps serving

A default login, a Fable store or a Mythos login in use whose login has passed its end date SHALL
stay where it is and keep serving the sessions on it, new and resumed sessions included, until the
server rejects the login. Nothing SHALL be moved or emptied on the date alone.

#### Scenario: The Fable store's login ends while sessions run

- **WHEN** the Fable store's login passes its end date while sessions run on it
- **THEN** the store stays on it across auto-switch runs and the sessions keep running

#### Scenario: A new session joins

- **WHEN** a new Fable session starts while the Fable store is on a login that has ended and was not rejected
- **THEN** the session is placed on the Fable store

#### Scenario: The Mythos login in use

- **WHEN** a new Mythos session starts while the Mythos login in use has ended, was not rejected and has room
- **THEN** the session is placed on that Mythos login

#### Scenario: A resumed session on an ended Mythos login

- **WHEN** a session is resumed that is bound to a Mythos login which has ended and was not rejected
- **THEN** it is placed as before this change

#### Scenario: The default login in use

- **WHEN** a new Opus session starts while the default login is on an unmarked account whose login has ended and was not rejected
- **THEN** it starts on the default login

### Requirement: The dashboard and the lists show an ended default login

The dashboard row of an account whose saved default login has ended SHALL offer neither "Switch"
nor "Use saved login…". `list`, `status` for the account the default login is on, and the TUI SHALL
say that an ended default login needs a sign-in and name its sign-in command, for a disabled
account as well, and SHALL keep showing the account's usage.

#### Scenario: The dashboard row

- **WHEN** an account's saved default login has ended
- **THEN** its row offers neither "Switch" nor "Use saved login…"

#### Scenario: The lists

- **WHEN** an account's default login has ended
- **THEN** `list` and the TUI say that its default login needs a sign-in, name the sign-in command and show its usage, also when the account is disabled

#### Scenario: The account the default login is on

- **WHEN** the default login is on an account whose login has ended
- **THEN** `status` says that the default login needs a sign-in and names the sign-in command
