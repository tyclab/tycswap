## Purpose

Says when removing an account is refused and what a removal leaves behind in the account store.

## ADDED Requirements

### Requirement: Removing an account fails while a session uses one of its logins

Removing an account SHALL fail, and remove nothing, while a session uses its default login, the
Fable store on it, its Mythos login or its former session profile. The error SHALL name each login
in use and each session, by session id or else process id. Both SHALL be checked before the
confirmation and again before anything is deleted.
Source: owner, 2026-12-19: choice "Refuse, clean up"; the names and the two checks: lead's
derivation.

#### Scenario: A session runs on the account's Mythos login

- **WHEN** the owner removes an account while a linked session runs on its Mythos login
- **THEN** the command fails, says that the Mythos login is in use and names that session's id
- **AND** the roster entry, the account's saved logins and the session's link are unchanged

#### Scenario: A session uses the Fable store on the account

- **WHEN** the owner removes the account the Fable store is on while a session recorded for the Fable store runs
- **THEN** the command fails, says that the Fable store is in use and names that session, and the Fable store is unchanged

#### Scenario: A session runs on the default login of the account

- **WHEN** the owner removes the account the default login is on while a session recorded for the default login runs, also where the configuration file names another account
- **THEN** the command fails, says that the default login is in use and names that session

#### Scenario: Two of its logins are in use

- **WHEN** the owner removes an account while one session runs on its Mythos login and another on the Fable store, which is on the account
- **THEN** the error names both logins, each with its session

#### Scenario: A session starts during the confirmation

- **WHEN** a linked session comes up on the account's Mythos login after the owner was asked to confirm and before the answer
- **THEN** the command fails and nothing is removed

#### Scenario: A session runs in the account's former session profile

- **WHEN** the owner removes an account while a session runs in its former session profile
- **THEN** the command fails as it did before this change

#### Scenario: No session uses the account

- **WHEN** the owner removes an account whose logins no session and no reader uses, while sessions run on other accounts' logins
- **THEN** the roster entry and the account's saved logins are removed

#### Scenario: From the dashboard and the terminal UI

- **WHEN** the removal is asked for on the dashboard, in the terminal UI or in the terminal menu while a session uses one of the account's logins
- **THEN** it is refused with the sentence the command prints
- Source: lead's derivation: all of it.

### Requirement: What counts as a use of a login

For a removal, a session SHALL count for the login its link or its session record names. A live
process of the default profile without a session record, an open IDE included, SHALL count for the
default login and for the Fable store, since it may use either. A live reader of a recovered Fable
store SHALL count for the Fable store.
Source: lead's derivation: all of it.

#### Scenario: A session that has no record yet

- **WHEN** an account is removed while a launch that came up on its Mythos login has no session record yet
- **THEN** the removal is refused and names the process

#### Scenario: A reader of a recovered Fable store

- **WHEN** the account a recovered Fable store is on is removed while a registered reader of it is alive
- **THEN** the removal is refused, says that the Fable store is in use and names the reader's process

#### Scenario: A process without a session record

- **WHEN** the account the Fable store is on is removed while a process without a session record runs in the default profile
- **THEN** the removal is refused, says that the Fable store is in use and names the process

#### Scenario: The Mythos login in use without a session

- **WHEN** an account whose Mythos login is the one in use is removed while no session runs on it
- **THEN** the account is removed, and no Mythos login is in use

### Requirement: Removing an account removes what names it

After an account is removed, the usage cache SHALL hold no row for it, the auto-switch states of the
default login and of the Fable store no entry and no failure count, and the roster no active account
when the active number named it. A parked Fable store SHALL not have it ready, no Mythos choice made
by hand SHALL name it, and the release of its former session profile SHALL leave no record.
Source: owner, 2026-12-19: choice "Refuse, clean up"; the last sentence: lead's derivation.

#### Scenario: The removed account had a usage row and an entry

- **WHEN** an account with a usage row and an entry in the default login's state, for a rejection or an identity conflict, is removed, with auto-switch on or off
- **THEN** when the command returns the usage cache holds no row for it and that state holds no entry for it, and the rows and entries of other accounts are unchanged

#### Scenario: An entry in the Fable store's state

- **WHEN** an account with an entry in the Fable store's state is removed, with auto-switch on or off
- **THEN** that state holds no entry for it when the command returns

#### Scenario: The account had another number before

- **WHEN** an account whose usage row and entry an earlier `move` left under its old number is removed
- **THEN** neither names it any more
- Source: lead's derivation: all of it.

#### Scenario: A usage read under way

- **WHEN** an account is removed while its usage is being read, and the read ends after the removal
- **THEN** the usage cache holds no row for it
- Source: lead's derivation: all of it.

#### Scenario: The removed account was the active one

- **WHEN** the account the roster records as active is removed while no session runs
- **THEN** the roster records no active account, and the live login of the default profile stays

#### Scenario: Another account stays the active one

- **WHEN** an account other than the active one is removed
- **THEN** the roster records the same active account as before

#### Scenario: A failure count of the removed account

- **WHEN** an account whose failures auto-switch was counting is removed and another account takes its number
- **THEN** the count does not carry over
- Source: lead's derivation: all of it.

#### Scenario: A parked Fable store has the account ready

- **WHEN** the account a parked Fable store has ready is removed
- **THEN** the store stays parked and has no account ready

#### Scenario: The Mythos login was chosen by hand

- **WHEN** the account whose Mythos login was last chosen by hand is removed
- **THEN** no choice by hand is recorded, and a choice of another account's stays

#### Scenario: A held release of the former session profile

- **WHEN** an account is removed for which the release of its former session profile was held and its refreshed login kept in a recovery file
- **THEN** neither the hold nor the recovery file is left

### Requirement: A cleanup that fails leaves the account removed

Where one of the records that name a removed account cannot be removed, the account SHALL stay
removed, the other records SHALL be removed all the same, and the command and the log SHALL say what
stays behind.
Source: lead's derivation: all of it.

#### Scenario: The usage cache cannot be written

- **WHEN** an account with an entry in the default login's state is removed and its usage row cannot be removed
- **THEN** the account is removed and that state holds no entry for it, and the command and the log say that its usage row stays

#### Scenario: The Mythos login in use cannot be read

- **WHEN** an account is removed while the record of the Mythos login in use is unreadable
- **THEN** the account is removed and the other records that name it are gone, and the command and the log say that this record stays
