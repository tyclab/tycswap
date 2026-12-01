package store

import (
	"encoding/json"
	"testing"
)

func TestStartLoginFromOnlyAcceptsBooleanTrue(t *testing.T) {
	for _, value := range []string{"true", "false", "null", `"true"`, "1", "[]", "{}"} {
		data := &SequenceData{Accounts: map[string]json.RawMessage{"1": json.RawMessage(`{"startLogin":` + value + `}`)}}
		if got := StartLoginFrom(data, "1"); got != (value == "true") {
			t.Fatalf("%s = %v", value, got)
		}
	}
	if StartLoginFrom(nil, "1") || StartLoginFrom(&SequenceData{}, "1") {
		t.Fatal("absent record marked")
	}
}

// Only a boolean is an explicit Mythos mark, either way (DESIGN A106, A136);
// anything else leaves the answer to the model catalog.
func TestMythosMarkFromOnlyAcceptsABoolean(t *testing.T) {
	s := &Store{backupDir: t.TempDir()}
	for _, value := range []string{"true", "false", "null", `"true"`, "1", "[]", "{}"} {
		data := &SequenceData{Accounts: map[string]json.RawMessage{"1": json.RawMessage(`{"email":"a@example.com","mythos":` + value + `}`)}}
		got, set := MythosMarkFrom(data, "1")
		if got != (value == "true") || set != (value == "true" || value == "false") {
			t.Fatalf("%s = %v, %v", value, got, set)
		}
		want := MythosAnswer{}
		if set {
			want = MythosAnswer{Allowed: got, By: MythosByMark}
		}
		if answer := s.MythosEntitlement(data, "1"); answer != want {
			t.Fatalf("%s: entitlement %+v, want %+v", value, answer, want)
		}
	}
	if _, set := MythosMarkFrom(nil, "1"); set || s.MythosFor(&SequenceData{}, "1") {
		t.Fatal("absent record marked")
	}
}
