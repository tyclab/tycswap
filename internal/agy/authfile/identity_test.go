package authfile

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestGoKeyringCodec(t *testing.T) {
	plain := `{"token":{"access_token":"abc"},"id_token_email":"u@example.com"}`
	encoded := encodeGoKeyringBase64(plain)
	got, err := decodeGoKeyringSecret(encoded)
	if err != nil || got != plain {
		t.Fatalf("base64 round-trip = %q, %v", got, err)
	}
	legacyHex := goKeyringHexPrefix + hex.EncodeToString([]byte(plain))
	got, err = decodeGoKeyringSecret(legacyHex)
	if err != nil || got != plain {
		t.Fatalf("hex decode = %q, %v", got, err)
	}
	got, err = decodeGoKeyringSecret(plain)
	if err != nil || got != plain {
		t.Fatalf("plain passthrough = %q, %v", got, err)
	}
	if _, err := decodeGoKeyringSecret(goKeyringBase64Prefix + "%%%"); err == nil {
		t.Fatal("expected error for corrupt base64 secret")
	}
	if _, err := decodeGoKeyringSecret(goKeyringHexPrefix + "zzzz"); err == nil {
		t.Fatal("expected error for corrupt hex secret")
	}
}

func TestShouldBypassKeyring(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	marker := KeyringUnavailablePath()
	sock := "/run/user/1000/bus"

	cases := []struct {
		name   string
		goos   string
		env    map[string]string
		files  map[string]string
		mtimes map[string]time.Time
		want   bool
	}{
		{"force file env on darwin", "darwin", map[string]string{"AGY_CLI_FORCE_FILE_TOKEN_STORAGE": "TRUE"}, nil, nil, true},
		{"clean darwin uses keyring", "darwin", nil, nil, nil, false},
		{"fresh unavailable marker on darwin", "darwin", nil, nil, map[string]time.Time{marker: now.Add(-30 * time.Minute)}, true},
		{"expired unavailable marker on darwin", "darwin", nil, nil, map[string]time.Time{marker: now.Add(-2 * time.Hour)}, false},
		{"linux clean desktop with bus socket", "linux", map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + sock}, nil, map[string]time.Time{sock: now}, false},
		{"linux wsl distro env", "linux", map[string]string{"WSL_DISTRO_NAME": "Ubuntu", "DBUS_SESSION_BUS_ADDRESS": "unix:path=" + sock}, nil, map[string]time.Time{sock: now}, true},
		{"linux wsl osrelease", "linux", map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + sock}, map[string]string{"/proc/sys/kernel/osrelease": "6.6.0-microsoft-standard-WSL2"}, map[string]time.Time{sock: now}, true},
		{"linux ssh session", "linux", map[string]string{"SSH_CONNECTION": "1 2 3 4", "DBUS_SESSION_BUS_ADDRESS": "unix:path=" + sock}, nil, map[string]time.Time{sock: now}, true},
		{"linux dockerenv", "linux", map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + sock}, nil, map[string]time.Time{sock: now, "/.dockerenv": now}, true},
		{"linux container cgroup", "linux", map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + sock}, map[string]string{"/proc/1/cgroup": "0::/containerd/abc"}, map[string]time.Time{sock: now}, true},
		{"linux empty dbus", "linux", nil, nil, nil, true},
		{"linux missing dbus socket", "linux", map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=/missing/bus"}, nil, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubBypassEnv(t, tc.goos, tc.env, tc.files, tc.mtimes, now)
			if got := shouldBypassKeyring(); got != tc.want {
				t.Fatalf("shouldBypassKeyring() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReadLivePayloadKeyringPrecedenceAndBypass(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		t.Fatal(err)
	}
	fileJSON := `{"auth_method":"consumer","id_token_email":"file@example.com","token":{"access_token":"at-file"}}`
	krJSON := `{"auth_method":"consumer","id_token_email":"kr@example.com","token":{"access_token":"at-kr"}}`
	if err := os.WriteFile(LiveAuthPath(), []byte(fileJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	fk := newFakeLiveKeyring()
	_ = fk.Set(LiveKeyringService, LiveKeyringAccount, krJSON)
	defer SetLiveKeyring(fk)()

	// Active keyring disagrees with file: keyring wins.
	stubBypassEnv(t, "darwin", nil, nil, nil, time.Now())
	if id := ReadLiveIdentity(); id == nil || id.Email != "kr@example.com" {
		t.Fatalf("active keyring read = %#v, want kr@example.com", id)
	}

	// Active keyring read error falls back to file.
	fk.getErr = errors.New("locked")
	if id := ReadLiveIdentity(); id == nil || id.Email != "file@example.com" {
		t.Fatalf("keyring error fallback = %#v, want file@example.com", id)
	}
	fk.getErr = nil

	// Bypassed (WSL): stale keyring must not even be read.
	callsBefore := fk.getCalls
	stubBypassEnv(t, "linux", map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, nil, nil, time.Now())
	if id := ReadLiveIdentity(); id == nil || id.Email != "file@example.com" {
		t.Fatalf("bypassed read = %#v, want file@example.com", id)
	}
	if fk.getCalls != callsBefore {
		t.Fatalf("bypassed read queried keyring (%d -> %d)", callsBefore, fk.getCalls)
	}
}

func TestWriteLiveAuthRollbackOnKeyringFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	stubBypassEnv(t, "darwin", nil, nil, nil, time.Now())

	fk := newFakeLiveKeyring()
	fk.setErr = errors.New("keyring denied")
	defer SetLiveKeyring(fk)()

	target := map[string]any{
		"auth_method":    "consumer",
		"id_token_email": "new@example.com",
		"token":          map[string]any{"access_token": "at-new"},
	}

	// When no prior file existed, failed keyring write removes the new file.
	if _, err := WriteLiveAuth(target); err == nil {
		t.Fatal("expected WriteLiveAuth error on keyring failure")
	}
	if _, err := os.Stat(LiveAuthPath()); !os.IsNotExist(err) {
		t.Fatalf("expected %s removed after rollback, err=%v", LiveAuthPath(), err)
	}

	// When prior main and unified files existed, both are restored verbatim.
	origMain := []byte(`{"auth_method":"consumer","id_token_email":"old@example.com","token":{"access_token":"at-old"}}`)
	origUnified := []byte(`{"auth_method":"consumer","id_token_email":"old-u@example.com","unified":true,"token":{"access_token":"at-old-u"}}`)
	if err := os.MkdirAll(filepath.Dir(LiveAuthPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LiveAuthPath(), origMain, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(UnifiedAuthPath(), origUnified, 0o600); err != nil {
		t.Fatal(err)
	}
	target["unified"] = true
	if _, err := WriteLiveAuth(target); err == nil {
		t.Fatal("expected WriteLiveAuth error on keyring failure with prior file")
	}
	gotMain, err := os.ReadFile(LiveAuthPath())
	if err != nil || string(gotMain) != string(origMain) {
		t.Fatalf("main rollback = %q (%v), want %q", gotMain, err, origMain)
	}
	gotUnified, err := os.ReadFile(UnifiedAuthPath())
	if err != nil || string(gotUnified) != string(origUnified) {
		t.Fatalf("unified rollback = %q (%v), want %q", gotUnified, err, origUnified)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(LiveAuthPath())
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("restored mode = %o, want 0600", fi.Mode().Perm())
		}
	}
}
