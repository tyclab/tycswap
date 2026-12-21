//go:build linux

package autoswitch

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/usage"
)

// GuardedSwitcher switches the default login to num only while guard, run
// under the switch's own locks, accepts the switch.
type GuardedSwitcher interface {
	SwitchToWhen(num string, guard func() error) (map[string]any, error)
}

// IdleOpusSnapshot is what the idle Opus move reads of the default login:
// its account, the accounts it may move to and their cached usage.
type IdleOpusSnapshot struct {
	Current    string
	Candidates []string
	Entries    map[string]usage.UsageEntry
	Settings   settings.AutoSwitchSettings
	// ReservedRank orders the candidates as the engine does.
	ReservedRank func(string) int
}

// IdleOpusOutcome is the idle Opus move's result: Switched with From and To,
// else Reason and Detail say why the default login stayed.
type IdleOpusOutcome struct {
	Switched bool
	From, To string
	Reason   string
	Detail   string
}

var errIdleOpusChanged = errors.New("the default login or its candidates changed")

// IdleOpusMove moves the idle default login to the best ranked candidate
// before deadline: the one switch of a shared login a hook makes, for an Opus
// session whose default login's account leaves Opus out. A candidate whose
// stored login is fresh is taken without network; a near-expiry one is
// refreshed only while the deadline leaves the client's own bounds for the
// refresh, which is then never cut short. The switch settles under the state
// lock through the guarded switch, whose guard(target) rechecks at the write
// boundary that the move still stands; a declined guard, a lock not had in
// time or no ready candidate leaves the default login as it is.
func IdleOpusMove(sw Switcher, snapshot func() (IdleOpusSnapshot, error), guard func(target string) error, deadline time.Time, opts ...Option) IdleOpusOutcome {
	e := idleOpusEngine(sw, opts)
	snap, err := snapshot()
	if err != nil {
		return idleOpusFailure("not-idle", err)
	}
	e.settings.Store(&snap.Settings)
	e.models = settings.ParseModelNames(snap.Settings.Model)
	quarantined := quarantinedSet(e.readState())
	candidates := slices.DeleteFunc(slices.Clone(snap.Candidates), func(num string) bool { return quarantined[num] })
	ranked := snap.start().rank(candidates, e.models, e.clk.Now())
	var near []string
	var failures []string
	try := func(target string) (IdleOpusOutcome, bool) {
		switch status := e.freshenTarget(target, sw.AccountEmail(target)); status {
		case "ok":
			return e.settleIdleOpusMove(snapshot, guard, target, deadline), true
		case "invalid_grant", "identity-conflict":
			if err := e.quarantine(target, sw.AccountEmail(target), status); err != nil {
				return idleOpusFailure("quarantine-failed", err), true
			}
			failures = append(failures, "Account-"+target+": "+status)
		default:
			failures = append(failures, "Account-"+target+": "+status)
		}
		return IdleOpusOutcome{}, false
	}
	for _, row := range ranked {
		if row.tier == startAtLimit {
			continue
		}
		if e.nearExpiry(row.num) {
			near = append(near, row.num)
			continue
		}
		if outcome, done := try(row.num); done {
			return outcome
		}
	}
	for _, target := range near {
		if time.Until(deadline) < oauth.DefaultRefreshSendTimeout+oauth.DefaultRefreshReplyTimeout {
			failures = append(failures, "Account-"+target+": no time left to refresh its login")
			continue
		}
		if outcome, done := try(target); done {
			return outcome
		}
	}
	detail := "no account that holds Opus in its allocation could take the default login"
	if len(failures) > 0 {
		detail += " (" + strings.Join(failures, "; ") + ")"
	}
	return IdleOpusOutcome{Reason: "none-usable", Detail: detail}
}

func (s IdleOpusSnapshot) start() StartSnapshot {
	return StartSnapshot{Current: s.Current, IdleOpus: true, ReservedRank: s.ReservedRank, Candidates: s.Candidates, Entries: s.Entries, Settings: s.Settings}
}

// nearExpiry: num's stored login expires within the freshening buffer.
func (e *Engine) nearExpiry(num string) bool {
	if e.sw.AccountKindFor(num) == "api_key" {
		return false
	}
	data := oauth.ExtractOAuthData(e.sw.ReadAccountCredentials(num, e.sw.AccountEmail(num)))
	if data == nil {
		return false
	}
	ms, ok := numOfAny(data["expiresAt"])
	return ok && e.nowSeconds()*1000+FreshenBufferMS >= ms
}

// settleIdleOpusMove re-reads the snapshot under the state lock and switches
// to target through the guarded switch, stamping the switch in the same
// state write.
func (e *Engine) settleIdleOpusMove(snapshot func() (IdleOpusSnapshot, error), guard func(string) error, target string, deadline time.Time) IdleOpusOutcome {
	guarded, ok := e.sw.(GuardedSwitcher)
	if !ok {
		return idleOpusFailure("switch-failed", errors.New("the switch cannot be guarded"))
	}
	wait := time.Until(deadline)
	if wait <= 0 {
		return idleOpusFailure("timed-out", errors.New("the hook's time ran out"))
	}
	outcome := IdleOpusOutcome{}
	err := filelock.New(e.lockPath, wait).With(func() error {
		current, err := snapshot()
		if err != nil {
			return err
		}
		state := e.readState()
		if !slices.Contains(current.Candidates, target) || quarantinedSet(state)[target] {
			return errIdleOpusChanged
		}
		if ranked := current.start().rank([]string{target}, settings.ParseModelNames(current.Settings.Model), e.clk.Now()); len(ranked) == 0 || ranked[0].tier == startAtLimit {
			return errIdleOpusChanged
		}
		result, err := guarded.SwitchToWhen(target, func() error {
			if !time.Now().Before(deadline) {
				return errors.New("the hook's time ran out")
			}
			return guard(target)
		})
		if err != nil {
			return err
		}
		if result == nil || !truthy(result["switched"]) {
			return errIdleOpusChanged
		}
		outcome = IdleOpusOutcome{Switched: true, From: current.Current, To: target}
		stampSwitch(state, target, e.nowSeconds(), false)
		if err := e.writeState(state); err != nil {
			outcome.Detail = "Could not record the auto-switch cooldown: " + err.Error()
		}
		return nil
	})
	if err != nil {
		return idleOpusFailure("declined", err)
	}
	return outcome
}

func idleOpusFailure(reason string, err error) IdleOpusOutcome {
	return IdleOpusOutcome{Reason: reason, Detail: err.Error()}
}

func idleOpusEngine(sw Switcher, opts []Option) *Engine {
	e := &Engine{sw: sw, clk: clock.System{}, oauth: oauth.NewHTTPClient(), onEvent: func(Event) {}}
	for _, opt := range opts {
		opt(e)
	}
	if e.statePath == "" {
		e.statePath = StatePath(sw.BackupDir())
	}
	e.lockPath = stateLockPath(e.statePath)
	return e
}

// IdleOpusPreview reports whether the idle Opus move has a candidate below
// its limits, as a start previews the move its hook makes. It freshens the
// stored login of each near-expiry candidate while deadline leaves the
// client's own bounds for the refresh, and switches nothing.
func IdleOpusPreview(sw Switcher, snapshot func() (IdleOpusSnapshot, error), deadline time.Time, opts ...Option) bool {
	e := idleOpusEngine(sw, opts)
	snap, err := snapshot()
	if err != nil {
		return false
	}
	e.settings.Store(&snap.Settings)
	e.models = settings.ParseModelNames(snap.Settings.Model)
	quarantined := quarantinedSet(e.readState())
	candidates := slices.DeleteFunc(slices.Clone(snap.Candidates), func(num string) bool { return quarantined[num] })
	room := false
	for _, row := range snap.start().rank(candidates, e.models, e.clk.Now()) {
		if row.tier == startAtLimit {
			continue
		}
		room = true
		if e.nearExpiry(row.num) && time.Until(deadline) >= oauth.DefaultRefreshSendTimeout+oauth.DefaultRefreshReplyTimeout {
			e.freshenTarget(row.num, sw.AccountEmail(row.num))
		}
	}
	return room
}
