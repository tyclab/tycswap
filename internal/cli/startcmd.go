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
	"strings"
	"unicode"

	"github.com/tyclab/tycswap/internal/launch"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

var startExec = launch.Exec
var startResolve = launch.Resolve
var startResolveDefault = launch.ResolveDefault

// startFamilyEnv carries a Mythos session's family to its SessionStart hook,
// which records it before the session's first status line.
const startFamilyEnv = "TYCSWAP_START_FAMILY"

// startFamilySourceEnv tells the SessionStart hook that the family
// startFamilyEnv carries is a settings default ("settings"), which the
// session's recorded family precedes, and no explicit override.
const startFamilySourceEnv = "TYCSWAP_START_FAMILY_SOURCE"

// startAnswerEnv hands the SessionStart hook the owner's "Use" to the start's
// allocation question: the approved claim startPreview names, consumed at
// the session's first binding.
const startAnswerEnv = "TYCSWAP_START_ANSWER"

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
		if opensNoSession(bin, parsed.command) {
			started.Store(&startTrace{}) // no start: neither end nor a signal writes a line
			if word := parsed.command[1]; parsed.account != "" && !strings.HasPrefix(word, "-") {
				printStartNotice(streams.err, accountWithoutSession(word, parsed.account))
				return 2
			}
			code, err := startExec(bin, parsed.command, withoutDeadLink(env))
			if err != nil {
				printStartNotice(streams.err, "Could not launch command: "+err.Error())
			}
			return code
		}
		return runStart(bin, parsed, env, streams, true)
	}()
	curStart().end(paths.GetBackupRoot(), fmt.Sprintf("not launched, exit %d", code))
	return code
}

// noSessionCommands are Claude Code's subcommands that open no session, plugin
// eval aside, read from version 2.1.355. docs/agents/session-start.md says when
// and how to check them: a word that Claude Code drops becomes a prompt, whose
// session would run unplaced.
var noSessionCommands = []string{
	"auth", "setup-token", "mcp", "plugin", "plugins", "update", "upgrade", "install", "doctor", "purge",
	"auto-mode", "accept-program", "gateway", "self-hosted-agent-proxy", "logs", "stop", "kill", "rm",
}

// subcommandOptions are the options of noSessionCommands' own, read from version
// 2.1.355. One is listed where Claude Code's main program does not have it, the
// help aside, and Claude Code stays in the subcommand with it, as probed the
// way docs/agents/session-start.md says. Left out, so that their calls are
// placed: plugin eval's, --remote of plugin tag, and --discard-unpushed and
// --force-remove-worktree of rm, which were not probed.
var subcommandOptions = []string{
	"--accept-command", "--all", "--api-url", "--author", "--author-email", "--available", "--callback-port",
	"--check", "--claudeai", "--client-id", "--client-secret", "--config", "--console", "--data-size",
	"--description", "--discard", "--dry-run", "--email", "--env", "--force", "--header", "--interactive",
	"--json", "--keep-data", "--key-file", "--label", "--marketplace", "--message", "--no-browser", "--profile",
	"--prune", "--push", "--scope", "--sparse", "--sso", "--strict", "--text", "--transport", "--values-stdin",
	"--web", "--with", "--yes", "-H", "-a", "-e", "-f", "-i", "-m", "-s", "-t", "-y", "--help", "-h",
}

// opensNoSession reports whether command, resolved to bin, is a call of Claude
// Code that starts no session: one for its version or help alone, since beside
// a further argument these words can be an option's value, or a subcommand of
// noSessionCommands as the first argument with no option but
// subcommandOptions, since others, such as --bg and -p, can start a session
// from behind the subcommand. A bare -- ends the options, but not directly
// behind an option, whose value it can be.
func opensNoSession(bin string, command []string) bool {
	if len(command) < 2 || !launch.IsClaudeCommand(bin) {
		return false
	}
	first, further := command[1], command[2:]
	switch first {
	case "--version", "-v", "-V", "--help", "-h":
		return len(further) == 0
	case "plugin", "plugins":
		if slices.Contains(further, "eval") {
			return false
		}
	}
	for i, arg := range further {
		if arg == "--" {
			if i == 0 || !strings.HasPrefix(further[i-1], "-") {
				break
			}
			continue
		}
		name := arg
		if strings.HasPrefix(arg, "--") {
			name, _, _ = strings.Cut(arg, "=")
		}
		if strings.HasPrefix(arg, "-") && !slices.Contains(subcommandOptions, name) {
			return false
		}
	}
	return slices.Contains(noSessionCommands, first)
}

// accountWithoutSession is the refusal of --account with Claude Code's
// subcommand word, which opens no session.
func accountWithoutSession(word, account string) string {
	line := "claude " + word + " opens no session and runs on the login the caller is on; run it without --account."
	if word == "auth" {
		line += " tycswap login " + account + " --lineage mythos signs in that account's own login."
	}
	return line
}

// withoutDeadLink is env without the variable of an inherited session link that
// is gone or leads nowhere, as in a shell that outlived its session: Claude
// Code would make a folder at the link's path that nothing reads or cleans.
func withoutDeadLink(env []string) []string {
	if sessionLinkPath == "" {
		return env
	}
	_, err := os.Readlink(sessionLinkPath)
	if err == nil {
		_, err = os.Stat(sessionLinkPath)
	}
	if err == nil {
		return env
	}
	return withStartVar(env, secureStorageEnv, "")
}

func runStart(bin string, parsed startArguments, env []string, streams ioStreams, checkNext bool) int {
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
	for _, key := range []string{recoveredFableEnv, startAnswerEnv, startFamilySourceEnv} {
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
		placed, code := placeStart(bin, args, parsed, env, streams, requested, refuseStart, launchUnlinked)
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
			return runStart(bin, parsed, env, streams, false)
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
func placeStart(bin string, args []string, parsed startArguments, env []string, streams ioStreams, family string, refuse func(string) int, launchUnlinked func(string)) (placedStart, int) {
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
	if reason := claudeSettingsAuth(root, family == mythosFamily); reason != "" {
		if family == mythosFamily {
			return placedStart{}, refuse("Cannot start an independent Mythos session because " + reason + ".")
		}
		return placedStart{}, refuse("Cannot start the session on a start account's own login because " + reason + ".")
	}
	var set *settings.AutoSwitchSettings
	loaded, setErr := loadStartSettings(root)
	if setErr == nil {
		set = &loaded
	} else if family == mythosFamily {
		return placedStart{}, refuse(setErr.Error())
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
	curStart().update(func(t *startTrace) { t.login = "account " + choice.num + "'s own login" })
	var lines []string
	if setErr != nil {
		lines = append(lines, "Could not read the settings ("+setErr.Error()+"); starting on Account-"+choice.num+"'s own login without checking its room.")
	}
	recorded := ""
	if family == mythosFamily && sessionUUID.MatchString(resumed) {
		recorded = recordedMythosLogin(view, resumed)
	}
	if recorded != "" {
		if line := resumeLoginLine(view, data, recorded, now); line != "" {
			lines = append(lines, line)
		}
	}
	noQuota := ""
	if family == mythosFamily {
		noQuota = mythosNoQuota(view, data, *set, choice.num, recorded, now)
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
			if parsed.account != "" {
				if _, why := namedStartAccount(view, data, set, family, parsed.account, now); why != "" {
					return fail(why)
				}
			}
			// The chosen account itself, not the choice: another may now come first.
			still := view.CanTakeStart(data, choice.num) && admitsStart(view, data, family, choice.num)
			if _, current, err := startPreview(view, link, family); err != nil || !still || current != claim {
				return fail("account or allocation changed while awaiting the answer; retry the start")
			}
			placed.answer = claim
		}
	}
	recovered, err := recoveredFableStart(root, family, args[1:])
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
	for _, line := range []string{
		"\nStart Claude Code on the own login of a start account, then launch once (default: real Claude).",
		"A start account is an enabled OAuth account without the no-start mark (--disallow ID sets it,",
		"--allow ID removes it, --list prints the marked accounts) whose own login is signed in and",
		"has not ended (tycswap login ID --lineage mythos). An account whose model list offers Fable and Mythos comes",
		"first, else one whose list offers Fable; one with room before one at its limit, then roster order.",
		"A force, a plan or an unknown model list is no offer. A Mythos session takes only an account",
		"whose model list offers Mythos, a Fable session only one that runs Fable without a force.",
		"--account ID comes up on that account's own login only, also with auto-switch off.",
		"A start switches and holds no shared login, except a Fable start that refills or joins a",
		"parked or recovered Fable store.",
		"A start that no account can take is refused (exit 1), naming the first repair: a sign-in,",
		"tycswap enable, tycswap start --allow or tycswap add --login. A start is also refused while a",
		"Claude settings file overrides authentication and when the command is not Claude Code; a",
		"Mythos start also while a Claude settings file or tycswap's settings file cannot be read.",
		"Where the account store cannot be read, the command launches on the caller's login.",
		"CLAUDE_CONFIG_DIR, an auth or storage override, or --bare launches unchanged; --mythos refuses them.",
		"Claude Code's version, help and subcommands that open no session (such as auth, mcp, plugin, update",
		"or doctor as the first argument) are no start and run with the arguments as they came in, also while",
		"starts are refused; --account is refused with such a subcommand. agents, attach, respawn, daemon,",
		"import, remote-control, rc, self-hosted-runner, ultrareview and plugin eval are starts, and so is a",
		"subcommand with an option that is not on tycswap's list of their own, such as -p, --bg or --model.",
		"--next show prints mythos or none and leaves the request in place. Arguments pass unchanged.",
		"Only native Claude's --model mythos (any case, [1m] kept) becomes " + nativeMythosModel + ", as Claude has no such alias.",
		"Where the session's destination leaves its model out of the account's allocation, the start",
		"asks before the launch; Use goes to the hook, Wait refuses the start.",
		"For native Claude on Linux and WSL, CLAUDE_SECURESTORAGE_CONFIG_DIR points to a per-session link.",
		"--started, run as Claude Code's SessionStart hook, binds that link and moves the session to the",
		"login its model belongs on; a resumed Mythos session returns to the Mythos login it is recorded on",
		"while that has room. The status line moves it when Claude changes model. To prepare for",
		"Mythos, run ! tycswap use mythos in the session, then /model claude-mythos-5-2.",
		"In-process subagents share this login. If Remote Control disconnects after a move, reconnect with /remote-control.",
		"Existing unlinked sessions keep their original login. --check reports a mismatch.",
	} {
		fmt.Fprintln(out, line)
	}
	return 0
}
