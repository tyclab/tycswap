//go:build linux

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/paths"
)

// startTrace is what one start decided and waited for. start writes it as
// one INFO line to tycswap.log before it launches or gives up, or an exit
// signal does, so a session that did not start leaves a trace.
type startTrace struct {
	mu                    sync.Mutex
	began, asking         time.Time
	session, family       string
	login, answer         string
	notices               []string
	answerWait, selection time.Duration
	written               bool
}

// started is this process's start; startCommandFor begins it.
var started atomic.Pointer[startTrace]

func init() { started.Store(&startTrace{}) }

func curStart() *startTrace { return started.Load() }

func beginStartTrace() { started.Store(&startTrace{began: time.Now()}) }

// ask logs that the allocation question is put, before its answer is
// awaited, so a start that waits or dies meanwhile is in the log.
func (t *startTrace) ask(args []string, family string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.began.IsZero() {
		return
	}
	if t.session == "" {
		t.session = startSessionID(args)
	}
	t.asking = time.Now()
	writeStartLog(paths.GetBackupRoot(), "start: session %s, family %s; asking the allocation question, waiting for the answer",
		orNone(shortSession(t.session), "new"), orNone(family, "any"))
}

func (t *startTrace) answered(answer string) {
	t.update(func(t *startTrace) {
		if !t.asking.IsZero() {
			t.answerWait += time.Since(t.asking)
		}
		t.answer, t.asking = answer, time.Time{}
	})
}

func (t *startTrace) update(fn func(t *startTrace)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fn(t)
}

// end writes the line once, with outcome; later calls do nothing.
func (t *startTrace) end(root, outcome string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.written || t.began.IsZero() {
		return
	}
	t.written = true
	if !t.asking.IsZero() {
		t.answer, t.answerWait = "unanswered", t.answerWait+time.Since(t.asking)
	}
	asked := "no allocation question"
	if t.answer != "" {
		asked = fmt.Sprintf("allocation question answered %s after %s", t.answer, seconds(t.answerWait))
	}
	why := "no notice"
	if len(t.notices) > 0 {
		why = strings.Join(t.notices, " / ")
	}
	writeStartLog(root, "start: session %s, family %s, login %s; %s; %s; selection took %s, the start %s; %s",
		orNone(shortSession(t.session), "new"), orNone(t.family, "any"), orNone(t.login, "the current login"), why, asked,
		seconds(t.selection), seconds(time.Since(t.began)), outcome)
}

// timeSelection runs a start-login selection and counts its time, less the
// allocation question's, which the line names apart.
func timeSelection(selectFn func()) {
	began, before := time.Now(), curStart().answerWaited()
	selectFn()
	spent := time.Since(began) - (curStart().answerWaited() - before)
	curStart().update(func(t *startTrace) { t.selection += spent })
}

func (t *startTrace) answerWaited() time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.answerWait
}

// hookTrace is what the start --started hook waited for, written as one INFO
// line once it is done or an exit signal ends it.
type hookTrace struct {
	mu              sync.Mutex
	session, family string
	waits           map[string]time.Duration
	phase           string
	since           time.Time
	outcome         string
	written         bool
}

// currentHook is this process's hook run; nil outside one.
var currentHook atomic.Pointer[hookTrace]

func newHookTrace(session, family string) *hookTrace {
	return &hookTrace{session: session, family: family, waits: map[string]time.Duration{}}
}

// begin marks the wait for phase ("holds", "tick", "placement") as running,
// so an end meanwhile counts it so far; a nil hookTrace counts nothing.
func (h *hookTrace) begin(phase string) {
	if h != nil {
		h.mu.Lock()
		h.phase, h.since = phase, time.Now()
		h.mu.Unlock()
	}
}

// done adds d, the wait for phase as its clock measured it.
func (h *hookTrace) done(phase string, d time.Duration) {
	if h != nil {
		h.mu.Lock()
		h.waits[phase] += d
		if h.phase == phase {
			h.phase = ""
		}
		h.mu.Unlock()
	}
}

// result keeps outcome for the line in place of the caller's; a nil
// hookTrace keeps nothing.
func (h *hookTrace) result(outcome string) {
	if h != nil {
		h.mu.Lock()
		h.outcome = outcome
		h.mu.Unlock()
	}
}

func (h *hookTrace) setFamily(family string) {
	h.mu.Lock()
	h.family = family
	h.mu.Unlock()
}

// end writes the line once, with outcome.
func (h *hookTrace) end(root, outcome string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.written {
		return
	}
	h.written = true
	if h.phase != "" {
		h.waits[h.phase] += time.Since(h.since)
	}
	if h.outcome != "" {
		outcome = h.outcome + "; " + outcome
	}
	writeStartLog(root, "start --started: session %s, family %s; waited %s for other starts' holds, %s for the tick, %s for the placement; %s",
		orNone(shortSession(h.session), "unknown"), orNone(h.family, "any"),
		seconds(h.waits["holds"]), seconds(h.waits["tick"]), seconds(h.waits["placement"]), outcome)
}

// endTracesBySignal writes the pending start and hook lines before sig ends
// the process, with the waits so far.
func endTracesBySignal(sig os.Signal) {
	root := paths.GetBackupRoot()
	curStart().end(root, "ended by "+sig.String())
	if h := currentHook.Load(); h != nil {
		h.end(root, "ended by "+sig.String())
	}
}

// writeStartLog adds an INFO line to root's log where one exists: a home
// tycswap does not manage gets no store from a start.
func writeStartLog(root, format string, a ...any) {
	if _, err := os.Stat(filepath.Join(root, "tycswap.log")); err != nil {
		return
	}
	logging.New(root, false).Infof(format, a...)
}

// shortSession is a session id as the log names one: its first 8 characters.
func shortSession(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func seconds(d time.Duration) string { return fmt.Sprintf("%.1fs", d.Seconds()) }

func orNone(v, none string) string {
	if v == "" {
		return none
	}
	return v
}

// startSessionID is the session a start names: its --session-id, else the
// one it resumes; "" for a new session, whose id only its hook learns.
func startSessionID(args []string) string {
	if id, _ := flagValue(args, "--session-id"); sessionUUID.MatchString(id) {
		return id
	}
	if id := resumedSession(args); sessionUUID.MatchString(id) {
		return id
	}
	return ""
}
