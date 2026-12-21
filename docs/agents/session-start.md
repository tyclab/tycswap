# How a session starts and where it runs

Read before changing `tycswap start`, its SessionStart hook or the placement. The
requirements are in `openspec/changes/add-no-start-mark/specs/session-start/spec.md`;
paths below are relative to the repository root.

## The start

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
   `internal/cli/startchoice.go`): one that cannot be read or is no valid JSON, an active
   tycswap API-key endpoint, `apiKeyHelper`, or an `env` provider or identity key refuses
   every placed start, naming source and key only. A Mythos start is refused also for a
   provider variable of the process (`ANTHROPIC_BASE_URL`, `CLAUDE_CODE_USE_*`).
4. tycswap's own `settings.json`: a read error refuses the start and is named.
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
mythos`) is signed in (`store.CanTakeStart`). Accounts that cannot take it are passed over
without a line.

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
says that a force does not stand in for the model's start. With `--account N` the line says
why N cannot take it (`modelRefusal`).

## The parked or recovered Fable store

While the Fable store is parked or on a recovered login, a Fable start prepares it as its
last step (`recoveredFableStart` in `internal/cli/startparking.go`,
`lifecycle.PrepareRecoveredFableStart`, `switching.PrepareRecoveredFable`): it withdraws an
idle login that cannot serve, refills from an account with room (the refill reads no mark),
pins the process as the store's reader and unparks it, all in one hold of the Fable locks;
a failure puts the store's files back. The start still comes up on a start account's own
login; the hook moves the launch's first session into the store.

These are refused with v0.32.2's lines, nothing launched or registered and the store's
files unchanged:

- the store cannot be verified (`cannot verify the recovered Fable store at …`);
- a session recorded on a recovered login is resumed with another model (`the recovered
  Fable session must resume on its original Fable login`);
- a resume has no verified original login (`… this resume has no verified original login`);
- the launch is not native Claude;
- no account can refill the store, or its login is still in use.
