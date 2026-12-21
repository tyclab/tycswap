//go:build linux

package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/lifecycle"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/web"
)

func TestResumedAndDisplacedTerminalsUseTheirOwnStores(t *testing.T) {
	sw, _, mythos := menuStartFixture(t)
	root := sw.BackupDir()
	old := linkSession(t, sw, placementSession, "fable", fableStoreDir(), "")
	sessionRegistryEntry(t, old.id, "")

	terminal := exec.CommandContext(t.Context(), "cat")
	input, err := terminal.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := terminal.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { input.Close(); terminal.Wait() })
	pid := terminal.Process.Pid
	start, ok := procdetect.ProcStartTime(pid)
	if !ok {
		t.Fatal("cannot read the resumed terminal's start time")
	}
	link := filepath.Join(root, "links", fmt.Sprintf("%d-%s-%032x", pid, start, 1))
	if err := os.Symlink(sw.DefaultProfileDir(), link); err != nil {
		t.Fatal(err)
	}
	registry := filepath.Join(sw.DefaultProfileDir(), "sessions", fmt.Sprintf("%d.json", pid))
	writeFile(t, registry, fmt.Sprintf(`{"pid":%d,"procStart":%q,"sessionId":%q,"cwd":"/resumed"}`, pid, start, old.id))
	if _, err := reporting.BindSessionLink(root, old.id, link, "opus", "", reporting.SessionBindOptions{}, sw.Clk.Now()); err != nil {
		t.Fatal(err)
	}

	rows := costServer(t, sw, web.SessionsIn(root), noTitle).Snapshot().Sessions.Claude
	if len(rows) != 2 {
		t.Fatalf("dashboard listed %d terminals, want both", len(rows))
	}
	for _, row := range rows {
		if row.PID == pid {
			if row.Login != "default login" || row.AccountNumber != "1" || len(row.Moves) == 0 {
				t.Errorf("resumed session: %+v", row)
			}
		} else if row.Store != "fable" || row.Login != "Fable store" || row.AccountNumber != "2" || len(row.Moves) != 0 {
			t.Errorf("displaced session: %+v", row)
		}
	}
	fable := sw.Store.ForFable()
	if busy, err := lifecycle.SelectedStoreBusy(fable); err != nil || !busy {
		t.Fatalf("Fable withdrawal with its process still live: busy=%v, err=%v", busy, err)
	}
	caller, err := reporting.CreateSessionLink(root, sw.DefaultProfileDir())
	if err != nil {
		t.Fatal(err)
	}
	if reporting.DefaultLoginIdle(root, caller) {
		t.Fatal("resumed terminal still uses the default login")
	}
	if err := reporting.UpdateSessionLink(root, old.id, link, sw.Clk.Now(), func(l *reporting.SessionLink) error {
		l.Target = fableStoreDir()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !reporting.DefaultLoginIdle(root, caller) {
		t.Fatal("both terminals use Fable, but the default login is marked busy")
	}
	if err := os.Remove(registry); err != nil {
		t.Fatal(err)
	}
	var messages strings.Builder
	menuScript(t)
	if id, _, _ := menuMoveSession(ioStreams{out: io.Discard, err: &messages}, ""); id != "" || !strings.Contains(messages.String(), "No running linked session") {
		t.Fatalf("move picker offered the displaced process: id=%q message=%q", id, messages.String())
	}
	if err := os.Remove(old.link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mythos, old.link); err != nil {
		t.Fatal(err)
	}
	if reporting.DefaultLoginIdle(root, caller) {
		t.Fatal("the displaced link no longer matches its recorded Fable login")
	}
}
