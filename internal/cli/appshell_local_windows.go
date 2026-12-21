//go:build windows

package cli

import (
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/trayview"
)

type localShellActions struct{}

type localShell struct{}

func (a *appShell) addCurrentRow(trayview.State) (tray.Item, bool) { return tray.Item{}, false }
func (a *appShell) addCurrentClick()                               {}
func (a *appShell) approveAPIKeySwitch(string)                     {}

func (a *appShell) askClaudeSwitch(num string) (approve, ok bool) {
	apiKey, _ := a.apiKeyAccount(num)
	if !apiKey {
		return false, true
	}
	a.refuseAPIKeySwitch(num)
	return false, false
}

func claudeSwitchFollowup(bool, string) string                          { return trayview.FileFollowupNote }
func (a *appShell) claudeCodeOutcome(_, _, _ *[]string, _ *[]unchecked) {}
func (a *appShell) claudeCodeLine() string                              { return "" }
func (a *appShell) claudeCodeItem() (tray.Item, bool)                   { return tray.Item{}, false }
func (a *appShell) claudeCodeUpdate() bool                              { return false }
func (a *appShell) claudeCodeUpdateLocked() bool                        { return false }
func (a *appShell) claudeCodeClick() (string, bool, bool)               { return "", false, false }
func (a *appShell) checkClaudeCode(bool)                                {}
