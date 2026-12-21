//go:build linux

// tycswap start --started, the SessionStart hook that ends a session's start
// hold.
package cli

import (
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// startStarted records the family startFamilyEnv names for the hook's
// session, so the policy knows a Mythos session before its first status line. In a linked session it binds the link and places the session
// as its status line would; a session that came up on a
// Mythos login of another family's start leaves it also for a login at its
// limit, and one tick then moves that login on. It then
// releases the start hold startHoldEnv names, if it is still there, and, once
// no other session is starting, runs one tick of both stores as `auto --once`
// does: also when the hold had ended, since a session that took longer than
// the bound to come up still needs the login moved. It prints nothing, since a
// SessionStart hook's stdout goes into the session, and its problems go to the
// log; the caller exits 0 whatever happens.
func startStarted(in io.Reader) {
	token, family := os.Getenv(startHoldEnv), os.Getenv(startFamilyEnv)
	if token == "" && family == "" && mythosSessionDir == "" && sessionLinkPath == "" {
		return
	}
	source, session, observedModel := sessionStarted(in)
	if source == "clear" || source == "compact" || startStoreProblem(paths.GetBackupRoot()) != "" {
		return
	}
	// One deadline for everything the hook does, well inside its timeout.
	deadline := time.Now().Add(hookBudget)
	hook := newHookTrace(session, family)
	currentHook.Store(hook)
	defer func() {
		currentHook.Store(nil)
		hook.setFamily(family)
		hook.end(paths.GetBackupRoot(), "done")
	}()
	scope := ""
	if sessionLinkPath != "" || mythosSessionDir != "" || fableSessionProcess && validMythosDigest(os.Getenv(recoveredFableEnv)) {
		if sessionLinkPath == "" && !sessionUUID.MatchString(session) {
			return
		}
		scope = observedStore()
		if actual := reporting.ClaudeFamily(observedModel); actual != "" {
			family = actual
			hook.setFamily(family)
		}
	}
	if sessionLinkPath != "" {
		if sessionUUID.MatchString(session) {
			root := paths.GetBackupRoot()
			// Claude Code's model, else the start's explicit override, else
			// the session's recorded family, else the start's settings default.
			model, opt := family, reporting.SessionBindOptions{ReturnMythos: startReturn(), Answer: startAnswer(), Deadline: deadline}
			if digest := os.Getenv(recoveredFableEnv); validMythosDigest(digest) {
				opt.FableAdmission = digest
			}
			if reporting.ClaudeFamily(observedModel) == "" && startFamilyIsDefault() {
				model, opt.Fallback = "", family
			}
			bound, err := reporting.BindStartedSession(root, session, sessionLinkPath, model, scope, opt, time.Now())
			if err != nil {
				logging.New(root, false).Warningf("start --started: %v", err)
				hook.result("not bound: " + err.Error())
			} else {
				family = bound
				hook.setFamily(family)
				// The session moves on from here, also one that draws no status
				// line: its client has read its login's settings. A session of
				// no known model belongs on the default login. The move waits
				// for the client's token refresh.
				defer func(began time.Time) {
					hook.begin("placement")
					placeStartedSession(session, bound, token, deadline)
					hook.done("placement", time.Since(began))
				}(time.Now())
			}
		}
	} else if info, err := os.Stat(paths.GetBackupRoot()); family != "" && err == nil && info.IsDir() {
		if err := reporting.RecordSessionStart(paths.GetBackupRoot(), session, family, scope, time.Now()); err != nil {
			logging.New(paths.GetBackupRoot(), false).Warningf("start --started: %v", err)
		}
	}
	if token == "" {
		return
	}
	startedTickWithin(token, deadline)
}

// placeStartedSession is the hook's placement of its linked session. When the
// session left the login it came up on for one at its limit and no start hold
// has run the tick, one tick runs now.
func placeStartedSession(session, model, token string, deadline time.Time) {
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err != nil {
		return
	}
	launched, _ := os.Readlink(sessionLinkPath)
	result, err := placeWithAnswer(sw, session, sessionLinkPath, model, "", false, true, deadline, "", "", "hook", true)
	moved := ""
	if err == nil && result.idleOpus {
		// The one switch of a shared login a hook makes, outside the
		// placement's locks, then the placement once more, which asks
		// where the move did not happen.
		outcome := moveIdleDefaultForOpus(sw, session, sessionLinkPath, deadline.Add(-placementReserve))
		if outcome.Switched {
			sw.Log.Action("Switched to account "+outcome.To+" for an Opus session", "hook")
			moved = "moved the idle default login to Account-" + outcome.To
		} else {
			moved = "the idle default login stayed: " + outcome.Detail
		}
		result, err = placeWithAnswer(sw, session, sessionLinkPath, model, "", false, true, deadline, "", "", "hook", false)
	}
	if err == nil && result.question != nil {
		// The question runs detached: the hook does not wait for its answer.
		err = startSessionAsker(*result.question)
	}
	placed, _ := os.Readlink(sessionLinkPath)
	outcome := hookOutcome(sw.Store, launched, placed, result, err)
	if moved != "" {
		outcome += "; " + moved
	}
	currentHook.Load().result(outcome)
	if err == nil && result.spent && token == "" {
		startedTickWithin("", deadline)
	}
}

// hookOutcome is the hook's word on its placement for its log line: the
// login the session came up on and where it runs, or why it stays.
func hookOutcome(view *store.Store, launched, placed string, result sessionMoveResult, err error) string {
	login := func(target string) string {
		label, num := reporting.SessionLoginOwner(view, target)
		if num != "unknown" {
			num = "Account-" + num
		}
		return label + " (" + num + ")"
	}
	outcome := "launched on " + login(launched) + "; "
	why := result.line
	if err != nil {
		why = err.Error()
	}
	switch {
	case placed != launched:
		outcome += "placed on " + login(placed)
	case why != "":
		outcome += "stays there: " + why
	default:
		outcome += "placed there"
	}
	if result.diagnosis != "" {
		outcome += "; " + result.diagnosis
	}
	return outcome
}

// startFamilyIsDefault: the family startFamilyEnv names is a settings default
// of the start, which the session's recorded family precedes.
func startFamilyIsDefault() bool { return os.Getenv(startFamilySourceEnv) == "settings" }

// startedTick releases the start hold token names ("" for none) and, once no
// other session is starting, runs one tick of both stores.
func startedTick(token string) { startedTickWithin(token, time.Time{}) }

// startedTickWithin is startedTick inside the hook's deadline (zero for
// none): a refresh starts only while the deadline leaves the client's own
// bounds for it, and none is cut short.
func startedTickWithin(token string, deadline time.Time) {
	sw, err := constructSwitcher(false, io.Discard)
	if err != nil {
		return
	}
	// The start's hold goes also where no time is left for the tick.
	statePaths := releaseStartHolds(sw, token)
	if !deadline.IsZero() {
		if !time.Now().Before(deadline) {
			return
		}
		bounded := *sw.Store
		bounded.OAuth = hookBudgetClient{Client: sw.OAuth, deadline: deadline}
		sw = &core.Switcher{Store: &bounded}
	}
	defer func() {
		if r := recover(); r != nil {
			sw.Log.Warningf("start --started: %v", r)
		}
	}()
	defer oauth.RedirectOutput(io.Discard)()
	hook := currentHook.Load()
	hook.begin("holds")
	waited := sw.Clk.Now()
	within := time.Duration(0)
	if !deadline.IsZero() {
		within = max(time.Until(deadline), time.Nanosecond)
	}
	autoswitch.WaitStartHoldsWithin(statePaths, sw.Clk, within)
	hook.done("holds", sw.Clk.Now().Sub(waited))
	hook.begin("tick")
	ticked := time.Now()
	defer func() { hook.done("tick", time.Since(ticked)) }()
	logProblems := func(ev autoswitch.Event) {
		if ev.Kind() == "error" {
			sw.Log.Warningf("start --started: %s", ev.Human())
		}
	}
	merged := settings.Load(sw.BackupDir())
	policy := defaultSessionPolicy(sw.Store, merged, sw.Clk.Now())
	onceTicks(sw, defaultEngine(sw, policy, logProblems, false), merged, logProblems, false)
}

func releaseStartHolds(sw *core.Switcher, token string) []string {
	// Older launchers could record the same token in both files.
	statePaths := []string{sw.StatePath(), sw.Store.ForFable().StatePath()}
	if token == "" {
		return statePaths
	}
	for _, path := range statePaths {
		if err := autoswitch.ReleaseStartHold(path, sw.Clk, token); err != nil {
			sw.Log.Warningf("start --started: the start hold was not released: %v", err)
		}
	}
	return statePaths
}

// A terminal is not read. An empty source still releases an existing hold.
func sessionStarted(in io.Reader) (string, string, string) {
	if f, ok := in.(*os.File); ok && isTTY(f) {
		return "", "", ""
	}
	raw, _ := io.ReadAll(io.LimitReader(in, 1<<20))
	var hook struct {
		Source    string `json:"source"`
		SessionID string `json:"session_id"`
		Model     string `json:"model"`
	}
	_ = json.Unmarshal(raw, &hook)
	return hook.Source, hook.SessionID, hook.Model
}
