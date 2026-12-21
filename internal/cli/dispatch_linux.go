//go:build linux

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

func dispatchMain(prog string, p *parsed, s ioStreams) int {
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

	switch {
	case p.tui:
		return runTUIOrNotice(sw, "", s.err)
	case p.watch:
		return runTUIOrNotice(sw, "watch", s.err)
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

func runMainAction(p *parsed, sw *core.Switcher, payload *any, out io.Writer) error {
	switch {
	case p.addAccount:
		added, err := lifecycle.SaveLogin(sw.Store, lifecycle.LiveLogin, p.slot, false, p.alias)
		if err == nil && added.NoStartHint != "" {
			fmt.Fprintln(out, added.NoStartHint)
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
		if err := setAccountDisabled(sw, id, disabled, cliActor()); err != nil {
			return err
		}
		sw.Log.Action(enabledWord(disabled)+" account "+id, cliActor())
		if !disabled {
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
		if appIsRunning() {
			return cerr.Validation("%s app is running; quit it from the tray before purging", brandName())
		}
		return sw.Purge()
	case p.export != nil:
		return transfer.Export(transferAdapter{sw}, *p.export, derefStr(p.account), p.full)
	case p.importPath != nil:
		return transfer.Import(transferAdapter{sw}, *p.importPath, p.force)
	}
	return nil
}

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

func runTUIOrNotice(sw *core.Switcher, start string, stderr io.Writer) int {
	if RunTUI == nil {
		io.WriteString(stderr, "TUI not wired in this build\n")
		return 1
	}
	return RunTUI(sw, start)
}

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

func intToStrPtr(n *int) *string {
	if n == nil {
		return nil
	}
	s := strconv.Itoa(*n)
	return &s
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
