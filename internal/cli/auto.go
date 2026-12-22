//go:build linux

// auto.go — the `tycswap auto` pre-dispatched subcommand.
//
// Implements the flag grammar (--once/--json/--interval/
// --five-hour-threshold/--seven-day-threshold/--model-threshold/--cooldown/
// --dry-run/--debug; one threshold flag per window replaces --threshold,
// the include-api-key-accounts pair is gone with its setting,
// and --model with autoswitch.model), merged_with_cli,
// the engine construction, --once (exit = outcome), loop mode with SIGTERM→Stop and the dimmed banner, and the
// JSONL/human emit callbacks. The compact JSONL/error-envelope discipline is distinct from the main path's indent-2. prog is hardcoded
// "tycswap auto".
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	codexauto "github.com/tyclab/tycswap/internal/codex/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

const autoProg = "tycswap auto"

// modelFlagRemoved is the one line `auto --model` and `switch --model` exit 2
// with: what is counted follows the sessions.
const modelFlagRemoved = "--model was removed: auto-switch counts the models the sessions run."

// autoCommand handles `tycswap auto ...`. argv excludes "auto".
func autoCommand(_ string, argv []string, s ioStreams) int {
	if len(argv) > 0 && (argv[0] == "on" || argv[0] == "off" || argv[0] == "status") {
		return autoOnOffCommand(argv[0], argv[1:], s)
	}
	var once, jsonMode, dryRun, debug, observe bool
	var interval, cooldown *float64
	// One flag per bar, named after the window it governs.
	var fiveHour, sevenDay, modelBar *float64

	// takeFloat / takeStr consume the value for a value flag, erroring (exit 2)
	// on a missing/invalid argument.
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		next := func() (string, bool) {
			if i+1 < len(argv) {
				i++
				return argv[i], true
			}
			return "", false
		}
		switch {
		case tok == "--once":
			once = true
		case tok == "--json":
			jsonMode = true
		case tok == "--dry-run":
			dryRun = true
		case tok == "--observe":
			// One tick for a status line near a bar: reads Claude Code's
			// statusline JSON on stdin.
			observe, once = true, true
		case tok == "--debug":
			debug = true
		case tok == "--interval":
			v, ok := next()
			if !ok {
				return subError(autoProg, s.err, "argument --interval: expected one argument")
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return subError(autoProg, s.err, fmt.Sprintf("argument --interval: invalid float value: '%s'", v))
			}
			interval = &f
		case tok == "--five-hour-threshold" || tok == "--seven-day-threshold" || tok == "--model-threshold":
			v, ok := next()
			if !ok {
				return subError(autoProg, s.err, "argument "+tok+": expected one argument")
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return subError(autoProg, s.err, fmt.Sprintf("argument %s: invalid float value: '%s'", tok, v))
			}
			switch tok {
			case "--five-hour-threshold":
				fiveHour = &f
			case "--seven-day-threshold":
				sevenDay = &f
			default:
				modelBar = &f
			}
		case tok == "--cooldown":
			v, ok := next()
			if !ok {
				return subError(autoProg, s.err, "argument --cooldown: expected one argument")
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return subError(autoProg, s.err, fmt.Sprintf("argument --cooldown: invalid float value: '%s'", v))
			}
			cooldown = &f
		case tok == "--model":
			fmt.Fprintln(s.err, modelFlagRemoved)
			return 2
		case tok == "-h" || tok == "--help":
			renderAutoHelp(s.out)
			return 0
		default:
			return subError(autoProg, s.err, "unrecognized arguments: "+tok)
		}
	}

	sw, err := constructSwitcher(debug, s.err)
	if err != nil {
		return autoError(err, jsonMode, s)
	}
	if code, blocked := guardRoot(s.err); blocked {
		return code
	}
	setSigintJSON(jsonMode)
	setSigintNote("Auto-switch stopped")

	merged := settings.MergedWithCLI(settings.Load(sw.BackupDir()), settings.CLIOverrides{
		FiveHourThreshold: fiveHour,
		SevenDayThreshold: sevenDay,
		ModelThreshold:    modelBar,
		IntervalSeconds:   interval,
		CooldownSeconds:   cooldown,
	})

	onEvent := humanEmit(s.out)
	if jsonMode {
		onEvent = jsonlEmit(s.out)
	}
	root := sw.BackupDir()
	on := autoSwitchOn(root)
	// Off, a real tick is said as a tick would say it, without building one:
	// no session policy, no usage fetch or switch, no Codex engine. The side work that moves no login still runs, the catalog check
	// with its process reads and guarded refreshes among it.
	sayDisabled := func() {
		onEvent(autoswitch.NoSwitchEvent{Ts: sw.Clk.Now().UTC().Format("2006-01-02T15:04:05") + "Z",
			Reason: "disabled", Detail: autoswitch.DisabledDetail})
	}
	if observe {
		raw, _ := io.ReadAll(io.LimitReader(s.in, 1<<20))
		var linkedNews bool
		if sessionLinkPath != "" && !dryRun {
			id, model := observedSessionModel(raw)
			result, err := placeSession(sw, id, sessionLinkPath, model, "", true, false, "status line")
			if err != nil {
				sw.Log.Debugf("Session placement: %v", err)
			} else {
				linkedNews = result.news && on
			}
		}
		if !observeTicks(sw, raw, merged, on || dryRun) && !linkedNews {
			if !on && !dryRun {
				sayDisabled()
			}
			return int(autoswitch.NoAction)
		}
	} else {
		autoForegroundNotice(s, on, !once, jsonMode, dryRun, merged)
		if once && !on && !dryRun {
			sayDisabled()
			// Retiring a former session group or profile never moves the
			// default login, and `add` tells its user the next tick does it.
			mythosTick(sw, merged, onEvent, false)
			retireGroups(sw, onEvent, false)
			retireProfiles(sw, false)
			cvpSideRound(context.Background(), sw)
			// Nor does storing a login Claude Code rotated in the Fable
			// store: off stops switches, and every read stores the default
			// login's the same way.
			if sw.Store.FableStore().On {
				sw.Store.HarvestFableLive()
			}
			return int(autoswitch.NoAction)
		}
	}
	// A scheduled tick counts the models the default login's live sessions
	// run while some usable account can serve them, and leaves accounts with
	// Fable room to Fable while none of them runs it.
	policy := reporting.PolicyResult{Settings: merged}
	if once {
		policy = defaultSessionPolicy(sw.Store, merged, sw.Clk.Now())
	}

	// The Codex engine emits from its own goroutine in loop mode; one mutex
	// keeps the two engines' lines whole on the shared stdout.
	var outMu sync.Mutex
	emitClaude := onEvent
	onEvent = func(ev autoswitch.Event) {
		outMu.Lock()
		defer outMu.Unlock()
		emitClaude(ev)
	}
	engine := defaultEngine(sw, policy, onEvent, dryRun)

	// Codex rides along in this process as its own small engine (claude-swap
	// PR #252 cli.py _codex_auto_engine); nil on a Claude-only machine, which
	// then behaves exactly as before.
	codexEngine := newCodexAutoEngine(merged, s)
	agyEngine := newAgyAutoEngine(merged, s)
	runCodexTick := func(ctx context.Context) {
		if codexEngine == nil {
			return
		}
		tick := codexEngine.Tick(ctx, dryRun)
		if codexTickShown(tick, dryRun) {
			outMu.Lock()
			emitCodexTick(s.out, tick, jsonMode)
			outMu.Unlock()
		}
	}
	runAgyTick := func(ctx context.Context) {
		tick, ran := agyAutoTick(ctx, agyEngine, sw.BackupDir(), dryRun)
		if ran && agyTickShown(tick, dryRun) {
			outMu.Lock()
			emitAgyTick(s.out, tick, jsonMode)
			outMu.Unlock()
		}
	}

	codexRound := func(ctx context.Context) {
		autoSideRound(ctx, sw, merged, onEvent, dryRun, once, runCodexTick)
	}
	if once {
		// Claude first, the Fable store's tick after the default one, then
		// Codex and Agy; the exit status is the more significant Claude outcome.
		code := int(onceTicks(sw, engine, merged, onEvent, dryRun))
		// A status line's tick is about latency; group retirement, Codex and
		// Agy wait for the scheduled one.
		if !observe {
			bg := context.Background()
			codexRound(bg)
			runAgyTick(bg)
		}
		return code
	}

	// Loop mode: SIGTERM (systemd stop) exits the loop cleanly.
	sigterm := make(chan os.Signal, 1)
	signal.Notify(sigterm, syscall.SIGTERM)
	defer claimSignals(syscall.SIGTERM)()
	go func() {
		<-sigterm
		engine.Stop()
	}()
	loopInterval := time.Duration(merged.IntervalSeconds * float64(time.Second))
	stopCodex := startCodexLoop(true, loopInterval, codexRound)
	stopAgy := startCodexLoop(agyEngine != nil, loopInterval, runAgyTick)
	code := engine.RunLoop()
	stopAgy()
	stopCodex()
	return code
}

// Automatic moves honor the allocations of every known model on this login.
type scheduledDefault struct {
	tickAdapter
	policy reporting.PolicyResult
}

func (a scheduledDefault) SwitchableAccountNumbers() []string {
	candidates := a.tickAdapter.SwitchableAccountNumbers()
	if len(a.policy.Sessions) == 0 && a.policy.FableOnDefault == 0 {
		return candidates
	}
	data, err := a.SequenceForUpdate()
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(candidates, func(num string) bool { return allocatedAway(data, a.policy, num) })
}

// allocatedAway reports whether num's explicit allocation lacks a known model
// that policy's sessions run on the default login; without sessions it never does.
func allocatedAway(data *store.SequenceData, policy reporting.PolicyResult, num string) bool {
	models, explicit := store.ModelsFrom(data, num)
	if !explicit {
		return false
	}
	if policy.FableOnDefault > 0 && !slices.Contains(models, "fable") {
		return true
	}
	return slices.ContainsFunc(policy.Sessions, func(family string) bool {
		return (family == "opus" || family == "fable" || family == mythosFamily) && !slices.Contains(models, family)
	})
}

// defaultEngine is the default store's engine `auto` runs under policy.
func defaultEngine(sw *core.Switcher, policy reporting.PolicyResult, onEvent func(autoswitch.Event), dryRun bool) *autoswitch.Engine {
	root := sw.BackupDir()
	var opusOnly func() bool
	if policy.OpusOnly {
		opusOnly = func() bool { return defaultSessionPolicy(sw.Store, policy.Settings, sw.Clk.Now()).OpusOnly }
	}
	return autoswitch.NewEngine(scheduledDefault{newTickAdapter(engineSwitcher(sw, dryRun)), policy}, policy.Settings, onEvent, dryRun,
		autoswitch.WithOpusDrain(opusOnly),
		autoswitch.WithOAuthClient(sw.OAuth),
		autoswitch.WithLogger(sw.Log),
		autoswitch.WithClock(sw.Clk),
		autoswitch.WithReserved(policy.Reserved),
		autoswitch.WithReservedRank(policy.ReservedRank),
		autoswitch.WithReservedRankRead(func() func(string) int {
			return defaultSessionPolicy(sw.Store, policy.Settings, sw.Clk.Now()).ReservedRank
		}),
		autoswitch.WithShareReason(policy.ShareReason),
		autoswitch.WithUnservable(policy.Unservable),
		autoswitch.WithServes(reporting.MythosModel, policy.Serves),
		autoswitch.WithEnabled(func() bool { return autoSwitchOn(root) }),
	)
}

func reconcileDisabledTick(sw *core.Switcher, onEvent func(autoswitch.Event)) autoswitch.TickOutcome {
	enabled := func() bool { return autoSwitchOn(sw.BackupDir()) }
	if !enabled() {
		return autoswitch.NoAction
	}
	outcome := autoswitch.NoAction
	err := lifecycle.RetryDisabledSelections(sw.Store, enabled, func(w lifecycle.Withdrawal) {
		if w.Stays != "" {
			return // disable said why; a line per run would only repeat it
		}
		from, to := w.From, w.To
		ts := sw.Clk.Now().UTC().Format(time.RFC3339)
		var event autoswitch.Event = autoswitch.NoSwitchEvent{Ts: ts, Reason: "withdrawn",
			Detail: "Disabled Account-" + from.Number + " is saved; no eligible replacement is available"}
		if to.Number != "" {
			event = autoswitch.SwitchEvent{Ts: ts, Trigger: "disabled-account",
				FromRef: map[string]any{"number": slotNumber(from.Number), "email": from.Email},
				ToRef:   map[string]any{"number": slotNumber(to.Number), "email": to.Email}}
		}
		if w.Fable {
			event = fableEvent{event}
		}
		onEvent(event)
		outcome = autoswitch.Switched
	})
	if err != nil {
		onEvent(autoswitch.ErrorEvent{Ts: sw.Clk.Now().UTC().Format(time.RFC3339), Message: err.Error()})
		return autoswitch.Error
	}
	return outcome
}

// onceTicks is `auto --once`'s tick: the withdrawal of a disabled account's
// logins, whose error stops no other part, the engine's, while auto-switch is
// on one usage read of an account whose default login is rejected and the Fable
// store's (also in a dry run), after a real one the linked Fable
// sessions' placement, and the more significant outcome.
func onceTicks(sw *core.Switcher, engine *autoswitch.Engine, merged settings.AutoSwitchSettings, onEvent func(autoswitch.Event), dryRun bool) autoswitch.TickOutcome {
	outcome := autoswitch.NoAction
	if !dryRun {
		outcome = reconcileDisabledTick(sw, onEvent)
	}
	outcome = significantOutcome(outcome, engine.Tick())
	if dryRun || autoSwitchOn(sw.BackupDir()) {
		if !dryRun {
			reporting.ReadRejectedAccount(sw.Store)
		}
		if fable, ran := fableTick(sw, merged, onEvent, dryRun); ran {
			outcome = significantOutcome(outcome, fable)
			if !dryRun {
				placeFableSessions(sw)
			}
		}
	}
	return significantOutcome(outcome, mythosTick(sw, merged, onEvent, dryRun))
}

// autoForegroundNotice says once what a foreground run finds: off, a stderr
// line naming `tycswap auto on`; on, the loop's banner.
func autoForegroundNotice(s ioStreams, on, loop, jsonMode, dryRun bool, merged settings.AutoSwitchSettings) {
	if !on {
		fmt.Fprintln(s.err, "Auto-switch is off; tycswap auto on turns it on.")
		return
	}
	if loop && !jsonMode {
		dry := ""
		if dryRun {
			dry = " (dry-run)"
		}
		fmt.Fprintln(s.out, printer.Dimmed(fmt.Sprintf(
			"Auto-switch running: 5h %s%% · 7d %s%%, every %.0fs%s — Ctrl-C to stop",
			pctText(merged.FiveHourThreshold), pctText(merged.SevenDayThreshold),
			merged.IntervalSeconds, dry)))
	}
}

// defaultSessionPolicy is the scheduled tick's session policy, which scans
// the running processes; a variable so a test can see it was not asked.
var defaultSessionPolicy = reporting.DefaultSessionPolicyResult

// autoSwitchOn is autoswitch.enabled, the one on/off every tick path reads
// afresh.
func autoSwitchOn(root string) bool { return settings.Load(root).Enabled }

// autoOnOffCommand is `tycswap auto on [--if-unset] | off | status [--json]`. The setting is written through settings, under its lock.
func autoOnOffCommand(verb string, rest []string, s ioStreams) int {
	var ifUnset, jsonMode bool
	for _, tok := range rest {
		switch {
		case verb == "on" && tok == "--if-unset":
			ifUnset = true
		case verb == "status" && tok == "--json":
			jsonMode = true
		default:
			return subError(autoProg, s.err, "unrecognized arguments: "+tok)
		}
	}
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		return autoError(err, jsonMode, s)
	}
	if code, blocked := guardRoot(s.err); blocked {
		return code
	}
	root := sw.BackupDir()
	switch {
	case verb == "status":
		on := autoSwitchOn(root)
		parking, err := sw.Store.ParkingStatus()
		if err != nil {
			return autoError(err, jsonMode, s)
		}
		shares := reporting.SharesNow(sw.Store)
		if jsonMode {
			writeJSONCompact(s.out, struct {
				SchemaVersion int            `json:"schemaVersion"`
				Enabled       bool           `json:"enabled"`
				FableStartup  string         `json:"fableStartup,omitempty"`
				OpusShare     map[string]any `json:"opusShare,omitempty"`
			}{jsonout.SchemaVersion, on, parking.Description(), shareStatus(root, shares)})
			return 0
		}
		data, _ := sw.ReadSequence()
		fmt.Fprintln(s.out, "Auto-switch: "+onOffWord(on))
		if parking != nil {
			fmt.Fprintln(s.out, "Fable store: "+reporting.ParkingLine(parking, data))
		}
		if len(shares) > 0 {
			fmt.Fprintf(s.out, "Fable reserve: %s%% of an account's Fable or Mythos window room is kept in its week; other models fill the rest\n",
				settings.FormatSettingValue(settings.Load(root).FableReserve))
			for _, share := range shares {
				fmt.Fprintf(s.out, "  Account-%s%s: %s\n", share.Number, reporting.DisabledMark(data, share.Number), share.Line())
			}
		}
		return 0
	case ifUnset:
		seeded, err := settings.SeedSetting(root, "autoswitch.enabled", "true")
		if err != nil {
			return autoError(err, false, s)
		}
		if !seeded {
			fmt.Fprintln(s.out, "Auto-switch left as it was: "+onOffWord(autoSwitchOn(root))+".")
			return 0
		}
	default:
		if _, err := settings.SetSetting(root, "autoswitch.enabled", strconv.FormatBool(verb == "on")); err != nil {
			return autoError(err, false, s)
		}
	}
	sw.Log.Info("Auto-switch turned " + verb + " (cli)")
	sw.Log.Action("Set autoswitch.enabled="+strconv.FormatBool(verb == "on"), cliActor())
	fmt.Fprintln(s.out, "Auto-switch "+verb+".")
	return 0
}

// shareStatus is auto status --json's opusShare: the setting and every
// account with a reserve; nil without one.
func shareStatus(root string, shares []reporting.AccountShare) map[string]any {
	if len(shares) == 0 {
		return nil
	}
	accounts := make([]map[string]any, 0, len(shares))
	for _, share := range shares {
		row := share.Fields()
		row["number"] = slotNumber(share.Number)
		accounts = append(accounts, row)
	}
	return map[string]any{"share": settings.Load(root).FableReserve, "accounts": accounts}
}

func onOffWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// emitCodexTick prints one Codex tick in the engine's event contract
// (deviation 2): a compact JSONL object with schemaVersion/event/ts under
// --json, else the same timestamped, kind-colored line the Claude events use.
func emitCodexTick(out io.Writer, tick codexauto.Tick, jsonMode bool) {
	now := time.Now()
	if jsonMode {
		line := codexTickFields(tick)
		line["schemaVersion"] = jsonout.SchemaVersion
		line["event"] = "codex"
		line["ts"] = now.UTC().Format("2006-01-02T15:04:05Z")
		writeJSONCompact(out, line)
		return
	}
	line := tick.Human()
	switch tick.Outcome {
	case codexauto.OutcomeSwitched:
		line = printer.Accent(line)
	case codexauto.OutcomeError:
		line = printer.Yellowed(line)
	default:
		line = printer.Dimmed(line)
	}
	fmt.Fprintf(out, "%s  %s\n", now.Format("15:04:05"), line)
}

// jsonlEmit prints one compact JSON object per event on stdout.
func jsonlEmit(out io.Writer) func(autoswitch.Event) {
	return func(ev autoswitch.Event) { writeJSONCompact(out, ev.JSON()) }
}

// humanEmit prints a timestamped, kind-colored human line per event
// (Python's human_emit).
func humanEmit(out io.Writer) func(autoswitch.Event) {
	return func(ev autoswitch.Event) {
		stamp := time.Now().Format("15:04:05")
		line := ev.Human()
		switch ev.Kind() {
		case "switch":
			line = printer.Accent(line)
		case "error", "account-quarantined":
			line = printer.Yellowed(line)
		case "poll", "no-switch", "sleep":
			line = printer.Dimmed(line)
		}
		fmt.Fprintf(out, "%s  %s\n", stamp, line)
	}
}

// autoError presents a ClaudeSwitchError: the COMPACT JSON envelope in JSON
// mode, else a red stderr line; exit 1.
func autoError(err error, jsonMode bool, s ioStreams) int {
	if jsonMode {
		writeJSONCompact(s.out, jsonout.ErrorEnvelope(err))
	} else {
		errorTo(s.err, "Error: "+err.Error())
	}
	return 1
}

func renderAutoHelp(out io.Writer) {
	fmt.Fprintln(out, "usage: tycswap auto [-h] [--once] [--json] [--interval SECONDS]")
	fmt.Fprintln(out, "                  [--five-hour-threshold PCT] [--seven-day-threshold PCT]")
	fmt.Fprintln(out, "                  [--model-threshold PCT] [--cooldown SECONDS]")
	fmt.Fprintln(out, "                  [--dry-run] [--debug] [--observe]")
	fmt.Fprintln(out, "       tycswap auto on [--if-unset]")
	fmt.Fprintln(out, "       tycswap auto off")
	fmt.Fprintln(out, "       tycswap auto status [--json]")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Auto-switch is off until `tycswap auto on` (autoswitch.enabled). Every tick")
	fmt.Fprintln(out, "reads it first: off, a tick looks at no account and reports no-switch")
	fmt.Fprintln(out, "\"disabled\" (exit 2 with --once); --dry-run still shows what it would do.")
	fmt.Fprintln(out, "`on --if-unset` turns it on only when nothing has set it yet.")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Each window has a bar of its own: the 5h window bursts and refills in hours,")
	fmt.Fprintln(out, "the 7d one is the account's whole budget, and with --once a per-model week")
	fmt.Fprintln(out, "counts for the models the default login's sessions run, while some usable")
	fmt.Fprintln(out, "account can serve them.")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "--observe reads the JSON Claude Code passes its status line on stdin and, when")
	fmt.Fprintln(out, "a 5h or 7d window there is within 15 points of its bar, runs one tick that")
	fmt.Fprintln(out, "fetches the active account's usage at once (at most once per 15 s).")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Auto-switch rotates between subscription accounts only: it never moves onto")
	fmt.Fprintln(out, "or off an API-key account, since that changes how Claude Code authenticates.")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Exit codes with --once:")
	fmt.Fprintln(out, "  0  switched to another account")
	fmt.Fprintln(out, "  1  error (network trouble, lock contention, ...)")
	fmt.Fprintln(out, "  2  no action needed, or auto-switch is off")
	fmt.Fprintln(out, "  3  blocked: wanted to switch but no viable target / all exhausted")
}

// pctText renders a bar the way the settings show it: 85 as "85", 99.5 as
// "99.5".
func pctText(v float64) string { return settings.FormatSettingValue(v) }

// autoSideRound is the round of `tycswap auto` beside the Claude tick. The
// retirement runs whatever the setting; the Codex tick follows it each
// round, as the Claude tick does, and a dry run still decides. The
// catalog check comes last, with the round's context, and never in a dry
// run.
func autoSideRound(ctx context.Context, sw *core.Switcher, merged settings.AutoSwitchSettings, onEvent func(autoswitch.Event), dryRun, once bool, codexTick func(context.Context)) {
	if !once {
		if !dryRun && autoSwitchOn(sw.BackupDir()) {
			reporting.ReadRejectedAccount(sw.Store)
		}
		mythosTick(sw, merged, onEvent, dryRun)
	}
	if !once && !dryRun {
		reconcileDisabledTick(sw, onEvent)
	}
	retireGroups(sw, onEvent, dryRun)
	retireProfiles(sw, dryRun)
	if dryRun || autoSwitchOn(sw.BackupDir()) {
		codexTick(ctx)
	}
	if !dryRun {
		cvpSideRound(ctx, sw)
	}
}
