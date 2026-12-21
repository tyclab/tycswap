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
	if live := s.configPlan(s.GlobalConfigPath()); live.email == email && live.org == strField(rec, "organizationUuid") {
		return live.plan
	}
	return s.configPlan(s.configBackupPath(num, email)).plan
}

// planRead is the login a config file names and its plan, blanks on any
// failure.
type planRead struct{ email, org, plan string }

// configPlan is the planRead of the config file at path, once per path in one
// read.
func (s *Store) configPlan(path string) planRead {
	m := s.memo
	if m == nil {
		return readConfigPlan(path)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, done := m.plans[path]
	if !done {
		r = readConfigPlan(path)
		m.plans[path] = r
	}
	return r
}

func readConfigPlan(path string) planRead {
	raw, err := os.ReadFile(path)
	if err != nil {
		return planRead{}
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return planRead{}
	}
	oauth, _ := m["oauthAccount"].(map[string]any)
	return planRead{strOrEmpty(oauth["emailAddress"]), strOrEmpty(oauth["organizationUuid"]), ccfile.PlanDisplayName(string(raw))}
}
