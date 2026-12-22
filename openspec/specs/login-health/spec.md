# login-health Specification

## Purpose

Says when a login counts as rejected or as ended, what clears that, and what such a login is kept
out of.

## Requirements

### Requirement: One signal says that an account's login was rejected

An OAuth account's default login SHALL count as rejected while its usage row carries a rejection
strike or the default login's auto-switch state holds a rejection entry for its login; its Fable
login while the Fable store's state holds one; its Mythos login while its login file holds no
access token.
Source: owner, 2026-12-19: choice "Clear at once" (one signal); the Mythos login's signal: lead's
derivation.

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

#### Scenario: An entry of another account that had the number

- **WHEN** two accounts swap their numbers while one of them has a rejection entry
- **THEN** the other account, now under that number, does not count as rejected by the entry
- Source: lead's derivation: all of it.

### Requirement: Every reader uses the one signal

Every list, switch by hand and choice of a target SHALL read the signal through one function, but:
- auto-switch's runs SHALL read their store's state by themselves, after they removed the entries
  that do not name the account's stored login; a dry run SHALL pass over these;
- the choice of a Mythos target SHALL ask the login file.
Source: owner, 2026-12-19: choice "Clear at once" (every reader uses it); the one function and both
exceptions: lead's derivation.

#### Scenario: A dry run

- **WHEN** the default login's state holds an entry that names a login replaced since, and `tycswap auto --once --dry-run` runs
- **THEN** it judges that account as a real run does, and the state is unchanged
- Source: lead's derivation: all of it.

### Requirement: An identity conflict keeps its effect

An entry of the default login's auto-switch state that records an identity conflict SHALL keep its
account out of every choice that leaves it out today, unless it names a login replaced since, and
SHALL NOT be shown as a rejected login.
Source: lead's derivation: all of it.

#### Scenario: An identity conflict

- **WHEN** the default login's state holds an entry for an account that records an identity conflict
- **THEN** no list says that its default login needs a sign-in because of it, and the account stays out of the ranking, of the switch by strategy and of the withdrawal's targets as before this change

#### Scenario: An identity conflict of a login replaced since

- **WHEN** such an entry names neither the account's stored login nor the login its store is on
- **THEN** it keeps the account out of no choice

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
new Fable login is stored, its entry from the Fable store's state. This SHALL happen with
auto-switch on or off.
Source: owner, 2026-12-19: choice "Clear at once" (a new sign-in); adding the account again and an
import: lead's derivation.

#### Scenario: A default login, auto-switch off

- **WHEN** an account with a rejection strike and a rejection entry signs its default login in again while auto-switch is off
- **THEN** its usage row carries no strike, the default login's state holds no entry for it, the Auto tab does not list it as quarantined and `tycswap switch --strategy best` considers it

#### Scenario: A Fable login, auto-switch off

- **WHEN** an account with a rejection entry in the Fable store's state signs its Fable login in again while auto-switch is off
- **THEN** the Fable store's state holds no entry for it

#### Scenario: Auto-switch on

- **WHEN** either of the two sign-ins is stored while auto-switch is on
- **THEN** the entry is gone when the command returns, before any auto-switch run

### Requirement: The rejection is gone before the new login is used

Where a switch puts the new login to use, its rejection SHALL be gone before that switch; where
nothing puts it to use, it SHALL be gone all the same.
Source: lead's derivation: all of it.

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

### Requirement: A rejection does not pass to the next login

When tycswap stores the default login in use and it is another login than the stored one, it SHALL
reset the account's strike. A refusal that a usage read finds SHALL add no strike when a new login
was stored after that read began.
Source: lead's derivation: all of it.

#### Scenario: A sign-in inside a session

- **WHEN** the default login in use is rejected, the owner signs in with `/login` inside a session, and tycswap then stores the login in use
- **THEN** the account's usage row carries no strike

#### Scenario: A refusal that comes late

- **WHEN** the default login is on an enabled account, a usage read with that login is under way while the owner signs it in again, and the read's refusal is recorded after the new login is stored
- **THEN** the account's usage row carries no strike, and the new login becomes the login in use

### Requirement: A switch by hand to a named account does not take a rejected login

A switch by hand that names an account SHALL fail, change nothing and name the sign-in command when
the account's own signals say the login concerned is rejected: its default login, with or without
force, its Fable login for the Fable store, its Mythos login for the Mythos login in use. The state
of the store's login file SHALL NOT decide it.
Source: owner, 2026-12-19: choice "Refuse"; with or without force, and the last sentence: lead's
derivation.

#### Scenario: The default login, by name

- **WHEN** the owner switches the default login to another account whose default login is rejected, with or without force
- **THEN** the switch fails, names the sign-in command for that account's default login, and the default login is unchanged

#### Scenario: The account the default login is already on

- **WHEN** the owner switches, without force, to the account the default login is on
- **THEN** the answer, also in JSON, is "already on" that account, whatever the state of its login, and names the sign-in command where the account's own signals say that it is rejected
- Source: lead's derivation: all of it.

#### Scenario: The login file in use holds no tokens

- **WHEN** the owner switches with force to the account the default login is on, its login file holds no tokens, and the account has neither a strike nor a rejection entry
- **THEN** the stored login is installed
- Source: lead's derivation: all of it.

#### Scenario: The Fable store

- **WHEN** the owner switches the Fable store to another account that has a rejection entry in the Fable store's state
- **THEN** the switch fails, names the sign-in command for that account's Fable login, and the Fable store is unchanged, also with `--if-idle`

#### Scenario: The Mythos login

- **WHEN** the owner switches the Mythos login in use to an enabled account that runs Mythos and whose Mythos login file holds no access token
- **THEN** the switch fails, names the sign-in command for that account's Mythos login, and the Mythos login in use is unchanged

### Requirement: A switch by hand that chooses its target skips a rejected login

`tycswap switch` without a target, with or without a strategy, SHALL skip an account whose default
login is rejected and say that it needs a sign-in.
Source: lead's derivation: all of it, from the owner's choice "Refuse" of 2026-12-19.

#### Scenario: The next account in order

- **WHEN** the owner runs `tycswap switch` without a target and the next account in order has a rejected default login
- **THEN** that account is skipped with a line that says it needs a sign-in, and the account after it is considered

#### Scenario: By strategy

- **WHEN** the owner runs `tycswap switch` with a strategy and an enabled account has a rejected default login
- **THEN** that account is not chosen, and a line says that it needs a sign-in

#### Scenario: No login is in use

- **WHEN** the owner runs `tycswap switch` without a target, no login is in use and the account it would take has a rejected default login
- **THEN** that account is skipped with a line that says it needs a sign-in, and another account is taken

#### Scenario: No account is left

- **WHEN** `tycswap switch` skipped every other account in rotation because it needs a sign-in
- **THEN** its last line and its JSON message say that a sign-in is needed and name the command

#### Scenario: The other accounts are at their limit

- **WHEN** the owner runs `tycswap switch` with a strategy, it skips an account that needs a sign-in, and every other account is at its limit
- **THEN** the default login stays, and the line "Skipping …", in JSON an entry of `warnings`, names that account's sign-in command

### Requirement: The dashboard row of a rejected login offers no switch

The dashboard row of an account SHALL offer neither "Switch" nor "Use saved login…" while the
account's own signals say that its default login is rejected, that is where a switch by hand to it
is refused.
Source: owner, 2026-12-19: choice "Refuse" (the row offers no switch); "Use saved login…" and the
account's own signals: lead's derivation.

#### Scenario: The dashboard row

- **WHEN** an account's usage row carries a rejection strike, or the default login's state holds a rejection entry for its login
- **THEN** its row offers neither "Switch" nor "Use saved login…"; a login that only reached its end date keeps both, and the row in use keeps "Use saved login…" where only the login file holds no tokens
- Source: lead's derivation: the two exceptions.

### Requirement: Each login is judged by itself

While an account's default login is rejected, tycswap SHALL keep reading the account's usage with
its Fable login or, where it holds none that works, with its Mythos login. An entry against the
login in use SHALL NOT change the read. The account's working Fable login and Mythos login SHALL
stay in use and stay targets.
Source: owner, 2026-12-19: choice "Judge each login"; the login that is asked, and the login in
use: lead's derivation.

#### Scenario: The Fable store's account has a rejected default login

- **WHEN** the default login of the account the Fable store is on is rejected, and its Fable login is not rejected and has Fable room
- **THEN** the Fable store stays on that account across auto-switch runs, its usage keeps being refreshed, and the default login's strike stands

#### Scenario: A Fable target with a rejected default login

- **WHEN** auto-switch looks for a target for the Fable store, and an enabled account that runs Fable has a rejected default login, a Fable login that is not rejected and known Fable room
- **THEN** that account can be taken for the Fable store

#### Scenario: The Mythos login

- **WHEN** an account's default login is rejected, it holds no Fable login that works, and its Mythos login is not rejected and its access token has not expired
- **THEN** its usage keeps being read with the Mythos login, linked sessions stay on that login, and the account stays a target for the Mythos login in use
- Source: lead's derivation: the access token; Claude Code alone refreshes a Mythos login.

#### Scenario: An entry against the login in use

- **WHEN** the default login's state holds a rejection entry for the account the default login is on, its usage row carries no strike and its login file holds an access token
- **THEN** its usage is read with the login in use, since the entry can name the stored login while a newer one is in use
- Source: lead's derivation: all of it.

### Requirement: A fetch with another login leaves the default login rejected

While usage is read with an account's Fable or Mythos login, its default login SHALL keep counting
as rejected for every reader of it, and the fetch SHALL neither reset nor add a strike of it. A
rejection of the Fable login that such a fetch finds SHALL be recorded as a rejection entry in the
Fable store's state.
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
- **THEN** `list`, `status` and the TUI say that the default login needs a sign-in and show that usage, and `list --json` and `status --json` carry it beside the status `relogin_required`, or beside `no_credentials` where the login file in use holds no tokens
- Source: lead's derivation: the JSON form.
