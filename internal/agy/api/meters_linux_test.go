//go:build linux

package api

import (
	"bytes"
	"testing"
)

func TestMetersKeepEveryBucketOfEveryGroup(t *testing.T) {
	data, err := decodeJSON(bytes.NewReader([]byte(realUsageFixture)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range Meters(data) {
		got[m.Name] = m.Scope
		if m.Name == "Gemini Models/gemini-5h" && (m.DurationS != 18000 || m.Pct != 15.1 || m.ResetsAt != "2026-12-10T16:33:06+00:00") {
			t.Fatalf("gemini 5h meter = %+v", m)
		}
	}
	want := map[string]string{
		"Gemini Models/gemini-weekly": "Gemini", "Gemini Models/gemini-5h": "Gemini",
		"Claude and GPT models/3p-weekly": "Claude/GPT", "Claude and GPT models/3p-5h": "Claude/GPT",
	}
	if len(got) != len(want) {
		t.Fatalf("meters = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("meter %q scope %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}
