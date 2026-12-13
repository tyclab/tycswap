//go:build darwin

package netproxy

import (
	"context"
	"os/exec"
	"time"
)

// readSystem reads the active service's proxy even when a profile sets it.
// The absolute path prevents a substitute scutil on PATH from running.
func readSystem() settings {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	if err != nil {
		return settings{}
	}
	return parseScutil(string(out))
}
