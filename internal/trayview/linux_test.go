//go:build linux

package trayview

import "testing"

func TestLinuxOnlyTrayviewMethods(t *testing.T) {
	if (AuthOverridesView{}).Any() || !(AuthOverridesView{Env: []string{"ANTHROPIC_API_KEY"}}).Any() {
		t.Fatalf("AuthOverridesView.Any unexpected result")
	}
	al := AccountLogins{
		Default: LoginState{Lineage: LineageDefault, Status: LoginOK},
		Fable:   LoginState{Lineage: LineageFable, Status: LoginSignInAgain, Needed: true},
		Mythos:  LoginState{Lineage: LineageMythos, Status: LoginNone},
	}
	if al.Of(LineageFable).Status != LoginSignInAgain || al.Of(LineageMythos).Status != LoginNone || al.Of(LineageDefault).Status != LoginOK {
		t.Fatalf("AccountLogins.Of unexpected result")
	}
	if got := al.Fable.Remedy("2"); got != "tycswap login 2" {
		t.Fatalf("Fable.Remedy = %q", got)
	}
	if got := al.Mythos.Remedy("2"); got != "tycswap login 2 --lineage mythos" {
		t.Fatalf("Mythos.Remedy = %q", got)
	}
	if ClassSession.Name() != FiveHourLabel || ClassModel.Name() != "model" || ClassWeek.Name() != SevenDayLabel {
		t.Fatalf("Class.Name unexpected result")
	}
}
