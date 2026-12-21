//go:build linux

package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/termsafe"
)

// pollIntervalS is the main snapshot poll cadence.
const pollIntervalS = 3 * time.Second

// flashS is how long a just-refreshed row stays highlighted.
const flashS = 1500 * time.Millisecond

// screen is one entry in the app's screen stack. The top screen receives key
// messages; every screen's view may be rendered (only the top is shown here).
type screen interface {
	update(m *Model, msg tea.Msg) tea.Cmd
	view(m *Model) string
}

// snapshotObserver is a screen that reacts to a fresh AccountsSnapshot
// (Textual's self.watch(app, "snapshot", cb); watch fires immediately on mount
// and on every assignment).
type snapshotObserver interface {
	onSnapshot(m *Model) tea.Cmd
}

// screenExiter is a screen with on_unmount cleanup (the Auto screen).
type screenExiter interface {
	onExit(m *Model) tea.Cmd
}

// screenMounter is a screen with an on_mount step run once when it is pushed
// (the Auto screen's engine/store-only setup).
type screenMounter interface {
	onMount(m *Model) tea.Cmd
}

// toast is one transient notification (Textual's app.notify).
type toast struct {
	id       int
	message  string
	title    string
	severity string // "" | "warning" | "error"
}

// Model is the whole bubbletea application. Single-flight guards (busy,
// refreshing) are plain bools, safe because Update is single-goroutine; the
// I/O goroutines only ever send messages.
type Model struct {
	facade    Facade
	newEngine EngineFactory
	source    snapshotSource
	multi     providerWiring
	start     string
	// actionLog records a change and its actor; nil records nothing.
	actionLog func(change, actor string)

	snapshot         *reporting.AccountsSnapshot
	busy             bool
	refreshing       bool
	fullNext         bool
	storeOnly        bool
	lastRefreshError string
	thresholdPct     *float64

	stack   []screen
	toasts  []toast
	notices *noticeCollector

	width, height int
	toastSeq      int
	flashSeq      int
	returnCode    int
	quitting      bool
}

// Option customizes the Model at construction.
type Option func(*Model)

// WithEngineFactory injects the auto-switch engine factory. Without
// it, the Auto screen opens but its engine is inert.
func WithEngineFactory(fn EngineFactory) Option { return func(m *Model) { m.newEngine = fn } }

// WithActionLog records each change the TUI makes, as "<change> by tui" in
// tycswap.log; without it nothing is recorded.
func WithActionLog(fn func(change, actor string)) Option { return func(m *Model) { m.actionLog = fn } }

// newModel builds the application model. threshold_pct is
// loaded once from settings; any load failure falls back to nil (bare except).
func newModel(f Facade, start string, opts ...Option) *Model {
	m := &Model{
		facade:  f,
		source:  snapshotSource{facade: f},
		start:   start,
		notices: &noticeCollector{},
	}
	for _, o := range opts {
		o(m)
	}
	if t := loadThreshold(f.BackupDir()); t != nil {
		m.thresholdPct = t
	}
	// Mount sequence: push the dashboard, then stack Watch when
	// start=="watch" so Esc lands on the dashboard, not exit.
	m.stack = []screen{newDashboardScreen()}
	if start == "watch" {
		m.pushScreen(newWatchScreen())
	}
	return m
}

// Run launches the TUI over a Facade and returns the process exit code. start is "dashboard" or "watch".
func Run(f Facade, start string, opts ...Option) int {
	m := newModel(f, start, opts...)
	// While bubbletea holds the raw-mode alt-screen, silence the human-output
	// seams the mutating lifecycle ops and the oauth persist-failure path write
	// to; otherwise their stdout text corrupts the display. The facade already
	// returns structured results the TUI renders itself, so this printed text is redundant here.
	restore := redirectHumanOutput(m.notices)
	defer restore()
	// The alt screen is declared by View (bubbletea v2 has no WithAltScreen).
	p := tea.NewProgram(m)
	final, err := p.Run()
	if err != nil {
		return 1
	}
	return final.(*Model).returnCode
}

// redirectHumanOutput retargets the package-level human-output seams for the
// duration of a TUI session and returns a closure that restores them. It uses
// each package's RedirectOutput, which swaps the destination atomically, so the
// redirect/restore never races the auto-switch engine goroutine writing a
// warning concurrently (FINDING 5: Engine.Stop does not join its goroutine).
//
// lifecycle output goes to io.Discard: its lines are the human CLI echoes of the
// mutating ops, redundant here because the facade returns structured results the
// TUI renders itself and every lifecycle warning
// also reaches the persistent log. oauth output is NOT discarded (FINDING 6):
// the persist-failure warning is the only user-visible surface for a lost-
// refresh-token condition, so it is routed into notices, whose lines
// the Update goroutine drains into warning toasts.
func redirectHumanOutput(notices *noticeCollector) func() {
	restoreLifecycle := lifecycle.RedirectOutput(io.Discard)
	restoreOAuth := oauth.RedirectOutput(notices)
	return func() {
		restoreOAuth()
		restoreLifecycle()
	}
}

// drainNotices turns any collected human-output warnings (the oauth persist-
// failure line) into warning toasts. Called on the Update goroutine.
func (m *Model) drainNotices() []tea.Cmd {
	if m.notices == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, line := range m.notices.drain() {
		cmds = append(cmds, m.notify(line, "", "warning"))
	}
	return cmds
}

// Init fires the immediate refresh and arms the periodic poll (the
// interval plus one immediate _tick).
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.tickRefresh(), pollTickCmd())
}

// Update is the single message dispatcher. App-level messages mutate
// shared state here; key messages route to the top screen.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case pollTickMsg:
		cmds := []tea.Cmd{m.tickRefresh(), pollTickCmd()}
		cmds = append(cmds, m.drainNotices()...)
		return m, tea.Batch(cmds...)

	case refreshDoneMsg:
		m.multi.adopt(msg.owners)
		return m, m.applySnapshot(msg.snap)

	case actionDoneMsg:
		cmds := append([]tea.Cmd{m.actionDone(msg)}, m.drainNotices()...)
		// Every stacked screen learns a write landed (the Settings screen
		// re-reads its rows on it); the list screens ignore it.
		cmds = append(cmds, m.routeToObservers(msg))
		return m, tea.Batch(cmds...)

	case flashClearMsg:
		return m, m.routeToObservers(msg)

	case toastExpireMsg:
		m.removeToast(msg.id)
		return m, nil

	case engineEventMsg, engineStoppedMsg:
		return m, m.routeEngine(msg)

	// Key presses and pastes go to the top screen; bubbletea v2 delivers a
	// bracketed paste as a PasteMsg, not as a key.
	case tea.KeyPressMsg, tea.PasteMsg:
		return m, m.top().update(m, msg)
	}
	return m, nil
}

// View renders the top screen, its keybinding footer, and any active toasts.
// The footer bar sits on the last row (with toasts stacked just above it) when
// the terminal height is known; a primary screen supplies its footer bindings
// via footerScreen, while modals — which cover the footer and carry their own
// inline hints — do not. The whole session runs in the alt screen.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

// render builds the screen content View shows.
func (m *Model) render() string {
	if m.quitting {
		return ""
	}
	body := m.top().view(m)
	var bottom []string
	for _, t := range m.toasts {
		bottom = append(bottom, renderToast(t))
	}
	if fs, ok := m.top().(footerScreen); ok {
		bottom = append(bottom, m.renderFooter(fs.footerBindings(m)))
	}
	if len(bottom) == 0 {
		return body
	}
	bottomBlock := strings.Join(bottom, "\n")
	sep := "\n"
	if m.height > 0 {
		if gap := m.height - lipgloss.Height(body) - lipgloss.Height(bottomBlock); gap > 0 {
			sep = strings.Repeat("\n", gap+1)
		}
	}
	return body + sep + bottomBlock
}

// contentHeight is the number of rows a primary screen's body may occupy before
// View's bottom chrome (toasts + footer) would push its top off the alt-screen.
// It equals the terminal height minus the exact height of that bottom block, so
// a screen that caps its flexing region to this value can never overflow. A
// return of -1 means the terminal size is not yet known — screens fall back to
// rendering everything (their pre-size behavior). See viewport.go for the per-
// screen flex/pin discipline that consumes this budget.
func (m *Model) contentHeight() int {
	if m.height <= 0 {
		return -1
	}
	reserved := 0
	for _, t := range m.toasts {
		reserved += lipgloss.Height(renderToast(t))
	}
	if _, ok := m.top().(footerScreen); ok {
		reserved++ // the footer bar is always one row
	}
	h := m.height - reserved
	if h < 0 {
		h = 0
	}
	return h
}

// -- screen stack ------------------------------------------------------------

// top returns the active (top-of-stack) screen.
func (m *Model) top() screen { return m.stack[len(m.stack)-1] }

// pushScreen pushes a screen (Textual push_screen). A snapshotObserver is
// immediately handed the current snapshot (Textual watch init=True).
func (m *Model) pushScreen(s screen) tea.Cmd {
	m.stack = append(m.stack, s)
	var cmds []tea.Cmd
	if mnt, ok := s.(screenMounter); ok {
		if c := mnt.onMount(m); c != nil {
			cmds = append(cmds, c)
		}
	}
	if obs, ok := s.(snapshotObserver); ok && m.snapshot != nil {
		if c := obs.onSnapshot(m); c != nil {
			cmds = append(cmds, c)
		}
	}
	return tea.Batch(cmds...)
}

// popScreen pops the top screen (Textual pop_screen), running its on_unmount if
// it has one. Never pops the last (dashboard) screen.
func (m *Model) popScreen() tea.Cmd {
	if len(m.stack) <= 1 {
		return nil
	}
	top := m.stack[len(m.stack)-1]
	m.stack = m.stack[:len(m.stack)-1]
	if ex, ok := top.(screenExiter); ok {
		return ex.onExit(m)
	}
	return nil
}

// dismissModal pops the current modal and runs an optional follow-up
// (push_screen(modal, callback) → the callback on dismissal).
func (m *Model) dismissModal(after func(m *Model) tea.Cmd) tea.Cmd {
	cmd := m.popScreen()
	if after != nil {
		if a := after(m); a != nil {
			return tea.Batch(cmd, a)
		}
	}
	return cmd
}

// routeToObservers hands a message to every stacked snapshot observer (Textual
// watchers fire regardless of which screen is on top).
func (m *Model) routeToObservers(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for _, s := range m.stack {
		if obs, ok := s.(interface {
			onMessage(m *Model, msg tea.Msg) tea.Cmd
		}); ok {
			if c := obs.onMessage(m, msg); c != nil {
				cmds = append(cmds, c)
			}
		}
	}
	return tea.Batch(cmds...)
}

// routeEngine hands an engine message to the Auto screen if one is stacked.
func (m *Model) routeEngine(msg tea.Msg) tea.Cmd {
	for _, s := range m.stack {
		if a, ok := s.(*autoScreen); ok {
			return a.onEngineMsg(m, msg)
		}
	}
	return nil
}

// -- snapshot poll loop ---------------------------------------------

// pollTickCmd re-arms the periodic poll.
func pollTickCmd() tea.Cmd {
	return tea.Tick(pollIntervalS, func(time.Time) tea.Msg { return pollTickMsg{} })
}

// tickRefresh is the _tick body: start a refresh pass unless one is in flight. full is the queued full-flag, consumed here.
func (m *Model) tickRefresh() tea.Cmd {
	if m.refreshing {
		return nil
	}
	m.refreshing = true
	full := m.fullNext
	m.fullNext = false
	return m.refreshCmd(full, m.storeOnly)
}

// refreshCmd runs one blocking snapshot pass off the Update goroutine.
func (m *Model) refreshCmd(full, storeOnly bool) tea.Cmd {
	if c := m.multiRefreshCmd(full, storeOnly); c != nil {
		return c
	}
	src := m.source
	return func() tea.Msg {
		return refreshDoneMsg{snap: src.take(full, storeOnly)}
	}
}

// requestRefresh arms a full pass (if full) then triggers a tick.
func (m *Model) requestRefresh(full bool) tea.Cmd {
	if full {
		m.fullNext = true
	}
	return m.tickRefresh()
}

// setStoreOnly switches the poller between network-eligible and store-only and
// refreshes immediately (used by the Auto screen).
func (m *Model) setStoreOnly(value bool) tea.Cmd {
	m.storeOnly = value
	return m.requestRefresh(false)
}

// applySnapshot lands a completed pass and fans it out to observers
// (Python's _apply_snapshot + the reactive watch).
func (m *Model) applySnapshot(snap *reporting.AccountsSnapshot) tea.Cmd {
	m.refreshing = false
	m.lastRefreshError = ""
	m.snapshot = snap
	var cmds []tea.Cmd
	for _, s := range m.stack {
		if obs, ok := s.(snapshotObserver); ok {
			if c := obs.onSnapshot(m); c != nil {
				cmds = append(cmds, c)
			}
		}
	}
	return tea.Batch(cmds...)
}

// -- mutating actions -----------------------------------------------

// startAction funnels every mutating operation through the single-flight busy
// gate. A second concurrent action is refused with a warning toast.
func (m *Model) startAction(label string, fn func() (map[string]any, error), showOutput bool) tea.Cmd {
	if m.busy {
		return m.notify("Another action is still running", "", "warning")
	}
	m.busy = true
	return func() tea.Msg {
		return actionDoneMsg{label: label, result: runAction(fn), showOutput: showOutput}
	}
}

// actionDone is the exact _action_done dispatch order (load-bearing).
func (m *Model) actionDone(msg actionDoneMsg) tea.Cmd {
	m.busy = false
	cmds := []tea.Cmd{m.requestRefresh(false)}

	if !msg.result.OK {
		m.pushScreen(&outputModal{title: msg.label + " — failed", output: msg.result.Message})
		return tea.Batch(cmds...)
	}
	payload := msg.result.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	if _, isSwitch := payload["switched"]; isSwitch {
		if truthy(payload["switched"]) {
			target := switchTarget(payload)
			cmds = append(cmds, m.notify("Switched to "+target, "Switch", ""))
		} else {
			reason := reasonString(payload)
			cmds = append(cmds, m.notify(reason, "No switch", "warning"))
		}
		return tea.Batch(cmds...)
	}
	if notice, _ := payload["notice"].(string); notice != "" {
		cmds = append(cmds, m.notify(notice, "", ""))
	}
	if fl := msg.result.firstLine(); fl != "" && !msg.showOutput {
		cmds = append(cmds, m.notify(fl, "", ""))
		if w := msg.result.Warning; w != "" {
			cmds = append(cmds, m.notify(w, "", "warning"))
		}
	} else {
		// Remove and disable carry no payload and an empty message, so they get this toast too (issue #3).
		cmds = append(cmds, m.notify(msg.label+" completed", "", ""))
	}
	return tea.Batch(cmds...)
}

// switchTarget builds the "Switched to X" target: to.email, else
// "account <number>".
func switchTarget(payload map[string]any) string {
	to, _ := payload["to"].(map[string]any)
	if to != nil {
		if email, ok := to["email"].(string); ok && email != "" {
			return email
		}
		if num := to["number"]; num != nil {
			// number arrives as a *int (jsonout.AccountRef) for a real switch or
			// a plain int (dry-run refOf); AccountNumberStr renders both, where
			// the naive %v of the local helper printed a *int's pointer address.
			return "account " + autoswitch.AccountNumberStr(num)
		}
	}
	return "account <nil>"
}

// reasonString reads payload.reason, defaulting to "no switch performed".
func reasonString(payload map[string]any) string {
	if r, ok := payload["reason"].(string); ok && r != "" {
		return r
	}
	return "no switch performed"
}

// -- account operations ---------------------------------------------

// doSwitch switches to a specific account. A switch onto an
// API-key account is not asked about here: the switch layer refuses it with a
// message that points at `tycswap switch <n>`, which asks.
func (m *Model) doSwitch(id string) tea.Cmd {
	t := m.resolveRow(id)
	if t.codex != nil {
		return m.codexSwitch(t)
	}
	if t.provider == reporting.ProviderAgy {
		return m.agySwitch(t)
	}
	if row := m.accountByID(id); row != nil && row.Disabled {
		return m.notify("Enable account "+t.number+" before selecting it.", "Account disabled", "warning")
	}
	number := t.number
	return m.startAction("Switch to account "+number, func() (map[string]any, error) {
		res, err := m.facade.SwitchTo(number, true)
		return m.loggedSwitch(number, res, err)
	}, false)
}

// switchBest runs the best-pick strategy.
func (m *Model) switchBest() tea.Cmd {
	best := "best"
	return m.startAction("Switch (best)", func() (map[string]any, error) {
		res, err := m.facade.Switch(&best, true)
		return m.loggedSwitch("", res, err)
	}, false)
}

// logAction records a change the TUI made.
func (m *Model) logAction(change string) {
	if m.actionLog != nil {
		m.actionLog(change, "tui")
	}
}

// loggedSwitch passes a switch's result on, recording it when it moved the
// login; number names the target when the payload does not.
func (m *Model) loggedSwitch(number string, res map[string]any, err error) (map[string]any, error) {
	if to, moved := jsonout.SwitchedTo(res); err == nil && moved {
		if to == "" {
			to = number
		}
		m.logAction("Switched to account " + to)
	}
	return res, err
}

// toggleDisabled holds an account out of rotation or returns it, reading the
// direction from the live snapshot. A number not in
// the snapshot is silently dropped.
func (m *Model) toggleDisabled(id string) tea.Cmd {
	acc := m.accountByID(id)
	if acc == nil {
		return nil
	}
	t := m.resolveRow(id)
	if t.codex != nil {
		return m.codexToggleDisabled(t, !acc.Disabled)
	}
	if t.provider == reporting.ProviderAgy {
		return m.agyToggleDisabled(t, !acc.Disabled)
	}
	number := t.number
	target := !acc.Disabled
	verb := "Enable"
	if target {
		verb = "Disable"
	}
	return m.startAction(fmt.Sprintf("%s account %s", verb, number), func() (map[string]any, error) {
		if err := m.facade.SetAccountDisabled(number, target); err != nil {
			return nil, err
		}
		m.logAction(verb + "d account " + number)
		return nil, nil
	}, false)
}

// confirmRemove pushes the remove-confirmation modal for an account read
// from the live snapshot, and re-checks that account's identity before firing.
func (m *Model) confirmRemove(acc reporting.AccountSnapshot) tea.Cmd {
	if t := m.resolveRow(rowID(acc)); t.codex != nil {
		return m.codexConfirmRemove(t, rowID(acc), acc)
	} else if t.provider == reporting.ProviderAgy {
		return m.agyConfirmRemove(t, rowID(acc), acc)
	}
	number, email, orgUUID := acc.Number, acc.Email, acc.OrgUUID
	return m.pushScreen(&confirmModal{
		title:    "Remove account",
		yesLabel: "Remove",
		focusYes: true,
		message: fmt.Sprintf("Remove account %s (%s)?\n\nIts stored credentials and config backup are deleted.",
			number, termsafe.Strip(email)),
		onDone: func(m *Model, confirmed bool) tea.Cmd {
			if !confirmed {
				return nil
			}
			// The identity the user agreed to, re-checked against the roster as it is
			// now. The poll keeps running while the modal is up — Update handles
			// pollTickMsg whatever screen is top — so the sentence on screen can go
			// stale before it is answered, and a slot is re-fillable. The test is the
			// composite (email, organizationUuid), the same one
			// lifecycle.RemoveAccount applies under its own lock and for the same
			// reason: an email alone cannot tell two same-email accounts apart
			// (issue #2).
			live := m.accountByNumber(number)
			switch {
			case live == nil:
				return m.vanishedToast(number)
			case live.Email != email || live.OrgUUID != orgUUID:
				return m.notify(fmt.Sprintf("Account %s is now %s — nothing removed", number, live.Email),
					"Remove account", "warning")
			}
			return m.startAction("Remove account "+number, func() (map[string]any, error) {
				return nil, m.facade.RemoveAccount(number, true)
			}, false)
		},
	})
}

// vanishedToast reports a per-account action whose target left the roster between
// the keypress and the dispatch (issue #2).
func (m *Model) vanishedToast(number string) tea.Cmd {
	return m.notify(rowNoun(number)+" is no longer managed", "", "warning")
}

// addCurrent pushes the add-current-login confirmation.
func (m *Model) addCurrent() tea.Cmd {
	return m.pushScreen(&confirmModal{
		title:    "Add account",
		yesLabel: "Add",
		focusYes: true,
		message: "Back up the current Claude Code login as a managed account?\n\n" +
			"If this account is already managed, its stored credentials are refreshed in place.",
		onDone: func(m *Model, confirmed bool) tea.Cmd {
			if !confirmed {
				return nil
			}
			return m.startAction("Add current login", func() (map[string]any, error) {
				return nil, m.facade.AddAccount(nil, false, nil)
			}, true)
		},
	})
}

// addToken pushes the add-token modal, then handles its form.
func (m *Model) addToken() tea.Cmd {
	return m.pushScreen(&addTokenModal{
		onDone: func(m *Model, form *tokenForm) tea.Cmd {
			if form == nil {
				return nil
			}
			return m.runTokenForm(form)
		},
	})
}

// runTokenForm applies a submitted add-token form, guarding an occupied slot
// with an overwrite confirmation only when a slot was explicitly typed.
func (m *Model) runTokenForm(form *tokenForm) tea.Cmd {
	run := func(m *Model) tea.Cmd {
		var slotArg *string
		if form.Slot != nil {
			s := strconv.Itoa(*form.Slot)
			slotArg = &s
		}
		return m.startAction("Add account from token", func() (map[string]any, error) {
			if noter, ok := m.facade.(tokenNoter); ok {
				hint, err := noter.AddAccountFromTokenNoting(form.Token, form.BaseURL, form.Email, slotArg, true)
				if err != nil || hint == "" {
					return nil, err
				}
				return map[string]any{"notice": hint}, nil
			}
			if form.BaseURL == "" {
				return nil, m.facade.AddAccountFromToken(form.Token, form.Email, slotArg, true)
			}
			adder, ok := m.facade.(baseURLAdder)
			if !ok {
				return nil, errNoBaseURL
			}
			return nil, adder.AddAccountFromTokenWithBaseURL(form.Token, form.BaseURL, form.Email, slotArg, true)
		}, true)
	}
	occupant := m.slotOccupant(form.Slot)
	if occupant != "" {
		return m.pushScreen(&confirmModal{
			title:    "Overwrite slot",
			yesLabel: "Overwrite",
			focusYes: true,
			message:  fmt.Sprintf("Slot %d is occupied by %s. Overwrite?", *form.Slot, occupant),
			onDone: func(m *Model, confirmed bool) tea.Cmd {
				if !confirmed {
					return nil
				}
				return run(m)
			},
		})
	}
	return run(m)
}

// slotOccupant returns the email occupying a slot, or "".
// slot nil (unspecified) or a nil snapshot always returns "" (no check).
func (m *Model) slotOccupant(slot *int) string {
	if slot == nil || m.snapshot == nil {
		return ""
	}
	want := strconv.Itoa(*slot)
	for _, acc := range m.snapshot.Accounts {
		if acc.Number == want {
			return termsafe.Strip(acc.Email)
		}
	}
	return ""
}

// -- navigation -----------------------------------------------------

// refreshFull is action_refresh_full: a full (fetch=None) pass + a toast. Not a
// bypass of the store's pacing.
func (m *Model) refreshFull() tea.Cmd {
	return tea.Batch(m.requestRefresh(true), m.notify("Refreshing usage…", "", ""))
}

// openAuto pushes the Auto screen unless it is already the top.
func (m *Model) openAuto() tea.Cmd {
	if _, ok := m.top().(*autoScreen); ok {
		return nil
	}
	return m.pushScreen(newAutoScreen())
}

// openSettings pushes the Settings screen unless it is already the top
// (the same idempotence openAuto has).
func (m *Model) openSettings() tea.Cmd {
	if _, ok := m.top().(*settingsScreen); ok {
		return nil
	}
	return m.pushScreen(newSettingsScreen())
}

// openWatch pushes a Watch screen unless the top already is one.
func (m *Model) openWatch() tea.Cmd {
	if _, ok := m.top().(*watchScreen); ok {
		return nil
	}
	return m.pushScreen(newWatchScreen())
}

// quit exits the program cleanly (return code 0).
func (m *Model) quit() tea.Cmd {
	m.quitting = true
	m.returnCode = 0
	return tea.Quit
}

// -- helpers -----------------------------------------------------------------

// accountByNumber returns the snapshot account with this number, or nil.
func (m *Model) accountByNumber(number string) *reporting.AccountSnapshot {
	if m.snapshot == nil {
		return nil
	}
	for i := range m.snapshot.Accounts {
		if a := m.snapshot.Accounts[i]; rowID(a) == number || a.Key() == number {
			return &m.snapshot.Accounts[i]
		}
	}
	return nil
}

// notify appends a toast and schedules its expiry.
func (m *Model) notify(message, title, severity string) tea.Cmd {
	m.toastSeq++
	id := m.toastSeq
	m.toasts = append(m.toasts, toast{id: id, message: message, title: title, severity: severity})
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return toastExpireMsg{id: id} })
}

// removeToast drops a toast by id.
func (m *Model) removeToast(id int) {
	out := m.toasts[:0]
	for _, t := range m.toasts {
		if t.id != id {
			out = append(out, t)
		}
	}
	m.toasts = out
}

// renderToast styles one toast line by severity.
func renderToast(t toast) string {
	color := colForeground
	switch t.severity {
	case "warning":
		color = colSevWarn
	case "error":
		color = colSevCrit
	}
	text := t.message
	if t.title != "" {
		text = t.title + ": " + text
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(text)
}

// truthy reports Python truthiness for a JSON value used in switch payloads.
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
	}
	return true
}
