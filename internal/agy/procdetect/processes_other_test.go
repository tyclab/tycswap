//go:build !windows

package procdetect

import (
	"slices"
	"testing"
)

// ps cuts comm to the terminal's width without -ww, a long path with it.
func TestListProcessesAsksPSForFullWidth(t *testing.T) {
	orig := runCommand
	defer func() { runCommand = orig }()
	var argv []string
	runCommand = func(a ...string) (string, error) {
		argv = a
		return "1 0 agy\n", nil
	}
	if _, err := listProcesses(); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(argv, "-ww") {
		t.Fatalf("ps argv = %v, want -ww", argv)
	}
}
