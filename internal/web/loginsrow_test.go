package web

import (
	"encoding/json"
	"testing"

	"github.com/tyclab/tycswap/internal/reporting"
)

// A Claude row carries its three logins as the login model reads them, a
// needed one marked (DESIGN A137); a Codex row carries none.
func TestStateRowCarriesTheLogins(t *testing.T) {
	logins := reporting.AccountLogins{
		Default: reporting.LoginState{Lineage: reporting.LineageDefault, Status: reporting.LoginSignInAgain, Needed: true},
		Fable:   reporting.LoginState{Lineage: reporting.LineageFable, Status: reporting.LoginInUse},
		Mythos:  reporting.LoginState{Lineage: reporting.LineageMythos, Status: reporting.LoginNotApplicable},
	}
	row := accountRow(reporting.AccountSnapshot{Number: "2", Email: "b@example.com", Kind: "oauth", Logins: &logins})
	raw, err := json.Marshal(row["logins"])
	if err != nil {
		t.Fatal(err)
	}
	want := `{"default":{"needed":true,"status":"sign in again"},"fable":{"status":"in use"},"mythos":{"status":"not applicable"}}`
	if string(raw) != want {
		t.Fatalf("logins %s, want %s", raw, want)
	}
	if codex := accountRow(reporting.AccountSnapshot{Number: "1", Provider: reporting.ProviderCodex}); codex["logins"] != nil {
		t.Fatalf("a Codex row carries logins: %v", codex["logins"])
	}
}
