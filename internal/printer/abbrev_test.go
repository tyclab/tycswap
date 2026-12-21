//go:build linux

package printer

import "testing"

func TestAbbreviateUnderNeedsASeparator(t *testing.T) {
	for _, tc := range []struct {
		path, home string
		sep, want  string
	}{
		{"/home/x", "/home/x", "/", "~"},
		{"/home/x/src", "/home/x", "/", "~/src"},
		{"/home/xavier", "/home/x", "/", "/home/xavier"},
		{"/home/xavier/src", "/home/x", "/", "/home/xavier/src"},
		{"/home/x/src", "/home/x/", "/", "~/src"},
		{"/other", "/home/x", "/", "/other"},
	} {
		if got := abbreviateUnder(tc.path, tc.home, tc.sep); got != tc.want {
			t.Errorf("abbreviateUnder(%q, %q) = %q, want %q", tc.path, tc.home, got, tc.want)
		}
	}
}
