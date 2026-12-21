package locknest

import (
	"testing"
	"time"
)

func TestWaitUntilCapsEveryWait(t *testing.T) {
	if got := Capped(10 * time.Second); got != 10*time.Second {
		t.Fatalf("without a deadline: %s", got)
	}
	undo := WaitUntil(time.Now().Add(time.Second))
	if got := Capped(10 * time.Second); got > time.Second || got <= 0 {
		t.Fatalf("a second before the deadline: %s", got)
	}
	inner := WaitUntil(time.Now().Add(-time.Second))
	if got := Capped(10 * time.Second); got > 0 {
		t.Fatalf("past the deadline: %s", got)
	}
	inner()
	undo()
	if got := Capped(10 * time.Second); got != 10*time.Second {
		t.Fatalf("after undo: %s", got)
	}
}
