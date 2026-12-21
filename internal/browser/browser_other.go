//go:build !unix && !windows

package browser

import "os/exec"

// openURL hands url to the first launcher on PATH that starts.
func openURL(url string) error { return openChain(url, launcherOpeners()) }

func detach(*exec.Cmd) {}
