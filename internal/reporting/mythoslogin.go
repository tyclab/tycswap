//go:build linux

package reporting

import (
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/trayview"
	"github.com/tyclab/tycswap/internal/usage"
)

type MythosLogin = trayview.MythosLogin

var MythosLoginLine = trayview.MythosLoginLine

type mythosView struct {
	logins map[string]*MythosLogin
	object map[string]any
}

func readMythosView(s *store.Store, data *store.SequenceData) mythosView {
	v := mythosView{logins: map[string]*MythosLogin{}}
	if s.IsFable() {
		return v
	}
	digest, selectionErr := store.SelectedMythosDigest(s.BackupDir())
	obj := map[string]any{
		"number": nil, "linkedSessions": nil, "countedWindows": nil,
		"atLimit": nil, "limitingWindows": nil, "resetsAt": nil,
	}
	if data == nil || data.Accounts == nil || data.Sequence == nil {
		if digest != "" || selectionErr != nil {
			obj["reason"] = "the Mythos account roster is unavailable"
			v.object = obj
		}
		return v
	}
	var active string
	readyCount := 0
	box := s.HasMythosLogins()
	health := s.LoginHealth(data, LineageMythos)
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		login, err := s.MythosLogin(data, num)
		if login.Dir == "" || !box && !login.Present && err == nil {
			// A box that never signed a Mythos login in names none.
			continue
		}
		l := &MythosLogin{Status: FableLoginOK, SignInEnds: login.SignInEnds}
		switch {
		case err != nil:
			l.Status = "unavailable"
			obj["reason"] = err.Error()
		case !login.Present:
			l.Status = LoginNone
		case health[num].Rejected():
			l.Status = FableSignInAgain
		default:
			l.Live = login.Ready && filepath.Base(login.Dir) == digest
			l.Selectable = login.Ready && !login.Ended && !l.Live && selectionErr == nil
			if l.Live || login.Ready && !login.Ended {
				readyCount++
			}
		}
		v.logins[num] = l
		if l.Live {
			active = num
			obj["number"] = n
		}
	}
	if len(v.logins) == 0 && digest == "" && selectionErr == nil {
		return v
	}
	v.object = obj
	if selectionErr != nil {
		obj["reason"] = selectionErr.Error()
		return v
	}
	if active == "" {
		return v
	}
	if readyCount == 1 && obj["reason"] == nil {
		v.logins[active].ChoiceNote = "The only ready Mythos login is already selected."
		obj["choiceNote"] = v.logins[active].ChoiceNote
	}
	_, email, org, err := s.ResolveAccountFrom(data, active)
	if err != nil {
		obj["reason"] = err.Error()
		return v
	}
	obj["email"] = email
	entry := s.Usage.Entries(map[string]usage.Identity{active: {Email: email, OrgUUID: org}})[active]
	value, _ := entry.DecisionValue().(map[string]any)
	now := s.Clk.Now()
	u := oauth.NewUsage(oauth.AsOf(value, now))
	models := oauth.FamilyWindows(u, "mythos")
	var names []string
	for _, w := range oauth.RelevantWindows(u, models) {
		names = append(names, w.Label)
	}
	obj["countedWindows"] = names
	if len(names) > 0 {
		limiting, reset := oauth.LimitingWindows(u, models)
		obj["atLimit"] = len(limiting) > 0
		obj["limitingWindows"] = append([]string{}, limiting...)
		if !reset.IsZero() {
			obj["resetsAt"] = reset.UTC().Format(time.RFC3339Nano)
			obj["resetClock"] = oauth.ResetClockString(reset, now)
		}
	}
	n, err := countLinksOnLogin(s.BackupDir(), store.MythosLoginDir(s.BackupDir(), email, org))
	if err != nil {
		obj["reason"] = err.Error()
	} else {
		obj["linkedSessions"] = n
	}
	return v
}

func countLinksOnLogin(root, target string) (int, error) {
	tokens, err := LinksOnLogin(root, target)
	return len(tokens), err
}

// SessionsOnLogin are the processes of the live launch links on a login, each
// with its session's id where a usable record names one.
func SessionsOnLogin(root, target string) ([]store.LoginClient, error) {
	tokens, err := LinksOnLogin(root, target)
	if err != nil || len(tokens) == 0 {
		return nil, err
	}
	ids := map[string]string{}
	links, _ := LinkedSessions(root) // without the records the processes stay unnamed
	for _, link := range links {
		ids[link.Token] = link.ID
	}
	clients := make([]store.LoginClient, 0, len(tokens))
	for _, token := range tokens {
		pid, _, _ := linkOwner(token)
		clients = append(clients, store.LoginClient{PID: pid, SessionID: ids[token]})
	}
	return clients, nil
}

// LinksOnLogin are the live launch links themselves on a login. A missing
// SessionStart binding or an older status-line writer cannot erase the login a
// process actually runs on.
func LinksOnLogin(root, target string) ([]string, error) {
	links, err := liveLinks(root)
	var tokens []string
	for _, link := range links {
		if link.target == target {
			tokens = append(tokens, link.token)
		}
	}
	return tokens, err
}

// LinkedProcesses are the processes with a live launch link of their own on
// the default profile, the Fable store or a Mythos login. Any other target, as
// the default profile by another path, does not say which login it is.
func LinkedProcesses(root, defaultProfile string) (map[int]bool, error) {
	links, err := liveLinks(root)
	pids := make(map[int]bool, len(links))
	for _, link := range links {
		if link.target == defaultProfile || link.target == paths.FableStoreDir(root) || filepath.Dir(link.target) == store.MythosLoginRoot(root) {
			pid, _, _ := linkOwner(link.token)
			pids[pid] = true
		}
	}
	return pids, err
}

type liveLink struct{ token, target string }

func liveLinks(root string) ([]liveLink, error) {
	dir, err := linksDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var links []liveLink
	for _, entry := range entries {
		pid, stamp, valid := linkOwner(entry.Name())
		if !valid || entry.Type()&os.ModeSymlink == 0 || !procdetect.RecordAlive(pid, stamp, "") {
			continue
		}
		dest, err := os.Readlink(filepath.Join(dir, entry.Name()))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		links = append(links, liveLink{entry.Name(), dest})
	}
	return links, nil
}
