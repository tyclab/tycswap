//go:build linux

package cli

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

func isMythosDirectory(root, dir string) bool {
	if dir == "" || !namesFableStore(filepath.Dir(dir), store.MythosLoginRoot(root)) {
		return false
	}
	return validMythosDigest(filepath.Base(dir))
}

func validMythosDigest(digest string) bool {
	_, err := hex.DecodeString(digest)
	return len(digest) == 64 && err == nil
}

var errNoMythosQuota = errors.New("no available Mythos login has quota")
var errNoMythosLogin = errors.New("no enabled account that runs Mythos (its model catalog or a force) has an independent Mythos login")

type mythosPlacement struct {
	dir, number, name, allocation string
	// notice is the placement's diagnosis of why a resume left its recorded
	// login.
	notice string
	// spent: a session leaves the login it came up on for this one although
	// it is at its limit; a start opens on it although no login has room.
	spent bool
	// shared: a new Mythos session goes to the default login for want of a
	// Mythos login with room and counts as Mythos demand there.
	shared bool
	// fallback: a Mythos session stays on the own login it came up on, at
	// its limit, for want of a Mythos login with room.
	fallback bool
}

var askPlacement = func(streams ioStreams, question, detail string, printMode bool) (bool, error) {
	in, inputOK := streams.in.(*os.File)
	out, outputOK := streams.err.(*os.File)
	if printMode || !inputOK || !outputOK || !humanTerminal(isTTY(in), isTTY(out)) {
		if broker := os.Getenv("TYCSWAP_PLACEMENT_BROKER"); broker != "" {
			fmt.Fprintln(streams.err, "Operator decision needed:", question)
			return askPlacementBroker(broker, question, detail)
		}
		return false, fmt.Errorf("operator decision needed: %s Run in a terminal or configure TYCSWAP_PLACEMENT_BROKER", question)
	}
	i, _, ok := askMenu(streams, question, []string{"Wait", placementUse}, "")
	return ok && i == 1, nil
}

// mythosMovePlacement places a session afresh; on is the Mythos login it was
// placed on before, "" for none.
func mythosMovePlacement(view *store.Store, on string) (mythosPlacement, error) {
	set, err := loadStartSettings(view.BackupDir())
	if err != nil {
		return mythosPlacement{}, err
	}
	return mythosTickPlacement(view, "", on, set, false)
}

func mythosHandSelection(view *store.Store, set settings.AutoSwitchSettings, readOnly bool) (string, string) {
	path := autoswitch.MythosStatePath(view.BackupDir())
	var warn func(error)
	if !readOnly {
		warn = func(err error) {
			logging.NewWithClock(view.BackupDir(), false, view.Clk).Warningf("Ignoring unreadable Mythos switch cooldown at %s: %v", path, err)
		}
	}
	return autoswitch.HandSelection(path, view.Clk, set, warn)
}

// handMythosChoice resolves a manual cooldown against the current selection.
func handMythosChoice(view *store.Store, selected string, set settings.AutoSwitchSettings, dryRun bool) (mythosPlacement, string, error) {
	var none mythosPlacement
	if selected == "" {
		return none, "", nil
	}
	num, hold := mythosHandSelection(view, set, dryRun)
	if num == "" {
		return none, "", nil
	}
	data, err := view.SequenceForUpdate()
	if err != nil {
		return none, "", err
	}
	login, err := view.MythosLogin(data, num)
	if err != nil || !login.Ready || filepath.Base(login.Dir) != selected {
		return none, "", err
	}
	return mythosPlacement{dir: login.Dir, number: num, name: store.AccountNameFrom(data, num)}, hold, nil
}

// mythosTickPlacement places the session on sourceDir, or with sourceDir "" a
// session afresh, for which the login on stays a choice although it has ended.
func mythosTickPlacement(view *store.Store, sourceDir, on string, set settings.AutoSwitchSettings, dryRun bool) (mythosPlacement, error) {
	selected, err := store.SelectedMythosDigest(view.BackupDir())
	if err != nil {
		return mythosPlacement{}, err
	}
	if sourceDir != "" {
		choice, hold, err := handMythosChoice(view, selected, set, dryRun)
		if err != nil {
			return mythosPlacement{}, err
		}
		if !set.Enabled || hold != "" {
			if choice.dir != sourceDir {
				return choice, nil
			}
			return mythosPlacement{}, nil
		}
	}
	if sourceDir != "" {
		data, err := view.SequenceForUpdate()
		if err != nil {
			return mythosPlacement{}, err
		}
		if owner := store.MythosLoginOwner(data, filepath.Base(sourceDir)); owner != "" && store.DisabledFrom(data, owner) {
			return chooseMythosLeaving(view, sourceDir, selected, set)
		}
	}
	return chooseMythosLogin(view, mythosFamily, mythosLoginRequest{source: sourceDir, on: on, selected: selected}, set)
}

// chooseMythosLeaving chooses for a session on source, a disabled account's
// Mythos login. The login in use comes first whatever its allocation; where
// that raises the allocation question, another login may need none.
func chooseMythosLeaving(view *store.Store, source, selected string, set settings.AutoSwitchSettings) (mythosPlacement, error) {
	next, err := chooseMythosLogin(view, mythosFamily, mythosLoginRequest{source: source, selected: selected}, set)
	if err != nil || next.allocation == "" {
		return next, err
	}
	return chooseMythosLogin(view, mythosFamily, mythosLoginRequest{source: source}, set)
}

// mythosLoginRequest: on is a login the choice may take although it has ended,
// for the session is on it; it changes no order.
type mythosLoginRequest struct {
	bound, source, on, selected string
}

func chooseMythosLogin(view *store.Store, model string, req mythosLoginRequest, set settings.AutoSwitchSettings) (mythosPlacement, error) {
	data, err := view.SequenceForUpdate()
	if err != nil {
		return mythosPlacement{}, err
	}
	var sourceNumber string
	var candidates []string
	placements := map[string]mythosPlacement{}
	ids := map[string]usage.Identity{}
	// Read here too: a caller leaves it out of req to choose past it.
	inUse, _ := store.SelectedMythosDigest(view.BackupDir())
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		dir, ready := view.MythosLoginOffered(data, num, inUse, req.bound, filepath.Base(req.source), filepath.Base(req.on))
		if !ready || req.bound != "" && filepath.Base(dir) != req.bound {
			continue
		}
		candidates = append(candidates, num)
		if dir == req.source {
			sourceNumber = num
		}
		placement := mythosPlacement{dir: dir, number: num, name: store.AccountNameFrom(data, num)}
		if models, explicit := store.ModelsFrom(data, num); explicit && !slices.Contains(models, model) {
			placement.allocation = strings.Join(models, ", ")
		}
		placements[num] = placement
		_, email, org, _ := view.ResolveAccountFrom(data, num)
		ids[num] = usage.Identity{Email: email, OrgUUID: org}
	}
	if len(candidates) == 0 {
		if req.bound != "" {
			return mythosPlacement{}, fmt.Errorf("%w for this resume", errRecordedLoginUnavailable)
		}
		return mythosPlacement{}, fmt.Errorf("%w for this start", errNoMythosLogin)
	}
	entries := view.Usage.Entries(ids)
	for num, entry := range entries {
		entries[num] = entry.AccountReading()
	}
	now := view.Clk.Now()
	rank := autoswitch.InitialPlacementTargets
	if req.source != "" {
		rank = autoswitch.KnownRoomTargets
		// Finish an earlier rotation even if the old login's quota has since reset.
		if req.selected != "" && filepath.Base(req.source) != req.selected {
			for _, n := range rank(candidates, entries, set, model, now) {
				if filepath.Base(placements[n].dir) == req.selected {
					return placements[n], nil
				}
			}
		}
		if limits, _ := modelLimitWindows(entries[sourceNumber], model, now); sourceNumber != "" && len(limits) == 0 {
			return mythosPlacement{}, nil
		}
	}
	ranked := rank(candidates, entries, set, model, now)
	if len(ranked) == 0 {
		return mythosPlacement{}, fmt.Errorf("%w for %s", errNoMythosQuota, model)
	}
	return rankedMythosChoice(view, req, ranked, placements, set), nil
}

// spentLoginNotice is the start notice's beginning for a resume off a
// recorded login at its limit.
func spentLoginNotice(number string) string {
	return "Account-" + number + "'s Mythos login, where this session last ran, is at its limit; resuming on "
}

// errRecordedLoginUnavailable: a session's recorded Mythos login is no ready
// login the request allows.
var errRecordedLoginUnavailable = errors.New("the session's recorded login is unavailable")

// lostLoginNotice is the start notice's beginning for a resume off a lost
// login, naming its account while the roster still has it.
func lostLoginNotice(number string) string {
	if number == "" {
		return "The Mythos login this session last ran on is unavailable; resuming on "
	}
	return "Account-" + number + "'s Mythos login, where this session last ran, is unavailable; resuming on "
}

// mythosLoginAccount is the account whose Mythos login directory is digest.
func mythosLoginAccount(view *store.Store, data *store.SequenceData, digest string) string {
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if _, email, org, err := view.ResolveAccountFrom(data, num); err == nil && filepath.Base(store.MythosLoginDir(view.BackupDir(), email, org)) == digest {
			return num
		}
	}
	return ""
}

// allocatedMythos: num's model allocation, explicit or derived, includes Mythos.
func allocatedMythos(data *store.SequenceData, num string) bool {
	models, explicit := store.ModelsFrom(data, num)
	return !explicit || slices.Contains(models, mythosFamily)
}

// rankedMythosChoice is the login with room the ranking chooses: the selected
// one first, then the best ranked without an allocation question.
func rankedMythosChoice(view *store.Store, req mythosLoginRequest, ranked []string, placements map[string]mythosPlacement, set settings.AutoSwitchSettings) mythosPlacement {
	selectedFirst(ranked, placements, req.selected)
	// A hand-selected account with room is the start target, including when
	// the existing allocation question must be answered before launch.
	if req.selected != "" && req.source == "" && filepath.Base(placements[ranked[0]].dir) == req.selected && placements[ranked[0]].allocation != "" {
		hand, _ := mythosHandSelection(view, set, true)
		if hand == ranked[0] {
			return placements[hand]
		}
	}
	for _, num := range ranked {
		if placements[num].allocation == "" {
			return placements[num]
		}
	}
	return placements[ranked[0]]
}

// selectedFirst moves the selected login to the front of ranked, in place.
func selectedFirst(ranked []string, placements map[string]mythosPlacement, selected string) []string {
	if selected != "" {
		if preferred := slices.IndexFunc(ranked, func(num string) bool { return filepath.Base(placements[num].dir) == selected }); preferred > 0 {
			num := ranked[preferred]
			copy(ranked[1:], ranked[:preferred])
			ranked[0] = num
		}
	}
	return ranked
}

func firstMythosReturn(candidates []string, entries map[string]usage.UsageEntry, model string, now time.Time) (string, time.Time) {
	var number string
	var earliest time.Time
	for _, num := range candidates {
		_, reset := modelLimitWindows(entries[num], model, now)
		if !reset.IsZero() && (earliest.IsZero() || reset.Before(earliest)) {
			number, earliest = num, reset
		}
	}
	return number, earliest
}

const nativeMythosModel = "claude-mythos-5-2"

func identitySetting(key string) bool {
	for _, override := range launch.AuthOverrideEnvVars {
		if envKeyIs(key, override) {
			return true
		}
	}
	return envKeyIs(key, "CLAUDE_CONFIG_DIR")
}

func independentProviderOverride(key string) bool {
	switch key {
	case "ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_FOUNDRY":
		return true
	}
	return strings.HasPrefix(key, "ANTHROPIC_") && strings.HasSuffix(key, "_BASE_URL")
}
