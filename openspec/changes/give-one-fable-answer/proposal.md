# Proposal

## Why

Three functions answer "does this account run Fable". The full rule reads the plan from the stored
login's credentials. The two for the surfaces that refresh often read no credentials: one reads the
plan from a roster field that nothing writes, although the roster records the plan under another
field, and the other answers only where a model list or a force decides. The tray checks the plan
alone, and the refill of a parked Fable store checks the plan by itself beside the full rule. So
auto-switch can use an account for Fable that `list` does not mark, and two surfaces can name
different reasons for one account.

## What Changes

- One answer for every reader, in the order of the full rule today: an API-key account never runs
  Fable; a model list that offers Fable, or else a plan that runs it, decides before a force; a
  force overrides a model list or a plan that says no.
- The plan is the one the roster entry records, else the one the account's configuration names. No
  reader opens a stored login's credentials for the answer.
- A force is named as the reason only where it changes the answer.
- An account whose recorded plan runs Fable and that has no known model list is shown as the full
  rule already treats it: "(Fable)" in `list`, `fableCapable` and `fableBy: "plan"` in `list --json`
  and the dashboard state, the "runs Fable" chip, a missing Fable login shown as missing, and Fable
  counted in its Opus share.
- `fableBy` appears on rows that omit it today: `plan` for a plan that does not run Fable,
  `api-key` and `unknown`. The tray panel's tag, the tray menu and the terminal menu's row mark an
  account that runs Fable by plan. `cvp` prints the plan as the roster names it.
- The tray shows an account's Fable cell unless the answer is "no": a model list that offers no
  Fable hides it on every plan, and a force shows it on a plan that does not run Fable.
- A parked Fable store refills from an account that runs Fable by that answer, also by force or by
  model list on a plan that does not run Fable; the refill's other conditions stay. A Fable session
  still comes up only on an account that runs Fable without a force.
- **BREAKING**: for an account that is forced and whose plan already runs Fable, `fableBy` in
  `list --json` and the dashboard state changes from `forced` to `plan`.
- **BREAKING**: an account without a known model list whose plan only its stored login's credentials
  name is "unknown" until its model list is known or its plan is recorded: until then no Fable
  session starts on it, the Fable store does not take it, and its Fable sign-in is refused unless
  Fable is forced for it.

## Capabilities

### New Capabilities

- `model-eligibility`: the one answer on whether an account runs Fable, and where it is shown.

### Modified Capabilities

- `session-start`: adds which account the refill of a parked Fable store takes; the landed
  requirements name "the conditions of the refill" and leave them open. A Fable start that no
  account can take names `tycswap cvp --check ID` where an account that could take it has an
  unknown answer, instead of `tycswap add --login`.

## Impact

- `internal/store` (the answer) and every caller of the three functions in `internal/cli`,
  `internal/lifecycle`, `internal/reporting`, `internal/store` and `internal/switching`; the tray
  panel in `internal/cli`; the chip's tooltip in `internal/web/static/app.js`.
- A start reads the answer too (`admitsStart` and the refusal lines in `internal/cli/startchoice.go`)
  and opens no stored login for it any more.
