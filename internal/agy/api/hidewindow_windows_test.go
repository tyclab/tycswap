//go:build windows

package api

import (
	"context"
	"testing"
)

// The tray reads quota in the background: agy usage opens no console window.
func TestUsageCommandOpensNoConsoleWindow(t *testing.T) {
	cmd := usageCommand(context.Background(), "agy.exe", []string{"usage", "--json"}, nil)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("SysProcAttr = %+v, want CREATE_NO_WINDOW", cmd.SysProcAttr)
	}
}
