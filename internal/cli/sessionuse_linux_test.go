//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/store"
)

func TestSessionHintEndsWhenRequestedModelIsObserved(t *testing.T) {
	for _, tc := range []struct{ family, model, hint string }{
		{"mythos", "claude-mythos-5-2", "Mythos login ready: /model claude-mythos-5-2\n"},
		{"fable", "claude-fable-5-2", "Fable login ready: /model fable\n"},
	} {
		t.Run(tc.family, func(t *testing.T) {
			sw, launch := fableStartLogin(t, fableTickFixture{def: "1", live: "2", logins: []string{"2"}, off: true})
			setRecord(t, sw, "3", "mythos", true)
			mythos := store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), "")
			writeFile(t, filepath.Join(mythos, ".credentials.json"), dryCreds("independent", "fixture-refresh"))
			ownLoginStarts(t, sw)
			link := linkedTestStart(t, launch, placementSession, "opus")
			if code, _, stderr := runCLI(t, []string{"use", tc.family, "--session", placementSession}, false, false); code != 0 {
				t.Fatal(stderr)
			}
			if line := sessionStatus(t, link, placementSession, "claude-opus-5-5", false); line != tc.hint {
				t.Fatalf("waiting for %s: got %q, want %q", tc.family, line, tc.hint)
			}
			for i := 1; i <= 2; i++ {
				if line := sessionStatus(t, link, placementSession, tc.model, false); line != "" {
					t.Errorf("accepted %s, status %d still prints %q", tc.family, i, line)
				}
			}
		})
	}
}

// A start without a roster entry is refused, as any start that no account can
// take; the hook then finds no link and leaves the store as it was.
func TestNativeStartAndHookLeaveUnmanagedHomeAlone(t *testing.T) {
	for _, tc := range []string{"no store", "empty roster"} {
		t.Run(tc, func(t *testing.T) {
			startTestLaunch(t)
			root := paths.GetBackupRoot()
			if err := os.MkdirAll(paths.GetClaudeConfigHome(), 0o700); err != nil {
				t.Fatal(err)
			}
			if tc == "empty roster" {
				writeFile(t, filepath.Join(root, "sequence.json"), `{"accounts":{},"sequence":[]}`)
			}
			launched := false
			startExec = func(string, []string, []string) (int, error) {
				launched = true
				return 0, nil
			}
			code, _, stderr := runCLI(t, []string{"start"}, false, false)
			if code != 1 || launched || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "tycswap add --login") {
				t.Fatalf("start on %s = %d, launched %t, %q", tc, code, launched, stderr)
			}
			code, out, stderr := runCodex(t, `{"source":"startup","session_id":"`+placementSession+`","model":"opus"}`, "start", "--started")
			if code != 0 || out != "" || stderr != "" {
				t.Fatalf("SessionStart = %d, %q, %q", code, out, stderr)
			}
			if links, err := os.ReadDir(filepath.Join(root, "links")); err == nil && len(links) != 0 {
				t.Errorf("a refused start left links: %v", links)
			}
			if raw := readOrAbsent(t, filepath.Join(root, "sequence.json")); tc == "empty roster" && raw != `{"accounts":{},"sequence":[]}` {
				t.Errorf("roster after the start and hook = %q", raw)
			}
		})
	}
}
