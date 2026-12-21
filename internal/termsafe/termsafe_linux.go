//go:build linux

package termsafe

// HasControl reports whether s holds a character Strip would remove or replace.
func HasControl(s string) bool { return Strip(s) != s }
