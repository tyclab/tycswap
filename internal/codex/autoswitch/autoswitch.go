//go:build linux

// autoswitch.go — threshold rotation for Codex accounts beside the Claude engine (claude-swap PR #252 codex/autoswitch.py).
// Deliberately not a genericized Claude engine: Codex needs only usage, a threshold and hysteresis; cadence is the usage cache's job.
// A switch rewrites ~/.codex/auth.json, but a running codex session keeps the old account until restarted, so ticks report its PIDs.
package autoswitch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/codex/switcher"
	"github.com/tyclab/tycswap/internal/reporting"
)

const (
	OutcomeOK         = "ok"
	OutcomeSwitched   = "switched"
	OutcomeBlocked    = "blocked"
	OutcomeNoAccounts = "no-accounts"
	OutcomeError      = "error"
)

// BindingPct is the utilization that decides an account's fate: the worst of
// its five_hour and seven_day windows, or nil without a measurement. Codex has
// no per-model windows. Values read back from the usage store are
// json.Number; every numeric form is accepted. The rule itself lives in
// switcher (switch best shares it); this is the autoswitch.py entry point.
func BindingPct(usage map[string]any) *float64 { return switcher.BindingPct(usage) }

// Tick is what one auto-switch pass decided, and why.
type Tick struct {
	Outcome     string
	Detail      string
	SwitchedTo  string // "" unless Outcome is OutcomeSwitched
	RunningPIDs []int
}

// Human always names the provider: two engines share one event stream.
func (t Tick) Human() string {
	base := "codex: " + t.Outcome
	if t.Detail != "" {
		base = "codex: " + t.Detail
	}
	if len(t.RunningPIDs) > 0 {
		pids := make([]string, len(t.RunningPIDs))
		for i, p := range t.RunningPIDs {
			pids[i] = fmt.Sprint(p)
		}
		base += " — restart codex (pid " + strings.Join(pids, ", ") + ") for it to take effect"
	}
	return base
}

type Source interface {
	AccountsSnapshot(ctx context.Context, fetch map[string]bool) reporting.AccountsSnapshot
	SwitchableAccountNumbers() []string
	SwitchTo(ctx context.Context, identifier string) (switcher.SwitchResult, error)
}

var _ Source = (*switcher.Switcher)(nil)

// AutoSwitcher is threshold rotation for Codex accounts.
type AutoSwitcher struct {
	Switcher   Source
	Threshold  float64
	Hysteresis float64
}

// codex/autoswitch.py defaults are threshold 90 and hysteresis 10.
func New(sw Source, threshold, hysteresis float64) *AutoSwitcher {
	if sw == nil {
		sw = switcher.New(switcher.Options{})
	}
	return &AutoSwitcher{Switcher: sw, Threshold: threshold, Hysteresis: hysteresis}
}

// snapshot takes one pass, turning a panic into an error: a tick never raises.
func (a *AutoSwitcher) snapshot(ctx context.Context) (snap reporting.AccountsSnapshot, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return a.Switcher.AccountsSnapshot(ctx, nil), nil
}

// Tick runs one decision pass. It never panics or returns an error; failures
// are OutcomeError ticks.
func (a *AutoSwitcher) Tick(ctx context.Context, dryRun bool) Tick {
	// fetch=nil: every account eligible; the usage cache's poll plan keeps this from a request per account.
	snap, err := a.snapshot(ctx)
	if err != nil {
		return Tick{Outcome: OutcomeError, Detail: fmt.Sprintf("snapshot failed (%v)", err)}
	}

	rotatable := map[string]bool{}
	for _, n := range a.Switcher.SwitchableAccountNumbers() {
		rotatable[n] = true
	}
	var accounts []reporting.AccountSnapshot
	for _, acc := range snap.Accounts {
		if rotatable[acc.Number] {
			accounts = append(accounts, acc)
		}
	}
	if len(accounts) == 0 {
		return Tick{Outcome: OutcomeNoAccounts, Detail: "no rotatable accounts"}
	}

	var active *reporting.AccountSnapshot
	for i := range accounts {
		if accounts[i].IsActive {
			active = &accounts[i]
			break
		}
	}
	if active == nil {
		return Tick{Outcome: OutcomeOK, Detail: "no managed account active"}
	}

	now := time.Now()
	if snap.TakenAt > 0 {
		now = time.Unix(0, int64(snap.TakenAt*1e9))
	}
	activePct := switcher.DecisionPctAt(active.Usage, now)
	if activePct == nil {
		// No measurement is not no usage: switching on unknown data would move the user for no reason.
		return Tick{Outcome: OutcomeOK, Detail: fmt.Sprintf("account %s usage unknown", active.Number)}
	}
	if *activePct < a.Threshold {
		return Tick{Outcome: OutcomeOK, Detail: fmt.Sprintf("account %s at %.0f%% (below threshold)", active.Number, *activePct)}
	}

	best := ""
	var bestPct *float64
	for _, c := range accounts {
		if c.Number == active.Number {
			continue
		}
		pct := switcher.DecisionPctAt(c.Usage, now)
		if pct == nil || *pct >= a.Threshold {
			continue
		}
		// Must beat the active account by the hysteresis margin, or two
		// accounts hovering at the line would ping-pong every tick.
		if *pct > *activePct-a.Hysteresis {
			continue
		}
		if bestPct == nil || *pct < *bestPct {
			best, bestPct = c.Number, pct
		}
	}
	if best == "" {
		return Tick{Outcome: OutcomeBlocked, Detail: fmt.Sprintf("account %s at %.0f%% and no better candidate", active.Number, *activePct)}
	}

	move := fmt.Sprintf("%s (%.0f%%) -> %s (%.0f%%)", active.Number, *activePct, best, *bestPct)
	if dryRun {
		return Tick{Outcome: OutcomeOK, Detail: "would switch " + move}
	}

	res, err := a.Switcher.SwitchTo(ctx, best)
	if err != nil {
		return Tick{Outcome: OutcomeError, Detail: fmt.Sprintf("switch failed: %v", err)}
	}
	// The switch already detected running sessions; an empty list means
	// nothing was running, not that nobody looked, so it is never re-probed.
	return Tick{Outcome: OutcomeSwitched, Detail: "switched " + move, SwitchedTo: best, RunningPIDs: res.RunningPIDs}
}
