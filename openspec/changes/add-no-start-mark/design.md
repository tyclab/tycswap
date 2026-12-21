# Design

## Context

Read on `origin/main` 2a1a412 (v0.32.2). See `proposal.md` for the reason. This change is built
after `drop-macos` and `reduce-windows-build-to-tray`, so a start exists on Linux and in WSL only.
Files and lines are those of v0.32.2: a declaration that `reduce-windows-build-to-tray` moved lives
in `internal/trayview` (`web.State` as `trayview.State` and `reporting` login types — NOT
`ccversion` and NOT `lifecycle.AddLoginResult`, which stays in `internal/lifecycle`) or in the
Linux-only half of its file.

- **Two deciders.** A start chooses the login itself, in three trees by model: Mythos
  (`internal/cli/startcmd.go:285-330`), the parked or recovered Fable store (`331-345`), the
  default login as it is (`346-362`) and the shared logins (`363-377`, `500-557`). After the start
  one function places a linked session (`internal/cli/sessionplacement.go:237-341`). The hook, the
  status line, `tycswap use`, the dashboard's move and the Fable run call it
  (`startstarted.go:97`, `auto.go:161`, `startcheck.go:32`, `sessionplacement.go:47`,
  `webfacades.go:761`, `fableplacement.go:106`); the start does not.
- **Linked.** A start gets a session link when the command is Claude Code, the store can be read
  and the roster holds an account (`startcmd.go:273`, `488-498`;
  `internal/reporting/sessionlink.go:135-184`). The link's name holds the launching process's id
  and start time (`sessionlink.go:164-168`); the launcher becomes Claude Code by exec, so both name
  the same process. In-process `/resume` and status-line recovery after `/clear` can transfer a
  live link to a different session UUID without changing PID, env, or token
  (`sessionlink.go:326-356`, `408-415`).
- **Own login and ready Mythos login.** An own login is a start-marked account's ready Mythos
  login, and none exists on a box without a Mythos login (`internal/store/mythoslogin.go:98-124`).
  Ready means: OAuth, enabled, runs Mythos, holds a token (`mythoslogin.go:44-67`, `86-96`). The
  same answer is read by `tycswap switch --store mythos` (`internal/cli/mythoschoice.go:42-48`,
  `95-111`), the dashboard and the tray (`internal/reporting/mythoslogin.go:55`, `70-74`), the
  ranking (`internal/cli/startmythos.go:219`, `272`), `internal/reporting/opusshare.go:193`, and
  `internal/cli/observe.go:137` (`markObservedDue`). The sign-in is refused for a disabled account
  or one that does not run Mythos (`internal/lifecycle/storelogin.go:266-267`). Among several own
  logins the start takes the first with room by cached usage, an account without a usage row
  counting as room, else the first in roster order (`internal/cli/startownlogin.go:35-42`;
  `internal/autoswitch/start.go:204-207`).
- **Start marks and roster writes.** `startLogin: true` on a roster entry
  (`internal/store/identity.go:389-396`), set on an account of any kind
  (`internal/lifecycle/startlogin.go:5-17`). `store.WithRosterLocked` (`rosterlock.go:5-11`,
  `sequence.go:128-132`, `identity.go:56-65`, `97-147`) backfills missing organization fields and
  writes `sequence.json` before its callback validates the target. While any account carries
  `startLogin`, marks decide; else the model list decides for Mythos (`mythosmark.go:70-81`; commit
  1059099, 2026-12-03). Four start paths read no mark (`startcmd.go:879-881`, `868-871`, `757-763`;
  `startmythos.go:336`). `list`, `status`, and `export` call `SequenceMigrated`, which writes on
  org backfill (`reporting/list.go:56`, `status.go:68-71`; `transfer/export.go:65`;
  `store/identity.go:27-77`).
- **Managed endpoints, settings overrides, and caller overrides.** Plain managed API keys write
  only to the credential store; managed API-key endpoints clear active credentials and write
  `env.ANTHROPIC_BASE_URL` and `env.ANTHROPIC_AUTH_TOKEN` into `~/.claude/settings.json`
  (`switching/endpoint.go:169-186`; `ccsettings/ccsettings.go:1-16`), which Claude Code applies at
  startup and on reload regardless of `CLAUDE_SECURESTORAGE_CONFIG_DIR` (`startstore.go:98-115`).
  `ccsettings.IsApplied` (`ccsettings.go:291-296`) checks sidecar restoration state, while
  `ccsettings.Live` (`391-406`) inspects the settings file directly. `independentAuthOverride`
  (`startmythos.go:755-809`) checks process provider env vars and three fixed settings paths on
  `strictMythos` only, ignoring CLI `--settings` and `--setting-sources` (unlike
  `startstore.go:126-154, 170-218`). Meanwhile `startOverride` (`startcmd.go:569-593`) treats an
  empty override variable (such as `CLAUDE_SECURESTORAGE_CONFIG_DIR=""`, for which Claude Code
  falls back to `~/.claude`, `launch/authenv.go:12-15`) as an override and scans past Claude's `--`
  terminator for `--bare` (unlike `startstore.go:221-235`).
- **What a start switches and the Mythos login in use.** A start switches the default login or
  Fable store with a hold (`startcmd.go:358`, `518`, `537`, `547-549`). Making a link to a Mythos
  login chooses it (`sessionlink.go:173-178`; `startcmd.go:296-301`); a move chooses it too
  (`sessionlink.go:659-663`), except when the target stays unchanged (`614-616`, `625-629`).
- **Mythos limits, Fable entitlement, the hook, and the allocation question.** With no ready
  Mythos login or all at limit, start chooses default or an at-limit login (`startmythos.go:293-300`,
  `353-396`, `483-539`), while placement never puts Mythos on default (`sessionplacement.go:241-269`).
  For Fable when a model catalog is unknown, `FableWithoutLogin` (`store/fablemark.go:43-75`) reads
  only roster key `subscriptionType`, which `add` (`lifecycle/add.go:253, 523`, writes `plan`) and
  `import` (`transfer/transfer.go:175-194`, writes neither) omit; `FableEntitlement`
  (`store/fablemark.go:39-41`) reads `subscriptionType` from the stored login via
  `store/oneread.go:152-159`. The hook binds and places when a model is known (`startstarted.go:61-76`;
  `sessionplacement.go:96-98`). `startallocation.go:22-58`, `97-116` asks before launch;
  `sessionplacement.go:147-235` and `sessionask_linux.go:47-95` handle late detached questions via
  `_placement-ask` (in two transactions at `213-234`, skipping stay-on-own-login targets at `160`
  and rejecting now-permitted destinations at `183-185`). Two `loadStartSettings` calls also sit in
  `sessionplacement.go:244, 260` beside `startmythos.go:187` and `startcmd.go:977-995`.
- **The idle Opus switch.** Before launch (`startcmd.go:535-538`; `startopus.go:21-89`;
  `startidle.go:15-22`), `autoswitch.StartSelection` (`autoswitch/start.go:42-114`,
  `freshen.go:36-58`) refreshes candidates serially with a background context (`oauth/client.go:88-105`
  allows 5 s send + 30 s reply per candidate) before settling under `autoswitch_state.lock` and
  calling unguarded `SwitchTo` (`switching/perform.go:30-34, 82-94`; `switching/withdraw.go:67`
  already demonstrates the guarded `performSwitchWhen` pattern under `withTripleLock`). An ordinary
  auto-switch tick does not make this move (`defaultmodels.go:507-512`, `auto.go:277-292`,
  `tick.go:158-190`), and `onceTicks` (`startstarted.go:97-131`, `auto.go:353-370`, `tick.go:307`)
  runs synchronous candidate refreshes.
- **The parked or recovered Fable store.** `startparking.go:16-61` and `fableparking.go:99-236`
  prepare the store and launch on it, acquiring Fable locks separately for withdrawal
  (`switching/withdraw.go:49-59`, `switching/fable.go:195-218`) and refill (`fable.go:101-122`),
  then unparking outside locks (`fableparking.go:226`). Readers track only identity and PIDs
  (`store/fablereaders.go:23-31, 49-52, 58-76`, rejecting `len(PIDs) == 0` as corrupt);
  `sessionplacement.go:272-295` rejects when `readers.InUse()` is true from outside Fable and skips
  checks at `273, 319-321` when already on Fable; `sessionrepair.go:49-69, 83` reads
  `recoveredFableEnv` during status-line repair; `sessionlink.go:304-311, 648-671` records the
  recovered binding only at initial bind on the Fable store.
- **Session records.** One file holds them (`defaultmodels.go:167-200`; `sessionlink.go:192-272`).
  `savedLink` (`sessionlink.go:192-198`) returns `ok == false` whenever `rec.Link == nil`, even
  when `rec.Family`, `rec.Store` (`"mythos/<digest>"`), or `rec.Binding` holds valid recorded state
  (`sessionlink.go:408-415`; `defaultmodels.go:131-154, 228-246, 347-362`). `defaultmodels.go:426-427,
  507-545` reads `IndependentSessions` to build `occupied` Mythos scopes for `mythosBusy` and
  `ReservedRank`.
- **Who starts sessions, surfaces, exports, and JSON schema.** CLI and terminal menu
  (`menusections.go:39-49`, `245-289`; `menucommands.go:40-45`, `93`, `180-187`;
  `menuaccounts.go:327-336`; `menumythos.go:17-45`). Surfaces: `start --list`, `list`,
  `list --json` (`reporting/list.go:39-47, 138-142`), `status`, `status --json`
  (`reporting/status.go:78-85, 141-154`), dashboard (`web/state.go:34, 64, 184, 419`;
  `static/app.js:862-865, 1243`), tray (`traypanel.go:64-68`; `appshell.go:356-357`),
  `help.go:45-49`, `lifecycle/add.go:282-286`, `reporting/warnings.go:16-56`, and `transfer/export.go`
  (`65, 76, 88-106, 135`) with `cli/adapters.go` (`145-147, 172-174, 187-197`) and `store/identity.go`
  (`27-42, 57-65, 191-201, 378-385`) plus `import.go:279-340, 655-675`. `jsonout.SchemaVersion`
  (`jsonout.go:21-22`) and `stateSchemaVersion` (`web/state.go:34`) are both `1`.
- **Every start path** of v0.32.2 is in the table "Start paths" below.

## Goals / Non-Goals

**Goals:** one decider for where a session runs; a start that only chooses the login a process
comes up on; no start on a marked account; no start under an active settings auth override; no
start that switches or holds a shared login (except atomic parked-Fable preparation).

**Non-Goals:** the placement's own rules (room, ranking, the Fable room rule) stay. Non-empty
caller overrides and `--bare` before `--` stay (empty override vars and `--bare` after `--` no
longer bypass placement). Which logins are ready Mythos logins stays. Login states "rejected" and
"ended" are defined by `judge-each-login-by-itself` and `keep-ended-logins-out-of-new-placement`;
here a start passes over an own login without a token or one that cannot be read.

## Decisions

- **Start pipeline order.** A `tycswap start` runs in this fixed order: (1) `O1`–`O3` caller
  override (with explicit `--mythos` refusing caller env-var/`--bare` overrides first — keeping `N3`
  byte-unchanged for env-var overrides); (2) `R1`–`R3` / `R7`–`R11` store and roster gate (bad
  root, unopenable store, corrupt `sequence.json`, so unreadable-store fallback still works and
  `<root>/claude-settings.prev.json` is never read before `startStoreProblem(root)`); (3) `X2` /
  `K4` `!native` refusal (`tycswap start` starts Claude Code); (4) effective authentication override
  check (both Mythos and non-Mythos placed starts); (5) start-account selection and session link
  creation; (6) placement preview, pre-launch idle Opus candidate freshening (without switching) &
  preview, and ordinary allocation question with post-wait revalidation (INCLUDING repeating step 4);
  (7) parked or recovered Fable store preparation (with late own-login allocation question and
  post-wait revalidation including step 4 if not prepared); (8) `next-start` claim (Mythos only) and
  `exec` (with cleanup on `X4`).
  Rejected: placing step 4 or `!native` (`K4`/`X2`) before the store/roster gate; checking settings
  before `startStoreProblem(root)` would break unreadable-store fallback and read sidecars from an
  untrusted store, and kept tests `TestStartFallsBackAndStillRuns` / `TestStartCannotVerifyCorruptManagedRoster`
  expect the store/roster gate first.
- **Effective caller overrides only (`startOverride`).** Require non-empty values (`value != ""`)
  for `CLAUDE_CONFIG_DIR` and `launch.AuthOverrideEnvVars` in `internal/cli/startcmd.go:569-593`,
  and stop scanning `command[1:]` for `--bare` at Claude's `--` option terminator (matching
  `internal/cli/startstore.go:221-235`). Non-empty overrides and `--bare` before `--` keep their
  existing behavior (refusing explicit `--mythos`, passing the outer link's target on nested `O3`,
  and skipping `next-start.json` on bare starts).
  Rejected: treating presence of an empty variable (`CLAUDE_SECURESTORAGE_CONFIG_DIR=""`) or
  `--bare` after `--` as caller overrides; Claude Code falls back to `~/.claude` (which may be
  marked) and `-- --bare` is prompt text.
- **Refuse placed starts while effective settings or provider env vars override authentication**
  (owner decision, 2026-12-20). At step 4 (after the store/roster gate and `!native`) AND again
  after any allocation wait before committing launch preparation, every placed start (both Mythos
  and non-Mythos) checks:
  1. Process provider env vars (`ANTHROPIC_BASE_URL`, `ANTHROPIC_CUSTOM_HEADERS`,
     `CLAUDE_CODE_USE_VERTEX`, `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_FOUNDRY`,
     `ANTHROPIC_*_BASE_URL`, reusing `independentProviderOverride` at `startmythos.go:797-809`).
  2. Effective Claude Code settings sources, reusing `internal/cli/startstore.go:126-154, 170-218`
     argument and settings-source handling for BOTH model resolution and auth inspection: inline
     JSON or file `--settings` before `--` plus `--setting-sources` filtering `user`/`project`/`local`
     (`~/.claude/settings.json`, `<cwd>/.claude/settings.json`, `<cwd>/.claude/settings.local.json`).
     Inspect each effective source strictly for `apiKeyHelper`, `env.ANTHROPIC_BASE_URL`,
     `env.ANTHROPIC_AUTH_TOKEN`, provider/identity auth keys, and unreadable/corrupt Claude settings
     JSON (strictly distinct from tycswap's optional `<root>/settings.json`).
  Do NOT rely on `<root>/claude-settings.prev.json` (`ccsettings.IsApplied`) alone to prove an
  effective override (`ccsettings.go:291-296, 391-406`): prove the override from the effective
  Claude settings sources first, using `ccsettings.RecordsFile` + `ccsettings.Live` only to identify
  a tycswap-managed API-key endpoint in `~/.claude/settings.json` so BOTH Mythos and non-Mythos
  starts emit the unified refusal guiding `tycswap switch` to OAuth or running `claude` directly.
  Name ONLY source and key (never secret values), exit 1, leave settings untouched, and clean up
  any link / leave no Fable reader pin if refused after an allocation wait. Keep `N3` in frozen
  `TestStartRowsThatStay` strictly for env-var overrides (`CLAUDE_CONFIG_DIR` etc.) so it never
  contradicts the unified managed-endpoint refusal.
  Rejected: letting placed starts launch under an active endpoint, checking fixed settings paths
  without `--settings`/`--setting-sources`, trusting the sidecar alone, or skipping post-wait
  recheck (a switch during a wait could otherwise launch against an endpoint).
- **Narrow API-key default block (entry to default only).** Plain managed API keys (stored only in
  credentials, no settings override) allow OAuth starts on a start account's own login. Block ONLY
  moves whose **resolved destination** IS an API-key default login (`sessionplacement.go:237-270,
  319-329, 410-429`): automatic hook/status placement, unknown-model default, automatic fallbacks
  (all-spent Mythos default fallback, Fable room-on-default fallback), explicit `tycswap use
  default` (from own login, Fable, Mythos, or already-default), and dashboard `moveChoices`
  previews (omitting `"default"`, keeping `"fable"`/`"mythos"`). Never freeze valid moves from A to
  the Fable store or a Mythos login. For later profile switches, preserve existing restart/endpoint
  guidance (`switching/authmode.go:16-23, 101-117`: plain keys keep running sessions until restart,
  while a trusted workspace adopts an endpoint immediately and keeps it until restart after revert).
  Rejected: freezing every OAuth session move whenever default holds an API key (would wrongly block
  valid moves from A to Fable or Mythos).
- **One decider.** The start asks the placement, without moving anything, for what only a start
  can do before the launch: the allocation question, the notices, the idle Opus preview, the parked
  store. The hook's call moves. Rejected: keeping the three trees and adding the mark to each. That
  is the form that left four paths unread.
- **The start login is no placement.** At the hook the session is placed as one that is on no
  login yet. Rejected: leaving a Mythos session on the start account's own login while it has
  room; the session would draw on the start account and not on the Mythos login in use.
- **Persisted first placement (`SessionLink.Placed`), Mythos selection, and ranking precedence.**
  `CreateSessionLink` (`sessionlink.go:173-178`) and `startcmd.go:296-301` no longer choose a Mythos
  login in use. Persist first placement explicitly on `SessionLink` (`Placed bool`, with older
  records lacking the field interpreted compatibly as already placed, while newly bound start links
  begin with `Placed: false`). Both the hook AND a status line repairing a missed hook use the same
  rule: `!rec.Placed` means first placement (routing through `H11` / full placement rather than
  `H10`), and setting `link.Placed = true` mutates `link != before` at `sessionlink.go:614` EVEN
  WHEN `target == before.Target`, ensuring persistence AND `store.SeedMythosSelection` under
  placement locks. In `reporting/sessionlink.go:611-629`, move the `SharedMythos` reset (`611-613`)
  AFTER `scope` is computed at `620` (clearing `SharedMythos` only when `link.Family != "mythos" ||
  scope != "" || link.Wanted != before.Wanted`). Clear `MythosFallback = false` on EVERY successful
  Mythos move, including independent tick moves at `internal/cli/mythostick.go:164-199`. Preserve
  Mythos destination precedence (`startmythos.go:285-289, 578-593`): explicit `use` and valid
  recorded `ResumeMythos` (ready with room) win over fresh selection; in fresh selection, a
  hand-held selected login with room wins (asking its allocation question if excluded), else a
  permitted login with room wins (preferring a permitted alternative over an excluded selection
  outside manual hold), else the top-ranked excluded login asks its allocation question.
  Rejected: seeding `mythos/selected` without persisting `Placed: true` on the link (a missed hook
  repaired on the first status line would mistake launch login A for an established placement and
  keep A with auto-switch off or when A has room), or keeping `SharedMythos` reset before line `620`.
- **No start hold.** Nothing shared is switched by a start, so nothing is held, and the hold's
  variable, its wait and its release at the hook go. Rejected: keeping the hold for the idle Opus
  move; that move is made at the hook, when the session the hold waited for is up.
- **Own login signed in, ready Mythos login, and own-login observation.** "Signed in" asks: OAuth,
  enabled, the login's file holds a token (`OwnLoginSignedIn`). The start, refusal lines, standing
  warning, `--disallow` warning, and `cli/observe.go:131-143` (`markObservedDue`) ask it: resolving
  `mythosSessionDir` independently of Mythos eligibility so a waiting Fable-only or non-Mythos own
  login still receives usage refreshes. "Ready Mythos login" (`MythosLoginReady`) keeps "runs
  Mythos" for `switch --store mythos`, dashboard, tray, and Mythos ranking.
  Rejected: removing "runs Mythos" from `MythosLoginReady` (it would expose non-Mythos accounts as
  Mythos targets) or leaving `observe.go:137` on `MythosLoginReady` (waiting Fable-only own logins
  would miss quota refreshes).
- **Every enabled OAuth account can sign in an own login.** `internal/lifecycle/storelogin.go:266-267`
  drops ONLY `!s.MythosFor(data, num)` (and `errMythosNotServed`), **keeping the
  `store.DisabledFrom(data, num)` disabled-account refusal** until `leave-disabled-accounts-at-once`
  lands. Rejected: dropping the disabled check in this change (belongs to `leave-disabled-accounts-at-once`)
  or keeping the Mythos requirement (a roster without a Mythos account could never repair a refused
  start).
- **Which start account & unreadable `settings.json`.** Without `--account`: model-list offer
  (both Fable and Mythos -> session's own model -> one of the two -> neither; force/plan/unknown
  are no offer) -> room (`StartLoginHasRoom`, missing cached usage counts as room) -> roster order.
  Where `settings.json` cannot be read, start skips room ranking (`loadStartSettings`, cleaning the
  stale `"repair it before selecting a start login"` wording at `startcmd.go:987, 991`), and all
  three placement call sites (`startmythos.go:187`, `sessionplacement.go:244`, `sessionplacement.go:260`)
  call `settings.Load(root)` (falling back to `settings.Default()`). Picking an at-limit start
  account prints one at-limit line unless the single all-spent Mythos no-quota line replaces it.
  Rejected: leaving `sessionplacement.go:244, 260` on error-returning `loadStartSettings`; resumed
  and running Mythos placements would fail on unreadable settings.
- **Mythos and Fable start eligibility (no force).** A Mythos start takes only a start account
  whose model catalog offers Mythos (`mythosmark.go:80`; owner decision, 2026-12-20), ending both
  v0.32.2 force-only paths (`mythosmark.go:77-79` and `startmythos.go:649-652`, `M14`). A Fable
  start calls `FableEntitlement` (`store/fablemark.go:39-41`, which reads `subscriptionType` from
  the stored login via `store/oneread.go:152-159` when catalog is unknown) and admits ONLY
  affirmative `Capable == true && (By == FableByCatalog || By == FableByPlan)`, explicitly excluding
  `FableByForced`. Both refuse where none qualifies, naming a force-only account when one exists
  (and for `--account N` with unknown catalog and non-Fable plan, saying N's plan does not run Fable).
  Rejected: calling `FableWithoutLogin` (`add.go:253` writes `plan`, `transfer.go:175-194` writes
  neither, so `FableWithoutLogin` returns `FableUnknown` and wrongly refuses ordinary Max/Ultra
  accounts), or allowing forces / launching on a non-capable start account.
- **Every Mythos login at its limit: default fallback and recovery.** Start launches with one
  no-quota line (`startmythos.go:353-365`, omitting return time when `firstMythosReturn` is zero).
  At the hook, first placement takes a qualifying default login with `link.SharedMythos = true`
  preserved by `commit` (`sessionlink.go:620+`) so `defaultmodels.go:518-523` counts Mythos demand;
  else stays on its own login, seeds `mythos/selected`, and sets `SessionLink.MythosFallback = true`
  so `sessionplacement.go:259-265` routes later status lines through `H11` (`p.mythosMove()`) with
  auto-switch on OR off (while normal placed Mythos sessions still obey `H10`).
  Rejected: letting `H10` pin an at-limit fallback own login forever when auto-switch is off.
- **A placed start without a link is refused.** Covers non-Claude commands, link creation failure,
  and an unreadable session-records file. Rejected: launching unlinked on own or default login;
  nothing could move the session afterwards.
- **One damaged record refuses no resume; process liveness decides replacement for BOTH damaged
  forms.** Start treats a damaged session record as an unavailable recorded login (printing a notice
  when the UUID was known before launch). Hook binding checks liveness via `linkOwner(token)`
  (`sessionlink.go:164-168`) and `procdetect.RecordAlive(pid, start, "")` for BOTH damaged record
  forms: (1) JSON unmarshal failure (`rec.bad != nil`, extracting `link.token` from `rec.bad.raw`),
  AND (2) structurally invalid `rec.Link != nil` failing `savedLink` validation
  (`sessionlink.go:192-198, 341-345`, e.g., invalid `Target`, `scope != rec.Store`, or `PID`/`ProcStart`
  mismatch with `Token`). Alive refuses binding (keeping the entry); dead or unextractable replaces
  only that entry.
  Rejected: refusing the resume as built (`startmythos.go:110-115`), covering only `rec.bad.raw`
  (leaves dead structurally-invalid `rec.Link` records refusing binding), or overwriting a live link.
- **A roster without accounts is refused** naming `tycswap add --login` (owner decisions,
  2026-12-20). Rejected: launching on the caller's login (`startcmd.go:488-498`).
- **`--account N` is own-login-only, checks eligibility first, and refuses marked N directly.**
  `TYCSWAP_START_RETURN`, `BindSessionLinkReturning`, `ReturnMythos`, `validDigest`, `named`, and
  `namedMythosLogin` go. Refusal precedence on `--account N`: existence -> OAuth kind -> no-start
  mark (refusing with exit 1 saying Account-N carries the no-start mark, without suggesting
  switching a shared login, owner decision 2026-12-20) -> Mythos/Fable model eligibility BEFORE
  disabled or own-login sign-in (so tycswap never asks to enable or sign in an account that cannot
  run the session's model). Room is read only for the at-limit notice (unless the all-spent Mythos
  no-quota line covers it) and never vetoes N.
  Rejected: checking sign-in before model eligibility (leads the owner into a wasted sign-in), or
  suggesting switching a shared login (affects other sessions without repairing the start).
- **Linkless record family & separating physical target, resume identity, and Fable admission.**
  In `bindSessionLink` (`sessionlink.go:341, 358-381`), resolve `oldFamily` (`rec.Family`, even
  when `savedLink` returns `ok == false` for a linkless record!) and recorded Mythos/Fable identity
  ONCE from locked `records[id]` BEFORE replacing it (following `defaultmodels.go:131-154`
  precedence without `&& targetStore != "mythos/"+digest` at `376`), keeping `overridesSessionModel`
  (`startstore.go:160`), `sessionFamily`'s second return, and `settingsSource.name`. Precedence at
  binding is: Claude Code's reported model -> explicit start override -> previous `rec.Family` ->
  settings fallback. **Return the resolved family** from `BindSessionLink` to `startStarted` ->
  `placeStartedSession` -> `evaluateSessionPlacement` and hook logging (`startstarted.go:56-74`,
  `sessionplacement.go:129-135`) so placement never writes back a pre-bind settings fallback.
  Furthermore, explicitly separate on `defaultSessionModel` / `SessionLink`:
  1. **Physical target**: `Link.Target`, `Store`, and `Link.Placed` (distinguishing an unplaced
     temporary launch own login A from an established placement).
  2. **Recorded resume identity (`Binding`)**: preserve a prior `"fable/<B>"` or `"mythos/<B>"`
     resume identity when binding on temporary launch login A (`sessionlink.go:304-311, 380,
     624-629`). Update `defaultSessionModel.binding()` (`defaultmodels.go:131-154`) and
     `withoutLink` (`sessionlink.go:410-415`) so an unplaced launch own login (`Link != nil &&
     !Link.Placed`, or a non-Mythos session waiting on A) NEVER masquerades as `"mythos/<A>"` —
     preserving pending `ResumeMythos = B` on `withoutLink`, keeping `"fable/<B>"` intact across a
     reserved `--continue` wait so a subsequent `--resume <id>` still finds B, and preventing an
     Opus wait on A from acquiring a non-expiring Mythos binding in `expireSessionModels`
     (`defaultmodels.go:228-246`). Clear `"fable/<B>"` ONLY when resumed with a non-Fable model.
  3. **Current Fable admission**: launch-bound first-session admission tracked separately (preserving
     `Binding: "fable/<B>"` across a wait NEVER grants admission to a reserved Fable store).
  Rejected: gating on `savedLink`'s `ok`, passing pre-bind fallback model into placement, or letting
  `Store = "mythos/<A>"` overwrite `B` or trigger `binding()` on an unplaced launch login.
- **No model, default login — strictly for `actor == "hook"`.** Drop `startstarted.go:66`'s
  `model != ""` gate, allow empty `reportedModel` in `sessionplacement.go:96-98` ONLY when
  `actor == "hook"`, keeping empty-model early return for status lines and `!sessionUUID.MatchString(id)`
  for every actor. Rejected: removing the gate for status lines (blank status lines would revert
  working Fable/Mythos placements).
- **Allocation question before launch, single-use handover, stay-on-own-login fix, and race-safe
  detached broker** (owner decision, 2026-12-20, for detached late hook broker).
  - Create the session link on A's own login before asking; any refusal or Wait removes the link.
    Parked Fable preparation runs last. After `"Use"` (ordinary or late Fable), revalidate BOTH
    destination (account + allocation) AND chosen start account A (identity, unmarked, enabled,
    signed-in own login, required model eligibility).
  - Hand the hook the placement fingerprint with `"Use"`, and **consume the handover once** at the
    first verified binding (including when a status line repairs a missed hook). Persist later
    decisions on that session record and clear `rec.Question` (never reusing launch handover or a
    prior session's decision) whenever a live link transfers to a different session UUID on
    in-process `/resume` or `/clear` (`sessionlink.go:326-356`, `408-415`).
  - **Stay-on-own-login and stale-question gate fixes (`sessionplacement.go:148-189, 213-235`;
    `sessionask_linux.go:74-95`):**
    1. When `!explicit` and `sessionDestination` returns a stay-on-own-login deferral error
       (reserved Fable store, disabled/unverified/API-key default, all-spent Mythos own-login
       fallback), route into the own-login allocation check (resolving `rec.Target`'s account,
       identity, and allocation) **BEFORE** `if explicit || expected != "" { return err }`
       (`150-152`) so `_placement-ask` (`expected = args[2]`) and `answerSessionQuestion`
       evaluate the own-login fingerprint instead of aborting with exit 1.
    2. At line `160`, generalize `if target.dir != rec.Target && !explicit && target.allocation != ""`
       to `if !explicit && target.allocation != ""` so stay-on-own-login targets (`target.dir ==
       rec.Target`) actually enter the allocation fingerprint/question block (already-placed
       shared/Mythos targets return empty `target.allocation` at `sessionplacement.go:319` and
       `startmythos.go:240, 321`).
    3. At lines `183-185` (`} else if expected != "" { return errors.New(...) }`), when
       `expected != ""` and `target.allocation == ""` (the destination's account or allocation
       changed so it now **permits** the model), clear `rec.Question = ""` and proceed to commit
       the move normally instead of returning an error.
    4. When `target.dir == rec.Target` and the own-login fingerprint is approved
       (`prefix + ".../approved"`), **preserve `rec.Question`** (do NOT reset `rec.Question = ""`
       at `186`), clearing `rec.Question` only when the session moves off `rec.Target` or when
       family/destination changes — preventing an infinite re-prompt loop on every status line.
  - **Single-transaction detached approval (`sessionplacement.go:147-156, 213-234, 330-335`):**
    1. Preserve an open `rec.Question` claim across intervening status lines observing the same
       placement (do NOT let a status line reject an at-limit shared destination at `330-335` and
       wipe `rec.Question` at `154`).
    2. Combine detached approval persistence and the revalidated move into **ONE**
       `MoveSessionLink(..., wait=true, ...)` transaction inside `answerSessionQuestion`
       (`213-234`, replacing the two separate `wait = false` calls): under one lock acquisition,
       revalidate `rec.Question == q.claim`, recompute `sessionDestination` and allocation
       fingerprint (or discard stale question if now permitted), and commit the move (or save the
       stay-on-own-login approval / declined / unanswered result).
    3. If `.oauth_refresh.lock` contention outlasts the 9 s `cclock.RetryOAuthRefresh` budget
       (`cclock/profile.go:35-46`, `cclock.go:29`), record a defined retryable pending result
       preserving the approved fingerprint and hook authority so recovery retries the revalidated
       move on the next observation without losing hook authority (`p.leaving`) or letting a status
       line wipe it.
    4. Trigger `startedTick("")` exactly once from the committed move (including recovery of a
       retryable pending approval) when the session joined an at-limit shared login.
  Rejected: blocking the hook synchronously on the broker (risks flakelab's 45 s hook timeout),
  leaving line `160` skipping stay-on-own-login targets or lines `183-185` erroring on now-permitted
  destinations, clearing `rec.Question` on approved own-login stays, or persisting `/approved` in a
  separate transaction from the move (`213-234`).
- **The idle Opus move is made by the hook's placement with bounded preparation.** See "The idle
  Opus move, step by step". `StartSelection`, `StartSnapshot`, `StartOutcome` and `settleStart`
  become `IdleOpusMove`, `IdleOpusSnapshot`, `IdleOpusOutcome` and `settleIdleOpusMove`, dropping
  the account argument, hold, and selection fields.
  Rejected: running unbounded serial 35 s OAuth refreshes inside the 45 s timed hook (can time out
  the hook), switching before launch (violates "start switches nothing"), or letting an ordinary
  auto-switch tick handle it (Context lists the three reasons it does not).
- **Fixed refusal order (`sign in`, `enable`, `allow`, `add`).** Runs over all OAuth accounts (or
  Mythos-catalog / Fable-without-force accounts for those models). Rejected: running four full
  evaluations to discover a repairing command.
- **One answer to "is this a start account"; API-key marks ignored first; validate before write.**
  Every reader asks the same helper; the two regimes of `mythosmark.go:73-81` go. When reading a
  roster, **ignore API-key marks (`noStart` AND `startLogin`) BEFORE checking whether any true mark
  of either kind exists**, so a stray API-key `noStart: true` never suppresses legitimate OAuth
  `startLogin: true` conversion. Conversion occurs on read and persists on the next write (logging
  the inverted accounts once; no log when an OAuth `noStart: true` was already present).
  `transfer/export.go` (`65, 76, 88-106, 135`) and `cli/adapters.go` (`145-147, 172-174, 187-197`)
  build ONE read-only in-memory backfilled roster snapshot (no `WriteSequence`) and resolve ALL of
  explicit `--account` lookup (`ResolveAccountFrom` instead of `ResolveAccount`), live owner
  (`ResolveLiveSlot` on that snapshot), live owner identity (from that snapshot, NOT `AccountIdentity`'s
  unfilled `ReadSequence`), and payload rows against that ONE snapshot so live credentials are never
  missed due to an org-UUID mismatch and `sequence.json` is never rewritten. In `SetNoStart`,
  acquire `s.Lock.With(...)`, read the roster in memory (`classifiedRoster()` / `WithoutBackfill()`),
  and validate target existence, OAuth kind, and idempotency **BEFORE** any org backfill or
  `WriteSequence` (unlike `store.WithRosterLocked` at `rosterlock.go:5-11`, which backfills and
  writes first), so refused API-key, unknown-account, and no-op repeat commands leave `sequence.json`
  byte-for-byte unchanged even when another row lacks `organizationUuid`.
  Rejected: calling `WithRosterLocked` before validation (mutates the roster on refused/no-op
  commands), leaving `export.go:76` on `ResolveAccount` or `CurrentAccount` on `ReadSequence`
  (rewrites `sequence.json` or falls back to stale backup creds), or testing `noStart` across
  API-key rows (lets a stray API-key `noStart` break legacy conversion).
- **Breaking JSON payloads emit `schemaVersion: 2` on every shape** (owner decision, 2026-12-20).
  Every `list --json` shape (`reporting/list.go:39-47, 138-142`, including empty list), every
  `status --json` shape (`reporting/status.go:78-85, 141-154`, including `active: null` and
  `managed: false`), and dashboard `State` (`trayview.StateSchemaVersion = 2`, aliased by
  `web.stateSchemaVersion` at `web/state.go:34`, struct in `internal/trayview`) emit
  **`schemaVersion: 2`** when replacing `startLogin` with `noStart`
  (omitted when false in both `list --json` and dashboard rows at `web/state.go:419`) and renaming
  `ownStartLoginWarning` to `startRefusedWarning` (so an older v1 remote tray triggers its
  schema-mismatch notice instead of misreading v2 state, and the v2 remote tray requires
  `schemaVersion: 2`). Unrelated JSON commands (`codex`, `agy`,
  `config`, `auto`, `switch`, `login --list`, `cvp`) keep `jsonout.SchemaVersion = 1`.
  Rejected: keeping `schemaVersion: 1` or emitting v2 only when a warning is present; an unversioned
  break silently inverts mark meaning for older readers.
- **Standing warning `StartRefusedWarning` suppressed on empty 0-account roster.** Condition:
  `len(data.Sequence) > 0` and no start account can take a start. Renamed to `StartRefusedWarning`,
  `startRefusedWarning`, `start-refused` (dropping unused `internal/settings` import at
  `reporting/warnings.go:11`). Suppressed when `len(data.Sequence) == 0` so fresh installs show no
  false refusal banner. Rejected: warning on an empty 0-account roster or keeping the obsolete
  `ownStartLoginWarning` name.
- **Terminal menu follows the rule and hides API-key mark controls.** Guided start menu and
  `All commands…` run `start --mythos` with no picker (`MythosStart`, `forSwitch`, `"Start Mythos
  as which account?"` go), offer only eligible start accounts for `start --account`, drop `"runs
  Mythos"` from own-login sign-in empty-list messages (`menusections.go:374`, `menucommands.go:221`),
  hide the start-mark toggle in `menuaccounts.go:332-336` for `a.Kind == "api_key"` (matching line
  `327`), and restrict `menucommands.go:44-45` (`start --allow`/`--disallow`) pickers to OAuth
  accounts. Rejected: exposing mark toggles or pickers that `SetNoStart` immediately refuses.
- **The disabled-login refusal goes** (`startallocation.go:166-168`). A disabled shared login is
  no destination; the session stays on its own login. Rejected: refusing a start for an account it
  does not come up on.

## What the removal settles

- **`SessionLink.SharedMythos` stays (with `commit` fixed).** Set on own-to-default Mythos move
  (`scope == ""`), preserved after `scope` computation at `sessionlink.go:620`, setter at bind time
  (`364-366`) and dead parameter `sharedMythos bool` (`299`) go.
- **`mythosOverFableStore` goes; `overridesSessionModel` STAYS.** `mythosOverFableStore`
  (`startcmd.go:478-484`) goes with the old resume tree, while `overridesSessionModel`
  (`startstore.go:160`), `sessionFamily`'s second return, and `settingsSource.name` stay so
  `--continue` distinguishes explicit overrides from settings defaults.
- **`AddLoginResult.StartLoginHint` becomes `NoStartHint`** in `internal/lifecycle/add.go:59`
  (not in JSON, stays in `internal/lifecycle`).
- **`resumeOffLostLogin` and `resumeOffSpentLogin` go; the notices stay** (`lostLoginNotice`,
  `spentLoginNotice`, `familyName`, `mythosLoginAccount`, `firstMythosReturn`).
- **`MythosSignInHint`, `noteFableSignIn`, `FableSignInHint`, `FableRoom.Back`, `FableRoom.BackAt`
  go.** Lists/dashboard show sign-in hints; the start prints none.
- **`allocatedMythos` stays** for default-login Mythos fallback.
- **`timeSelection`, `answerWaited`, and `selection took …` go** (`startlog.go:88, 95-106`).
- **`readSharedStartException` goes after moving `R7`/`R8`/`R10`/`R11`** (`startallocation.go:118-143`)
  into start's own store gate.
- **`startHolds` stays ignored in the two auto-switch state files** (`autoswitch/state.go:129-144`).
- **A session v0.32.2 started without a link** returns at `startstarted.go:36`; `RecordSessionStart`
  goes.

## The idle Opus move, step by step

1. **Before the launch** start previews placement. When an Opus session belongs on the default
   login whose verified enabled OAuth account excludes Opus, auto-switch is on, the default login
   is idle (step 2), and an eligible account allocated Opus has known room, start prepares any
   needed near-expiry OAuth refreshes for top candidates BEFORE launch (without switching default!)
   so candidates are already fresh when the hook runs, and asks no allocation question; else the
   allocation question is asked before launch.
2. **Idle without an asker.** `DefaultLoginIdle` drops its asker check (`startidle.go:15-22`):
   default is idle when no live link points at it (`64-92`), every live process on the default
   profile is a linked session pointing elsewhere (`39-63`), and no IDE uses it (`27-30`).
3. **One shared hook deadline & lock-safe boundary (`expected == ""` guard).** `startStarted`
   creates ONE shared deadline well inside flakelab's 45 s hook limit and threads it across bind,
   locks, `IdleOpusMove`, placement, and any spent-quota follow-up (`startedTick("")`). Inside
   `MoveSessionLink`'s callback (`decide`, holding `.lock` and `.default_models.lock`),
   `IdleOpusMove` MUST NOT run directly (it takes `autoswitch_state.lock` then non-reentrant `.lock`,
   risking deadlock). Instead, ONLY when **`actor == "hook" && expected == "" && !idleOpusTried`**,
   model is Opus, destination is default on a verified enabled OAuth account excluding Opus,
   auto-switch is on, default is idle by step 2, and no handed-on fingerprint matched, `decide`
   returns a proposed idle-Opus move signal without mutating `rec` or starting the broker. Gating on
   `expected == ""` ensures detached `_placement-ask` (`sessionask_linux.go:79`) and
   `answerSessionQuestion` (`sessionplacement.go:233`) NEVER return the proposed-move signal and
   exit 1 silently if default becomes idle again after a failed hook attempt.
4. **Guarded atomic write boundary & bounded preparation inside the shared deadline.**
   `MoveSessionLink` releases `.default_models.lock` and `.lock`. Outside those locks,
   `placeStartedSession` calls `autoswitch.IdleOpusMove` with the remaining shared hook deadline:
   - Prefer already-fresh local candidates (`!nearExpiry` in `freshen.go:39-44`, zero network I/O)
     and skip network identity prefetch (`switching/perform.go:70-75`, passing local provenance) so
     local switches finish immediately. Only start a near-expiry refresh if sufficient shared
     deadline remains, and NEVER cancel an already-sent refresh HTTP request (`oauth/client.go:88-105`,
     which risks losing the rotated refresh token).
   - In `settleIdleOpusMove` under `autoswitch_state.lock`, switch through a **guarded switch
     boundary** following `internal/switching/withdraw.go:67` (`performSwitchWhen(..., guard)` under
     `withTripleLock`, acquiring `.default_models.lock` after `.lock` in canonical lock order) —
     NOT unguarded `SwitchTo` (`perform.go:30-34, 82-94`). Inside that atomic write boundary,
     recheck: (a) default login is STILL idle by step 2 (blocking any concurrent `use default` or
     hook join after the last snapshot!), (b) the caller's session link binding is still awaiting
     placement on its source login, and (c) BOTH current default account identity and target
     account identity still match the snapshot.
   - If no ready candidate completes within the remaining shared deadline or the atomic guard / lock
     contention declines the switch, return failed without mutating default.
5. **Re-entry & bounded spent-quota follow-up.** `placeStartedSession` calls
   `evaluateSessionPlacement` once more with `idleOpusTried = true` under the same shared deadline.
   On a succeeded switch, default now holds Opus and the session moves there; on failure, the
   exclusion triggers detached `_placement-ask` and leaves the session on its own login until
   answered. When a hook move joins an at-limit shared login, `startedTick("")` (`startstarted.go:97-131`,
   `auto.go:353-370`, `tick.go:307`) obeys the same shared hook deadline and avoids unbounded
   synchronous `onceTicks` candidate refreshes inside the timed hook (never canceling an already-sent
   rotation).
6. Only the hook's placement makes this move; status lines and `tycswap use` never do.

## The parked or recovered Fable store, step by step

1. **Order before launch.** Pick start account A -> create session link on A's own login -> finish
   any ordinary allocation question and post-wait revalidation (including repeating the effective
   settings-auth check; for Fable while parked/recovered, the own-login allocation question waits
   for step 5 because a prepared store needs none) -> prepare the store as the **last step before
   exec**. Refusal before preparation removes the link and leaves the store untouched; unpreparable
   store refuses no start (step 5).
2. **Atomic preparation and rollback under one `f.WithFableLocks(...)` span.** Inside
   `PrepareRecoveredFableStart` (keeping `autoswitch.HandSwitch` outer serialization):
   - Check whether ANY refill candidate exists BEFORE withdrawing an idle unservable recovered
     login (`fableparking.go:151-177`; no mark filter, no `--account` param). If none exists,
     return immediately without touching any file.
   - Perform idle-unservable withdrawal (if needed), replacement (`WriteActiveAccount` +
     `RecordFableLive`), `PinFableReader`, and `SetFableAllocationParked(false)` under ONE
     `f.WithFableLocks(...)` span, capturing prior live credential, backup, live-lineage, parking
     flag, and `recovered-readers.json` before mutating.
   - Stage replacement and roll back under the SAME `f.WithFableLocks(...)` span on any error:
     failure after withdrawal or after `WriteActiveAccount`/`RecordFableLive` or at
     `PinFableReader`/`SetFableAllocationParked(false)` unpins `os.Getpid()` (if pinned, deleting
     `recovered-readers.json` if empty), clears any newly written live credential
     (`Creds.ClearActive`) AND calls `f.ForgetFableLive()` (`switching/fable.go:118`, `206-210`),
     and restores prior occupied credential/lineage/parking/readers if an idle login was withdrawn
     (or returns an initially empty store to parked and empty).
   - Release ALL locks BEFORE step 5 asks any late allocation question.
   - On failed pre-exec `startExec` (`X4`) after preparation succeeded, unpin the launcher's own
     `os.Getpid()` under `f.WithFableLocks` (deleting `recovered-readers.json` if empty) alongside
     removing the link. (`next.Claim` applies only to Mythos — `store/nextstart.go:47-53` — never
     Fable.)
3. **Launch-bound admission during BOTH destination selection and commit, `link.PID` release, and
   in-process takeover off reserved Fable.** Hand the prepared identity to the child
   (`recoveredFableEnv`). Bind admission strictly to the actual launch and its **first verified
   session** (tracked via a launch-admission state on the link, NOT trusting PID + env forever):
   - **Destination selection (`sessionplacement.go:272-295`)**: because the process launched on A
     (`source != paths.FableStoreDir(root)`) and its own live `link.PID` pin makes `readers.InUse()`
     true, resolve this specific launch's unconsumed admission (`link.PID` + `link.ProcStart` +
     verified first session + `!parked` + `slices.Contains(readers.PIDs, link.PID)` +
     `readers.Identity == admittedDigest`) DURING `sessionDestination` so this admitted launch
     selects `paths.FableStoreDir(root)` while any unrelated reader (including one with inherited
     env) is still refused as reserved.
   - **Commit revalidation (`sessionlink.go:648-671`)**: when entering `scope == "fable"`, `commit`
     STILL acquires `f.WithFableLocks(...)` via lent `log.view` (skipping ONLY
     `f.ReleaseIdleFableReaders()` for this admitted first session), rechecks `!parked`, live
     `link.PID`/`link.ProcStart`, `recovered-readers.json` containing `link.PID` and matching
     `readers.Identity`, and verified live owner, then saves `next.Binding = "fable/" +
     readers.Identity`, marks launch Fable admission consumed, and renames the symlink inside
     `f.WithFableLocks(...)`.
   - **Unused reader release (`link.PID`, NOT `os.Getpid()`)**: because the launcher replaced itself
     with Claude Code via `syscall.Exec` (`launch/exec_posix.go:15-17`), the hook or status command
     runs in a child subprocess with a different `os.Getpid()`. When the first verified session is
     confirmed placed elsewhere (e.g., hook reports a non-Fable model), release **`link.PID`**
     (verified against `link.ProcStart` and `readers.Identity`) under `f.WithFableLocks(...)` —
     using lent `log.view` if called inside `commit` — keeping any other live PIDs and **deleting
     `recovered-readers.json`** (`os.Remove`) when `PIDs` becomes empty (`store/fablereaders.go:50`
     rejects `len(PIDs) == 0` as corrupt). Keep `os.Getpid()` cleanup strictly for pre-exec `X4`.
   - **In-process takeover off reserved Fable (`sessionplacement.go:99-108, 273, 319-321`;
     `sessionrepair.go:49-69, 83`; `sessionlink.go:300-311, 326-357, 364-381`)**: when an admitted
     process whose symlink already points at `paths.FableStoreDir(root)` switches in-process to a
     different session UUID via `/resume` or status-line repair after `/clear`, preserve the old
     session's `"fable/<digest>"` resume identity (`withoutLink`), NEVER attach `recoveredFableEnv`
     to the new UUID (`observe.go:115-125`, `sessionplacement.go:99-108`, `sessionrepair.go:49-69,
     83`), and do NOT skip the reservation check at `sessionplacement.go:273, 319-321` merely
     because `source == paths.FableStoreDir(root)`. Instead, when the Fable store is parked or
     reserved and the new UUID holds no Fable admission, move the new session's symlink OFF the
     reserved Fable login onto a verified outside login (its model's non-reserved destination, or a
     verified start account's own login — releasing `link.PID` from `recovered-readers.json` if
     still pinned, deleting the file if empty while keeping any other live reader's PID). Document
     the `/clear` hook-no-op boundary (`startstarted.go:39-41`): `clear` stays a hook no-op, so
     takeover and movement off reserved Fable occur on the first status line once the native
     session registry reports the new UUID (and similarly after any brief interval before the
     registry catches up on `/resume`).
4. **Later resume.** Start reads `fable/<digest>` (`startparking.go:18-29`), prepares the store for
   that identity, and steps 2–3 repeat. A resume without that binding, a `--continue` (no session
   ID before launch), or an unpreparable identity goes to step 5 (preserving any recorded
   `"fable/<B>"` identity across a wait on A without granting admission to B).
5. **Where the store is not prepared.** Start launches on A's own login with no reader registered
   and no identity in child env, printing the reason (except bare `--continue` with no known Fable
   model, which prints no pre-launch Fable warning and logs `"the Fable login is reserved"` at the
   hook). Where A's allocation excludes Fable, ask the late allocation question now (locks already
   released). `"Wait"` or no answer removes the link and exits 1 with store files byte-for-byte
   unchanged. After `"Use"`, recheck ALL THREE of: (a) effective settings-auth / provider-env
   overrides (step 4 of start pipeline), (b) start account A (identity, unmarked, enabled, signed-in
   own login, Fable eligibility), AND (c) the destination (store still unpreparable and A's
   allocation unchanged), refusing with link removed if any changed.
6. **Waiting on own login.** Placement reports the Fable login is reserved
   (`sessionplacement.go:272-295`), routes through the stay-on-own-login allocation check (before
   `expected != ""` errors out, with line `160` generalized and preserving `rec.Question` on
   approved own-login stays), and moves the session into the Fable store on the first status line
   once the store is unparked and idle.
7. **Resumed with another model.** Nothing is prepared; hook binding drops the recovered binding
   (`sessionlink.go:304-311, 380, 624-629`).

## Start paths

One line per row of the v0.32.2 start map. "Rule" means: process comes up on a start account's own
login and placement decides afterwards. "Mythos rule": catalog offers Mythos (no force). "Fable
rule": `FableEntitlement` (`FableByCatalog` or `FableByPlan`, no force).

| Rows | Verdict | Under this change |
|---|---|---|
| P1, P3, P5 | stay | |
| P2 | changes | the help text says the rule |
| P4 | changes | `--allow`, `--disallow`, `--list` act on `noStart`; `--started` and `--check` change with hook/placement; `--next` stays |
| P6 | goes | no start on native Windows |
| N1 | changes | read only when no caller override applies (`startcmd.go:221-227`); makes the session Mythos, under the rule |
| N2 | goes | with macOS; `--mythos` takes no command (P3) |
| N3 | changes | env-var caller/provider overrides keep exact refusal (`TestStartRowsThatStay`); active managed endpoint in effective Claude settings uses unified OAuth-switch/`claude` refusal, respecting `--settings`/`--setting-sources` |
| N5 | stay | |
| N4 | goes | start chooses no Mythos login |
| O1, O2, O3 | changes | non-empty override env vars and `--bare` before `--` stay unchanged (bare start skips `next-start.json`; O3 rewrites nested link for `native`); empty override env vars and `--bare` after `--` no longer bypass placement; effective settings-auth / provider-env refusal runs after store/roster gate and `!native` and repeats after waits |
| R1, R2, R8 | stay | requirement "A start that cannot read the account store…" |
| R3 | changes | notice printed only where launched (no roster file); with a roster file R10's single line stands alone |
| R4, R6 | change | refused with R7's single line where a roster file exists (or launched on caller's login without a roster file) |
| R5 | goes | start chooses no store |
| R7, R10, R11 | change | keep refusal line and exit 1 without preceding `"; launching/continuing on the current login."` line |
| R9 | changes | launched only where store cannot be read; readable store without roster is refused |
| R12 | changes | unreadable `settings.json` stops no start or placement: model list + roster order decide; placement uses `settings.Default()` |
| L1 | changes | resume comes up by the rule and is placed by its record at the hook |
| L2 | goes | resume is placed by its model |
| L3 | changes | damaged record: new link, placed as new, notice; unreadable records file: refused |
| L4 | changes | inner start is placed by the rule with its own link |
| M1 | changes | damaged/invalid record counts as unavailable login; unreadable records file is refused |
| M2 | changes | Fable resume prepared before launch and entered after (K7); resumed with another model placed by that model (K2) |
| M3, M4, M5, M6, M7, M8, M17, M18 | go | no Mythos start tree; placed start has signed-in own login and link |
| M9 | changes | refused by `--account` rule (eligibility before enable/sign-in; marked N refused without suggesting a shared-login switch) |
| M10, M22, M23 | change | placed as new session of its model; notice stays |
| M11 | goes | `--account` names launch login only |
| M12, M13 | change | refused by Mythos rule; names next command or force-only account |
| M14, M15, M16 | change | the rule and Mythos rule for every start; placement chooses at hook |
| M19, M20, M21 | change | `--account` rule: N's own login if N passes Mythos rule, else refused; no return to N |
| M24 | changes | launched by the rule; hook moves session to default login with `SharedMythos` preserved |
| M25 | changes | launched by the rule; stays on own login at limit with one no-quota line |
| M26 | changes | asked for placement's destination |
| K1, K3 | change | nothing to prepare; the rule |
| K2 | changes | launched by the rule and placed by resumed model; record drops recovered binding |
| K4 | changes | refused as X2, after the store and roster gate |
| K5, K9, K10 | change | launched on own login with reason (or silent hook log on bare `--continue`); nothing prepared; refill reads no mark |
| K6, K7, K8 | change | prepared atomically as last step under `WithFableLocks`, launched on own login, entered after start; refill reads no mark and `--account` names no refill account |
| K11 | changes | unknown `--account` refused by `--account` rule; store errors launch with notice |
| D1, D2, D3, D4, D5, D6, D9 | go | start chooses no Fable login; room rule stays in placement |
| D7, D8, D11 | change | the rule |
| D10 | changes | hook's placement makes the bounded idle Opus move |
| D12, D13, D14, D15, D16, D20, D21, D22 | go | no selection, no hold, no "continuing with the current login" |
| D17 | goes | `--account` switches no default login |
| D18, D19 | change | refused by `--account` rule |
| D23, D24, D25, D26 | go | start comes up on no shared login |
| D27 | changes | asked for placement's destination; post-wait revalidation checks both destination and A |
| X1 | changes | link points at own login |
| X2 | changes | refused before launch (after store/roster gate) |
| X3 | changes | child gets family (with override vs settings-default distinction), single-use fingerprint answer, and (for prepared Fable) launch-bound identity; no hold, no return |
| X4 | changes | unpins any Fable reader registered for this launch, removes link, restores `next-start` (Mythos); unchanged for caller overrides |
| W1, W3 | go | start reads no owner of a shared login |
| W2, W4 | change | read by placement and start's preview |
| W5 | stays | |
| H1, H2, H7, H9, H14, H15, H16, H17, H20, H21, H22 | stay | |
| H3 | changes | no return login (X3); linkless previous `rec.Family` and Mythos/Fable `Binding`/`Store` resolved once from locked `records[id]` and returned to placement/logging; physical target, resume identity, and admission separated (`withoutLink` preserves pending `ResumeMythos` and wait preserves `fable/<B>`); both damaged record forms (`rec.bad` and invalid `rec.Link`) replaced when dead |
| H4 | changes | launch login (`!Placed`) counts as no placement at hook and missed-hook status repair |
| H5 | changes | empty model places on default strictly for `actor == "hook"` when no recorded family exists; status lines keep empty-model skip and every actor keeps UUID validation |
| H6 | changes | no hold; bounded follow-up tick (`startedTick("")`) follows at-limit join within shared hook deadline (including once on committed detached broker move or recovery) |
| H8 | goes | no return login |
| H10 | changes | holds for already-placed Mythos sessions (`Placed == true`); first placement (`!Placed`) uses H11, and `MythosFallback` recovers via H11 on later status lines with auto-switch on or off (cleared on every successful move including `mythostick.go:164-199`) |
| H11 | changes | at first placement (`!Placed`, hook or missed-hook status repair) also from own login (explicit `use` and valid `ResumeMythos` precede fresh ranking; permitted alternative beats excluded selection outside manual hold); unchanged target persists `Placed: true` and seeds `mythos/selected`; default fallback preserves `SharedMythos` |
| H12 | changes | launch-bound admitted Fable session resolves admission at `sessionplacement.go:272-295` AND revalidates under `WithFableLocks` (lent `log.view`) at `sessionlink.go:648-671`; releases `link.PID` (deleting `recovered-readers.json` if empty) when placed elsewhere; in-process takeover moves new UUID off reserved Fable preserving old resume identity; waiting sessions apply stay-on-own-login allocation |
| H13 | goes | placement reads no mark |
| H18 | changes | blocks ONLY moves whose resolved destination is an API-key default login (hook, status, unknown-model default, fallbacks, `tycswap use default` including already-default, dashboard `moveChoices` preview), keeping valid moves to Fable/Mythos |
| H19 | changes | single-use handover consumed at first verified binding (cleared on UUID takeover); line `160` generalized for stay-on-own-login and lines `183-185` clear stale question when destination now permits model; open claim preserved across status lines; single-transaction `answerSessionQuestion` (`wait=true`) with retryable pending result + single `startedTick` on commit/recovery; never triggers idle Opus |
| H23 | changes | recorded refill candidate reads no mark |

## What goes

Checked on `2a1a412`. Group 6 of `tasks.md` verifies every removal by grep and `deadcode`.

**Files.** `internal/autoswitch/starthold.go`, `internal/cli/startownlogin.go`,
`internal/cli/startopus.go` (329 lines).

**Symbols and imports, by file.**

| File | Goes |
|---|---|
| `cli/startcmd.go` | `startSelect`, `startSelectMythos`, `startSelectFable`, `startHoldEnv`, `startReturnEnv`, `startReturn`, parameter `selectedDir` of `startCommandFor`/`runStart`, the three start trees (`285-377`), `296-301`, `390-392`, `mythosOverFableStore`, `hasSessionLinkAccounts`, `startSharedLogin`, `releaseUnlaunchedHold`, `selectStartLoginFor`, `anyMythosMark`, `withStartHold`, `selectFableStartLogin`, `defaultIsStartLoginWithRoom`, `noFableStartLogin`, `fableStartsOnDefault`, `observeFableStartsOnDefault`, `reportStartSelection`, `readStartSnapshot`, `readStartSnapshotFor`, `observeFableStartSnapshot`, `readFableStartSnapshot`; unused `internal/filelock` import (`20`); stale `"repair it before selecting a start login"` strings (`987`, `991`) |
| `cli/startmythos.go` | `selectMythosStart`, `locateMythosLogin`, `locateStartMythos`, `mythosWithoutLogins`, `mythosOnDefaultLogin`, `defaultLoginMythosTarget`, `spentMythosStart`, `resumeOffSpentLogin`, `resumeOffLostLogin`, `startLoginInstead`, `accountStartLogin`, `namedMythosLogin`; `mythosPlacement` fields `notice`, `seed`, `onDefault`, `moveTo`, `fresh`, `named`, `ret`; `mythosLoginRequest` fields `account`, `start`, `startLogins` |
| `cli/startallocation.go` | `sharedStartException`, `preferFableAllocations`, `confirmSharedStart`, `readSharedStartException` |
| `cli/startstore.go` | `startEnvironment`, `startStoreEnvironment`, `isFableStoreEntry`, `withoutFableStore` (keeping `overridesSessionModel`, `sessionFamily`'s second return, and `settingsSource.name`) |
| `cli/startparking.go`, `lifecycle/fableparking.go` | parameters `account`, `native` and checks `47-52`, refusals `33-35`, `53-55` in `startparking.go`; parameter `account` of `PrepareRecoveredFableStart`/`recoveredCandidate` and mark filter `fableparking.go:239-241` |
| `lifecycle/storelogin.go` | `errMythosNotServed` and `!s.MythosFor(data, num)` at `149`, `266-267` (keeping `store.DisabledFrom(data, num)` refusal) |
| `cli/startstarted.go`, `cli/startlog.go` | hold variable/token/release/wait, unlinked branches (`36`, `51-54`, `78-82`), model gate (`66`); phase `"holds"` (`startlog.go:124`, `161-163`), `timeSelection`, `answerWaited`, selection time (`88`, `95-106`) |
| `cli/placementinputs.go`, `cli/sessionplacement.go`, `cli/startcheck.go`, `cli/fableplacement.go` | `named`, `fableStart`, `fableStartAnswer`, `startsOnDefault`; empty-model skip for `actor == "hook"` only; return login (`103`, `115`, `249-253`); start-login Fable refusal (`297-314`, `startcheck.go:73-79`); `noteFableSignIn` and room rule's `notice`/`hinted` |
| `cli/menusections.go`, `cli/menuaccounts.go`, `cli/menucommands.go`, `cli/menumythos.go` | Mythos start picker (`menusections.go:245-268`), `expectedDir`, `MythosStart` (`menucommands.go:93`, `180`), `forSwitch` and `"Start Mythos as which account?"` (`menumythos.go:17-45`), `"runs Mythos"` gates/texts (`menuaccounts.go:298`, `menusections.go:373-374`, `menucommands.go:213`, `221`), start-mark toggle on API-key accounts (`menuaccounts.go:332-336`) and unfiltered mark picker (`menucommands.go:44-45`) |
| `internal/autoswitch` | `holdToken`, `WithStartHoldToken`, `StartOutcome.Hold`, `CurrentDisabled`, `CurrentMarked`, `Marked`, `FableAllocationExceptions`, account arg, `recordStartHold`, `startHoldWanted`, `StartKeepsLogin`, `startNoop`, old names `StartSelection`/`StartSnapshot`/`StartOutcome`/`settleStart`, `state.go:217-219` |
| `internal/store` | `StartLoginFrom`, `IsStartLogin`, `StartLoginNumbers`, `MythosStartLogin`, `OwnStartLogin`, `OwnStartLogins`, `holdsMythosLoginDir`, hold check + `autoswitch` import at `fablereaders.go:97-100`, `ownertest.Options.StartLogins` |
| `internal/lifecycle`, `internal/core` | `SetStartLogin`, hold checks at `withdraw.go:139-147`, `AddLoginResult.StartLoginHint` (`add.go:59`, `282-286`), `"startLogin"` in `startlogin.go:54` |
| `internal/reporting` | `OwnStartLoginHint`, `OwnStartLoginWarning`, `Snapshot.OwnStartLoginWarning`, `AccountSnapshot.StartLogin`, `FableSignInHint`, `FableRoom.Back`/`BackAt`, `MythosSignInHint`, `RecordSessionStart`, `BindSessionLinkReturning`, `returnMythos`, `validDigest`, `SessionLinkRecovery.ReturnMythos`, dead parameter `sharedMythos bool` of `bindSessionLink` (`sessionlink.go:299`), unused `internal/settings` import (`warnings.go:11`), `CreateSessionLink` mythos seeding (`173-178`), `DefaultLoginIdle` asker (`startidle.go:15-22`), exported `PolicyResult.IndependentSessions` (retaining local `occupied` Mythos-scope accumulation in `defaultmodels.go:426-427, 507-545` for `mythosBusy` / `ReservedRank`) |
| `internal/jsonout`, `internal/web`, `internal/trayview`, `internal/transfer`, `internal/providers` | `startLogin` in row opts and JSON (`jsonout.go:223`, `270-272`; `web/state.go:419`); `import.go:664`; `ownStartLoginWarning` in `providers.go:189` and `trayview.State` / `web/state.go:63-64`, `184` |

**Tests, texts, env, fields, UI, and docs.** Obsolete test files (listed with replacements in
`tasks.md` Groups 2, 3, 5, and 6; surviving helpers move first to `internal/cli/starthelpers_linux_test.go`,
and every new Linux-only test file in `internal/cli` carries `_linux_test.go` or `//go:build linux`
so `GOOS=windows go vet ./...` passes). Obsolete start/hold/hint lines (including `fabletick.go:275`
and `startcmd.go:987, 991`), env vars `TYCSWAP_START_HOLD`/`TYCSWAP_START_RETURN`, roster/state/JSON
keys `startLogin`/`startHolds`/`ownStartLoginWarning`, dashboard element `own-start-login` and
"start login" chip/tags, and docs (`README.md:72-101`, `docs/reference.md:24`).

## What stays although it looks removable

| What | What still reaches it |
|---|---|
| `autoswitch/start.go`: bounded transaction (renamed `IdleOpusMove`), `StartLoginHasRoom`, `rankStartTargets`, `orderStartTargets`, `earlierOpusTarget`, `opusQuota`, `bindingWindowReset`, `StartTargets`, `InitialPlacementTargets`, `KnownRoomTargets`, `NotKnownAtALimit` | idle Opus move at hook; own-login room; engine/Fable ticks (`tick.go:160`, `fabletick.go:279`); withdrawal (`withdraw.go:187-191`); Mythos ranking (`startmythos.go:308-323`) |
| `overridesSessionModel`, second return of `sessionFamily`/`startSessionFamily`, `settingsSources`/`flagValue`/`settingsSource.name` (`startstore.go:126-218`) | distinguishing explicit model overrides from settings defaults on non-UUID resumes (`--continue` / bare `--resume`) and shared `--settings`/`--setting-sources` loading for model and auth checks |
| `independentAuthOverride` / `independentProviderOverride` (`startmythos.go:755-809`) | effective settings-auth and provider-env refusal on every placed start (extended with `--settings`/`--setting-sources`) |
| `store.FableEntitlement` (`store/fablemark.go:39-41`, `store/oneread.go:152-159`) | unknown-catalog Fable start eligibility via stored login `subscriptionType` (excluding `FableByForced`) |
| `switching.performSwitchWhen` pattern (`switching/withdraw.go:67`) | atomic guarded switch boundary for `IdleOpusMove` |
| `PolicyResult.StartRank`, local `occupied` Mythos-scope accumulation (`defaultmodels.go:426-427, 507-545`), `DefaultLoginIdle`, `BindSessionLink` | Opus policy `mythosBusy`/`ReservedRank`; idle Opus move at hook; hook binding (`BindSessionLink` becomes live once `BindSessionLinkReturning` goes) |
| `SessionLink.ResumeMythos`, `SessionLink.SharedMythos`, `SeedMythosSelection` | recorded Mythos resume (including linkless records); default-login Mythos demand; persisted first Mythos placement (`SessionLink.Placed`) and moves |
| `HasMythosLogins`, `MythosLoginReady` | ready Mythos logins for dashboard, tray, `switch --store mythos`, and Mythos ranking |
| `startFableStore`, `withFableStore`, `freshNativeLaunch` | unlinked status line (`startcheck.go:47`), placement, child env, menu, resume checks |
| `fableSessionOnDefault`, `fableRoomRule`, `ReadFableRoom`, `FableSignInNeeded`, `FableRoomHint` | placement room rule, `start --check`, lists |
| `startOverride`, `startStoreProblem`, `loadStartSettings`, `startNotice` | caller overrides, `R1`/`R2` notices, start room-ranking skip on unreadable `settings.json` |
| `spentLoginNotice`, `lostLoginNotice`, `familyName`, `mythosLoginAccount`, `firstMythosReturn` | resume unavailability and all-spent Mythos notices |
| `confirmStartAllocation`, `askPlacement`, `modelLimitWindows`, `allocatedMythos`, `startedTick` | pre-launch allocation question, placement, at-limit join follow-up |
| `startCheck`, `menuMythosReady`, `menuMythosAccount` (without `forSwitch`), `ResolveLiveSlot`, `LookupSessionLink`, `start --allow`/`--disallow`/`--list` | unlinked status line, Mythos switch picker, lists/engine/placement, mark management |

## Risks / Trade-offs

- Claude Code keeping its start login's model list after a hook move → already supported by five
  long sessions (3–5 Dec, 57 min–13 h on a restricted Mythos login then `/model fable`); S1 in
  `tasks.md` re-verifies only if Claude Code's behavior changes.
- Every start moves once at its hook → S2 verifies Remote Control reconnect; hook wait is logged.
- Detached late allocation question (rare race where model or destination changes after launch) →
  avoids flakelab's 45 s hook timeout, at the cost that Claude Code can send requests on the launch
  own login while waiting even if that own login's allocation excludes the model.
- Bare `--continue` / `--resume` picker without a session ID or explicit `--model` → `start` cannot
  read the resumed session's record before exec; preferring a start account that offers both Mythos
  and Fable covers both whenever one exists, but on a roster with only single-model start accounts
  an unresolved `--continue` cannot guarantee Mythos/Fable availability ahead of exec unless
  `--model` or `--resume ID` is passed.
- Switching default to an API-key profile while an OAuth session is already running → blocking
  default-bound link moves keeps the session's current target (`rec.Target`), while existing
  restart/endpoint guidance (`switching/authmode.go:16-23, 101-117`) still applies (plain keys take
  effect on restart; a trusted workspace adopts a managed endpoint from `~/.claude/settings.json`
  immediately and retains it until restart after revert).
- In-process `/clear` on a reserved recovered Fable store → `startstarted.go:39-41` keeps `clear`
  as a hook no-op, so takeover and movement off the reserved Fable login occur on the first status
  line once the native session registry reports the new UUID rather than at the instant of `/clear`.
- Session whose hook never runs draws on its start account's own login until its first status line →
  `!rec.Placed` causes the first status line to apply first placement; `README.md` names the hook
  and `start --check` reports the mismatch.
- Unmarked roster after upgrade allows every enabled signed-in OAuth account to start → Migration
  Plan sets OAuth-only allow marks on v0.32.2 before upgrading (or runs `--disallow` right after).
- Fable session that cannot use a parked/recovered store draws on its start account until another
  Fable start refills or a manual Fable switch frees the store → start line and status line say so.
- Account with unknown model catalog takes a Fable start by plan until `add`/side-round/`cvp --check`
  fetches its catalog.
- `tycswap start -- other-command` is refused where it previously ran on a shared login → named in
  CHANGELOG.
- Mixed v1/v2 tray and dashboard pairs → `schemaVersion: 2` signals the breaking rename; an old
  v0.32 tray beside a v2 dashboard (or a v2 tray beside a v1 dashboard) shows no mark without
  crashing until both update (flakelab updates both together).

## Migration Plan

1. `drop-macos`, then `reduce-windows-build-to-tray`, then this change.
2. **Pre-upgrade (boxes restricting which accounts may start):** compute the desired allow set from
   **OAuth accounts only** (v0.32.2 accepted `start --allow` on API-key accounts, which this change
   ignores). Reconcile on v0.32.2 before upgrading — adding desired OAuth allows (`tycswap start
   --allow ID`) and removing stale ones (`tycswap start --disallow ID`, never disallowing API-key
   accounts) — only when the desired OAuth allow set is nonempty so conversion inverts onto the
   other OAuth accounts on first read without a gap. If every OAuth account must be marked (empty
   allow set), or on a roster without start marks / after importing a v0.32 export, run
   `tycswap start --disallow ID` immediately after updating, before the first managed start. Verify
   with `tycswap start --list`.
3. **Cross-box migration and import merge safety:** when moving or importing accounts onto a box
   that already has local start restrictions, compute effective OAuth eligibility separately on each
   side before import (by identity: email + org UUID, never slot number). Apply source marks to
   newly added OAuth identities, preserve existing local mark decisions on collisions (avoiding
   blindly overwriting destination marks, which could reopen a locally barred login or disable
   unrelated Linux accounts; note that `--force` applying incoming `noStart: true` over an unmarked
   local OAuth row is proposed behavior), and encode the merged result for the destination version.
   Reconcile model allocations and forces separately as well, since v0.32 exports omit them
   (`transfer/export.go:32-46`).
4. **What stays on the box:** legacy `startLogin` keys remain in `sequence.json` until the next
   roster write (read converted in memory, counting only OAuth entries); `startHolds` stays ignored
   in both `autoswitch_state.json` files; any selected Mythos login stays until a placement or
   manual switch changes it; inherited `TYCSWAP_START_HOLD`/`TYCSWAP_START_RETURN` are ignored; an
   unlinked v0.32.2 session keeps its login until exit.
5. **Rollback and re-upgrade reconciliation:** before downgrading to v0.32.2, capture the **current**
   allowed OAuth identities (every OAuth account without `noStart: true` in `tycswap list --json`) —
   conversion logs miss fresh rosters and later `--allow`/`--disallow` edits. Note that v0.32.2's
   `startLogin` format **cannot express "no OAuth account allowed"** (clearing the last `startLogin`
   opens the whole roster!), so if zero OAuth accounts are allowed, keep managed starts stopped or
   apply a forward fix rather than rolling back to zero allows. After downgrading with a nonempty
   allow set, re-apply `tycswap start --allow ID` by identity on v0.32.2 for each captured OAuth
   account. **Warning before re-upgrading later:** v0.32.2's `start --allow`/`--disallow` edits ONLY
   `startLogin` (`internal/lifecycle/startlogin.go:5-40`), leaving any earlier `noStart: true` keys
   in `sequence.json` untouched; on re-upgrade, a surviving `noStart: true` suppresses a newer v0.32
   `startLogin` set. Therefore, capture effective OAuth eligibility again right before re-upgrading
   and reconcile **both directions** (`tycswap start --allow` and `tycswap start --disallow`) with
   the new commands before managed starts resume.
