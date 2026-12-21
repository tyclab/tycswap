//go:build linux

package printer

import "testing"

func TestLinuxStylers(t *testing.T) {
	resetColorCache()
	ForceColor(func() {
		if got := BoldAccent("x"); got != codeBold+codeAccent+"x"+codeReset {
			t.Errorf("BoldAccent = %q", got)
		}
	})
	if got := Yellowed("y"); got != "y" {
		t.Errorf("after ForceColor, Yellowed = %q, want plain", got)
	}
	resetColorCache()
}

func TestDisplayHelpers(t *testing.T) {
	if EntrypointLabel("claude-vscode") != "VS Code" {
		t.Error("entrypoint label")
	}
	if EntrypointLabel("unknown-x") != "unknown-x" {
		t.Error("entrypoint passthrough")
	}
	if IDEShortName("Visual Studio Code") != "VS Code" {
		t.Error("ide short name")
	}
	if IDEShortName("Vim") != "Vim" {
		t.Error("ide passthrough")
	}
}

func TestFormatElapsed(t *testing.T) {
	cases := []struct {
		secondsAgo int64
		want       string
	}{
		{10, "just now"},
		{59, "just now"},
		{60, "1m ago"},
		{3599, "59m ago"},
		{3600, "1h ago"},
		{86399, "23h ago"},
		{86400, "1d ago"},
		{200000, "2d ago"},
	}
	for _, c := range cases {
		if got := FormatElapsed(float64(c.secondsAgo) + 0.9); got != c.want {
			t.Errorf("FormatElapsed(%ds) = %q, want %q", c.secondsAgo, got, c.want)
		}
	}
}
