//go:build linux

package web

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The dashboard state carries the snapshot's warning under
// startRefusedWarning, no ownStartLoginWarning, and schema version 2 with
// and without it and with no account.
func TestEveryStartRefusedWarning(t *testing.T) {
	const warning = "No start account can take a start, so every start is refused: run tycswap login 1 --lineage mythos."
	for _, tc := range []struct {
		name    string
		warning string
		empty   bool
	}{
		{"No start account can take a start", warning, false},
		{"One can", "", false},
		{"Empty roster", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.fa.snap.StartRefusedWarning = tc.warning
			if tc.empty {
				h.fa.snap.Accounts, h.fa.snap.ActiveNumber = nil, ""
			}
			resp := h.get("/api/state")
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status %d", resp.StatusCode)
			}
			var got map[string]any
			if err := json.Unmarshal(readBody(t, resp), &got); err != nil {
				t.Fatal(err)
			}
			if got["schemaVersion"] != float64(2) {
				t.Fatalf("schemaVersion %v", got["schemaVersion"])
			}
			if value, present := got["startRefusedWarning"]; present != (tc.warning != "") || present && value != tc.warning {
				t.Fatalf("startRefusedWarning = %v (%v)", value, present)
			}
			if _, legacy := got["ownStartLoginWarning"]; legacy {
				t.Fatal("the state carries ownStartLoginWarning")
			}
		})
	}
}
