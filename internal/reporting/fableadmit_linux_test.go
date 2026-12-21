//go:build linux

package reporting

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/store"
)

// The commit checks the admission again under the Fable locks: a store
// withdrawn or parked after the placement chose it admits no session.
func TestAdmissionWithdrawnBeforeTheCommit(t *testing.T) {
	start, ok := procdetect.ProcStartTime(os.Getpid())
	if !ok {
		t.Fatal("no start time for the test process")
	}
	identity := strings.Repeat("ab", 32)
	for _, how := range []string{"withdrawn", "parked"} {
		t.Run(how, func(t *testing.T) {
			s := newStore(t, nil, nil)
			root := s.BackupDir()
			if how == "parked" {
				raw, err := json.Marshal(store.FableReaders{Identity: identity, PIDs: []int{os.Getpid()}})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(paths.FableScopeDir(root), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(paths.FableScopeDir(root), "recovered-readers.json"), raw, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := s.SetFableAllocationParked(true); err != nil {
					t.Fatal(err)
				}
			}
			link := SessionLink{PID: os.Getpid(), ProcStart: start, FableAdmission: identity}
			var next defaultSessionModel
			finished := false
			err := admitLaunch(s, root, &link, &next, func() error { finished = true; return nil })
			if err == nil || !strings.Contains(err.Error(), "reserved") || finished {
				t.Fatalf("admitLaunch = %v, finished %t", err, finished)
			}
			if next.Binding != "" || link.FableAdmission != identity {
				t.Fatalf("a refused admission changed the record: %q, %q", next.Binding, link.FableAdmission)
			}
		})
	}
}
