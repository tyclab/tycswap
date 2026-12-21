//go:build linux

package cli

import (
	"github.com/tyclab/tycswap/internal/ccversion"
	"github.com/tyclab/tycswap/internal/switching"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/trayview"
	"github.com/tyclab/tycswap/internal/web"
)

type localShellActions struct {
	AddCurrent            func() (web.AddLoginResult, error)
	ApproveAPIKey         func(num string)
	RestartNotice         func() string
	EndpointSessionNotice func() string
	RunClaudeCode         func(c ccversion.Command, in *ccversion.Installed) (string, error)
	CheckClaudeCode       func() ccversion.Status
}

type localShell struct {
	claude           ccversion.Status
	claudeKnown      bool
	claudeAnnounced  string
	claudeLocal      *ccversion.Installed
	claudeLocalKnown bool
}

func (a *appShell) addCurrentRow(st trayview.State) (tray.Item, bool) {
	if a.act.AddCurrent == nil {
		return tray.Item{}, false
	}
	return addCurrentItem(st), true
}

func addCurrentItem(st trayview.State) tray.Item {
	it := tray.Item{ID: "add-current", Title: "Add current login"}
	switch cur := st.CurrentLogin; {
	case cur != nil && !cur.Saved:
		it.Sub = cur.Email + " · not stored yet"
	case cur == nil && len(st.Accounts) == 0:
		it.Sub = "No current Claude login"
	default:
		it.Sub = "Save the current Claude login"
	}
	return it
}

func (a *appShell) addCurrentClick() {
	res, err := a.act.AddCurrent()
	if err != nil {
		a.notify("Login not added", capitalizeFirst(err.Error()))
		return
	}
	a.dashboardChanged()
	num, email := res.Number, res.Email
	if res.Refreshed {
		a.notify("Account #"+num+" refreshed", email)
		return
	}
	a.notify("Added account #"+num, email)
}

func (a *appShell) approveAPIKeySwitch(num string) {
	if a.act.ApproveAPIKey != nil {
		a.act.ApproveAPIKey(num)
	}
}

func (a *appShell) askClaudeSwitch(num string) (approve, ok bool) {
	apiKey, base := a.apiKeyAccount(num)
	if !apiKey {
		return false, true
	}
	if a.act.ApproveAPIKey == nil || a.act.Ask == nil {
		a.refuseAPIKeySwitch(num)
		return false, false
	}
	detail := "This account authenticates with a token instead of a subscription login, and its usage is billed per token. "
	if base != "" {
		detail += switching.EndpointNotice(base) + " " + a.endpointSessionNotice()
	} else {
		detail += a.act.RestartNotice()
	}
	yes, err := a.act.Ask("Switch to API-key account #"+num+"?", detail, "Switch", "Cancel")
	if err != nil || !yes {
		return false, false
	}
	return true, true
}

func claudeSwitchFollowup(apiKey bool, base string) string {
	switch {
	case base != "":
		return switching.EndpointAppliedNote(endpointHost(base))
	case apiKey:
		return switching.APIKeyRestartNote
	default:
		return trayview.FileFollowupNote
	}
}

func (a *appShell) endpointSessionNotice() string {
	if a.act.EndpointSessionNotice == nil {
		return switching.EndpointSessionNotice(0)
	}
	return a.act.EndpointSessionNotice()
}

func (a *appShell) claudeCodeOutcome(found, current, notes *[]string, failed *[]unchecked) {
	a.mu.Lock()
	cc, ccKnown := a.claude, a.claudeKnown
	a.mu.Unlock()
	if !ccKnown {
		return
	}
	switch cc.State() {
	case ccversion.UpdateAvailable:
		*found = append(*found, "Claude Code "+cc.Latest)
	case ccversion.UpToDate:
		if cc.Err == nil {
			*current = append(*current, "Claude Code "+cc.Installed.Version)
		}
	case ccversion.Missing:
		*notes = append(*notes, "Claude Code is not installed on this machine.")
	}
	if err := claudeCodeCheckErr(cc); err != nil {
		*failed = append(*failed, unchecked{"Claude Code", err.Error()})
	}
}
