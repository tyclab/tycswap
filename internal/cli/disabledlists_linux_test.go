//go:build linux

package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

func disabledListsFixture(t *testing.T, fableStore string, disabled ...string) *core.Switcher {
	t.Helper()
	sw, _ := fableTickFixture{def: "1", live: fableStore, logins: []string{"2", "3"}, off: true,
		usage: map[string][3]float64{"1": {5, 15, 25}, "2": {5, 15, 25}, "3": {5, 15, 25}}}.build(t)
	for _, num := range disabled {
		setRecord(t, sw, num, "disabled", true)
	}
	return sw
}

// lineWith is the line of text that has want, "" for none.
func lineWith(text, want string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, want) {
			return line
		}
	}
	return ""
}

func TestStatusMarksDisabledAccounts(t *testing.T) {
	for name, tc := range map[string]struct {
		disabled        []string
		active, fable   any
		activeM, fableM bool
	}{
		"none":              {},
		"the default login": {disabled: []string{"1"}, active: true, activeM: true},
		"the Fable store":   {disabled: []string{"2"}, fable: true, fableM: true},
	} {
		t.Run(name, func(t *testing.T) {
			disabledListsFixture(t, "2", tc.disabled...)
			code, out, errb := runHuman(t, "status")
			if code != 0 {
				t.Fatal(errb)
			}
			for head, want := range map[string]bool{"Status:": tc.activeM, "Fable store:": tc.fableM} {
				if line := lineWith(out, head); line == "" || strings.Contains(line, "(disabled)") != want {
					t.Errorf("status line %q, want it marked: %v", line, want)
				}
			}
			code, out, errb = runCLI(t, []string{"status", "--json"}, false, false)
			var doc struct{ Active, Fable map[string]any }
			if err := json.Unmarshal([]byte(out), &doc); code != 0 || err != nil {
				t.Fatalf("status --json: %d %s %v", code, errb, err)
			}
			if doc.Active["disabled"] != tc.active || doc.Fable["disabled"] != tc.fable {
				t.Errorf("status --json: disabled %v and %v, want %v and %v", doc.Active["disabled"], doc.Fable["disabled"], tc.active, tc.fable)
			}
		})
	}
}

func TestListsMarkDisabledAccounts(t *testing.T) {
	disabledListsFixture(t, "2", "3")
	for _, argv := range [][]string{{"login", "--list"}, {"cvp"}, {"models", "--list"}} {
		t.Run(argv[0], func(t *testing.T) {
			code, out, errb := runCLI(t, argv, false, false)
			if code != 0 {
				t.Fatal(errb)
			}
			rows := jsonRows(t, append(argv, "--json")...)
			for num, want := range map[string]any{"2": nil, "3": true} {
				if line := lineOf(out, num); line == "" || strings.Contains(line, "(disabled)") != (want == true) {
					t.Errorf("Account-%s: %q, want it marked: %v", num, line, want == true)
				}
				if got := rows[num]["disabled"]; got != want {
					t.Errorf("Account-%s: disabled %v in JSON, want %v", num, got, want)
				}
			}
		})
	}
}

func TestAutoStatusMarksDisabledAccounts(t *testing.T) {
	sw := disabledListsFixture(t, "", "3")
	if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.fableReserve", "45"); err != nil {
		t.Fatal(err)
	}
	for ready, want := range map[string]string{
		"2": "Fable store: Account-2 ready for",
		"3": "Fable store: Account-3 (disabled) ready for",
	} {
		if err := sw.Store.WriteFableParking(store.FableParking{ReadyAccount: ready, Identity: store.AccountIdentityDigest(fableEmail(ready), "")}); err != nil {
			t.Fatal(err)
		}
		code, out, errb := runCLI(t, []string{"auto", "status"}, false, false)
		if code != 0 {
			t.Fatal(errb)
		}
		if _, status, _ := runHuman(t, "status"); lineWith(status, want) == "" {
			t.Errorf("status has no line with %q:\n%s", want, status)
		}
		for _, line := range []string{want, "  Account-2: ", "  Account-3 (disabled): "} {
			if lineWith(out, line) == "" {
				t.Errorf("auto status has no line with %q:\n%s", line, out)
			}
		}
	}
}
