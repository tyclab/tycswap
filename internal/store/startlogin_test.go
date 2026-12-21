//go:build linux

package store

import (
	"encoding/json"
	"testing"
)

// Only a boolean true under noStart on an OAuth entry is the mark.
func TestNoStartFromOnlyAcceptsBooleanTrue(t *testing.T) {
	for _, value := range []string{"true", "false", "null", `"true"`, "1", "[]", "{}"} {
		data := &SequenceData{Accounts: map[string]json.RawMessage{
			"1": json.RawMessage(`{"noStart":` + value + `}`),
			"2": json.RawMessage(`{"kind":"api_key","noStart":` + value + `}`),
		}}
		if got := NoStartFrom(data, "1"); got != (value == "true") {
			t.Fatalf("%s = %v", value, got)
		}
		if NoStartFrom(data, "2") || IsStartAccountFrom(data, "2") {
			t.Fatalf("API-key entry with noStart %s read as marked or as a start account", value)
		}
	}
	if NoStartFrom(nil, "1") || NoStartFrom(&SequenceData{}, "1") {
		t.Fatal("absent record marked")
	}
}

// Only a boolean true under the mythos key forces Mythos: a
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

// Every hint that names --force builds it here and names the whole set to
// keep: --force sets what is forced.
func TestForceCommandKeepsTheOtherForce(t *testing.T) {
	data := &SequenceData{Sequence: []int{1, 2, 3}, Accounts: map[string]json.RawMessage{
		"1": json.RawMessage(`{"email":"a@example.com"}`),
		"2": json.RawMessage(`{"email":"b@example.com","fableContinue":true}`),
		"3": json.RawMessage(`{"email":"c@example.com","mythos":true,"fableContinue":false}`),
	}}
	for _, tc := range []struct{ num, family, want string }{
		{"1", ForceMythos, "tycswap models 1 --force mythos"},
		{"2", ForceMythos, "tycswap models 2 --force mythos,fable"},
		{"2", ForceFable, "tycswap models 2 --force fable"},
		{"3", ForceFable, "tycswap models 3 --force mythos,fable"},
		{"", ForceMythos, "tycswap models ID --force mythos, or --force mythos,fable for an account forced to Fable"},
		{"", ForceFable, "tycswap models ID --force fable, or --force mythos,fable for an account forced to Mythos"},
	} {
		if got := ForceCommand(data, tc.num, tc.family); got != tc.want {
			t.Errorf("ForceCommand(%q, %s) = %q, want %q", tc.num, tc.family, got, tc.want)
		}
	}
	if got := ForceCommand(&SequenceData{Sequence: []int{1}, Accounts: map[string]json.RawMessage{"1": json.RawMessage(`{}`)}}, "", ForceMythos); got != "tycswap models ID --force mythos" {
		t.Errorf("no account forced: %q", got)
	}
	if got := ForceCommand(nil, "", ForceFable); got != "tycswap models ID --force fable" {
		t.Errorf("no roster: %q", got)
	}
}
