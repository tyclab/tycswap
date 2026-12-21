//go:build linux

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

var startExec = launch.Exec
var startResolve = launch.Resolve
var startResolveDefault = launch.ResolveDefault

// startSelect is the default start-login selection; tests watch it. It
// returns the start hold's token for the child, "" for none.
var startSelect = selectStartLoginFor

// startSelectMythos is the selection for a session on Claude Mythos: among
// the accounts marked for Mythos.
var startSelectMythos = func(account string, stderr io.Writer) string {
	return selectStartLoginFor(account, mythosFamily, stderr)
}

// startSelectFable is the start-login selection on the Fable store for a
// session that starts on it.
var startSelectFable = selectFableStartLogin

// startHoldEnv carries a start hold's token to the session's SessionStart
// hook, tycswap start --started.
const startHoldEnv = "TYCSWAP_START_HOLD"

// startFamilyEnv carries a Mythos session's family to its SessionStart hook,
// which records it before the session's first status line.
const startFamilyEnv = "TYCSWAP_START_FAMILY"

// startFamilySourceEnv tells the SessionStart hook that the family
// startFamilyEnv carries is a settings default ("settings"), which the
// session's recorded family precedes, and no explicit override.
const startFamilySourceEnv = "TYCSWAP_START_FAMILY_SOURCE"

// startAnswerEnv hands the SessionStart hook the owner's "Use" to the start's
// allocation question: the approved claim startAnswerFor names, consumed at
// the session's first binding.
const startAnswerEnv = "TYCSWAP_START_ANSWER"

// startReturnEnv carries the Mythos login (its digest) a session started on a
// start login for --account moves to, to its SessionStart hook.
const startReturnEnv = "TYCSWAP_START_RETURN"

// startReturn is the Mythos login startReturnEnv names, "" for none.
func startReturn() string {
	if digest := os.Getenv(startReturnEnv); validMythosDigest(digest) {
		return digest
	}
	return ""
}

const mythosFamily = "mythos"

type startArguments struct {
	account, action, id string
	command             []string
	help, mythos        bool
}

func parseStartArguments(argv []string) (startArguments, error) {
	var parsed startArguments
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		if tok == "--" {
			parsed.command = argv[i+1:]
			if parsed.action != "" {
				return parsed, fmt.Errorf("management options cannot launch a command")
			}
			break
		}
		switch tok {
		case "--mythos":
			if parsed.mythos {
				return parsed, fmt.Errorf("--mythos may be given only once")
			}
			parsed.mythos = true
		case "--next":
			if parsed.action != "" || parsed.account != "" || i+1 == len(argv) || !slices.Contains([]string{"mythos", "clear", "show"}, argv[i+1]) {
				return parsed, fmt.Errorf("--next requires mythos, clear or show and cannot be combined with management options")
			}
			i++
			parsed.action, parsed.id = tok, argv[i]
		case "--allow", "--disallow", "--account":
			if i+1 == len(argv) || argv[i+1] == "" || strings.HasPrefix(argv[i+1], "--") {
				return parsed, fmt.Errorf("%s requires an account identifier", tok)
			}
			i++
			if tok == "--account" {
				if parsed.account != "" || parsed.action != "" {
					return parsed, fmt.Errorf("--account cannot be combined with another account or management option")
				}
				parsed.account = argv[i]
			} else {
				if parsed.action != "" || parsed.account != "" {
					return parsed, fmt.Errorf("management options are exclusive")
				}
				parsed.action, parsed.id = tok, argv[i]
			}
		case "--list", "--started", "--check":
			if parsed.action != "" || parsed.account != "" {
				return parsed, fmt.Errorf("management options are exclusive")
			}
			parsed.action = tok
		case "-h", "--help":
			parsed.help = true
		default:
			if strings.HasPrefix(tok, "-") {
				return parsed, fmt.Errorf("unrecognized option: %s", tok)
			}
			if parsed.action != "" {
				return parsed, fmt.Errorf("management options cannot launch a command")
			}
			parsed.command = argv[i:]
			return parsed, nil
		}
	}
	return parsed, nil
}

func startCommand(prog string, argv []string, streams ioStreams) int {
	return startCommandFor(prog, argv, streams, "")
}

func startCommandFor(prog string, argv []string, streams ioStreams, selectedDir string) int {
	parsed, err := parseStartArguments(argv)
	if err != nil {
		return subError(prog+" start", streams.err, err.Error())
	}
	if parsed.help {
		return renderStartHelp(prog, streams.out)
	}
	if parsed.mythos && (parsed.action != "" || len(parsed.command) > 0) {
		return subError(prog+" start", streams.err, "--mythos takes only an optional --account ID")
	}
	if parsed.action == "--next" && parsed.id == "show" {
		return showNextStart(streams)
	}
	env := os.Environ()
	// The child gets env; this process acts on the default login under its locks.
	dropFableStoreEnv()
	if parsed.action == "--next" {
		model := parsed.id
		if model == "clear" {
			model = ""
		}
		if err := store.SetNextStartModel(paths.GetBackupRoot(), model); err != nil {
			startNotice(streams.err, err.Error())
			return 1
		}
		return 0
	}
	if parsed.action == "--started" {
		startStarted(streams.in)
		return 0
	}
	if parsed.action == "--check" {
		startCheck(streams.in, streams.out)
		return 0
	}
	if parsed.action != "" {
		return startManagement(parsed, streams)
	}
	beginStartTrace()
	code := func() int {
		var bin string
		if len(parsed.command) == 0 {
			bin, err = startResolveDefault()
		} else {
			bin, err = startResolve(parsed.command[0])
		}
		if err != nil {
			startNotice(streams.err, "Could not launch command: "+err.Error())
			return launch.ExitCode(err)
		}
		return runStart(bin, parsed, selectedDir, env, streams, true)
	}()
	curStart().end(paths.GetBackupRoot(), fmt.Sprintf("not launched, exit %d", code))
	return code
}

func runStart(bin string, parsed startArguments, selectedDir string, env []string, streams ioStreams, checkNext bool) int {
	if launch.IsWindowsExecutable(bin) {
		startNotice(streams.err, "Windows executables ("+filepath.Base(bin)+") are not supported; use a Linux or WSL binary.")
		return 1
	}
	args := []string{bin}
	if len(parsed.command) > 0 {
		args = parsed.command
	}
	native := launch.IsClaudeCommand(bin)
	if native {
		args = withMythosModelID(args)
	}
	root := paths.GetBackupRoot()
	storeDir := filepath.Clean(paths.FableStoreDir(root))
	curStart().update(func(t *startTrace) { t.session = startSessionID(args[1:]) })
	// A session never inherits another's hand-over.
	for _, key := range []string{recoveredFableEnv, startHoldEnv, startReturnEnv, startAnswerEnv, startFamilySourceEnv} {
		env = withStartVar(env, key, "")
	}
	override := startOverride(env, parsed.command, storeDir)
	var next store.NextStartRequest
	if checkNext && native && !parsed.mythos && parsed.account == "" && len(args) == 1 && override == "" && startStoreProblem(root) == "" {
		var err error
		next, err = store.ReadNextStart(root)
		if err != nil {
			warnNextStart(streams.err, err)
		}
	}
	refuseStart := func(reason string) int {
		if next.Model == mythosFamily {
			reason = "Next start is set to Mythos: " + strings.TrimSuffix(reason, ".") + ". Use tycswap start --next clear to start without it."
		}
		line := startNotice(streams.err, reason)
		if startStoreProblem(root) == "" {
			logging.New(root, false).Infof("start: %s", line)
		}
		return 1
	}
	strictMythos := parsed.mythos || next.Model == mythosFamily
	if strictMythos {
		reason := override
		if key := processProviderOverride(env); reason == "" && key != "" {
			reason = key + " is set"
		}
		if reason != "" {
			return refuseStart("Cannot start an independent Mythos session because " + reason + ".")
		}
		args = append(slices.Clone(args), "--model", nativeMythosModel)
	}
	childEnv, link, family := env, "", ""
	launchUnlinked := func(notice string) {
		if notice != "" {
			startNotice(streams.err, notice)
		}
		if sessionLinkPath != "" {
			env = withStartVar(env, secureStorageEnv, "")
		}
		childEnv = env
	}
	if override != "" {
		if native && sessionLinkPath != "" {
			// An unmanaged child can inherit the login but must not own the parent's link.
			dir := mythosSessionDir
			if fableSessionProcess {
				dir = storeDir
			}
			childEnv = withStartVar(env, secureStorageEnv, dir)
			if sessionLinkErr != nil {
				startNotice(streams.err, "Could not read the inherited session link: "+sessionLinkErr.Error())
			}
		}
		if parsed.account != "" {
			startNotice(streams.err, "Skipping the requested start login because "+override+"; launching unchanged.")
		}
		curStart().update(func(t *startTrace) { t.login = "unchanged, " + override })
	} else {
		requested, source := startSessionFamily(args, env)
		curStart().update(func(t *startTrace) { t.family = requested })
		placed, code := placeStart(bin, args, parsed, selectedDir, env, streams, requested, refuseStart, launchUnlinked)
		if code >= 0 {
			return code
		}
		if placed.link != "" {
			link, family = placed.link, requested
			childEnv = withFableStore(env, link)
			childEnv = withStartVar(childEnv, startAnswerEnv, placed.answer)
			childEnv = withStartVar(childEnv, recoveredFableEnv, placed.recovered)
			if family != "" && !overridesSessionModel(source) {
				childEnv = withStartVar(childEnv, startFamilySourceEnv, "settings")
			}
		}
	}
	childEnv = withStartVar(childEnv, startFamilyEnv, family)
	unlaunched := func() {
		if link != "" {
			_ = os.Remove(link)
		}
		if digest := envValue(childEnv, recoveredFableEnv); digest != "" {
			releaseRecoveredReader(digest)
		}
	}
	if next.Model != "" {
		claimed, err := next.Claim(root)
		if !claimed {
			unlaunched()
			if err != nil {
				if !errors.Is(err, store.ErrUnreadableNextStart) {
					return refuseStart(err.Error())
				}
				warnNextStart(streams.err, err)
			}
			// The observed request is no longer available. Start without it.
			return runStart(bin, parsed, selectedDir, env, streams, false)
		}
	}
	curStart().end(root, "launching")
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	release := claimSigint()
	defer release()
	code, err := startExec(bin, args, childEnv)
	if err != nil {
		unlaunched()
		if next.Model != "" {
			if restoreErr := next.Restore(root); restoreErr != nil {
				startNotice(streams.err, "Could not restore the next start: "+restoreErr.Error())
			}
		}
		startNotice(streams.err, "Could not launch command: "+err.Error())
	}
	return code
}

// placedStart is what a placed start hands its session: the link to the own
// login it comes up on, the answer of the allocation question and the
// recovered Fable login it prepared.
type placedStart struct {
	link, answer, recovered string
}

// placeStart places a start the caller brings no login for: the store gate,
// the settings checks, the start account, the session link, the allocation
// question and the parked Fable store, in that order. It returns the exit
// code of a start that ends here, -1 for one that launches: linked, or
// unlinked after launchUnlinked where the store cannot be read.
func placeStart(bin string, args []string, parsed startArguments, selectedDir string, env []string, streams ioStreams, family string, refuse func(string) int, launchUnlinked func(string)) (placedStart, int) {
	root := paths.GetBackupRoot()
	_, rosterErr := os.Stat(filepath.Join(root, "sequence.json"))
	roster := rosterErr == nil
	checked := family == "opus" || family == "fable" || family == mythosFamily
	if problem := startStoreProblem(root); problem != "" {
		if roster && checked {
			return placedStart{}, refuse("could not verify this launch's allocation in the account store")
		}
		launchUnlinked(problem)
		return placedStart{}, -1
	}
	sw, err := newSwitcher(store.Options{OAuth: oauth.NewHTTPClient(), Stderr: io.Discard})
	if err != nil {
		if roster {
			return placedStart{}, refuse("could not verify the account for launch: " + err.Error())
		}
		launchUnlinked("Could not open the account store; launching on the current login.")
		return placedStart{}, -1
	}
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	data, err := view.SequenceForUpdate()
	if err != nil {
		return placedStart{}, refuse(err.Error())
	}
	if !launch.IsClaudeCommand(bin) {
		return placedStart{}, refuse("tycswap start starts Claude Code; run " + filepath.Base(bin) + " directly.")
	}
	if reason := claudeSettingsAuth(root); reason != "" {
		if family == mythosFamily {
			return placedStart{}, refuse("Cannot start an independent Mythos session because " + reason + ".")
		}
		return placedStart{}, refuse("Cannot start the session on a start account's own login because " + reason + ".")
	}
	set, err := loadStartSettings(root)
	if err != nil {
		return placedStart{}, refuse(err.Error())
	}
	if _, err := reporting.LinkedSessions(root); err != nil {
		return placedStart{}, refuse("the session records in " + filepath.Join(root, "default_models.json") + " cannot be read: " + err.Error())
	}
	resumed := resumedSession(args[1:])
	if sessionUUID.MatchString(resumed) {
		if _, _, err := reporting.LookupSessionLink(root, resumed); err != nil {
			return placedStart{}, refuse(err.Error())
		}
	}
	now := view.Clk.Now()
	choose := func() (startAccount, string) {
		if parsed.account != "" {
			return namedStartAccount(view, data, set, family, parsed.account, now)
		}
		if choice, ok := chooseStartAccount(view, data, set, family, now); ok {
			return choice, ""
		}
		return startAccount{}, noStartAccount(view, data, family)
	}
	choice, why := choose()
	if why != "" {
		return placedStart{}, refuse(why)
	}
	if selectedDir != "" && selectedDir != choice.dir {
		return placedStart{}, refuse("the independent Mythos login is unavailable or has changed")
	}
	curStart().update(func(t *startTrace) { t.login = "account " + choice.num + "'s own login" })
	var lines []string
	if family == mythosFamily && sessionUUID.MatchString(resumed) {
		if line := resumeLoginLine(view, data, resumed, now); line != "" {
			lines = append(lines, line)
		}
	}
	noQuota := ""
	if family == mythosFamily {
		noQuota = mythosNoQuota(view, data, set, choice.num, now)
	}
	if noQuota != "" {
		lines = append(lines, noQuota)
	} else if choice.atLimit {
		lines = append(lines, "Starting on Account-"+choice.num+"'s own login, which is at its limit.")
	}
	link, err := reporting.CreateSessionLink(root, choice.dir)
	if err != nil {
		return placedStart{}, refuse("Could not make the session link: " + err.Error())
	}
	placed := placedStart{link: link}
	fail := func(reason string) (placedStart, int) {
		_ = os.Remove(link)
		return placedStart{}, refuse(reason)
	}
	if family != "" {
		target, claim, err := startPreview(view, link, family)
		if err == nil && claim != "" && !(family == "opus" && idleOpusStart(sw, link, target)) {
			if err := confirmStartAllocation(target.name, target.allocation, family, target.fallback || target.spent, args[1:], streams); err != nil {
				return fail(err.Error())
			}
			data, err = view.SequenceForUpdate()
			if err != nil {
				return fail(err.Error())
			}
			again, why := choose()
			if why != "" && parsed.account != "" {
				return fail(why)
			}
			if _, current, err := startPreview(view, link, family); err != nil || why != "" || again.num != choice.num || current != claim {
				return fail("account or allocation changed while awaiting the answer; retry the start")
			}
			placed.answer = claim
		}
	}
	recovered, err := recoveredFableStart(root, family, args[1:], true, false)
	if err != nil {
		return fail(err.Error())
	}
	placed.recovered = recovered
	for _, line := range lines {
		logging.New(root, false).Infof("start: %s", startNotice(streams.err, line))
	}
	return placed, -1
}

// withMythosModelID is a Claude command's argv (program first) with the model
// it names, the last --model before "--", replaced by Claude Mythos' model id
// when that model is the bare family word mythos, any case, a [1m] suffix
// kept: Claude Code has no Mythos alias and sends an unknown word as the
// model. argv itself when nothing changes.
func withMythosModelID(argv []string) []string {
	at, prefix := -1, ""
	for i := 1; i < len(argv) && argv[i] != "--"; i++ {
		if strings.HasPrefix(argv[i], "--model=") {
			at, prefix = i, "--model="
		} else if argv[i] == "--model" && i+1 < len(argv) {
			i++
			at, prefix = i, ""
		}
	}
	if at < 0 {
		return argv
	}
	word := strings.TrimSpace(strings.TrimPrefix(argv[at], prefix))
	suffix := ""
	if strings.HasSuffix(strings.ToLower(word), "[1m]") {
		word, suffix = word[:len(word)-len("[1m]")], word[len(word)-len("[1m]"):]
	}
	if !strings.EqualFold(word, mythosFamily) {
		return argv
	}
	out := slices.Clone(argv)
	out[at] = prefix + nativeMythosModel + suffix
	return out
}

// mythosOverFableStore: the resume of session id, last on target, is placed as
// a new Mythos session: its model is Mythos by a source Claude Code applies
// over the session's own (overridesSessionModel), and it is recorded on the
// Fable store at storeDir, with no Mythos or Fable login bound to it.
func mythosOverFableStore(root, id, target, storeDir, family, source string) bool {
	if family != mythosFamily || !overridesSessionModel(source) || target != storeDir {
		return false
	}
	binding, err := reporting.SessionBinding(root, id)
	return err == nil && binding == ""
}

// An unmanaged start goes through the ordinary direct launcher, which also
// owns the diagnostics for an unreadable roster.
func hasSessionLinkAccounts(root string) bool {
	if startStoreProblem(root) != "" {
		return false
	}
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err != nil {
		return false
	}
	data, err := sw.SequenceForUpdate()
	return err == nil && len(data.Accounts) != 0
}

// startSharedLogin selects the shared login a session starts on. A nonempty
// link can move this session later.
func startSharedLogin(env, args []string, root, storeDir, account, model, savedTarget string, native bool, link string, streams ioStreams) (childEnv []string, hold, family string, problem error) {
	ownLink := link != ""
	fable, hasFableLogins := startFableStore(root)
	var onFable bool
	var notice string
	if savedTarget == "" {
		childEnv, onFable, notice = startEnvironment(env, args, fable, hasFableLogins, storeDir)
	} else {
		childEnv, onFable, notice = startStoreEnvironment(env, fable, savedTarget == storeDir, storeDir)
	}
	if notice != "" {
		startNotice(streams.err, notice)
	}
	if onFable {
		var toDefault, asIs bool
		var own string
		timeSelection(func() { hold, toDefault, asIs, own = startSelectFable(account, streams.err, "", native, ownLink) })
		curStart().update(func(t *startTrace) { t.login = "the Fable store" })
		if toDefault {
			childEnv = withoutFableStore(env, storeDir)
			onFable = false
		}
		if own != "" {
			childEnv = withFableStore(env, own)
		}
		if asIs {
			// The session only comes up there: no selection, no allocation
			// question; its hook places it.
			return childEnv, "", "", nil
		}
	}
	// The family the allocation question below reads: --model, ANTHROPIC_MODEL,
	// a resumed session's record or a settings model.
	idleOpus := false
	if !onFable && native && ownLink && account == "" && model == "opus" && (savedTarget == "" || savedTarget == paths.GetClaudeConfigHome()) {
		timeSelection(func() { idleOpus = selectIdleOpusStart(link, streams.err) })
	}
	if !onFable && !idleOpus {
		if ownLink && account == "" {
			if own := ownLoginInstead(model, streams.err); own != "" {
				return withFableStore(env, own), "", "", nil
			}
		}
		if model == mythosFamily {
			family = mythosFamily
			timeSelection(func() { hold = startSelectMythos(account, streams.err) })
		} else {
			timeSelection(func() { hold = startSelect(account, model, streams.err) })
		}
	}
	if err := confirmSharedStart(root, onFable, model, args[1:], streams); err != nil {
		releaseUnlaunchedHold(hold)
		return nil, "", "", err
	}
	return childEnv, hold, family, nil
}

func releaseUnlaunchedHold(hold string) {
	if hold == "" {
		return
	}
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err == nil {
		releaseStartHolds(sw, hold)
	}
}

func startOverride(env, command []string, storeDir string) string {
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		if envKeyIs(key, "CLAUDE_CONFIG_DIR") {
			return key + " is set"
		}
		if envKeyIs(key, secureStorageEnv) && (namesFableStore(value, storeDir) || isMythosDirectory(paths.GetBackupRoot(), value) || reporting.IsSessionLink(paths.GetBackupRoot(), value)) {
			continue
		}
		for _, override := range launch.AuthOverrideEnvVars {
			if envKeyIs(key, override) {
				return override + " is set"
			}
		}
	}
	args := command
	if len(args) > 0 {
		args = args[1:]
	}
	for _, arg := range args {
		if arg == "--bare" {
			return "the command uses --bare"
		}
	}
	return ""
}

// startStoreProblem is why start must not read the tycswap store at root, as
// a notice; "" when it may.
func startStoreProblem(root string) string {
	const fallback = "; launching on the current login."
	if info, err := os.Stat(root); err == nil {
		if !info.IsDir() {
			return "Could not select a start login: the tycswap store " + root + " is not a directory" + fallback
		}
	} else if !os.IsNotExist(err) {
		return "Could not select a start login: could not inspect the tycswap store: " + err.Error() + fallback
	}
	warning, err := paths.CheckPrivateRoot(root)
	if err != nil {
		return "Could not select a start login: " + err.Error() + fallback
	}
	if warning != "" {
		return warning + fallback
	}
	if geteuid() == 0 && !platform.RunningInContainer() {
		return "Start login selection is unavailable as root" + fallback
	}
	return ""
}

// selectStartLoginFor is start's selection on the default login for a
// session of family: a Mythos session's candidates are the accounts marked
// for Mythos while any is, every other session's the start logins the
// default-session policy serves.
func selectStartLoginFor(account, family string, stderr io.Writer) (hold string) {
	if problem := startStoreProblem(paths.GetBackupRoot()); problem != "" {
		startNotice(stderr, problem)
		return ""
	}
	sw, err := newSwitcher(store.Options{OAuth: oauth.NewHTTPClient(), Stderr: io.Discard})
	if err != nil {
		startNotice(stderr, "Could not open the account store; launching on the current login.")
		return ""
	}
	if account != "" {
		data, readErr := sw.SequenceForUpdate()
		if readErr == nil {
			account, _, _, readErr = sw.ResolveAccountFrom(data, account)
		}
		if readErr != nil {
			reportStartSelection(sw, stderr, "Could not select the requested start login: "+readErr.Error()+"; launching on the current login.")
			return ""
		}
	}
	if family == mythosFamily && !anyMythosMark(sw) {
		data, _ := sw.SequenceForUpdate()
		reportStartSelection(sw, stderr, "no account runs Mythos (tycswap cvp; "+store.ForceCommand(data, "", store.ForceMythos)+"); selecting a start login as for any session.")
		family = ""
	}
	outcome := autoswitch.StartSelection(autoswitchAdapter{sw}, account, func() (autoswitch.StartSnapshot, error) {
		return readStartSnapshotFor(sw, account, family)
	}, autoswitch.WithClock(sw.Clk), autoswitch.WithOAuthClient(sw.OAuth), autoswitch.WithStatePath(sw.StatePath()))
	if outcome.Detail != "" {
		reportStartSelection(sw, stderr, outcome.Detail)
	}
	if outcome.Switched {
		sw.Log.Action("Switched to account "+outcome.To, "start")
	}
	if num := outcome.From; outcome.Switched || num != "" {
		if outcome.Switched {
			num = outcome.To
		}
		curStart().update(func(t *startTrace) { t.login = "the default login, account " + num })
	}
	return outcome.Hold
}

// anyMythosMark reports whether an account runs Mythos, by its model
// catalog or a force.
func anyMythosMark(sw *core.Switcher) bool {
	data, _ := sw.ReadSequence()
	if data == nil {
		return false
	}
	for _, n := range data.Sequence {
		if sw.Store.MythosFor(data, strconv.Itoa(n)) {
			return true
		}
	}
	return false
}

// withStartHold is env with startHoldEnv set to token, or without it for "",
// so a session never inherits another's hold; env itself when unchanged.
func withStartHold(env []string, token string) []string {
	return withStartVar(env, startHoldEnv, token)
}

// withStartVar is env with name set to value, or without it for "", so a
// session never inherits another's; env itself when unchanged.
func withStartVar(env []string, name, value string) []string {
	out := env
	for i, entry := range env {
		if key, _, _ := strings.Cut(entry, "="); envKeyIs(key, name) {
			out = append([]string(nil), env[:i]...)
			for _, rest := range env[i+1:] {
				if key, _, _ := strings.Cut(rest, "="); !envKeyIs(key, name) {
					out = append(out, rest)
				}
			}
			break
		}
	}
	if value == "" {
		return out
	}
	return append(out[:len(out):len(out)], name+"="+value)
}

// selectFableStartLogin is start's selection on the Fable store: the marked
// accounts in the Fable pool (reporting.FablePool) are the candidates, or
// account alone; the Fable store's live account is the current one; the
// switch is the engine's Fable switch, stamped and held in the Fable state
// file under its lock, the hold under token when the default selection holds
// one. With none of them in the pool, or without account by the Fable
// placement rule, toDefault is true: the session starts on the default login.
// Without marks, or with auto-switch off and no account, it changes nothing. A session with a link of its own (ownLink) and no
// account leaves the Fable store as it is while a login sits on a start login
// with room: the store itself, else the default login, where asIs says the
// session only comes up, with no selection there, and its link moves it; else on own, a start login's own login, when one is ready,
// and without one, while a start login is enrolled, a notice says so first.
// Its last notice names the accounts that need a Fable sign-in, unless the
// rule's notice ended in the Fable-room hint.
func selectFableStartLogin(account string, stderr io.Writer, token string, native, ownLink bool) (hold string, toDefault, asIs bool, own string) {
	sw, err := newSwitcher(store.Options{OAuth: oauth.NewHTTPClient(), Stderr: io.Discard})
	if err != nil {
		return "", false, false, ""
	}
	hinted := false
	defer func() {
		if !hinted {
			noteFableSignIn(sw.Store, stderr)
		}
	}()
	a := newFableAdapter(sw, sw.Log)
	if account != "" {
		data, readErr := sw.SequenceForUpdate()
		if readErr == nil {
			account, _, _, readErr = sw.ResolveAccountFrom(data, account)
		}
		if readErr != nil {
			return "", false, false, ""
		}
	}
	snapshot := func() (autoswitch.StartSnapshot, error) { return readFableStartSnapshot(sw, account, native) }
	snap, toDefault, err := fableStartsOnDefault(sw, account)
	if err != nil {
		reportStartSelection(sw, stderr, "Fable store: Could not select a start login: "+err.Error()+"; continuing with the current login.")
		return "", false, false, ""
	}
	if toDefault {
		reportStartSelection(sw, stderr, noFableStartLogin+"; starting on the default login.")
		return "", true, false, ""
	}
	if account == "" {
		if toDefault, notice, roomHint := fableSessionOnDefault(sw.Store); toDefault {
			reportStartSelection(sw, stderr, notice)
			hinted = roomHint
			return "", true, false, ""
		}
	}
	if account == "" && (len(snap.Marked) == 0 || !snap.Settings.Enabled) {
		return "", false, false, ""
	}
	if ownLink && account == "" {
		now := sw.Clk.Now()
		if snap.CurrentMarked && autoswitch.StartLoginHasRoom(snap, snap.Current, now) {
			return "", false, false, ""
		}
		why := "Fable store: Account-" + snap.Current + " is no start login"
		if snap.CurrentMarked {
			why = "Fable store: start login Account-" + snap.Current + " is at its limit"
		}
		if defaultIsStartLoginWithRoom(sw.Store, now) {
			reportStartSelection(sw, stderr, why+"; starting on the default login.")
			return "", true, true, ""
		}
		dir, num, hint := ownStartLogin(sw.Store)
		if dir != "" {
			reportStartSelection(sw, stderr, why+ownLoginNotice(num))
			return "", false, true, dir
		}
		if hint != "" {
			reportStartSelection(sw, stderr, why+ownLoginMissing("the Fable store", hint))
		}
	}
	outcome := autoswitch.StartSelection(a, account, snapshot, autoswitch.WithClock(sw.Clk), autoswitch.WithOAuthClient(sw.OAuth),
		autoswitch.WithStatePath(a.fable.StatePath()), autoswitch.WithStartHoldToken(token))
	if outcome.Detail != "" {
		reportStartSelection(sw, stderr, "Fable store: "+outcome.Detail)
	}
	if outcome.Switched {
		sw.Log.Action("Switched the Fable store to account "+outcome.To, "start")
	}
	return outcome.Hold, false, false, ""
}

// defaultIsStartLoginWithRoom reports whether the default login's current
// account, verified by its credential and enabled, is a start login below its
// limits by start's ranking: a session can come up there as it is. It reads files only.
func defaultIsStartLoginWithRoom(s *store.Store, now time.Time) bool {
	p := placementFor(s, false)
	login := p.login("", p.view)
	if login.err != nil {
		return false
	}
	num, _, _, err := login.owner.of("default")
	if err != nil || !store.StartLoginFrom(login.data, num) {
		return false
	}
	set, err := loadStartSettings(p.view.BackupDir())
	if err != nil {
		return false
	}
	snap := autoswitch.StartSnapshot{Settings: set, Entries: map[string]usage.UsageEntry{num: login.entry}}
	return autoswitch.StartLoginHasRoom(snap, num, now)
}

// noFableStartLogin is why start sends a Fable session to the default login
// although the Fable store is usable.
const noFableStartLogin = "no start login has a Fable login"

// fableStartsOnDefault is start's snapshot of the Fable store and whether
// start sends a Fable session to the default login on it: marks are set and
// auto-switch is on, or account is named, and none of them is in the Fable
// pool. start --check asks the same.
func fableStartsOnDefault(sw *core.Switcher, account string) (autoswitch.StartSnapshot, bool, error) {
	snap, err := readFableStartSnapshot(sw, account, false)
	toDefault := err == nil && (account != "" || len(snap.Marked) > 0 && snap.Settings.Enabled) && len(snap.Candidates) == 0
	if observeFableStartsOnDefault != nil {
		observeFableStartsOnDefault(snap, toDefault, err)
	}
	return snap, toDefault, err
}

// observeFableStartsOnDefault is a test seam, nil in production: it is told
// of every snapshot and answer fableStartsOnDefault gives.
var observeFableStartsOnDefault func(autoswitch.StartSnapshot, bool, error)

func reportStartSelection(sw *core.Switcher, stderr io.Writer, detail string) {
	line := startNotice(stderr, detail)
	if sw.Log != nil {
		sw.Log.Infof("start: %s", line)
	}
}

func readStartSnapshot(sw *core.Switcher, account string) (autoswitch.StartSnapshot, error) {
	return readStartSnapshotFor(sw, account, "")
}

// readStartSnapshotFor is start's snapshot of the default login for a session
// of family: the start logins are the marked ones, for a Mythos session the
// accounts marked for Mythos, and only those the default-session policy
// serves are current or candidates.
func readStartSnapshotFor(sw *core.Switcher, account, family string) (autoswitch.StartSnapshot, error) {
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	data, err := view.SequenceForUpdate()
	if err != nil {
		return autoswitch.StartSnapshot{}, err
	}
	set, err := loadStartSettings(view.BackupDir())
	if err != nil {
		return autoswitch.StartSnapshot{}, err
	}
	marked := store.StartLoginFrom
	if family == mythosFamily {
		marked = view.MythosFor
	}
	snap := autoswitch.StartSnapshot{Settings: set}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if marked(data, num) {
			snap.Marked = append(snap.Marked, num)
		}
	}
	if account == "" && (len(snap.Marked) == 0 || !set.Enabled) {
		return snap, nil
	}
	live := view.ResolveLiveSlot(data)
	snap.Current = live.Slot
	snap.CurrentDisabled = store.DisabledFrom(data, snap.Current)
	snap.CurrentMarked = !snap.CurrentDisabled && marked(data, snap.Current)
	current := account == "" && snap.CurrentMarked || account != "" && snap.Current == account
	if current && live.Source == store.SourceConfig && view.AccountKindFor(snap.Current) == "oauth" {
		return snap, fmt.Errorf("current login ownership could not be verified from cached credentials; run tycswap status to reconcile it")
	}
	// With auto-switch off a current start login gets no start hold.
	if current && !set.Enabled {
		return snap, nil
	}
	policy := defaultSessionPolicy(view, set, view.Clk.Now())
	serves := func(num string) bool { return policy.Serves == nil || policy.Serves(num) }
	snap.Settings = policy.Settings
	snap.CurrentMarked = snap.CurrentMarked && serves(snap.Current)
	if family == "opus" && account == "" && !snap.CurrentMarked && set.Enabled {
		pids, err := store.LiveProfilePIDs(view.DefaultProfileDir())
		snap.IdleOpus = err == nil && !slices.ContainsFunc(pids, func(pid int) bool { return policy.IndependentSessions[pid] == "" })
		snap.ReservedRank = policy.StartRank
	}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if snap.IdleOpus {
			if models, allocated := store.ModelsFrom(data, num); allocated && !slices.Contains(models, "opus") {
				continue
			}
		}
		if (account == "" && marked(data, num) && serves(num) || account == num) && view.RotationEligible(data, num) {
			snap.Candidates = append(snap.Candidates, num)
		}
	}
	if family == "fable" && account == "" {
		preferFableAllocations(&snap, view, data, true)
	}
	snap.Entries = (&core.Switcher{Store: view}).UsageEntriesByAccount(map[string]bool{})
	return snap, nil
}

// observeFableStartSnapshot is a test seam, nil in production: it is told of
// every Fable start snapshot read.
var observeFableStartSnapshot func()

// readFableStartSnapshot is start's snapshot of the Fable store: the live
// slot from backup or chain only, the candidates the marked accounts (or
// account) in the Fable pool, counted on the Fable windows as the Fable tick
// counts them. It makes no request.
func readFableStartSnapshot(sw *core.Switcher, account string, native bool) (autoswitch.StartSnapshot, error) {
	if observeFableStartSnapshot != nil {
		observeFableStartSnapshot()
	}
	view := sw.Store.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	data, err := view.SequenceForUpdate()
	if err != nil {
		return autoswitch.StartSnapshot{}, err
	}
	set, err := loadStartSettings(view.BackupDir())
	if err != nil {
		return autoswitch.StartSnapshot{}, err
	}
	snap := autoswitch.StartSnapshot{Settings: set}
	for _, n := range data.Sequence {
		if num := strconv.Itoa(n); store.StartLoginFrom(data, num) {
			snap.Marked = append(snap.Marked, num)
		}
	}
	if account == "" && (len(snap.Marked) == 0 || !set.Enabled) {
		return snap, nil
	}
	pool := map[string]bool{}
	for _, num := range reporting.FablePool(view) {
		pool[num] = true
	}
	snap.Current = view.FableStore().Live.Slot
	snap.CurrentDisabled = store.DisabledFrom(data, snap.Current)
	snap.CurrentMarked = pool[snap.Current] && store.StartLoginFrom(data, snap.Current)
	snap.Settings.Model = nil
	if names := reporting.FableWindowNames(view, view.Clk.Now()); len(names) > 0 {
		model := strings.Join(names, ",")
		snap.Settings.Model = &model
	}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if (account == "" && store.StartLoginFrom(data, num) || account == num) && pool[num] {
			snap.Candidates = append(snap.Candidates, num)
		}
	}
	if native && account == "" {
		preferFableAllocations(&snap, view, data, false)
	}
	snap.Entries = (&core.Switcher{Store: view}).UsageEntriesByAccount(map[string]bool{})
	return snap, nil
}

func loadStartSettings(root string) (settings.AutoSwitchSettings, error) {
	raw, err := os.ReadFile(settings.SettingsPath(root))
	if os.IsNotExist(err) {
		return settings.Default(), nil
	}
	if err != nil {
		return settings.AutoSwitchSettings{}, fmt.Errorf("settings.json could not be read: %w", err)
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		return settings.AutoSwitchSettings{}, fmt.Errorf("settings.json is not a JSON object")
	}
	if section, present := doc["autoswitch"]; present {
		if _, ok := section.(map[string]any); !ok {
			return settings.AutoSwitchSettings{}, fmt.Errorf("settings.json autoswitch is not an object")
		}
	}
	return settings.Load(root), nil
}

func startManagement(args startArguments, streams ioStreams) int {
	warning, err := paths.CheckPrivateRoot(paths.GetBackupRoot())
	if err != nil {
		startNotice(streams.err, err.Error())
		return 1
	}
	if warning != "" {
		startNotice(streams.err, warning)
	}
	if code, blocked := guardRoot(streams.err); blocked {
		return code
	}
	sw, err := constructSwitcher(false, streams.err)
	if err != nil {
		startNotice(streams.err, err.Error())
		return 1
	}
	if args.action == "--list" {
		data, err := sw.SequenceForUpdate()
		if err != nil {
			startNotice(streams.err, err.Error())
			return 1
		}
		for _, num := range store.NoStartNumbers(data) {
			fmt.Fprintln(streams.out, num)
		}
		return 0
	}
	marked := args.action == "--disallow"
	if err := sw.SetNoStart(args.id, marked); err != nil {
		startNotice(streams.err, err.Error())
		return 1
	}
	if data, err := sw.ReadSequence(); marked && err == nil && !sw.AnyCanTakeStart(data) {
		printStartNotice(streams.err, noStartAccountLeft)
	}
	return 0
}

// noStartAccountLeft is start --disallow's line when afterwards no start
// account can take a start.
const noStartAccountLeft = "No start account can take a start now: every start is refused until an account is allowed (tycswap start --allow ID) or signed in (tycswap login ID --lineage mythos)."

func showNextStart(streams ioStreams) int {
	model := "none"
	request, err := store.ReadNextStart(paths.GetBackupRoot())
	if err != nil {
		warnNextStart(streams.err, err)
		return 1
	}
	if request.Model != "" {
		model = request.Model
	}
	fmt.Fprintln(streams.out, model)
	return 0
}

func warnNextStart(stderr io.Writer, err error) {
	startNotice(stderr, fmt.Sprintf("Ignoring %v. Use tycswap start --next clear to clear the request.", err))
}

func startNotice(stderr io.Writer, message string) string {
	line := printStartNotice(stderr, message)
	curStart().update(func(t *startTrace) { t.notices = append(t.notices, line) })
	return line
}

// printStartNotice is startNotice for a line the start's log line leaves out.
func printStartNotice(stderr io.Writer, message string) string {
	line := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, message)
	fmt.Fprintln(stderr, "tycswap start: "+line)
	return line
}

func renderStartHelp(prog string, out io.Writer) int {
	fmt.Fprintf(out, "usage: %s start [--account ID] [--] [command [args...]]\n", prog)
	fmt.Fprintf(out, "       %s start --mythos [--account ID]\n", prog)
	fmt.Fprintf(out, "       %s start --next mythos|clear\n", prog)
	fmt.Fprintf(out, "       %s start --next show\n", prog)
	fmt.Fprintf(out, "       %s start --allow ID | --disallow ID | --list\n", prog)
	fmt.Fprintf(out, "       %s start --started\n", prog)
	fmt.Fprintf(out, "       %s start --check\n", prog)
	fmt.Fprintln(out, "\nStart on a marked login, then launch once (default: real Claude). A marked login with room")
	fmt.Fprintln(out, "comes first; one at its limit is still used, and auto-switch leaves it there until the session")
	fmt.Fprintln(out, "is up: --started, run as Claude Code's SessionStart hook, says so, else the hold ends after 30 s.")
	fmt.Fprintln(out, "--next show prints mythos or none and leaves the request in place.")
	fmt.Fprintln(out, "Selection failures launch on the current login. Arguments pass unchanged.")
	fmt.Fprintln(out, "Only native Claude's --model mythos (any case, [1m] kept) becomes "+nativeMythosModel+", as Claude has no such alias.")
	fmt.Fprintln(out, "--account also works with auto-switch off; inherited auth/profile overrides skip selection.")
	fmt.Fprintln(out, "Sessions on a Fable model start on the Fable store when one is on (tycswap login N --lineage fable),")
	fmt.Fprintln(out, "which moves to a marked login with a Fable login too; with marks but none such, they start on the default login.")
	fmt.Fprintln(out, "While no Fable login has room, they start on the default login when its account has Fable room.")
	fmt.Fprintln(out, "With the Fable store on and usable, they also name the accounts that need a Fable sign-in (tycswap login).")
	fmt.Fprintln(out, "Sessions on Mythos start on an account that runs Mythos (tycswap cvp), while one does.")
	fmt.Fprintln(out, "With no Mythos login ready and the default login's account at its limit, the start moves the default")
	fmt.Fprintln(out, "login to an account that runs Mythos with room (a start login, while any is marked), auto-switch on.")
	fmt.Fprintln(out, "For native Claude on Linux and WSL, CLAUDE_SECURESTORAGE_CONFIG_DIR points to a per-session link.")
	fmt.Fprintln(out, "With start logins marked, a Mythos start or resume begins on a start login's Mythos login, and a")
	fmt.Fprintln(out, "Fable start whose store is on no start login with room comes up on the default login when that is on one.")
	fmt.Fprintln(out, "A resume of a session last on the Fable store that --model, ANTHROPIC_MODEL or a settings")
	fmt.Fprintln(out, "env.ANTHROPIC_MODEL puts on Mythos starts where a new Mythos session does.")
	fmt.Fprintln(out, "--mythos --account ID of an account that is no start login comes up on a start login; --started")
	fmt.Fprintln(out, "then places it as one on that account's Mythos login: with auto-switch off, back there, also at its limit.")
	fmt.Fprintln(out, "A start that would otherwise switch or hold the default login or the Fable store comes up on a start")
	fmt.Fprintln(out, "login's Mythos login when one is ready: nothing shared moves, whatever the session's model.")
	fmt.Fprintln(out, "--started binds that link and moves the session on. The status line moves it when Claude")
	fmt.Fprintln(out, "changes model. To prepare for Mythos, run ! tycswap use mythos in the session, then /model claude-mythos-5-2.")
	fmt.Fprintln(out, "In-process subagents share this login. If Remote Control disconnects after a move, reconnect with /remote-control.")
	fmt.Fprintln(out, "Existing unlinked sessions keep their original login. --check reports a mismatch.")
	fmt.Fprintln(out, "TYCSWAP_START_HOLD records a start hold until the SessionStart hook releases it.")
	return 0
}
