//go:build linux

// tycswap start --started, the SessionStart hook that places a started
// session.
package cli

import (
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/locknest"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

// startStarted binds the hook's session to its link, with the family
// startFamilyEnv names where Claude Code reports no model, and places the
// session as its status line would; a session that came up on a Mythos login
// of another family's start leaves it also for a login at its limit, and one
// tick then moves that login on. A session without a link, which an older
// start launched, is left as it is. It prints nothing, since a SessionStart
// hook's stdout goes into the session, and its problems go to the log; the
// caller exits 0 whatever happens.
func startStarted(in io.Reader) {
	if sessionLinkPath == "" {
		return
	}
	family := os.Getenv(startFamilyEnv)
	source, session, observedModel := sessionStarted(in)
	root := paths.GetBackupRoot()
	if source == "clear" || source == "compact" || startStoreProblem(root) != "" {
		return
	}
	if _, err := os.Stat(root); err != nil {
		return // The store went away under the link; the hook creates none.
	}
	// One deadline for everything the hook does, well inside its timeout.
	deadline := time.Now().Add(hookBudget)
	hook := newHookTrace(session, family)
	currentHook.Store(hook)
	defer func() {
		currentHook.Store(nil)
		hook.setFamily(family)
		hook.end(root, "done")
	}()
	if !sessionUUID.MatchString(session) {
		return
	}
	scope := observedStore()
	if actual := reporting.ClaudeFamily(observedModel); actual != "" {
		family = actual
		hook.setFamily(family)
	}
	// Claude Code's model, else the start's explicit override, else the
	// session's recorded family, else the start's settings default.
	model, opt := family, reporting.SessionBindOptions{Answer: startAnswer(), Deadline: deadline}
	if digest := os.Getenv(recoveredFableEnv); validMythosDigest(digest) {
		opt.FableAdmission = digest
	}
	if reporting.ClaudeFamily(observedModel) == "" && startFamilyIsDefault() {
		model, opt.Fallback = "", family
	}
	bound, err := reporting.BindSessionLink(root, session, sessionLinkPath, model, scope, opt, time.Now())
	if err != nil {
		logging.New(root, false).Warningf("start --started: %v", err)
		hook.result("not bound: " + err.Error())
		return
	}
	family = bound
	hook.setFamily(family)
	// The session moves on from here, also one that draws no status line: its
	// client has read its login's settings. A session of no known model
	// belongs on the default login. The move waits for the client's token
	// refresh.
	defer func(began time.Time) {
		hook.begin("placement")
		placeStartedSession(session, bound, deadline)
		hook.done("placement", time.Since(began))
	}(time.Now())
}

// placeStartedSession is the hook's placement of its linked session. When the
// session left the login it came up on for one at its limit, one tick runs
// now.
func placeStartedSession(session, model string, deadline time.Time) {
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
	if err == nil && result.spent {
		startedTickWithin(deadline)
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

// startedTick runs one tick of both stores.
func startedTick() { startedTickWithin(time.Time{}) }

// startedTickWithin is startedTick inside the hook's deadline (zero for
// none): a refresh starts only while the deadline leaves the client's own
// bounds for it, none is cut short, and every lock wait ends by the deadline.
func startedTickWithin(deadline time.Time) {
	sw, err := constructSwitcher(false, io.Discard)
	if err != nil {
		return
	}
	if !deadline.IsZero() {
		if !time.Now().Before(deadline) {
			return
		}
		bounded := *sw.Store
		bounded.OAuth = hookBudgetClient{Client: sw.OAuth, deadline: deadline}
		sw = &core.Switcher{Store: &bounded}
		defer locknest.WaitUntil(deadline)()
	}
	defer func() {
		if r := recover(); r != nil {
			sw.Log.Warningf("start --started: %v", r)
		}
	}()
	defer oauth.RedirectOutput(io.Discard)()
	hook := currentHook.Load()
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

// A terminal is not read.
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
