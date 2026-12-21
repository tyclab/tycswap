//go:build linux

package termsafe

import "testing"

func TestHasControl(t *testing.T) {
	if HasControl("plain") || !HasControl("x\x1b") {
		t.Error("HasControl")
	}
}
