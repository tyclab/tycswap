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
- The start account is taken by what its model list offers: both Fable and Mythos first, then the
  session's own model, then one of the two, then neither; then by room, then by roster order.
  Picking an at-limit start account prints one at-limit line (replaced by the single no-quota line
  on an all-at-limit Mythos start). Where `settings.json` cannot be read, the start orders by model
  list and roster order and places with default settings instead of failing or printing
  `"Could not select a start login: ...; continuing with the current login."`.
- **BREAKING**: after the store/roster gate and Claude Code command check, every placed start
  (Mythos and non-Mythos) checks effective authentication — `--settings` (file or inline JSON),
  `--setting-sources`-included user/project/local `.claude/settings*.json` (`env.ANTHROPIC_BASE_URL`,
  `env.ANTHROPIC_AUTH_TOKEN`, `apiKeyHelper`, provider/identity keys, and unreadable Claude
  settings JSON, distinct from tycswap's optional `settings.json`), and process provider env vars
  (`ANTHROPIC_BASE_URL`, `CLAUDE_CODE_USE_*`) — repeating the check after any allocation wait before
  launch preparation. When active (including a managed API-key endpoint), the start refuses with
  exit code 1 naming only source and key, leaves shared settings untouched, and guides switching
  default to an OAuth account or running `claude` directly.
- **BREAKING**: empty `CLAUDE_CONFIG_DIR` or Claude Code auth/storage override variables (such as
  `CLAUDE_SECURESTORAGE_CONFIG_DIR=""`) and `--bare` appearing after Claude's `--` option
  terminator no longer bypass managed start placement.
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
  at-limit notice (without vetoing N), model eligibility is checked before enable/sign-in, and an N
  that cannot take the start is refused (a marked N says Account-N carries the no-start mark
  without suggesting switching a shared login).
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
- A resume whose own record is damaged starts with a new link and is placed as a new session,
  where it was refused or launched without a link. On a resume without a session id (`--continue`
  or bare `--resume`), a settings default model does not override the resumed session's recorded
  family (linked or linkless), and a temporary launch login never replaces a recorded Mythos or
  recovered-Fable resume identity.
- An Opus start still asks nothing where the idle default login can move; the hook's placement
  performs the guarded move within one shared hook deadline, with near-expiry candidates freshened
  before launch without switching.
- Every enabled OAuth account can sign in an own login, also one that does not run Mythos; own
  login observation refreshes usage for every own login independently of Mythos eligibility. Which
  logins are offered and used as Mythos logins does not change.
- A Fable start prepares a parked or recovered Fable store atomically under Fable locks as its last
  step before launch; its first verified session enters the store after the start, unused reader
  pins are released, and an in-process switch to a new session id moves off a reserved Fable login
  without inheriting admission. The refill reads no mark.
- **BREAKING**: a Fable start or resume that the parked or recovered Fable store cannot take is
  launched on a start account's own login with a line that says why (or silently logged at the hook
  for bare `--continue` with no known model), where it was refused; the session enters the store
  once the store is free. Where that account's allocation leaves Fable out, the allocation question
  is asked before the launch. A session recorded on a recovered login that is resumed with another
  model is placed by that model, where it was refused.
- A marked account serves sessions: the placement reads no mark, so a Fable session is placed on
  the Fable store also where only marked accounts hold a Fable login.
- The allocation question is asked before the launch for the login the placement names (including
  an own login the session will stay on), both destination and chosen start account are revalidated
  after the answer, and the answer holds once for that launch, session, model and account only.
- The warning that no start login has a login of its own becomes a warning that every start is
  refused while the roster holds accounts (suppressed on an empty roster), in `list`, `status` and
  the dashboard.
- The terminal menu offers the sign-in of an own login for every enabled OAuth account.
- An export writes the mark without rewriting a legacy roster, and an import sets it on OAuth
  accounts. An account added later carries none, and adding one beside marked accounts names
  `tycswap start --disallow`.
- The terminal menu's Mythos start (guided menu and `All commands…`) names no account, and its
  start on a chosen account (both routes) offers only the accounts that can take a start.
  `tycswap help` and `tycswap start --help` say the rule.

## Capabilities

### New Capabilities

- `session-start`: where the process of a session started with `tycswap start` on Linux or in WSL
  comes up, who decides where it runs afterwards, and the no-start mark.

### Modified Capabilities

None.

## Impact

- `internal/cli`: replaces the three start trees with one own-login start selector, effective
  settings-auth/provider-env refusal (pre-launch and post-wait), non-empty / `--`-bounded override
  checks, single-use allocation handover, guarded idle Opus hook move within one shared hook
  deadline, stay-on-own-login allocation handling, and launch-bound Fable admission and takeover
  handling. `internal/autoswitch`: replaces start selection with the guarded idle Opus move.
  `internal/store`, `internal/lifecycle`: `noStart` mark, legacy conversion, validate-before-write
  roster updates, own-login sign-in, and atomic parked-Fable preparation. `internal/reporting`:
  linkless recorded-family/Mythos lookup, separated target/resume-identity/admission fields with
  persisted placement state, `schemaVersion: 2` on all `list --json` and `status --json` shapes,
  and the standing warning. `internal/transfer`, `internal/jsonout`, `internal/web`,
  `internal/trayview`, tray panel, and terminal menu: read-only backfilled export, `schemaVersion:
  2` on dashboard `State`, `noStart`, `startRefusedWarning`, and menu gating.
- Not changed: non-empty caller-override launches and `--bare` before `--`; placement room and
  ranking rules; which logins count as ready Mythos logins; normal auto-switch rotations;
  `schemaVersion: 1` on unrelated JSON commands.
- Left on a box: `startHolds` in the two auto-switch state files (ignored) and `startLogin` in a
  roster until its next write. See `design.md`, Migration Plan.
- Model-list retention after a hook move is already backed by five recorded long sessions (no live
  test required unless checking a newer Claude Code build); `tasks.md` tracks optional S1 and
  proposed Remote Control check S2.
