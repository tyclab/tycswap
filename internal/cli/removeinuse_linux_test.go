//go:build linux

package cli

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/tui"
)

// The command, the dashboard and the terminal UI refuse with the same sentence.
// The terminal menu runs the command.
func TestEverySurfaceRefusesTheRemovalOfALoginInUse(t *testing.T) {
	t.Run("command", func(t *testing.T) {
		sw, from, _ := mythosTickFixture(t, 20, 30, true)
		link := bindTickSession(t, sw, tickSessionA, "mythos", from)
		if code, _, said := runHuman(t, "remove", "2"); code != 1 || !strings.Contains(said, inUseSentence) {
			t.Errorf("exit %d: %q, want %q", code, said, inUseSentence)
		}
		requireLinkTarget(t, link, from)
	})
	t.Run("dashboard", func(t *testing.T) {
		sw, from, _ := mythosTickFixture(t, 20, 30, true)
		bindTickSession(t, sw, tickSessionA, "mythos", from)
		status, body := serveFableDashboard(t, sw).call(http.MethodPost, "/api/accounts/claude:2/remove")
		var said struct{ Error string }
		if err := json.Unmarshal(body, &said); err != nil || status < 400 || said.Error != inUseSentence {
			t.Errorf("%d %s, want %q", status, body, inUseSentence)
		}
	})
	t.Run("terminal UI", func(t *testing.T) {
		sw, from, _ := mythosTickFixture(t, 20, 30, true)
		bindTickSession(t, sw, tickSessionA, "mythos", from)
		prev := tuiRun
		t.Cleanup(func() { tuiRun = prev })
		tuiRun = func(f tui.Facade, _ string, _ ...tui.Option) int {
			if err := f.RemoveAccount("2", true); err == nil || err.Error() != inUseSentence {
				t.Errorf("RemoveAccount = %v, want %q", err, inUseSentence)
			}
			return 0
		}
		runTUI(sw, "")
	})
}

var inUseSentence = "Account-2 (" + fableEmail("2") + ") is in use: its Mythos login by session " + tickSessionA +
	". Nothing was removed. First end the sessions on its Mythos login or move them (tycswap use). Then retry tycswap remove 2."

// With the active account removed and another one in the configuration file, as
// a Fable session leaves it, a switch that stays names no account.
func TestASwitchThatStaysWithoutAnActiveAccount(t *testing.T) {
	sw, _ := (fableTickFixture{def: "1", live: "2", off: true, logins: []string{"1", "2", "3"},
		usage: map[string][3]float64{"1": {10, 20, 30}, "2": {100, 100, 100}, "3": {100, 100, 100}, "4": {100, 100, 100}}}).build(t)
	setRecord(t, sw, "4", "kind", "api_key")
	if err := sw.RemoveAccount("1", true); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(sw.Home, ".claude.json"), `{"oauthAccount":{"emailAddress":"`+fableEmail("3")+`","organizationUuid":""}}`)
	if code, out, msg := runHuman(t, "switch", "--strategy", "best"); code != 0 ||
		!strings.Contains(out, "Current account usage is unavailable — staying on the current login. Run") {
		t.Errorf("best: exit %d: %s%s", code, out, msg)
	}
	code, out, msg := runHuman(t, "switch", "--strategy", "next-available", "--json")
	var got struct{ Reason, Message string }
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || got.Reason != "candidates-exhausted" ||
		!strings.HasSuffix(got.Message, " — staying on the current login.") {
		t.Errorf("next-available: exit %d: %s%s", code, out, msg)
	}
}
