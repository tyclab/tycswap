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

// Only a boolean true under the mythos key forces Mythos (DESIGN A138): a
// false value, written by an earlier version, and anything else decide
// nothing, so without a catalog the answer is not known.
func TestMythosForceIsOnlyABooleanTrue(t *testing.T) {
	s := &Store{backupDir: t.TempDir()}
	for _, value := range []string{"true", "false", "null", `"true"`, "1", "[]", "{}"} {
		data := &SequenceData{Accounts: map[string]json.RawMessage{"1": json.RawMessage(`{"email":"a@example.com","mythos":` + value + `}`)}}
		got, set := MythosMarkFrom(data, "1")
		if got != (value == "true") || set != (value == "true" || value == "false") || MythosForced(data, "1") != (value == "true") {
			t.Fatalf("%s = %v, %v", value, got, set)
		}
		want := MythosAnswer{}
		if value == "true" {
			want = MythosAnswer{Allowed: true, Known: true, By: MythosByForced}
		}
		if answer := s.MythosEntitlement(data, "1"); answer != want {
			t.Fatalf("%s: entitlement %+v, want %+v", value, answer, want)
		}
	}
	if _, set := MythosMarkFrom(nil, "1"); set || s.MythosFor(&SequenceData{}, "1") {
		t.Fatal("absent record forced")
	}
}
