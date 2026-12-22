# Design

## Context

The end date is read in three places, each for display: the account rows read it from the login
file in use for the account the default login is on and from the saved login otherwise; the Fable
login list does the same for the Fable store; the Mythos login's state reads its own file. A Mythos
login counts as ready when its account runs Mythos, is enabled and the file holds an access token;
the end date is not part of it. No switch and no choice of a target reads the end date.

`store.LoginHealth` answers per account and kind of login what is known against it. `Rejected()`
is the account's own signals, `NeedsSignIn()` adds a store's login file without tokens, `Held()`
adds an identity conflict. The switches by hand ask for `Rejected()`, the choices of a target for
`Held()`. The run of the default store asks no such function: it reads its own state and takes its
candidates from the switchable accounts. Signing in the login of the account the default login is
on stores the new login and then installs it with a forced switch.

## Goals / Non-Goals

**Goals:** the end date keeps a login from being chosen, and moves nothing that is in use.

**Non-Goals:** the notice that names logins which end soon, have ended or were rejected stays as it
is, but the Fable-room hint no longer replaces it. A login whose end is still to come is chosen as
before. Three of the menu's pickers keep listing an account whose login has ended: "Choose an
account…" for the default login lists every Claude account; the Fable picker lists the enabled
accounts that run Fable and hold a saved Fable login; "Start on a chosen account…" lists every
enabled Claude account and marks one whose own login has ended. The command each starts is refused
with the sign-in command. The Mythos pickers and the tray offer no login the switch refuses (lead's
ruling, 2026-12-22). An idle Fable login that has ended is still kept alive as before; the server's
refusal then records it as rejected.

## Decisions

- **The end date joins `store.LoginHealth`** as a field `Ended` beside the signals, so each switch
  and each choice of a target asks once. Alternative: a second check at each place. Rejected: the
  places are the same, and two checks would drift apart. `Rejected()`, `NeedsSignIn()` and `Held()`
  do not read it, so a caller that judges a login in use is unchanged. Two answers read it:
  `NoSwitch()` (rejected or ended) for the switches by hand, `NoTarget()` (held or ended) for the
  choices. `LoginSignals`, the read without a store's login file, stays free of the date.
- **It is the saved login's date**, read by the store's clock: ended once the clock is at the date
  or past it, as the rows already show it. After a new sign-in the saved login is new, so the
  renewal's own forced switch runs.
- **A login in use is never judged by its date.** The choices that also cover the login in use
  leave it out of the question: the recovered store's check the account it is on; the choice of a
  Mythos login the selected one, the one the session is on, also when it is placed afresh, and the
  one it is recorded on. An ended login does not become the first Mythos login in use: every new
  session would follow it. The Fable pool holds targets alone; its callers that also ask about the
  store's own account add it.
- **The run of the default store polls an ended account and does not choose it.** Leaving it out of
  the switchable accounts would also stop its usage reads, by which its Fable and Mythos logins are
  chosen. The adapter names the accounts by `NoTarget`, and the run adds them to the ones it passes
  over after it has read the usage.
- **The start asks the Mythos login's own file**, as it does for the token: `CanTakeStart` covers
  the start's choice, its refusals, `--account` and the standing warning.
- **The lists keep the usage lines** and put a note before them; they do not reuse the state that
  replaces the usage of a rejected login. The row's login state carries `ended`, judged on the
  saved login, beside `rejected`; the dashboard hides its two switches by either.

## Callers

| Caller | Asks |
|---|---|
| `switching.SwitchTo`: named account, and the "already on" answer | `NoSwitch` |
| `switching.SwitchFable` by hand, also `--if-idle` | `NoSwitch`, after the "already active" answer |
| `cli.switchMythosBy` | `Rejected`, then the login's own `Ended` unless it is the selected one |
| `switching.signInSkips` (rotation, strategies, no login in use) | `NoSwitch` |
| `reporting.CountedForSwitch`, `reporting.newPolicyView`, the Auto tab's ranking, the idle Opus move | `NoTarget`; the account in use is not asked |
| `reporting.FablePool` (Fable run, Fable room, reservation, the Auto tab's Fable ranking) | `NoTarget`; the callers add the store's account |
| `lifecycle.withdrawalTarget` (withdrawal, refill, recovered store) | `Held`, and `Ended` unless it is the recovered store's own account |
| the default store's and the Fable store's run, through their adapters | `NoTarget`, beside their own state; the earliest reset (`earliestRecovery`) leaves out an account, other than the one in use, whose login was rejected, is in an identity conflict or has ended |
| `store.MythosLoginOffered` (the choice of a Mythos login, the no-quota line, the Opus share), `offReservedFable`, the note that names the only ready Mythos login, `selectable` of a Mythos login, `store.SeedMythosSelection`; `store.CanTakeStart` | the login file's end |
| `cli.readyMythosLogin`, `cli.resumeLoginLine` (`store.MythosLoginReady`) | not the end, on purpose: both judge a login a session is on or recorded on, which keeps serving |
| `cli.menuMythosReady` for a start, "Next best" in the TUI, the dashboard and the tray's order, the tray's switch | the row's login state (`logins`) |
| `cli.keepFableLoginAlive`, `reporting.fableReader` (usage read with the Fable login) | `Held`: upkeep and a read, no target |
| `cli.mythosDefaultFallback` (the default login in use), `reporting.CVPToken`, the import, the retired session profiles | `Rejected` |
| `reporting.CollectUsageEntries`, `otherLogins` | `Rejected` or `Strike`: which login reads the usage |
| `reporting.quarantineOf`, `reporting.Snapshot` | `Entry`: the rejection entry a surface shows |
| the rows and lists (`logins.go`, `fable.go`, `fableroom.go`, `mythoslogin.go`) | `NeedsSignIn`, `Held`, `Rejected`; they read the date themselves |

## Risks / Trade-offs

- With every candidate ended, auto-switch finds no target and a store stays at its limit → the
  one notice already names each ended login and its sign-in command.
- A forced switch no longer installs an ended stored login → the refusal names the sign-in.
- Where the own logins of every start account have ended, every start is refused → the refusal and
  the standing warning name the sign-in, and the notice names each login seven days ahead.
- After `/login` inside a session the login in use is new and the saved one still the ended one,
  until tycswap stores it → until then a switch by hand to that account is refused as well.
- The reset a run names when every account is at its limit can still be that of an account without a
  Fable login, in the Fable store's run, or of a disabled account → as on v0.39.0.
