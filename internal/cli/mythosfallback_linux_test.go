//go:build linux

// Tests for a Mythos start without a Mythos login that has room: it runs on
// the default login while that login's account runs Mythos with room, else
// on a Mythos login at its limit, naming the accounts whose Mythos login
// needs a sign-in.
package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/paths"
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

// Without a ready Mythos login the default login serves the start at its
// limit too; a start for an account selects on the default login as before.
func TestDefaultOnlyMythosStartOpensAtItsLimit(t *testing.T) {
	const notice = "tycswap start: No Mythos login is ready; starting on the default login, Account-1, which is at its limit and returns "
	const active = "tycswap start: Requested start login is already active.\n"
	for _, tc := range []struct {
		name, account, notice string
		directory             bool
	}{
		{name: "never enrolled", notice: notice},
		{name: "empty login directory", notice: notice, directory: true},
		{name: "explicit account", account: "1", notice: active},
		{name: "explicit alias", account: "primary", notice: active},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, child := fableStartLogin(t, fableTickFixture{def: "1", off: true, usage: map[string][3]float64{"1": {10, 100, 25}}})
			setRecord(t, sw, "1", "alias", "primary")
			data, err := sw.SequenceForUpdate()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := cvp.Record(sw.BackupDir(), store.CVPKey(data, "1"), cvp.Result{Status: cvp.Granted, Models: []string{fixtureMythosModel}, CheckedAt: sw.Clk.Now()}); err != nil {
				t.Fatal(err)
			}
			if tc.directory {
				if err := os.MkdirAll(store.MythosLoginRoot(sw.BackupDir()), 0700); err != nil {
					t.Fatal(err)
				}
			}
			startResolve = func(name string) (string, error) { return "/fixture/" + name, nil }
			want := []string{"--resume", startLoginSession, "--model", fixtureMythosModel}
			args := append([]string{"--", "claude"}, want...)
			if tc.account != "" {
				args = append([]string{"--account", tc.account}, args...)
			}
			msg := expectStartCode(t, 23, args...)
			if !strings.HasPrefix(msg, tc.notice) || child.execs != 1 || !slices.Equal(child.args[1:], want) {
				t.Fatalf("notice %q, %d launches, native arguments %q; want %q", msg, child.execs, child.args, tc.notice)
			}
			assertNativeStore(t, child.env, "")
		})
	}
}

// With auto-switch on, the start moves the default login off an account at
// its limit to another that runs Mythos with room; without such an account
// it opens at the limit as before.
func TestDefaultOnlyMythosStartMovesTheDefaultLogin(t *testing.T) {
	const moved = "tycswap start: No Mythos login is ready and the default login's Account-1 is at its limit; moving the default login to Account-2.\n" +
		"tycswap start: Switched to start login Account-2.\n"
	const stays = "tycswap start: No Mythos login is ready; starting on the default login, Account-1, which is at its limit and returns "
	for _, tc := range []struct {
		name, notice, live string
		usage2             [3]float64
		mythos2            bool
		marked             []string
	}{
		{"another account has Mythos room", moved, "at-d2", [3]float64{10, 20, 25}, true, nil},
		{"the other account is at its limit", stays, "at-d1", [3]float64{10, 100, 25}, true, nil},
		{"the other account runs no Mythos", stays, "at-d1", [3]float64{10, 20, 25}, false, nil},
		{"the other account is a start login", moved, "at-d2", [3]float64{10, 20, 25}, true, []string{"1", "2"}},
		{"the other account is no start login", stays, "at-d1", [3]float64{10, 20, 25}, true, []string{"1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sw, child := fableStartLogin(t, fableTickFixture{def: "1", accounts: []string{"1", "2"},
				usage: map[string][3]float64{"1": {10, 100, 25}, "2": tc.usage2}}, tc.marked...)
			data, err := sw.SequenceForUpdate()
			if err != nil {
				t.Fatal(err)
			}
			for _, num := range []string{"1", "2"} {
				if num == "2" && !tc.mythos2 {
					continue
				}
				if _, err := cvp.Record(sw.BackupDir(), store.CVPKey(data, num), cvp.Result{Status: cvp.Granted, Models: []string{fixtureMythosModel}, CheckedAt: sw.Clk.Now()}); err != nil {
					t.Fatal(err)
				}
			}
			startResolve = func(name string) (string, error) { return "/fixture/" + name, nil }
			want := []string{"--model", fixtureMythosModel}
			msg := expectStartCode(t, 23, append([]string{"--", "claude"}, want...)...)
			if !strings.HasPrefix(msg, tc.notice) || child.execs != 1 || !slices.Equal(child.args[1:], want) {
				t.Fatalf("notice %q, %d launches, native arguments %q; want %q", msg, child.execs, child.args, tc.notice)
			}
			if live := defaultLive(t, sw); !strings.Contains(live, tc.live) {
				t.Fatalf("default login holds %q, want %s", live, tc.live)
			}
		})
	}
}

func TestDefaultOnlyQuotaRequiresAVerifiedEligibleLogin(t *testing.T) {
	for _, state := range []string{"other account", "disabled", "allocated to Opus", "no Mythos", "signed out", "dead refresh", "external command"} {
		t.Run(state, func(t *testing.T) {
			sw, child := fableStartLogin(t, fableTickFixture{def: "1", off: true, usage: map[string][3]float64{"1": {10, 100, 25}}})
			setRecord(t, sw, "1", store.MythosMarkKey, state != "no Mythos")
			account := ""
			switch state {
			case "other account":
				account = "2"
			case "disabled":
				setRecord(t, sw, "1", "disabled", true)
			case "allocated to Opus":
				setRecord(t, sw, "1", store.ModelsKey, []string{"opus"})
			case "signed out":
				writeFile(t, filepath.Join(sw.DefaultProfileDir(), ".credentials.json"), "{}")
			case "dead refresh":
				editUsageRow(t, sw, "1", func(row map[string]any) { row["authDeadStrikes"] = 1 })
			case "external command":
				startResolve = func(name string) (string, error) { return "/fixture/" + name, nil }
				args := []string{"fixture-tool", "--model", fixtureMythosModel}
				expectStartCode(t, 23, append([]string{"--"}, args...)...)
				if !slices.Equal(child.args, args) {
					t.Fatalf("external command arguments %q", child.args)
				}
				return
			}
			if p, err := locateMythosLogin(sw.BackupDir(), mythosFamily, account, ""); p.onDefault {
				t.Fatalf("unexpected default login: %+v, %v", p, err)
			}
		})
	}
}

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
			if msg := expectStartCode(t, 23, "--mythos"); msg != noRoomNotice || rec.execs != 1 {
				t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, noRoomNotice)
			}
		})
	}
	// No usage row is room, as start's ranking reads an unknown row.
	t.Run("the default login's account has no usage row", func(t *testing.T) {
		sw, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		editUsageRow(t, sw, "1", nil)
		if msg := expectStartCode(t, 23, "--mythos"); msg != "tycswap start: No Mythos login has room; starting on the default login, Account-1.\n" || rec.execs != 1 {
			t.Fatalf("notice %q, %d launches", msg, rec.execs)
		}
	})
	// A start inside a Fable session inherits the Fable store's variable:
	// the fallback runs on the default login all the same.
	t.Run("an inherited Fable store variable", func(t *testing.T) {
		_, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		t.Setenv(secureStorageEnv, paths.FableStoreDir(paths.GetBackupRoot()))
		if msg := expectStartCode(t, 23, "--mythos"); msg != "tycswap start: No Mythos login has room; starting on the default login, Account-1.\n" {
			t.Fatalf("notice %q", msg)
		}
		assertNativeStore(t, rec.env, "")
	})
	for name, edit := range map[string]func(row map[string]any){
		// Only the default credential's account is asked, never another login.
		"its refresh token is dead": func(row map[string]any) { row["authDeadStrikes"] = 1 },
	} {
		t.Run("the default login's account: "+name, func(t *testing.T) {
			sw, rec, set := noMythosRoom(t)
			set("1", store.MythosMarkKey, true)
			editUsageRow(t, sw, "1", edit)
			if msg := expectStartCode(t, 23, "--mythos"); msg != noRoomNotice || rec.execs != 1 {
				t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, noRoomNotice)
			}
		})
	}
	// A default credential rotated since its backup, with no chain record or
	// profile naming it: only ~/.claude.json names Account-1, which is no
	// evidence of whose login it is.
	t.Run("the default login's account is known only from the config", func(t *testing.T) {
		sw, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		writeFile(t, filepath.Join(sw.Home, ".claude", ".credentials.json"), dryCreds("at-rotated", "rt-rotated"))
		const spent = "tycswap start: Starting on start login Account-2, which is at its limit: " + noRoomReason
		if msg := expectStartCode(t, 23, "--mythos"); !strings.HasPrefix(msg, spent) || rec.execs != 1 {
			t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, spent)
		}
		assertNativeStore(t, rec.env, store.MythosLoginDir(sw.BackupDir(), fableEmail("2"), ""))
	})
	t.Run("the default login's account has no Mythos room", func(t *testing.T) {
		sw, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		writeMythosTestUsage(t, sw, "1", 100, 100, lateMythosReset, lateMythosReset)
		if msg := expectStartCode(t, 23, "--mythos"); msg != noRoomNotice || rec.execs != 1 {
			t.Fatalf("notice %q, %d launches; want %q", msg, rec.execs, noRoomNotice)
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
			// Account-1's backup holds the default login: its credential names it.
			data, err := sw.SequenceForUpdate()
			if err != nil {
				t.Fatal(err)
			}
			_, email, _, _ := sw.ResolveAccountFrom(data, "1")
			live, _, err := sw.Creds.ReadActive()
			if err != nil || sw.Store.WriteAccountCredentials("1", email, live) != nil {
				t.Fatalf("the default login into Account-1's backup: %v", err)
			}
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
	// A linked resume off its spent recorded login takes the fallback as a
	// fresh start does; a direct launch stays on that login.
	t.Run("a resume off its spent recorded login", func(t *testing.T) {
		sw, rec, set := noMythosRoom(t)
		set("1", store.MythosMarkKey, true)
		recordedMythosSession(t, store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), ""))
		resume := []string{"--", "claude", "--resume", startLoginSession, "--model", fixtureMythosModel}
		if msg := expectStartCode(t, 23, resume...); msg != "tycswap start: No Mythos login has room; starting on the default login, Account-1.\n" || rec.execs != 1 {
			t.Fatalf("linked resume: notice %q, %d launches", msg, rec.execs)
		}
		assertNativeStore(t, rec.env, "")
		links := filepath.Join(sw.BackupDir(), "links")
		if err := os.Chmod(links, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(links, 0700) })
		const direct = "tycswap start: Starting on Account-3's Mythos login, which is at its limit: " + noRoomReason + ".\n"
		if msg := expectStartCode(t, 23, resume...); !strings.HasSuffix(msg, direct) || rec.execs != 2 {
			t.Fatalf("direct launch: notice %q, %d launches; want %q", msg, rec.execs, direct)
		}
		if got := envValue(rec.env, secureStorageEnv); got != store.MythosLoginDir(sw.BackupDir(), fableEmail("3"), "") {
			t.Fatalf("direct launch on %q", got)
		}
	})
}
