//go:build linux

package cli

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/web"
)

// menuMythosReady is every enabled Claude OAuth account that runs Mythos and
// has a ready Mythos login; forSwitch keeps those that can be selected, else
// those a start may come up on, which an ended login is not.
func menuMythosReady(accounts []reporting.AccountSnapshot, forSwitch bool) []reporting.AccountSnapshot {
	var ready []reporting.AccountSnapshot
	for _, a := range accounts {
		if a.ProviderName() != reporting.ProviderClaude || a.Disabled || !a.Mythos || a.Kind != "oauth" || a.MythosLogin == nil || a.MythosLogin.Status != reporting.FableLoginOK {
			continue
		}
		if forSwitch && a.MythosLogin.Selectable || !forSwitch && (a.Logins == nil || a.Logins.Mythos.Status != reporting.LoginSignInAgain) {
			ready = append(ready, a)
		}
	}
	return ready
}

func menuMythosAccount(s ioStreams, forSwitch bool) (reporting.AccountSnapshot, int) {
	accounts, err := menuAccounts(s)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return reporting.AccountSnapshot{}, 1
	}
	ready := menuMythosReady(accounts, forSwitch)
	if len(ready) == 0 {
		fmt.Fprintln(s.err, "No eligible independent Mythos login is available for this action.")
		return reporting.AccountSnapshot{}, 1
	}
	title := "Start Mythos as which account?"
	if forSwitch {
		title = "Use which Mythos login?"
	}
	return pickAccountRows(s, title, ready)
}

func sessionLoginLabel(login, number string) string {
	if login == "" || login == "unknown" {
		return login
	}
	if number == "" || number == "unknown" {
		return login + " · unknown"
	}
	return login + " · #" + number
}

func menuMoveSession(s ioStreams, wanted string) (string, []string, bool) {
	sw, err := constructSwitcher(false, s.err)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return "", nil, false
	}
	profileDir := sw.DefaultProfileDir()
	sessions, err := procdetect.ListSessionsErr(profileDir)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return "", nil, false
	}
	var labels, ids []string
	var destinations [][]string
	storeFor := reporting.SessionProcessStores(sw.BackupDir())
	for _, session := range sessions {
		id := session.SessionID
		if !sessionUUID.MatchString(id) || slices.Contains(ids, id) {
			continue
		}
		if _, displaced, _ := storeFor(id, session.PID); displaced {
			continue
		}
		options, err := sessionMoveChoices(sw, id)
		if err != nil {
			if cerr.TypeName(err) != string(cerr.KindAccountNotFound) {
				fmt.Fprintf(s.err, "%s: %v\n", id, err)
			}
		}
		if len(options) == 0 || (wanted != "" && !slices.Contains(options, wanted)) {
			continue
		}
		shortID := id[:8]
		label := "session " + shortID
		if title := termsafe.Strip(web.DefaultSessionTitle(profileDir, session.CWD, id)); title != "" {
			label = title + "  " + shortID
		}
		if owner := sessionLoginLabel(sessionLogin(sw, id)); owner != "" {
			label += "  " + owner
		}
		if session.CWD != "" {
			label += "  " + filepath.Clean(session.CWD)
		}
		labels = append(labels, termsafe.Strip(label))
		ids = append(ids, id)
		destinations = append(destinations, options)
	}
	if len(labels) == 0 {
		fmt.Fprintln(s.err, "No running linked session is available for this move.")
		return "", nil, false
	}
	i, ok := menuChoose(s, "Move which session?", labels)
	if !ok {
		return "", nil, false
	}
	return ids[i], destinations[i], true
}

// menuSessionPicker asks for a running linked session; tests replace it.
var menuSessionPicker = menuMoveSession

func menuSessionDestination(s ioStreams) {
	id, options, ok := menuSessionPicker(s, "")
	if !ok {
		return
	}
	labels := make([]string, len(options))
	for i, target := range options {
		switch target {
		case "mythos":
			labels[i] = "Move to Mythos login"
		case "fable":
			labels[i] = "Move to Fable store"
		case "default":
			labels[i] = "Move to default login"
		}
	}
	i, ok := menuChoose(s, "Move session "+id[:min(8, len(id))]+" where?", labels)
	if ok {
		words := map[string]string{"mythos": "the Mythos login", "fable": "the Fable store", "default": "the default login"}
		menuDo(s, "Move the session to "+words[options[i]]+"?", []string{"Session " + id}, "use", options[i], "--session", id)
	}
}
