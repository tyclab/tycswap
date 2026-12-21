//go:build linux

// Tests that a linked Fable start leaves the Fable store to the sessions on
// it and reaches Fable room through its own link.
package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/testutil"
)

// The session start launches is startLoginSession, the one a resume names.
const (
	startedFableSession = startLoginSession
	otherFableSession   = "11111111-2222-4333-8444-000000000122"
)

// fableStoreOffStartLogins: the Fable store on Account-2, no start login,
// with Fable room; start logins 1 (in the Fable pool) and 3 (the default
// login's account) at their Fable limit, with 5-hour and weekly room.
func fableStoreOffStartLogins(t *testing.T) (*core.Switcher, *startRecord) {
	t.Helper()
	return fableStoreOffStartLoginsWith(t, 20, "1", "3")
}

// fableStoreOffStartLoginsWith is that fixture with the default login's
// account at weekly percent and the given start logins.
func fableStoreOffStartLoginsWith(t *testing.T, weekly float64, marked ...string) (*core.Switcher, *startRecord) {
	t.Helper()
	sw, rec := fableStartLogin(t, fableTickFixture{def: "3", live: "2", logins: []string{"1", "2"},
		usage: map[string][3]float64{"1": {10, 20, 100}, "2": {10, 20, 10}, "3": {10, weekly, 100}, "4": {10, 20, 100}}}, marked...)
	startResolve = func(string) (string, error) { return "/fixture/claude", nil }
	return sw, rec
}

// startedHook runs the SessionStart hook of the session start launched last,
// as Claude Code 2.1.332 sends it: a source and a session, no model.
func startedHook(t *testing.T, rec *startRecord, source, session string) {
	t.Helper()
	for _, key := range []string{secureStorageEnv, startHoldEnv, startFamilyEnv} {
		t.Setenv(key, envValue(rec.env, key))
	}
	input := fmt.Sprintf(`{"source":%q,"session_id":%q,"hook_event_name":"SessionStart"}`, source, session)
	if code, out, msg := runCodex(t, input, "start", "--started"); code != 0 || out != "" || msg != "" {
		t.Fatalf("SessionStart hook: %d %q %q", code, out, msg)
	}
	for _, key := range []string{secureStorageEnv, startHoldEnv, startFamilyEnv} {
		testutil.Unsetenv(t, key)
	}
}

func tycswapLog(t *testing.T, sw *core.Switcher) string {
	t.Helper()
	return readOrAbsent(t, filepath.Join(sw.BackupDir(), "tycswap.log"))
}

// requireFableStoreUntouched: the store is still on Account-2, start neither
// switched nor held it, and the other session is still linked to it.
func requireFableStoreUntouched(t *testing.T, sw *core.Switcher, other string) {
	t.Helper()
	if !strings.Contains(storeLive(t, sw), "at-f2") || strings.Contains(tycswapLog(t, sw), "Switched the Fable store") {
		t.Fatalf("the start moved the Fable store: %s\n%s", storeLive(t, sw), tycswapLog(t, sw))
	}
	if holds := holdsIn(t, fableStatePath(sw)); holds != nil {
		t.Fatalf("the start held the Fable store: %v", holds)
	}
	requireLinkTarget(t, other, fableStoreDir())
}
