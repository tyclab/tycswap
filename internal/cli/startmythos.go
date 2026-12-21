//go:build linux

package cli

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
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
	// notice is start's line for a start on a start login, seed the login it
	// records as the selection when there is none.
	notice, seed string
	// spent: a session leaves the login it came up on for this one although
	// it is at its limit; a start opens on it although no login has room.
	spent bool
	// onDefault: no Mythos login has room and the start runs on the default
	// login, whose account runs Mythos and has room.
	onDefault bool
	// moveTo: the default login's account is at its limit and the start first
	// moves the default login to this account, which has Mythos room.
	moveTo string
	// fresh: a resume of another model leaves its recorded Mythos login and
	// starts as a new session of its model.
	fresh bool
	// named: the Mythos login of an --account that is no start login, which the
	// start came up off; ret the same while auto-switch is off, for the
	// session's SessionStart hook to move it there.
	named, ret string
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

func selectMythosStart(root, model, account string, args []string, streams ioStreams, linked bool, approved mythosPlacement) (mythosPlacement, error) {
	session := resumedSession(args)
	locate := func() (mythosPlacement, error) {
		return locateStartMythos(root, model, account, session, linked)
	}
	proposed, err := locate()
	if err != nil || proposed.allocation == "" || proposed == approved {
		return proposed, err
	}
	if err := confirmStartAllocation(proposed.name, proposed.allocation, model, proposed.spent, args, streams); err != nil {
		return mythosPlacement{}, err
	}
	current, err := locate()
	if err != nil {
		return mythosPlacement{}, err
	}
	if current.number != proposed.number || current.dir != proposed.dir || current.allocation != proposed.allocation || current.name != proposed.name || current.onDefault != proposed.onDefault {
		return mythosPlacement{}, fmt.Errorf("account or allocation changed while awaiting the answer; retry the start")
	}
	return current, nil
}

func locateMythosLogin(root, model, account, session string) (mythosPlacement, error) {
	return locateStartMythos(root, model, account, session, true)
}

// locateStartMythos is a Mythos start's login. A linked start, fresh or a
// resume, begins on a start login.
func locateStartMythos(root, model, account, session string, linked bool) (mythosPlacement, error) {
	var scope string
	if sessionUUID.MatchString(session) {
		var err error
		scope, err = reporting.SessionBinding(root, session)
		if err != nil {
			return mythosPlacement{}, err
		}
	}
	if strings.HasPrefix(scope, "fable/") {
		return mythosPlacement{}, nil
	}
	bound, dedicated := strings.CutPrefix(scope, "mythos/")
	if scope != "" && !dedicated {
		return mythosPlacement{}, fmt.Errorf("the session's recorded login identity is invalid")
	}
	if !dedicated && model != mythosFamily {
		return mythosPlacement{}, nil
	}
	if dedicated && !validMythosDigest(bound) {
		return mythosPlacement{}, fmt.Errorf("the session's recorded login identity is invalid")
	}
	if _, err := os.Stat(store.MythosLoginRoot(root)); os.IsNotExist(err) {
		var placement mythosPlacement
		if !dedicated || model == mythosFamily {
			placement = mythosWithoutLogins(root, model, account)
		}
		if dedicated && placement.notice == "" {
			placement.notice = lostLoginNotice("") + "the default login."
		}
		return placement, nil
	} else if err != nil {
		return mythosPlacement{}, err
	}
	if problem := startStoreProblem(root); problem != "" {
		return mythosPlacement{}, fmt.Errorf("could not verify the Mythos store at %s", root)
	}
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err != nil {
		return mythosPlacement{}, err
	}
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	set, err := loadStartSettings(root)
	if err != nil {
		return mythosPlacement{}, err
	}
	selected := ""
	if linked && account == "" {
		// The link creator reports a damaged selection and falls back to this direct placement.
		selected, _ = store.SelectedMythosDigest(root)
	}
	return chooseMythosLogin(view, model, mythosLoginRequest{account: account, bound: bound, selected: selected, start: true, startLogins: linked}, set)
}

// mythosWithoutLogins is a Mythos start's placement on a box that never
// signed a Mythos login in: the default login as it is while its account
// runs Mythos, else none, and the start selects on the default login.
func mythosWithoutLogins(root, model, account string) mythosPlacement {
	if account != "" || startStoreProblem(root) != "" {
		return mythosPlacement{}
	}
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err != nil {
		return mythosPlacement{}
	}
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	data, err := view.SequenceForUpdate()
	if err != nil {
		return mythosPlacement{}
	}
	if placement, err := mythosOnDefaultLogin(view, data, model, mythosLoginRequest{start: true}, nil); err == nil && placement.onDefault {
		return placement
	}
	return mythosPlacement{}
}

// mythosMovePlacement is where a move to Mythos goes; unreadable settings
// place with the defaults.
func mythosMovePlacement(view *store.Store) (mythosPlacement, error) {
	return mythosTickPlacement(view, "", settings.Load(view.BackupDir()), false)
}

func mythosHandSelection(view *store.Store, set settings.AutoSwitchSettings, readOnly bool) (string, string) {
	path := mythosStatePath(view.BackupDir())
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

func mythosTickPlacement(view *store.Store, sourceDir string, set settings.AutoSwitchSettings, dryRun bool) (mythosPlacement, error) {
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
	return chooseMythosLogin(view, mythosFamily, mythosLoginRequest{source: sourceDir, selected: selected}, set)
}

type mythosLoginRequest struct {
	account, bound, source, selected string
	start                            bool
	// startLogins: a linked start, which begins on a start login.
	startLogins bool
}

func chooseMythosLogin(view *store.Store, model string, req mythosLoginRequest, set settings.AutoSwitchSettings) (mythosPlacement, error) {
	data, err := view.SequenceForUpdate()
	if err != nil {
		return mythosPlacement{}, err
	}
	if req.account != "" {
		req.account, _, _, err = view.ResolveAccountFrom(data, req.account)
		if err != nil {
			return mythosPlacement{}, err
		}
	}
	var sourceNumber string
	// logins are the ready logins; candidates those the request allows.
	var logins, candidates []string
	boundReady := false
	placements := map[string]mythosPlacement{}
	ids := map[string]usage.Identity{}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		dir, ready := view.MythosLoginReady(data, num)
		boundReady = boundReady || ready && filepath.Base(dir) == req.bound
		allowed := (req.account == "" || req.account == num) && (req.bound == "" || filepath.Base(dir) == req.bound)
		if !ready || !allowed && !req.startLogins {
			continue
		}
		logins = append(logins, num)
		if allowed {
			candidates = append(candidates, num)
			if dir == req.source {
				sourceNumber = num
			}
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
		if req.bound != "" && req.start && !boundReady {
			return resumeOffLostLogin(view, data, model, req, set)
		}
		if req.bound != "" {
			return mythosPlacement{}, fmt.Errorf("%w for this resume", errRecordedLoginUnavailable)
		}
		return mythosOnDefaultLogin(view, data, model, req, fmt.Errorf("%w for this start", errNoMythosLogin))
	}
	entries := view.Usage.Entries(ids)
	for num, entry := range entries {
		entry.AuthDeadStrikes = 0 // credential failures belong to the default grant, independently of shared quota
		entries[num] = entry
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
	if req.bound != "" && req.start && len(ranked) == 0 {
		if model != "" && model != mythosFamily {
			return mythosPlacement{notice: spentLoginNotice(candidates[0]) + "the login a new " + familyName(model) + " session gets.", fresh: true}, nil
		}
		if placement, ok, err := resumeOffSpentLogin(view, model, req, set, candidates[0]); ok {
			return placement, err
		}
	}
	var choice mythosPlacement
	if len(ranked) > 0 {
		choice = rankedMythosChoice(view, req, ranked, placements, set)
	}
	if req.startLogins {
		room, would := ranked, choice.number
		if req.account != "" || req.bound != "" {
			room = selectedFirst(autoswitch.InitialPlacementTargets(logins, entries, set, model, now), placements, req.selected)
		}
		if req.bound != "" {
			would = candidates[0]
		}
		if login, ok := startLoginInstead(view, data, req, logins, ranked, room, would, placements, set); ok {
			if login.ret != "" && len(ranked) == 0 {
				if number, reset := firstMythosReturn(candidates, entries, model, now); number != "" {
					login.notice = strings.TrimSuffix(login.notice, ".") + " and returns " + oauth.ResetClockString(reset, now) + "."
				}
			}
			return login, nil
		}
	}
	if len(ranked) == 0 {
		err := fmt.Errorf("%w for %s", errNoMythosQuota, model)
		if !req.start {
			return mythosPlacement{}, err
		}
		if number, reset := firstMythosReturn(candidates, entries, model, now); number != "" {
			err = fmt.Errorf("%w; Account-%s returns %s", err, number, oauth.ResetClockString(reset, now))
		}
		placement, err := mythosOnDefaultLogin(view, data, model, req, err)
		if err == nil {
			return placement, nil
		}
		return spentMythosStart(view, data, req, candidates, placements, err), nil
	}
	return choice, nil
}

// spentMythosStart is a start's login while none it may take has room: the
// start opens all the same and its notice says why. A start login comes
// first, whose session may change its model freely, then a login that asks no
// allocation question; the selected login leads its group.
func spentMythosStart(view *store.Store, data *store.SequenceData, req mythosLoginRequest, candidates []string, placements map[string]mythosPlacement, why error) mythosPlacement {
	group := func(num string) int {
		g := 0
		if placements[num].allocation != "" {
			g = 4
		} else if !view.MythosStartLogin(data, num) {
			g = 2
		}
		if filepath.Base(placements[num].dir) != req.selected {
			g++
		}
		return g
	}
	num := slices.MinFunc(candidates, func(a, b string) int { return group(a) - group(b) })
	login := placements[num]
	where := "Account-" + num + "'s Mythos login"
	if group(num) < 2 {
		where = "start login Account-" + num
	}
	login.notice = "Starting on " + where + ", which is at its limit: " + why.Error() + "."
	login.spent = true
	return login
}

// resumeOffSpentLogin is a linked Mythos resume's placement while its
// recorded login is at its limit: the fresh linked selection's, its start
// login, the default login's fallback and a login at its limit included. An exhausted
// recorded login yields to the normal selection at the start as it does once
// the session is up (sessionDestination); the session returns to it when it
// has room again. A resume of an unknown model takes only a
// Mythos login there; false leaves it bound.
func resumeOffSpentLogin(view *store.Store, model string, req mythosLoginRequest, set settings.AutoSwitchSettings, recorded string) (mythosPlacement, bool, error) {
	if !req.startLogins {
		return mythosPlacement{}, false, nil
	}
	req.bound = ""
	placement, err := chooseMythosLogin(view, model, req, set)
	if model != mythosFamily && (err != nil || placement.dir == "") {
		return mythosPlacement{}, false, nil
	}
	if err == nil && placement.notice == "" {
		placement.notice = spentLoginNotice(recorded) + "Account-" + placement.number + "."
	}
	return placement, true, err
}

// spentLoginNotice is the start notice's beginning for a resume off a
// recorded login at its limit.
func spentLoginNotice(number string) string {
	return "Account-" + number + "'s Mythos login, where this session last ran, is at its limit; resuming on "
}

// familyName is a model family as a notice names it: Fable, Opus.
func familyName(family string) string {
	return strings.ToUpper(family[:1]) + family[1:]
}

// errRecordedLoginUnavailable: a session's recorded Mythos login is no ready
// login the request allows.
var errRecordedLoginUnavailable = errors.New("the session's recorded login is unavailable")

// resumeOffLostLogin is a resume's placement while its recorded Mythos login
// is no ready login any more (its account disabled or removed, the login
// signed out): where a new session of its model starts, linked or not. A
// Mythos session takes the fresh selection, the default login's fallback and
// its refusals included; any other model resumes on the default login.
func resumeOffLostLogin(view *store.Store, data *store.SequenceData, model string, req mythosLoginRequest, set settings.AutoSwitchSettings) (mythosPlacement, error) {
	lost := lostLoginNotice(mythosLoginAccount(view, data, req.bound))
	if model != mythosFamily {
		return mythosPlacement{notice: lost + "the default login."}, nil
	}
	req.bound = ""
	placement, err := chooseMythosLogin(view, model, req, set)
	if err == nil && placement.notice == "" {
		placement.notice = lost + "Account-" + placement.number + "."
	}
	return placement, err
}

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

// mythosOnDefaultLogin is a fresh Mythos start's answer when no Mythos login
// is ready with room: the default login while its credential's account, as
// the credential names it, runs Mythos, is enabled, allocated Mythos and has
// Mythos room (no usage row is room, as start's ranking reads it), at its
// limit too when no Mythos login is ready at all; else refusal, which then
// names the accounts with Mythos room whose Mythos login needs a sign-in. An
// account known only from ~/.claude.json or the last install is no evidence
// of whose login it is. A resume bound to its recorded login, a start for an
// account and a placement that is no start are refused as before; a resume
// off a lost login is no bound one.
func mythosOnDefaultLogin(view *store.Store, data *store.SequenceData, model string, req mythosLoginRequest, refusal error) (mythosPlacement, error) {
	if !req.start || req.bound != "" || req.account != "" || model != mythosFamily {
		return mythosPlacement{}, refusal
	}
	now := view.Clk.Now()
	quota := func(num string) (usable, room bool, reset time.Time) {
		_, email, org, err := view.ResolveAccountFrom(data, num)
		if err != nil {
			return false, false, time.Time{}
		}
		entry := view.Usage.Entries(map[string]usage.Identity{num: {Email: email, OrgUUID: org}})[num]
		if entry.TokenDead() {
			return false, false, time.Time{}
		}
		limits, reset := modelLimitWindows(entry, model, now)
		return true, len(limits) == 0, reset
	}
	owner := view.ResolveOwnerSlot(data)
	verified := owner.Source != store.SourceConfig && owner.Source != store.SourceLastInstall
	if num := owner.Slot; num != "" && verified && view.AccountKindFor(num) == "oauth" && !store.DisabledFrom(data, num) &&
		view.MythosFor(data, num) && allocatedMythos(data, num) {
		usable, room, reset := quota(num)
		notice, to := "No Mythos login has room; starting on the default login, Account-"+num+".", ""
		if usable && !room && !errors.Is(refusal, errNoMythosQuota) {
			to = defaultLoginMythosTarget(view, data, model, num, quota)
		}
		if to != "" {
			return mythosPlacement{onDefault: true, number: num, name: store.AccountNameFrom(data, num), moveTo: to,
				notice: "No Mythos login is ready and the default login's Account-" + num + " is at its limit; moving the default login to Account-" + to + "."}, nil
		}
		if usable && !room && !errors.Is(refusal, errNoMythosQuota) {
			room, notice = true, "No Mythos login is ready; starting on the default login, Account-"+num+", which is at its limit."
			if !reset.IsZero() {
				notice = strings.TrimSuffix(notice, ".") + " and returns " + oauth.ResetClockString(reset, now) + "."
			}
		}
		if room {
			return mythosPlacement{onDefault: true, number: num, name: store.AccountNameFrom(data, num), notice: notice}, nil
		}
	}
	if refusal == nil {
		return mythosPlacement{}, nil
	}
	logins := reporting.ReadLogins(view, data)
	var named []string
	for _, n := range data.Sequence {
		if num := strconv.Itoa(n); logins[num].Mythos.Needed && !logins[num].Mythos.Ending() {
			if _, room, _ := quota(num); room {
				named = append(named, num)
			}
		}
	}
	if hint := reporting.MythosSignInHint(named); hint != "" {
		return mythosPlacement{}, fmt.Errorf("%w; %s", refusal, hint)
	}
	return mythosPlacement{}, refusal
}

// defaultLoginMythosTarget is the account a Mythos start moves the default
// login to while current, its account, is at its Mythos limit: the best
// ranked other account that runs Mythos, is allocated it, may be rotated to
// and has Mythos room, a start login while any is marked; "" for none and
// while auto-switch is off.
func defaultLoginMythosTarget(view *store.Store, data *store.SequenceData, model, current string, quota func(string) (bool, bool, time.Time)) string {
	set, err := loadStartSettings(view.BackupDir())
	if err != nil || !set.Enabled {
		return ""
	}
	var candidates []string
	ids := map[string]usage.Identity{}
	marks := slices.ContainsFunc(data.Sequence, func(n int) bool { return store.StartLoginFrom(data, strconv.Itoa(n)) })
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if num == current || marks && !store.StartLoginFrom(data, num) || view.AccountKindFor(num) != "oauth" || !view.MythosFor(data, num) || !allocatedMythos(data, num) || !view.RotationEligible(data, num) {
			continue
		}
		if usable, room, _ := quota(num); usable && room {
			_, email, org, _ := view.ResolveAccountFrom(data, num)
			candidates, ids[num] = append(candidates, num), usage.Identity{Email: email, OrgUUID: org}
		}
	}
	if ranked := autoswitch.InitialPlacementTargets(candidates, view.Usage.Entries(ids), set, model, view.Clk.Now()); len(ranked) > 0 {
		return ranked[0]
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

// startLoginInstead is the start login a linked Mythos start takes instead of
// would, the login it would get ("" for none): the ranked choice with room,
// for a resume the recorded login. It returns the start's notice; false keeps
// the start as it was. A start login is a ready Mythos login
// of a start account (store.MythosStartLogin: the marks, else the catalog)
// not allocated away from Mythos. ranked is the requested logins with room,
// room all ready logins with room, both ranked.
//
// Without an account, when would is no start login, the start takes the best
// ranked start login with room, else one at its limit while another login has
// room: the selected Mythos login if it is one, else the first in sequence
// order. That needs auto-switch on, except for a resume whose recorded login
// has room: the session returns there by itself. With an account that is a
// start login, only that account, when it is at its limit and another login
// has room; also with auto-switch off, as an explicit start login is taken at
// its limit. An account that is no start login and asks no allocation question
// starts on a start login (accountStartLogin). A start login at its limit
// needs a login with room that asks no allocation question, which a move
// would wait for. The start seeds the selection with would, not the start
// login.
func startLoginInstead(view *store.Store, data *store.SequenceData, req mythosLoginRequest, logins, ranked, room []string, would string, placements map[string]mythosPlacement, set settings.AutoSwitchSettings) (mythosPlacement, bool) {
	isStart := func(num string) bool { return view.MythosStartLogin(data, num) && placements[num].allocation == "" }
	free := slices.ContainsFunc(room, func(num string) bool { return placements[num].allocation == "" })
	atLimit := func(num string) mythosPlacement {
		login := placements[num]
		login.notice = "Starting on start login Account-" + num + ", which is at its limit"
		if set.Enabled {
			login.notice += "; auto-switch moves the session to a Mythos login with room once it is up"
		}
		login.notice += "."
		return login
	}
	if req.account != "" {
		if !view.MythosStartLogin(data, req.account) && placements[req.account].allocation == "" {
			return accountStartLogin(req, logins, room, placements, isStart, len(ranked) > 0, set.Enabled)
		}
		if !isStart(req.account) || len(ranked) > 0 || !free {
			return mythosPlacement{}, false
		}
		return atLimit(req.account), true
	}
	returns := req.bound != "" && len(ranked) > 0
	if would == "" || view.MythosStartLogin(data, would) || !set.Enabled && !returns {
		return mythosPlacement{}, false
	}
	for _, num := range room {
		if isStart(num) {
			login := placements[num]
			login.notice, login.seed = "Starting on start login Account-"+num+".", placements[would].dir
			return login, true
		}
	}
	var spent []string
	for _, num := range logins {
		if isStart(num) && !slices.Contains(room, num) {
			spent = append(spent, num)
		}
	}
	if len(spent) == 0 || !free {
		return mythosPlacement{}, false
	}
	i := slices.IndexFunc(spent, func(num string) bool { return filepath.Base(placements[num].dir) == req.selected })
	if req.selected == "" || i < 0 {
		i = 0
	}
	login := atLimit(spent[i])
	login.seed = placements[would].dir
	return login, true
}

// accountStartLogin is the start login a linked start for an account that is
// no start login comes up on, as that account's organization may leave
// Mythos out of the session's models: the best ranked start login with room,
// else one at its limit, the selected login first, then sequence order. Its
// hook then places the session where one that came up on the account's login
// goes: with auto-switch on as any linked Mythos session; off, back to the
// account's login (ret), also at its limit. The account's login seeds an
// empty selection, as its link would have. false: no start login is ready.
func accountStartLogin(req mythosLoginRequest, logins, room []string, placements map[string]mythosPlacement, isStart func(string) bool, accountRoom, auto bool) (mythosPlacement, bool) {
	num, where := "", ""
	if i := slices.IndexFunc(room, isStart); i >= 0 {
		num = room[i]
	} else {
		var spent []string
		for _, n := range logins {
			if isStart(n) {
				spent = append(spent, n)
			}
		}
		if len(spent) == 0 {
			return mythosPlacement{}, false
		}
		i := max(slices.IndexFunc(spent, func(n string) bool { return filepath.Base(placements[n].dir) == req.selected }), 0)
		num, where = spent[i], ", which is at its limit"
	}
	login := placements[num]
	login.named = placements[req.account].dir
	login.seed = login.named
	login.notice = "Starting on start login Account-" + num + where + "; "
	switch {
	case auto:
		login.notice += "auto-switch places the session once it is up."
	case accountRoom:
		login.ret = login.named
		login.notice += "the session moves to Account-" + req.account + "'s Mythos login once it is up."
	default:
		login.ret = login.named
		login.notice += "once it is up the session moves to Account-" + req.account + "'s Mythos login, which is at its limit."
	}
	return login, true
}

// namedMythosLogin is the ready Mythos login whose directory is digest, the
// one an --account start named, with its allocation question for model;
// false while it is no ready login.
func namedMythosLogin(view *store.Store, model, digest string) (mythosPlacement, bool) {
	data, err := view.SequenceForUpdate()
	if err != nil {
		return mythosPlacement{}, false
	}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if dir, ready := view.MythosLoginReady(data, num); ready && filepath.Base(dir) == digest {
			login := mythosPlacement{dir: dir, number: num, name: store.AccountNameFrom(data, num)}
			if models, explicit := store.ModelsFrom(data, num); explicit && !slices.Contains(models, model) {
				login.allocation = strings.Join(models, ", ")
			}
			return login, true
		}
	}
	return mythosPlacement{}, false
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

func independentAuthOverride(env []string, root string) string {
	if reason := startOverride(env, nil, paths.FableStoreDir(root)); reason != "" {
		return reason
	}
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		if value != "" && independentProviderOverride(key) {
			return key + " is set"
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "the current directory is unavailable"
	}
	for _, path := range []string{paths.GetClaudeSettingsPath(), filepath.Join(cwd, ".claude", "settings.json"), filepath.Join(cwd, ".claude", "settings.local.json")} {
		settings, err := ccfile.ReadGlobalConfigStrict(path)
		if err != nil {
			return "the Claude settings at " + path + " could not be verified"
		}
		if helper, set := settings["apiKeyHelper"]; set && helper != "" {
			return path + " sets apiKeyHelper"
		}
		value, set := settings["env"]
		vars, ok := value.(map[string]any)
		if set && !ok {
			return "the environment in " + path + " could not be verified"
		}
		for key, value := range vars {
			if value != "" && (independentProviderOverride(key) || identitySetting(key)) {
				return path + " sets env." + key
			}
		}
	}
	return ""
}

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
