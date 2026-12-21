//go:build linux

package reporting

import (
	"strings"

	"github.com/tyclab/tycswap/internal/store"
)

// SessionLoginOwner names the actual link target using local evidence only
// (store.LoginOwnerSlot, which statusline.json's logins share).
func SessionLoginOwner(s *store.Store, target string) (label, number string) {
	scope, err := SessionTargetScope(s.BackupDir(), target)
	if err != nil {
		return "unknown", "unknown"
	}
	return SessionScopeOwner(s, scope)
}

// SessionScopeOwner names the login and verified account for a recorded store.
func SessionScopeOwner(s *store.Store, scope string) (label, number string) {
	switch {
	case scope == "":
		label = "default login"
	case strings.HasPrefix(scope, "mythos/"):
		label = "Mythos login"
	case scope == "fable":
		label = "Fable store"
	default:
		return "unknown", "unknown"
	}
	view := s.WithoutLineageWrites()
	view.OAuth, view.Log = nil, nil
	data, _ := view.ReadSequence()
	if num := view.LoginOwnerSlot(data, scope); num != "" {
		return label, num
	}
	return label, "unknown"
}
