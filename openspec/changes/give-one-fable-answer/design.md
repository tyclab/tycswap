# Design

## Context

`FableEntitlement` holds the full rule and takes the plan from the stored login's credentials.
`FableWithoutLogin` is the same rule with the plan from the roster field `subscriptionType`, which
no code writes. `FableFromCatalog` answers only where a known model list or a force decides, and
names a force also over a plan that runs Fable. `add` writes the roster field `plan`, also empty;
`add-token` writes none; a switch writes it for the account it leaves. `RecordPlan` returns the
field where the entry has one, else the plan of the live configuration when that names the
account's address, else the plan of the saved configuration. The plan check lowercases the name
and knows Max, Ultra, a name that begins with `max_`, Pro and Free; any other name is unknown. The model list is fetched when an account is added and by the scheduled check,
so the plan decides only until that check has run.

The tray hides the Fable cell for a plan known not to run Fable and reads nothing else. The refill
of a parked store asks `FableEntitlement` once through the withdrawal target and then checks the
plan alone a second time.

## Goals / Non-Goals

**Goals:** one decider that reads no credentials, used by every caller.

**Non-Goals:** changing what a force is; changing which plans run Fable; the refill's other
conditions; anything on macOS, which has no Fable store.

## Decisions

- **The decider reads the plan through `RecordPlan`.** Alternative: a new roster field for the
  credentials' plan value, with a migration. Rejected: the recorded plan already answers, and a
  migration would open every stored login.
- **`FableWithoutLogin`, `FableFromCatalog`, the tray's plan check and the refill's second plan
  check go**; their callers ask the decider. `loginPlan` goes with them: nothing else calls it.
- **The reason order is the requirement's scenario order**, which is the order of the full rule today.
- **The dashboard's chip tooltip gets a third text for the plan**; today it reads every reason
  other than the model list as a force.
- **The tray reads the answer from the dashboard state's `fableCapable` and `fableBy`**, which it
  already receives per row; it has no account store. A row of another provider keeps its cells.
- **`RecordPlan` is used as it is**, with its order of live before saved configuration.

## Risks / Trade-offs

- An account without a known model list whose entry has an empty `plan`, or a plan name the check
  does not know, is "unknown" afterwards where its credentials named Max or Ultra before → the
  window is the time until the model-list check has run; a force covers it; the CHANGELOG says so.
- A forced account without real Fable quota refills the parked store and its session fails at the
  server → the force is the owner's word; removing it is the repair.
