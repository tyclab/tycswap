package autoswitch

import (
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
)

type TickOutcome int

const (
	Switched TickOutcome = 0 // a switch happened (or would, in dry-run)
	Error    TickOutcome = 1 // network trouble, lock contention, transient freshen failure
	NoAction TickOutcome = 2 // nothing to do (below threshold, cooldown, idle, ...)
	Blocked  TickOutcome = 3 // wanted to switch but no viable target / all exhausted
)

// Sleeper is the inter-tick wait seam: the loop needs a truly blocking After.
type Sleeper interface {
	After(d time.Duration) <-chan time.Time
}

// realSleeper is the production timer (a truly blocking time.After).
type realSleeper struct{}

func (realSleeper) After(d time.Duration) <-chan time.Time { return time.After(d) }

type Engine struct {
	sw       Switcher
	settings atomic.Pointer[settings.AutoSwitchSettings]
	models   []string
	onEvent  func(Event)
	dryRun   bool

	clk     clock.Clock
	sleeper Sleeper
	rng     func() float64
	// reserved: accounts this profile leaves to Fable work (DESIGN A71); nil reserves none.
	reserved     func(num string) bool
	reservedRank func(num string) int
	rankRead     func() func(num string) int
	// shareWhy says an account's week, Fable or Mythos window and reserve (DESIGN A140); nil says nothing.
	shareWhy  func(num string) string
	opusOnly  func() bool
	holdToken string
	// unservable: derived models the policy dropped, named in the poll event (DESIGN A91).
	unservable  []string
	serves      func(num string) bool // nil serves every account (DESIGN A106)
	servesModel string
	// enabled is autoswitch.enabled, read at every tick (DESIGN A83); nil means on.
	enabled   func() bool
	oauth     oauth.Client
	log       *logging.Logger
	statePath string
	lockPath  string

	stopCh   chan struct{}
	stopOnce sync.Once
	wakeCh   chan struct{}
}

// Option customizes construction; NewEngine keeps the DESIGN §2.18 positional
// prefix (sw, settings, onEvent, dryRun) and options carry the injectable seams.
type Option func(*Engine)

// WithClock injects the wall clock used for persisted lastSwitchAt/cooldown,
// near-expiry math, reset math, and event timestamps (default clock.System).
func WithClock(c clock.Clock) Option { return func(e *Engine) { e.clk = c } }

// WithSleeper injects the inter-tick timer seam (default a blocking time.After).
func WithSleeper(s Sleeper) Option { return func(e *Engine) { e.sleeper = s } }

func WithRNG(rng func() float64) Option { return func(e *Engine) { e.rng = rng } }

// WithReserved names the accounts the engine leaves to Fable work (DESIGN
// A71): they rank after every other qualifying target, and an active one
// hands over to an unreserved account that is below every bar.
func WithReserved(reserved func(num string) bool) Option {
	return func(e *Engine) { e.reserved = reserved }
}

// Ranks in the default rotation; a reserved hand-over goes to a lower one (DESIGN A131).
const (
	RankFree = iota
	RankReserved
	RankFableStore // the Fable store runs on it
	RankMythos     // a live session uses its Mythos login
	RankOverShare  // other models have used its week down to its Fable reserve (A140)
)

// WithReservedRank ranks the accounts; without it a reserved one is RankReserved (A131).
func WithReservedRank(rank func(num string) int) Option {
	return func(e *Engine) { e.reservedRank = rank }
}

// WithReservedRankRead reads the ranks afresh; a reserved hand-over checks them again before its switch (A131).
func WithReservedRankRead(read func() func(num string) int) Option {
	return func(e *Engine) { e.rankRead = read }
}

// WithShareReason names an account's numbers in the events of a reserved hand-over and stay (A140).
func WithShareReason(why func(num string) string) Option {
	return func(e *Engine) { e.shareWhy = why }
}

// WithUnservable names the derived models no usable account can serve; the
// poll event reports them (DESIGN A91). The engine never counts them.
func WithUnservable(models []string) Option {
	return func(e *Engine) { e.unservable = append([]string(nil), models...) }
}

// WithServes restricts targets to the accounts serving a live session's model (A106).
func WithServes(model string, serves func(num string) bool) Option {
	return func(e *Engine) { e.servesModel, e.serves = model, serves }
}

// WithStartHoldToken is the token StartSelection holds under, "" for new (DESIGN A105).
func WithStartHoldToken(token string) Option { return func(e *Engine) { e.holdToken = token } }

func WithOpusDrain(opusOnly func() bool) Option { return func(e *Engine) { e.opusOnly = opusOnly } }

// WithEnabled is the on/off each tick reads first (DESIGN A83); nil means on.
func WithEnabled(enabled func() bool) Option { return func(e *Engine) { e.enabled = enabled } }

func WithOAuthClient(c oauth.Client) Option { return func(e *Engine) { e.oauth = c } }

// WithLogger injects the logger for the idle-hold-exceeded warning and the
// uuid-backfill debug line (default nil = no-op).
func WithLogger(l *logging.Logger) Option { return func(e *Engine) { e.log = l } }

func WithStatePath(path string) Option { return func(e *Engine) { e.statePath = path } }

// NewEngine builds an engine. settings is the frozen policy value; models are
// parsed once here (05§8) and pinned via SetPollPolicyInputs so the collector
// plans on the same threshold/models the engine decides with.
func NewEngine(sw Switcher, s settings.AutoSwitchSettings, onEvent func(Event), dryRun bool, opts ...Option) *Engine {
	e := &Engine{
		sw:      sw,
		models:  settings.ParseModelNames(s.Model),
		onEvent: onEvent,
		dryRun:  dryRun,
		clk:     clock.System{},
		sleeper: realSleeper{},
		rng:     rand.Float64,
		stopCh:  make(chan struct{}),
		wakeCh:  make(chan struct{}, 1),
	}
	sv := s
	e.settings.Store(&sv)
	for _, o := range opts {
		o(e)
	}
	if e.oauth == nil {
		e.oauth = oauth.NewHTTPClient()
	}
	if e.statePath == "" {
		e.statePath = StatePath(sw.BackupDir())
	}
	e.lockPath = stateLockPath(e.statePath)
	// Poll plans must key on the same bars/models the engine decides with.
	sw.SetPollPolicyInputs(pollThreshold(s, e.models), e.models)
	return e
}

func (e *Engine) currentSettings() settings.AutoSwitchSettings {
	return *e.settings.Load()
}

// ApplyThreshold moves only the 7d bar (DESIGN A34); it pins models from settings, never e.models (tick goroutine only).
func (e *Engine) ApplyThreshold(threshold float64) {
	s := e.currentSettings()
	s.SevenDayThreshold = threshold
	e.settings.Store(&s)
	models := settings.ParseModelNames(s.Model)
	e.sw.SetPollPolicyInputs(pollThreshold(s, models), models)
}

// pollThreshold is the lowest bar in force: the planner compares it against the binding headroom.
func pollThreshold(s settings.AutoSwitchSettings, models []string) float64 {
	lowest := math.Min(s.SevenDayThreshold, s.FiveHourThreshold)
	if len(models) > 0 {
		lowest = math.Min(lowest, s.ModelThreshold)
	}
	return lowest
}

// Stop is latching and idempotent: safe before the loop starts and more than once (DESIGN §4 row 2).
func (e *Engine) Stop() {
	e.stopOnce.Do(func() { close(e.stopCh) })
	// Non-blocking wake so a sleeping loop returns immediately.
	select {
	case e.wakeCh <- struct{}{}:
	default:
	}
}

func (e *Engine) Wake() {
	select {
	case e.wakeCh <- struct{}{}:
	default:
	}
}

// emit does not recover callback panics: a broken frontend should fail loudly.
func (e *Engine) emit(ev Event) { e.onEvent(ev) }

// isReserved reports whether the engine leaves num to Fable work (DESIGN A71).
func (e *Engine) isReserved(num string) bool { return e.reserved != nil && e.reserved(num) }

func (e *Engine) servesAccount(num string) bool { return e.serves == nil || e.serves(num) }

// shareReason is the account's Fable reserve in words, "" without one (A140).
func (e *Engine) shareReason(num string) string {
	if e.shareWhy == nil {
		return ""
	}
	return e.shareWhy(num)
}

func (e *Engine) rank(num string) int {
	switch {
	case e.reservedRank != nil:
		return e.reservedRank(num)
	case e.isReserved(num):
		return RankReserved
	}
	return RankFree
}

// nowSeconds returns wall time as fractional Unix seconds (Python self.clock()).
func (e *Engine) nowSeconds() float64 { return clock.Seconds(e.clk) }

// nowISO returns _now_iso(): the injected wall clock as RFC3339 seconds with a
// Z suffix (deterministic under clock.Fake; Python uses datetime.now(utc)).
func (e *Engine) nowISO() string {
	return e.clk.Now().UTC().Format("2006-01-02T15:04:05") + "Z"
}
