//go:build linux

// Tests for a Mythos start without a Mythos login that has room: it runs on
// the default login while that login's account runs Mythos with room, else
// on a Mythos login at its limit, naming the accounts whose Mythos login
// needs a sign-in.
package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
)

// noMythosRoom is mythosStartLoginFixture with Accounts 2 and 3, the two
// Mythos logins, at their Mythos limit; Account-4 runs Mythos with room but
// has no Mythos login; the default login is Account-1's.
func noMythosRoom(t *testing.T) (*core.Switcher, *startRecord, func(num, key string, value any)) {
	t.Helper()
	sw, rec, _, _ := mythosStartLoginFixture(t, false)
	writeMythosTestUsage(t, sw, "2", 100, 100, lateMythosReset, lateMythosReset)
	early := time.Date(2026, 11, 26, 8, 15, 0, 0, time.Local).UTC().Format(time.RFC3339)
	writeMythosTestUsage(t, sw, "3", 53, 100, lateMythosReset, early)
	set := func(num, key string, value any) { t.Helper(); setRecord(t, sw, num, key, value) }
	return sw, rec, set
}

// editUsageRow changes num's row of the usage cache; edit nil removes it.
func editUsageRow(t *testing.T, sw *core.Switcher, num string, edit func(row map[string]any)) {
	t.Helper()
	path := filepath.Join(sw.BackupDir(), "cache", "usage.json")
	var doc map[string]any
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &doc) != nil {
		t.Fatalf("usage cache: %v", err)
	}
	rows := doc["accounts"].(map[string]any)
	if edit == nil {
		delete(rows, num)
	} else {
		edit(rows[num].(map[string]any))
	}
	raw, _ = json.Marshal(doc)
	writeFile(t, path, string(raw))
}

const noRoomNotice = "tycswap start: Starting on start login Account-2, which is at its limit: " + noRoomReason +
	"; Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4.\n"
