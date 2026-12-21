package locknest

import (
	"sync/atomic"
	"time"
)

var waitDeadline atomic.Pointer[time.Time]

// WaitUntil ends every lock wait of this process, filelock's and cclock's, by
// deadline, until the returned function undoes it.
func WaitUntil(deadline time.Time) (undo func()) {
	prev := waitDeadline.Swap(&deadline)
	return func() { waitDeadline.Store(prev) }
}

// Capped is timeout, shortened to the time left until WaitUntil's deadline;
// at or below zero past it.
func Capped(timeout time.Duration) time.Duration {
	if d := waitDeadline.Load(); d != nil {
		return min(timeout, time.Until(*d))
	}
	return timeout
}
