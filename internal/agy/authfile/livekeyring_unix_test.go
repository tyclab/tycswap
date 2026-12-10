//go:build !windows

package authfile

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/keychain"
)

func TestDarwinKeyringEncodeAndOversizeError(t *testing.T) {
	stubBypassEnv(t, "darwin", nil, nil, nil, time.Now())
	origKC, origFits := darwinKeychain, darwinFitsStdin
	t.Cleanup(func() { darwinKeychain, darwinFitsStdin = origKC, origFits })

	fk := keychain.NewFake()
	darwinKeychain = fk
	darwinFitsStdin = func(string, string, string) bool { return true }

	if err := setUnixKeyring("antigravity", "gemini", `{"ok":true}`); err != nil {
		t.Fatalf("setUnixKeyring: %v", err)
	}
	raw, found, err := fk.Get("antigravity", "gemini")
	if err != nil || !found || !strings.HasPrefix(raw, goKeyringBase64Prefix) {
		t.Fatalf("stored darwin secret = %q found=%v err=%v, want %s prefix", raw, found, err, goKeyringBase64Prefix)
	}
	decoded, found, err := getUnixKeyring("antigravity", "gemini")
	if err != nil || !found || decoded != `{"ok":true}` {
		t.Fatalf("getUnixKeyring = %q found=%v err=%v", decoded, found, err)
	}

	darwinFitsStdin = func(string, string, string) bool { return false }
	if err := setUnixKeyring("antigravity", "gemini", `{"ok":true}`); !errors.Is(err, errDarwinOversize) {
		t.Fatalf("oversize err = %v, want errDarwinOversize", err)
	}
}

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
