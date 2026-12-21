//go:build linux

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/web"
	"golang.org/x/sys/unix"
)

// Linux exposes each thread's own /proc/<tid>/stat. Keep distinct test
// threads alive so native registry validation needs no external processes.
func registryPIDs(t testing.TB, unbound int) []int {
	t.Helper()
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	ids := make(chan int)
	pids := []int{os.Getpid()}
	for len(pids) <= unbound {
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			ids <- unix.Gettid()
			<-done
		}()
		if tid := <-ids; tid != os.Getpid() {
			pids = append(pids, tid)
		}
	}
	return pids
}

func BenchmarkStateBuildSessionRegistry(b *testing.B) {
	for _, unbound := range []int{0, 1, 6, 7} {
		b.Run(fmt.Sprintf("%d-unbound", unbound), func(b *testing.B) {
			sw, f := costFixture(b, 250)
			bound := linkSessions(b, sw, f, 1)
			dir := filepath.Join(procdetect.GetClaudeDir(), "sessions")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				b.Fatal(err)
			}
			pids := registryPIDs(b, unbound)
			for i := range 118 {
				pid := 10_000_000 + i // stale, above Linux's PID ceiling
				start := "1"
				if i < len(pids) {
					pid = pids[i]
					var ok bool
					if start, ok = procdetect.ProcStartTime(pid); !ok {
						b.Fatalf("no start time for test thread %d", pid)
					}
				}
				row := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"procStart":%q,"cwd":"/work","kind":"interactive","entrypoint":"cli"}`, pid, costSessionID(i), start)
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), []byte(row), 0o600); err != nil {
					b.Fatal(err)
				}
			}
			srv := costServer(b, sw, web.SessionsIn(sw.BackupDir()), noTitle)
			st := srv.Snapshot()
			requirePlaced(b, st, bound)
			rows := stateSessions(st)
			if len(rows) != len(pids) {
				b.Fatalf("listed %d live sessions, want %d", len(rows), len(pids))
			}
			for i := range unbound {
				row, ok := rows[costSessionID(i+1)]
				if !ok || row.Login != "" || len(row.Moves) != 0 || row.MovesError != "" {
					b.Fatalf("expected unbound session %d without a login or moves", i+1)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				srv.Snapshot()
			}
		})
	}
}
