# disabled-accounts Specification

## Purpose

Says what tycswap does with the logins and sessions of an account when it is disabled, and what it shows for a disabled account. Says for every account which of two sign-ins stays stored.

## Requirements

### Requirement: The sign-in decision for a disabled account

For an account whose other logins can be read and whose default login no retired session profile
holds, the decision before a sign-in SHALL accept the default login of a disabled OAuth account and,
where it runs Fable, its Fable login. It SHALL refuse the latter with a switch afterwards and name
`tycswap enable`. `session-start` decides on its own login.
Source: owner, 2026-12-19: "Allow, store only"; the refusal: a disabled account is no switch target,
as before.

#### Scenario: The default login of a disabled account

- **WHEN** the decision is asked for the default login of a disabled OAuth account
- **THEN** it accepts

#### Scenario: The Fable login of a disabled account

- **WHEN** the decision is asked for the Fable login of a disabled account that runs Fable, without a switch afterwards
- **THEN** it accepts

#### Scenario: The Fable login of a disabled account, with a switch afterwards

- **WHEN** the decision is asked for the Fable login of a disabled OAuth account that runs Fable, with a switch afterwards
- **THEN** it refuses and names `tycswap enable` for the account

### Requirement: Disabling an account moves its logins away

When an account is disabled while the default login or the Fable store is on it, tycswap SHALL
handle each at once as the scenarios say, whatever auto-switch or a hold after a switch by hand
says. The command SHALL say for each where it went, that it was emptied, or that it stays and why;
the log SHALL record a stay and why.
Source: owner, 2026-12-19: "At once", with "only to an account with room", "Empty as today", "No new
placement" (ended logins); lead's derivations: at their scenarios.

#### Scenario: Idle, and another account can take them

- **WHEN** the account that the default login and the Fable store are on, whose two live logins tycswap can verify as its own, is disabled, nothing uses either, and of the other accounts one enabled OAuth account whose default login is neither rejected nor ended is allocated to Opus and one enabled OAuth account that runs Fable and holds a saved Fable login that is neither rejected nor ended is allocated to Fable
- **THEN** the default login is on the first and the Fable store on the second when the command returns, and the configuration file names the default login's new account
- Source: lead's derivation: that a hold after a switch by hand does not keep the logins, here and in the other scenarios.

#### Scenario: Idle, and every other OAuth account is disabled

- **WHEN** that account, whose two live logins tycswap can verify as its own, is disabled, nothing uses its logins and every other OAuth account is disabled
- **THEN** the default login and the Fable store hold no login, no account is recorded as active and the account's saved logins are kept

#### Scenario: Sessions run on the default login and an account has room

- **WHEN** the account the default login is on, whose live login tycswap can verify as its own, is disabled while sessions run in the default profile, and another enabled account that a withdrawal may take runs the known models of those sessions, is not allocated away from one of them and has known usage with room for each
- **THEN** the default login is on that account when the command returns, and the sessions keep running
- Source: lead's derivation: known usage as the sign of room, and the models of the running sessions.

#### Scenario: A session uses the Fable store and an account has Fable room

- **WHEN** the account the Fable store is on, whose live login tycswap can verify as its own, is disabled while a session uses the store, no session of a recovered Fable store reads it, and another enabled account that a withdrawal may take for Fable has known usage with Fable room
- **THEN** the Fable store is on that account when the command returns, also where the store was parked until its sessions end
- Source: lead's derivation: known usage as the sign of room, and the move of a parked store.

#### Scenario: Sessions run and no account has room

- **WHEN** the account is disabled while sessions use its default login or its Fable store, no session of a recovered Fable store reads the latter, and no other enabled account that a withdrawal may take has known usage with room for them, or for the default login each such account is allocated away from a model its sessions run or does not run it
- **THEN** that login stays, and the command and the log say that the account is still in use because no account has room, naming the models where they are not Opus alone

#### Scenario: Sessions use a login that cannot be verified

- **WHEN** an OAuth account is disabled while sessions use its default login or its Fable store, and tycswap cannot verify that live login as the account's own, for example because Claude Code cleared it or the account was signed in again since
- **THEN** that login and the stored one stay as they are, disabling returns no error for it, and the command and the log say that the account is still in use because whose login it is cannot be verified
- Source: lead's derivation: all of it; a switch would store the login over the account's own.

#### Scenario: A withdrawal that fails stops no other part of a scheduled run

- **WHEN** a scheduled run with auto-switch on cannot withdraw a disabled account's login and reports an error
- **THEN** the same run still switches the default login, the Fable store and the Mythos login by their own rules
- Source: lead's derivation: all of it.

#### Scenario: A recovered session reads the Fable store

- **WHEN** the account the Fable store is on is disabled while a session of a recovered Fable store still reads it, or a Fable start has registered its process to read it
- **THEN** the Fable store stays, and the command and the log say that a recovered session holds it
- Source: lead's derivation: all of it; the switch refuses such a store.

#### Scenario: The session registry cannot be read

- **WHEN** the account is disabled while the session registry cannot be read
- **THEN** the account is disabled, disabling returns an error, the default login stays on it and the log records that and the read error
- Source: lead's derivation: all of it.

#### Scenario: A login that stayed is moved later

- **WHEN** a disabled account's login stayed
- **THEN** disabling the account again, and a scheduled run with auto-switch on, move or empty it by this requirement's scenarios, and a scheduled run that leaves it adds no line to the log
- **AND** a scheduled run with auto-switch off, and a dry run, change nothing
- Source: lead's derivation: the scheduled run that logs no stay.

### Requirement: Disabling an account moves the sessions on its Mythos login

When an account is disabled while linked sessions run on its Mythos login, tycswap SHALL at once
move each, whatever auto-switch or a hold says: a Mythos session to another Mythos login, which
SHALL become the one in use, any other to the login its placement names. A session that no login can
take SHALL stay, the disable SHALL succeed, and the command and the log SHALL say so.
Source: owner, 2026-12-19: "At once", "No new placement" (ended logins); sessions of other models:
lead, 2026-12-21.

#### Scenario: Another Mythos login has room

- **WHEN** an account is disabled while linked Mythos sessions run on its Mythos login, auto-switch is off, and another enabled account that runs Mythos, holds a signed-in Mythos login that has not ended and is not allocated away from Mythos has known usage with room
- **THEN** those sessions are linked to that account's Mythos login when the command returns, and it is the Mythos login in use, also where a third account's was that is at its limit or allocated away from Mythos
- Source: lead's derivation: known usage as the sign of room, the replacement of a third account's login in use, and that a hold after a switch by hand keeps no session, here and in the other scenarios.

#### Scenario: No other Mythos login has room

- **WHEN** an account is disabled while linked Mythos sessions run on its Mythos login, and no other enabled account's Mythos login has known usage with room or the only one is allocated away from Mythos
- **THEN** the sessions stay linked to it, and the command and the log say that the account is still in use because no Mythos login has room
- **AND** a Mythos selection that named the account is cleared
- Source: lead's derivation: known usage as the sign of room, and the cleared selection.

#### Scenario: Sessions of other models

- **WHEN** an account is disabled while a linked Opus session and a linked Fable session run on its Mythos login, no Fable session is held by a parked or recovered Fable store, and the default login and the Fable store are on enabled accounts that have known usage with room and are allocated to the session's model
- **THEN** the Opus session is linked to the default login and the Fable session to the Fable store when the command returns, and the command says where each went

#### Scenario: The default login moved first

- **WHEN** an account that the default login is on is disabled while a linked Opus session runs on its Mythos login, and the default login goes to another account that has known usage with room and is allocated to Opus
- **THEN** the session is linked to the default login when the command returns

#### Scenario: No login can take a session of another model

- **WHEN** an account is disabled while a linked session that is no Mythos session runs on its Mythos login, and the login its placement names has no known usage, is at its limit for that model, on a disabled account, allocated to other models or reserved for a recovered session
- **THEN** the session stays, no allocation question is asked, and the command and the log say that the account is still in use and why no login can take over
- Source: lead's derivation: known usage as the sign of room, the store reserved for a recovered session, and that no question is asked.

#### Scenario: Sessions that stayed are moved later

- **WHEN** linked sessions stayed on a disabled account's Mythos login
- **THEN** disabling the account again moves them once a login can take them, and a Mythos run with auto-switch on does so for the Mythos sessions, also where the Mythos login in use is allocated away from Mythos and another has room
- Source: lead's derivation: the scheduled run past a login in use that is allocated away.

#### Scenario: A session without a usable record

- **WHEN** an account is disabled while a linked session whose record is missing or damaged runs on its Mythos login
- **THEN** the session stays, and the command and the log count it and say that it has no usable session record
- Source: lead's derivation: all of it.

#### Scenario: Disabled from the dashboard

- **WHEN** the owner disables an account in the dashboard or the TUI while linked Mythos sessions run on its Mythos login and another Mythos login has room
- **THEN** those sessions are moved as they are when the command disables it

### Requirement: A row says that a disabled account is still in use

`list` and the dashboard row SHALL mark a disabled account that the default login or the Fable
store is on, or whose Mythos login linked sessions run on, as disabled and still in use, and SHALL
name which of the three. `list --json` and the dashboard state SHALL carry the number of linked
sessions on a disabled account's Mythos login, of every model.
Source: owner, 2026-12-19: part of the option "At once" (the row says so); the number in
`list --json` and the dashboard state: lead's derivation.

#### Scenario: The default login stayed

- **WHEN** the default login is on a disabled account
- **THEN** `list` and the dashboard row mark the account as disabled and still in use by the default login

#### Scenario: The Fable store stayed, and sessions stayed on the Mythos login

- **WHEN** the Fable store is on a disabled account, or two linked sessions run on its Mythos login
- **THEN** `list` and the dashboard row mark the account as disabled and still in use by the Fable store, or by two sessions on its Mythos login

#### Scenario: Nothing is on the account

- **WHEN** neither the default login nor the Fable store is on a disabled account and no linked session runs on its Mythos login
- **THEN** `list` and the dashboard row mark it as disabled only

### Requirement: A disabled account's stored sign-in is not put to use

After a sign-in of a disabled account's login, the login SHALL be stored, the default login's and the
Fable store's files in use SHALL be what they were, and the Mythos login in use SHALL be the same
account's. An account's Mythos login has one file, so sessions that stayed on it get the renewed one.
Source: owner, 2026-12-19: choice "Allow, store only"; the one file of a Mythos login and the end
dates in the last scenario are limits of the build.

#### Scenario: The Mythos login of a disabled account

- **WHEN** the owner signs in the Mythos login of a disabled account that runs Mythos
- **THEN** the login is stored and the Mythos login in use is the one it was before

#### Scenario: The default login of a disabled account that is still in use

- **WHEN** the owner renews the default login of a disabled account while the default login is still on it
- **THEN** the renewed login is stored, the login file in use is unchanged, and the command succeeds and says that the stored login is not in use while the account is disabled
- Source: lead's derivation: what the command says.

#### Scenario: The Fable login of a disabled account that is still in use

- **WHEN** the owner renews the Fable login of a disabled account while the Fable store is still on it
- **THEN** the renewed login is stored, the store's login file in use is unchanged, and the command succeeds and says that the stored login is not in use while the account is disabled
- Source: lead's derivation: what the command says.

#### Scenario: The old login leaves after a renewal

- **WHEN** the default or the Fable login of a disabled account was renewed while its old one stayed in use, both name when their sign-in ends and the renewed one ends later, and a switch by hand, disabling the account again or a scheduled run then moves or empties the login in use
- **THEN** the account's stored login is still the renewed one

### Requirement: The later sign-in stays stored

Where a switch, a withdrawal or the upkeep of the default or Fable login in use would store it for
its account, enabled or disabled, tycswap SHALL keep the stored one instead when both name when
their sign-in ends and the stored one's end is more than a minute later, and SHALL keep the login in
use among the unclaimed logins. A stored login that auto-switch recorded as rejected by the server
SHALL be replaced.
Source: lead's derivation: all of it.

#### Scenario: An enabled account with a later sign-in stored

- **WHEN** the default login is on an enabled account whose stored login names a sign-in end a day after that of the login in use, and the owner switches to another account
- **THEN** the account's stored login is unchanged, and the login that was in use is among the unclaimed logins

#### Scenario: A sign-in end is not named

- **WHEN** the login in use of an account is stored and it or the account's stored login does not name when its sign-in ends
- **THEN** the login in use becomes the account's stored login

#### Scenario: The server rejected the stored login

- **WHEN** the login in use of an account is stored, the account's stored login names a later sign-in end, and auto-switch recorded that stored login as rejected by the server
- **THEN** the login in use becomes the account's stored login

### Requirement: The account lists mark a disabled account

`status`, `login --list`, `cvp` and `models --list` SHALL mark a disabled account as disabled
wherever they name it, and their JSON forms SHALL carry `"disabled": true` in that account's object.
`auto status` SHALL mark a disabled account on each text line that names it.
Source: owner, 2026-12-19: choice "Show it", for `status`, `login --list`, `cvp` and `auto status`;
`models --list` and the JSON fields: lead's derivation.

#### Scenario: The default login is on a disabled account

- **WHEN** the default login is on a disabled account
- **THEN** `status` says that the account is disabled, and `status --json` carries `"disabled": true` for it

#### Scenario: The Fable store is on a disabled account

- **WHEN** the Fable store is on a disabled account
- **THEN** `status` says for the Fable store that its account is disabled, and `status --json` carries `"disabled": true` in the Fable store's account

#### Scenario: The lists

- **WHEN** a roster holds a disabled account
- **THEN** `login --list`, `cvp` and `models --list` mark it as disabled, and the JSON form of each carries `"disabled": true` for it

#### Scenario: A line of `auto status` names a disabled account

- **WHEN** `auto status` prints a line that names a disabled account
- **THEN** that line marks the account as disabled
