//go:build linux

package cli

import (
	"context"
	"io"

	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/codex/switcher"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/tui"
)

// *core.Switcher satisfies the frozen tui.Facade method set. The
// assertion lives in cli.
var _ tui.Facade = (*core.Switcher)(nil)

func init() {
	RunTUI = runTUI
}

func runTUI(f any, start string) int {
	sw := f.(*core.Switcher)
	ctx, cancel := context.WithCancel(context.Background())
	opts, waitReads := tuiOptions(ctx, sw)
	code := tuiRun(disablingFacade{sw, "tui"}, start, opts...)
	cancel()
	waitReads()
	return code
}

// tuiOptions also returns the wait for the Agy background quota read, which
// ends with ctx; the TUI waits for it on quit so its staged login is deleted.
func tuiOptions(ctx context.Context, sw *core.Switcher) ([]tui.Option, func()) {
	opts := []tui.Option{tui.WithEngineFactory(engineFactoryFor(sw)), tui.WithActionLog(sw.Log.Action)}
	hasCodex, hasAgy := codexIsPresent(), agyIsPresent()
	if !hasCodex && !hasAgy {
		return opts, func() {}
	}
	var codexSw *switcher.Switcher
	var codexActions tui.CodexActions
	if hasCodex {
		codexSw = newQuietCodexSwitcher()
		codexActions = codexSw
	}
	var agySw *agyswitcher.Switcher
	if hasAgy {
		agySw = newQuietAgySwitcher()
	}
	src := providers.NewMultiSnapshotSource(ctx, sw, codexSw, agySw)
	opts = append(opts, withTUIProviders(ctx, src, codexActions))
	if agySw == nil {
		return opts, func() {}
	}
	return append(opts, withTUIAgy(agySw)), func() { agySw.WaitBackground(agyStopWait) }
}

var (
	tuiRun         = tui.Run
	codexIsPresent = providers.CodexIsPresent

	// newQuietCodexSwitcher is the Codex switcher of a surface that draws its
	// own screen, the TUI and the dashboard. It discards the switcher's
	// stdout: Remove warns there about an active slot even when assumeYes is
	// set, a write to stdout under the alt screen corrupts the display, and
	// the dashboard's terminal is not where its user looks. The confirmation
	// modal has already said what the warning would.
	newQuietCodexSwitcher = func() *switcher.Switcher {
		return switcher.New(switcher.Options{Stdout: io.Discard})
	}

	withTUIProviders = tui.WithProviders
	withTUIAgy       = tui.WithAgy
)

// Forwards sw.OAuth, not a fresh oauth.NewHTTPClient(), which would ignore the client the switcher was built with.
func engineFactoryFor(sw *core.Switcher) tui.EngineFactory {
	return func(s settings.AutoSwitchSettings, onEvent func(autoswitch.Event), dryRun bool) tui.AutoEngine {
		return newAutoEngine(sw, s, onEvent, dryRun, sw.OAuth)
	}
}

// engineSwitcher is sw, or for a dry run the view of it that never records
// the live credential's lineage nor harvests it.
func engineSwitcher(sw *core.Switcher, dryRun bool) *core.Switcher {
	if !dryRun {
		return sw
	}
	return &core.Switcher{Store: sw.Store.WithoutLineageWrites()}
}

var newAutoEngine = func(sw *core.Switcher, s settings.AutoSwitchSettings, onEvent func(autoswitch.Event), dryRun bool, oc oauth.Client) *autoswitch.Engine {
	return autoswitch.NewEngine(newTickAdapter(engineSwitcher(sw, dryRun)), s, onEvent, dryRun,
		autoswitch.WithOAuthClient(oc),
		autoswitch.WithLogger(sw.Log),
		autoswitch.WithClock(sw.Clk),
		autoswitch.WithStatePath(sw.StatePath()),
		autoswitch.WithEnabled(func() bool { return autoSwitchOn(sw.BackupDir()) }),
	)
}
