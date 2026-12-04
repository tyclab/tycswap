package cli

import (
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

// selectIdleOpusStart is the one start that switches a shared login instead of
// coming up on a start login's own login: an Opus start moves the idle default
// login off an account whose model allocation leaves Opus out. It stays on the
// default route even if preparation fails: the final credential check must
// ask/refuse before launching, not at the hook.
func selectIdleOpusStart(link string, stderr io.Writer) bool {
	sw, err := newSwitcher(store.Options{OAuth: oauth.NewHTTPClient(), Keychain: keychain.Security{}, Stderr: io.Discard, SkipMigrations: true})
	if err != nil {
		return false
	}
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	data, err := view.SequenceForUpdate()
	if err != nil {
		return false
	}
	set, err := loadStartSettings(view.BackupDir())
	if err != nil || !set.Enabled {
		return false
	}
	live := view.ResolveOwnerSlot(data)
	models, allocated := store.ModelsFrom(data, live.Slot)
	if live.Slot == "" || live.Source == store.SourceConfig || live.Source == store.SourceLastInstall || store.DisabledFrom(data, live.Slot) || !store.StartLoginFrom(data, live.Slot) || !allocated || slices.Contains(models, "opus") {
		return false
	}
	// Not idle at the first read is no change: the start stays and the
	// allocation question decides, without a notice. Only a failed recheck is one.
	if !reporting.DefaultLoginIdle(view.BackupDir(), link) {
		return true
	}
	identities := map[string]map[string]string{}
	sourceIdentity := view.AccountIdentity(live.Slot)
	snapshot := func() (autoswitch.StartSnapshot, error) {
		snap, err := readStartSnapshotFor(sw, "", "opus")
		if err != nil {
			return snap, err
		}
		data, err := view.SequenceForUpdate()
		if err != nil {
			return snap, err
		}
		current := view.ResolveOwnerSlot(data)
		models, allocated := store.ModelsFrom(data, current.Slot)
		if !snap.Settings.Enabled || current.Slot != live.Slot || !maps.Equal(view.AccountIdentity(current.Slot), sourceIdentity) || current.Source == store.SourceConfig || current.Source == store.SourceLastInstall || snap.CurrentDisabled || !store.StartLoginFrom(data, current.Slot) || !allocated || slices.Contains(models, "opus") || !reporting.DefaultLoginIdle(view.BackupDir(), link) {
			return snap, fmt.Errorf("idle Opus start eligibility changed")
		}
		snap.CurrentMarked = false
		snap.IdleOpus = true
		snap.ReservedRank = defaultSessionPolicy(view, set, view.Clk.Now()).StartRank
		snap.Candidates = slices.DeleteFunc(snap.Candidates, func(num string) bool {
			models, allocated := store.ModelsFrom(data, num)
			return allocated && !slices.Contains(models, "opus")
		})
		snap.Candidates = autoswitch.KnownRoomTargets(snap.Candidates, snap.Entries, snap.Settings, "opus", view.Clk.Now())
		snap.Candidates = slices.DeleteFunc(snap.Candidates, func(num string) bool {
			id := view.AccountIdentity(num)
			if previous, ok := identities[num]; ok && !maps.Equal(previous, id) {
				return true
			}
			identities[num] = id
			return false
		})
		return snap, nil
	}
	outcome := autoswitch.StartSelection(autoswitchAdapter{sw}, "", snapshot, autoswitch.WithClock(sw.Clk), autoswitch.WithOAuthClient(sw.OAuth), autoswitch.WithStatePath(sw.StatePath()))
	if outcome.Detail != "" {
		reportStartSelection(sw, stderr, outcome.Detail)
	}
	if outcome.Switched {
		sw.Log.Action("Switched to account "+outcome.To, "start")
		curStart().update(func(t *startTrace) { t.login = "the default login, account " + outcome.To })
	}
	return true
}
