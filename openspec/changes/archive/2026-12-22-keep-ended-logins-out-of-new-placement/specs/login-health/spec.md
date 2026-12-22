## ADDED Requirements

### Requirement: A login has ended from the end date its sign-in recorded

A default, Fable or Mythos login of an account SHALL count as ended from the moment its sign-in
ends, as the account's saved login of that kind records it; only the lists judge the account in use
by the login in use. A login that records no end SHALL NOT count as ended, and an ended login SHALL
NOT count as rejected by its end alone.
Source: owner, 2026-12-19: choice "No new placement"; all but the end date itself: lead's
derivation.

#### Scenario: The moment it ends

- **WHEN** an account's saved login records a sign-in end that is past or is now
- **THEN** that login counts as ended; one whose end is still to come does not

#### Scenario: No end is recorded

- **WHEN** an account's saved login records no sign-in end
- **THEN** it does not count as ended

#### Scenario: The login file in use records another end

- **WHEN** the default login is on an account whose login in use has ended and whose saved default login ends later, and the owner switches to that account with force
- **THEN** the saved login is installed

### Requirement: No choice of a target takes an ended login

Every choice of a target SHALL skip an account whose login for it has ended: each auto-switch run,
the idle default login's move for an Opus session, the refill of a parked Fable store, a
withdrawal and the choice of a session's own login. An ended Mythos login SHALL count as ready
only for the sessions on it and while it is the one in use. Skipping SHALL NOT fail a run.
Source: owner, 2026-12-19: choice "No new placement"; the list and the last two sentences: lead's
derivation.

#### Scenario: An auto-switch run

- **WHEN** the auto-switch run of the default login, the Fable store or the Mythos login looks for a target, and the best-ranked account's login for it has ended
- **THEN** it takes the next account, and the run does not fail

#### Scenario: Every candidate has ended

- **WHEN** an auto-switch run looks for a target and every candidate's login for it has ended, and the login in use was not rejected
- **THEN** the login in use stays where it is, and the run reports that it has no target, not an error

#### Scenario: The Fable store's login was rejected and every other has ended

- **WHEN** the Fable login in use was rejected and every other account's Fable login has ended
- **THEN** an auto-switch run empties the Fable store, and its sessions are placed on the default login
- Source: owner's rule for a rejected login in use, 2026-12-19 ("today": with no other login the Fable store is emptied), with the choice "No new placement".

#### Scenario: Every account is at its limit

- **WHEN** the login in use and every candidate are at their limit, and the login of the account whose limit resets first was rejected or has ended
- **THEN** the run names the reset of the next account whose login for that store was neither rejected nor has ended, or of the login in use, whichever is first
- Source: lead's derivation: all of it.

#### Scenario: The usage of an ended default login

- **WHEN** a scheduled run with auto-switch on passes over an account because its default login has ended
- **THEN** it keeps reading that account's usage as before
- Source: lead's derivation: all of it; the account's Fable and Mythos logins are chosen by that usage.

#### Scenario: The idle default login

- **WHEN** an Opus session would move the idle default login, and the best-ranked account's default login has ended
- **THEN** the next account is taken

#### Scenario: A parked Fable store

- **WHEN** a parked Fable store looks for an account to refill it, for a Fable start or in a scheduled run, and the only one holds a Fable login that has ended
- **THEN** the store is not refilled from it

#### Scenario: A withdrawal

- **WHEN** an account is disabled while the default login, the Fable store or sessions on its Mythos login use it, and the best-ranked other account's login for them has ended
- **THEN** they go to the next account that can take them

#### Scenario: A new Mythos session

- **WHEN** a Mythos session is placed, no Mythos login in use is chosen, and the best-ranked account's Mythos login has ended
- **THEN** it is placed on the next account's Mythos login with room

#### Scenario: No Mythos login is in use yet

- **WHEN** no Mythos login in use is chosen, and a session is resumed on the ended Mythos login it is recorded on
- **THEN** that login does not become the one in use, and the next new Mythos session goes to one that has not ended
- Source: lead's derivation: all of it.

#### Scenario: A session leaves a reserved Fable store

- **WHEN** a session leaves the Fable store because its login is reserved, the default login cannot take it, and the first account whose own login could take it has one that has ended
- **THEN** it goes to the next account's own login
- Source: lead's derivation: all of it.

### Requirement: An ended login in use keeps serving

A default login, a Fable store or a Mythos login in use whose login has passed its end date SHALL
stay where it is and keep serving the sessions on it, new and resumed sessions included, until the
server rejects the login. Nothing SHALL be moved or emptied on the date alone.
Source: owner, 2026-12-19: choices "No new placement" (sessions on it stay) and "New sessions join" (a
store); the Mythos login in use and resumed sessions: lead's derivation.

#### Scenario: The Fable store's login ends while sessions run

- **WHEN** the Fable store's login passes its end date while sessions run on it
- **THEN** the store stays on it across auto-switch runs and the sessions keep running

#### Scenario: A new Fable session joins

- **WHEN** a new Fable session starts while the Fable store is on a login that has ended, was not rejected and has room
- **THEN** the session is placed on the Fable store

#### Scenario: A recovered Fable store

- **WHEN** a Fable session starts while a recovered Fable store is on a login that has ended, was not rejected and has room
- **THEN** the store serves it and stays on that login
- Source: lead's derivation: all of it.

#### Scenario: The Mythos login in use

- **WHEN** a new Mythos session starts while the Mythos login in use has ended, was not rejected and has room
- **THEN** the session is placed on that Mythos login, and an auto-switch run keeps it in use

#### Scenario: A resumed session on an ended Mythos login

- **WHEN** a session is resumed that is recorded on a Mythos login which has ended, was not rejected and has room
- **THEN** it is placed on that login, and its start prints no line that no Mythos login has quota
- Source: lead's derivation: all of it.

#### Scenario: A session on an ended Mythos login is placed afresh

- **WHEN** a Mythos session is on a Mythos login that has ended, was not rejected, has room and is not the one in use, no other Mythos login has room, and a status line, an auto-switch run or `tycswap use mythos` for it places it afresh
- **THEN** it stays on that login
- Source: owner, 2026-12-19: choice "No new placement" (sessions on it stay); the ways it is placed: lead's derivation.

#### Scenario: The default login in use

- **WHEN** a new Opus session starts while the default login is on an account whose login has ended, was not rejected and has room
- **THEN** it is placed on the default login, and an auto-switch run leaves that login where it is

### Requirement: Next best, the tray and the Mythos pickers offer no ended login

"Next best" on the dashboard and in the TUI SHALL name an account whose default login has ended as
one to sign in again. The tray SHALL offer no switch to an account whose default login is rejected
or has ended. The menu's Mythos pickers and "Use for Mythos", and `selectable` in JSON, SHALL offer
no ended Mythos login.
Source: owner, 2026-12-19: choices "No new placement" (not offered) and "Refuse"; the places: lead's
derivation.

#### Scenario: Next best

- **WHEN** a candidate's default login has ended, whatever room its account has
- **THEN** the dashboard's and the TUI's "Next best" say that it is to be signed in again and list it after every account with room, and the tray keeps the same order

#### Scenario: Every candidate of Next best has ended

- **WHEN** the default login of every candidate has ended
- **THEN** no row says "next pick", and the tile "Best candidate" names no account

#### Scenario: The tray

- **WHEN** an account that the default login is not on has a default login that is rejected or has ended
- **THEN** its row in the tray's menu and panel offers no switch

#### Scenario: A Mythos login that is not the one in use

- **WHEN** an account's Mythos login has ended and is not the one in use
- **THEN** the menu's Mythos pickers, for a switch and for a start, and "Use for Mythos" on the account's page do not offer it, and its `selectable` is false in JSON

### Requirement: The Fable-room hint hides no login to sign in again

Where `status` and `list` say which accounts have Fable room but no Fable login, they SHALL also
name, on the next line, every login the sign-in notice names, except a missing Fable login, and the
command.
Source: owner, 2026-12-19: one notice names the logins that end soon, have ended or were rejected;
lead's derivation from it: the two lines, their order, here the logins that end soon and a missing
Mythos login.

#### Scenario: Ended Fable logins beside an account without one

- **WHEN** the Fable store's account is at its limit, every other Fable login has ended, and an account with room has no Fable login
- **THEN** `status` and `list` name that account first and the accounts with the ended logins on the next line, each line with its sign-in command

#### Scenario: A login that ends soon beside an account without a Fable login

- **WHEN** no account with a Fable login has Fable room, an account with room has no Fable login, and another account's default login ends soon
- **THEN** `status` and `list` name the first account, and on the next line the second, until when it needs a sign-in, and the command

## MODIFIED Requirements

### Requirement: A switch by hand to a named account takes no rejected or ended login

A switch by hand that names an account SHALL fail, change nothing and name the sign-in command when
the account's own signals say the login concerned is rejected, or when it has ended: its default
login, also with force, its Fable login for the Fable store, its Mythos login for the Mythos login
in use. The store's login file SHALL NOT decide it.
Source: owner, 2026-12-19: choices "Refuse", "No new placement"; force and the last sentence: lead's
derivation.

#### Scenario: The default login, by name

- **WHEN** the owner switches the default login to another account whose default login is rejected or has ended, with or without force
- **THEN** the switch fails, names the sign-in command for that account's default login, and the default login is unchanged

#### Scenario: The account the default login is already on

- **WHEN** the owner switches, without force, to the account the default login is on
- **THEN** the answer, also in JSON, is "already on" that account, whatever the state of its login, and names the sign-in command where the account's own signals say that it is rejected, or its saved login has ended
- Source: lead's derivation: all of it.

#### Scenario: The login file in use holds no tokens

- **WHEN** the owner switches with force to the account the default login is on, its login file holds no tokens, and the account has neither a strike nor a rejection entry nor a saved login that has ended
- **THEN** the stored login is installed
- Source: lead's derivation: all of it.

#### Scenario: The Fable store

- **WHEN** the owner switches the Fable store to another account that has a rejection entry in the Fable store's state, or whose Fable login has ended
- **THEN** the switch fails, names the sign-in command for that account's Fable login, and the Fable store is unchanged, also with `--if-idle`

#### Scenario: The Mythos login

- **WHEN** the owner switches the Mythos login in use to an enabled account that runs Mythos and whose Mythos login file holds no access token or whose Mythos login has ended
- **THEN** the switch fails, names the sign-in command for that account's Mythos login, and the Mythos login in use is unchanged

#### Scenario: The Mythos login already in use

- **WHEN** the owner switches the Mythos login in use to the account it is already on, and that login has ended
- **THEN** the answer is that it is already in use, and nothing fails
- Source: lead's derivation: all of it, from the owner's choice "New sessions join".

#### Scenario: The ended login in use is renewed

- **WHEN** the default login is on an enabled account whose login has ended, and the owner signs that login in again
- **THEN** the new login is stored and becomes the login in use

#### Scenario: A login that ends later, or records no end

- **WHEN** the owner switches to an account whose saved login ends later, or records no sign-in end
- **THEN** the switch runs

### Requirement: A switch by hand that chooses its target skips a rejected or an ended login

`tycswap switch` without a target, with or without a strategy, SHALL skip an account whose default
login is rejected or has ended and say that it needs a sign-in.
Source: owner, 2026-12-19: choice "No new placement" (an ended login); a rejected one: lead's
derivation from the choice "Refuse".

#### Scenario: The next account in order

- **WHEN** the owner runs `tycswap switch` without a target and the next account in order has a default login that is rejected or has ended
- **THEN** that account is skipped with a line that says it needs a sign-in, and the account after it is considered

#### Scenario: By strategy

- **WHEN** the owner runs `tycswap switch` with a strategy and an enabled account has a default login that is rejected or has ended
- **THEN** that account is not chosen, and a line says that it needs a sign-in

#### Scenario: No login is in use

- **WHEN** the owner runs `tycswap switch` without a target, no login is in use and the account it would take has a default login that is rejected or has ended
- **THEN** that account is skipped with a line that says it needs a sign-in, and another account is taken

#### Scenario: No account is left

- **WHEN** `tycswap switch` skipped every other account in rotation because it needs a sign-in
- **THEN** its last line and its JSON message say that a sign-in is needed and name the command

#### Scenario: The other accounts are at their limit

- **WHEN** the owner runs `tycswap switch` with a strategy, it skips an account that needs a sign-in, and every other account is at its limit
- **THEN** the default login stays, and the line "Skipping …", in JSON an entry of `warnings`, names that account's sign-in command

### Requirement: The dashboard row of a rejected or an ended login offers no switch

The dashboard row of an account SHALL offer neither "Switch" nor "Use saved login…" while the
account's own signals say that its default login is rejected, or while its saved default login has
ended, that is where a switch by hand to it is refused.
Source: owner, 2026-12-19: choices "Refuse" (the row offers no switch) and "No new placement" (not
offered); "Use saved login…" and the account's own signals: lead's derivation.

#### Scenario: The dashboard row

- **WHEN** an account's usage row carries a rejection strike, or the default login's state holds a rejection entry for its login, or its saved default login has ended
- **THEN** its row offers neither "Switch" nor "Use saved login…"; the row in use keeps "Use saved login…" where only the login file in use holds no tokens or has ended
- Source: lead's derivation: the exception.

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

- **WHEN** auto-switch looks for a target for the Fable store, and an enabled account that runs Fable has a rejected default login, a Fable login that is not rejected and has not ended, and known Fable room
- **THEN** that account can be taken for the Fable store

#### Scenario: The Mythos login

- **WHEN** an account's default login is rejected, it holds no Fable login that works, and its Mythos login is not rejected, has not ended and its access token has not expired
- **THEN** its usage keeps being read with the Mythos login, linked sessions stay on that login, and the account stays a target for the Mythos login in use
- Source: lead's derivation: the access token; Claude Code alone refreshes a Mythos login.

#### Scenario: An entry against the login in use

- **WHEN** the default login's state holds a rejection entry for the account the default login is on, its usage row carries no strike and its login file holds an access token
- **THEN** its usage is read with the login in use, since the entry can name the stored login while a newer one is in use
- Source: lead's derivation: all of it.

### Requirement: The lists say that a default login needs a sign-in

`list`, `status` for the account the default login is on, and the TUI SHALL say that an account's
default login needs a sign-in, and name its sign-in command, whenever that login is rejected,
also when only a rejection entry says so, or has ended; of the account it is on, the login in use
counts. They SHALL still show the account's usage.
Source: owner, 2026-12-19: choice "Clear at once"; an ended login and the usage: lead's derivation.

#### Scenario: Only a rejection entry

- **WHEN** the default login's state holds a rejection entry for an account and its usage row carries no strike
- **THEN** `list` and the TUI, and `status` where the default login is on it, say that the account's default login needs a sign-in and name its sign-in command

#### Scenario: Usage read with the Fable login

- **WHEN** an account's default login is rejected and its usage was read with its Fable login
- **THEN** `list`, `status` and the TUI say that the default login needs a sign-in and show that usage, and `list --json` and `status --json` carry it beside the status `relogin_required`, or beside `no_credentials` where the login file in use holds no tokens
- Source: lead's derivation: the JSON form.

#### Scenario: A login that has ended

- **WHEN** an account's default login has ended and is not rejected
- **THEN** `list` and the TUI say that it needs a sign-in, name its sign-in command and show the account's usage, also when the account is disabled

#### Scenario: The login in use has ended

- **WHEN** the default login is on an account and the login in use has ended
- **THEN** `status` says that the default login needs a sign-in, names the sign-in command and shows the usage

## RENAMED Requirements

- FROM: `### Requirement: A switch by hand to a named account does not take a rejected login`
- TO: `### Requirement: A switch by hand to a named account takes no rejected or ended login`
- FROM: `### Requirement: A switch by hand that chooses its target skips a rejected login`
- TO: `### Requirement: A switch by hand that chooses its target skips a rejected or an ended login`
- FROM: `### Requirement: The dashboard row of a rejected login offers no switch`
- TO: `### Requirement: The dashboard row of a rejected or an ended login offers no switch`
