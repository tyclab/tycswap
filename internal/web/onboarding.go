//go:build linux

package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/trayview"
)

type (
	CurrentLoginView  = trayview.CurrentLoginView
	AuthOverridesView = trayview.AuthOverridesView
)

// launch.AuthOverrideEnvVars plus ANTHROPIC_BASE_URL, which sends requests elsewhere.
var authOverrideEnv = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL"}

// authOverrideSettings are the settings.json keys with the same effect.
var authOverrideSettings = []string{"apiKeyHelper", "env.ANTHROPIC_API_KEY", "env.ANTHROPIC_AUTH_TOKEN", "env.CLAUDE_CODE_OAUTH_TOKEN", "env.ANTHROPIC_BASE_URL"}

func DetectAuthOverrides(getenv func(string) string, settingsPath string) AuthOverridesView {
	return detectAuthOverrides(getenv, settingsPath, "")
}

// detectAuthOverrides is DetectAuthOverrides that knows tycswap's own
// endpoint profile: while the record at sidecarPath says the
// profile is in settingsPath, its env.ANTHROPIC_BASE_URL and
// env.ANTHROPIC_AUTH_TOKEN go to Profile instead of Settings.
func detectAuthOverrides(getenv func(string) string, settingsPath, sidecarPath string) AuthOverridesView {
	v := AuthOverridesView{Env: []string{}, Settings: []string{}, SettingsPath: settingsPath}
	ours := map[string]bool{}
	if sidecarPath != "" && ccsettings.RecordsFile(sidecarPath, settingsPath) {
		for _, k := range ccsettings.ProfileKeys() {
			ours[k] = true
		}
	}
	if getenv != nil {
		for _, k := range authOverrideEnv {
			if strings.TrimSpace(getenv(k)) != "" {
				v.Env = append(v.Env, k)
			}
		}
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		return v
	}
	var root map[string]any
	if json.Unmarshal(raw, &root) != nil {
		return v
	}
	for _, k := range authOverrideSettings {
		if val, ok := lookup(root, k); ok && !blank(val) {
			if ours[k] {
				v.Profile = append(v.Profile, k)
				continue
			}
			v.Settings = append(v.Settings, k)
		}
	}
	sort.Strings(v.Settings)
	return v
}

// lookup follows a dotted key through nested objects.
func lookup(root map[string]any, dotted string) (any, bool) {
	cur := any(root)
	for _, part := range strings.Split(dotted, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// blank: a value that selects nothing (null, or an empty string).
func blank(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

// defaultAuthOverrides is DetectAuthOverrides over this process, with the
// endpoint profile's record in the backup root backupDir ("" for none).
func defaultAuthOverrides(backupDir string) AuthOverridesView {
	sidecar := ""
	if backupDir != "" {
		sidecar = filepath.Join(backupDir, ccsettings.SidecarName)
	}
	return detectAuthOverrides(os.Getenv, paths.GetClaudeSettingsPath(), sidecar)
}
