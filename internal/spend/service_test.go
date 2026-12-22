//go:build linux

package spend

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/tyclab/tycswap/internal/filelock"
)

func TestWarmScanMatchesColdAcrossRestartAppendAndRewrites(t *testing.T) {
	f := newFx(t)
	path := filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl")
	f.write(path, assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{1, 2, 3, 4}, nil))
	svc := f.service()
	parity(t, svc.Refresh(), f.cold())

	// Restart: a new process serves the cache file before any scan.
	restarted := f.service()
	if snap := restarted.Snapshot(); !snap.HasData || total(snap, Claude) != 10 {
		t.Fatalf("restart served %s", counted(snap))
	}
	parity(t, restarted.Refresh(), f.cold())

	// Append: read on from where the last read stopped.
	f.appendRaw(path, assistant("s1", "m2", "r2", 1, opus, f.repo(), [4]int64{0, 0, 0, 5}, nil)+"\n")
	parity(t, restarted.Refresh(), f.cold())

	// Same size, same mtime, written in place.
	before, _ := os.Stat(path)
	time.Sleep(20 * time.Millisecond)
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, bytes.Replace(data, []byte(`"output_tokens":5`), []byte(`"output_tokens":7`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(path); after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("fixture did not keep size and mtime")
	}
	snap := restarted.Refresh()
	if total(snap, Claude) != 17 {
		t.Fatalf("in-place rewrite not seen: total %d, want 17", total(snap, Claude))
	}
	parity(t, snap, f.cold())

	// Same size, same mtime, renamed over the old file.
	time.Sleep(20 * time.Millisecond)
	data, _ = os.ReadFile(path)
	tmp := path + ".new"
	if err := os.WriteFile(tmp, bytes.Replace(data, []byte(`"output_tokens":7`), []byte(`"output_tokens":8`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmp, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	snap = restarted.Refresh()
	if total(snap, Claude) != 18 {
		t.Fatalf("renamed rewrite not seen: total %d, want 18", total(snap, Claude))
	}
	parity(t, snap, f.cold())
}

func TestSidecarOnlyRewriteRecountsTheAgent(t *testing.T) {
	f := newFx(t)
	dir := filepath.Join(f.claudeDir(), "-alpha")
	f.write(filepath.Join(dir, "s1.jsonl"), assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 1000, 0}, nil))
	sub := filepath.Join(dir, "s1", "subagents")
	meta := f.write(filepath.Join(sub, "agent-f1.meta.json"), `{"agentType":"fork","isFork":false}`)
	// No fork directive yet: once the sidecar marks a fork, everything the
	// agent holds is its parent's history.
	f.write(filepath.Join(sub, "agent-f1.jsonl"),
		assistant("s1", "m0", "r0", 0, opus, f.repo(), [4]int64{0, 0, 500, 0}, nil),
		assistant("s1", "m7", "r7", 2, opus, f.repo(), [4]int64{0, 0, 300, 3}, nil))
	svc := f.service()
	if got := total(svc.Refresh(), Claude); got != 1803 {
		t.Fatalf("total = %d, want 1803", got)
	}
	f.write(meta, `{"agentType":"fork","isFork":true}`)
	snap := svc.Refresh()
	if got := total(snap, Claude); got != 1000 {
		t.Fatalf("total after the sidecar marked a fork = %d, want 1000", got)
	}
	parity(t, snap, f.cold())
}

func TestZstdCopyMoveAndDeletedWinnerPromotion(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	lines := []string{codexTurnLine(0, gpt, f.repo()), codexCount(1, 100, 0, 10, 0, nil), codexCount(2, 200, 0, 20, 0, nil)}
	zst := filepath.Join(a, "codex", "sessions", "2026", "12", "20", "rollout-z.jsonl.zst")
	writeZst(t, zst, lines[:2])
	local := f.write(f.rollout("rollout-z"), lines...)
	svc := f.service()
	if got := total(svc.Refresh(), Codex); got != 220 {
		t.Fatalf("total = %d, want 220 (the .zst copy counts nothing new)", got)
	}
	// The .zst copy is replaced by a longer one.
	writeZst(t, zst, append(lines, codexCount(3, 300, 0, 30, 0, nil)))
	snap := svc.Refresh()
	if total(snap, Codex) != 330 {
		t.Fatalf("total after the .zst grew = %d, want 330", total(snap, Codex))
	}
	parity(t, snap, f.cold())
	// The local copy moves to archived_sessions.
	moved := filepath.Join(f.cfg.CodexHome, "archived_sessions", "rollout-z.jsonl")
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(local, moved); err != nil {
		t.Fatal(err)
	}
	snap = svc.Refresh()
	if total(snap, Codex) != 330 {
		t.Fatalf("total after the move = %d", total(snap, Codex))
	}
	parity(t, snap, f.cold())
	// The longest copy is deleted: the shorter one is counted alone.
	if err := os.Remove(zst); err != nil {
		t.Fatal(err)
	}
	snap = svc.Refresh()
	if total(snap, Codex) != 220 {
		t.Fatalf("total after the winner was deleted = %d, want 220", total(snap, Codex))
	}
	parity(t, snap, f.cold())
}

func writeZst(t *testing.T, path string, lines []string) {
	t.Helper()
	var buf bytes.Buffer
	w, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(strings.Join(lines, "\n") + "\n"))
	_ = w.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

func TestDisabledArchiveNeverServesArchiveRows(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s-local.jsonl"), assistant("s-local", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 1}, nil))
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s-arch.jsonl"), assistant("s-arch", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 100}, nil))
	svc := f.service()
	snap := svc.Refresh()
	if total(snap, Claude) != 101 || !snap.Coverage.ArchiveConfigured || !snap.Coverage.ArchivePresent {
		t.Fatalf("archive on: %s %+v", counted(snap), snap.Coverage)
	}
	// The same service, the archive switched off: nothing of the old policy
	// is served, not even before the next scan.
	if err := svc.SetArchiveDir(""); err != nil {
		t.Fatal(err)
	}
	if snap := svc.Snapshot(); total(snap, Claude) == 101 || snap.Coverage.ArchiveConfigured {
		t.Fatalf("served the archive policy's snapshot after it was switched off: %s", counted(snap))
	}
	if snap := svc.Refresh(); total(snap, Claude) != 1 {
		t.Fatalf("archive off: total %d, want 1", total(snap, Claude))
	}
	// A new process with the archive off and the archive policy's warm cache.
	f.cfg.ArchiveDir = a
	f.service().Refresh()
	f.cfg.ArchiveDir = ""
	fresh := f.service()
	defer settle(fresh)
	if snap := fresh.Snapshot(); snap.HasData && total(snap, Claude) != 1 {
		t.Fatalf("a new process served the archive policy's cache: %s", counted(snap))
	}
}

func TestStaleScanIsNotPublishedAfterAPolicyChange(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s-arch.jsonl"), assistant("s-arch", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 100}, nil))
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	scanStarted = func() {
		once.Do(func() {
			close(started)
			<-release
		})
	}
	defer func() { scanStarted = nil }()
	svc := f.service()
	done := make(chan Snapshot)
	go func() { done <- svc.Refresh() }()
	<-started
	if err := svc.SetArchiveDir(""); err != nil {
		t.Fatal(err)
	}
	close(release)
	snap := <-done
	if total(snap, Claude) != 0 || snap.Coverage.ArchiveConfigured {
		t.Fatalf("a scan of the old policy was published: %s", counted(snap))
	}
	if _, err := os.Stat(filepath.Join(f.cfg.CacheDir, "cache.json")); err != nil {
		t.Fatalf("the current policy's scan was not saved: %v", err)
	}
	var dc diskCache
	data, _ := os.ReadFile(filepath.Join(f.cfg.CacheDir, "cache.json"))
	if json.Unmarshal(data, &dc) != nil || dc.Policy != svc.cfg.policyKey() || len(dc.Groups) != 0 {
		t.Fatalf("cache holds another policy's scan: policy %q groups %d", dc.Policy, len(dc.Groups))
	}
}

func TestInterruptedCacheWriteIsIgnoredAndReplaced(t *testing.T) {
	f := newFx(t)
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), assistant("s1", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 3}, nil))
	f.write(filepath.Join(f.cfg.CacheDir, ".atomic-123.tmp"), `{"schemaVersion":1,"groups":{`)
	f.write(filepath.Join(f.cfg.CacheDir, "cache.json"), `{"schemaVersion":1,"policy":"x","groups":{"claude:s1":{"sess`)
	svc := f.service()
	if snap := svc.Snapshot(); snap.HasData {
		t.Fatalf("a torn cache file was served: %s", counted(snap))
	}
	parity(t, svc.Refresh(), f.cold())
	fresh := f.service()
	defer settle(fresh)
	if snap := fresh.Snapshot(); !snap.HasData || total(snap, Claude) != 3 {
		t.Fatalf("the cache was not rewritten whole: %s", counted(snap))
	}
}

func TestClockAdvanceAgesTheSnapshotWithoutChangingCounts(t *testing.T) {
	f := newFx(t)
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), assistant("s1", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 3}, nil))
	var mu sync.Mutex
	now := base.Add(time.Hour)
	f.cfg.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	f.cfg.RefreshAfter = time.Hour
	svc := f.service()
	first := svc.Refresh()
	mu.Lock()
	now = now.Add(90 * time.Minute)
	mu.Unlock()
	aged := svc.Snapshot()
	if aged.Coverage.AgeSeconds != 5400 || !aged.Coverage.Refreshing || counted(aged) != counted(first) {
		t.Fatalf("aged snapshot = %+v", aged.Coverage)
	}
	again := svc.Refresh()
	if counted(again) != counted(first) || !again.Coverage.LastScanAt.After(first.Coverage.LastScanAt) {
		t.Fatalf("refresh after the clock moved: %+v", again.Coverage)
	}
	se := session(t, again, Claude, "s1")
	if se.Last != base.Unix() || se.Slices[0].Slot != base.Unix() {
		t.Fatalf("session times moved with the clock: %+v", se)
	}
	cov := again.Coverage
	if !cov.DateFrom.Equal(base) || !cov.DateTo.Equal(base) || !cov.LastAttemptAt.Equal(now.UTC()) || cov.Refreshing ||
		cov.AgeSeconds != 0 || len(cov.LogicalRoots) != 9 || cov.ArchiveConfigured {
		t.Fatalf("coverage = %+v", cov)
	}
}

func TestCacheHoldsNoTranscriptText(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	canary := "canary-" + strings.Repeat("q", 6) + "-text"
	secret := strings.Join([]string{"sk", "ant", "api03", strings.Repeat("Z", 24)}, "-")
	rec := func(sid string) string {
		return jsonl(obj{"type": "assistant", "timestamp": at(0), "sessionId": sid, "requestId": "r1", "cwd": f.repo(),
			"message": obj{"id": "m1", "model": opus, "content": []any{obj{"type": "text", "text": canary + " " + secret}},
				"usage": obj{"input_tokens": 1, "output_tokens": 2}}})
	}
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), userText("s1", canary, 0), rec("s1"))
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s2.jsonl"), rec("s2"))
	f.write(f.rollout("rollout-c"), codexTurnLine(0, gpt, f.repo()),
		jsonl(obj{"timestamp": at(0), "type": "response_item", "payload": obj{"text": canary}}), codexCount(1, 10, 0, 1, 0, nil))
	f.write(f.agyLocal("0c1d2e3f-0000-4000-8000-00000000000c"),
		jsonl(obj{"type": "PLANNER_RESPONSE", "status": "DONE", "step_index": 1, "created_at": at(0), "model": gemini,
			"content": canary, "input_tokens": 1, "output_tokens": 1}))
	snap := f.service().Refresh()
	if total(snap, Claude) != 6 || total(snap, Codex) != 11 || total(snap, Agy) != 2 {
		t.Fatalf("fixture not counted: %s", counted(snap))
	}
	data, err := os.ReadFile(filepath.Join(f.cfg.CacheDir, "cache.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{canary, secret, "qqqqqq", "content"} {
		if bytes.Contains(data, []byte(s)) {
			t.Fatalf("cache file holds %q", s)
		}
	}
	snapJSON, _ := json.Marshal(snap)
	for _, s := range []string{canary, secret, `"active"`, f.root} {
		if bytes.Contains(snapJSON, []byte(s)) {
			t.Fatalf("snapshot holds %q", s)
		}
	}
	if info, _ := os.Stat(f.cfg.CacheDir); info.Mode().Perm() != 0o700 {
		t.Fatalf("cache directory mode %v, want 0700", info.Mode().Perm())
	}
}

func TestCacheDirectoryInsideTheArchiveIsRefused(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	f.cfg.CacheDir = filepath.Join(a, "tycswap-cache")
	if _, err := New(f.cfg); !errors.Is(err, ErrCacheInArchive) {
		t.Fatalf("cache in archive: %v", err)
	}
	// Through a link to a folder inside the archive.
	link := filepath.Join(f.root, "link")
	if err := os.Symlink(filepath.Join(a, "sub"), link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(a, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.cfg.CacheDir = filepath.Join(link, "cache")
	if _, err := New(f.cfg); !errors.Is(err, ErrCacheInArchive) {
		t.Fatalf("cache under a link into the archive: %v", err)
	}
	f.cfg.CacheDir = link
	if _, err := New(f.cfg); err == nil {
		t.Fatal("a cache directory that is itself a link was accepted")
	}
	// Turning the archive on later is refused the same way.
	f.cfg.CacheDir, f.cfg.ArchiveDir = filepath.Join(f.root, "cache"), ""
	svc := f.service()
	if err := svc.SetArchiveDir(f.root); !errors.Is(err, ErrCacheInArchive) {
		t.Fatalf("SetArchiveDir over the cache: %v", err)
	}
}

func TestTransientUnreadableRootsKeepTheirLastCounts(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s-arch.jsonl"), assistant("s-arch", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 100}, nil))
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s-both.jsonl"), assistant("s-both", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 10}, nil),
		assistant("s-both", "m2", "r", 1, opus, f.repo(), [4]int64{0, 0, 0, 5}, nil))
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s-both.jsonl"), assistant("s-both", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 10}, nil))
	svc := f.service()
	if got := total(svc.Refresh(), Claude); got != 115 {
		t.Fatalf("total = %d, want 115", got)
	}
	// The archive is unmounted: its rows stay, the conversation with a copy on
	// each side is not counted from the local copy alone.
	off := a + ".unmounted"
	if err := os.Rename(a, off); err != nil {
		t.Fatal(err)
	}
	snap := svc.Refresh()
	if total(snap, Claude) != 115 || snap.Coverage.ArchivePresent {
		t.Fatalf("unmounted archive: total %d, present %v", total(snap, Claude), snap.Coverage.ArchivePresent)
	}
	if err := os.Rename(off, a); err != nil {
		t.Fatal(err)
	}
	// A deletion is a deletion.
	if err := os.Remove(filepath.Join(a, "claude", "projects", "-alpha", "s-arch.jsonl")); err != nil {
		t.Fatal(err)
	}
	if got := total(svc.Refresh(), Claude); got != 15 {
		t.Fatalf("after deleting a transcript: total %d, want 15", got)
	}
	if os.Geteuid() == 0 {
		return
	}
	// An unreadable folder below a root keeps the conversations under it.
	locked := filepath.Join(a, "claude", "projects", "-alpha")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o755)
	snap = svc.Refresh()
	if got := total(snap, Claude); got != 15 {
		t.Fatalf("unreadable folder: total %d, want 15", got)
	}
	for _, r := range snap.Coverage.LogicalRoots {
		if r.Unreadable != (r.Name == "archive:claude") {
			t.Fatalf("root %+v: only the archive's Claude root has a folder that cannot be read", r)
		}
	}
}

// TestRecentTokensStayToTheSecond: the last two days are kept to the second
// a token was recorded, so a range cut at any instant is exact; older tokens
// fold into their quarter hour, and the counts never change.
func TestRecentTokensStayToTheSecond(t *testing.T) {
	f := newFx(t)
	rec := func(msg string, ts time.Time, out int64) string {
		r := assistant("s1", msg, "r"+msg, 0, opus, f.repo(), [4]int64{0, 0, 0, out}, nil)
		return strings.Replace(r, at(0), ts.Format(time.RFC3339Nano), -1)
	}
	t1, t2 := base.Add(7*time.Minute+13*time.Second), base.Add(14*time.Minute+59*time.Second)
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), rec("a", t1, 2), rec("b", t2, 3))
	var mu sync.Mutex
	now := base.Add(time.Hour)
	f.cfg.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	svc := f.service()
	defer settle(svc)
	se := session(t, svc.Refresh(), Claude, "s1")
	want := []Slice{{Slot: t1.Unix(), Exact: true, Model: opus, Project: "alpha", Output: 2},
		{Slot: t2.Unix(), Exact: true, Model: opus, Project: "alpha", Output: 3}}
	if !reflect.DeepEqual(se.Slices, want) {
		t.Fatalf("recent slices = %+v, want each to the second", se.Slices)
	}
	mu.Lock()
	now = base.Add(48*time.Hour + 30*time.Minute)
	mu.Unlock()
	warm := svc.Refresh()
	se = session(t, warm, Claude, "s1")
	want = []Slice{{Slot: base.Unix(), Model: opus, Project: "alpha", Output: 5}}
	if !reflect.DeepEqual(se.Slices, want) {
		t.Fatalf("slices two days later = %+v, want one quarter hour", se.Slices)
	}
	parity(t, warm, f.cold())
}

// TestRescanStartsAScanAtOnce: a retry after failed reads scans now, however
// young the snapshot is, without waiting for it.
func TestRescanStartsAScanAtOnce(t *testing.T) {
	f := newFx(t)
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), assistant("s1", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 3}, nil))
	f.cfg.RefreshAfter = time.Hour
	svc := f.service()
	defer settle(svc)
	svc.Refresh()
	if svc.Snapshot().Coverage.Refreshing {
		t.Fatal("a young snapshot started a scan")
	}
	if !svc.Rescan().Coverage.Refreshing {
		t.Fatal("Rescan did not start a scan")
	}
}

func TestDiscoveryDedupesAliasesAndFollowsNoLinks(t *testing.T) {
	f := newFx(t)
	real := filepath.Join(f.root, "claude-config")
	f.write(filepath.Join(real, "projects", "-alpha", "s1.jsonl"), assistant("s1", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 4}, nil))
	if err := os.MkdirAll(filepath.Join(f.cfg.Home), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(f.cfg.Home, ".claude")); err != nil {
		t.Fatal(err)
	}
	f.cfg.ClaudeConfigDir = real
	outside := filepath.Join(f.root, "outside")
	f.write(filepath.Join(outside, "s9.jsonl"), assistant("s9", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 1000}, nil))
	if err := os.Symlink(outside, filepath.Join(real, "projects", "-linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "s9.jsonl"), filepath.Join(real, "projects", "-alpha", "s9.jsonl")); err != nil {
		t.Fatal(err)
	}
	snap := f.cold()
	if got := total(snap, Claude); got != 4 {
		t.Fatalf("total = %d, want 4 (one root under two names, no links followed)", got)
	}
	files := 0
	for _, r := range snap.Coverage.LogicalRoots {
		files += r.Files
		if strings.Contains(r.Name, f.root) {
			t.Fatalf("root status names a path: %+v", r)
		}
	}
	if files != 1 {
		t.Fatalf("files = %d, want 1", files)
	}
}

func TestConfigFromEnvFollowsTheEffectiveHome(t *testing.T) {
	f := newFx(t)
	t.Setenv("CODEX_HOME", filepath.Join(f.root, "codex-elsewhere"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(f.root, "data"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(f.root, "claude-elsewhere"))
	t.Setenv(ArchiveEnv, filepath.Join(f.root, "state"))
	c := ConfigFromEnv()
	if c.Home != f.cfg.Home || c.CodexHome != filepath.Join(f.root, "codex-elsewhere") ||
		c.BackupRoot != filepath.Join(f.root, "data", "tycswap") || c.ClaudeConfigDir != filepath.Join(f.root, "claude-elsewhere") ||
		c.AgyHome != filepath.Join(f.cfg.Home, ".gemini", "antigravity-cli") || c.ArchiveDir != filepath.Join(f.root, "state") ||
		c.CacheDir != filepath.Join(f.root, "data", "tycswap", "cache", "spend") {
		t.Fatalf("config = %+v", c)
	}
	t.Setenv(ArchiveEnv, "")
	if c := ConfigFromEnv(); c.archiveDir() != "" || len(c.roots()) != 9 {
		t.Fatalf("without %s no archive root is listed: %d roots", ArchiveEnv, len(c.roots()))
	}
}

// A record rewritten in place in the middle of a file that then grows is
// read again: the warm count never keeps the old value.
func TestMiddleRewriteThenAppendIsReadAgain(t *testing.T) {
	f := newFx(t)
	pad := strings.Repeat("p", 2000)
	lines := []string{}
	for i := range 4 {
		lines = append(lines, userText("s1", pad, i))
	}
	lines = append(lines, assistant("s1", "mid", "r", 5, opus, f.repo(), [4]int64{0, 0, 0, 1}, nil))
	for i := range 4 {
		lines = append(lines, userText("s1", pad, 6+i))
	}
	path := f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), lines...)
	svc := f.service()
	if got := total(svc.Refresh(), Claude); got != 1 {
		t.Fatalf("total = %d, want 1", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(data, []byte(`"output_tokens":1}`))
	fh, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fh.WriteAt([]byte("3"), int64(i+len(`"output_tokens":`))); err != nil {
		t.Fatal(err)
	}
	fh.Close()
	f.appendRaw(path, assistant("s1", "new", "r", 20, opus, f.repo(), [4]int64{0, 0, 0, 2}, nil)+"\n")
	warm := svc.Refresh()
	if got := total(warm, Claude); got != 5 {
		t.Fatalf("warm total = %d, want 5", got)
	}
	parity(t, warm, f.cold())
}

// An archive mountpoint left empty when its mount went away is an unmounted
// archive, not the deletion of every archived transcript.
func TestEmptyArchiveMountpointKeepsTheArchiveCounts(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s-arch.jsonl"), assistant("s-arch", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 200}, nil))
	f.write(filepath.Join(a, "codex", "sessions", "2026", "12", "20", "rollout-a.jsonl"), codexCount(1, 3, 0, 0, 0, nil))
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s-loc.jsonl"), assistant("s-loc", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 7}, nil))
	svc := f.service()
	if got := total(svc.Refresh(), Claude) + total(svc.Refresh(), Codex); got != 210 {
		t.Fatalf("total = %d, want 210", got)
	}
	entries, _ := os.ReadDir(a)
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(a, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	snap := svc.Refresh()
	if got := total(snap, Claude) + total(snap, Codex); got != 210 || snap.Coverage.ArchivePresent {
		t.Fatalf("empty mountpoint: total %d, archive present %v; want 210 and false", got, snap.Coverage.ArchivePresent)
	}
}

// While the archive is away, a conversation with a copy on each side keeps
// what the archive gave it and still counts what its local copy gains.
func TestUnavailableArchiveStillCountsLocalGrowth(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	rec := assistant("s-both", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 10}, nil)
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s-both.jsonl"), rec)
	local := f.write(filepath.Join(f.claudeDir(), "-alpha", "s-both.jsonl"), rec)
	svc := f.service()
	if got := total(svc.Refresh(), Claude); got != 10 {
		t.Fatalf("total = %d, want 10", got)
	}
	if err := os.Rename(a, a+".unmounted"); err != nil {
		t.Fatal(err)
	}
	f.appendRaw(local, assistant("s-both", "m2", "r", 30, opus, f.repo(), [4]int64{0, 0, 0, 20}, nil)+"\n")
	warm := svc.Refresh()
	if got := total(warm, Claude); got != 30 {
		t.Fatalf("warm total = %d, want 30", got)
	}
	if got := total(f.cold(), Claude); got != 30 {
		t.Fatalf("cold total = %d, want 30", got)
	}
	if warm.Coverage.Partial != 1 {
		t.Fatalf("partial = %d, want the conversation counted without its archive copy flagged", warm.Coverage.Partial)
	}
}

// A file whose read failed is read again on the next scan even when nothing
// about it changed.
func TestFailedReadIsRetriedWhileTheFileIsUnchanged(t *testing.T) {
	f := newFx(t)
	lines := []string{codexTurnLine(0, gpt, f.repo()), codexCount(1, 100, 0, 10, 0, nil), codexCount(2, 200, 0, 20, 0, nil)}
	writeZst(t, filepath.Join(f.cfg.CodexHome, "archived_sessions", "rollout-z.jsonl.zst"), lines)
	svc := f.service()
	defer func(n int64) { MaxDecodedBytes = n }(MaxDecodedBytes)
	MaxDecodedBytes = int64(len(lines[0]) + len(lines[1]) + 2)
	if snap := svc.Refresh(); snap.Coverage.SkippedFiles != 1 {
		t.Fatalf("skipped files = %d, want the failed read counted", snap.Coverage.SkippedFiles)
	}
	MaxDecodedBytes = int64(8) << 30
	warm := svc.Refresh()
	if total(warm, Codex) != 220 || warm.Coverage.SkippedFiles != 0 {
		t.Fatalf("after the failure passed: total %d, skipped %d; want 220 and 0", total(warm, Codex), warm.Coverage.SkippedFiles)
	}
	parity(t, warm, f.cold())
}

// A sidecar reached through a link is no sidecar: it is neither read nor
// followed, so changing the link's target changes nothing.
func TestLinkedSidecarsAreNotRead(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	sub := filepath.Join(f.claudeDir(), "-alpha", "s1", "subagents")
	f.write(filepath.Join(sub, "agent-x.jsonl"), assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 0, 100}, obj{"isSidechain": true}))
	target := f.write(filepath.Join(f.root, "elsewhere", "meta.json"), `{"isFork":true}`)
	if err := os.Symlink(target, filepath.Join(sub, "agent-x.meta.json")); err != nil {
		t.Fatal(err)
	}
	const id = "0c1d2e3f-0000-4000-8000-000000000006"
	f.write(filepath.Join(a, "agy", "conversations", id+".jsonl"), agyLine(1, "PLANNER_RESPONSE", "DONE", 0, gemini, 10, 0, 1))
	agyMeta := f.write(filepath.Join(f.root, "elsewhere", "agy.meta.json"), jsonl(obj{"workspaces": []string{f.repo()}}))
	if err := os.Symlink(agyMeta, filepath.Join(a, "agy", "conversations", id+".meta.json")); err != nil {
		t.Fatal(err)
	}
	svc := f.service()
	snap := svc.Refresh()
	if got := total(snap, Claude); got != 100 {
		t.Fatalf("claude total = %d, want 100: a linked sidecar must not make the agent a fork", got)
	}
	if p := byProject(snap, Agy); p[ProjectUnknown] != 11 {
		t.Fatalf("agy projects = %v, want the linked sidecar ignored", p)
	}
	f.write(target, `{}`)
	parity(t, svc.Refresh(), f.cold())
}

// A cache save of a policy that changed while the save waited never
// reaches the disk, and the new policy's state is saved at once.
func TestPolicyChangeDuringASaveNeverPersistsTheOldPolicy(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	f.cfg.SaveEvery = time.Hour
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s-arch.jsonl"), assistant("s-arch", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 100}, nil))
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s-loc.jsonl"), assistant("s-loc", "m", "r", 0, opus, f.repo(), [4]int64{0, 0, 0, 7}, nil))
	if err := os.MkdirAll(f.cfg.CacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	svc := f.service()
	archiveKey := svc.cfg.policyKey()
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = filelock.New(filepath.Join(f.cfg.CacheDir, ".cache.lock"), time.Second).With(func() error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	svc.Snapshot()
	deadline := time.Now().Add(5 * time.Second)
	for {
		svc.mu.Lock()
		published := svc.cur != nil && svc.cur.key == archiveKey
		svc.mu.Unlock()
		if published {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the archive scan was never published")
		}
		time.Sleep(time.Millisecond)
	}
	if err := svc.SetArchiveDir(""); err != nil {
		t.Fatal(err)
	}
	close(release)
	settle(svc)
	var dc diskCache
	data, err := os.ReadFile(svc.cachePath())
	if err != nil || json.Unmarshal(data, &dc) != nil {
		t.Fatalf("no cache written for the new policy: %v", err)
	}
	if dc.Policy == archiveKey || strings.Contains(string(data), "s-arch") {
		t.Fatal("the archive policy's state was persisted after the archive was turned off")
	}
}
