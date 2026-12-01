// dispatch.go — the main-parser dispatch path (spec 08§5).
//
// Implements spec 08§5 (dispatch table, model resolution, --upgrade-before-
// construction, menubar handling), 08§6 (passive update notice), and the
// centralized single-JSON-document serialization (DESIGN §3.2). Commands
// return (payload, err); this layer performs the one json.MarshalIndent to
// stdout after a clean dispatch. Human output is written by the switcher
// methods themselves (to os.Stdout, matching Python).
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/transfer"
	"github.com/tyclab/tycswap/internal/update"
	"github.com/tyclab/tycswap/internal/version"
)

// exePath is the running binary's path with symbolic links resolved (the
// upgrade plan's input, the file an update replaces); overridable in tests.
// Any error yields "".
var exePath = func() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// dispatchMain runs the main-parser path after a clean parse + cross-flag
// validation (spec 08§5). It returns the process exit code.
func dispatchMain(prog string, p *parsed, s ioStreams) int {
	// --upgrade runs first, before the switcher is constructed, so upgrading
	// the tool never touches config/keychain (spec 08§5).
	if p.upgrade {
		up := update.Upgrader{Stdout: s.out, Stderr: s.err, Version: version.Version}
		return up.SelfUpgrade(exePath(), platform.Detect())
	}

	sw, err := constructSwitcher(p.debug, s.err)
	if err != nil {
		return renderDomainError(err, p.json, s.out, s.err)
	}

	if code, blocked := guardRoot(s.err); blocked {
		return code
	}

	// --tui / --watch / --menubar exit directly (no JSON payload, no update
	// notice) — checked before the payload dispatch, matching sys.exit(...).
	switch {
	case p.tui:
		return runTUIOrNotice(sw, "", s.err)
	case p.watch:
		return runTUIOrNotice(sw, "watch", s.err)
	case p.menubar:
		return dispatchMenubar(s.err)
	}

	var payload any
	derr := runMainAction(p, sw, &payload, s.out)
	if derr != nil {
		return renderDomainError(derr, p.json, s.out, s.err)
	}

	if p.json && payload != nil {
		writeJSONIndent(s.out, payload)
	}

	maybeUpdateNotice(p, sw.BackupDir(), sw.Platform(), s.err)
	return 0
}

// runMainAction invokes the selected switcher action, capturing the JSON
// payload (spec 08§5 dispatch table). Human output is written by the method.
func runMainAction(p *parsed, sw *core.Switcher, payload *any, out io.Writer) error {
	switch {
	case p.addAccount:
		added, err := lifecycle.SaveLogin(sw.Store, lifecycle.LiveLogin, p.slot, false, p.alias)
		if err == nil && added.StartLoginHint != "" {
			fmt.Fprintln(out, added.StartLoginHint)
		}
		if err == nil {
			cvpAfterAdd(sw, added.Number, humanOnly(out, p.json))
		}
		return err
	case p.addToken != nil:
		return sw.AddAccountFromTokenWithBaseURL(*p.addToken, derefStr(p.baseURL), p.email, intToStrPtr(p.slot), false)
	case p.removeAccount != nil:
		return sw.RemoveAccount(*p.removeAccount, false)
	case p.disableAccount != nil || p.enableAccount != nil:
		id, disabled := derefStr(p.enableAccount), p.disableAccount != nil
		if disabled {
			id = *p.disableAccount
		}
		if err := sw.SetAccountDisabled(id, disabled); err != nil {
			return err
		}
		sw.Log.Action(enabledWord(disabled)+" account "+id, cliActor())
		if !disabled {
			// An enabled account's catalog is read at once, as after add (DESIGN A138).
			if data, err := sw.ReadSequence(); err == nil {
				if num, _, _, err := sw.ResolveAccountFrom(data, id); err == nil {
					cvpAfterAdd(sw, num, humanOnly(out, p.json))
				}
			}
		}
		return nil
	case p.list:
		out, err := sw.ListAccounts(p.tokenStatus, p.json, nil)
		if out != nil {
			*payload = out
		}
		return err
	case p.store != nil && *p.store == "mythos":
		res, err := switchMythos(sw, *p.switchTo)
		if err == nil {
			if p.json {
				*payload = res
			} else {
				fmt.Fprintln(os.Stdout, res["message"])
			}
		}
		return err
	case p.store != nil && *p.store == "fable":
		return dispatchFableSwitch(p, sw, payload)
	case p.switchFlag:
		return dispatchSwitch(p, sw, payload)
	case p.switchTo != nil:
		// Moving onto an API-key account changes how Claude Code
		// authenticates, which a running session does not pick up (DESIGN
		// A33). The engine never does it; a person may, once they said so.
		if err := confirmSwitchToAPIKey(os.Stdout, *p.switchTo, sw, p.json, p.yes, p.force); err != nil {
			return err
		}
		before := markOf(sw)
		sp, err := sw.SwitchToForce(*p.switchTo, p.json, p.force)
		if sp != nil {
			*payload = sp
		}
		if err == nil {
			logSwitchSince(sw, before, cliActor())
		}
		return err
	case p.status:
		out, err := sw.Status(p.json)
		if out != nil {
			*payload = out
		}
		return err
	case p.purge:
		// Deleting every account under a running dashboard would leave the
		// tray showing state that no longer exists (A38).
		if appIsRunning() {
			return cerr.Validation("%s app is running; quit it from the menu bar / tray before purging", brandName())
		}
		return sw.Purge()
	case p.export != nil:
		return transfer.Export(transferAdapter{sw}, *p.export, derefStr(p.account), p.full)
	case p.importPath != nil:
		return transfer.Import(transferAdapter{sw}, *p.importPath, p.force)
	}
	return nil
}

// dispatchSwitch handles the bare --switch call (spec 08§5).
func dispatchSwitch(p *parsed, sw *core.Switcher, payload *any) error {
	before := markOf(sw)
	sp, err := sw.Switch(p.strategy, p.json)
	if err == nil {
		logSwitchSince(sw, before, cliActor())
	}
	if sp != nil {
		*payload = sp
	}
	return err
}

// runTUIOrNotice hands off to internal/tui through the RunTUI indirection, or
// prints a build-time notice when the TUI is not wired in (task mandate).
func runTUIOrNotice(sw *core.Switcher, start string, stderr io.Writer) int {
	if RunTUI == nil {
		io.WriteString(stderr, "TUI not wired in this build\n")
		return 1
	}
	return RunTUI(sw, start)
}

// dispatchMenubar reproduces the menubar surface (DESIGN Deviation 5): the
// Python menu bar is not ported, and the menu-bar / tray app is `app`
// (A35), so both messages point there; both exit 1.
func dispatchMenubar(stderr io.Writer) int {
	if platform.Detect() != platform.MacOS {
		errorTo(stderr, "The menu bar is only available on macOS; the tray app is `"+brandName()+" app`.")
		return 1
	}
	errorTo(stderr, "Menu bar mode is `"+brandName()+" app` in this build.")
	return 1
}

// maybeUpdateNotice runs the passive update check and prints the muted notice on
// stderr (spec 08§6). Skipped after purge/upgrade and in JSON mode.
func maybeUpdateNotice(p *parsed, backupDir string, plat platform.Platform, stderr io.Writer) {
	if p.purge || p.upgrade || p.json {
		return
	}
	checker := update.Checker{CacheDir: filepath.Join(backupDir, "cache")}
	msg := checker.CheckForUpdate(exePath(), version.Version, plat)
	if msg != "" {
		io.WriteString(stderr, "\n"+printer.Muted(msg)+"\n")
	}
}

// intToStrPtr converts an optional int flag (--slot) to the *string shape
// core.AddAccountFromToken expects (nil stays nil).
func intToStrPtr(n *int) *string {
	if n == nil {
		return nil
	}
	s := strconv.Itoa(*n)
	return &s
}

// derefStr dereferences an optional string flag, "" when unset.
func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
