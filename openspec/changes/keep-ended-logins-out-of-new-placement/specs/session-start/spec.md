## MODIFIED Requirements

### Requirement: A start comes up on a start account's own login

A start is placed unless the caller brings its own login, settings override authentication, or the
account store cannot be read. A placed start SHALL come up on the own login of a start account,
with a session link of its own, or be refused before the launch. An enabled start account can take
a start while its own login is signed in and has not ended.
Source: owner, 2026-12-20: "allways start at an ummarked account own login"; "Every roster";
2026-12-19: "No new placement" (an ended login).

#### Scenario: One start account can take the start

- **WHEN** a start of a session that is neither Fable nor Mythos is placed and exactly one start account can take it, with or without a marked account in the roster, with auto-switch on or off, for a new session or a resume, whatever that account's model list and usage, and whichever account the default login is on
- **THEN** the process comes up on that account's own login with a session link, and not on the default login or the Fable store

### Requirement: A start passes over a start account that cannot take it

Without `--account`, a start account that is disabled, or whose own login is signed out, has
ended or cannot be read, SHALL stop no start and SHALL get no line: the start goes on to the next
start account.
Source: v0.32.2; an ended login: owner, 2026-12-19: choice "No new placement".

#### Scenario: The first start account cannot take the start

- **WHEN** a start runs without `--account`, the start account that would be taken first is disabled, or its own login holds no token, has ended or cannot be read, and another start account can take the start
- **THEN** the process comes up on that other account's own login and nothing is printed about the first

### Requirement: start --account names the own login to come up on

For a placed start `--account N` SHALL bring the process up on N's own login only: it switches no
shared login and does not decide later placement. N's room is read only for the at-limit notice
(unless a Mythos no-quota line stands) without vetoing N. When N cannot take the start, the start is
refused with exit code 1.
Source: owner, 2026-12-20: choice "Own login only"; v0.32.2 (the at-limit notice); owner,
2026-12-20 23:30: a marked N names no switch of a shared login.

#### Scenario: N can take the start

- **WHEN** N is a start account that can take the start, whatever its model list offers, while other start accounts have room and offer more, and the session is neither Fable nor Mythos
- **THEN** the process comes up on N's own login, and the session is placed as after a start without `--account`

#### Scenario: N is at its limit

- **WHEN** N is a start account that can take the start and is at its limit, and no Mythos no-quota line covers the launch
- **THEN** the process comes up on N's own login, and one line says that it is at its limit

#### Scenario: N carries the mark

- **WHEN** N is a marked OAuth account
- **THEN** nothing is launched, the exit code is 1, and the line says that Account-N carries the no-start mark (without suggesting switching a shared login)

#### Scenario: N is a disabled start account

- **WHEN** N is a start account that is disabled and meets any model eligibility required by the session
- **THEN** the start is refused and the line names `tycswap enable N`

#### Scenario: N's own login is not signed in

- **WHEN** N is an enabled start account that meets any model eligibility required by the session and whose own login is not signed in or has ended
- **THEN** the start is refused and the line names `tycswap login N --lineage mythos`
- Source: owner, 2026-12-19: choice "No new placement": the ended login.

#### Scenario: N's model list offers neither model

- **WHEN** N is an unmarked OAuth account whose known model list offers neither Fable nor Mythos
- **THEN** the start is refused and the line says that the model list of Account-N offers neither Fable nor Mythos

#### Scenario: N names no account

- **WHEN** N names no account of the roster
- **THEN** the start is refused and the line says that there is no such account

#### Scenario: N is an API-key account

- **WHEN** N names an API-key account
- **THEN** the start is refused and the line says that an API-key account starts no session
