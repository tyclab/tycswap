//go:build linux

package oauth

import "sync"

// inFlight is held shared by each refresh from its send until its successor
// is stored, and whole by a process about to exit.
var inFlight sync.RWMutex

// HoldRefresh marks a refresh in flight until done runs. Once
// AwaitRefreshes has returned it blocks: the process is exiting, and the
// refresh is never sent.
func HoldRefresh() (done func()) {
	inFlight.RLock()
	return sync.OnceFunc(inFlight.RUnlock)
}

var awaited sync.Once

// AwaitRefreshes returns once no refresh is in flight, and keeps any other
// from starting; every caller returns after the same wait. Only a caller
// that exits next may call it.
func AwaitRefreshes() { awaited.Do(inFlight.Lock) }
