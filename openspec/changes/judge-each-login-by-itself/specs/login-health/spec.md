## Purpose

Says when a login counts as rejected, what clears that, and what such a login is kept out of.

## ADDED Requirements

### Requirement: One signal says that an account's login was rejected

An OAuth account's default login SHALL count as rejected while its usage row carries a rejection
strike or the default login's auto-switch state holds a rejection entry for its login; its Fable
login while the Fable store's state holds one; its Mythos login while its login file holds no
access token. Every list, switch by hand and choice of a target SHALL read this through one function.
Source: owner, 2026-12-19: choice "Clear at once" (one signal, every reader uses it).

#### Scenario: A strike without an entry

- **WHEN** an account's usage row carries a rejection strike and the default login's state holds no entry for it
- **THEN** its row says that the default login needs a sign-in, and no auto-switch run, no withdrawal of a disabled account's login and no move of the idle default login for an Opus session takes the account for the default login

#### Scenario: An entry without a strike

- **WHEN** the default login's state holds a rejection entry for an account and its usage row carries no strike
- **THEN** its row says that the default login needs a sign-in, and no auto-switch run, no withdrawal and no move of the idle default login for an Opus session takes the account for the default login

#### Scenario: The Fable login

- **WHEN** the Fable store's state holds a rejection entry for an account
- **THEN** its row says that the Fable login needs a sign-in, and no auto-switch run, no refill of a parked store and no withdrawal takes the account for the Fable store

#### Scenario: An entry that names a login replaced since

- **WHEN** a rejection entry names neither the account's stored login nor the login its store is on
- **THEN** the account's login does not count as rejected by that entry
- Source: lead's derivation: all of it, as the account rows read the entries before this change.

### Requirement: An identity conflict keeps its effect

An entry of the default login's auto-switch state that records an identity conflict SHALL keep its
account out of every choice that leaves it out today, and SHALL NOT be shown as a rejected login.
Source: lead's derivation: all of it.

#### Scenario: An identity conflict

- **WHEN** the default login's state holds an entry for an account that records an identity conflict
- **THEN** no list says that its default login needs a sign-in because of it, and the account stays out of the ranking, of the switch by strategy and of the withdrawal's targets as before this change

### Requirement: A store's login file without tokens counts as rejected

The login a store is on SHALL count as rejected while the store's login file holds neither an
access token nor a refresh token, read through the same function. This SHALL NOT apply to an
API-key account or to an empty Fable store.
Source: owner, 2026-12-19: choice "Clear at once" (one signal, whoever noticed it, Claude Code
clearing the tokens included); the two exceptions: lead's derivation.

#### Scenario: The login file of the default login holds no tokens

- **WHEN** the default login is on an OAuth account and its login file holds neither an access token nor a refresh token
- **THEN** `list`, `status` and the dashboard row show that account's default login as needing a sign-in

#### Scenario: The login file of the Fable store holds no tokens

- **WHEN** the Fable store is on an account and its login file holds neither an access token nor a refresh token
- **THEN** that account's Fable login is shown as needing a sign-in, and the Fable store does not count as usable
- Source: lead's derivation: that the store does not count as usable.

#### Scenario: An empty Fable store

- **WHEN** the Fable store holds no login
- **THEN** no account's Fable login counts as rejected by that

### Requirement: Storing a new login clears its rejection at once

When a sign-in, adding the account again or an import stores a new default login, tycswap SHALL
reset the account's strike and remove its rejection entry from the default login's state; when a
new Fable login is stored, its entry from the Fable store's state. Both SHALL happen before the
command puts the login to use, with auto-switch on or off, also where nothing puts it to use.
Source: owner, 2026-12-19: choice "Clear at once"; the last clause: lead's derivation.

#### Scenario: A default login, auto-switch off

- **WHEN** an account with a rejection strike and a rejection entry signs its default login in again while auto-switch is off
- **THEN** its usage row carries no strike, the default login's state holds no entry for it, the Auto tab does not list it as quarantined and `tycswap switch --strategy best` considers it

#### Scenario: A Fable login, auto-switch off

- **WHEN** an account with a rejection entry in the Fable store's state signs its Fable login in again while auto-switch is off
- **THEN** the Fable store's state holds no entry for it

#### Scenario: Auto-switch on

- **WHEN** either of the two sign-ins is stored while auto-switch is on
- **THEN** the entry is gone when the command returns, before any auto-switch run

#### Scenario: The rejected login in use is renewed

- **WHEN** the default login is on an enabled account whose default login is rejected, and the owner signs that login in again
- **THEN** the new login is stored and becomes the login in use, and the account's row says that the default login works

#### Scenario: The rejected login in use of a disabled account is renewed

- **WHEN** the default login or the Fable store is on a disabled account whose login there is rejected, the owner signs that login in again, and the login in use then leaves the account
- **THEN** the entry is gone once the new login is stored, the account's stored login stays the new one where both name when their sign-in ends and the new one ends later, and the login that was in use is among the unclaimed logins
- Source: lead's derivation: all of it, from `disabled-accounts`, "The later sign-in stays stored".

#### Scenario: An import

- **WHEN** an import stores a default login for an account that has a rejection entry in the default login's state
- **THEN** the state holds no entry for it, and a forced switch to that account installs the stored login

### Requirement: A switch by hand to a named account does not take a rejected login

A switch by hand that names an account SHALL fail, change nothing and name the sign-in command when
the account's own signals say the login concerned is rejected: its default login, with or without
force, its Fable login for the Fable store, its Mythos login for the Mythos login in use. The state
of the store's login file SHALL NOT decide it.
Source: owner, 2026-12-19: choice "Refuse"; the last sentence: lead's derivation.

#### Scenario: The default login, by name

- **WHEN** the owner switches the default login to another account whose default login is rejected, with or without force
- **THEN** the switch fails, names the sign-in command for that account's default login, and the default login is unchanged

#### Scenario: The account the default login is already on

- **WHEN** the owner switches, without force, to the account the default login is on
- **THEN** the answer is "already on" that account, whatever the state of its login
- Source: lead's derivation: all of it.

#### Scenario: The login file in use holds no tokens

- **WHEN** the owner switches with force to the account the default login is on, its login file holds no tokens, and the account has neither a strike nor a rejection entry
- **THEN** the stored login is installed
- Source: lead's derivation: all of it.

#### Scenario: The Fable store

- **WHEN** the owner switches the Fable store to another account that has a rejection entry in the Fable store's state
- **THEN** the switch fails, names the sign-in command for that account's Fable login, and the Fable store is unchanged

#### Scenario: The Mythos login

- **WHEN** the owner switches the Mythos login in use to an enabled account that runs Mythos and whose Mythos login file holds no access token
- **THEN** the switch fails, names the sign-in command for that account's Mythos login, and the Mythos login in use is unchanged

### Requirement: A switch by hand that chooses its target skips a rejected login

`tycswap switch` without a target, with or without a strategy, SHALL skip an account whose default
login is rejected and say that it needs a sign-in. The dashboard row of such an account SHALL offer
neither "Switch" nor "Use saved login…".
Source: owner, 2026-12-19: choice "Refuse" (the row offers no switch); the skip: lead's derivation.

#### Scenario: The next account in order

- **WHEN** the owner runs `tycswap switch` without a target and the next account in order has a rejected default login
- **THEN** that account is skipped with a line that says it needs a sign-in, and the account after it is considered

#### Scenario: By strategy

- **WHEN** the owner runs `tycswap switch` with a strategy and an enabled account has a rejected default login
- **THEN** that account is not chosen, and a line says that it needs a sign-in

#### Scenario: No login is in use

- **WHEN** the owner runs `tycswap switch` without a target, no login is in use and the account it would take has a rejected default login
- **THEN** that account is skipped with a line that says it needs a sign-in, and another account is taken

#### Scenario: The dashboard row

- **WHEN** an account's default login is rejected
- **THEN** its row offers neither "Switch" nor "Use saved login…"

### Requirement: Each login is judged by itself

While an account's default login is rejected, tycswap SHALL keep reading the account's usage with
its Fable login or, where it holds none that works, with its Mythos login. Such a fetch SHALL
neither reset nor add a strike of the default login. The account's working Fable login and Mythos
login SHALL stay in use and stay targets.
Source: owner, 2026-12-19: choice "Judge each login"; the login that is asked: lead's derivation.

#### Scenario: The Fable store's account has a rejected default login

- **WHEN** the default login of the account the Fable store is on is rejected, and its Fable login is not rejected and has Fable room
- **THEN** the Fable store stays on that account across auto-switch runs, its usage keeps being refreshed, and the default login's strike stands

#### Scenario: A Fable target with a rejected default login

- **WHEN** auto-switch looks for a target for the Fable store, and an enabled account that runs Fable has a rejected default login, a Fable login that is not rejected and known Fable room
- **THEN** that account can be taken for the Fable store

#### Scenario: The Mythos login

- **WHEN** an account's default login is rejected, it holds no Fable login, and its Mythos login is not rejected and its access token has not expired
- **THEN** its usage keeps being read with the Mythos login, linked sessions stay on that login, and the account stays a target for the Mythos login in use
- Source: lead's derivation: the access token; Claude Code alone refreshes a Mythos login.

### Requirement: A fetch with another login leaves the default login rejected

While usage is read with an account's Fable or Mythos login, its default login SHALL keep counting
as rejected for every reader of the default login. A rejection of the Fable login that such a fetch
finds SHALL be recorded as a rejection entry in the Fable store's state.
Source: owner, 2026-12-19: choices "Judge each login" and "Clear at once" (whoever noticed it).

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
Source: owner, 2026-12-19: choice "Clear at once" (every reader uses the signal); the usage: lead's
derivation.

#### Scenario: Only a rejection entry

- **WHEN** the default login's state holds a rejection entry for an account and its usage row carries no strike
- **THEN** `list` and the TUI, and `status` where the default login is on it, say that the account's default login needs a sign-in and name its sign-in command

#### Scenario: Usage read with the Fable login

- **WHEN** an account's default login is rejected and its usage was read with its Fable login
- **THEN** `list`, `status` and the TUI say that the default login needs a sign-in and show that usage, and `list --json` carries it beside the status `relogin_required`
- Source: lead's derivation: the JSON form.
