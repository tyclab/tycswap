//go:build linux

// Tests that a Fable session starts on a start login on the Fable store too.
package cli

import (
	"encoding/json"
	"testing"
)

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
