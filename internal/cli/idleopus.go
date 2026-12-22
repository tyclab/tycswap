//go:build linux

package cli

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// hookBudget is the time the SessionStart hook gives itself, well inside
// the hook timeout flakelab sets (45 s): binding, locks, the idle Opus move,
// the placement and the follow-up run all share its deadline.
var hookBudget = 40 * time.Second

// placementReserve is the part of the hook's time kept for the placement
// that follows an idle Opus move: one wait for the client's token refresh.
const placementReserve = cclock.DefaultTimeoutS + time.Second

// beforeIdleOpusGuard is a test seam, nil in production: it runs under the
// switch's locks just before the idle Opus move's guard rechecks.
var beforeIdleOpusGuard func()

// idleOpusDestination: the hook's Opus session belongs on the default login
// at dir, whose verified enabled OAuth account target.number leaves Opus out
// of its allocation, auto-switch is on and no other session uses the default
// login; the hook's placement may then move that login.
func idleOpusDestination(view *store.Store, link, model string, target mythosPlacement) bool {
	return model == "opus" && target.dir == view.DefaultProfileDir() && target.allocation != "" && view.AccountKindFor(target.number) == "oauth" &&
		settings.Load(view.BackupDir()).Enabled && reporting.DefaultLoginIdle(view.BackupDir(), link)
}

// moveIdleDefaultForOpus moves the idle default login off an account whose
// allocation leaves Opus out, to an account that holds Opus and has room,
// before deadline: the one switch of a shared login a hook makes. The switch
// rechecks under its own locks that the default login is still idle, that
// the session still waits on the login it came up on and that both accounts
// are still the ones it read.
func moveIdleDefaultForOpus(sw *core.Switcher, session, link string, deadline time.Time) autoswitch.IdleOpusOutcome {
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	root := view.BackupDir()
	reads, err := idleOpusReadsFor(view, link)
	if err != nil {
		return autoswitch.IdleOpusOutcome{Reason: "not-idle", Detail: err.Error()}
	}
	source, live, sourceIdentity, identities, snapshot := reads.source, reads.live, reads.sourceIdentity, reads.identities, reads.snapshot
	guard := func(target string) error {
		if beforeIdleOpusGuard != nil {
			beforeIdleOpusGuard()
		}
		// The switch holds the store lock; the session records' lock follows
		// it, as every move of a session takes them.
		wait := time.Until(deadline)
		if wait <= 0 {
			return errors.New("the hook's time ran out")
		}
		return filelock.New(filepath.Join(root, ".default_models.lock"), wait).With(func() error {
			if !reporting.DefaultLoginIdle(root, link) {
				return errors.New("another session uses the default login")
			}
			rec, ok, err := reporting.LookupSessionLink(root, session)
			if err != nil || !ok || rec.Token != filepath.Base(link) || rec.Target != source || rec.Placed {
				return errors.New("the session no longer waits on the login it came up on")
			}
			data, err := view.SequenceForUpdate()
			if err != nil {
				return err
			}
			if current := view.ResolveOwnerSlot(data); current.Slot != live || !maps.Equal(view.AccountIdentity(current.Slot), sourceIdentity) ||
				!maps.Equal(view.AccountIdentity(target), identities[target]) {
				return errors.New("an account changed")
			}
			return nil
		})
	}
	return autoswitch.IdleOpusMove(autoswitchAdapter{sw}, snapshot, guard, deadline,
		autoswitch.WithClock(sw.Clk), autoswitch.WithOAuthClient(sw.OAuth), autoswitch.WithStatePath(sw.StatePath()))
}

// hookBudgetClient bounds what a run inside the hook asks the network: a
// refresh starts only while the hook's deadline leaves the client's own
// bounds for it and is never cut short once sent; a read ends with the
// deadline.
type hookBudgetClient struct {
	oauth.Client
	deadline time.Time
}

func (c hookBudgetClient) Refresh(ctx context.Context, creds string) oauth.RefreshOutcome {
	if time.Until(c.deadline) < oauth.DefaultRefreshSendTimeout+oauth.DefaultRefreshReplyTimeout {
		return oauth.RefreshOutcome{Error: oauth.ErrTransient}
	}
	return c.Client.Refresh(ctx, creds)
}

func (c hookBudgetClient) Profile(ctx context.Context, accessToken string) *oauth.Identity {
	ctx, cancel := context.WithDeadline(ctx, c.deadline)
	defer cancel()
	return c.Client.Profile(ctx, accessToken)
}

func (c hookBudgetClient) Usage(ctx context.Context, accessToken string) (map[string]any, error) {
	ctx, cancel := context.WithDeadline(ctx, c.deadline)
	defer cancel()
	return c.Client.Usage(ctx, accessToken)
}

func (c hookBudgetClient) ModelCatalog(ctx context.Context, accessToken string) (*oauth.ModelCatalog, error) {
	ctx, cancel := context.WithDeadline(ctx, c.deadline)
	defer cancel()
	return c.Client.ModelCatalog(ctx, accessToken)
}

// idleOpusReads is what the idle Opus move reads of the default login for
// the session on link: the login it came up on, the default login's account
// and identity, and the snapshot of the move's candidates.
type idleOpusReads struct {
	source, live   string
	sourceIdentity map[string]string
	identities     map[string]map[string]string
	snapshot       func() (autoswitch.IdleOpusSnapshot, error)
}

func idleOpusReadsFor(view *store.Store, link string) (idleOpusReads, error) {
	root := view.BackupDir()
	source, err := os.Readlink(link)
	if err != nil {
		return idleOpusReads{}, err
	}
	data, err := view.SequenceForUpdate()
	if err != nil {
		return idleOpusReads{}, err
	}
	live := view.ResolveOwnerSlot(data)
	sourceIdentity := view.AccountIdentity(live.Slot)
	identities := map[string]map[string]string{}
	excludesOpus := func(data *store.SequenceData, num string) bool {
		models, allocated := store.ModelsFrom(data, num)
		return allocated && !slices.Contains(models, "opus")
	}
	snapshot := func() (autoswitch.IdleOpusSnapshot, error) {
		set := settings.Load(root)
		data, err := view.SequenceForUpdate()
		if err != nil {
			return autoswitch.IdleOpusSnapshot{}, err
		}
		current := view.ResolveOwnerSlot(data)
		if !set.Enabled || current.Slot == "" || current.Slot != live.Slot || !maps.Equal(view.AccountIdentity(current.Slot), sourceIdentity) ||
			current.Source == store.SourceConfig || current.Source == store.SourceLastInstall || store.DisabledFrom(data, current.Slot) ||
			view.AccountKindFor(current.Slot) != "oauth" || !excludesOpus(data, current.Slot) || !reporting.DefaultLoginIdle(root, link) {
			return autoswitch.IdleOpusSnapshot{}, errors.New("the default login is in use or its account changed")
		}
		var candidates []string
		ids := map[string]usage.Identity{}
		for _, n := range data.Sequence {
			num := strconv.Itoa(n)
			if num == current.Slot || view.AccountKindFor(num) != "oauth" || store.DisabledFrom(data, num) || excludesOpus(data, num) || !view.RotationEligible(data, num) {
				continue
			}
			_, email, org, err := view.ResolveAccountFrom(data, num)
			if err != nil {
				continue
			}
			candidates, ids[num] = append(candidates, num), usage.Identity{Email: email, OrgUUID: org}
		}
		health := view.LoginHealth(data, reporting.LineageDefault)
		candidates = slices.DeleteFunc(candidates, func(num string) bool { return health[num].NoTarget() })
		entries := view.Usage.Entries(ids)
		now := view.Clk.Now()
		candidates = autoswitch.KnownRoomTargets(candidates, entries, set, "opus", now)
		candidates = slices.DeleteFunc(candidates, func(num string) bool {
			id := view.AccountIdentity(num)
			if previous, ok := identities[num]; ok && !maps.Equal(previous, id) {
				return true
			}
			identities[num] = id
			return false
		})
		return autoswitch.IdleOpusSnapshot{Current: current.Slot, Candidates: candidates, Entries: entries, Settings: set,
			ReservedRank: defaultSessionPolicy(view, set, now).StartRank}, nil
	}
	return idleOpusReads{source: source, live: live.Slot, sourceIdentity: sourceIdentity, identities: identities, snapshot: snapshot}, nil
}
