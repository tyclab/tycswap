//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// startAccount is the start account whose own login a placed start comes
// up on.
type startAccount struct {
	num, dir string
	atLimit  bool
}

// startOffer is what account num's known model list offers; a force, a plan
// or an unknown list offers nothing.
func startOffer(view *store.Store, data *store.SequenceData, num string) (fable, mythos bool) {
	r, ok := view.CVPResult(data, num)
	if !ok || !r.Known() {
		return false, false
	}
	return r.OffersFable(), r.OffersMythos()
}

// admitsStart: a session of family may come up on account num: a Mythos
// session where its model list offers Mythos, a Fable session where it runs
// Fable without a force, any other session anywhere.
func admitsStart(view *store.Store, data *store.SequenceData, family, num string) bool {
	switch family {
	case mythosFamily:
		_, mythos := startOffer(view, data, num)
		return mythos
	case "fable":
		a := view.FableEntitlement(data, num)
		return a.Capable && (a.By == store.FableByCatalog || a.By == store.FableByPlan)
	}
	return true
}

// chooseStartAccount is the start account a start without --account comes
// up on: of those that can take it and that family admits, the ones whose
// model list offers Fable and Mythos, else where none offers Mythos the ones
// that offer Fable; among them one with room, else the first, in roster
// order; without set (unreadable settings) the first. false: none can take
// the start.
func chooseStartAccount(view *store.Store, data *store.SequenceData, set *settings.AutoSwitchSettings, family string, now time.Time) (startAccount, bool) {
	var takers, both, fable []string
	anyMythos := false
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if !view.CanTakeStart(data, num) || !admitsStart(view, data, family, num) {
			continue
		}
		takers = append(takers, num)
		f, m := startOffer(view, data, num)
		anyMythos = anyMythos || m
		if f && m {
			both = append(both, num)
		}
		if f {
			fable = append(fable, num)
		}
	}
	if len(takers) == 0 {
		return startAccount{}, false
	}
	tier := takers
	if len(both) > 0 {
		tier = both
	} else if !anyMythos && len(fable) > 0 {
		tier = fable
	}
	for _, num := range tier {
		if !startAtLimit(view, set, num, now) {
			return ownStartAccount(view, data, num, false), true
		}
	}
	return ownStartAccount(view, data, tier[0], true), true
}

func ownStartAccount(view *store.Store, data *store.SequenceData, num string, atLimit bool) startAccount {
	dir, _ := view.OwnLoginSignedIn(data, num)
	return startAccount{num: num, dir: dir, atLimit: atLimit}
}

// startAtLimit: account num is at a limit of the auto-switch windows by its
// cached usage; without usage or set it has room.
func startAtLimit(view *store.Store, set *settings.AutoSwitchSettings, num string, now time.Time) bool {
	if set == nil {
		return false
	}
	entries := (&core.Switcher{Store: view}).UsageEntriesByAccount(map[string]bool{})
	own := map[string]usage.UsageEntry{}
	if entry, ok := entries[num]; ok {
		own[num] = entry.AccountReading()
	}
	return !autoswitch.StartLoginHasRoom(own, *set, num, now)
}

// namedStartAccount is account (an --account ID) as the start account a
// start of family comes up on, or the line that refuses it.
func namedStartAccount(view *store.Store, data *store.SequenceData, set *settings.AutoSwitchSettings, family, account string, now time.Time) (startAccount, string) {
	num, _, _, err := view.ResolveAccountFrom(data, account)
	if err != nil {
		return startAccount{}, "There is no such account: " + account + "."
	}
	n := "Account-" + num
	switch {
	case view.AccountKindFor(num) == "api_key":
		return startAccount{}, n + " holds an API key; an API-key account starts no session."
	case store.NoStartFrom(data, num):
		return startAccount{}, n + " carries the no-start mark; tycswap start --allow " + num + " lets a session start on its own login."
	case view.OffersNeitherModel(data, num):
		return startAccount{}, "The model list of " + n + " offers neither Fable nor Mythos."
	}
	if why := modelRefusal(view, data, family, num); why != "" {
		return startAccount{}, why
	}
	if store.DisabledFrom(data, num) {
		return startAccount{}, n + " is disabled: run tycswap enable " + num + "."
	}
	if _, ok := view.OwnLoginSignedIn(data, num); !ok {
		return startAccount{}, n + "'s own login is not signed in: run tycswap login " + num + " --lineage mythos."
	}
	if view.OwnLoginEnded(data, num) {
		return startAccount{}, n + "'s own login has ended: run tycswap login " + num + " --lineage mythos."
	}
	return ownStartAccount(view, data, num, startAtLimit(view, set, num, now)), ""
}

// modelRefusal is why family does not admit account num, "" where it does.
func modelRefusal(view *store.Store, data *store.SequenceData, family, num string) string {
	if admitsStart(view, data, family, num) {
		return ""
	}
	n := "Account-" + num
	switch family {
	case mythosFamily:
		if view.MythosEntitlement(data, num).By == store.MythosByForced {
			return n + " runs Mythos by a force alone; a Mythos session starts only on an account whose model list offers Mythos."
		}
		if r, ok := view.CVPResult(data, num); !ok || !r.Known() {
			return n + " has no known model list; a Mythos session starts only on an account whose model list offers Mythos."
		}
		return "The model list of " + n + " does not offer Mythos."
	case "fable":
		switch a := view.FableEntitlement(data, num); a.By {
		case store.FableByForced:
			return n + " runs Fable by a force alone; a force does not stand in for a Fable start."
		case store.FableByCatalog:
			return "The model list of " + n + " does not offer Fable."
		case store.FableUnknown:
			return a.UnknownLine(num) + ". A Fable session starts only on an account that runs Fable without a force."
		}
		return n + "'s plan does not run Fable."
	}
	return ""
}

// noStartAccount is the line that refuses a start of family without
// --account that no start account can take, naming its repair.
func noStartAccount(view *store.Store, data *store.SequenceData, family string) string {
	admit := func(num string) bool { return admitsStart(view, data, family, num) }
	repair := reporting.StartRepairFor(view, data, admit)
	var admitted bool
	var forced, unknown string
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		admitted = admitted || view.AccountKindFor(num) == "oauth" && admit(num)
		if forced == "" && view.CanTakeStart(data, num) && (family == mythosFamily && view.MythosEntitlement(data, num).By == store.MythosByForced ||
			family == "fable" && view.FableEntitlement(data, num).By == store.FableByForced) {
			forced = num
		}
		if unknown == "" && family == "fable" && view.CanTakeStart(data, num) && view.FableEntitlement(data, num).By == store.FableUnknown {
			unknown = num
		}
	}
	switch {
	case family == mythosFamily && !admitted && forced != "":
		return "Account-" + forced + " runs Mythos by a force alone; a Mythos session starts only on an account whose model list offers Mythos: run tycswap add --login."
	case family == mythosFamily && !admitted:
		return "No account's model list offers Mythos: run tycswap add --login."
	case family == mythosFamily:
		return "No start account whose model list offers Mythos can take this Mythos session: run " + repair + "."
	case family == "fable" && !admitted && forced != "":
		return "Account-" + forced + " runs Fable by a force alone; a force does not stand in for a Fable start: run tycswap add --login."
	case family == "fable" && !admitted && unknown != "":
		return modelRefusal(view, data, family, unknown)
	case family == "fable" && !admitted:
		return "No start account runs Fable without a force: run tycswap add --login."
	case family == "fable":
		return "No start account that runs Fable without a force can take this Fable session: run " + repair + "."
	}
	return "No start account can take this start: run " + repair + "."
}

// claudeSettingsAuth is why the Claude settings files stop a placed start: a
// managed API-key endpoint is active in the shared one, or one sets an
// authentication key, or for a Mythos start one cannot be read; "" for none.
// Claude Code skips a file it cannot read, so for any other start that file
// sets nothing. It names source and key only.
func claudeSettingsAuth(root string, mythos bool) string {
	shared := paths.GetClaudeSettingsPath()
	files := []string{shared}
	if cwd, err := os.Getwd(); err == nil {
		files = append(files, filepath.Join(cwd, ".claude", "settings.json"), filepath.Join(cwd, ".claude", "settings.local.json"))
	} else if mythos {
		return "the current directory is unavailable"
	}
	for _, path := range files {
		doc, err := ccfile.ReadGlobalConfigStrict(path)
		value, set := doc["env"]
		vars, ok := value.(map[string]any)
		if err != nil {
			if !mythos {
				continue
			}
			return "the Claude settings at " + path + " could not be verified"
		}
		if path == shared && ccsettings.RecordsFile(filepath.Join(root, ccsettings.SidecarName), path) && ccsettings.Live(path).BaseURL != "" {
			return "tycswap's API-key endpoint is active in " + path + "; switch the default login to an OAuth account with tycswap switch, or run claude directly"
		}
		if helper, set := doc["apiKeyHelper"]; set && helper != "" {
			return path + " sets apiKeyHelper"
		}
		if set && !ok {
			if !mythos {
				continue
			}
			return "the environment in " + path + " could not be verified"
		}
		keys := make([]string, 0, len(vars))
		for key := range vars {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			if vars[key] != "" && (independentProviderOverride(key) || identitySetting(key)) {
				return path + " sets env." + key
			}
		}
	}
	return ""
}

// processProviderOverride is the provider variable of env that overrides a
// Mythos start's authentication, "" for none.
func processProviderOverride(env []string) string {
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		if value != "" && independentProviderOverride(key) {
			return key
		}
	}
	return ""
}

// mythosNoQuota is the start's line for a Mythos session that no ready
// Mythos login has room for, "" while one has. The first return is named
// where the session stays on the own login of account num. bound is the login
// a resumed session returns to, "" for none.
func mythosNoQuota(view *store.Store, data *store.SequenceData, set settings.AutoSwitchSettings, num, bound string, now time.Time) string {
	var logins []string
	ids := map[string]usage.Identity{}
	inUse, _ := store.SelectedMythosDigest(view.BackupDir())
	for _, n := range data.Sequence {
		login := strconv.Itoa(n)
		if _, ready := view.MythosLoginOffered(data, login, inUse, bound); !ready {
			continue
		}
		if _, email, org, err := view.ResolveAccountFrom(data, login); err == nil {
			logins, ids[login] = append(logins, login), usage.Identity{Email: email, OrgUUID: org}
		}
	}
	entries := view.Usage.Entries(ids)
	for login, entry := range entries {
		entries[login] = entry.AccountReading()
	}
	if len(autoswitch.InitialPlacementTargets(logins, entries, set, mythosFamily, now)) > 0 {
		return ""
	}
	line := "No available Mythos login has quota"
	if _, served := mythosDefaultFallback(placementFor(view, false)); !served {
		if first, reset := firstMythosReturn(logins, entries, mythosFamily, now); first != "" {
			line += "; Account-" + first + " returns " + oauth.ResetClockString(reset, now)
		}
	}
	return line + "; starting on Account-" + num + "'s own login."
}

// recordedMythosLogin is the digest of the Mythos login session id is recorded
// on, "" for none.
func recordedMythosLogin(view *store.Store, id string) string {
	scope, err := reporting.SessionBinding(view.BackupDir(), id)
	digest, ok := strings.CutPrefix(scope, "mythos/")
	if err != nil || !ok || !validMythosDigest(digest) {
		return ""
	}
	return digest
}

// resumeLoginLine is the start's line for a Mythos resume whose recorded
// Mythos login, digest, cannot take it back, "" where it can.
func resumeLoginLine(view *store.Store, data *store.SequenceData, digest string, now time.Time) string {
	num := mythosLoginAccount(view, data, digest)
	tail := "the session is placed as a new Mythos session."
	dir, ready := view.MythosLoginReady(data, num)
	if num == "" || !ready || filepath.Base(dir) != digest {
		return strings.TrimSuffix(lostLoginNotice(num), "resuming on ") + tail
	}
	_, email, org, err := view.ResolveAccountFrom(data, num)
	if err != nil {
		return ""
	}
	entry := view.Usage.Entries(map[string]usage.Identity{num: {Email: email, OrgUUID: org}})[num]
	if limits, _ := modelLimitWindows(entry, mythosFamily, now); len(limits) > 0 {
		return strings.TrimSuffix(spentLoginNotice(num), "resuming on ") + tail
	}
	return ""
}

// startPreview is the placement the hook would make for a session of family
// on link: its destination, and the claim an answer of "Use" hands on where
// the destination's allocation leaves the model out ("" for no question).
func startPreview(view *store.Store, link, family string) (mythosPlacement, string, error) {
	source, err := os.Readlink(link)
	if err != nil {
		return mythosPlacement{}, "", err
	}
	wanted := reporting.SessionLoginForFamily(family)
	p := placementFor(view, false)
	p.leaving = wanted != mythosFamily && isMythosDirectory(p.view.BackupDir(), source)
	rec := reporting.SessionLink{Token: filepath.Base(link), Target: source, Family: family}
	target, identity, err := sessionDestination(p, &rec, wanted, family, false)
	if err != nil && family != "" && isMythosDirectory(p.view.BackupDir(), source) && !isFableReserved(err) {
		// The session stays on its own login: the question is that login's.
		if stay, ok := ownLoginPlacement(p.view, source, family); ok && stay.allocation != "" {
			stay.fallback = family == mythosFamily
			target, identity, err = stay, stay.dir, nil
		}
	}
	if err != nil || target.allocation == "" {
		return target, "", err
	}
	if target.dir == "" {
		target.dir = source
	}
	return target, placementFingerprint(rec.Token, source, family, target, identity) + "/start/approved", nil
}

func isFableReserved(err error) bool { return err != nil && err.Error() == errFableReserved.Error() }

// idleOpusStart: the Opus session on link belongs on the idle default login,
// whose account leaves Opus out, and an account that holds Opus has room: the
// hook moves the default login and nothing is asked. It freshens the stored
// logins of near-expiry candidates, switching nothing.
func idleOpusStart(sw *core.Switcher, link string, target mythosPlacement) bool {
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	if !idleOpusDestination(view, link, "opus", target) {
		return false
	}
	reads, err := idleOpusReadsFor(view, link)
	if err != nil {
		return false
	}
	return autoswitch.IdleOpusPreview(autoswitchAdapter{sw}, reads.snapshot, time.Now().Add(hookBudget),
		autoswitch.WithClock(sw.Clk), autoswitch.WithOAuthClient(sw.OAuth), autoswitch.WithStatePath(sw.StatePath()))
}
