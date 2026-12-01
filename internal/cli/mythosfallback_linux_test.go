//go:build linux

// Tests for a Mythos start without a Mythos login that has room (DESIGN
// A137): it runs on the default login while that login's account runs
// Mythos with room, else it is refused and names the accounts whose Mythos
// login needs a sign-in.
package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/store"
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

const noRoomRefusal = "tycswap start: no available Mythos login has quota for mythos; Account-3 returns Nov 26 08:15; " +
	"Account-4 has Mythos room but its Mythos login needs a sign-in: tycswap login 4\n"

func TestMythosStartFallsBackToTheDefaultLogin(t *testing.T) {
	t.Run("the default login's account runs Mythos with room", func(t *testing.T) {
		_, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		msg := expectStartCode(t, 23, "--mythos")
		if msg != "tycswap start: No Mythos login has room; starting on the default login, Account-1.\n" {
			t.Fatalf("notice %q", msg)
		}
		assertNativeStore(t, rec.env, "")
		if envValue(rec.env, startFamilyEnv) != mythosFamily {
			t.Fatalf("the session's family %q, want mythos (it keeps the login on a Mythos account)", envValue(rec.env, startFamilyEnv))
		}
	})
	for _, tc := range []struct {
		name string
		set  func(set func(num, key string, value any))
	}{
		{"the default login's account does not run Mythos", func(func(string, string, any)) {}},
		{"it is allocated away from Mythos", func(set func(string, string, any)) {
			set("1", store.MythosMarkKey, true)
			set("1", store.ModelsKey, []string{"opus"})
		}},
		{"it is disabled", func(set func(string, string, any)) {
			set("1", store.MythosMarkKey, true)
			set("1", "disabled", true)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rec, set := noMythosRoom(t)
			tc.set(set)
			if msg := expectStartCode(t, 1, "--mythos"); msg != noRoomRefusal || rec.execs != 0 {
				t.Fatalf("refusal %q, %d launches; want %q", msg, rec.execs, noRoomRefusal)
			}
		})
	}
	t.Run("the default login's account has no Mythos room", func(t *testing.T) {
		sw, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		writeMythosTestUsage(t, sw, "1", 100, 100, lateMythosReset, lateMythosReset)
		if msg := expectStartCode(t, 1, "--mythos"); !strings.HasPrefix(msg, "tycswap start: no available Mythos login has quota for mythos") || rec.execs != 0 {
			t.Fatalf("refusal %q, %d launches", msg, rec.execs)
		}
	})
	// A box that never signed a Mythos login in: start --mythos runs on the
	// default login while its account runs Mythos; without that it is
	// refused as before.
	for _, forced := range []bool{false, true} {
		t.Run(fmt.Sprintf("a box without any Mythos login, Account-1 forced %v", forced), func(t *testing.T) {
			var mythos []string
			if forced {
				mythos = []string{"1"}
			}
			sw, rec := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}, "5": {10, 20, 30}}, nil, mythos)
			startResolve = func(name string) (string, error) { return "/fixture/" + name, nil }
			if _, err := os.Stat(store.MythosLoginRoot(sw.BackupDir())); !os.IsNotExist(err) {
				t.Fatalf("the fixture has Mythos logins (%v)", err)
			}
			code, _, msg := runCLI(t, []string{"start", "--mythos"}, false, false)
			if !forced {
				if code != 1 || rec.execs != 0 {
					t.Fatalf("not running Mythos: exit %d, %d launches: %q", code, rec.execs, msg)
				}
				return
			}
			if code != 23 || msg != "tycswap start: No Mythos login has room; starting on the default login, Account-1.\n" {
				t.Fatalf("forced: exit %d, notice %q", code, msg)
			}
			assertNativeStore(t, rec.env, "")
		})
	}
	t.Run("a resume bound to its recorded login", func(t *testing.T) {
		sw, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		recordedMythosSession(t, store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), ""))
		resume := []string{"--", "claude", "--resume", startLoginSession, "--model", fixtureMythosModel}
		if msg := expectStartCode(t, 1, resume...); msg != "tycswap start: no available Mythos login has quota for mythos; Account-3 returns Nov 26 08:15\n" || rec.execs != 0 {
			t.Fatalf("bound resume: refusal %q, %d launches", msg, rec.execs)
		}
	})
}
