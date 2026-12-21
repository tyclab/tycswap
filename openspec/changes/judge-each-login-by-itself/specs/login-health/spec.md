## Purpose

Says when a login counts as rejected or ended, what clears that, and what such a login is kept out of.

## ADDED Requirements

### Requirement: One signal says that an account's login was rejected

An account's default login SHALL count as rejected while its usage row carries a rejection strike
or the default login's auto-switch state holds a rejection entry for the account; its Fable login
while the Fable store's state holds one; its Mythos login while its login file holds no access
token. Every list, every switch by hand and every choice of a target for a store SHALL read these
signals through one function.

#### Scenario: A strike without an entry

- **WHEN** an account's usage row carries a rejection strike and the default login's state holds no entry for it
- **THEN** its row says that the default login needs a sign-in, and no auto-switch run, no withdrawal of a disabled account's login and no start takes the account for the default login

#### Scenario: An entry without a strike

- **WHEN** the default login's state holds a rejection entry for an account and its usage row carries no strike
- **THEN** its row says that the default login needs a sign-in, and no auto-switch run, no withdrawal and no start takes the account for the default login

#### Scenario: The Fable login

- **WHEN** the Fable store's state holds a rejection entry for an account
- **THEN** its row says that the Fable login needs a sign-in, and no auto-switch run, no refill and no withdrawal takes the account for the Fable store

### Requirement: An identity conflict keeps its effect

An entry of an auto-switch state that records an identity conflict SHALL keep its account out of
every choice that leaves it out today, and SHALL NOT be shown as a rejected login.

#### Scenario: An identity conflict

- **WHEN** the default login's state holds an entry for an account that records an identity conflict
- **THEN** no list says that its default login needs a sign-in because of it, and the account stays out of the ranking, of the switch by strategy and of the withdrawal's targets as before this change

### Requirement: A store's login file without tokens counts as rejected

The login a store is on SHALL count as rejected while the store's login file holds neither an
access token nor a refresh token, read through the same function. This SHALL NOT apply to an
API-key account or to an empty Fable store.

#### Scenario: The login file of the default login holds no tokens

- **WHEN** the default login is on an OAuth account and its login file holds neither an access token nor a refresh token
- **THEN** `list`, `status` and the dashboard row show that account's default login as needing a sign-in

#### Scenario: An empty Fable store

- **WHEN** the Fable store holds no login
- **THEN** no account's Fable login counts as rejected by that

### Requirement: Storing a new login clears its rejection at once

When a new default login is stored for an account, by a sign-in, by adding the account again or by
an import, tycswap SHALL reset the account's rejection strike and remove its rejection entry from
the default login's auto-switch state before the stored login is put to use. When a new Fable login
is stored for an account, it SHALL remove the account's rejection entry from the Fable store's
state. Both SHALL happen with auto-switch on or off and before any auto-switch run.

#### Scenario: A default login, auto-switch off

- **WHEN** an account with a rejection strike and a rejection entry signs its default login in again while auto-switch is off
- **THEN** its usage row carries no strike, the default login's state holds no entry for it, the Auto tab does not list it as quarantined and `tycswap switch --strategy best` considers it

#### Scenario: A Fable login, auto-switch off

- **WHEN** an account with a rejection entry in the Fable store's state signs its Fable login in again while auto-switch is off
- **THEN** the Fable store's state holds no entry for it

#### Scenario: The rejected login in use is renewed

- **WHEN** the default login is on an enabled account whose default login is rejected, and the owner signs that login in again
- **THEN** the new login is stored and becomes the login in use, and the account's row says that the default login works

#### Scenario: An import

- **WHEN** an import stores a default login for an account that has a rejection entry in the default login's state
- **THEN** the state holds no entry for it, and a forced switch to that account installs the stored login

### Requirement: A switch by hand to a named account does not take a rejected login

A switch by hand that names an account SHALL fail, change nothing and name the sign-in command for
the login concerned when the account's own signals say that login is rejected: its default login,
with or without force, its Fable login for the Fable store, its Mythos login for the Mythos login
in use. The state of the store's login file SHALL NOT decide it.

#### Scenario: The default login, by name

- **WHEN** the owner switches the default login to another account whose default login is rejected, with or without force
- **THEN** the switch fails, names the sign-in command for that account's default login, and the default login is unchanged

#### Scenario: The account the default login is already on

- **WHEN** the owner switches, without force, to the account the default login is on
- **THEN** the answer is "already on" that account, whatever the state of its login

#### Scenario: The Fable store

- **WHEN** the owner switches the Fable store to an account that has a rejection entry in the Fable store's state
- **THEN** the switch fails, names the sign-in command for that account's Fable login, and the Fable store is unchanged

#### Scenario: The Mythos login

- **WHEN** the owner switches the Mythos login in use to an account whose Mythos login file holds no access token
- **THEN** the switch fails, names the sign-in command for that account's Mythos login, and the Mythos login in use is unchanged

### Requirement: A switch by hand that chooses its target skips a rejected login

`tycswap switch` without a target, with or without a strategy, SHALL skip an account whose default
login is rejected and say that it needs a sign-in. The dashboard row of such an account SHALL offer
neither "Switch" nor "Use saved login…".

#### Scenario: The next account in order

- **WHEN** the owner runs `tycswap switch` without a target and the next account in order has a rejected default login
- **THEN** that account is skipped with a line that says it needs a sign-in, and the account after it is considered

#### Scenario: The dashboard row

- **WHEN** an account's default login is rejected
- **THEN** its row offers neither "Switch" nor "Use saved login…"

### Requirement: Each login is judged by itself

While an account's default login is rejected, tycswap SHALL keep reading the account's usage with
its Fable login, or with its Mythos login when it holds no Fable login, as long as that login is
not rejected itself. Such a fetch SHALL neither reset nor add a strike of the default login. The
account's working Fable login and Mythos login SHALL stay in use and stay targets.

#### Scenario: The Fable store's account has a rejected default login

- **WHEN** the default login of the account the Fable store is on is rejected, and its Fable login is not rejected and has Fable room
- **THEN** the Fable store stays on that account across auto-switch runs, its usage keeps being refreshed, and the default login's strike stands

#### Scenario: A Fable target with a rejected default login

- **WHEN** auto-switch looks for a target for the Fable store, and an enabled account that runs Fable has a rejected default login, a Fable login that is not rejected and known Fable room
- **THEN** that account can be taken for the Fable store

#### Scenario: The Mythos login

- **WHEN** an account's default login is rejected, it holds no Fable login, and its Mythos login is not rejected
- **THEN** its usage keeps being read with the Mythos login, linked sessions stay on that login, and the account stays a target for the Mythos login in use

### Requirement: A fetch with another login leaves the default login rejected

While usage is read with an account's Fable or Mythos login, its default login SHALL keep counting
as rejected for every reader of the default login. A rejection of the Fable login that such a fetch
finds SHALL be recorded as a rejection entry in the Fable store's state.

#### Scenario: The default login in use is rejected and its usage is still read

- **WHEN** the default login is on an account whose default login is rejected, and its usage is read with its Fable login
- **THEN** the auto-switch run of the default login treats that login as rejected and moves the default login away as before this change

#### Scenario: The other login is rejected too

- **WHEN** a usage fetch with an account's Fable login is rejected while its default login is rejected
- **THEN** the Fable store's state holds a rejection entry for the account, and the default login's strike is unchanged

### Requirement: The lists say that a default login needs a sign-in

`list`, `status` for the account the default login is on, and the TUI SHALL say that an account's
default login needs a sign-in, and name its sign-in command, whenever that login is rejected, also
when only a rejection entry says so. They SHALL still show usage that was read with another login.

#### Scenario: Only a rejection entry

- **WHEN** the default login's state holds a rejection entry for an account and its usage row carries no strike
- **THEN** `list` and the TUI say that the account's default login needs a sign-in and name its sign-in command

#### Scenario: Usage read with the Fable login

- **WHEN** an account's default login is rejected and its usage was read with its Fable login
- **THEN** `list` says that the default login needs a sign-in and shows that usage
