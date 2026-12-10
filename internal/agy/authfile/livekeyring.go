package authfile

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	LiveKeyringService    = "antigravity"
	LiveKeyringAccount    = "gemini"
	goKeyringBase64Prefix = "go-keyring-base64:"
	goKeyringHexPrefix    = "go-keyring-encoded:"
	keyringUnavailableTTL = time.Hour
)

type LiveKeyring interface {
	Get(service, account string) (value string, found bool, err error)
	Set(service, account, value string) error
}

var (
	liveKeyringMu       sync.RWMutex
	injectedLiveKeyring LiveKeyring

	currentGOOS  = func() string { return runtime.GOOS }
	getenv       = os.Getenv
	statFile     = os.Stat
	readProcFile = os.ReadFile
	nowFunc      = time.Now
)

// SetLiveKeyring overrides the OS keyring adapter in tests and returns a restore callback.
func SetLiveKeyring(kr LiveKeyring) func() {
	liveKeyringMu.Lock()
	prev := injectedLiveKeyring
	injectedLiveKeyring = kr
	liveKeyringMu.Unlock()
	return func() {
		liveKeyringMu.Lock()
		injectedLiveKeyring = prev
		liveKeyringMu.Unlock()
	}
}

// shouldBypassKeyring mirrors agy's composite token storage check so tycswap
// touches the OS keyring only in environments where agy itself uses it.
func shouldBypassKeyring() bool {
	if strings.EqualFold(strings.TrimSpace(getenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE")), "true") {
		return true
	}
	if currentGOOS() == "linux" && linuxKeyringBypassed() {
		return true
	}
	if fi, err := statFile(KeyringUnavailablePath()); err == nil {
		if age := nowFunc().Sub(fi.ModTime()); age < keyringUnavailableTTL {
			return true
		}
	}
	return false
}

func linuxKeyringBypassed() bool {
	if getenv("WSL_DISTRO_NAME") != "" || getenv("WSL_INTEROP") != "" {
		return true
	}
	if raw, err := readProcFile("/proc/sys/kernel/osrelease"); err == nil {
		lower := strings.ToLower(string(raw))
		if strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl") {
			return true
		}
	}
	if getenv("SSH_TTY") != "" || getenv("SSH_CLIENT") != "" || getenv("SSH_CONNECTION") != "" {
		return true
	}
	if _, err := statFile("/.dockerenv"); err == nil {
		return true
	}
	if raw, err := readProcFile("/proc/1/cgroup"); err == nil {
		lower := strings.ToLower(string(raw))
		if strings.Contains(lower, "docker") || strings.Contains(lower, "containerd") || strings.Contains(lower, "kubepods") {
			return true
		}
	}
	addr := strings.TrimSpace(getenv("DBUS_SESSION_BUS_ADDRESS"))
	if addr == "" {
		return true
	}
	if strings.HasPrefix(addr, "unix:path=") {
		sock, _, _ := strings.Cut(strings.TrimPrefix(addr, "unix:path="), ",")
		if sock == "" {
			return true
		}
		if _, err := statFile(sock); err != nil {
			return true
		}
	}
	return false
}

func activeLiveKeyring() LiveKeyring {
	if shouldBypassKeyring() {
		return nil
	}
	liveKeyringMu.RLock()
	kr := injectedLiveKeyring
	liveKeyringMu.RUnlock()
	if kr != nil {
		return kr
	}
	if testing.Testing() {
		return nil
	}
	return systemLiveKeyring{}
}

func encodeGoKeyringBase64(value string) string {
	return goKeyringBase64Prefix + base64.StdEncoding.EncodeToString([]byte(value))
}

func decodeGoKeyringSecret(raw string) (string, error) {
	if rest, ok := strings.CutPrefix(raw, goKeyringBase64Prefix); ok {
		b, err := base64.StdEncoding.DecodeString(rest)
		if err != nil {
			return "", fmt.Errorf("decode base64 keyring secret: %w", err)
		}
		return string(b), nil
	}
	if rest, ok := strings.CutPrefix(raw, goKeyringHexPrefix); ok {
		b, err := hex.DecodeString(rest)
		if err != nil {
			return "", fmt.Errorf("decode hex keyring secret: %w", err)
		}
		return string(b), nil
	}
	return raw, nil
}
