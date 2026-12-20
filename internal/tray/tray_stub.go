//go:build !windows && !linux

package tray

func newTray(Icon, Options) (Tray, error) { return nil, ErrUnsupported }
