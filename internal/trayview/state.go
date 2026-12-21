// Package trayview holds the view types, constants and helpers shared by the
// dashboard, reporting and the native Windows remote tray.
package trayview

import (
	"strings"
	"time"
)

// StateSchemaVersion is the wire schema version of dashboard State documents.
const StateSchemaVersion = 1

// State is the JSON snapshot served by GET /api/state and SSE "state" frames.
type State struct {
	Sequence             uint64            `json:"sequence"`
	SchemaVersion        int               `json:"schemaVersion"`
	ServerTime           string            `json:"serverTime"`
	Version              string            `json:"version"`
	ActiveNumber         any               `json:"activeNumber"`
	Accounts             []map[string]any  `json:"accounts"`
	Sessions             SessionsJSON      `json:"sessions"`
	Settings             []SettingView     `json:"settings"`
	Auto                 *AutoView         `json:"auto"`
	Strategies           []string          `json:"strategies"`
	Name                 string            `json:"name"`
	CurrentLogin         *CurrentLoginView `json:"currentLogin"`
	AuthOverrides        AuthOverridesView `json:"authOverrides"`
	Updates              *UpdatesView      `json:"updates"`
	UI                   *UIView           `json:"ui"`
	Fable                map[string]any    `json:"fable,omitempty"`
	Mythos               map[string]any    `json:"mythos,omitempty"`
	OwnStartLoginWarning string            `json:"ownStartLoginWarning,omitempty"`
	NextStartModel       *string           `json:"nextStartModel,omitempty"`
	NextStartError       string            `json:"nextStartError,omitempty"`
	AgyPresent           bool              `json:"agyPresent,omitempty"`
}

type CountingView struct {
	Mode            string              `json:"mode"`
	Models          []string            `json:"models"`
	ModelsByAccount map[string][]string `json:"modelsByAccount,omitempty"`
	Sessions        []string            `json:"sessions"`
	Unservable      []string            `json:"unservable"`
	Reserved        []string            `json:"reserved"`
	Mythos          []string            `json:"mythos,omitempty"`
	FableOnDefault  int                 `json:"fableOnDefault,omitempty"`
	FableReserve    float64             `json:"fableReserve,omitempty"`
	OverShare       []string            `json:"overShare,omitempty"`
	Caption         string              `json:"caption"`
}

type SessionsJSON struct {
	Claude []ClaudeSessionJSON `json:"claude"`
	IDE    []IdeInstanceJSON   `json:"ide"`
}

type ClaudeSessionJSON struct {
	PID           int      `json:"pid"`
	SessionID     string   `json:"sessionId"`
	CWD           string   `json:"cwd"`
	StartedAt     int64    `json:"startedAt"`
	Kind          string   `json:"kind"`
	Entrypoint    string   `json:"entrypoint"`
	Status        *string  `json:"status"`
	Title         string   `json:"title"`
	Profile       string   `json:"profile"`
	Group         string   `json:"group,omitempty"`
	Store         string   `json:"store,omitempty"`
	Moves         []string `json:"moves,omitempty"`
	Login         string   `json:"login,omitempty"`
	AccountNumber string   `json:"accountNumber,omitempty"`
	MovesError    string   `json:"movesError,omitempty"`
}

type IdeInstanceJSON struct {
	Port             int      `json:"port"`
	PID              int      `json:"pid"`
	IDEName          string   `json:"ideName"`
	WorkspaceFolders []string `json:"workspaceFolders"`
}

type SettingView struct {
	Key         string   `json:"key"`
	Label       string   `json:"label,omitempty"`
	Kind        string   `json:"kind"`
	Value       any      `json:"value"`
	Default     any      `json:"default"`
	IsDefault   bool     `json:"isDefault"`
	Choices     []string `json:"choices,omitempty"`
	Description string   `json:"description"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Applies     string   `json:"applies"`
}

type AutoEventView struct {
	At       float64        `json:"at"`
	Kind     string         `json:"kind"`
	Message  string         `json:"message"`
	Account  string         `json:"account,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
	Provider string         `json:"provider,omitempty"`
}

type AutoView struct {
	Owner      string         `json:"owner,omitempty"`
	Available  bool           `json:"available"`
	Running    bool           `json:"running"`
	Hosted     bool           `json:"hosted"`
	StartedAt  *float64       `json:"startedAt"`
	Threshold  float64        `json:"threshold"`
	Settings   map[string]any `json:"settings"`
	Quarantine map[string]any `json:"quarantine"`
	Codex      *CodexAutoView `json:"codex"`
	Agy        *CodexAutoView `json:"agy"`
	LastTickAt *float64       `json:"lastTickAt"`
	Counting   *CountingView  `json:"counting"`
	Ranking    []string       `json:"ranking"`
	Fable      *FableAutoView `json:"fable,omitempty"`
}

type FableAutoView struct {
	LastTickAt *float64       `json:"lastTickAt"`
	Caption    string         `json:"caption"`
	Ranking    []string       `json:"ranking"`
	Quarantine map[string]any `json:"quarantine"`
	HeldUntil  *float64       `json:"heldUntil,omitempty"`
}

type CodexAutoView struct {
	Enabled   bool           `json:"enabled"`
	Running   bool           `json:"running"`
	Threshold float64        `json:"threshold"`
	LastTick  *CodexTickView `json:"lastTick"`
}

type CodexTickView struct {
	At          float64 `json:"at"`
	Outcome     string  `json:"outcome"`
	Detail      string  `json:"detail"`
	SwitchedTo  *string `json:"switchedTo"`
	RunningPIDs []int   `json:"runningPids"`
}

type UpdatesView struct {
	Available  bool                  `json:"available"`
	Checking   bool                  `json:"checking"`
	CheckedAt  *time.Time            `json:"checkedAt,omitempty"`
	App        *AppUpdateView        `json:"app,omitempty"`
	ClaudeCode *ClaudeCodeUpdateView `json:"claudeCode,omitempty"`
}

type AppUpdateView struct {
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	Available bool   `json:"available"`
	Installed bool   `json:"installed,omitempty"`
	Error     string `json:"error,omitempty"`
	Hint      string `json:"hint,omitempty"`
}

type ClaudeCodeUpdateView struct {
	Installed string `json:"installed,omitempty"`
	Latest    string `json:"latest,omitempty"`
	State     string `json:"state"`
	Method    string `json:"method,omitempty"`
	Command   string `json:"command,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Available bool   `json:"available"`
	Error     string `json:"error,omitempty"`
}

type UIView struct {
	Folded map[string]bool `json:"folded"`
}

type CurrentLoginView struct {
	Email string `json:"email"`
	Saved bool   `json:"saved"`
}

type AuthOverridesView struct {
	Env          []string `json:"env"`
	Settings     []string `json:"settings"`
	SettingsPath string   `json:"settingsPath"`
	Profile      []string `json:"-"`
}

func ValidMenuSection(section string) bool {
	switch section {
	case "main", "add", "manage", "transfer", "login":
		return true
	}
	num, ok := strings.CutPrefix(section, "login:")
	if !ok || num == "" || len(num) > 6 {
		return false
	}
	for _, c := range num {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func SetupCommand(section string) []string {
	if section == "login" {
		return []string{"login"}
	}
	if num, ok := strings.CutPrefix(section, "login:"); ok {
		return []string{"login", num}
	}
	return []string{"menu", section}
}
