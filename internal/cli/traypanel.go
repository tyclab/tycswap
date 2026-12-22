package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/tray"
	"github.com/tyclab/tycswap/internal/trayview"
)

// panelRefresh is how old a countdown on an open panel can get: without a
// newer state the panel is laid out again after it.
const panelRefresh = time.Minute

// panel is the Windows tray's daily view.
func (a *appShell) panel(st trayview.State) tray.Panel { return a.panelAt(st, time.Now()) }

// panelAt lays the panel out as of now; clock texts are in now's zone.
func (a *appShell) panelAt(st trayview.State, now time.Time) tray.Panel {
	p := tray.Panel{Title: brandName(), Empty: "No accounts yet. Add one in the dashboard."}
	if st.Auto == nil && len(st.Accounts) == 0 {
		p.Empty = "No data yet"
	}
	p.MythosSummary = trayview.MythosLoginLine(st.Mythos)
	a.mu.Lock()
	p.Note, p.Alert = a.note, a.noteAlert
	a.mu.Unlock()
	down, why := a.offline()
	if down {
		p.Offline, p.Note, p.Alert = true, capitalizeFirst(why), true
	}
	p.Columns = []tray.Column{{ID: "account", Label: "Account"}, {ID: "fiveHour", Label: "5-hour"}, {ID: "sevenDay", Label: "Weekly"}}
	for _, name := range panelModels(st) {
		p.Columns = append(p.Columns, tray.Column{ID: "model:" + name, Label: name})
	}
	bars := barsOf(st)
	claude, codex, agy := trayAccountOrder(st, now)
	for _, row := range append(append(claude, codex...), agy...) {
		r := tray.PanelRow{ID: rowKey(row), Name: "#" + rowNumber(row) + " " + rowName(row),
			Active: boolOf(row["isActive"]), Disabled: !boolOf(row["switchable"]) || switchRefused(row),
			Fable: fableLive(row), MythosLogin: trayMythosLogin(row)}
		switch rowProvider(row) {
		case trayview.ProviderCodex:
			r.Name = "Codex " + r.Name
		case trayview.ProviderAgy:
			r.Name = "Agy " + r.Name
		}
		r.Plan, _ = row["plan"].(string)
		if boolOf(row["disabled"]) {
			r.Tag = "not rotated"
			if rowProvider(row) == trayview.ProviderClaude {
				r.Disabled = true
				r.Tag = "disabled"
			}
		}
		if rowProvider(row) == trayview.ProviderClaude && boolOf(row["noStart"]) {
			if r.Tag != "" {
				r.Tag += " · "
			}
			r.Tag += "no start"
		}
		if rowProvider(row) == trayview.ProviderClaude && boolOf(row["fableCapable"]) {
			if r.Tag != "" {
				r.Tag += " · "
			}
			r.Tag += "runs Fable"
		}
		if rowProvider(row) == trayview.ProviderClaude && boolOf(row["mythos"]) && r.MythosLogin == "" {
			if r.Tag != "" {
				r.Tag += " · "
			}
			r.Tag += "Mythos"
		}
		for _, tag := range []string{cvpTag(row), shareTag(row)} {
			if tag == "" {
				continue
			}
			if r.Tag != "" {
				r.Tag += " · "
			}
			r.Tag += tag
		}
		if note := failureNote(row, now); note != "" {
			if r.Tag != "" {
				r.Tag += " · "
			}
			r.Tag += note
		}
		r.Warning = panelWarning(row)
		if reason, _ := row["ownershipBlockReason"].(string); reason != "" {
			r.Disabled = true
			r.Warning = reason
		}
		windows := panelWindows(row)
		for _, column := range p.Columns[1:] {
			bar := bars.model
			switch {
			case rowProvider(row) == "codex" && st.Auto != nil && st.Auto.Codex != nil:
				// The Codex engine has one bar for every window.
				bar = st.Auto.Codex.Threshold
				if bar <= 0 {
					bar = bars.sevenDay
				}
			case rowProvider(row) == trayview.ProviderAgy && st.Auto != nil && st.Auto.Agy != nil:
				bar = st.Auto.Agy.Threshold
				if bar <= 0 {
					bar = bars.sevenDay
				}
			case column.ID == "fiveHour":
				bar = bars.fiveHour
			case column.ID == "sevenDay":
				bar = bars.sevenDay
			}
			cell := panelLimit(windows[column.ID], column.ID == "fiveHour", bar, now)
			if column.ID == "model:Fable" && !panelRunsFable(row) {
				cell = tray.PanelCell{Absent: true}
			}
			r.Cells = append(r.Cells, cell)
		}
		p.Rows = append(p.Rows, r)
	}
	p.Actions = append(p.Actions, tray.Item{ID: "quit", Title: "Quit"},
		tray.Item{ID: "updates-open", Title: "Check for updates…", Disabled: down || a.act.CheckUpdates == nil || a.act.OpenDashboard == nil})
	for _, action := range a.updatesSection() {
		switch action.ID {
		case "install-update":
			action.Title = "Update " + brandName()
		case "claude-code":
			action.Title = "Update Claude"
		default:
			continue
		}
		action.Sub = ""
		p.Actions = append(p.Actions, action)
	}
	p.Actions = append(p.Actions, sessionsShortcut(down))
	if a.act.AccountSetup != nil && slices.ContainsFunc(claude, rowNeedsSignIn) {
		// The rows name each login to sign in; one action walks them all.
		p.Actions = append(p.Actions, tray.Item{ID: "login", Title: "Sign in…", Sub: trayview.LoginRemedy(nil)})
	}
	p.Actions = append(p.Actions, tray.Item{ID: "auto", Title: "Auto-switch", Kind: tray.KindToggle, Checked: a.autoRunning(), ShownState: true,
		Disabled: down || a.act.AutoStart == nil || a.act.AutoStop == nil})
	if a.act.Autostart != nil {
		on, err := a.act.Autostart()
		// Start at login acts on this machine, so it works without the engine.
		p.Actions = append(p.Actions, tray.Item{ID: "autostart", Title: "Start at login", Kind: tray.KindToggle, Checked: on && err == nil, Disabled: err != nil})
	}
	p.Actions = append(p.Actions, tray.Item{ID: "open", Title: "Open dashboard"})
	return p
}

// panelWarning is a failed reading in the dashboard's words; an API-key
// account reports no usage by design and gets none. A row that shows no
// reading names its failed newest attempt; one that does gets failureNote.
func panelWarning(row map[string]any) string {
	status, _ := row["usageStatus"].(string)
	refresh, _ := row["usageRefresh"].(map[string]any)
	failure, _ := refresh["error"].(string)
	switch status {
	case "", "ok", "api_key":
		return ""
	case "token_expired":
		return "token expired"
	case "relogin_required":
		return "re-login needed"
	case "unavailable":
		if failure != "" {
			return "usage unavailable · " + failure
		}
		return "usage unavailable"
	}
	return strings.ReplaceAll(status, "_", " ")
}

// failureNote is the age of the reading a row still shows and its failed
// newest usage attempt ("2m ago · http-429"), the text that goes with the
// row's figures; "" without a failure or a reading.
func failureNote(row map[string]any, now time.Time) string {
	refresh, _ := row["usageRefresh"].(map[string]any)
	failure, _ := refresh["error"].(string)
	fetched, err := time.Parse(time.RFC3339, fmt.Sprint(row["usageFetchedAt"]))
	if failure == "" || row["usage"] == nil || err != nil {
		return ""
	}
	return printer.FormatAgeAt(fetched, now) + " · " + failure
}

// panelRunsFable is false only where a row's Fable answer is no: not
// fableCapable, and fableBy names what decided. An unknown answer and another
// provider's row, which has none, show what the account reports.
func panelRunsFable(row map[string]any) bool {
	by, _ := row["fableBy"].(string)
	return boolOf(row["fableCapable"]) || by == "" || by == trayview.FableUnknown
}

// fableLive reports whether a row's Fable login is the Fable store's live one.
func fableLive(row map[string]any) bool {
	login, _ := row["fableLogin"].(map[string]any)
	return boolOf(login["live"])
}

// panelLimit is one window's cell: a dash when it is not reported, else its
// share, a bar in the limit colour at or over bar, and its own reset. The
// share is judged as it is shown, so "97%" is never drawn below a 97 bar.
func panelLimit(w map[string]any, fiveHour bool, bar float64, now time.Time) tray.PanelCell {
	pct, ok := pctOf(w["pct"])
	if w == nil || !ok {
		return tray.PanelCell{Absent: true}
	}
	reset, _ := w["resetsAt"].(string)
	shown := float64(int(pct + 0.5))
	return tray.PanelCell{Share: fmtPctShort(pct), Pct: min(100, max(0, pct)), Limit: shown >= bar, Reset: panelResetLine(reset, fiveHour, now)}
}

func panelModels(st trayview.State) []string {
	found := map[string]bool{}
	for _, row := range st.Accounts {
		for key := range panelWindows(row) {
			if strings.HasPrefix(key, "model:") {
				found[strings.TrimPrefix(key, "model:")] = true
			}
		}
	}
	var out []string
	for name := range found {
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i] == "Fable" || out[j] == "Fable" {
			return out[i] == "Fable"
		}
		return out[i] < out[j]
	})
	return out
}

func panelWindows(row map[string]any) map[string]map[string]any {
	usage, _ := row["usage"].(map[string]any)
	out := map[string]map[string]any{}
	for _, key := range []string{"fiveHour", "sevenDay"} {
		if w, _ := usage[key].(map[string]any); w != nil {
			out[key] = w
		}
	}
	add := func(w map[string]any) {
		if w == nil {
			return
		}
		name := scopedName(w)
		for _, base := range []string{"Fable", "Opus", "Sonnet", "Haiku"} {
			if strings.EqualFold(name, base) || strings.HasPrefix(strings.ToLower(name), strings.ToLower(base)+" ") {
				name = base
				break
			}
		}
		key := "model:" + name
		if previous := out[key]; previous != nil {
			old, oldOK := pctOf(previous["pct"])
			value, valid := pctOf(w["pct"])
			if oldOK && (!valid || old >= value) {
				return
			}
		}
		out[key] = w
	}
	switch scoped := usage["scoped"].(type) {
	case []any:
		for _, v := range scoped {
			w, _ := v.(map[string]any)
			add(w)
		}
	case []map[string]any:
		for _, w := range scoped {
			add(w)
		}
	}
	return out
}

// panelResetLine is a limit's own reset, small under its bar: the clock time
// and the time left, "Sat 10:00 · 2d 22h". "" when the reset is unknown or
// past, which includes a window that has not started.
func panelResetLine(value string, fiveHour bool, now time.Time) string {
	left := panelCountdown(value, now)
	if left == "" {
		return ""
	}
	stamp, _ := time.Parse(time.RFC3339, value)
	return panelClock(stamp.In(now.Location()), fiveHour, now) + " · " + left
}

// panelClock is the 5-hour window's time of day; any other window's names
// the day, "Today 15:04" or "Mon 15:04", and past six days the date alone,
// where a weekday would name this week's.
func panelClock(at time.Time, fiveHour bool, now time.Time) string {
	if fiveHour {
		return at.Format("15:04")
	}
	day := func(t time.Time) time.Time { y, m, d := t.Date(); return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	switch days := int(day(at).Sub(day(now)).Hours() / 24); {
	case days == 0:
		return "Today " + at.Format("15:04")
	case days <= 6:
		return at.Format("Mon 15:04")
	}
	return at.Format("Mon 2 Jan")
}

// panelCountdown is the short time to a reset ("8m", "5h 2m", "5d 5h"); ""
// when it is unknown or due.
func panelCountdown(value string, now time.Time) string {
	stamp, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return ""
	}
	d := stamp.Sub(now)
	switch {
	case d <= 0:
		return ""
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(1, int(d.Minutes())))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}

// panelAction runs a command from the panel, the one kind it sends; its
// outcome reaches the panel as the note.
func (a *appShell) panelAction(action tray.PanelAction) {
	if action.Kind == "command" {
		a.click(action.Key)
	}
}

// setNote is the panel's line under the list: the last action's result.
func (a *appShell) setNote(text string, alert bool) {
	a.mu.Lock()
	a.note, a.noteAlert = text, alert
	a.mu.Unlock()
}

// armPanelRefresh lays the panel out again once its countdowns are a
// refresh old, unless a newer state comes first. Only a tray with a panel
// shows countdowns.
func (a *appShell) armPanelRefresh() {
	if _, ok := a.tray.(tray.PanelTray); !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.refresh != nil {
		a.refresh.Stop()
	}
	every := a.panelRefresh
	if every <= 0 {
		every = panelRefresh
	}
	a.refresh = time.AfterFunc(every, a.repaint)
}

// cvpTag is a Claude row's CVP grant as the tray names it, "CVP: <tier>";
// "" without a grant.
func cvpTag(row map[string]any) string {
	check, _ := row["cvp"].(map[string]any)
	if rowProvider(row) != trayview.ProviderClaude || check == nil || check["status"] != trayview.Granted {
		return ""
	}
	tier, _ := check["tier"].(string)
	return termsafe.Strip("CVP: " + tier)
}

// shareTag is trayview.OverShareMarker for a Claude row over its Opus share,
// else "".
func shareTag(row map[string]any) string {
	share, _ := row["opusShare"].(map[string]any)
	if over, _ := share["over"].(bool); rowProvider(row) != trayview.ProviderClaude || !over {
		return ""
	}
	return trayview.OverShareMarker
}

// shareFlag is what a Claude row's menu line says of its Opus share: the
// marker over it, what it keeps within it, "" without one.
func shareFlag(row map[string]any) string {
	share, _ := row["opusShare"].(map[string]any)
	reserve, ok := share["reserve"].(float64)
	if tag := shareTag(row); tag != "" || !ok || rowProvider(row) != trayview.ProviderClaude {
		return tag
	}
	return fmt.Sprintf("keeps %.0f%% for Fable", reserve)
}

// rowLogins is a Claude row's three logins as the state carries them; ok is
// false for a row without them.
func rowLogins(row map[string]any) (trayview.AccountLogins, bool) {
	raw, _ := row["logins"].(map[string]any)
	if rowProvider(row) != trayview.ProviderClaude || raw == nil {
		return trayview.AccountLogins{}, false
	}
	read := func(lineage string) trayview.LoginState {
		entry, _ := raw[lineage].(map[string]any)
		status, _ := entry["status"].(string)
		return trayview.LoginState{Lineage: lineage, Status: status, Needed: boolOf(entry["needed"])}
	}
	return trayview.AccountLogins{Default: read(trayview.LineageDefault), Fable: read(trayview.LineageFable), Mythos: read(trayview.LineageMythos)}, true
}

// defaultLoginIs reads the state's word on a Claude row's default login:
// "rejected" or "ended".
func defaultLoginIs(row map[string]any, what string) bool {
	logins, _ := row["logins"].(map[string]any)
	login, _ := logins[trayview.LineageDefault].(map[string]any)
	return boolOf(login[what])
}

// switchRefused: the switch to the row's account is refused, for its default
// login is rejected or past its end date.
func switchRefused(row map[string]any) bool {
	return defaultLoginIs(row, "rejected") || defaultLoginIs(row, "ended")
}

// rowNeedsSignIn: a login of the row needs a sign-in.
func rowNeedsSignIn(row map[string]any) bool {
	logins, ok := rowLogins(row)
	return ok && len(logins.Needed()) > 0
}

func trayMythosLogin(row map[string]any) string {
	login, _ := row["mythosLogin"].(map[string]any)
	if rowProvider(row) != trayview.ProviderClaude || login == nil {
		return ""
	}
	status, _ := login["status"].(string)
	if logins, ok := rowLogins(row); ok && !logins.Mythos.Shown() && status != "unavailable" {
		return ""
	}
	live, _ := login["live"].(bool)
	return (&trayview.MythosLogin{Status: status, Live: live}).Label()
}

func sessionsShortcut(offline bool) tray.Item {
	return tray.Item{ID: "sessions-open", Title: "Sessions…", Disabled: offline}
}
