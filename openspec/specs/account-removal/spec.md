# account-removal Specification

## Purpose

Says when removing an account is refused and what a removal leaves behind in the account store.

## Requirements

### Requirement: Removing an account fails while a session uses one of its logins

Removing an account SHALL fail, and remove nothing, while a session uses its default login, the
Fable store on it or its Mythos login, and as before while one runs in its former session profile.
This SHALL be checked before the confirmation and again before anything is deleted.
Source: owner, 2026-12-19: choice "Refuse, clean up"; the two checks: lead's derivation; the former
session profile: existing behaviour.

#### Scenario: A session runs on the account's Mythos login

- **WHEN** the owner removes an account while a linked session runs on its Mythos login
- **THEN** the command fails, says that the Mythos login is in use and names that session's id
- **AND** the roster entry, the account's saved logins and the session's link are unchanged

#### Scenario: A session uses the Fable store on the account

- **WHEN** the owner removes the account the Fable store is on while a session recorded for the Fable store runs
- **THEN** the command fails, says that the Fable store is in use and names that session, and the Fable store is unchanged

#### Scenario: A session runs on the default login of the account

- **WHEN** the owner removes the account the default login is on while a session recorded for the default login runs, also where the configuration file names another account or an address outside the roster
- **THEN** the command fails, says that the default login is in use and names that session

#### Scenario: A session starts during the confirmation

- **WHEN** a linked session comes up on the account's Mythos login after the owner was asked to confirm and before the answer
- **THEN** the command fails and nothing is removed

#### Scenario: A session runs in the account's former session profile

- **WHEN** the owner removes an account while a session runs in its former session profile
- **THEN** the command fails as it did before this change

#### Scenario: No session uses the account

- **WHEN** the owner removes an account whose logins no session and no reader uses, while sessions with links run on logins proven to be other accounts'
- **THEN** the roster entry and the account's saved logins are removed

#### Scenario: The configuration file names the account

- **WHEN** the owner removes an account whose logins no session uses, while the configuration file names it and a session whose link is on another account's Mythos login runs or an IDE is open
- **THEN** the account is removed
- Source: lead's derivation from "while a session uses any of the account's logins".

#### Scenario: From the dashboard and the terminal UI

- **WHEN** the removal is asked for on the dashboard, in the terminal UI or in the terminal menu while a session uses one of the account's logins
- **THEN** it is refused with the sentence the command prints
- Source: lead's derivation: all of it.

### Requirement: The refusal names what is in use and what frees it

The error SHALL name each of the default login, the Fable store and the Mythos login that is in use,
with each session on it, by session id or else process id, and what frees it: for the Mythos login
ending or moving its sessions, for the others first a switch, then ending what uses it. It SHALL name
no default-login switch where the configuration file names no account or the profile has no login, and
no Fable switch while a recovered store has readers.
Source: lead's derivation: all of it.

#### Scenario: Two of its logins are in use

- **WHEN** the owner removes an account while one session runs on its Mythos login and another on the Fable store, which is on the account
- **THEN** the error names both logins, each with its session and with what frees it

#### Scenario: A switch frees the account

- **WHEN** the removal was refused for a login that is in the default profile or in the Fable store, because of a session whose own link is on it, the error names a switch of that login, and the owner switches it to another account
- **THEN** the removal goes through while the session runs on, also where the configuration file still names the account

#### Scenario: A switch would be refused

- **WHEN** the removal is refused for the default login or for a process without a link, and no account can be read from the configuration file, or no login from the default profile while its account has no base URL
- **THEN** the error names no switch of the default login, only ending what uses or may use the login

#### Scenario: A recovered Fable store has readers

- **WHEN** the removal is refused for the Fable store while readers of a recovered one are recorded, also where these have ended, or while that record cannot be read
- **THEN** the error names no switch of the Fable store, only ending what uses it

### Requirement: What counts as a use of a login

A session SHALL count for the login its own link is on, else for the one its session record names. A
live process of the default profile with neither SHALL count for the default login and for the Fable
store, and the error SHALL say that it has no session record and may use it. A live reader of a
recovered Fable store SHALL count for that store. An open IDE by itself SHALL count for none.
Source: lead's derivation: all of it.

#### Scenario: A launch that has no record yet

- **WHEN** an account is removed while a launch that came up on its Mythos login has no session record yet
- **THEN** the removal is refused and names the process

#### Scenario: A record without a link

- **WHEN** an account is removed while a session runs that has no link and whose session record names the account's Mythos login
- **THEN** the removal is refused, says that the Mythos login is in use and names the session

#### Scenario: A launch on another account's login

- **WHEN** the account of the default login or of the Fable store is removed while a launch without a session record runs on another account's Mythos login
- **THEN** that launch does not stop the removal

#### Scenario: A reader of a recovered Fable store

- **WHEN** the account a recovered Fable store is on is removed while a registered reader of it is alive
- **THEN** the removal is refused, says that the Fable store is in use and names the reader's process

#### Scenario: A process without a session record

- **WHEN** the account of the default login or of the Fable store is removed while a registered session with neither a link nor a session record runs in the default profile
- **THEN** the removal is refused and names the process as one that may use that login

#### Scenario: An open IDE

- **WHEN** the account of the default login or of the Fable store is removed while an IDE is open and no session runs
- **THEN** the account is removed

### Requirement: Whose the default login is

For a removal, the default login SHALL count as that of the account a switch backs it up for.
Where a switch knows none, as with an address outside the roster in the configuration file, it SHALL
be the account whose saved default login matches the live one, else the one its chain record names.
Else it SHALL count as the assumed owner's and, if there is a login or it has a base URL, the
active account's, and the error SHALL say that its owner is unknown.
Source: lead's derivation: all of it.

#### Scenario: A Fable session's account was removed before

- **WHEN** a Fable session wrote its account into the configuration file, that account was removed, a session runs on the default login, and the owner removes that login's account
- **THEN** the removal is refused, says that the default login is in use and names the session

#### Scenario: No saved login matches

- **WHEN** the live default login matches no saved login and no chain record, the configuration file names an address outside the roster and a session runs on the default login
- **THEN** removing the active account is refused, the error says that the login's owner is not known, and another account's removal is not refused

#### Scenario: The configuration file cannot be read

- **WHEN** a session's link is on the default login and the configuration file cannot be read
- **THEN** where a saved login or the chain record names the login's owner only that account's removal is refused, and else every account's

### Requirement: A use that is likely and not proven stops a removal

While the configuration file names the account's address, or no account can be read from it, a removal
SHALL also be refused beside a session linked to the default login or the Fable store, unless a saved
login, the chain record or the profile endpoint proves that login another account's, and beside a
process without a link of its own, unless both are so proven and the account has no Mythos login.
Source: owner, 2026-12-19: choice "Refuse, clean up"; the rest: lead's derivation.

#### Scenario: A client outlives its session on the Mythos login

- **WHEN** a client started inside a session on the account's Mythos login runs on after that session has ended, the configuration file names the account, and the owner removes it
- **THEN** the removal is refused and names the process as one that has no link of its own and may use a login of the account

#### Scenario: One session in two processes

- **WHEN** a session runs in two processes on two accounts' logins, one of them has no link, and the owner removes the account that one uses while the configuration file names it
- **THEN** the removal is refused, whichever login the session's record names, and names the process

#### Scenario: A sign-in by hand that nothing identifies

- **WHEN** nothing proves whose the login in the default profile or in the Fable store is, a session's link is on it, and the configuration file names an account other than the assumed owner
- **THEN** the removal of that account is refused, and the error says that the login's owner is not known

#### Scenario: Every login is proven to be another account's

- **WHEN** the configuration file names the account, sessions with links run on other accounts' logins, and the default login and the Fable store are proven to be other accounts'
- **THEN** the account is removed

#### Scenario: A plain claude and an account that owns none of these logins

- **WHEN** the configuration file names an account without a Mythos login, a process without a link runs, and the default login and the Fable store are proven to be other accounts'
- **THEN** the account is removed

### Requirement: Removing an account removes what names it

After an account is removed, the usage cache SHALL hold no row for it and the auto-switch states of
the default login and of the Fable store no entry, no record SHALL name its Mythos login as the one
in use, and the roster SHALL record no active account when the active number named it.
Source: owner, 2026-12-19: choice "Refuse, clean up"; the Mythos login in use: existing behaviour.

#### Scenario: The removed account had a usage row and an entry

- **WHEN** an account with a usage row and an entry in the default login's state, for a rejection or an identity conflict, is removed, with auto-switch on or off
- **THEN** when the command returns the usage cache holds no row for it and that state holds no entry for it, and the rows and entries of other accounts are unchanged

#### Scenario: An entry in the Fable store's state

- **WHEN** an account with an entry in the Fable store's state is removed, with auto-switch on or off
- **THEN** that state holds no entry for it when the command returns

#### Scenario: The account had another number before

- **WHEN** an account whose usage row and entry an earlier `move` left under its old number is removed, and no account left has its address
- **THEN** neither names it any more
- Source: lead's derivation: all of it.

#### Scenario: A usage read under way

- **WHEN** an account is removed while its usage is being read, and the read ends after the removal
- **THEN** the usage cache holds no row for it
- Source: lead's derivation: all of it.

#### Scenario: The Mythos login in use without a session

- **WHEN** an account whose Mythos login is the one in use is removed while no session runs on it
- **THEN** the account is removed, and no Mythos login is in use

#### Scenario: The removed account was the active one

- **WHEN** the account the roster records as active is removed while no session runs
- **THEN** the roster records no active account, and the live login of the default profile stays

#### Scenario: A switch without an active account

- **WHEN** the roster records no active account, nothing names the live login's account, and `tycswap switch --strategy best` or `next-available` stays because usage is unknown or the other accounts are at their limits
- **THEN** it says that it stays on the current login, and names no account number
- Source: lead's derivation: all of it.

#### Scenario: Another account stays the active one

- **WHEN** an account other than the active one is removed
- **THEN** the roster records the same active account as before

### Requirement: Nothing recorded by number outlives the account

After a removal no failure count, no Mythos choice made by hand and no hold of a former session
profile's release SHALL name the account's number or one no account has. What names the number of
another account SHALL stay, and so SHALL a hold and a recovery file under another number while an
account left has the same address. A parked Fable store SHALL not have the account ready, and else no
recovery file SHALL hold its login.
Source: lead's derivation: all of it.

#### Scenario: A failure count of the removed account

- **WHEN** an account whose failures auto-switch was counting is removed and another account is added under its number
- **THEN** the count does not carry over

#### Scenario: The Mythos login was chosen by hand

- **WHEN** the account whose Mythos login was last chosen by hand is removed
- **THEN** no choice by hand is recorded, and a choice of another account's stays

#### Scenario: A held release of the former session profile

- **WHEN** an account is removed for which the release of its former session profile was held and its refreshed login kept in a recovery file
- **THEN** neither the hold nor the recovery file is left

#### Scenario: Records under a number the account had before

- **WHEN** an account with a failure count, a Mythos choice made by hand, a hold and a recovery file is moved to another number and then removed
- **THEN** none of them is left, and where another account has taken the old number only the recovery file goes

#### Scenario: Another account has the same address

- **WHEN** of two accounts with one address in two organizations one was moved to another number and the other is removed
- **THEN** the recovery file, the hold and the auto-switch entries the move left under the old number stay

#### Scenario: A parked Fable store has the account ready

- **WHEN** the account a parked Fable store has ready is removed
- **THEN** the store stays parked and has no account ready

### Requirement: A cleanup that fails leaves the account removed

Where one of the records that name a removed account cannot be removed, or the usage cache or an
auto-switch state cannot be read, the account SHALL stay removed, the other records SHALL be removed
all the same, and the command and the log SHALL say what stays. After a removal from the dashboard
or the terminal UI the log alone says it.
Source: lead's derivation: all of it.

#### Scenario: The usage cache cannot be written

- **WHEN** an account with an entry in the default login's state is removed and its usage row cannot be removed
- **THEN** the account is removed and that state holds no entry for it, and the command and the log say that its usage row stays

#### Scenario: A file that cannot be read

- **WHEN** an account is removed while the usage cache and the auto-switch states are there and cannot be read
- **THEN** the account is removed, and the command and the log say for each of them that the record stays

#### Scenario: The Mythos login in use cannot be read

- **WHEN** an account is removed while the record of the Mythos login in use is unreadable
- **THEN** the account is removed and the other records that name it are gone, and the command and the log say that this record stays
