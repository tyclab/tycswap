## Purpose

Says when removing an account is refused and what a removal leaves behind in the account store.

## ADDED Requirements

### Requirement: Removing an account fails while a session uses one of its logins

Removing an account SHALL fail, and remove nothing, while a linked session runs on its Mythos
login, or while the Fable store is on that account and a session, a reader or a start uses the
store. The error SHALL say which login is in use and SHALL name each session it can identify, by
its session id or else its process id. Both SHALL be checked before the confirmation and again
before anything is deleted.

#### Scenario: A session runs on the account's Mythos login

- **WHEN** the owner removes an account while a linked session runs on its Mythos login
- **THEN** the command fails, says that the Mythos login is in use and names that session's id
- **AND** the roster entry, the account's saved logins and the session's link are unchanged

#### Scenario: A session uses the Fable store on the account

- **WHEN** the owner removes the account the Fable store is on while a session recorded for the Fable store runs
- **THEN** the command fails, says that the Fable store is in use and names that session, and the Fable store is unchanged

#### Scenario: A start holds the Fable store

- **WHEN** the owner removes the account the Fable store is on while a start holds the store
- **THEN** the command fails and says that a start holds the Fable store

#### Scenario: A session starts during the confirmation

- **WHEN** a linked session comes up on the account's Mythos login after the owner was asked to confirm and before the answer
- **THEN** the command fails and nothing is removed

#### Scenario: A session runs on the default login of the account

- **WHEN** the owner removes the account the default login is on while a session runs in the default profile
- **THEN** the command fails as it did before this change

#### Scenario: No session uses the account

- **WHEN** the owner removes an account that no session, reader or start uses
- **THEN** the roster entry and the account's saved logins are removed

### Requirement: Removing an account removes what names it

After an account is removed, the usage cache SHALL hold no row for it, and the auto-switch state of
the default login and of the Fable store SHALL hold no quarantine entry for it. The roster SHALL
record no active account when the active number named it. Where one of these cannot be removed, the
account SHALL stay removed, and the command and the log SHALL say what stays behind.

#### Scenario: The removed account had a usage row and a quarantine entry

- **WHEN** an account with a usage row and a quarantine entry in the default login's state is removed
- **THEN** the usage cache holds no row for it and that state holds no quarantine entry for it

#### Scenario: A quarantine entry in the Fable store's state

- **WHEN** an account with a quarantine entry in the Fable store's state is removed
- **THEN** that state holds no quarantine entry for it

#### Scenario: The removed account was the active one

- **WHEN** the account the roster records as active is removed while no session runs
- **THEN** the roster records no active account

#### Scenario: Another account stays the active one

- **WHEN** an account other than the active one is removed
- **THEN** the roster records the same active account as before

#### Scenario: The usage cache cannot be written

- **WHEN** an account is removed and its usage row cannot be removed
- **THEN** the account is removed, and the command and the log say that its usage row stays
