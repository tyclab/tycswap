package trayview

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPlanExcludesFable(t *testing.T) {
	for _, tc := range []struct {
		plan string
		want bool
	}{
		{"pro", true},
		{" Pro ", true},
		{"FREE", true},
		{"max", false},
		{"max_20x", false},
		{"ultra", false},
		{"", false},
	} {
		if got := PlanExcludesFable(tc.plan); got != tc.want {
			t.Errorf("PlanExcludesFable(%q) = %v, want %v", tc.plan, got, tc.want)
		}
	}
}

func TestHost(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"https://api.example.com/v1", "api.example.com"},
		{"  http://localhost:8080/api  ", "localhost:8080"},
		{"://bad", ""},
		{"", ""},
	} {
		if got := Host(tc.in); got != tc.want {
			t.Errorf("Host(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMenuSectionAndSetupCommand(t *testing.T) {
	for _, valid := range []string{"main", "add", "manage", "transfer", "login", "login:1", "login:123456"} {
		if !ValidMenuSection(valid) {
			t.Errorf("ValidMenuSection(%q) = false, want true", valid)
		}
	}
	for _, invalid := range []string{"", "login:", "login:1234567", "login:abc", "other"} {
		if ValidMenuSection(invalid) {
			t.Errorf("ValidMenuSection(%q) = true, want false", invalid)
		}
	}
	if got := SetupCommand("login"); !reflect.DeepEqual(got, []string{"login"}) {
		t.Errorf("SetupCommand(login) = %v", got)
	}
	if got := SetupCommand("login:4"); !reflect.DeepEqual(got, []string{"login", "4"}) {
		t.Errorf("SetupCommand(login:4) = %v", got)
	}
	if got := SetupCommand("add"); !reflect.DeepEqual(got, []string{"menu", "add"}) {
		t.Errorf("SetupCommand(add) = %v", got)
	}
}

func TestLoginsAndMythos(t *testing.T) {
	ends := time.Date(2026, 12, 17, 16, 29, 0, 0, time.UTC)
	l := LoginState{Lineage: LineageFable, Status: LoginInUse, Needed: true, SignInEnds: ends}
	if !l.Ending() || !l.Shown() || !strings.Contains(l.Label(), "Fable login: sign-in ends ") {
		t.Fatalf("unexpected ending login: %+v label=%q", l, l.Label())
	}
	al := AccountLogins{
		Default: LoginState{Lineage: LineageDefault, Status: LoginOK},
		Fable:   l,
		Mythos:  LoginState{Lineage: LineageMythos, Status: LoginNone},
	}
	if got := al.Needed(); len(got) != 1 || got[0].Lineage != LineageFable {
		t.Fatalf("Needed() = %+v", got)
	}
	if al.Mythos.Shown() {
		t.Fatalf("unneeded LoginNone should not be Shown")
	}
	if got := LoginRemedy([]string{"2", "2"}); got != "tycswap login 2" {
		t.Errorf("LoginRemedy single = %q", got)
	}
	if got := LoginRemedy([]string{"2", "3"}); got != "tycswap login" {
		t.Errorf("LoginRemedy multiple = %q", got)
	}
	ml := &MythosLogin{Status: FableLoginOK, Live: true}
	if got := ml.Label(); got != "Mythos login: in use" {
		t.Errorf("MythosLogin.Label() = %q", got)
	}
	if got := MythosLoginLine(map[string]any{"number": 2, "email": "acct@example.com", "linkedSessions": 1}); !strings.Contains(got, "Account-2 (acct@example.com)") || !strings.Contains(got, "1 linked session") {
		t.Errorf("MythosLoginLine = %q", got)
	}
}

func TestClassOf(t *testing.T) {
	if ClassOf(FiveHourLabel) != ClassSession || ClassOf(SevenDayLabel) != ClassWeek || ClassOf("Sonnet") != ClassModel {
		t.Fatalf("unexpected ClassOf mapping")
	}
	if StateSchemaVersion != 1 || Granted != "granted" || FileFollowupNote == "" {
		t.Fatalf("unexpected constants")
	}
}
