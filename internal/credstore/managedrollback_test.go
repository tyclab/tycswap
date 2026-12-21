//go:build linux

// On the file backend a managed API key and its approval are written in one
// ~/.claude.json update, so a failed write leaves nothing behind.
package credstore

import (
	"os"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/testutil"
)

// readFileOrNone returns path's bytes, "" when it does not exist.
func readFileOrNone(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestWriteActiveAccount_ManagedKeyConfigFailureWritesNothing_FileMode: the
// file backend's key is the config write itself, so its failure leaves the
// config, the credentials file and the live credential as they were.
func TestWriteActiveAccount_ManagedKeyConfigFailureWritesNothing_FileMode(t *testing.T) {
	fh := testutil.BuildFixtureHome(t)
	writeFile(t, fh.GlobalConfig, "{")
	file := readFileOrNone(t, fh.CredentialsFile)
	s := newStore(t, t.TempDir(), nil)
	live, _ := s.ReadActive()

	err := s.WriteActiveAccount(seatKey)
	if err == nil || !strings.Contains(err.Error(), "Failed to write managed API key") {
		t.Fatalf("WriteActiveAccount = %v, want the config failure reported", err)
	}
	if got := readFileOrNone(t, fh.GlobalConfig); got != "{" {
		t.Errorf("config = %q, want it untouched", got)
	}
	if got := readFileOrNone(t, fh.CredentialsFile); got != file {
		t.Errorf("credentials file = %q, want it untouched", got)
	}
	if got, _ := s.ReadActive(); got != live {
		t.Errorf("ReadActive = %q after the failed write, want %q", got, live)
	}
}
