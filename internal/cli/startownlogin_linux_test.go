//go:build linux

// Tests that a linked start comes up on a start login's own login where it
// would otherwise switch or hold a shared login.
package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/store"
)

const onOwnLogin = "; starting on start login Account-4's Mythos login.\n"

// ownLoginOf marks num as a start login and gives it a ready login of its own.
func ownLoginOf(t *testing.T, sw *core.Switcher, num string) string {
	t.Helper()
	if err := sw.SetForced(num, "mythos", true); err != nil {
		t.Fatal(err)
	}
	setRecord(t, sw, num, "startLogin", true)
	dir := store.MythosLoginDir(sw.BackupDir(), fableEmail(num), "")
	writeFile(t, filepath.Join(dir, ".credentials.json"), dryCreds("mythos-"+num, "refresh-"+num))
	return dir
}

// requireSharedLoginsUntouched: the default login is still on Account-3 and
// the Fable store on Account-2, and start neither switched nor held either.
func requireSharedLoginsUntouched(t *testing.T, sw *core.Switcher, rec *startRecord) {
	t.Helper()
	log := tycswapLog(t, sw)
	if !strings.Contains(defaultLive(t, sw), "at-d3") || !strings.Contains(storeLive(t, sw), "at-f2") || strings.Contains(log, "Switched") {
		t.Fatalf("the start moved a shared login: default %s, Fable store %s\n%s", defaultLive(t, sw), storeLive(t, sw), log)
	}
	if hold := envValue(rec.env, startHoldEnv); hold != "" || holdsIn(t, sw.StatePath()) != nil || holdsIn(t, fableStatePath(sw)) != nil {
		t.Fatalf("the start held a shared login: %q, %v, %v", hold, holdsIn(t, sw.StatePath()), holdsIn(t, fableStatePath(sw)))
	}
}

// defaultLoginStates are the two states in which a start cannot come up on
// the default login as it is: its account is no start login, or one at its limit.
var defaultLoginStates = map[string]struct {
	weekly float64
	marked []string
	why    string
}{
	"on no start login":             {20, []string{"1"}, "Account-3 is no start login"},
	"on a start login at its limit": {100, []string{"1", "3"}, "start login Account-3 is at its limit"},
}
