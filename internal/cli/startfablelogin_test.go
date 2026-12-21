//go:build linux

// Tests that a Fable session starts on a start login on the Fable store too.
package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
)

const fableStartNotice = "tycswap start: no start login has a Fable login; starting on the default login.\n"

func startFable(t *testing.T, args ...string) string {
	t.Helper()
	code, _, stderr := runCLI(t, append(append([]string{"start"}, args...), "--", "command", "--model", "fable"), false, false)
	if code != 23 {
		t.Fatalf("start: code=%d stderr=%q", code, stderr)
	}
	return stderr
}

func holdsIn(t *testing.T, path string) map[string]any {
	t.Helper()
	state := map[string]any{}
	if raw := readOrAbsent(t, path); raw != "<absent>" {
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			t.Fatal(err)
		}
	}
	holds, _ := state["startHolds"].(map[string]any)
	return holds
}

// storeFiles is every file under the backup root and the home with its
// content.
func storeFiles(t *testing.T, sw *core.Switcher) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, root := range []string{sw.BackupDir(), sw.Home} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				raw, _ := os.ReadFile(path)
				out[path] = string(raw)
			}
			return nil
		})
	}
	return out
}
