//go:build linux

package store

import (
	"encoding/json"
	"os"

	"github.com/tyclab/tycswap/internal/ccfile"
)

// RecordPlan is the plan a roster record names: its "plan"
// value once add or a switch has written one; before that, the plan in the
// slot's config backup, or in the live config when the record is the live
// login, by address and organization. Nothing is written back.
func (s *Store) RecordPlan(num string, rec map[string]any) string {
	if plan, present := rec["plan"]; present {
		p, _ := plan.(string)
		return p
	}
	email := strField(rec, "email")
	if email == "" {
		return ""
	}
	if liveEmail, liveOrg, livePlan := s.liveOAuthPlan(); liveEmail == email && liveOrg == strField(rec, "organizationUuid") {
		return livePlan
	}
	configText, _ := s.ReadAccountConfig(num, email)
	return ccfile.PlanDisplayName(configText)
}

// liveOAuthPlan reads the live login's email, organization and plan from ~/.claude.json,
// blanks on any failure.
func (s *Store) liveOAuthPlan() (email, org, plan string) {
	raw, err := os.ReadFile(s.GlobalConfigPath())
	if err != nil {
		return "", "", ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return "", "", ""
	}
	oauth, _ := m["oauthAccount"].(map[string]any)
	return strOrEmpty(oauth["emailAddress"]), strOrEmpty(oauth["organizationUuid"]), ccfile.PlanDisplayName(string(raw))
}
