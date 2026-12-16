// state.go — the GET /api/state document: accounts (jsonout usage + at-limit
// fields, exactly as `tycswap list --json` serialises them, optionally enriched
// with the token status), sessions, settings, auto-switch engine, strategies,
// server time, and the live login, the auth overrides, the updates and
// the page's view choices.
//
// Implements GET /api/state: one State document. Account
// rows are maps because the additive at-limit / freshness / tokenStatus keys
// are present only when set (schemaVersion-1 optional-key discipline,
// jsonout); every other section is a tagged struct so the shape is fixed at
// compile time. Optional façades that are nil serialise as null.
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/version"
)

// stateSchemaVersion is the dashboard state document's own schema version.
const stateSchemaVersion = 1

// State is the document GET /api/state returns and every SSE state event
// carries.
type State struct {
	Sequence      uint64           `json:"sequence"`
	SchemaVersion int              `json:"schemaVersion"`
	ServerTime    string           `json:"serverTime"`
	Version       string           `json:"version"`
	ActiveNumber  any              `json:"activeNumber"` // int, or nil when no managed account is active
	Accounts      []map[string]any `json:"accounts"`
	Sessions      SessionsJSON     `json:"sessions"`
	Settings      []SettingView    `json:"settings"` // null when no SettingsFacade
	Auto          *AutoView        `json:"auto"`     // null when no AutoFacade
	Strategies    []string         `json:"strategies"`
	Name          string           `json:"name"` // brand.Name, for the command hints the page prints
	// CurrentLogin is the account Claude Code is signed in with; null when
	// the server cannot tell (no Deps.CurrentLogin) or Claude Code has none.
	CurrentLogin *CurrentLoginView `json:"currentLogin"`
	// AuthOverrides: what makes Claude Code ignore its stored login.
	AuthOverrides AuthOverridesView `json:"authOverrides"`
	// Updates: what the host found to update; null when no UpdatesFacade.
	Updates *UpdatesView `json:"updates"`
	// UI: the page's remembered view choices; null without Deps.UIPrefs.
	UI *UIView `json:"ui"`
	// Fable is the Fable store as status --json shows it; absent while no
	// account has a Fable login.
	Fable  map[string]any `json:"fable,omitempty"`
	Mythos map[string]any `json:"mythos,omitempty"`
	// OwnStartLoginWarning: status --json's field of that name.
	OwnStartLoginWarning string  `json:"ownStartLoginWarning,omitempty"`
	NextStartModel       *string `json:"nextStartModel,omitempty"`
	NextStartError       string  `json:"nextStartError,omitempty"`
	AgyPresent           bool    `json:"agyPresent,omitempty"`
}

// CountingView is what auto-switch counts now. Mode
// "sessions": the default-session policy derived Models from the families the
// live default sessions run (Sessions), dropping Unservable and leaving
// Reserved to Fable; "hosted": the engine hosted here keeps the models it was
// built with. Caption says it in one line.
type CountingView struct {
	Mode            string              `json:"mode"`
	Models          []string            `json:"models"`
	ModelsByAccount map[string][]string `json:"modelsByAccount,omitempty"`
	Sessions        []string            `json:"sessions"`
	Unservable      []string            `json:"unservable"`
	Reserved        []string            `json:"reserved"`
	// Mythos is the accounts that run Mythos while a Mythos session runs;
	// absent otherwise.
	Mythos         []string `json:"mythos,omitempty"`
	FableOnDefault int      `json:"fableOnDefault,omitempty"`
	// FableReserve is autoswitch.fableReserve while the Opus share orders the
	// accounts, Reserved then those within it and OverShare those over it;
	// both absent otherwise.
	FableReserve float64  `json:"fableReserve,omitempty"`
	OverShare    []string `json:"overShare,omitempty"`
	Caption      string   `json:"caption"`
}

// countingCaption is the one line the Auto tab, the tray and the strategy
// tile show for c, the one a switch by strategy prints.
func countingCaption(c CountingView) string {
	return reporting.CountingCaptionShare(c.Mode == "hosted", c.Models, c.Sessions, c.Unservable, c.Reserved, c.Mythos, c.FableOnDefault, c.FableReserve, c.OverShare)
}

// SessionsJSON is the sessions section.
type SessionsJSON struct {
	Claude []ClaudeSessionJSON `json:"claude"`
	IDE    []IdeInstanceJSON   `json:"ide"`
}

// ClaudeSessionJSON is one running Claude Code session.
type ClaudeSessionJSON struct {
	PID        int     `json:"pid"`
	SessionID  string  `json:"sessionId"`
	CWD        string  `json:"cwd"`
	StartedAt  int64   `json:"startedAt"` // epoch milliseconds
	Kind       string  `json:"kind"`
	Entrypoint string  `json:"entrypoint"`
	Status     *string `json:"status"`
	Title      string  `json:"title"`   // from the transcript; "" when none yet
	Profile    string  `json:"profile"` // slot of a former `run`/`env` profile still running; "" for the default login
	Group      string  `json:"group,omitempty"`
	// A dedicated session reports "mythos". The shared stores report
	// "default" or "fable" when the Fable store is configured.
	Store         string   `json:"store,omitempty"`
	Moves         []string `json:"moves,omitempty"`
	Login         string   `json:"login,omitempty"`
	AccountNumber string   `json:"accountNumber,omitempty"`
	MovesError    string   `json:"movesError,omitempty"`
}

// IdeInstanceJSON is one running IDE instance.
type IdeInstanceJSON struct {
	Port             int      `json:"port"`
	PID              int      `json:"pid"`
	IDEName          string   `json:"ideName"`
	WorkspaceFolders []string `json:"workspaceFolders"`
}

// StateReads is what one state build reads through: one read operation. Each build asks Deps.BuildReads for its own and drops it when
// it ends, so what one build read answers neither another build nor a
// mutation, which keeps the façades of Deps. A nil function leaves its part
// out, as a nil façade does.
type StateReads struct {
	Snapshot       func(fetch map[string]bool) *reporting.AccountsSnapshot
	ListAccounts   func(showTokenStatus, jsonOut bool, fetch map[string]bool) (any, error)
	CurrentLogin   func() (email string, ok bool)
	AutoView       func() AutoView
	NextStartModel func() (string, error)
	SessionLogin   func(id string) (label, number string)
	StoreLogin     func(scope string) (label, number string)
	SessionMoves   func(id string) ([]string, error)
}

// stateOpts are the per-request knobs on the state document.
type stateOpts struct {
	// tokenStatus lifts each row's OAuth token status out of the
	// `list --token-status --json` payload (AccountOps.ListAccounts).
	tokenStatus bool
}

// buildState takes one snapshot (nil fetch set: every stale account is
// eligible, the store paces the network exactly as the TUI's poll tick does)
// and assembles the document. With a merged source the Codex rows follow the
// Claude rows; activeNumber, currentLogin and the token status stay Claude's.
func (s *Server) buildState(o stateOpts) State {
	seq := s.stateSeq.Add(1)
	r := s.stateReads()
	snap := r.Snapshot(nil)
	st := State{
		Sequence:      seq,
		SchemaVersion: stateSchemaVersion,
		ServerTime:    s.d.Clock.Now().UTC().Format(time.RFC3339),
		Version:       version.Display(),
		Accounts:      []map[string]any{},
		Sessions:      SessionsJSON{Claude: []ClaudeSessionJSON{}, IDE: []IdeInstanceJSON{}},
		Strategies:    append([]string(nil), Strategies...),
		Name:          brand.Sanitized().Name,
	}
	if s.d.AgyPresent != nil && s.d.AgyPresent() {
		st.AgyPresent = true
	}
	if snap != nil {
		if n, err := strconv.Atoi(snap.ActiveNumber); err == nil {
			st.ActiveNumber = n
		}
		st.Fable = snap.Fable
		st.Mythos = snap.Mythos
		st.OwnStartLoginWarning = snap.OwnStartLoginWarning
		now := s.d.Clock.Now()
		for _, a := range snap.Accounts {
			// A window whose reset has passed reads 0 % with its next
			// reset unknown across every provider normalized like OAuth
			// (matching Claude's engine room rule).
			a.Usage.LastGood = oauth.AsOf(a.Usage.LastGood, now)
			st.Accounts = append(st.Accounts, accountRow(a))
		}
	}
	if o.tokenStatus && r.ListAccounts != nil {
		s.enrichTokenStatus(r.ListAccounts, st.Accounts)
	}
	if r.CurrentLogin != nil {
		if email, ok := r.CurrentLogin(); ok && email != "" {
			// Saved is exactly "the active account is managed": the
			// snapshot's active number is the stored slot of the live login.
			st.CurrentLogin = &CurrentLoginView{Email: email, Saved: st.ActiveNumber != nil}
		}
	}
	st.AuthOverrides = s.d.AuthOverrides()
	// tycswap's endpoint profile is the login while the active account is the
	// one with a base URL; under any other live login (a /login made while it
	// was active, say) it overrides that login, and the notice says so.
	if len(st.AuthOverrides.Profile) > 0 && !activeHasBaseURL(snap) {
		st.AuthOverrides.Settings = append(append([]string(nil), st.AuthOverrides.Settings...), st.AuthOverrides.Profile...)
		sort.Strings(st.AuthOverrides.Settings)
	}
	if st.AuthOverrides.Env == nil {
		st.AuthOverrides.Env = []string{}
	}
	if st.AuthOverrides.Settings == nil {
		st.AuthOverrides.Settings = []string{}
	}
	if s.d.Updates != nil {
		st.Updates = s.updatesView()
	}
	if s.d.UIPrefs != nil {
		st.UI = s.uiView()
	}

	// One Auto view per build: the settings ask it whether a scheduler runs
	// the ticks.
	var auto *AutoView
	if r.AutoView != nil {
		v := r.AutoView()
		auto = &v
	}
	if s.d.Settings != nil {
		st.Settings = s.settingsList(auto != nil && auto.Owner != "")
	}
	if auto != nil {
		v := *auto
		if v.Counting != nil {
			c := *v.Counting
			c.Caption = countingCaption(c)
			v.Counting = &c
		}
		st.Auto = &v
	}
	if r.NextStartModel != nil {
		model, err := r.NextStartModel()
		if err != nil {
			st.NextStartError = err.Error()
		} else {
			st.NextStartModel = &model
		}
	}
	sv := s.d.Sessions()
	var storeFor func(string, int) (string, bool, bool)
	if len(sv.Claude) > 0 {
		storeFor = reporting.SessionProcessStores(s.d.Facade.BackupDir())
	}
	for _, c := range sv.Claude {
		item := s.claudeSessionJSON(c, sv.ConfigDir[c.PID], sv.Profile[c.PID])
		store, displaced, found := storeFor(c.SessionID, c.PID)
		if found && item.Profile == "" && item.Group == "" {
			switch {
			case strings.HasPrefix(store, "mythos/"):
				item.Store = "mythos"
			case store == "fable" && st.Fable != nil:
				item.Store = "fable"
			case store == "" && (st.Fable != nil || st.Mythos != nil):
				item.Store = "default"
			}
		}
		if displaced && r.StoreLogin != nil {
			item.Login, item.AccountNumber = r.StoreLogin(store)
		} else if !displaced && r.SessionLogin != nil && item.SessionID != "" {
			item.Login, item.AccountNumber = r.SessionLogin(item.SessionID)
		}
		if !displaced && r.SessionMoves != nil && item.SessionID != "" && item.Profile == "" && item.Group == "" {
			moves, err := r.SessionMoves(item.SessionID)
			item.Moves = moves
			var ce *cerr.Error
			if err != nil && !(len(moves) == 0 && errors.As(err, &ce) && ce.Kind == cerr.KindAccountNotFound) {
				item.MovesError = err.Error()
			}
		}
		st.Sessions.Claude = append(st.Sessions.Claude, item)
	}
	for _, i := range sv.IDE {
		folders := i.WorkspaceFolders
		if folders == nil {
			folders = []string{}
		}
		st.Sessions.IDE = append(st.Sessions.IDE, IdeInstanceJSON{
			Port: i.Port, PID: i.PID, IDEName: i.IDEName, WorkspaceFolders: folders,
		})
	}
	return st
}

// stateReads is this build's StateReads: Deps.BuildReads's, or the Deps
// façades themselves.
func (s *Server) stateReads() StateReads {
	if s.d.BuildReads != nil {
		return s.d.BuildReads()
	}
	r := StateReads{Snapshot: s.d.Snapshot.AccountsSnapshot, CurrentLogin: s.d.CurrentLogin}
	if s.d.Accounts != nil {
		r.ListAccounts = s.d.Accounts.ListAccounts
	}
	if s.d.Auto != nil {
		r.AutoView = s.d.Auto.View
	}
	if ops, ok := s.d.Accounts.(nextStartSelection); ok {
		r.NextStartModel = ops.NextStartModel
	}
	if owners, ok := s.d.Accounts.(interface {
		SessionLogin(id string) (string, string)
	}); ok {
		r.SessionLogin = owners.SessionLogin
	}
	if mover, ok := s.d.Accounts.(sessionMover); ok {
		r.SessionMoves = mover.SessionMoves
	}
	return r
}

// stateJSON is buildState marshalled.
func (s *Server) stateJSON(o stateOpts) ([]byte, error) {
	return json.Marshal(s.buildState(o))
}

// enrichTokenStatus adds "tokenStatus" to every Claude row from the
// `list --token-status --json` payload, matched by account number. The listing
// is store-only (empty, non-nil fetch set): the snapshot just paced the
// network. A row the payload does not describe gets "" so the key is always
// present when asked for.
func (s *Server) enrichTokenStatus(list func(showTokenStatus, jsonOut bool, fetch map[string]bool) (any, error), rows []map[string]any) {
	byNum := map[string]string{}
	payload, err := list(true, true, map[string]bool{})
	if err != nil {
		s.d.Logger("web: token status: " + err.Error())
	} else if m, ok := payload.(map[string]any); ok {
		if list, ok := m["accounts"].([]any); ok {
			for _, item := range list {
				row, ok := item.(map[string]any)
				if !ok {
					continue
				}
				ts, _ := row["tokenStatus"].(string)
				byNum[fmt.Sprint(row["number"])] = ts
			}
		}
	}
	for _, r := range rows {
		if r["provider"] != reporting.ProviderClaude {
			continue
		}
		r["tokenStatus"] = byNum[fmt.Sprint(r["number"])]
	}
}

// activeHasBaseURL reports whether the snapshot's active Claude account is
// an API-key account with a base URL. A Codex row's active flag
// is about another CLI's login and says nothing here.
func activeHasBaseURL(snap *reporting.AccountsSnapshot) bool {
	if snap == nil {
		return false
	}
	for _, a := range snap.Accounts {
		if a.ProviderName() != reporting.ProviderClaude {
			continue
		}
		if a.IsActive {
			return a.BaseURL != ""
		}
	}
	return false
}

// accountRow projects one AccountSnapshot. The usage value is the
// decision-grade one (`DecisionValue`), so a measurement older than STALE_OK_S
// reports "unavailable" exactly as `tycswap list --json` does. provider and
// key ("<provider>:<number>", AccountSnapshot.Key) tell rows of different
// providers apart, whose slot numbers overlap; every account route addresses
// a row by its key.
// rowPlan is the plan name a row shows: the roster's plan for a
// Claude account, the plan a Codex login reports with its usage.
func rowPlan(a reporting.AccountSnapshot) string {
	if a.Plan != "" {
		return a.Plan
	}
	if a.Usage.LastGood != nil {
		plan, _ := a.Usage.LastGood["plan"].(string)
		return plan
	}
	return ""
}

func accountRow(a reporting.AccountSnapshot) map[string]any {
	// usageRefresh names a failed attempt, so the row shows what the backoff shows.
	dv := a.Usage.ShownValue()
	status, usage := jsonout.UsageFields(dv)
	var number any = a.Number
	if n, err := strconv.Atoi(a.Number); err == nil {
		number = n
	}
	row := map[string]any{
		"number":           number,
		"email":            a.Email,
		"alias":            a.Alias,
		"orgName":          ccfile.DisplayOrgName(a.Email, a.OrgName),
		"kind":             a.Kind,
		"isActive":         a.IsActive,
		"disabled":         a.Disabled,
		"switchable":       a.Switchable,
		"rotationEligible": a.RotationEligible,
		"usageStatus":      status,
		"provider":         a.ProviderName(),
		"key":              a.Key(),
	}
	if a.ProviderName() == reporting.ProviderClaude {
		row["startLogin"] = a.StartLogin
		if a.Models != nil {
			row["models"] = a.Models
		}
		if l := a.MythosLogin; l != nil {
			row["mythosLogin"] = map[string]any{"live": l.Live, "status": l.Status, "selectable": l.Selectable}
		}
		if l := a.Logins; l != nil {
			row["logins"] = loginsRow(*l)
		}
		if a.Mythos {
			row["mythos"] = true
		}
		if a.MythosBy != "" {
			row["mythosBy"] = a.MythosBy
		}
		if a.FableCapable {
			row["fableCapable"] = true
		}
		if a.FableBy != "" {
			row["fableBy"] = a.FableBy
		}
		if a.CVP != nil {
			row["cvp"] = reporting.CVPFields(*a.CVP)
			if offered := reporting.OfferedFamilies(*a.CVP); offered != nil {
				row["offered"] = offered
			}
		}
		if a.OpusShare != nil {
			// A map, as a JSON reader sees it: the in-process tray reads rows as they are.
			row["opusShare"] = a.OpusShare.Fields()
		}
	}
	if a.FableLogin != nil {
		// A map, as a JSON reader sees it: the in-process tray reads rows
		// as they are.
		row["fableLogin"] = map[string]any{"live": a.FableLogin.Live, "status": a.FableLogin.Status}
	}
	if usage == nil {
		row["usage"] = nil
	} else {
		row["usage"] = usage
	}
	if a.BaseURL != "" {
		// The endpoint an API-key account sends its requests to; the page shows its host.
		row["baseUrl"] = a.BaseURL
	}
	if a.OwnershipBlockReason != "" {
		row["ownershipBlockReason"] = a.OwnershipBlockReason
	}
	if plan := rowPlan(a); plan != "" {
		row["plan"] = plan
	}
	for k, v := range jsonout.AtLimitFields(a.AtLimit, a.LimitingWindows) {
		row[k] = v
	}
	if usage != nil {
		for k, v := range jsonout.UsageFreshnessFields(a.Usage.FetchedAt, a.Usage.AgeS) {
			row[k] = v
		}
	}
	refresh := map[string]any{}
	if a.Usage.LastError != "" {
		refresh["error"] = a.Usage.LastError
	}
	next := a.Usage.NextPollAt
	if a.Usage.BackoffUntil != nil && (next == nil || *a.Usage.BackoffUntil > *next) {
		next = a.Usage.BackoffUntil
	}
	if next != nil {
		refresh["nextAt"] = time.Unix(int64(*next), 0).UTC().Format(time.RFC3339)
	}
	for k, v := range jsonout.SkipFields(a.Usage.SkipReason, a.Usage.SkipAt) {
		refresh[k] = v
	}
	if len(refresh) > 0 {
		row["usageRefresh"] = refresh
	}
	return row
}

func (s *Server) claudeSessionJSON(c procdetect.ClaudeSession, configDir, profile string) ClaudeSessionJSON {
	group := ""
	if profile == "fable" || profile == "opus" {
		group, profile = profile, ""
	}
	return ClaudeSessionJSON{
		PID:        c.PID,
		SessionID:  c.SessionID,
		CWD:        c.CWD,
		StartedAt:  c.StartedAt,
		Kind:       c.Kind,
		Entrypoint: c.Entrypoint,
		Status:     c.Status,
		Title:      s.d.SessionTitle(configDir, c.CWD, c.SessionID),
		Profile:    profile,
		Group:      group,
	}
}

// withoutTokenStatus is st with every row's tokenStatus key dropped (rows are
// copied; st's own rows are left alone).
func withoutTokenStatus(st State) State {
	rows := make([]map[string]any, len(st.Accounts))
	for i, r := range st.Accounts {
		c := make(map[string]any, len(r))
		for k, v := range r {
			if k != "tokenStatus" {
				c[k] = v
			}
		}
		rows[i] = c
	}
	st.Accounts = rows
	return st
}

// loginsRow is a row's three logins as a JSON reader sees them: the in-process tray reads rows as they are.
func loginsRow(l reporting.AccountLogins) map[string]any {
	out := map[string]any{}
	for _, login := range l.Each() {
		entry := map[string]any{"status": login.Status}
		if login.Needed {
			entry["needed"] = true
		}
		if !login.SignInEnds.IsZero() {
			entry["signInEnds"] = login.SignInEnds.Format(time.RFC3339)
		}
		out[login.Lineage] = entry
	}
	return out
}
