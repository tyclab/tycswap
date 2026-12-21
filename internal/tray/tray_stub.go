//go:build !windows && (!linux || android)

package tray

func newTray(Icon, Options) (Tray, error) { return nil, ErrUnsupported }
