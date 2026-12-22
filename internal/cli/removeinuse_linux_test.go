//go:build linux

package cli

import (
	"encoding/json"
	"net/http"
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
