//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/trayview"
)

// listText is what `tycswap list` prints; it writes to the process's stdout.
func listText(t *testing.T) string {
	t.Helper()
	out, err := os.Create(filepath.Join(t.TempDir(), "list"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	prev := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = prev }()
	if code, _, errb := runCLI(t, []string{"list"}, false, false); code != 0 {
		t.Fatalf("list: %d %s", code, errb)
	}
	return readOrAbsent(t, out.Name())
}

// lineOf is the line of text that names account num, "" for none.
func lineOf(text, num string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, fableEmail(num)) {
			return line
		}
	}
	return ""
}

func jsonRows(t *testing.T, argv ...string) map[string]map[string]any {
	t.Helper()
	code, out, errb := runCLI(t, argv, false, false)
	var doc struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(out), &doc); code != 0 || err != nil {
		t.Fatalf("%v: %d %s %v", argv, code, errb, err)
	}
	rows := map[string]map[string]any{}
	for _, row := range doc.Accounts {
		rows[fmt.Sprint(row["number"])] = row
	}
	return rows
}

func fableStatus(row map[string]any) any {
	logins, _ := row["logins"].(map[string]any)
	fable, _ := logins["fable"].(map[string]any)
	return fable["status"]
}

// Every surface shows the one Fable answer and its reason, for accounts
// without a Fable login: 2, 3 and 7 run Fable by plan (3 also forced, 7
// disabled), 4 by a force over a list that says no, 10 by a force over a plan
// that says no; 5 runs none by plan, 9 by its list, 6 is unknown, 8 is an
// API-key account.
func TestEverySurfaceShowsTheOneFableAnswer(t *testing.T) {
	usage := map[string][3]float64{}
	nums := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}
	for _, num := range nums {
		usage[num] = [3]float64{5, 20, 10}
	}
	sw, _ := fableTickFixture{def: "1", live: "1", logins: []string{"1"}, accounts: nums, usage: usage}.build(t)
	for num, kv := range map[string][]any{
		"2":  {"plan", "Ultra", store.FableMarkKey, false},
		"3":  {"plan", "Max"},
		"4":  {"plan", "Pro"},
		"5":  {"plan", "Pro", store.FableMarkKey, false},
		"6":  {"plan", "", store.FableMarkKey, false},
		"7":  {"plan", "Ultra", store.FableMarkKey, false, "disabled", true},
		"8":  {"kind", "api_key"},
		"9":  {"plan", "Max", store.FableMarkKey, false},
		"10": {"plan", "Pro"},
	} {
		setRecord(t, sw, num, kv...)
	}
	recordModelList(t, sw, "4", []string{"claude-opus-5-5"})
	recordModelList(t, sw, "9", []string{"claude-opus-5-5"})

	text := listText(t)
	list, cvp, logins := jsonRows(t, "list", "--json"), jsonRows(t, "cvp", "--json"), jsonRows(t, "login", "--list", "--json")
	_, cvpText, _ := runCLI(t, []string{"cvp"}, false, false)
	_, loginText, _ := runCLI(t, []string{"login", "--list"}, false, false)
	_, modelsText, _ := runCLI(t, []string{"models", "--list"}, false, false)
	srv := serveFableDashboard(t, sw)
	status, body := srv.call("GET", "/api/state")
	var st trayview.State
	if err := json.Unmarshal(body, &st); status != 200 || err != nil {
		t.Fatalf("state: %d %v", status, err)
	}
	state := map[string]map[string]any{}
	for _, row := range st.Accounts {
		state[fmt.Sprint(row["number"])] = row
	}
	menu := map[string]string{}
	for _, a := range reporting.Snapshot(sw.Store, map[string]bool{}).Accounts {
		menu[a.Number] = menuAccountLabel(a)
	}
	sh, _, _ := newTestShell(t)
	panel := sh.panelAt(st, sw.Clk.Now())

	for _, tc := range []struct {
		num, by, cvp, login string
		runs                bool
	}{
		{"2", store.FableByPlan, "Fable: yes, plan Ultra", reporting.LoginNone, true},
		{"3", store.FableByPlan, "Fable: yes, plan Max", reporting.LoginNone, true},
		{"4", store.FableByForced, "Fable: yes, forced", reporting.LoginNone, true},
		{"5", store.FableByPlan, "Fable: no, plan Pro", reporting.LoginNotApplicable, false},
		{"6", store.FableUnknown, "Fable: unknown", reporting.LoginNotApplicable, false},
		{"7", store.FableByPlan, "Fable: yes, plan Ultra", reporting.LoginNone, true},
		{"8", store.FableAPIKey, "Fable: no, API key", reporting.LoginNotApplicable, false},
		{"9", store.FableByCatalog, "Fable: no", reporting.LoginNotApplicable, false},
		{"10", store.FableByForced, "Fable: yes, forced", reporting.LoginNone, true},
	} {
		t.Run("Account-"+tc.num, func(t *testing.T) {
			var capable any
			if tc.runs {
				capable = true
			}
			for name, row := range map[string]map[string]any{"list --json": list[tc.num], "the dashboard state": state[tc.num]} {
				if row["fableCapable"] != capable || row["fableBy"] != tc.by {
					t.Errorf("%s: fableCapable %v by %v, want %v by %s", name, row["fableCapable"], row["fableBy"], capable, tc.by)
				}
				if got := fableStatus(row); got != tc.login {
					t.Errorf("%s: Fable login %v, want %s", name, got, tc.login)
				}
				if share, _ := row["opusShare"].(map[string]any); (share["window"] == "Fable") != tc.runs {
					t.Errorf("%s: opusShare %v, want Fable counted %v", name, row["opusShare"], tc.runs)
				}
			}
			if row := cvp[tc.num]; row["fable"] != tc.runs || row["fableBy"] != tc.by {
				t.Errorf("cvp --json: fable %v by %v", row["fable"], row["fableBy"])
			}
			if got := fableStatus(logins[tc.num]); got != tc.login {
				t.Errorf("login --list --json: Fable login %v, want %s", got, tc.login)
			}
			if line := lineOf(loginText, tc.num); !strings.Contains(line, "Fable: "+tc.login) {
				t.Errorf("login --list: %q, want Fable: %s", line, tc.login)
			}
			if line := lineOf(cvpText, tc.num); !strings.HasSuffix(line, tc.cvp) {
				t.Errorf("cvp: %q, want %s", line, tc.cvp)
			}
			if line := lineOf(modelsText, tc.num); line == "" || strings.Contains(line, "forced: fable") != (tc.by == store.FableByForced) {
				t.Errorf("models --list: %q", line)
			}
			for name, line := range map[string]string{"list": lineOf(text, tc.num), "the menu row": menu[tc.num]} {
				if line == "" || strings.Contains(line, "(Fable)") != tc.runs {
					t.Errorf("%s: %q, want (Fable) %v", name, line, tc.runs)
				}
			}
			row := rowByID(t, panel, "claude:"+tc.num)
			if cell := cellsOf(panel, row)["model:Fable"]; cell.Absent != (!tc.runs && tc.by != store.FableUnknown) {
				t.Errorf("the tray panel's Fable cell %+v", cell)
			}
			if tag := row.Tag; strings.Contains(tag, "runs Fable") != tc.runs {
				t.Errorf("the tray panel's tag %q", tag)
			}
			if items := gaugeGroup([]map[string]any{state[tc.num]}, nil, "all", "Accounts"); len(items) != 1 || strings.Contains(items[0].Sub, "runs Fable") != tc.runs {
				t.Errorf("the tray menu: %+v", items)
			}
		})
	}
}
