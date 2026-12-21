//go:build !windows

package authfile

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

var (
	errInTests      = errors.New("authfile: real OS keyring is disabled in tests")
	errNoSecretTool = errors.New("authfile: secret-tool not found while session keyring is active; install libsecret-tools or set AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true")

	lookPathTool = exec.LookPath
)

const liveKeyringTimeout = 3 * time.Second

type systemLiveKeyring struct{}

func (systemLiveKeyring) Get(service, account string) (string, bool, error) {
	if testing.Testing() {
		return "", false, errInTests
	}
	return getUnixKeyring(service, account)
}

func (systemLiveKeyring) Set(service, account, value string) error {
	if testing.Testing() {
		return errInTests
	}
	return setUnixKeyring(service, account, value)
}

func getUnixKeyring(service, account string) (string, bool, error) {
	bin, err := lookPathTool("secret-tool")
	if err != nil || bin == "" {
		return "", false, errNoSecretTool
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveKeyringTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "lookup", "service", service, "username", account)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1 && out.Len() == 0 {
			return "", false, nil
		}
		return "", false, err
	}
	val := strings.TrimSuffix(out.String(), "\n")
	if val == "" {
		return "", false, nil
	}
	return val, true, nil
}

func setUnixKeyring(service, account, value string) error {
	bin, err := lookPathTool("secret-tool")
	if err != nil || bin == "" {
		return errNoSecretTool
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveKeyringTimeout)
	defer cancel()
	label := "Password for '" + account + "' on '" + service + "'"
	cmd := exec.CommandContext(ctx, bin, "store", "--label="+label, "service", service, "username", account)
	cmd.Stdin = strings.NewReader(value)
	return cmd.Run()
}
