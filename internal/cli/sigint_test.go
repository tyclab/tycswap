package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/lifecycle"
)

// TestSigintRoutingDefault: in plain (non-JSON) mode the cancel note goes to
// stdout — the behavior every non-env command relies on.
func TestSigintRoutingDefault(t *testing.T) {
	setSigintJSON(false)
	var out, errb bytes.Buffer
	writeSigintNote(ioStreams{out: &out, err: &errb})
	if !strings.Contains(out.String(), "Operation cancelled") {
		t.Errorf("plain-mode note missing from stdout: out=%q err=%q", out.String(), errb.String())
	}
	if errb.Len() != 0 {
		t.Errorf("plain-mode note leaked to stderr: %q", errb.String())
	}
}

// TestSigintRoutingJSON: JSON mode routes the note to stderr,
// unchanged by the new env selector.
func TestSigintRoutingJSON(t *testing.T) {
	setSigintJSON(true)
	t.Cleanup(func() { setSigintJSON(false) })
	var out, errb bytes.Buffer
	writeSigintNote(ioStreams{out: &out, err: &errb})
	if out.Len() != 0 {
		t.Errorf("JSON-mode note leaked to stdout: %q", out.String())
	}
	if !strings.Contains(errb.String(), "Operation cancelled") {
		t.Errorf("JSON-mode note missing from stderr: %q", errb.String())
	}
}

// An exit runs the registered cleanups as a signal does: an Agy quota read a
// command's stop did not wait out still holds a staged login.
func TestExitRunsRegisteredCleanups(t *testing.T) {
	ran := false
	id := lifecycle.RegisterCleanup(func() { ran = true })
	t.Cleanup(func() { lifecycle.Unregister(id) })
	if code := awaitExit(3); code != 3 || !ran {
		t.Fatalf("awaitExit = %d, cleanup ran %v; want 3 and the cleanup run", code, ran)
	}
}
