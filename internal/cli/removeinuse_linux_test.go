//go:build linux

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/tui"
)

// Every way to remove an account gives the refusal with the same sentence.
func TestEverySurfaceRefusesTheRemovalOfALoginInUse(t *testing.T) {
	for name, remove := range map[string]func(t *testing.T) (refused bool, said string){
		"command": func(t *testing.T) (bool, string) {
			code, _, msg := runHuman(t, "remove", "2")
			return code == 1, msg
		},
		"terminal menu": func(t *testing.T) (bool, string) {
			t.Setenv(menuActionEnv, "1")
			code, _, msg := runHuman(t, "remove", "2")
			return code == 1, msg
		},
	} {
		t.Run(name, func(t *testing.T) {
			sw, from, _ := mythosTickFixture(t, 20, 30, true)
			link := bindTickSession(t, sw, tickSessionA, "mythos", from)
			refused, said := remove(t)
			if want := inUseSentence; !refused || !strings.Contains(said, want) {
				t.Errorf("refused %v: %q, want %q", refused, said, want)
			}
			requireLinkTarget(t, link, from)
		})
	}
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
	". Nothing was removed. End what uses it first, then retry --remove-account."
