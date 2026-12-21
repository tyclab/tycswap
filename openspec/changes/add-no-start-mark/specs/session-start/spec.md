## Purpose

Where the process of a session started with `tycswap start` on Linux or in WSL comes up, who
decides where the session runs afterwards, and the no-start mark with which the owner keeps an
account from starting sessions.

## ADDED Requirements

### Requirement: The no-start mark decides which accounts start sessions

An OAuth account without the no-start mark is a start account. An account's own login is the login
that `tycswap login ID --lineage mythos` signs in for that account alone. For a start that it
places, tycswap SHALL choose no login of a marked account for the process, for any model and with
auto-switch on or off.
Source: owner decision, 2026-12-19.

#### Scenario: A marked account holds every shared login

- **WHEN** the default login and the Fable store are on a marked account, that account and one start account, whose model list offers Fable, each hold a signed-in own login, and a session of Opus, Fable or of no known model starts with auto-switch on or off
- **THEN** the process comes up on the start account's own login

### Requirement: A marked account serves sessions that started elsewhere

The placement after a start, the auto-switch runs, `tycswap use` and a switch by hand SHALL read no
no-start mark: a marked account's default login, Fable login and own login serve sessions as any
other account's do.
Source: owner decision, 2026-12-19.

#### Scenario: Only marked accounts hold a Fable login

- **WHEN** every account that holds a Fable login carries the mark, the Fable store is usable and has room, and a Fable session that came up on a start account's own login is placed
- **THEN** it runs on the Fable store

#### Scenario: The Mythos login in use is a marked account's

- **WHEN** the Mythos login in use is a marked account's own login, ready, with room, and permitting Mythos in its allocation, and a new Mythos session that came up on a start account's own login is placed
- **THEN** it runs on the marked account's own login

### Requirement: A start comes up on a start account's own login

A start is placed unless the caller brings its own login, settings override authentication, or the
account store cannot be read. A placed start SHALL either come up on the own login of a start
account, with a session link of its own, or be refused before the launch. An account can take a
start when it is an enabled start account whose own login is signed in.
Source: owner decision, 2026-12-20.

#### Scenario: One start account can take the start

- **WHEN** a start of a session that is neither Fable nor Mythos is placed and exactly one start account can take it, with or without a marked account in the roster, with auto-switch on or off, for a new session or a resume, whatever that account's model list and usage, and whichever account the default login is on
- **THEN** the process comes up on that account's own login with a session link, and not on the default login or the Fable store

### Requirement: A start passes over a start account that cannot take it

Without `--account`, a start account that is disabled, or whose own login is signed out or cannot
be read, SHALL stop no start and SHALL get no line: the start goes on to the next start account.
Source: owner decision, 2026-12-20; that nothing is printed about it is proposed.

#### Scenario: The first start account cannot take the start

- **WHEN** a start runs without `--account`, the start account that would be taken first is disabled, or its own login holds no token or cannot be read, and another start account can take the start
- **THEN** the process comes up on that other account's own login and nothing is printed about the first

### Requirement: A start takes the start account whose model list offers the most

Without `--account`, of the start accounts that can take the start one on the first of these steps
SHALL be taken: its model list offers Fable and Mythos; it offers the session's model, where that
is Fable or Mythos; it offers one of the two; it offers neither. A force, a plan or an unknown
model list is no offer. A Mythos and a Fable session take only the accounts that their own
requirements admit.
Source: owner decision, 2026-12-20 (both first, else Fable); the further steps are proposed.

#### Scenario: Both models before room

- **WHEN** two start accounts can take the start, the first in roster order offers Fable alone and has room, and the second offers Fable and Mythos and is at its limit
- **THEN** the process comes up on the second account's own login, and one line says that it is at its limit

#### Scenario: No start account offers Mythos

- **WHEN** a session that is neither Fable nor Mythos starts, no start account that can take it offers Mythos, the first in roster order offers neither model and the second offers Fable
- **THEN** the process comes up on the second account's own login

#### Scenario: The session's own model

- **WHEN** a Mythos session starts, no start account that can take it offers both models, the first in roster order offers Fable alone and the second Mythos alone
- **THEN** the process comes up on the second account's own login

#### Scenario: A force is no offer

- **WHEN** the first start account in roster order runs Mythos by force while its model list offers Fable alone, and the second's model list offers Fable and Mythos
- **THEN** the process comes up on the second account's own login

#### Scenario: The settings file cannot be read

- **WHEN** the settings file is no valid settings file, the first start account in roster order offers Fable alone and the second offers Fable and Mythos
- **THEN** the process comes up on the second account's own login

### Requirement: Room and roster order decide between start accounts with the same offer

Among start accounts on the same step, one with room SHALL precede one at its limit, with roster
order breaking ties. Room checks auto-switch windows (missing cached usage counts as room);
unreadable settings skip room so roster order decides. An at-limit own login still starts with one
at-limit line unless a Mythos no-quota line stands instead.
Source: as built, v0.32.2; unreadable-settings room skip and at-limit own-login line proposed.

#### Scenario: The same offer, one with room

- **WHEN** two start accounts that can take the start offer the same models, the first in roster order is at its limit and the second has room
- **THEN** the process comes up on the second account's own login

#### Scenario: The same offer, none with room

- **WHEN** two start accounts that can take the start offer the same models and both are at their limit
- **THEN** the process comes up on the first account's own login, and one line says that it is at its limit

#### Scenario: No cached usage

- **WHEN** two start accounts that can take the start offer the same models, the first in roster order is at its limit and the second has no cached usage
- **THEN** the process comes up on the second account's own login

#### Scenario: Unreadable settings skip room ranking

- **WHEN** the settings file cannot be read and two start accounts offer the same models, with the first in roster order at its limit and the second having room
- **THEN** the start succeeds without failing on settings and the process comes up on the first account's own login

### Requirement: A start switches and holds no login

A start SHALL leave the default login, the Fable store and the Mythos login in use on their
accounts, SHALL hold none of them against auto-switch, and SHALL choose no Mythos login in use. The
one exception is a Fable start that prepares a parked or recovered Fable store.
Source: owner decision, 2026-12-20.

#### Scenario: The shared logins stay

- **WHEN** the default login and the Fable store are each on a marked, a disabled or an at-limit account, the Fable store is neither parked nor on a recovered login, and a session of any model is launched
- **THEN** at the launch both are on the accounts they were on, and no start hold exists

#### Scenario: No Mythos login in use is chosen

- **WHEN** no Mythos login in use is chosen and a session that is not Mythos starts
- **THEN** none is chosen after the launch and after the hook

### Requirement: A start that no start account can take is refused

When no start account can take a placed start, the start SHALL be refused before launch: exit code
1, nothing launched or switched, and stderr plus log carry one line saying why and naming the next
repair command. An empty roster takes priority over `--account`; otherwise automatic search
(without `--account`) walks repair steps over model-eligible accounts.
Source: owner decision, 2026-12-20; empty-roster priority and four-step repair order are proposed.

#### Scenario: Enabled start accounts without a signed-in own login

- **WHEN** a placed start runs without `--account`, at least one model-eligible enabled start account exists, and none of them holds a signed-in own login
- **THEN** the start is refused and the line names `tycswap login ID --lineage mythos` for the one of them that would be taken first once signed in

#### Scenario: Every start account is disabled

- **WHEN** a placed start runs without `--account`, model-eligible start accounts exist, and every one is disabled
- **THEN** the start is refused and the line names `tycswap enable ID` for the first of them

#### Scenario: Every OAuth account is marked

- **WHEN** a placed start runs without `--account`, the roster holds model-eligible OAuth accounts, and every one carries the mark
- **THEN** the start is refused and the line names `tycswap start --allow ID` for the first of them

#### Scenario: No OAuth account

- **WHEN** a placed start runs without `--account`, the roster holds accounts, and none of them is an OAuth account
- **THEN** the start is refused and the line names `tycswap add --login`

#### Scenario: A roster without accounts

- **WHEN** the account store can be read and holds no account, and `tycswap start` runs with or without `--account`
- **THEN** the start is refused (taking priority over missing-account lookup) and the line names `tycswap add --login`

#### Scenario: The named commands repair it

- **WHEN** a start without `--account` of a session that is neither Fable nor Mythos is refused because no start account can take it, the owner runs the command its line names and it succeeds, and does so again after a second and a third such refusal
- **THEN** the fourth start is not refused for want of a start account

### Requirement: start --account names the own login to come up on

For a placed start `--account N` SHALL bring the process up on N's own login only: it switches no
shared login and does not decide later placement. N's room is read only for the at-limit notice
(unless a Mythos no-quota line stands) without vetoing N. Model eligibility precedes enable or
sign-in; when N cannot start, exit 1.
Source: owner decision, 2026-12-20; eligibility-first order and notice-only room read proposed.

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

- **WHEN** N is an enabled start account that meets any model eligibility required by the session and whose own login is not signed in
- **THEN** the start is refused and the line names `tycswap login N --lineage mythos`

#### Scenario: N fails model eligibility and is also signed out or disabled

- **WHEN** a Mythos or Fable session starts with `--account N`, and N is an unmarked OAuth account that fails the session's model eligibility and is also disabled or lacks a signed-in own login
- **THEN** the start is refused for model eligibility rather than asking to enable or sign in N

#### Scenario: N names no account

- **WHEN** the roster holds at least one account and N names no account of the roster
- **THEN** the start is refused and the line says that there is no such account

#### Scenario: N is an API-key account

- **WHEN** N names an API-key account
- **THEN** the start is refused and the line says that an API-key account starts no session

### Requirement: A Mythos session comes up only on an account whose model list offers Mythos

A start whose session's model is Mythos SHALL take only a start account whose model list offers
Mythos. A force does not stand in for the list. Where no start account that can take the start
offers Mythos, or `--account N` names one that does not, the start SHALL be refused before the
launch as any refused start. It SHALL never be launched as a session of another model.
Source: owner decision, 2026-12-20.

#### Scenario: A start account whose model list offers Mythos can take the start

- **WHEN** a Mythos session starts, the first start account in roster order can take the start and its model list does not offer Mythos, and the second can take it and its model list offers Mythos
- **THEN** the process comes up on the second account's own login

#### Scenario: The account whose model list offers Mythos needs its sign-in

- **WHEN** a Mythos session starts without `--account`, start accounts whose model list does not offer Mythos can take the start, and the one enabled start account whose model list offers Mythos holds no signed-in own login
- **THEN** nothing is launched, the exit code is 1, and the line names `tycswap login ID --lineage mythos` for that account

#### Scenario: Only marked accounts offer Mythos

- **WHEN** a Mythos session starts without `--account` and every account whose model list offers Mythos carries the mark, even if a disabled unmarked account that does not offer Mythos exists
- **THEN** nothing is launched, the exit code is 1, and the line names `tycswap start --allow ID` for the first Mythos-offering account

#### Scenario: No account's model list offers Mythos

- **WHEN** a Mythos session starts, no account's model list offers Mythos and no account runs Mythos by a force
- **THEN** nothing is launched, the exit code is 1, and the line says that no account's model list offers Mythos and names `tycswap add --login`

#### Scenario: The only start account for Mythos runs it by a force alone

- **WHEN** a Mythos session starts, one start account can take a start and runs Mythos by a force while its model list does not offer Mythos, and no other account's model list offers Mythos
- **THEN** nothing is launched, the exit code is 1, and the line says that this account runs Mythos by a force alone, that a Mythos session starts only on an account whose model list offers Mythos, and names `tycswap add --login`

#### Scenario: --account names an account whose model list does not offer Mythos

- **WHEN** a Mythos session starts with `--account N`, and N can take a start and its model list does not offer Mythos, no force being set
- **THEN** nothing is launched, the exit code is 1, and the line says that the model list of Account-N does not offer Mythos

#### Scenario: --account names an account that runs Mythos by a force alone

- **WHEN** a Mythos session starts with `--account N`, and N can take a start and runs Mythos by a force while its model list does not offer Mythos
- **THEN** nothing is launched, the exit code is 1, and the line says that Account-N runs Mythos by a force alone and that a Mythos session starts only on an account whose model list offers Mythos

### Requirement: A Fable session comes up only on an account that runs Fable without a force

A start whose session's model is Fable SHALL take only a start account that runs Fable without a
force: its model list offers Fable, or that list is not known and its plan runs Fable. Where none
can take the start, or `--account N` names another account, the start SHALL be refused before the
launch as any refused start.
Source: owner decision, 2026-12-19 (a start that nobody can take is refused, and no other model stands in); that the account's model list must offer Fable is proposed.

#### Scenario: A start account whose model list offers Fable can take the start

- **WHEN** a Fable session starts, the first start account in roster order can take the start and its model list does not offer Fable, and the second can take it and its model list offers Fable
- **THEN** the process comes up on the second account's own login

#### Scenario: A model list that is not known

- **WHEN** a Fable session starts and the one start account that can take the start has no known model list and a plan that runs Fable
- **THEN** the process comes up on that account's own login

#### Scenario: The account that runs Fable needs its sign-in

- **WHEN** a Fable session starts without `--account`, start accounts that do not run Fable without a force can take the start, and the one enabled start account that runs Fable without a force holds no signed-in own login
- **THEN** nothing is launched, the exit code is 1, and the line names `tycswap login ID --lineage mythos` for that account

#### Scenario: Only marked accounts offer Fable

- **WHEN** a Fable session starts without `--account` and every account that runs Fable without a force carries the mark, even if a disabled unmarked account that does not run Fable exists
- **THEN** nothing is launched, the exit code is 1, and the line names `tycswap start --allow ID` for the first Fable-eligible account

#### Scenario: No account runs Fable without a force

- **WHEN** a Fable session starts, no account runs Fable without a force and none runs it by a force
- **THEN** nothing is launched, the exit code is 1, and the line says that no start account runs Fable without a force and names `tycswap add --login`

#### Scenario: The only start account for Fable runs it by a force alone

- **WHEN** a Fable session starts, one start account can take a start and runs Fable by a force while its model list does not offer Fable, and no other account runs Fable without a force
- **THEN** nothing is launched, the exit code is 1, and the line says that this account runs Fable by a force alone, that a force does not stand in for a Fable start, and names `tycswap add --login`

#### Scenario: --account names an account whose model list does not offer Fable

- **WHEN** a Fable session starts with `--account N`, and N can take a start and its model list does not offer Fable, no force being set
- **THEN** nothing is launched, the exit code is 1, and the line says that the model list of Account-N does not offer Fable

#### Scenario: --account names an account with unknown model list and non-Fable plan

- **WHEN** a Fable session starts with `--account N`, N has no known model list, its plan does not run Fable, and no Fable force is set
- **THEN** nothing is launched, the exit code is 1, and the line says that Account-N's plan does not run Fable

#### Scenario: --account names an account that runs Fable by a force alone

- **WHEN** a Fable session starts with `--account N`, and N can take a start and runs Fable by a force while its model list does not offer Fable
- **THEN** nothing is launched, the exit code is 1, and the line says that Account-N runs Fable by a force alone and that a force does not stand in for a Fable start

### Requirement: A Mythos session is launched also where every Mythos login is at its limit

Where a start account whose model list offers Mythos can start and no ready Mythos login has room,
the start SHALL launch with one no-quota line (naming the first known return) instead of a second
at-limit line. The hook places it on a qualifying default login, else it stays on its own login.
Source: as built, v0.32.2, for launching with a notice; hook move to default (also with --account) and return-time line on default fallback are proposed.

#### Scenario: The default login can serve

- **WHEN** a new Mythos session starts, with or without `--account`, every ready Mythos login is at its limit, and the default login's account is enabled, verified from its credential, runs Mythos, holds Mythos in its allocation and has Mythos room
- **THEN** the session is launched with one no-quota line, its hook moves it to the default login, and the session is recorded so Mythos demand is counted on the default login

#### Scenario: No login has room

- **WHEN** a new Mythos session starts, with or without `--account`, every ready Mythos login is at its limit, no Mythos login in use is chosen, and the default login's account does not run Mythos or has no Mythos room
- **THEN** the session is launched with one no-quota line saying when the first Mythos login returns (no duplicate at-limit notice), stays on its own login, and that own login becomes the Mythos login in use

#### Scenario: No reset time is known

- **WHEN** a new Mythos session starts while every ready Mythos login is at its limit and all cached reset times are missing or invalid
- **THEN** the session is launched and one line says that no Mythos login has quota without inventing a return time

#### Scenario: A Mythos login gets room later

- **WHEN** a Mythos session that was placed on the default login or stayed on its own login for want of room reports its model in a status line while a ready Mythos login has room again, with auto-switch on or off
- **THEN** it is moved to that Mythos login

### Requirement: A start with the caller's own login is launched unchanged

With a non-empty `CLAUDE_CONFIG_DIR` or auth/storage override var, or `--bare` before `--`, starts
without explicit `--mythos` (bare queued-Mythos and `--model` included) SHALL launch unchanged
without opening the store or linking (passing an outer link target when nested). Explicit
`--mythos` SHALL refuse caller overrides (exit 1). Empty vars, `--bare` after `--`, and managed
paths are no caller login.
Source: as built, v0.32.2; ignoring empty vars and `--bare` after `--` proposed.

#### Scenario: Without --account

- **WHEN** the caller brings its own login and runs without `--mythos` or `--account` (including `claude --model ...`)
- **THEN** the command is launched, tycswap prints nothing, and the exit code is the command's

#### Scenario: With --account

- **WHEN** the caller brings its own login and runs without `--mythos`, giving `--account N` for any N
- **THEN** one line says that the requested account is skipped and why, and the command is launched unchanged

#### Scenario: A start inside a linked session

- **WHEN** `tycswap start` runs inside a session that tycswap linked, and the caller brings no login of its own
- **THEN** the start is placed as any start and gets a session link of its own, and the outer session's link stays bound to the outer session

#### Scenario: The caller's own login inside a linked session

- **WHEN** the caller brings its own login for a Claude Code command inside a session that tycswap linked
- **THEN** the command is launched without a session link, on the login the outer session's link points at, and the outer session's link stays bound to the outer session

#### Scenario: Explicit Mythos start with the caller's own login

- **WHEN** `tycswap start --mythos` runs and the caller brings its own login
- **THEN** nothing is launched, the exit code is 1, and the line names what the caller brought

#### Scenario: Bare start with the caller's own login while next start is Mythos

- **WHEN** the next start is set to Mythos, a bare `tycswap start` runs, and the caller brings its own login
- **THEN** the account store is not opened, the queued next-start request stays untouched, and the command is launched unchanged

#### Scenario: Empty storage override variable against a marked default

- **WHEN** `CLAUDE_SECURESTORAGE_CONFIG_DIR` is set to an empty string while the default login is on a marked account and a start account can take the start
- **THEN** the start is placed on the start account's own login with a session link

#### Scenario: --bare after Claude's option terminator against a marked default

- **WHEN** `tycswap start -- claude -- --bare` runs while the default login is on a marked account and a start account can take the start
- **THEN** the start is placed on the start account's own login with a session link

### Requirement: A start is refused while settings override authentication

After the store gate, before launching any placed start and after any allocation wait, tycswap
SHALL check effective Claude settings (`--settings`, `--setting-sources`) for auth overrides or
unreadable JSON and process provider env vars (`ANTHROPIC_BASE_URL`, `CLAUDE_CODE_USE_*`). Active
overrides refuse with exit 1 naming only source and key.
Source: owner decision, 2026-12-20; non-Mythos scope, CLI settings flags, corrupt JSON, and post-wait recheck proposed.

#### Scenario: Managed API-key endpoint active in shared settings

- **WHEN** a managed API-key endpoint is active in effective Claude Code user settings and a placed start (Mythos or non-Mythos) runs
- **THEN** nothing is launched, the exit code is 1, shared settings stay unchanged, no secret value is printed, and the line guides switching default to an OAuth account or running `claude` directly

#### Scenario: Effective settings auth override, unreadable Claude settings, or process provider env var

- **WHEN** an effective `--settings` (file or inline JSON) or `--setting-sources`-included `.claude/settings*.json` sets `apiKeyHelper`, `env.ANTHROPIC_BASE_URL`, `env.ANTHROPIC_AUTH_TOKEN`, or a provider/identity auth key, or contains unreadable JSON (distinct from tycswap's optional `settings.json`), or a process provider env var (`ANTHROPIC_BASE_URL`, `CLAUDE_CODE_USE_*`) is set, and a placed start runs
- **THEN** nothing is launched, the exit code is 1, settings stay unchanged, and the line names only the source and key (no secret values)

#### Scenario: Excluded setting source does not refuse the start

- **WHEN** `--setting-sources` excludes the Claude settings file that holds an auth override, no other effective source or provider env var overrides authentication, and a start account can take the start
- **THEN** the start succeeds on the start account's own login with a session link

#### Scenario: Endpoint or auth override appears while an allocation question is open

- **WHEN** a pre-launch allocation question is open, a switch activates a managed API-key endpoint or effective Claude settings gain an auth override, and the owner answers "Use"
- **THEN** nothing is launched, the exit code is 1, no session link or Fable reader pin is left behind, settings stay unchanged, and the line names only the source and key

#### Scenario: Plain managed API key on the default login

- **WHEN** the default login holds a plain managed API key with no endpoint in effective Claude Code settings, and a start account can take the start
- **THEN** the start succeeds on the start account's own login with a session link

### Requirement: A start that cannot read the account store is launched on the caller's login

When the account store cannot be read — it is no directory, belongs to another user, stays writable
by others, cannot be opened, or the user is root outside a container — the start SHALL print one
notice and launch the command on the caller's login without a link. It SHALL instead be refused
where a roster file exists and the model is Opus, Fable or Mythos, where the store cannot be
opened beside a roster file, and where the roster is no valid roster.
Source: owner decision, 2026-12-19.

#### Scenario: No roster file

- **WHEN** the store cannot be read and holds no roster file
- **THEN** the notice is printed and the command is launched on the caller's login

#### Scenario: A roster file and no model to check

- **WHEN** the store is no directory, belongs to another user, stays writable by others or the user is root, a roster file exists, and the session's model is none of Opus, Fable and Mythos
- **THEN** the notice is printed and the command is launched on the caller's login

#### Scenario: A roster file and a model to check

- **WHEN** the store is no directory, belongs to another user, stays writable by others or the user is root, a roster file exists, and the session's model is Opus, Fable or Mythos
- **THEN** the start is refused with exit code 1 and a line that the launch's allocation cannot be verified

#### Scenario: The store cannot be opened

- **WHEN** the store's directory can be read, the store cannot be opened, and a roster file exists
- **THEN** the start is refused with exit code 1 for every model, with a line that the account for the launch cannot be verified

#### Scenario: A roster file that cannot be parsed

- **WHEN** the store can be read and its roster file is no valid roster
- **THEN** the start is refused with a non-zero exit code for every model, and stderr names the roster file

### Requirement: A placed start that gets no session link is refused

When the command of a placed start is not Claude Code, its session link cannot be made, or the
file of session records cannot be read, the start SHALL be refused before the launch: exit code 1,
nothing launched, nothing switched, and one line that says that `tycswap start` starts Claude Code,
or names what failed.
Source: proposed.

#### Scenario: A command that is not Claude Code

- **WHEN** `tycswap start -- other-command` runs as a placed start
- **THEN** nothing is launched, the exit code is 1, and the line says that `tycswap start` starts Claude Code

#### Scenario: The link cannot be made

- **WHEN** a placed start of Claude Code cannot make a session link for its process
- **THEN** nothing is launched, the exit code is 1, no link is left behind, and the line names what failed

#### Scenario: The session records cannot be read

- **WHEN** a placed start of Claude Code, new or a resume, finds that the file of session records is no valid file
- **THEN** nothing is launched, the exit code is 1, no link is left behind, and the line names that file

### Requirement: The start hands the session to its hook

The start SHALL pass the session link, its read model family (distinguishing an explicit override
from a settings default), and its allocation answer, with no return login. The hook SHALL bind the
link using Claude Code's reported model first, then any explicit override, then the session's
recorded family ahead of a settings default, and print nothing.
Source: as built, v0.32.2; allocation handover and settings-default precedence are proposed.

#### Scenario: Claude Code names a model

- **WHEN** the hook's input names a session and a model
- **THEN** the link is bound to that session with the family of the model Claude Code names

#### Scenario: Claude Code names no model

- **WHEN** the hook's input names a session and no model, as in print mode, the session has no recorded model family, and the start read a model family
- **THEN** the link is bound to that session with the family the start read

#### Scenario: Resume without a session id and a settings default model

- **WHEN** `--continue` resumes a session recorded on Mythos or Fable (with or without a saved link) while Claude Code's settings default model is Opus and the hook reports no model
- **THEN** the link is bound with the session's recorded family rather than the settings default, and placement places the session by that recorded family

#### Scenario: A hook that is no session start

- **WHEN** the hook runs for `clear` or `compact`
- **THEN** nothing is bound and nothing is moved

### Requirement: The hook asks the placement where the session runs

After binding, the hook SHALL call the one placement shared by status lines and `tycswap use`,
moving the session before its first request except when a late allocation decision runs the broker
detached. The launch login counts as no placement; first placement is persisted even on an
unchanged target (also on missed-hook status repair). The hook's log names launch login and outcome.
Source: owner decision, 2026-12-20; unreadable settings default fallback proposed.

#### Scenario: An Opus, Sonnet or Haiku session

- **WHEN** a session of Opus, Sonnet or Haiku came up on a start account's own login, and the default login is on an OAuth account that is enabled, verified and has room
- **THEN** it is moved to the default login

#### Scenario: A Fable session

- **WHEN** a Fable session came up on a start account's own login, and the Fable store is usable, has room and is neither parked nor on a recovered login
- **THEN** it is moved to the Fable store

#### Scenario: A Mythos session and a Mythos login in use

- **WHEN** a new Mythos session came up on a start account's own login that has Mythos room itself, and another account's own login is the Mythos login in use, ready, with room, and permitting Mythos in its allocation
- **THEN** it is moved to the Mythos login in use

#### Scenario: Excluded Mythos selection yields to a permitted ready login outside manual hold

- **WHEN** a new Mythos session came up on a start account's own login, the selected Mythos login excludes Mythos from its allocation without an active manual hold, and another ready Mythos login with room permits Mythos
- **THEN** it is moved to the permitted ready Mythos login (whereas under an active manual hold the selected login is chosen and its allocation question applies)

#### Scenario: A Mythos session and no Mythos login in use

- **WHEN** a new Mythos session came up on a start account's own login, no Mythos login in use is chosen, and another account's ready own login is the best-ranked one with room
- **THEN** it is moved to that login, which becomes the Mythos login in use

#### Scenario: The best Mythos login is the one it came up on

- **WHEN** a new Mythos session, or a resumed one without a valid recorded login on another account, came up on a start account's own login, no Mythos login in use is chosen, and that own login is the best-ranked ready one with room
- **THEN** it stays there, first placement is persisted on the link, that login becomes the Mythos login in use, and the hook's log line says that the session was placed there

#### Scenario: Missed hook repaired on the first status line

- **WHEN** a new Mythos session came up on a start account's own login without its hook running and another ready Mythos login is the Mythos login in use with room, even with auto-switch off
- **THEN** the first status line treats the session as not yet placed and moves it to the Mythos login in use

#### Scenario: Unreadable settings do not fail hook placement

- **WHEN** the settings file cannot be read and the hook places a session that came up on a start account's own login
- **THEN** the hook places the session using default settings instead of failing placement

### Requirement: A destination that cannot serve leaves the session on its own login

Where the login a session belongs on is on a disabled account, or its account cannot be verified
from its credential, the placement SHALL leave the session on the own login it came up on and say
why in the hook's log line. It SHALL switch no shared login and move no other session.
Source: as built, v0.32.2, at the placement; dropping the start's refusal for a disabled or unverified default login is proposed.

#### Scenario: The destination's account is disabled or cannot be verified

- **WHEN** a session that came up on a start account's own login belongs on the default login or the Fable store, and that login's account is disabled or cannot be verified from its credential
- **THEN** the session stays on the own login, the hook's log line says why, that login stays on its account and no other session moves

### Requirement: A session joins a shared login at its limit

A session that its hook takes off the own login it came up on SHALL join the default login or the
Fable store also where that login's account is at its limit, and one auto-switch run of both stores
SHALL follow. The hook itself switches no shared login; the one exception is the idle default login
for an Opus session.
Source: as built, v0.32.2.

#### Scenario: The default login's account is at its limit

- **WHEN** a session that came up on a start account's own login belongs on the default login, whose account is enabled, verified and at its limit
- **THEN** the session is placed on the default login and one auto-switch run follows

#### Scenario: The Fable store's account is at its limit

- **WHEN** a Fable session that came up on a start account's own login belongs on the Fable store, whose account is at its limit, and the default login's account has no Fable room either
- **THEN** the session is placed on the Fable store and one auto-switch run follows

### Requirement: A session without a known model is placed on the default login

A session whose model neither Claude Code nor the start knows SHALL belong on the default login and
be moved there after its start. No allocation question is asked for it and no idle default login
moves for it. It SHALL be placed by its model once a status line reports one.
Source: owner decision, 2026-12-20.

#### Scenario: No model at the hook

- **WHEN** the hook's input names no model, the start read none, the session has no recorded model family, and the default login is on an OAuth account that is enabled and verified, whatever its allocation
- **THEN** the session is moved to the default login and no question is asked

#### Scenario: The model is learned later

- **WHEN** that session's status line later reports a Mythos model while a ready Mythos login has room
- **THEN** the session is moved to that Mythos login

#### Scenario: A later status line names no model

- **WHEN** a session already placed on a Mythos or Fable login reports an empty model in a status line
- **THEN** its recorded model family and login stay unchanged

### Requirement: A resumed session returns to the Mythos login it is recorded on

A resume SHALL come up as any start does. Where a resumed Mythos session is recorded on a ready own
login with room, the placement SHALL keep or move it there over fresh ranking. Else it is placed as
new, with the start's line naming why when the session id was known before launch, or the hook's
log line when learned at binding (hook silent). An unreadable record refuses no resume.
Source: as built, v0.32.2; that an unreadable record refuses no resume is proposed.

#### Scenario: The recorded login can serve

- **WHEN** a Mythos session is resumed whose recorded own login is ready and has room, and it comes up on another start account's own login
- **THEN** it is moved to the recorded login

#### Scenario: The recorded login is the one it came up on

- **WHEN** a Mythos session recorded on a ready own login with room comes up on that same own login while another Mythos login is selected or ranks higher
- **THEN** its hook keeps it on the recorded login instead of moving it to the other login

#### Scenario: The recorded login cannot serve

- **WHEN** a Mythos session is resumed by session id whose recorded own login is at its limit, signed out, or of a disabled or removed account
- **THEN** it is placed as a new Mythos session, and the start's line says what is wrong with the recorded login

#### Scenario: Continue without a session id

- **WHEN** `--continue` resumes the last session, which still wants Mythos and is recorded on an own login that is ready and has room
- **THEN** it comes up on a start account's own login and its hook moves it to the recorded login

#### Scenario: Continue whose recorded login is unavailable or damaged

- **WHEN** `--continue` resumes a session whose recorded login is unavailable or whose record is damaged
- **THEN** the start prints no recorded-login line, the hook prints nothing, logs the diagnosis, and places the session as a new session of its model

#### Scenario: A login chosen with tycswap use

- **WHEN** a session whose owner chose its login with `tycswap use` is resumed with the same model family
- **THEN** its hook places it on the chosen login

#### Scenario: The record of this session is damaged

- **WHEN** a session is resumed by session id whose own record cannot be read while the records of other sessions can, no running process holds the link that record names, and a start account can take the start
- **THEN** it comes up on that account's own login with a new session link, its hook replaces the record and leaves the other sessions' records as they are, it is placed as a new session of its model, and the start's line says that the recorded login is unavailable

#### Scenario: A damaged record whose link a running process holds

- **WHEN** a session is resumed whose own record cannot be read and still names a link that a running process holds
- **THEN** it comes up on a start account's own login and stays there, the record is left as it is, and the hook's log line says that the session has a live link

### Requirement: The allocation question is asked before the launch

Where the placement would put the session on a login whose account's model allocation leaves the
session's model out (including an own login it stays on), the start SHALL ask before launch: in the
terminal, or through the broker in print mode. After "Use", destination and chosen start account
are revalidated; "Wait", no answer or a change refuses with exit 1. An idle Opus move is excepted.
Source: as built, v0.32.2; late Fable own-login question and handing "Use" to the hook are proposed.

#### Scenario: Use

- **WHEN** the owner answers "Use", and the chosen start account, model, destination's account and allocation are unchanged
- **THEN** the session is launched and moved to that login without a second question

#### Scenario: Wait

- **WHEN** the owner answers "Wait"
- **THEN** nothing is launched, no link is left behind, the exit code is 1 and the line says that the start is deferred

#### Scenario: Nobody can be asked

- **WHEN** the start has no terminal and no placement broker
- **THEN** nothing is launched, no link is left behind and the exit code is 1

#### Scenario: The destination changed while the question was open

- **WHEN** the owner answers "Use" and the destination's account or allocation is no longer what the question named
- **THEN** nothing is launched, no link is left behind, the exit code is 1 and the line says to retry the start

#### Scenario: The chosen start account changed while the question was open

- **WHEN** the owner answers "Use" after an ordinary or late Fable allocation question, and the chosen start account was marked no-start, disabled, signed out or lost its required model while the question was open
- **THEN** nothing is launched, no link is left behind, the exit code is 1 and the line says to retry the start (or gives the `--account` refusal)

#### Scenario: A Mythos session that will stay on its own login

- **WHEN** a Mythos session will stay on the own login it comes up on because no Mythos login has room, and that account's allocation leaves Mythos out
- **THEN** the question is asked before the launch for that login, and says that no Mythos quota remains

#### Scenario: A Fable session that will stay on its own login

- **WHEN** a Fable session will stay on the own login it comes up on because the parked or recovered Fable store cannot take it, and that account's allocation leaves Fable out
- **THEN** the question is asked before the launch for that login, and says that the Fable store does not take the session

#### Scenario: An Opus or Fable session staying on its own login because its shared destination cannot serve

- **WHEN** an Opus or non-parked Fable session will stay on its own login because the default login is disabled, unverified or holds an API key, and that own login's account leaves the model out of its allocation
- **THEN** the question is asked before the launch for that own login

### Requirement: An answer of the start holds only for what was asked

Placement SHALL consume the start's "Use" once at first verified binding, only for the launch,
model, destination account and allocation asked, never across a link transfer to another session
id. If no exclusion remains, stale answers/questions are discarded and placement moves normally.
Else the hook runs the broker detached, leaving the session on its own login until answered.
Source: owner decision, 2026-12-20 (detached late question); handover and discard are proposed.

#### Scenario: The destination changed after the launch

- **WHEN** the owner answered "Use" and the destination's account or allocation differs at the hook and still leaves the model out
- **THEN** the answer is not used: the hook starts the placement broker detached, logs waiting, and leaves the session on its own login until answered

#### Scenario: The destination now permits the model

- **WHEN** the owner answered "Use" before launch (or a detached question is open), and the destination's account or allocation changed so it now permits the session's model
- **THEN** the stale answer or question is discarded and the session moves to that destination without asking

#### Scenario: Claude Code names another model

- **WHEN** the owner answered "Use" for an Opus session, Claude Code names a Fable model at the hook, and the Fable store's account leaves Fable out of its allocation
- **THEN** the answer is not used: the hook starts the placement broker detached, logs waiting, and leaves the session on its own login until answered

#### Scenario: A model first learned at the hook

- **WHEN** the start read no model and asked nothing, Claude Code names an Opus model at the hook, and the default login's account leaves Opus out of its allocation and cannot move
- **THEN** the hook starts the placement broker detached, logs waiting, and leaves the session on its own login until answered

#### Scenario: Delayed broker approval moves the session and follows up at a limit

- **WHEN** the detached broker later answers "Use" for a destination whose account is an at-limit shared login
- **THEN** the session is moved to that login and one auto-switch run of both stores follows

#### Scenario: Broker declines or is absent while the session runs on its own login

- **WHEN** the detached broker answers "Wait" or no placement broker is configured
- **THEN** the deferral is logged, the session stays on its own login, and later status lines do not ask again for the same placement

#### Scenario: In-process session switch does not reuse the launch approval

- **WHEN** a live session transfers its link to a different session id via in-process `/resume` or `/clear` after the launch approval was consumed on the first session
- **THEN** neither the start's approval nor the prior session's decision is reused for the new session id

### Requirement: An Opus session does not ask where the idle default login can move

Where an Opus session belongs on the default login, the account there leaves Opus out of its
allocation, no other session uses that login, auto-switch is on and an account that holds Opus in
its allocation has room, the start SHALL ask no allocation question. The hook's placement then
moves the default login to such an account and places the session there: the one switch of a
shared login by a hook.
Source: owner decision, 2026-11-29; that the hook's placement makes the move is proposed.

#### Scenario: The default login is idle and can move

- **WHEN** an Opus session belongs on the default login, the account there leaves Opus out of its allocation, no other session uses the default login, auto-switch is on and an account that holds Opus in its allocation has room
- **THEN** no question is asked, the start itself switches nothing, and after the hook the default login is on such an account and the session runs there

#### Scenario: The default login is in use or cannot move

- **WHEN** an Opus session belongs on the default login whose account leaves Opus out of its allocation, and another session uses the default login, or auto-switch is off, or no account that holds Opus in its allocation has room
- **THEN** the default login stays on its account and the allocation question is asked before the launch

#### Scenario: Another session joins before the hook

- **WHEN** no question was asked, and at the hook another session uses the default login
- **THEN** the default login stays on its account, the hook starts the placement broker detached, and the session stays on its own login until answered (or stays without a broker)

#### Scenario: The move fails at the hook

- **WHEN** no question was asked, and at the hook no account that holds Opus in its allocation has room any more, or its login cannot be made live within the hook budget
- **THEN** the default login stays on its account, the hook starts the placement broker detached, and the session stays on its own login until answered (or stays without a broker)

### Requirement: A Fable start prepares a parked Fable store and enters it after the start

While the Fable store is parked or on a recovered login, a Fable start SHALL prepare the store as
its last step before launch — refill or join — register its process as admitted reader, and still
come up on a start account's own login. Placement SHALL move that launch's first verified session
into the store and keep other sessions out. Refill reads no mark; unpreparable stores refuse no
start.
Source: owner decision, 2026-12-20.

#### Scenario: A parked store and an account that can refill it

- **WHEN** the Fable store is parked, an account passes the conditions of the refill, with or without the mark, and a new Fable session starts
- **THEN** the store is refilled from that account, the process comes up on a start account's own login, its hook moves the session to the Fable store, and the session is recorded on the recovered login

#### Scenario: A later resume of that session

- **WHEN** that session ended and is resumed while the store is on the same recovered login
- **THEN** the store is prepared for it again, the process comes up on a start account's own login, and its hook moves the session to the Fable store

#### Scenario: The recovered login's account cannot serve the start

- **WHEN** the store holds a recovered login that no process uses, its account does not pass the conditions of the refill, another account does, and a new Fable session starts
- **THEN** that login is withdrawn, the store is refilled from the other account, and the session enters it after the start

#### Scenario: Another running session

- **WHEN** a Fable session whose process no start registered asks for its placement while the store is parked or its recovered login has a reader, also one that inherited the registered session's environment
- **THEN** it stays where it is, and its line says that the Fable login is reserved

#### Scenario: In-process session switch does not inherit recovered Fable admission

- **WHEN** a process admitted to a reserved recovered Fable store switches in-process to a different session id via `/resume`, or a status line repairs the link after `/clear` (the hook stays a no-op for `clear`), while the store is reserved (e.g., another reader is present)
- **THEN** the old session keeps its recovered-Fable resume identity, the new session id gets no recovered-Fable admission, and placement moves the link off the reserved Fable login to a verified outside login

#### Scenario: Unused reader registration is released when placed elsewhere

- **WHEN** a Fable start registered its launch process as a recovered-Fable reader, and the hook (running in a child process) reports a non-Fable model that places the first verified session outside the Fable store
- **THEN** the launch process's unused PID is released from the recovered readers record (keeping any other live reader's PID and deleting the readers file when empty)

#### Scenario: A refused start or failed launch leaves no live reader

- **WHEN** the Fable store is parked and a Fable start is refused before preparation, or fails to execute the command after preparation
- **THEN** a refused start leaves the store parked and empty as it was, and a failed launch leaves no live reader registered for the launching process

### Requirement: A Fable start that cannot use the parked or recovered store is launched all the same

While the Fable store is parked or recovered, an unpreparable Fable start or resume SHALL still
launch on a start account's own login (after any own-login allocation question). Nothing is
refilled, no reader is registered, and one line says why (or is logged silently at the hook for
bare `--continue` without a known model). The session stays out until the store is free.
Source: proposed (derived from the owner's 2026-12-20 decision).

#### Scenario: No account can refill it

- **WHEN** the Fable store is parked, or holds an idle recovered login whose account cannot serve, and no account passes the conditions of the refill for a new Fable start
- **THEN** nothing is withdrawn or refilled, the process comes up on a start account's own login (after any own-login allocation question; answering "Wait" leaves the store's files unchanged), and the start's line says that no account can refill the Fable store

#### Scenario: A resume without a verified original login

- **WHEN** a Fable session that is not recorded on a recovered login, or whose record is damaged, is resumed with a Fable model known before launch while the store is parked or its recovered login has a reader
- **THEN** the process comes up on a start account's own login, the store is as it was, no reader is registered, and the start's line says that the resume has no verified original login

#### Scenario: Continue with a known Fable model while recorded on a recovered login

- **WHEN** `--continue` resumes a Fable session recorded on a recovered login with a Fable model known before launch (`--model`, environment, or settings) while the store is parked or its recovered login has a reader
- **THEN** nothing is prepared, no reader is registered, the process comes up on a start account's own login, and the start's line says that the resume has no verified original login

#### Scenario: Bare continue without a known model while recorded on a recovered login

- **WHEN** bare `--continue` (with no Fable model known before launch) resumes a Fable session recorded on a recovered login while the store is parked or its recovered login has a reader
- **THEN** nothing is prepared, no reader is registered, no pre-launch Fable warning is printed, and the hook leaves the session on its own login while silently logging that the Fable login is reserved

#### Scenario: The recorded login's account cannot serve

- **WHEN** a Fable session recorded on a recovered login is resumed while the store is parked or holds another account's login, and the account of the recorded login does not pass the conditions of the refill
- **THEN** the process comes up on a start account's own login, the store is as it was, and the start's line says that the session's recorded Fable login is unavailable

#### Scenario: The store's login is in use

- **WHEN** the store holds a login that a process uses, its account does not pass the conditions of the refill, and a new Fable session starts
- **THEN** the process comes up on a start account's own login, the store keeps its login, and the start's line says that the Fable login is still in use

#### Scenario: The store cannot be verified

- **WHEN** the files of the parked or recovered store are unavailable or the owner of its login cannot be verified, and a Fable session starts
- **THEN** the process comes up on a start account's own login, the store's files are as they were, and the start's line names what failed

#### Scenario: The session waits on its own login

- **WHEN** the hook or a status line of a session that was launched this way asks for its placement while the store is parked or its recovered login has a reader
- **THEN** the session stays on its own login, its line says that the Fable login is reserved, and the placement applies the allocation rule to that own login (keeping an approved start answer across status lines, or launching the detached broker if changed)

#### Scenario: The store is free again

- **WHEN** a status line of such a session reports a Fable model while the store is usable, has room, is not parked and no process uses its recovered login
- **THEN** the session is moved to the Fable store

#### Scenario: Waiting on own login preserves recorded recovered-Fable resume identity

- **WHEN** a session recorded on recovered Fable login B resumes via `--continue` while B is reserved, waits on temporary launch own login A, exits, and is later resumed by session id
- **THEN** launch login A did not overwrite B as the session's recorded resume identity, so the second resume still looks up and prepares B (without having granted admission to B during the first wait)

### Requirement: A session recorded on a recovered login is placed by the model it is resumed with

The resume of a session recorded on a recovered login with a known model that is not Fable SHALL
come up as any start does and be placed by that model. The Fable store is not prepared for it and
stays as it is, and the session's record names the recovered login no longer.
Source: proposed (derived from the owner's 2026-12-20 decision to refuse only when no start account can take the start).

#### Scenario: Resumed with an Opus model

- **WHEN** a session recorded on a recovered login is resumed with an Opus model while the store is parked or on that recovered login, and the default login is on an OAuth account that is enabled, verified and has room
- **THEN** the process comes up on a start account's own login, its hook moves the session to the default login, and the store is as it was

#### Scenario: Resumed with a Fable model afterwards

- **WHEN** that session ended and is resumed with a Fable model while the store is parked or its recovered login has a reader
- **THEN** the process comes up on a start account's own login, the store is as it was, and the start's line says that the resume has no verified original login

### Requirement: Every enabled OAuth account can hold an own login

`tycswap login ID --lineage mythos` SHALL sign in the own login of every enabled OAuth account,
whether or not the account runs Mythos. A signed-in own login lets its account take a start. Only
the own login of an account that runs Mythos SHALL be offered, selected, ranked or used as a Mythos
login.
Source: owner decision, 2026-12-20 (a start account need not run Mythos); for an account whose model list offers neither Fable nor Mythos proposed.

#### Scenario: An account that does not run Mythos

- **WHEN** the owner signs in the own login of an enabled OAuth account that does not run Mythos
- **THEN** the sign-in is stored and the account can take a start

#### Scenario: The terminal menu offers the sign-in

- **WHEN** the owner opens the terminal menu's sign-in of an own login while the roster holds an enabled OAuth account that does not run Mythos
- **THEN** the menu offers that account

#### Scenario: Not offered as a Mythos login

- **WHEN** an account that does not run Mythos holds a signed-in own login
- **THEN** the dashboard and the tray offer no Mythos switch to it, `tycswap switch --store mythos ID` refuses it, and no Mythos session is placed on it

#### Scenario: An API-key account

- **WHEN** the owner asks for the own login of an API-key account
- **THEN** the command fails before a browser opens and no login is stored

### Requirement: A session is not placed on a default login that holds an API key

Where a session's resolved destination is an API-key default login (plain key or endpoint, initial
or after a later switch), automatic placement, unknown-model default, fallbacks, `tycswap use
default`, and dashboard move previews SHALL block entry to default, keep the session's current
login, and report why. Moves to Fable or Mythos remain allowed.
Source: owner decision, 2026-12-20; narrowing to default moves and previews proposed.

#### Scenario: The default login is on an API-key account

- **WHEN** an Opus session came up on a start account's own login and the default login holds a plain managed API key
- **THEN** the session stays on the own login, the hook's log line says why, and the default login stays on the API-key account

#### Scenario: A session without a known model

- **WHEN** a session whose model is unknown came up on a start account's own login and the default login holds a plain managed API key
- **THEN** the session stays on the own login, the hook's log line says why, and the default login stays on the API-key account

#### Scenario: Valid move to Fable or Mythos still succeeds while default holds an API key

- **WHEN** a Fable or Mythos session came up on a start account's own login while the default login holds a plain managed API key and the Fable store or a ready Mythos login can serve
- **THEN** the session moves to the Fable store or Mythos login, and dashboard move previews still offer `fable` or `mythos` while omitting `default`

#### Scenario: Explicit move to the default login

- **WHEN** the owner runs `tycswap use default` for an OAuth-started session (on its own login, on Fable or Mythos, or already on default) while the default login is on an API-key account (plain key or managed endpoint)
- **THEN** the move is refused with a line saying why, the session stays on its current login, and dashboard move previews omit `default`

### Requirement: The owner sets and removes the mark

`tycswap start --disallow ID` SHALL set the no-start mark on an OAuth account and
`tycswap start --allow ID` SHALL remove it, with the account named by number, alias or address.
Nothing else of the account's entry changes, and refused or no-op commands leave the roster file
unchanged. The terminal menu's entries for the two commands SHALL do the same and hide the mark
toggle for API-key accounts.
Source: owner decision, 2026-12-19; refusing API-key accounts is owner decision, 2026-12-20.

#### Scenario: Marking by alias

- **WHEN** the owner marks an account, naming it by its alias
- **THEN** the account carries the mark, and its alias, its disabled flag and a field tycswap does not know are unchanged

#### Scenario: Repeating the command

- **WHEN** the owner allows an account that carries no mark, or marks one that carries it, even when another entry lacks its organization field
- **THEN** the command succeeds and the roster file is byte for byte unchanged

#### Scenario: An unknown account

- **WHEN** the owner marks or allows an account that is not in the roster, even when another entry lacks its organization field
- **THEN** the command fails and the roster file is byte for byte unchanged

#### Scenario: An API-key account

- **WHEN** the owner marks or allows an API-key account, even when another entry lacks its organization field
- **THEN** the command fails, its line says that an API-key account starts no session, and the roster file is byte for byte unchanged

#### Scenario: Terminal menu hides the mark toggle for API-key accounts

- **WHEN** the owner opens an API-key account's actions or the `start --allow`/`start --disallow` picker in the terminal menu
- **THEN** no start-mark toggle is shown for the API-key account and the pickers offer OAuth accounts only

### Requirement: Every account list shows the mark

`start --list` SHALL print marked account numbers. `list`, dashboard rows, tray panel, and
terminal menu SHALL show the mark on marked accounts only. Every `list --json` (including empty)
and `status --json` (including inactive/unmanaged) shape and dashboard state SHALL emit schema
version 2 with `"noStart": true` (omitted when false) and no `startLogin`; unrelated JSON keeps v1.
Source: owner decision, 2026-12-19 (`start --list`) and 2026-12-20 (schema 2); surfaces proposed.

#### Scenario: One marked and one unmarked account

- **WHEN** the roster holds one marked and one unmarked account
- **THEN** `start --list` prints the marked account's number only, each of the four surfaces shows the mark on it alone, and both JSON forms carry `"noStart": true` for it, neither key for the other, and schema version 2

#### Scenario: Empty list and inactive or unmanaged status emit schema version 2

- **WHEN** `list --json` runs on an empty roster, or `status --json` runs with no active login or with an unmanaged active login
- **THEN** each emits schema version 2

#### Scenario: Unrelated JSON commands keep schema version 1

- **WHEN** JSON commands whose schemas did not change (such as `auto --once --json`, `switch --json`, `config list --json`, `codex`, or `agy`) run
- **THEN** they emit schema version 1

### Requirement: The lists warn while every start is refused

While the roster holds accounts and no start account can take a start, `list`, `status`, their JSON
forms, and the dashboard SHALL show one warning naming the repair command under
`startRefusedWarning` (no `ownStartLoginWarning`). Empty rosters and rosters with a start account
show no warning; all `list --json`, `status --json`, and dashboard state shapes emit schema v2.
Source: owner decision, 2026-12-20 (schema 2 rename); text, empty-roster rule, surfaces proposed.

#### Scenario: No start account can take a start

- **WHEN** the roster holds accounts and no start account can take a start
- **THEN** `list`, `status` and the dashboard show the warning with the command that a refused start names, and `list --json`, `status --json` and the dashboard state hold it under `startRefusedWarning`, hold no `ownStartLoginWarning`, and emit schema version 2

#### Scenario: One can

- **WHEN** at least one start account can take a start
- **THEN** none of them shows the warning, while `list --json`, `status --json` and dashboard state still emit schema version 2

#### Scenario: Empty roster

- **WHEN** the roster holds no accounts
- **THEN** none of `list`, `status`, their JSON forms, or the dashboard shows `startRefusedWarning`, while `list --json`, `status --json` and dashboard state still emit schema version 2

### Requirement: The terminal menu starts sessions by the same rule

In both the guided start menu and `All commands…`, the Mythos start SHALL run
`tycswap start --mythos` with no account option, and the chosen-account start SHALL offer only the
start accounts that can take a start.
Source: proposed.

#### Scenario: The Mythos start

- **WHEN** the owner picks the guided menu's Mythos start and confirms, or opens `start --mythos` in `All commands…`
- **THEN** `tycswap start --mythos` runs without `--account`, and neither route offers an account picker

#### Scenario: A chosen account

- **WHEN** the owner opens the guided start on a chosen account, or `start` with `--account` in `All commands…`, while the roster holds a marked, a disabled, an API-key and a signed-out account beside one that can take a start
- **THEN** both routes offer that one account only

### Requirement: The mark belongs to the roster entry

The mark SHALL be stored with the account's roster entry: `remove` deletes it with the entry, and a
new sign-in of an account that is still in the roster keeps it.
Source: owner decision, 2026-12-19.

#### Scenario: Removed and added again

- **WHEN** a marked account is removed and added again by a sign-in
- **THEN** the new entry carries no mark

#### Scenario: Signed in again

- **WHEN** a marked account that is still in the roster signs in again
- **THEN** it still carries the mark

### Requirement: The mark travels with an export

An export SHALL write `noStart` for a marked account and for no other, without mutating the roster
file. An import SHALL set the mark on an OAuth account it adds from such an entry and ignore
`noStart` on API-key accounts. Replacing an existing entry with `--force` applies `noStart` when
present and keeps the local mark when absent.
Source: owner decision, 2026-12-19; ignoring `noStart` on API-key imports is owner decision, 2026-12-20; `--force` incoming-mark override proposed.

#### Scenario: Imported on another box

- **WHEN** a roster with a marked account is exported and imported on a box that does not hold that account
- **THEN** the imported account carries the mark

#### Scenario: Imported over a marked account

- **WHEN** an export without `noStart` for an account replaces that account's entry on a box where it carries the mark
- **THEN** the account still carries the mark

#### Scenario: Marked export imported with --force over an unmarked account

- **WHEN** an export with `noStart: true` for an OAuth account replaces that account's unmarked local entry with `--force`
- **THEN** the account carries the mark

#### Scenario: A roster without marks

- **WHEN** a roster without marks is exported
- **THEN** the export carries no `noStart`, and the accounts an import adds from it carry no mark

#### Scenario: A roster with start marks that was never written

- **WHEN** a roster read in its converted form is exported, including where an entry lacks its organization field
- **THEN** the export carries the organization data and `noStart` for each account read as marked, and the roster file is byte for byte unchanged

#### Scenario: An entry of an API-key account

- **WHEN** an import adds an API-key account from an entry that carries `noStart`
- **THEN** the imported account carries no mark

### Requirement: A new account carries no mark

An account added by a sign-in, on the command line or through the dashboard SHALL carry no mark,
whatever the other accounts carry.
Source: proposed.

#### Scenario: Added beside marked accounts

- **WHEN** the owner adds an account while every other account carries the mark
- **THEN** the new account carries no mark

### Requirement: Adding an account beside marked ones names the command that marks it

While any account carries the mark, adding an OAuth account SHALL print one line that names the new
account and `tycswap start --disallow`: on the command line and in the terminal menu for a sign-in
or a setup token, and in the dashboard for a sign-in.
Source: proposed.

#### Scenario: Marks exist

- **WHEN** the owner adds an OAuth account while another account carries the mark
- **THEN** one line names the new account and `tycswap start --disallow`

#### Scenario: No marks exist

- **WHEN** the owner adds an account while no account carries the mark
- **THEN** no such line is printed or shown

### Requirement: Marking the last account that can take a start is accepted with a warning

`tycswap start --disallow ID` SHALL succeed also when no start account can take a start afterwards,
and SHALL then print one line that every start is refused until an account is allowed or signed in.
Source: owner decision, 2026-12-19.

#### Scenario: Another start account can still take a start

- **WHEN** the owner marks an account and another start account can take a start afterwards
- **THEN** the command succeeds and prints no warning

#### Scenario: No start account can take a start afterwards

- **WHEN** the owner marks an account and afterwards no start account can take a start, also where an enabled start account without a signed-in own login remains
- **THEN** the command succeeds and prints the one line

### Requirement: A roster with start marks is read in its converted form

Where no OAuth account carries a true no-start mark and at least one OAuth account carries a true
`startLogin`, every command SHALL read each other OAuth account as carrying the no-start mark. In
every other roster `startLogin` SHALL mean nothing. Marks of either kind on API-key accounts are
ignored before checking whether any mark exists.
Source: owner decision, 2026-12-19 and 2026-12-20 (OAuth-only marks).

#### Scenario: Some OAuth accounts carry a start mark

- **WHEN** a roster without no-start marks carries a true start mark on some of its OAuth accounts
- **THEN** `start --list` prints the other OAuth accounts and no API-key account

#### Scenario: Every OAuth account carries a start mark

- **WHEN** a roster without no-start marks carries a true start mark on every OAuth account
- **THEN** `start --list` prints nothing

#### Scenario: Only an API-key account carries a start mark

- **WHEN** a roster without no-start marks carries its only true start mark on an API-key account
- **THEN** `start --list` prints nothing and every OAuth account stays unmarked

#### Scenario: A stray no-start mark on an API-key account beside OAuth start marks

- **WHEN** a roster carries a true no-start mark on an API-key account and a true start mark on one OAuth account beside another OAuth account without a start mark
- **THEN** the API-key mark is ignored and `start --list` prints the unmarked OAuth account

#### Scenario: Start marks that are false

- **WHEN** no OAuth account carries a true no-start mark and a roster's only start marks are false
- **THEN** `start --list` prints nothing

#### Scenario: Both kinds of mark

- **WHEN** a roster carries a true no-start mark on one OAuth account and a true start mark on another
- **THEN** `start --list` prints the first account only

#### Scenario: A false no-start mark beside start marks

- **WHEN** a roster's only no-start mark is false and one of its OAuth accounts carries a true start mark
- **THEN** `start --list` prints every other OAuth account

### Requirement: The converted roster is written by the next command that writes the roster

A command that does not write the roster SHALL leave a roster with start marks byte for byte as it
is. The first command that writes the roster for any reason SHALL write it in its converted form
without any start mark, preserving valid OAuth `noStart` marks and ignoring API-key marks before
checking conversion, and one log line SHALL name the OAuth accounts that carried `startLogin` only
when conversion inverted OAuth allows.
Source: proposed.

#### Scenario: Commands that do not write the roster

- **WHEN** `start --list` or a start runs on a roster with start marks whose entries are complete
- **THEN** the roster file is byte for byte unchanged

#### Scenario: A list that fills a missing field

- **WHEN** `list` runs on a roster with no true OAuth `noStart` mark and at least one OAuth `startLogin: true` in which an entry lacks its organization field
- **THEN** the roster is written once, with that field filled and in its converted form, and the log names the OAuth accounts that carried the start mark

#### Scenario: The first command that writes

- **WHEN** a command that writes the roster, such as `tycswap alias`, runs on a roster with no true OAuth `noStart` mark and at least one OAuth `startLogin: true` (even if an API-key entry carries `noStart: true`)
- **THEN** the file carries `noStart` on each OAuth account that was read as marked and `startLogin` on none, and the log names the OAuth accounts that carried the start mark

#### Scenario: The first writer changes a mark or removes an account

- **WHEN** the first command that writes such a roster is `tycswap start --allow ID` for an account that is read as marked, or `tycswap remove ID`
- **THEN** the file is written in its converted form with that account unmarked, or without that account, and every other account marked as it was read

#### Scenario: A roster whose start marks are all false

- **WHEN** a command writes a roster whose start marks are all false (with or without an existing true OAuth `noStart` mark)
- **THEN** `startLogin` is removed, any existing valid OAuth `noStart: true` is preserved (with no new mark added), and no log line about start marks is written

#### Scenario: Only an API-key account carries a true start mark

- **WHEN** a command writes a roster whose only true `startLogin` mark is on an API-key account
- **THEN** `startLogin` is removed, every OAuth account stays unmarked, and no log line about start marks is written

#### Scenario: A roster carrying both a true OAuth no-start mark and a start mark

- **WHEN** a command writes a roster that already carries a true OAuth `noStart` mark beside a `startLogin` mark
- **THEN** the start mark is dropped without changing any OAuth `noStart` mark, and no log line about start marks is written

#### Scenario: A second command that writes

- **WHEN** a second command writes that roster
- **THEN** no mark changes other than one that command sets or removes itself, and no further log line about start marks is written
