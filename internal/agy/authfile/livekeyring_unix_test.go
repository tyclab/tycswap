//go:build !windows

package authfile

import (
	"errors"
	"testing"
	"time"
)

func TestLinuxKeyringRequiresSecretToolWhenActive(t *testing.T) {
	stubBypassEnv(t, "linux", map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/bus"}, nil, map[string]time.Time{"/run/bus": time.Now()}, time.Now())
	origLook := lookPathTool
	t.Cleanup(func() { lookPathTool = origLook })
	lookPathTool = func(string) (string, error) { return "", errors.New("missing") }

	if err := setUnixKeyring("antigravity", "gemini", "secret"); !errors.Is(err, errNoSecretTool) {
		t.Fatalf("set err = %v, want errNoSecretTool", err)
	}
	if _, _, err := getUnixKeyring("antigravity", "gemini"); !errors.Is(err, errNoSecretTool) {
		t.Fatalf("get err = %v, want errNoSecretTool", err)
	}
}
