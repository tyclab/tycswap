//go:build linux

package web

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/reporting"
)

// A Claude row carries its three logins as the login model reads them, a
// needed one marked, a known end dated and a rejected or ended default login named; a Codex row carries none.
func TestStateRowCarriesTheLogins(t *testing.T) {
	rejected, ended := true, false
	logins := reporting.AccountLogins{
		Default: reporting.LoginState{Lineage: reporting.LineageDefault, Status: reporting.LoginSignInAgain, Needed: true, Rejected: &rejected, Ended: &ended},
		Fable:   reporting.LoginState{Lineage: reporting.LineageFable, Status: reporting.LoginInUse, Needed: true, SignInEnds: time.Date(2026, 12, 17, 16, 29, 12, 0, time.UTC)},
		Mythos:  reporting.LoginState{Lineage: reporting.LineageMythos, Status: reporting.LoginNotApplicable},
	}
	row := accountRow(reporting.AccountSnapshot{Number: "2", Email: "b@example.com", Kind: "oauth", Logins: &logins})
	raw, err := json.Marshal(row["logins"])
	if err != nil {
		t.Fatal(err)
	}
	want := `{"default":{"ended":false,"needed":true,"rejected":true,"status":"sign in again"},"fable":{"needed":true,"signInEnds":"2026-12-17T16:29:12Z","status":"in use"},"mythos":{"status":"not applicable"}}`
	if string(raw) != want {
		t.Fatalf("logins %s, want %s", raw, want)
	}
	if codex := accountRow(reporting.AccountSnapshot{Number: "1", Provider: reporting.ProviderCodex}); codex["logins"] != nil {
		t.Fatalf("a Codex row carries logins: %v", codex["logins"])
	}
}
