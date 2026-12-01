// The tick algorithm: poll → decide → freshen → switch.
//
// Implements spec 05§6 (_tick_inner step by step), 05§7 (idle-hold + unhealthy
// counting), 05§10 (candidate selection + the hysteresis rule), 05§12 (perform),
// 05§18 (_check_model_names). tick() wraps _tick_inner and never panics out: a
// returned error → transient ErrorEvent + ERROR; a recovered panic → the same
// (DESIGN §2.18).

package autoswitch

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/usage"
)

// tickResult is one tick's outcome plus what it tells the loop about the next
// wait. A tick keeps no decision state on the engine: the state file is its
// only memory.
type tickResult struct {
	Outcome    TickOutcome
	SleepUntil *float64
	WaitLong   bool
	IdleSlow   bool
}

// Tick evaluates once: poll usage, maybe switch. It never panics out.
func (e *Engine) Tick() TickOutcome { return e.tick().Outcome }

// tick never panics out — a returned domain error or a recovered panic becomes
// a transient ErrorEvent and the ERROR outcome (05§6).
func (e *Engine) tick() (result tickResult) {
	defer func() {
		if r := recover(); r != nil {
			e.emit(ErrorEvent{Ts: e.nowISO(), Message: fmt.Sprintf("%v", r), Transient: true})
			result = tickResult{Outcome: Error}
		}
	}()
	r, err := e.tickInner()
	if err != nil {
		e.emit(ErrorEvent{Ts: e.nowISO(), Message: err.Error(), Transient: true})
		return tickResult{Outcome: Error}
	}
	return r
}

// DisabledDetail is the detail of the no-switch "disabled" event a tick
// emits while auto-switch is off; `auto --observe` says the same.
const DisabledDetail = "auto-switch is off; tycswap auto on turns it on"

func (e *Engine) tickInner() (result tickResult, err error) {
	// The on/off comes before anything the tick could touch: off, it asks
	// the switcher nothing and reads or writes no state (DESIGN A83).
	if e.enabled != nil && !e.enabled() {
		if !e.dryRun {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "disabled", Detail: DisabledDetail})
			return tickResult{Outcome: NoAction}, nil
		}
		e.emit(ConfigWarningEvent{Ts: e.nowISO(), Message: "auto-switch is off; this dry run shows what it would do"})
	}
	s := e.currentSettings()
	endReads := e.beginReads()
	defer endReads()

	state := e.readState()
	if !e.dryRun {
		// Dry-run never mutates state, so recovered quarantines release only on
		// real ticks.
		state, err = e.releaseRecoveredQuarantines(state)
		if err != nil {
			return tickResult{}, err
		}
	}
	quarantined := quarantinedSet(state)

	current := e.sw.CurrentAccountNumber()
	if current == nil {
		e.emit(PollEvent{Ts: e.nowISO(), Active: nil, Headroom: map[string]*float64{}, Threshold: s.SevenDayThreshold, Unservable: e.unservable})
		if e.sw.HasLiveLogin() {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "unmanaged-active-account", Detail: "run 'tycswap --add-account' to include it in rotation"})
		} else {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "no-active-account", Detail: "log in and run 'tycswap --add-account' first"})
		}
		return tickResult{Outcome: NoAction}, nil
	}
	cur := *current
	source := e.slotIdentity(cur)
	currentEmail := source.email
	activeRef := refOf(cur, currentEmail)
	e.noteLiveLogin(cur)
	if !e.dryRun {
		if sw, ok := e.sw.(interface{ PrepareRotationCandidates() }); ok {
			sw.PrepareRotationCandidates()
		}
	}

	// An expired hold keeps its stamp but polls candidates: failover needs them.
	idleHold := holdLive(activeMemoryOf(state, cur).IdleHoldSince, e.nowSeconds())
	entries, usageMap, headroom := e.collectScheduledUsage(cur, quarantined, pollThreshold(s, e.models), idleHold)
	// axis names the window class that made the tick move, so the log, the
	// qualification gate and the hysteresis all talk about the same resource
	// (DESIGN A34). held collects targets an ownership hold refused.
	axis := usage.ClassWeek
	var trigger, drain string
	held := map[string]bool{}
	defer func() {
		if err == nil && result.Outcome != Error {
			e.noteBlockedWithRoom(cur, trigger, axis, result.Outcome == Blocked, quarantined, held, usageMap, s)
		}
	}()

	fetchErrors := map[string]string{}
	for num, entry := range entries {
		if usageMap[num] == nil && entry.LastError != "" {
			fetchErrors[num] = entry.LastError
		}
	}
	windows := map[string][]WindowPct{}
	for num, value := range usageMap {
		if pcts := windowPcts(usageDict(value), e.models); len(pcts) > 0 {
			windows[num] = pcts
		}
	}
	e.emit(PollEvent{
		Ts:          e.nowISO(),
		Active:      activeRef,
		Order:       sortNumeric(mapKeysAny(usageMap)),
		Headroom:    headroom,
		Threshold:   s.SevenDayThreshold,
		FetchErrors: fetchErrors,
		Windows:     windows,
		Unservable:  e.unservable,
	})

	// An API-key account has no quota to watch, and the engine never moves on
	// or off one by itself (DESIGN A33): that is a change of how Claude Code
	// authenticates, which a running session does not pick up. Only the user
	// can decide to make it.
	if e.sw.AccountKindFor(cur) == "api_key" {
		e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "active-api-key", Detail: "API-key accounts have no quota to watch"})
		return tickResult{Outcome: NoAction}, nil
	}

	activeHeadroom := headroom[cur]
	activeByClass := e.headroomByClass(usageMap[cur])
	if activeHeadroom != nil {
		if _, had := state["active"]; had && !e.dryRun {
			if _, err := e.mutateState(clearActiveMemory); err != nil {
				return tickResult{}, err
			}
		}
		hot, ok := hotAxis(activeByClass, s)
		if !ok && e.opusOnly != nil && s.Strategy == "soonest-reset" {
			drain = e.earlierOpusTarget(cur, entries, s, quarantined)
		}
		switch {
		case ok && *activeHeadroom <= 0:
			axis, trigger = hot, "at-limit"
		case !e.servesAccount(cur):
			// A live session's model does not run on this login: an account
			// that serves it, below every bar, takes over (DESIGN A106).
			trigger = "model-missing"
		case ok:
			axis, trigger = hot, "proactive"
		case e.missesCountedModel(cur, usageMap):
			// The login cannot serve a counted model it reports no window for:
			// an account that reports one, below every bar, takes over (DESIGN A73).
			trigger = "model-missing"
		case e.isReserved(cur):
			// Every window is under its bar, but the account can run Fable
			// while this profile never needs it: an account that cannot,
			// below every bar, takes over (DESIGN A71).
			trigger = "reserved"
		case drain != "":
			trigger = "drain"
		default:
			// No window is over its own bar. Name the one closest to its
			// bar, so the line says which window to watch.
			near := nearestAxis(activeByClass, s)
			util, _ := utilizationOver(activeByClass.Axis(near), 0)
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "below-threshold",
				Detail: near.Name() + " " + pctLabel(util) + "% < " + pctLabel(axisThreshold(s, near)) + "%"})
			return tickResult{Outcome: NoAction}, nil
		}
	} else {
		expired := isTokenExpired(usageMap[cur])
		now := e.nowSeconds()
		idle := false
		mem, err := e.saveActiveMemory(cur, func(m *activeMemory) { idle = countUnknownTick(m, expired, now) })
		if err != nil {
			return tickResult{}, err
		}
		if idle {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "active-idle",
				Detail: withSkipReason("token expired while Claude Code is idle; resumes on next use", entries[cur])})
			return tickResult{Outcome: NoAction, IdleSlow: true}, nil
		}
		if expired && e.log != nil {
			// Held far longer than any idle nap — likely a dead refresh token
			// with an active user. Fall through to unhealthy counting.
			e.log.Warningf(
				"Active token expired and owned for over %.0f minutes; "+
					"resuming unhealthy counting (dead refresh token?)",
				IdleHoldMaxS/60,
			)
		}
		if mem.UnhealthyTicks < s.UnhealthyTicks {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "active-usage-unknown",
				Detail: withSkipReason(fmt.Sprintf("%d/%d before failover", mem.UnhealthyTicks, s.UnhealthyTicks), entries[cur])})
			return tickResult{Outcome: NoAction}, nil
		}
		trigger = "failover"
	}

	if detail, held := e.cooldownHold(trigger, state); held {
		e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "cooldown", Detail: detail})
		return tickResult{Outcome: NoAction}, nil
	}

	ordered, oauthCandidates, anyKnown, blk := e.selectCandidates(cur, quarantined, s, trigger, axis, activeByClass, headroom, usageMap)
	if trigger == "drain" {
		ordered = slices.DeleteFunc(ordered, func(num string) bool { return num != drain })
	}
	if isHandover(trigger) && (blk != nil || len(ordered) == 0) {
		// Nothing to hand over to: the account stays (DESIGN A71, A73).
		detail := "the active account can run Fable; no account without Fable is below every bar"
		why := e.shareReason(cur)
		switch rank := e.rank(cur); {
		case rank == RankOverShare:
			detail = "the active account is " + why + "; no account within its Opus share is below every bar"
		case rank == RankReserved && why != "":
			detail = "the active account is " + why + "; no account without a Fable reserve is below every bar"
		case rank == RankFableStore:
			detail = "the Fable store runs on the active account; no other account is below every bar unless its Mythos login is in use"
		case rank == RankMythos:
			detail = "the active account's Mythos login is in use; no other account is below every bar unless its Mythos login is in use too"
		}
		if trigger == "model-missing" {
			detail = "the active account reports no " + strings.Join(requiredModels(e.models), ", ") +
				" usage; no account that does is below every bar"
			if !e.servesAccount(cur) {
				detail = "the active account does not run " + e.servesModel + " (its model catalog or a force decides); no account that does is below every bar"
			}
		}
		e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: trigger + "-no-target", Detail: detail})
		return tickResult{Outcome: NoAction}, nil
	}
	if blk != nil {
		return *blk, nil
	}

	if len(ordered) == 0 {
		if e.reportOwnershipBlock(cur, headroom) {
			return tickResult{Outcome: Blocked}, nil
		}
		if !anyKnown {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "no-comparison", Detail: "no candidate has readable usage"})
			return tickResult{Outcome: Blocked}, nil
		}
		trulyExhausted := true
		for _, n := range oauthCandidates {
			h := headroom[n]
			if !(h != nil && *h <= 0) {
				trulyExhausted = false
				break
			}
		}
		if !trulyExhausted {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "no-qualifying-candidate",
				Detail: "no candidate is below the threshold and better than the active account by the hysteresis margin, or usage is unreadable this tick"})
			return tickResult{Outcome: Blocked}, nil
		}
		blocked := tickResult{Outcome: Blocked, WaitLong: true}
		var resetAt *string
		if earliest := e.earliestRecovery(usageMap); earliest != nil {
			slack := *earliest + usage.ResetSlackS
			blocked.SleepUntil = &slack
			iso := formatRecoveryISO(*earliest)
			resetAt = &iso
		}
		e.emit(AllExhaustedEvent{Ts: e.nowISO(), EarliestResetAt: resetAt})
		return blocked, nil
	}

	// A target is prepared and switched to on fresh reads (DESIGN A116).
	endReads()
	axisName := axisLabel(axis, trigger)
	why := ""
	if trigger == "reserved" && e.shareReason(cur) != "" {
		why = "Account-" + cur + " is " + e.shareReason(cur)
	}
	transientFailure := false
	ownershipFailure := false
	for _, num := range ordered {
		target := e.slotIdentity(num)
		email := target.email
		if e.dryRun {
			// Dry-run stops at the decision: no refresh, no quarantine writes.
			return e.perform(source, target, trigger, axisName, why)
		}
		switch e.freshenTarget(num, email) {
		case "identity-conflict":
			if err := e.quarantine(num, email, "identity-conflict"); err != nil {
				return tickResult{}, err
			}
		case "invalid_grant":
			if err := e.quarantine(num, email, "invalid_grant"); err != nil {
				return tickResult{}, err
			}
		case "transient":
			transientFailure = true
		case "ownership-blocked":
			ownershipFailure = true
			held[num] = true
		case "skip-live-session":
			held[num] = true // no event of its own
		default: // "ok"
			return e.perform(source, target, trigger, axisName, why)
		}
	}

	if transientFailure {
		e.emit(ErrorEvent{Ts: e.nowISO(), Message: "could not freshen any candidate (network?)", Transient: true})
		return tickResult{Outcome: Error}, nil
	}
	if !ownershipFailure {
		e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "no-viable-target"})
	}
	return tickResult{Outcome: Blocked}, nil
}

// beginReads makes what the switcher reads until the returned end, called
// once or more, one read operation when it can (DESIGN A116).
func (e *Engine) beginReads() (end func()) {
	r, ok := e.sw.(interface{ BeginReads() (end func()) })
	if !ok {
		return func() {}
	}
	stop, done := r.BeginReads(), false
	return func() {
		if !done {
			done = true
			stop()
		}
	}
}

// countUnknownTick steps the memory for a tick with no readable usage and
// reports whether the idle hold absorbs it. Expired while an owner holds the
// credential means Claude is idle: crawl instead of burning failover ticks, for
// at most IdleHoldMaxS (05§7). A hold stamped in the future restarts now.
func countUnknownTick(m *activeMemory, expired bool, now float64) (idle bool) {
	if !expired {
		m.IdleHoldSince = nil
		m.UnhealthyTicks++
		return false
	}
	if m.IdleHoldSince == nil || *m.IdleHoldSince > now {
		v := now
		m.IdleHoldSince = &v
	}
	if holdLive(m.IdleHoldSince, now) {
		m.UnhealthyTicks = 0
		return true
	}
	m.UnhealthyTicks++
	return false
}

// holdLive reports whether an idle hold started at since still absorbs ticks.
func holdLive(since *float64, now float64) bool {
	return since != nil && now-*since <= IdleHoldMaxS
}

// withSkipReason appends why the entry's last fetch was skipped, when recorded.
func withSkipReason(detail string, entry usage.UsageEntry) string {
	if entry.SkipReason == "" {
		return detail
	}
	return detail + " · " + entry.SkipReason
}

// axisLabel names the axis for the log ("5h", "7d" or "model"). A failover
// tick had no readable usage, so no window decided it and the label is empty
// (DESIGN A34); a reserved hand-over moved for the account, not a window.
func axisLabel(axis usage.Class, trigger string) string {
	if trigger == "failover" || trigger == "drain" || isHandover(trigger) {
		return ""
	}
	return axis.Name()
}

// isHandover names the triggers where the account itself, not a window,
// made the tick move; they land only below every bar (DESIGN A71, A73).
func isHandover(trigger string) bool { return trigger == "reserved" || trigger == "model-missing" }

// heldByCooldown names the triggers the engine's or start's recent switch
// holds back; a switch by hand holds every trigger (DESIGN A94). A login that
// cannot serve a counted model moves at once: its sessions cannot run until
// it does (DESIGN A77).
func heldByCooldown(trigger string) bool {
	return trigger == "proactive" || trigger == "reserved" || trigger == "drain"
}

func (e *Engine) missesCountedModel(cur string, usageMap map[string]any) bool {
	required := requiredModels(e.models)
	if len(required) == 0 || hasRequiredModels(usageMap[cur], required) {
		return false
	}
	// Only an account that reports every counted window can take over.
	for num, value := range usageMap {
		if num != cur && hasRequiredModels(value, required) {
			return true
		}
	}
	return false
}

// selectCandidates builds the ordered target list from the switchable accounts
// (05§10). It returns the ordered targets, the candidate list they were drawn
// from, whether any candidate had readable usage, and a non-nil BLOCKED
// result for an early return. API-key accounts are never candidates (DESIGN
// A33), not even as a last resort.
// usageMap supplies the per-account decision values the soonest-reset strategy
// needs to compute each candidate's weekly renewal; the qualification gates are
// identical for every strategy — only the final ordering of the qualifying
// slice varies (Go-side extension, DESIGN A17).
func (e *Engine) selectCandidates(
	cur string, quarantined map[string]bool, s settings.AutoSwitchSettings, trigger string,
	axis usage.Class, activeByClass usage.Headroom, headroom map[string]*float64, usageMap map[string]any,
) (ordered, oauthCandidates []string, anyKnown bool, blk *tickResult) {
	var candidates []string
	for _, num := range e.sw.SwitchableAccountNumbers() {
		if num != cur && !quarantined[num] {
			candidates = append(candidates, num)
		}
	}
	for _, n := range candidates {
		if e.sw.AccountKindFor(n) != "api_key" {
			oauthCandidates = append(oauthCandidates, n)
		}
	}
	if len(oauthCandidates) == 0 {
		// A hand-over with nowhere to go says so in its own one line (RECLAIM-5).
		if !isHandover(trigger) && e.reportOwnershipBlock(cur, headroom) {
			return nil, oauthCandidates, false, &tickResult{Outcome: Blocked}
		}
		if !isHandover(trigger) {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "no-candidates"})
		}
		return nil, oauthCandidates, false, &tickResult{Outcome: Blocked, WaitLong: true}
	}

	var qualifying []qual
	required := requiredModels(e.models)
	modelRejected, servesRejected := false, false
	activeAxis := activeByClass.Axis(axis)
	for _, num := range oauthCandidates {
		if !e.servesAccount(num) {
			servesRejected = true
			continue
		}
		if !hasRequiredModels(usageMap[num], required) {
			modelRejected = true
			continue
		}
		if headroom[num] != nil {
			anyKnown = true
		}
		q, cand, ok := targetQual(num, usageMap[num], e.models, required, s, e.rank(num))
		if !ok {
			continue
		}
		if trigger == "proactive" && activeAxis != nil && !landsProactively(cand, axis, *activeAxis, q.below, s) {
			continue
		}
		// A hand-over goes only to an account below every bar (DESIGN A71)
		// of a strictly lower rank (A131).
		if trigger == "reserved" && (!q.below || q.rank >= e.rank(cur)) || trigger == "model-missing" && !q.below {
			continue
		}
		qualifying = append(qualifying, q)
	}
	if len(qualifying) == 0 && (modelRejected || servesRejected) {
		if !isHandover(trigger) {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "no-compatible-model-target", Detail: e.incompatibleDetail(required, modelRejected, servesRejected)})
		}
		return nil, oauthCandidates, anyKnown, &tickResult{Outcome: Blocked}
	}
	sortQualifying(qualifying, s.Strategy)
	for _, q := range qualifying {
		ordered = append(ordered, q.num)
	}
	return ordered, oauthCandidates, anyKnown, nil
}

// incompatibleDetail says which model kept every target out: a counted
// window not reported, or the live sessions' model not served (DESIGN A106).
func (e *Engine) incompatibleDetail(required []string, modelRejected, servesRejected bool) string {
	var why []string
	if servesRejected {
		why = append(why, "that runs "+e.servesModel)
	}
	if modelRejected {
		why = append(why, "with reported "+strings.Join(required, ", ")+" usage")
	}
	return "no qualifying target " + strings.Join(why, " ") + "; keeping the current account"
}

// targetQual is the part of qualifying a target no trigger changes: an account
// that reports every counted window, has known usage and is neither at a limit
// nor out of its weekly budget (the week or a counted model window). The
// engine, a switch by hand and the dashboard's best candidate rank on it
// (DESIGN A99).
func targetQual(num string, value any, models, required []string, s settings.AutoSwitchSettings, rank int) (qual, usage.Headroom, bool) {
	if !hasRequiredModels(value, required) {
		return qual{}, usage.Headroom{}, false
	}
	h := accountHeadroom(usageDict(value), models)
	if h == nil || *h <= 0 {
		return qual{}, usage.Headroom{}, false
	}
	cand := usage.AccountHeadroomByClass(usageDict(value), models)
	if cand.WeeklyExhausted() {
		return qual{}, usage.Headroom{}, false
	}
	return qual{h: *h, weekly: cand.Weekly(), below: belowEveryBar(cand, s), rank: rank,
		renewal: renewalTS(usageDict(value), models), num: num}, cand, true
}

// RankTargets orders candidates as the engine orders its targets: values are
// their decision values, read as of now, and an account targetQual refuses is
// left out. rank is the default rotation's (nil ranks every account free). A
// switch by strategy and the dashboard's best candidate take the first
// (DESIGN A99, A131, A140).
func RankTargets(candidates []string, values map[string]any, s settings.AutoSwitchSettings, models []string, rank func(string) int, now time.Time) []string {
	required := requiredModels(models)
	var qualifying []qual
	for _, num := range candidates {
		v := values[num]
		if m, ok := v.(map[string]any); ok {
			v = oauth.AsOf(m, now)
		}
		r := RankFree
		if rank != nil {
			r = rank(num)
		}
		if q, _, ok := targetQual(num, v, models, required, s, r); ok {
			qualifying = append(qualifying, q)
		}
	}
	sortQualifying(qualifying, s.Strategy)
	out := make([]string, len(qualifying))
	for i, q := range qualifying {
		out[i] = q.num
	}
	return out
}

// landsProactively is the proactive gate: (a) landing below the bar and (b)
// better by the full margin, both judged on the window that made the tick
// move, and only on that one (DESIGN A34). An account without a 5h window has
// no 5h limit: on a 5h move it lands when it is below every bar of its own
// (DESIGN A96).
func landsProactively(cand usage.Headroom, axis usage.Class, active float64, below bool, s settings.AutoSwitchSettings) bool {
	ch := cand.Axis(axis)
	if ch == nil && axis == usage.ClassSession {
		return below
	}
	if ch == nil {
		ch = cand.Weekly()
	}
	if ch == nil || 100.0-*ch >= axisThreshold(s, axis) || *ch-active < s.HysteresisPct {
		return false
	}
	return true
}

// decisionAxes is the order in which the three classes are considered. The
// week comes first because losing it costs days across every model; a single
// model's week costs days for that model alone; the 5h window costs a wait.
// When more than one is over its bar, the costliest names the move (DESIGN
// A34).
var decisionAxes = []usage.Class{usage.ClassWeek, usage.ClassModel, usage.ClassSession}

// utilizationOver reports an axis's utilization and whether it has reached the
// threshold. An unknown axis is never over.
func utilizationOver(headroom *float64, threshold float64) (float64, bool) {
	if headroom == nil {
		return 0, false
	}
	util := 100.0 - *headroom
	return util, util >= threshold
}

// hotAxis is the costliest axis that has reached its own bar, or ok=false
// when none has.
func hotAxis(h usage.Headroom, s settings.AutoSwitchSettings) (usage.Class, bool) {
	for _, axis := range decisionAxes {
		if _, hot := utilizationOver(h.Axis(axis), axisThreshold(s, axis)); hot {
			return axis, true
		}
	}
	return usage.ClassWeek, false
}

// nearestAxis is the known axis closest to its own bar, the one worth naming
// when none has crossed. Distance is measured in points below the bar, so
// axes with different bars compare fairly.
func nearestAxis(h usage.Headroom, s settings.AutoSwitchSettings) usage.Class {
	best, bestGap := usage.ClassWeek, 0.0
	found := false
	for _, axis := range decisionAxes {
		room := h.Axis(axis)
		if room == nil {
			continue
		}
		gap := axisThreshold(s, axis) - (100.0 - *room)
		if !found || gap < bestGap {
			best, bestGap, found = axis, gap, true
		}
	}
	return best
}

// axisThreshold picks the bar that governs one class.
func axisThreshold(s settings.AutoSwitchSettings, axis usage.Class) float64 {
	switch axis {
	case usage.ClassSession:
		return s.FiveHourThreshold
	case usage.ClassModel:
		return s.ModelThreshold
	default:
		return s.SevenDayThreshold
	}
}

// belowEveryBar reports whether no axis of this account has reached its own
// threshold.
func belowEveryBar(h usage.Headroom, s settings.AutoSwitchSettings) bool {
	_, hot := hotAxis(h, s)
	return !hot
}

// qual is one qualifying oauth target: its headroom, its weekly renewal epoch
// (nil = unknown), and its account number. The slice is built in switchable
// (sequence) order, so a stable sort resolves every ordering tie by sequence.
type qual struct {
	h float64
	// weekly is the binding BUDGET headroom (the week, or a counted model
	// window when that is tighter), which the orderings prefer; nil when no
	// weekly window was readable.
	weekly *float64
	// below records whether every known axis sits under its own bar, which is
	// what "below threshold" means once there is one per window (DESIGN A34).
	below bool
	// rank is the account's rank in the default rotation: within its tier a
	// higher rank sorts after a lower one (DESIGN A71, A102, A131).
	rank    int
	renewal *float64
	num     string
}

// sortQualifying orders the qualifying targets per autoswitch.strategy.
// "soonest-reset" is threshold-tiered so that a candidate over one of its bars
// is never preferred for its early renewal: it sorts after every candidate
// below all of them, by headroom, as a last resort. Tier A (every known axis
// under its own bar, qual.below) ranks candidates with a known weekly renewal
// ahead of those without, earliest renewal first, then falls back to headroom
// descending, then to sequence order. Tier B (some axis at/above its bar;
// at-limit accounts never qualify) is ordered by headroom descending. Every
// tier-A candidate sorts before every tier-B candidate. Under the proactive
// trigger tier B holds only candidates over a bar OTHER than the triggering
// one (the qualification gate excluded the rest); the tiering matters chiefly
// for at-limit/failover (Go-side extension, DESIGN A17, A34). "best" is
// weekly headroom descending, ties in sequence order. Under either strategy
// an account reserved for Fable work sorts after every unreserved account of
// its tier (DESIGN A71): a profile that never needs Fable takes a Fable-
// capable account only when nothing else is left; the one reserved last, the
// Fable store's, after the other reserved ones (A102).
func sortQualifying(qualifying []qual, strategy string) {
	if strategy == "soonest-reset" {
		sort.SliceStable(qualifying, func(i, j int) bool {
			a, b := qualifying[i], qualifying[j]
			if a.below != b.below {
				return a.below // tier A (below every bar) before tier B
			}
			if a.rank != b.rank {
				return a.rank < b.rank // unreserved before reserved, within the tier
			}
			if !a.below {
				return a.h > b.h // tier B: most headroom first (best-like last resort)
			}
			if (a.renewal != nil) != (b.renewal != nil) {
				return a.renewal != nil // known renewal sorts before unknown
			}
			if a.renewal != nil && b.renewal != nil && *a.renewal != *b.renewal {
				return *a.renewal < *b.renewal // earliest weekly renewal first
			}
			return a.h > b.h // equal/both-unknown renewal → most headroom first
		})
		return
	}
	// "best" means most WEEKLY room, not most room overall: ranking by the
	// binding figure sent work to whichever account happened to be resting
	// its 5h window rather than to the one with budget to spare (DESIGN A34).
	// A candidate with no readable weekly window falls back to the binding
	// figure.
	sort.SliceStable(qualifying, func(i, j int) bool {
		a, b := qualifying[i], qualifying[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.weekly != nil && b.weekly != nil && *a.weekly != *b.weekly {
			return *a.weekly > *b.weekly
		}
		if (a.weekly != nil) != (b.weekly != nil) {
			return a.weekly != nil
		}
		return a.h > b.h
	})
}

type slotIdentity struct{ number, email, organization string }

func (e *Engine) slotIdentity(number string) slotIdentity {
	identity := e.sw.AccountIdentity(number)
	return slotIdentity{number, identity["email"], identity["organizationUuid"]}
}

// perform runs (or, in dry-run, reports) the switch decision (05§12). axis is
// the window that made the tick move ("" under failover, DESIGN A34); why is
// the event's detail, "" for none (A140).
func (e *Engine) perform(source, target slotIdentity, trigger, axis, why string) (tickResult, error) {
	number, email := target.number, target.email
	if e.dryRun {
		var from map[string]any
		if current := e.sw.CurrentAccountNumber(); current != nil {
			from = refOf(*current, e.sw.AccountEmail(*current))
		}
		e.emit(SwitchEvent{Ts: e.nowISO(), Trigger: trigger, Axis: axis, Detail: why, FromRef: from, ToRef: refOf(number, email), DryRun: true})
		return tickResult{Outcome: Switched}, nil
	}

	// Hold the state lock across recheck → switch → record so two concurrent
	// engines serialize (the loser re-reads the winner's lastSwitchAt).
	lock := filelock.New(e.lockPath, 0)
	var result map[string]any
	outcome := NoAction
	switched := false
	err := lock.With(func() error {
		// Turned off, or switched by hand, since the tick began: a hand
		// switch stamps its hold under this lock (DESIGN A94).
		if e.enabled != nil && !e.enabled() {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "disabled", Detail: DisabledDetail})
			outcome = NoAction
			return nil
		}
		state := e.readState()
		if detail, held := e.cooldownHold(trigger, state); held {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "cooldown", Detail: detail})
			outcome = NoAction
			return nil
		}
		current := e.sw.CurrentAccountNumber()
		if current == nil || *current != source.number || e.slotIdentity(*current) != source ||
			e.slotIdentity(number) != target || !slices.Contains(e.sw.SwitchableAccountNumbers(), number) ||
			trigger == "drain" && !e.opusOnly() {
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "selection-changed", Detail: "active account or target eligibility changed during selection"})
			return nil
		}
		if trigger == "reserved" && e.rankRead != nil {
			// A session may have started since the policy was read (DESIGN A131).
			if rank := e.rankRead(); rank(number) >= rank(source.number) {
				e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "reserved-no-target", Detail: "account " + number + " ranks no lower than the active account any more"})
				return nil
			}
		}
		r, err := e.sw.SwitchTo(number, true)
		if err != nil {
			return err
		}
		if r == nil || !truthy(r["switched"]) {
			detail := ""
			if r != nil {
				detail, _ = r["reason"].(string)
			}
			e.emit(NoSwitchEvent{Ts: e.nowISO(), Reason: "already-active", Detail: detail})
			outcome = NoAction
			return nil
		}
		stampSwitch(state, number, e.nowSeconds(), false)
		if err := e.writeState(state); err != nil {
			return err
		}
		result = r
		switched = true
		return nil
	})
	if err != nil {
		return tickResult{}, err
	}
	if switched {
		// A switcher over another store names it in its own line (DESIGN A102).
		if l, ok := e.sw.(interface{ LogSwitch(number, actor string) }); ok {
			l.LogSwitch(number, "engine:"+trigger)
		} else {
			e.log.Action("Switched to account "+number, "engine:"+trigger)
		}
		e.emit(SwitchEvent{
			Ts:       e.nowISO(),
			Trigger:  trigger,
			Axis:     axis,
			Detail:   why,
			FromRef:  mapOf(result["from"]),
			ToRef:    mapOf(result["to"]),
			Warnings: sliceOf(result["warnings"]),
		})
		return tickResult{Outcome: Switched}, nil
	}
	return tickResult{Outcome: outcome}, nil
}

// refOf builds an account ref {"number": int, "email": email} (05§12 _ref).
func refOf(number, email string) map[string]any {
	if n, err := strconv.Atoi(number); err == nil {
		return map[string]any{"number": n, "email": email}
	}
	return map[string]any{"number": number, "email": email}
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func sliceOf(v any) []any {
	s, _ := v.([]any)
	return s
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	default:
		return true
	}
}

func mapKeysAny(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
