//go:build linux

package cli

import (
	"context"
	"io"
	"os"
	"time"

	agyauth "github.com/tyclab/tycswap/internal/agy/authfile"
	agyauto "github.com/tyclab/tycswap/internal/agy/autoswitch"
	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/settings"
)

var (
	agyIsPresent = providers.AgyIsPresent

	// agyHomePresent checks ~/.gemini/antigravity-cli on disk without probing the OS keyring.
	agyHomePresent = func() bool {
		_, err := os.Stat(agyauth.Home())
		return err == nil
	}

	newQuietAgySwitcher = func() *agyswitcher.Switcher {
		return agyswitcher.New(agyswitcher.Options{Stdout: io.Discard})
	}
)

func newAgyAutoEngine(merged settings.AutoSwitchSettings, s ioStreams) *agyauto.AutoSwitcher {
	return newAgyAutoEngineFor(newAgySwitcher(s), merged)
}

var newAgyAutoEngineFor = func(sw *agyswitcher.Switcher, merged settings.AutoSwitchSettings) (eng *agyauto.AutoSwitcher) {
	if sw == nil || !merged.AgyEnabled {
		return nil
	}
	defer func() {
		if recover() != nil {
			eng = nil
		}
	}()
	if !agyIsPresent() {
		return nil
	}
	return agyauto.New(sw, agyThreshold(merged), merged.HysteresisPct)
}

func agyThreshold(merged settings.AutoSwitchSettings) float64 {
	if merged.AgyThreshold != 0 {
		return merged.AgyThreshold
	}
	return merged.SevenDayThreshold
}

// agyAutoTick runs one Agy tick only while auto-switch is on, or for a dry run, as autoSideRound does for Codex.
func agyAutoTick(ctx context.Context, eng *agyauto.AutoSwitcher, root string, dryRun bool) (agyauto.Tick, bool) {
	if eng == nil || !(dryRun || autoSwitchOn(root)) {
		return agyauto.Tick{}, false
	}
	return eng.Tick(ctx, dryRun), true
}

func agyTickShown(tick agyauto.Tick, dryRun bool) bool {
	return dryRun || tick.Outcome == agyauto.OutcomeSwitched || tick.Outcome == agyauto.OutcomeError
}

func agyTickFields(tick agyauto.Tick) map[string]any {
	var switchedTo any
	if tick.SwitchedTo != "" {
		switchedTo = tick.SwitchedTo
	}
	pids := tick.RunningPIDs
	if pids == nil {
		pids = []int{}
	}
	return map[string]any{
		"outcome":     tick.Outcome,
		"detail":      tick.Detail,
		"switchedTo":  switchedTo,
		"runningPids": pids,
	}
}

func emitAgyTick(out io.Writer, tick agyauto.Tick, jsonMode bool) {
	now := time.Now()
	if jsonMode {
		line := agyTickFields(tick)
		line["schemaVersion"] = jsonout.SchemaVersion
		line["event"] = "agy"
		line["ts"] = now.UTC().Format("2006-01-02T15:04:05Z")
		writeJSONCompact(out, line)
		return
	}
	line := tick.Human()
	switch tick.Outcome {
	case agyauto.OutcomeSwitched:
		line = printer.Accent(line)
	case agyauto.OutcomeError:
		line = printer.Yellowed(line)
	default:
		line = printer.Dimmed(line)
	}
	_, _ = io.WriteString(out, now.Format("15:04:05")+"  "+line+"\n")
}
