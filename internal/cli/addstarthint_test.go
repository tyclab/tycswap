//go:build linux

package cli

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/store"
)

// While any account carries the no-start mark, adding a new OAuth account
// prints one line naming it and tycswap start --disallow; a refresh, a move
// and a failed add print none.
func TestAddNoStartHint(t *testing.T) {
	for _, mode := range []string{"current login", "new sign-in"} {
		t.Run(mode, func(t *testing.T) {
			f := newLoginFixture(t)
			args := []string{"add"}
			if mode == "new sign-in" {
				args = append(args, "--login")
			} else {
				f.writeLive(t, "b@example.com", "test-access-b", "test-refresh-b")
			}
			check := func(want string, extra ...string) {
				t.Helper()
				code, out, errText := f.run(t, append(args, extra...)...)
				if code != 0 {
					t.Fatalf("add: %d %s %s", code, out, errText)
				}
				const command = "tycswap start --disallow "
				if want == "" {
					if strings.Contains(out+errText, command) {
						t.Errorf("unexpected no-start hint: %q", out+errText)
					}
				} else if strings.Count(out+errText, command) != 1 || !strings.Contains(out+errText, command+want) {
					t.Errorf("expected one no-start hint for slot %s, got %q", want, out+errText)
				}
			}
			check("") // New account, no marks.
			if code, _, msg := f.run(t, "start", "--disallow", "1"); code != 0 {
				t.Fatal(msg)
			}
			check("") // Refresh of the unmarked account.
			if mode == "new sign-in" {
				renewAs(t, "c@example.com")
			} else {
				f.writeLive(t, "c@example.com", "test-access-c", "test-refresh-c")
			}
			check("7", "--slot", "7")
			check("", "--slot", "9") // Moving the same identity to a new slot.
			if code, _, msg := f.run(t, "start", "--disallow", "9"); code != 0 {
				t.Fatal(msg)
			}
			check("")
			if code, out, msg := f.run(t, append(args, "--slot", "0")...); code == 0 || strings.Contains(out+msg, "tycswap start --disallow ") {
				t.Fatalf("failed add: %d %s %s", code, out, msg)
			}
		})
	}
}

// hiddenToken answers the hidden token prompt.
type hiddenToken struct{ lifecycle.StdPrompter }

func (hiddenToken) Secret(string) (string, bool) { return "sk-ant-oat01-menu-token", true }

// The terminal menu's three ways to add an account run the command, which
// prints the same line.
func TestMenuAddShowsTheNoStartHint(t *testing.T) {
	oldExec, oldPrompter := menuExecute, lifecycle.ActivePrompter
	t.Cleanup(func() { menuExecute, lifecycle.ActivePrompter = oldExec, oldPrompter })
	lifecycle.ActivePrompter = hiddenToken{}
	for _, tc := range []struct {
		name, ran string
		picks     []string
	}{
		{"sign-in", "add --login", []string{"Sign in with Claude…", "Sign in now", "Continue"}},
		{"current login", "add", []string{"Save the current Claude login…", "Save it", "Continue"}},
		{"setup token", "add-token --email c@example.com", []string{"Setup token or API key…", "Email", "c@example.com", "Enter the token", "Continue"}},
	} {
		for _, marked := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, marks exist %t", tc.name, marked), func(t *testing.T) {
				f := newLoginFixture(t)
				if marked {
					if code, _, msg := f.run(t, "start", "--disallow", "1"); code != 0 {
						t.Fatal(msg)
					}
				}
				if tc.name == "current login" {
					f.writeLive(t, "b@example.com", "test-access-b", "test-refresh-b")
				}
				menuPauses(t)
				var ran, shown string
				menuExecute = func(_ ioStreams, args ...string) int {
					ran = strings.Join(args, " ")
					code, out, errText := f.run(t, args...)
					shown = out + errText
					return code
				}
				menuScript(t, tc.picks...)
				menuAdd(ioStreams{in: strings.NewReader(""), out: io.Discard, err: io.Discard})
				sw, err := newSwitcher(store.Options{Stderr: io.Discard})
				if err != nil {
					t.Fatal(err)
				}
				if data, err := sw.ReadSequence(); err != nil || ran != tc.ran || data.Accounts["2"] == nil {
					t.Fatalf("the menu ran %q and added no Account-2: %s", ran, shown)
				}
				want := map[bool]int{true: 1}[marked]
				if strings.Count(shown, "tycswap start --disallow ") != want || strings.Count(shown, "Account-2 may start sessions; ") != want || strings.Count(shown, "tycswap start --disallow 2.") != want {
					t.Fatalf("want %d no-start lines for Account-2: %q", want, shown)
				}
			})
		}
	}
}

func TestDashboardAddCurrentShowsNoStartHint(t *testing.T) {
	f := newLoginFixture(t)
	sw, err := newSwitcher(store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := sw.SetNoStart("1", true); err != nil {
		t.Fatal(err)
	}
	f.writeLive(t, "b@example.com", "test-access-b", "test-refresh-b")
	srv := serveFableDashboard(t, sw)
	for _, refreshed := range []bool{false, true} {
		code, raw := srv.call(http.MethodPost, "/api/accounts/add")
		body := decodeJSON(t, string(raw))
		result, _ := body["result"].(map[string]any)
		message, _ := body["message"].(string) // The dashboard displays this field in its success toast.
		if code != http.StatusOK || result["number"] != "2" || result["refreshed"] != refreshed {
			t.Fatalf("save current login: %d %v", code, body)
		}
		if strings.Contains(message, "tycswap start --disallow 2") == refreshed {
			t.Errorf("refreshed %v: dashboard message %q", refreshed, message)
		}
	}
}
