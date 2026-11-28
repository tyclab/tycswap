package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/logging"
)

// startTrace is what one start decided and waited for. start writes it as
// one INFO line to tycswap.log before it launches or gives up, so a session
// that did not start leaves a trace (DESIGN A132).
type startTrace struct {
	mu                    sync.Mutex
	began                 time.Time
	session, family       string
	login, answer         string
	notices               []string
	answerWait, selection time.Duration
	written               bool
}

// currentStart is this process's start; startCommandFor begins it.
var currentStart = &startTrace{}

func beginStartTrace() { currentStart = &startTrace{began: time.Now()} }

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
	began, before := time.Now(), currentStart.answerWaited()
	selectFn()
	spent := time.Since(began) - (currentStart.answerWaited() - before)
	currentStart.update(func(t *startTrace) { t.selection += spent })
}

func (t *startTrace) answerWaited() time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.answerWait
}

// hookTrace is what the start --started hook waited for, written as one INFO
// line once it is done.
type hookTrace struct {
	mu                     sync.Mutex
	session                string
	holds, tick, placement time.Duration
}

// currentHook is this process's hook run; nil outside one.
var currentHook *hookTrace

// waited adds to each wait; a nil hookTrace counts nothing.
func (h *hookTrace) waited(holds, tick, placement time.Duration) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.holds, h.tick, h.placement = h.holds+holds, h.tick+tick, h.placement+placement
}

func (h *hookTrace) end(root, family string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	writeStartLog(root, "start --started: session %s, family %s; waited %s for other starts' holds, %s for the tick, %s for the placement",
		orNone(shortSession(h.session), "unknown"), orNone(family, "any"), seconds(h.holds), seconds(h.tick), seconds(h.placement))
}

// writeStartLog adds an INFO line to root's log where one exists: a home
// tycswap does not manage gets no store from a start (DESIGN A122).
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
