//go:build linux

package groups

import (
	"testing"
)

func TestPlanRunsFable(t *testing.T) {
	for _, tc := range []struct {
		plan        string
		known, runs bool
	}{
		{"ultra", true, true},
		{" Ultra ", true, true},
		{"max", true, true},
		{"max_5x", true, true},
		{"max_20x", true, true},
		{"pro", true, false},
		{" Pro ", true, false},
		{"free", true, false},
		{"FREE", true, false},
		{"team", false, false},
		{"", false, false},
	} {
		if known, runs := PlanRunsFable(tc.plan); known != tc.known || runs != tc.runs {
			t.Errorf("PlanRunsFable(%q) = %v, %v, want %v, %v", tc.plan, known, runs, tc.known, tc.runs)
		}
	}
}

func TestModelGuardRefusesUnknownAndCrossGroupModels(t *testing.T) {
	for _, model := range []string{"opus", "sonnet", "haiku", "default", "", "fable; command", "claude-fable-5-1\ncommand"} {
		if err := CheckModel(Fable, model); err == nil {
			t.Fatalf("Fable group accepted %q", model)
		}
	}
	for _, model := range []string{"opus", "claude-opus-5-5", "sonnet", "haiku"} {
		if err := CheckModel(Opus, model); err != nil {
			t.Fatal(err)
		}
	}
	if err := CheckModel(Opus, "claude-fable-5-1"); err == nil {
		t.Fatal("Opus group accepted Fable")
	}
}
