# Proposal

## Why

A start decides for itself where a session runs, in three trees beside the placement that moves
sessions afterwards, and four of its paths read no start mark, so a session can come up on an
account that must not start one. The owner decided the rule that ends both (2026-12-19,
2026-12-20): a session starts on the own login of an account without the no-start mark, and the
placement after the start decides where it runs.

## What Changes

- **BREAKING**: every placed start of Claude Code (starts other than a caller override, an
  unreadable store that launches on the caller's login, or a refused settings auth override) comes
  up on a start account's own login with a session link, on every roster and with auto-switch on or
  off. The placement moves the session before its first request (or, on the rare race where model
  or destination changes after launch, runs the placement broker detached and moves the session
  once answered). A start no longer switches or holds the default login or the Fable store, except
  when preparing a parked or recovered Fable store as the last step before launch.
- The start account is taken by what its model list offers: one that offers Fable and Mythos
  first; where none offers Mythos, one that offers Fable; then by room, then by roster order, as
  v0.32.2 orders start logins. An account whose known model list offers neither model is no start
  account, and its own login is not signed in (as v0.32.2 refuses it). Picking an at-limit start
  account prints one at-limit line (replaced by the single no-quota line on an all-at-limit Mythos
  start).
- A Mythos start that cannot read tycswap's `settings.json` is refused with the read error, as in
  v0.32.2; a start of another model skips the room step and names the read error.
- **BREAKING**: every placed start (Mythos and non-Mythos) is refused while `~/.claude/settings.json`
  or the workspace's `.claude/settings*.json` overrides authentication (including a managed API-key
  endpoint), with exit code 1 naming only source and key; a Mythos start is also refused, as in
  v0.32.2, while one of those files cannot be read and for a provider variable of the process.
- **BREAKING**: a start that no start account can take is refused with exit code 1 and a line that
  names the next command, where it continued on the current login. This holds for a roster without
  accounts too, which names `tycswap add --login`.
- **BREAKING**: a Mythos start comes up only on a start account whose model list offers Mythos
  and is refused where none can take it; a force does not stand in for the list, also on a roster
  with marks, and the start no longer comes up on the default login. Where every Mythos login is
  at its limit it is launched all the same, and the hook moves it to the default login when that
  login can serve — also with `--account N`.
- **BREAKING**: a Fable start comes up only on a start account that runs Fable without a force:
  its model list offers Fable, or that list is not known yet and its plan runs Fable. It is
  refused where none can take it, with and without `--account`.
- **BREAKING**: a start that gets no session link is refused: a command that is not Claude Code, a
  link that cannot be made, and a file of session records that cannot be read. It was launched on
  a shared login.
- **BREAKING**: the mark is turned round. An OAuth account starts sessions unless it carries the
  no-start mark: `tycswap start --disallow ID` sets it, `--allow ID` removes it, `--list` prints the
  marked accounts. A roster with start marks is read in its converted form, counting only OAuth
  `startLogin: true` entries. An API-key account takes no mark (`--disallow`/`--allow` refuse it,
  the terminal menu hides its mark toggle and filters mark pickers to OAuth accounts, import
  ignores `noStart` on it, and legacy conversion leaves it unmarked).
- **BREAKING**: `tycswap start --account N` names the own login to come up on and nothing else. It
  switches no default login, a Mythos session no longer returns to N, room is read only for the
  at-limit notice (without vetoing N), and an N that cannot take the start is refused (a marked N
  says Account-N carries the no-start mark without suggesting switching a shared login).
- **BREAKING**: `list --json` (including empty roster), `status --json` (including inactive and
  unmanaged status), and dashboard `State` emit **`schemaVersion: 2`** when replacing `startLogin`
  with `noStart` (omitted when false) and renaming `ownStartLoginWarning` to `startRefusedWarning`.
  Unrelated JSON commands (`codex`, `agy`, `config`, `auto`, `switch`, `login --list`, `cvp`) stay
  `schemaVersion: 1`.
- **BREAKING**: `TYCSWAP_START_HOLD` and `TYCSWAP_START_RETURN` are no longer set for the launched
  process and no longer read. The lines of a start that named a switched, held or selected login
  go, with "Session link unavailable; launching on the selected login", the hints of a start
  about a Fable or a Mythos sign-in, the cause "(no start login has a Fable login)" of
  `start --check` and the auto-switch reason "a session is starting"; `design.md` lists them.
  Unreadable-store Mythos and parked-Fable refusals use the single allocation-verification refusal
  line where a roster file exists (or launch on the caller's login where no roster file exists),
  and store-problem, store-open and corrupt-roster refusals no longer print a preceding
  `"; launching on the current login."` or `"; continuing with the current login."` line.
- **BREAKING**: a start while the default login is on a disabled account is no longer refused; a
  session without a known or recorded model is placed on the default login; an OAuth-started
  session is not moved onto a default login that holds an API key (at the hook, for an unknown
  model, on a status line, via `tycswap use default`, or in dashboard move previews, while valid
  moves to the Fable store or a Mythos login remain allowed).
- **BREAKING**: a resume whose own record is damaged is refused with the read error for every
  model; v0.32.2 refused a Mythos or Fable resume and launched any other. On a resume without a session id (`--continue` or bare `--resume`), a settings default model does not override the resumed session's recorded
  family (linked or linkless), and a temporary launch login never replaces a recorded Mythos or
  recovered-Fable resume identity.
- An Opus start still asks nothing where the idle default login can move; the hook's placement
  performs the guarded move within one shared hook deadline, with near-expiry candidates freshened
  before launch without switching.
- An enabled OAuth account can sign in an own login also where it does not run Mythos, unless its
  known model list offers neither Fable nor Mythos; own login observation refreshes usage for every own login independently of Mythos eligibility. Which
  logins are offered and used as Mythos logins does not change.
- A Fable start prepares a parked or recovered Fable store atomically under Fable locks as its last
  step before launch; its first verified session enters the store after the start, unused reader
  pins are released, and an in-process switch to a new session id moves off a reserved Fable login
  without inheriting admission. The refill reads no mark.
- A Fable start or resume that the parked or recovered Fable store cannot take stays refused with
  the lines of v0.32.2: a store that cannot be prepared, a recovered session resumed with another
  model, a resume without a verified original login.
- A marked account serves sessions: the placement reads no mark, so a Fable session is placed on
  the Fable store also where only marked accounts hold a Fable login.
- The allocation question is asked before the launch for the login the placement names (including
  an own login a Mythos session stays on, or an Opus or Fable session whose default login cannot
  serve), both destination and chosen start account are revalidated
  after the answer, and the answer holds once for that launch, session, model and account only.
- The warning that no start login has a login of its own becomes a warning that every start is
  refused while the roster holds accounts (suppressed on an empty roster), in `list`, `status` and
  the dashboard.
- The terminal menu offers the sign-in of an own login for every enabled OAuth account.
- An export writes the mark without rewriting a legacy roster, and an import sets it on OAuth
  accounts. An account added later carries none, and adding one beside marked accounts, by a
  sign-in or a setup token on every surface, names `tycswap start --disallow`.
- `tycswap help` and `tycswap start --help` say the rule; the terminal menu's start entries stay
  as in v0.32.2.

## Capabilities

### New Capabilities

- `session-start`: where the process of a session started with `tycswap start` on Linux or in WSL
  comes up, who decides where it runs afterwards, and the no-start mark.

### Modified Capabilities

None.

## Impact

- `internal/cli`: replaces the three start trees with one own-login start selector, the
  settings-file auth refusal on every placed start, single-use allocation handover, guarded idle Opus hook move within one shared hook
  deadline, stay-on-own-login allocation handling, and launch-bound Fable admission and takeover
  handling. `internal/autoswitch`: replaces start selection with the guarded idle Opus move.
  `internal/store`, `internal/lifecycle`: `noStart` mark, legacy conversion, validate-before-write
  roster updates, own-login sign-in, and atomic parked-Fable preparation. `internal/reporting`:
  linkless recorded-family/Mythos lookup, separated target/resume-identity/admission fields with
  persisted placement state, `schemaVersion: 2` on all `list --json` and `status --json` shapes,
  and the standing warning. `internal/transfer`, `internal/jsonout`, `internal/web`,
  `internal/trayview`, tray panel, and terminal menu: read-only backfilled export, `schemaVersion:
  2` on dashboard `State`, `noStart`, `startRefusedWarning`, and the mark toggles.
- Not changed: caller-override launches; the refusals of a Fable start the parked or recovered
  store cannot take; placement room and
  ranking rules; which logins count as ready Mythos logins; normal auto-switch rotations;
  `schemaVersion: 1` on unrelated JSON commands.
- Left on a box: `startHolds` in the two auto-switch state files (ignored) and `startLogin` in a
  roster until its next write. See `design.md`, Migration Plan.
- Model-list retention after a hook move is already backed by five recorded long sessions (no live
  test required unless checking a newer Claude Code build); `tasks.md` tracks optional S1 and
  proposed Remote Control check S2.
