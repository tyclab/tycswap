//go:build linux

package reporting

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/store"
)

// DefaultLoginIdle: no session but caller's uses the default login. No live
// link other than caller points at it, every live process on its profile is
// a linked session pointing elsewhere, and no IDE uses it. caller is the
// asking session's link, wherever it points and whichever process holds it.
// Registration and link creation do not share the selection lock; callers must recheck.
func DefaultLoginIdle(root, caller string) bool {
	def := paths.GetClaudeConfigHome()
	pids, err := store.LiveProfilePIDs(def)
	if err != nil {
		return false
	}
	ides, err := store.LiveIDEProfilePIDs(def)
	if err != nil || len(ides) != 0 {
		return false
	}
	sessions, err := procdetect.LocalSessions(def)
	if err != nil {
		return false
	}
	records, err := loadDefaultSessionModels(root)
	if err != nil {
		return false
	}
	for _, pid := range pids {
		independent := false
		for _, session := range sessions {
			if session.PID != pid {
				continue
			}
			rec, _, _ := sessionForPID(records, session.SessionID, pid)
			link := rec.Link
			if link == nil || link.PID != pid || link.ProcStart != session.ProcStart || !procdetect.RecordAlive(pid, link.ProcStart, "") {
				return false
			}
			path := filepath.Join(root, "links", link.Token)
			target, err := ResolveSessionLink(root, path)
			if err != nil || target == def || !registryCoversLink(&session, path) {
				return false
			}
			if scope, err := SessionTargetScope(root, target); err != nil || scope != rec.Store {
				return false
			}
			independent = true
		}
		if !independent {
			return false
		}
	}
	dir, err := linksDir(root)
	if err != nil {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if path == caller {
			continue
		}
		if strings.HasPrefix(entry.Name(), ".") && strings.HasSuffix(entry.Name(), ".ask") && entry.Type().IsRegular() {
			continue
		}
		pid, stamp, valid := linkOwner(strings.TrimPrefix(entry.Name(), "."))
		if !valid {
			return false
		}
		if !procdetect.RecordAlive(pid, stamp, "") {
			continue
		}
		target, err := ResolveSessionLink(root, path)
		if err != nil || target == def {
			return false
		}
	}
	return true
}
