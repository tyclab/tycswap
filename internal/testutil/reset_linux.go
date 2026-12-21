//go:build linux

package testutil

// ResetWithHome makes IsolateHome run reset at once and as the test ends, for
// package state code under test keeps between calls. Register it from TestMain.
func ResetWithHome(reset func()) { homeResets = append(homeResets, reset) }
