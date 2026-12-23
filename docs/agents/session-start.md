# How a session starts and where it runs

Read before changing `tycswap start`, its SessionStart hook or the placement. The
requirements are in `openspec/specs/session-start/spec.md`;
paths below are relative to the repository root.

## The start

A Claude Code command whose only argument asks for its version or help, or whose first
argument is one of its subcommands that open no session (`noSessionCommands`), is no start
(`opensNoSession`): `startCommand` runs it as it came in, ahead of all below. Two kinds of
call with such a word are starts: `plugin` or `plugins` with an argument `eval`, and any with
an option that is not in `subcommandOptions`, since options such as `-p` and `--bg` start a
session from behind the subcommand. A long option counts as `--option=value` too. A bare `--`
ends the options unless it stands directly behind an argument that begins with `-`, whose
value it can be. `--account` with such a subcommand is refused (exit 2). The one change to the
environment is that the variable of an inherited session link that is gone or leads nowhere is
left out (`withoutDeadLink`).

Check `noSessionCommands` when Claude Code changes its commands, and update the version its
comment names. A word that Claude Code drops becomes a prompt, whose session would run
unplaced, and a listed subcommand may come to open a session. `claude --help` leaves some
subcommands out, so check each word with `claude WORD --help` too, which prints the main help
for a word that is no subcommand; the
[CLI reference](https://code.claude.com/docs/en/cli-reference) says what most of them do.

An option joins `subcommandOptions` when it is one of these subcommands' own, Claude Code's
main program does not have it, and these calls, in an empty home, answer as the subcommand:

- `claude WORD --session-id not-a-uuid OPTION`
- `claude WORD --session-id not-a-uuid OPTION x`
- `claude WORD --session-id not-a-uuid OPTION -- --bg x`

Run them without a terminal. `Invalid session ID` or the trust check (`Workspace not trusted`;
in a terminal it asks "Trust this folder?" and waits) means a session. The trust check in the
third call alone keeps no option off the list, as with `-m`: the option takes the `--` as its
value, which the rule for `--` above covers. Keep `--session-id not-a-uuid` directly behind the
word: behind a `--` it is a plain argument, behind an option that takes a value it is that
value, and the call really runs. An option that is missing from the list only has its call
placed.

`runStart` (`internal/cli/startcmd.go`) launches the command once. A start is *placed*
unless the caller brings its own login (`CLAUDE_CONFIG_DIR`, an auth or storage override,
`--bare`; `startOverride`), which launches unchanged without opening the store; explicit
`--mythos` refuses such a caller instead. A placed start comes up on the own login of a
start account, with a session link of its own, or is refused before the launch. It switches
and holds no shared login; the one exception is a Fable start that prepares a parked or
recovered Fable store.

`placeStart` checks in this order, and refuses (exit 1, one line on stderr and in the log)
at the first that fails:

1. The account store. Where it cannot be read (no directory, another owner, writable by
   others, root outside a container) the command launches on the caller's login without a
   link, after one notice; with a roster file present an Opus, Fable or Mythos start is
   refused instead, as is a store that cannot be opened beside a roster, or a roster that
   is no valid roster.
2. The command: `tycswap start starts Claude Code; run X directly.`
3. The three Claude settings files (`~/.claude/settings.json`, `<cwd>/.claude/settings.json`,
   `<cwd>/.claude/settings.local.json`, `claudeSettingsAuth` in
   `internal/cli/startchoice.go`): an active tycswap API-key endpoint, `apiKeyHelper`, or an
   `env` provider or identity key refuses every placed start, naming source and key only. A
   Mythos start is refused also for a file that cannot be read or is no valid JSON and for a
   provider variable of the process (`ANTHROPIC_BASE_URL`, `CLAUDE_CODE_USE_*`); for any other
   start such a file sets nothing, as Claude Code skips it.
4. tycswap's own `settings.json`: a read error refuses a Mythos start and is named; any other
   start skips the room step of the start choice and prints one line naming the read error.
5. The session records (`default_models.json`) and, for `--resume ID`, the session's own
   record: a read error refuses the start.
6. The start choice, below.
7. The session link (`reporting.CreateSessionLink`): a start that gets none is refused.
8. The allocation question (`startPreview`, `confirmStartAllocation`): asked before the
   launch where the session's destination, or the own login it stays on, has an account
   whose allocation leaves the model out. After `Use` the destination and the start account
   are read again; `Wait`, no answer or a change removes the link and refuses. No question
   is asked where the hook can move the idle default login for an Opus session
   (`idleOpusStart`).
9. The parked or recovered Fable store, below, as the last step.

The child gets the link in `CLAUDE_SECURESTORAGE_CONFIG_DIR`, the model family it read and
the start's answer. A failed exec removes the link, unpins its Fable reader and restores a
consumed next-start request.

## The start choice

`chooseStartAccount` (`internal/cli/startchoice.go`). A start account is an OAuth account
without the no-start mark, unless its known model list offers neither Fable nor Mythos; it
can take a start when it is enabled and its own login (`tycswap login ID --lineage
mythos`) is signed in and has not ended (`store.CanTakeStart`). Accounts that cannot take it
are passed over without a line.

- First the accounts whose model list offers Fable and Mythos; where none of them offers
  Mythos, those whose list offers Fable; else all. A force, a plan or an unknown list is no
  offer.
- Within that step, one with room by its auto-switch windows before one at its limit
  (missing usage counts as room), then roster order.
- A Mythos session takes only an account whose model list offers Mythos; a Fable session
  only one that runs Fable without a force (its list offers Fable, or the list is unknown
  and its plan runs Fable).
- An at-limit own login still starts, with one line. A Mythos session with no ready Mythos
  login that has room starts with one no-quota line instead, naming the first known return.
- `--account N` comes up on N's own login only (`namedStartAccount`); N's room is read only
  for the line. A marked N, or one that cannot take the start, is refused.

The no-start mark (`tycswap start --disallow ID`, removed by `--allow ID`) is read only by
the start: placement, auto-switch, `tycswap use` and a switch by hand serve sessions on a
marked account as on any other.

## Refusals and their repair

Without `--account`, a start that no account can take names the first repair in roster
order (`noStartAccount`, `reporting.StartRepairFor`): the own-login sign-in of an enabled
start account, else `tycswap enable` of a disabled one, else `tycswap start --allow` of a
marked account that would then be a start account, else `tycswap add --login`. A Mythos or
Fable session walks only the accounts its requirement admits; an account whose model list
offers neither model gets no sign-in repair. Where only a force admits an account the line
says that a force does not stand in for the model's start; where no account runs Fable, by a
force neither, and one that can take the start has an unknown answer, the line names
`tycswap cvp --check ID` for the first of them. With `--account N` the line says why N cannot
take it (`modelRefusal`).

## The parked or recovered Fable store

While the Fable store is parked or on a recovered login, a Fable start prepares it as its
last step (`recoveredFableStart` in `internal/cli/startparking.go`,
`lifecycle.PrepareRecoveredFableStart`, `switching.PrepareRecoveredFable`): it withdraws an
idle login that cannot serve, refills from an account with room that runs Fable by the one
answer (`store.FableEntitlement`), a force included (the refill reads no mark), pins the
process as the store's reader and unparks it, all in one hold of the Fable locks;
a failure puts the store's files back (the lead's derivation from task 5.4, not v0.32.2's
behaviour). A lineage record that cannot be written is logged and the preparation goes on, as
in v0.32.2. The start still comes up on a start account's own
login; the hook moves the launch's first session into the store.

These are refused with v0.32.2's lines, nothing launched or registered and the store's
files unchanged:

- the store cannot be verified (the read error, unwrapped);
- a session recorded on a recovered login is resumed with another model (`the recovered
  Fable session must resume on its original Fable login`);
- a resume has no verified original login (`… this resume has no verified original login`);
- the launch is not native Claude;
- no account can refill the store, or its login is still in use.

## The hook

`tycswap start --started` (`startStarted` in `internal/cli/startstarted.go`) is Claude
Code's SessionStart hook. It prints nothing, since its stdout goes into the session; its
line goes to the log, naming the login the session came up on and the outcome. Everything
it does runs inside one deadline (`hookBudget`, well inside the 45 s hook timeout). A
`clear` or `compact` source is a no-op.

1. Binding (`reporting.BindSessionLink`): the link is bound to the session id with
   Claude Code's reported model first, then the start's explicit override, then the
   session's recorded family ahead of a settings default. The start's `Use` is consumed
   once, at this first verified binding, and only for the launch, model, destination
   account and allocation it was asked for; a link that passes to another session id
   (`/resume`, `/clear`) carries no answer.
2. Placement (`placeStartedSession`, `placeWithAnswer` in `internal/cli/sessionplacement.go`):
   the one placement that status lines and `tycswap use` share. The launch login counts as
   no placement, so the first placement is recorded also where the target is unchanged,
   also when a status line repairs a missed hook. A session of no known model belongs on
   the default login; no question is asked and no idle login moves for it. A session that
   joins the default login or the Fable store at its limit is followed by one tick of both
   stores (`startedTickWithin`).
3. Stay on the own login: where the destination is on a disabled account, an account that
   cannot be verified from its credential, or an API-key default login, the session stays on
   the own login it came up on and the log line says why. Where that own login's account
   leaves the model out of its allocation, the same allocation check applies to it as to a
   move.
4. The late question: where the hook would need an answer the start did not get, it does not
   wait. `startSessionAsker` runs the broker detached and the session stays on its own login.
   `answerSessionQuestion` then revalidates the claim, the destination and the allocation and
   commits the move, the approval, a decline or no answer in one `MoveSessionLink`
   transaction; a destination that now permits the model drops the question and moves. Lock
   contention past the refresh budget leaves a retryable pending result that the next
   observation finishes.
5. The idle Opus move (`moveIdleDefaultForOpus` in `internal/cli/idleopus.go`): the one
   switch of a shared login a hook makes. Where an Opus session belongs on an idle default
   login whose account leaves Opus out, auto-switch is on and an account that holds Opus has
   room, the hook switches the default login outside the placement's locks, within the
   deadline less `placementReserve`, then places once more; where the move did not happen
   the placement asks.
6. The Fable admission: a launch whose start prepared the Fable store carries its identity
   in `recoveredFableEnv`. Only that launch's first verified session is admitted into the
   reserved store, revalidated under the Fable locks at commit; a launch placed elsewhere
   releases its reader. Any other session keeps its place with the reserved line. A process
   on the store that switches in-process to another session id (`/resume`, or `/clear`
   followed by a status line) keeps the old session's resume identity and is moved off the
   reserved store (`offReservedFable`); since `clear` is a hook no-op, that move happens on
   the first status line that reports the new id.

Read errors at the hook: a placement that needs tycswap's settings file and cannot read it
leaves the session on its login and logs the read error; a resumed session whose own record
cannot be read is refused at the start with the read error.

Claude Code connects a session's MCP servers after this hook has moved it, so the session
reads the MCP sign-ins and plugin secrets of the login it ends on (`docs/reference.md`, "MCP
sign-ins and plugin secrets"). Claude Code's documentation does not state that order. It was
measured on Claude Code 2.1.355 on 2026-12-22: in five placed starts with a loopback server
given by `--mcp-config`, the server's first request came 103 to 147 ms after the log line
`moved … by hook`.
