//go:build linux

package cli

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	codexauth "github.com/tyclab/tycswap/internal/codex/authfile"
	"github.com/tyclab/tycswap/internal/paths"
)

// A provider's entries show only on a box that has it: its CLI on the PATH, its login folder, or accounts tycswap stores for it.
func TestMenuShowsOnlyPresentProviders(t *testing.T) {
	cleanHome(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	menuProviders = diskMenuProviders
	sections := func() (labels []string) {
		for _, item := range menuTopItems("tycswap", nil) {
			labels = append(labels, item.section)
		}
		return labels
	}
	commands := func(provider string) (n int) {
		for _, a := range menuCommandActions() {
			if menuCommandProvider(a.command) == provider {
				n++
			}
		}
		return n
	}
	if got := strings.Join(sections(), ","); got != "auto,dashboards,update,commands" {
		t.Fatalf("no provider present: sections = %s", got)
	}
	if commands("claude")+commands("codex")+commands("agy") != 0 {
		t.Fatal("All commands offers a provider that is not present")
	}

	if err := os.MkdirAll(codexauth.Home(), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sections(), ","); got != "accounts,switch,add,manage,auto,transfer,dashboards,update,commands" {
		t.Fatalf("Codex only: sections = %s", got)
	}
	if commands("claude") != 0 || commands("agy") != 0 || commands("codex") == 0 {
		t.Fatalf("Codex only: claude %d, codex %d, agy %d rows", commands("claude"), commands("codex"), commands("agy"))
	}
	if top := menuTopItems("tycswap", nil); top[0].hint != "codex list" || top[2].hint != "codex" {
		t.Fatalf("Codex only: hints %q, %q name an absent provider", top[0].hint, top[2].hint)
	}

	writeFile(t, filepath.Join(paths.GetBackupRoot(), "sequence.json"), `{"accounts":{"1":{"email":"a@example.com"}}}`)
	if got := strings.Join(sections(), ","); !strings.Contains(got, "start,login") || !strings.Contains(got, "sessions") {
		t.Fatalf("a stored Claude account: sections = %s", got)
	}
	if commands("claude") == 0 || commands("agy") != 0 {
		t.Fatalf("Claude and Codex: claude %d, agy %d rows", commands("claude"), commands("agy"))
	}
	if slices.ContainsFunc(menuCommandActions(), func(a menuAction) bool { return a.command == "agy --help" }) {
		t.Fatal("agy --help without Agy")
	}

	// An installed CLI that never ran counts too.
	agy := "agy"
	if runtime.GOOS == "windows" {
		agy += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, agy), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if commands("agy") == 0 || !slices.ContainsFunc(menuCommandActions(), func(a menuAction) bool { return a.command == "agy --help" }) {
		t.Fatal("agy on the PATH: no Agy rows in All commands")
	}
}

// diskMenuProviders is the detection itself, kept before TestMain replaces it.
var diskMenuProviders = menuProviders

// With one provider present, import and export ask no "Which accounts?".
func TestMenuMoveAccountsSkipsTheOnlyProviderChoice(t *testing.T) {
	cleanHome(t)
	menuProviders = func() menuPresence { return menuPresence{codex: true} }
	offered := menuScript(t)
	menuMoveAccounts(ioStreams{out: io.Discard, err: io.Discard}, true)
	if _, asked := offered["Which accounts?"]; asked || !slices.Contains(offered["Export which accounts?"], "All Codex accounts") {
		t.Fatalf("offered = %v", offered)
	}
}

// Only Claude's export takes --full, also on a box where Codex is the first provider.
func TestMenuExportOffersFullOnlyForClaude(t *testing.T) {
	cleanHome(t)
	menuProviders = func() menuPresence { return menuPresence{codex: true, agy: true} }
	for _, provider := range []string{"codex", "agy"} {
		dest := filepath.Join(t.TempDir(), "accounts.tycswap")
		commands := workflowCommands(t)
		offered := menuScript(t, map[string]string{"codex": "Codex", "agy": "Agy"}[provider], "All", dest, "Continue")
		menuMoveAccounts(ioStreams{out: io.Discard, err: io.Discard}, true)
		if _, asked := offered["Export what?"]; asked {
			t.Fatalf("%s export offered Claude's --full", provider)
		}
		if want := [][]string{{provider, "export", dest}}; !reflect.DeepEqual(*commands, want) {
			t.Fatalf("%s export ran %v, want %v", provider, *commands, want)
		}
	}
}

// Each provider's CLI, under the name tycswap runs, makes it present on its own.
func TestMenuCountsEachInstalledCLI(t *testing.T) {
	for _, name := range []string{"claude", "codex", "agy"} {
		t.Run(name, func(t *testing.T) {
			cleanHome(t)
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			file := name
			if runtime.GOOS == "windows" {
				file += ".exe"
			}
			if err := os.WriteFile(filepath.Join(bin, file), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			got := diskMenuProviders()
			want := menuPresence{claude: name == "claude", codex: name == "codex", agy: name == "agy"}
			if got != want {
				t.Fatalf("only %s on the PATH: presence = %+v", name, got)
			}
		})
	}
}
