//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/trayview"
)

// disabledRows is list's line, list --json's row and the dashboard state's
// row of account num.
func disabledRows(t *testing.T, sw *core.Switcher, num string) (line string, list, state map[string]any) {
	t.Helper()
	line, list = lineOf(listText(t), num), jsonRows(t, "list", "--json")[num]
	code, body := serveFableDashboard(t, sw).call("GET", "/api/state")
	var st trayview.State
	if err := json.Unmarshal(body, &st); code != 200 || err != nil {
		t.Fatalf("state: %d %v", code, err)
	}
	for _, row := range st.Accounts {
		if fmt.Sprint(row["number"]) == num {
			state = row
		}
	}
	return line, list, state
}

func TestRowsSayWhatStillUsesADisabledAccount(t *testing.T) {
	for name, tc := range map[string]struct {
		num      string
		setup    func(t *testing.T, sw *core.Switcher, mythos string)
		by       string
		sessions float64
	}{
		"the default login":                {num: "1", by: "the default login"},
		"the Fable store and two sessions": {num: "2", by: "the Fable store and 2 sessions on its Mythos login", sessions: 2, setup: bindTwoOnMythos},
		"nothing":                          {num: "3"},
		"one session on the Mythos login": {num: "3", by: "1 session on its Mythos login", sessions: 1, setup: func(t *testing.T, sw *core.Switcher, mythos string) {
			bindTickSession(t, sw, tickSessionC, "opus", mythos)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			sw, _ := fableTickFixture{def: "1", live: "2", logins: []string{"2", "3"}, off: true}.build(t)
			two, three := addMythosTestLogins(t, sw)
			if tc.setup != nil {
				tc.setup(t, sw, map[string]string{"2": two, "3": three}[tc.num])
			}
			setRecord(t, sw, tc.num, "disabled", true)
			line, list, state := disabledRows(t, sw, tc.num)
			want := "(disabled)"
			var by any
			if tc.by != "" {
				want, by = "(disabled, still in use by "+tc.by+")", tc.by
			}
			if !strings.Contains(line, want) {
				t.Errorf("list: %q, want %q in it", line, want)
			}
			for surface, row := range map[string]map[string]any{"list --json": list, "the dashboard state": state} {
				if row["disabled"] != true || row["mythosSessions"] != tc.sessions {
					t.Errorf("%s: disabled %v, mythosSessions %v, want true and %v", surface, row["disabled"], row["mythosSessions"], tc.sessions)
				}
			}
			if state["stillInUseBy"] != by {
				t.Errorf("the dashboard state: stillInUseBy %v, want %v", state["stillInUseBy"], by)
			}
			enabled, list, state := disabledRows(t, sw, "4")
			_, inList := list["mythosSessions"]
			_, inState := state["mythosSessions"]
			if strings.Contains(enabled, "disabled") || inList || inState || state["stillInUseBy"] != nil {
				t.Errorf("an enabled account: %q %v %v", enabled, list, state)
			}
		})
	}
}

func bindTwoOnMythos(t *testing.T, sw *core.Switcher, mythos string) {
	bindTickSession(t, sw, tickSessionA, "mythos", mythos)
	bindTickSession(t, sw, tickSessionB, "opus", mythos)
}
