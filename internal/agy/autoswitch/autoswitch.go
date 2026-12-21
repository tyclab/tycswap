//go:build linux

// Package autoswitch implements threshold rotation for Agy accounts.
package autoswitch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/reporting"
)

const (
	OutcomeOK         = "ok"
	OutcomeSwitched   = "switched"
	OutcomeBlocked    = "blocked"
	OutcomeNoAccounts = "no-accounts"
	OutcomeError      = "error"
)

func BindingPct(usage map[string]any) *float64 { return switcher.BindingPct(usage) }

type Tick struct {
	Outcome     string
	Detail      string
	SwitchedTo  string
	RunningPIDs []int
}

func (t Tick) Human() string {
	base := "agy: " + t.Outcome
	if t.Detail != "" {
		base = "agy: " + t.Detail
	}
	if len(t.RunningPIDs) > 0 {
		pids := make([]string, len(t.RunningPIDs))
		for i, p := range t.RunningPIDs {
			pids[i] = fmt.Sprint(p)
		}
		base += " — running agy (pid " + strings.Join(pids, ", ") + ") keeps its old login and will overwrite antigravity-oauth-token on its next token refresh until restarted"
	}
	return base
}

type Source interface {
	AccountsSnapshot(ctx context.Context, fetch map[string]bool) reporting.AccountsSnapshot
	SwitchableAccountNumbers() []string
	SwitchTo(ctx context.Context, identifier string) (switcher.SwitchResult, error)
}

var _ Source = (*switcher.Switcher)(nil)

type AutoSwitcher struct {
	Switcher   Source
	Threshold  float64
	Hysteresis float64
}

func New(sw Source, threshold, hysteresis float64) *AutoSwitcher {
	if sw == nil {
		sw = switcher.New(switcher.Options{})
	}
	return &AutoSwitcher{Switcher: sw, Threshold: threshold, Hysteresis: hysteresis}
}

func (a *AutoSwitcher) snapshot(ctx context.Context) (snap reporting.AccountsSnapshot, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return a.Switcher.AccountsSnapshot(ctx, nil), nil
}

func (a *AutoSwitcher) Tick(ctx context.Context, dryRun bool) Tick {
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
	return Tick{Outcome: OutcomeSwitched, Detail: "switched " + move, SwitchedTo: best, RunningPIDs: res.RunningPIDs}
}
