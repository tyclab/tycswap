# Design

## Context

`SetAccountDisabled` in `internal/lifecycle` is the one path for the command, the dashboard and the TUI. After the roster write it
calls the withdrawal for the default login and the Fable store. The withdrawal runs under the
stamp of a switch by hand, so it waits for no earlier hold, and it returns without a change while
the store is busy (`SelectedStoreBusy`): a session runs in the default profile, or a registered
reader or a session uses the Fable store. That check gives one answer and does not say which of
these holds. Since v0.36.0 a start holds no login: its process comes up on a start account's own
login. What is left of a start is the reader that a Fable start registers when it prepares a parked
or recovered store. A switch of the Fable store fails while a session of a recovered store still
reads it, and an engine's switch fails while the store is parked. Idle, the withdrawal takes the
first target by the placement ranking, or empties the store when there is none. The same target
function has a second ranking, by known room, which the refill of a parked Fable store uses. A
scheduled run with auto-switch on retries the withdrawal.

The commit that introduced the wait has no message body, and no document says why it waits. The
busy check's comment says that a default-login change writes shared Claude configuration.
Auto-switch makes that same change under running sessions at every limit.

`disable` clears a Mythos selection that names the account. The linked Mythos sessions on that login
move at the next Mythos run, which does nothing for them while auto-switch is off. The Mythos choice
lives in `internal/cli`, which `internal/lifecycle` cannot import, and it returns an error where
no login has room. The rows count linked sessions only for the Mythos login in use. Since v0.36.0
an account's own login, which is its Mythos login, also carries sessions of other models that the
placement left there; the Mythos run does not touch those.

The sign-in decision refuses the Mythos login of every disabled account. It checks a switch
afterwards only for the Fable login, and that stays so: a sign-in that adds an account knows the
account only after the browser. A renewal of the default login in use ends in a forced switch, which
a disabled account refuses after the browser.

## Goals / Non-Goals

**Goals:** a disabled account is left as fast as an account at its limit is.

**Non-Goals:** the idle cases stay as they are, but for an idle parked Fable store (below). `enable`
keeps restoring the flag only and moves nothing back. A disabled account's logins are kept and their
tokens refreshed as today. The sign-in notice still names no disabled account. The ended state on a
disabled account's row belongs to `keep-ended-logins-out-of-new-placement`.

## Decisions

- **The busy check says what holds the store**: a recovered session, or sessions. Only the last is
  moved. A reader record of a recovered login whose processes have ended still counts as a recovered
  session while a session uses the store, because the switch refuses exactly that.
- **The withdrawal gets the case "sessions use it"**: it takes the target by the known-room ranking
  and switches; without such a target it leaves the login and reports why.
  Alternative: route the case through the auto-switch engine. Rejected: the engine acts only with
  auto-switch on and reads its own state; the withdrawal already has both rankings and the stamp.
- **Under sessions the default login goes only where they can run.** The withdrawal reads their
  models from the policy that a scheduled run decides by (`DefaultSessionPolicyResult`). The target
  runs each, is not allocated away from it and has known room for each. As in a scheduled run, a
  linked Mythos session that has not taken the default login for Mythos does not count, since it
  gets a Mythos login of its own. Without a known model the login needs room for Opus.
- **A login that sessions use and nothing proves to be the account's stays.** Claude Code cleared it,
  or the account was signed in again and the backup no longer names the login in use. The withdrawal
  refuses such a login, since it would be stored over the account's own; under sessions that is a
  stay with its reason, not an error, or every scheduled run would report it. A scheduled run whose
  withdrawal fails goes on with its other parts. A refresh by tycswap of the Fable store's login
  records whose it is, so it stays verified beside a renewed stored one.
- **A withdrawal may switch a parked store that sessions still use**, and the store is then no
  longer parked: it is on an account that serves Fable. The same holds for a parked store that
  nothing uses: until now `disable` returned an error there and the store stayed on the disabled
  account, although what is on the account is to leave at once. The engine's switch still refuses a
  parked store.
- **The target is chosen a second time under the write locks.** Where it changed in between,
  `disable` chooses once more before it reports an error; a scheduled run reports it and comes by
  again.
- **Idle keeps the placement ranking**, whose target may have unknown usage. That is right for a
  login nothing uses and wrong under running sessions.
- **The Mythos sessions move through the choice the Mythos run makes**, without the run's
  off-switch and hold check. One function in `internal/cli` disables through the lifecycle function
  and then moves the linked sessions; the command and the facades of the dashboard and the
  TUI call it. The choice names the Mythos login in use first, whatever its account is allocated to;
  where that needs an allocation answer, it is asked again without the login in use, so another
  login with room is taken. For a session on a disabled account's login the scheduled Mythos run and
  the hook choose the same way. The choice's two errors for "no login" and "no room", and a second
  choice that is allocated away from Mythos, count as none: the sessions stay and the disable
  succeeds.
- **A session of another model moves through the placement its hook and its status line use**
  (`sessionDestination`): Opus to the default login, Fable to the Fable store, or to the default
  login where only that has Fable room. The logins are withdrawn first, so a session finds the
  default login where it went. It moves only to a login known to have room, as the logins do; at the
  hook one with unknown usage takes it. A destination at its limit keeps the session, and so does
  one allocated to other models: `disable` asks nothing. The Mythos run still moves Mythos sessions
  only; a stayed session of another model is placed again by its status line or by a repeated
  `disable`.
- **All session moves of one `disable` share one wait** for a client that refreshes the login's
  token. After it each further session gets one attempt. What could not move is an error that says
  the account is disabled. Only a Mythos session's move reads `settings.json`.
- **The row derives "still in use"** from the disabled flag, the logins that are on the account, and
  the count of linked sessions on its Mythos login, which the rows get for a disabled account too.
  The count holds sessions of every model. `disable` stores no reason; the command and the log carry
  why a login stayed, an unreadable registry or an unverified owner included. A scheduled run that
  leaves a login writes no line, or each run would.
- **The sign-in decision** drops the disabled refusal for an account's own login: a disabled account
  signs it in where an enabled one could, an unknown model list included. A renewal of a default
  login in use on a disabled account stores the login and skips the forced switch.
- **A backup of a login in use keeps a stored login of a later sign-in.** The switch, the
  withdrawal, the Fable store's backup and refresh and the harvest of a rotated login write the
  login in use over the stored one, and with it over a renewal that was stored only. They now
  compare when the two sign-ins end. A token refresh does not move that date, but copies of one
  sign-in were measured up to three seconds apart, so a minute's difference counts as the same
  sign-in. Where one of the two names no end, the login in use is stored as before, and so is it
  where the engine's quarantine names the stored one, by its fingerprint, as rejected by the server.
  The usage store's strikes do not count: they name the account, and the login in use can have drawn
  them. This holds for every account, not only a disabled one. The login in use is stashed among the
  unclaimed logins wherever the stored one is kept, by the harvest too, which leaves it in use: a
  sign-in elsewhere could replace it there. While it stays in use its entry follows its rotations,
  so there is one entry per sign-in.

## Risks / Trade-offs

- A switch under a session that is mid-request → the same exposure auto-switch has at a limit today.
- With auto-switch off, a login that stayed is moved only by a repeated `disable` → the command says so.
- A renewed default login of a disabled account in use does not reach the running sessions → the
  command says so and names what puts it to use: `enable`, then `switch N --force`.
- The end of a sign-in was measured 27.6 to 29.8 days after it, so of two sign-ins within about two
  days the later one can name the earlier end, and the dates name the wrong one:
  - the stored login is the later sign-in → it is overwritten as before; the account's `.prev` file
    keeps it until the next backup.
  - the login in use is the later sign-in → the older stored one is kept; the login in use is in the
    stash.
