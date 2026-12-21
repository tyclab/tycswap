//go:build linux

package storemigrate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// snapshot records every path under root with its mode, mtime and contents, so
// a test can prove the old store came through a run byte-for-byte untouched.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		v := fi.Mode().String() + "|" + fi.ModTime().Format(time.RFC3339Nano)
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			l, _ := os.Readlink(p)
			v += "|->" + l
		case fi.Mode().IsRegular():
			b, _ := os.ReadFile(p)
			v += "|" + string(b)
		}
		out[p] = v
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func write(t *testing.T, p, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// oldStore lays down a small store in the old layout and returns its root.
func oldStore(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "claude-swap")
	write(t, filepath.Join(root, "sequence.json"), `{"accounts":{"1":{"email":"a@example.com"}},"sequence":[1]}`, 0o644)
	write(t, filepath.Join(root, "settings.json"), `{}`, 0o644)
	write(t, filepath.Join(root, "mappings.json"), `{}`, 0o644)
	write(t, filepath.Join(root, "credentials", ".creds-1-a@example.com.enc"), "c2VjcmV0", 0o644)
	write(t, filepath.Join(root, "configs", ".claude-config-1-a@example.com.json"), `{}`, 0o644)
	write(t, filepath.Join(root, "cache", "usage.json"), `{}`, 0o644)
	write(t, filepath.Join(root, "claude-swap.log"), "log\n", 0o644)
	write(t, filepath.Join(root, "claude-swap.log.1"), "older\n", 0o644)
	write(t, filepath.Join(root, ".lock"), "", 0o644)
	write(t, filepath.Join(root, "sessions", "1-a_example.com", ".credentials.json"), "{}", 0o644)
	write(t, filepath.Join(root, "sessions", "1-a_example.com", ".cswap-shared.json"), `{"items":[]}`, 0o644)
	write(t, filepath.Join(root, "codex", "sequence.json"), `{"accounts":[]}`, 0o644)
	if runtime.GOOS != "windows" {
		if err := os.Symlink("/nonexistent/.claude/settings.json", filepath.Join(root, "sessions", "1-a_example.com", "settings.json")); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRunCopiesOnceAndLeavesOldStoreUntouched(t *testing.T) {
	old := oldStore(t)
	before := snapshot(t, old)
	newRoot := filepath.Join(t.TempDir(), "tycswap")

	rep, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.From != old || rep.To != newRoot || rep.DryRun {
		t.Errorf("report header = %+v", rep)
	}

	for rel, want := range map[string]string{
		"sequence.json":                                 `{"accounts":{"1":{"email":"a@example.com"}},"sequence":[1]}`,
		"credentials/.creds-1-a@example.com.enc":        "c2VjcmV0",
		"configs/.claude-config-1-a@example.com.json":   `{}`,
		"tycswap.log":                                   "log\n",
		"tycswap.log.1":                                 "older\n",
		"sessions/1-a_example.com/.tycswap-shared.json": `{"items":[]}`,
		"codex/sequence.json":                           `{"accounts":[]}`,
	} {
		p := filepath.Join(newRoot, filepath.FromSlash(rel))
		b, err := os.ReadFile(p)
		if err != nil || string(b) != want {
			t.Errorf("%s = %q, %v; want %q", rel, b, err, want)
		}
		if runtime.GOOS != "windows" {
			if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
				t.Errorf("%s mode = %v, want 0600", rel, fi.Mode().Perm())
			}
		}
	}
	for _, gone := range []string{"claude-swap.log", "sessions/1-a_example.com/.cswap-shared.json"} {
		if _, err := os.Lstat(filepath.Join(newRoot, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Errorf("%s copied under its old name", gone)
		}
	}
	if runtime.GOOS != "windows" {
		for _, d := range []string{"", "credentials", "sessions", "sessions/1-a_example.com", "codex"} {
			fi, err := os.Stat(filepath.Join(newRoot, filepath.FromSlash(d)))
			if err != nil || fi.Mode().Perm() != 0o700 {
				t.Errorf("dir %q mode = %v, %v; want 0700", d, fi.Mode().Perm(), err)
			}
		}
		link, err := os.Readlink(filepath.Join(newRoot, "sessions", "1-a_example.com", "settings.json"))
		if err != nil || link != "/nonexistent/.claude/settings.json" {
			t.Errorf("symlink = %q, %v; want the link itself copied", link, err)
		}
	}

	if after := snapshot(t, old); !equalMaps(before, after) {
		t.Errorf("old store changed:\nbefore %v\nafter  %v", before, after)
	}

	// A second run of a complete copy writes nothing and verifies everything.
	rep2, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}})
	if err != nil || !rep2.Resumed || len(rep2.Entries) != 0 || len(rep2.Verified) == 0 {
		t.Errorf("second Run = %+v, %v; want a resumed no-op", rep2, err)
	}
}

func TestRunRefusesNonEmptyStore(t *testing.T) {
	old := oldStore(t)
	before := snapshot(t, old)
	newRoot := filepath.Join(t.TempDir(), "tycswap")
	write(t, filepath.Join(newRoot, "sequence.json"), `{"accounts":{}}`, 0o600)

	_, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}})
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), newRoot) || !strings.Contains(err.Error(), "sequence.json") {
		t.Fatalf("err = %v, want ErrConflict naming %s and the file", err, newRoot)
	}
	b, _ := os.ReadFile(filepath.Join(newRoot, "sequence.json"))
	if string(b) != `{"accounts":{}}` {
		t.Errorf("refused run modified the new store: %q", b)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "settings.json")); !os.IsNotExist(err) {
		t.Errorf("refused run copied files")
	}
	if !equalMaps(before, snapshot(t, old)) {
		t.Errorf("refused run changed the old store")
	}
}

func TestRunCopiesOverThrowawayOnly(t *testing.T) {
	old := oldStore(t)
	newRoot := filepath.Join(t.TempDir(), "tycswap")
	write(t, filepath.Join(newRoot, "tycswap.log"), "fresh\n", 0o600)
	write(t, filepath.Join(newRoot, "cache", "update_check.json"), "{}", 0o600)
	write(t, filepath.Join(newRoot, "agy", ".lock"), "", 0o600)
	write(t, filepath.Join(newRoot, "agy", "cache", "usage.json"), "{}", 0o600)
	if !IsEmpty(newRoot) {
		t.Fatal("a store with only logs, caches and provider lock/cache counts as empty")
	}
	write(t, filepath.Join(newRoot, "agy", "sequence.json"), `{"accounts":{}}`, 0o600)
	if IsEmpty(newRoot) {
		t.Fatal("a store with agy/sequence.json must not count as empty")
	}
	if err := os.Remove(filepath.Join(newRoot, "agy", "sequence.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestResumeAcceptsThrowawayAgyDirAndOverlappingCache(t *testing.T) {
	old := oldStore(t)
	newRoot := filepath.Join(t.TempDir(), "tycswap")
	// Simulate an interrupted run: one migrated file already copied beside agy/.lock and agy/cache.
	raw, err := os.ReadFile(filepath.Join(old, "sequence.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(newRoot, "sequence.json"), string(raw), 0o600)
	write(t, filepath.Join(newRoot, "agy", ".lock"), "", 0o600)
	write(t, filepath.Join(newRoot, "agy", "cache", "usage.json"), `{"new":true}`, 0o600)
	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
		t.Fatalf("resume with throwaway agy dir failed: %v", err)
	}

	// Overlapping agy/cache in the old store keeps the new store's cache without conflict.
	old2 := oldStore(t)
	write(t, filepath.Join(old2, "agy", "cache", "usage.json"), `{"old":true}`, 0o600)
	newRoot2 := filepath.Join(t.TempDir(), "tycswap2")
	write(t, filepath.Join(newRoot2, "agy", "cache", "usage.json"), `{"new":true}`, 0o600)
	if _, err := Run(Options{NewRoot: newRoot2, OldRoots: []string{old2}}); err != nil {
		t.Fatalf("overlapping agy/cache failed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(newRoot2, "agy", "cache", "usage.json")); err != nil || string(got) != `{"new":true}` {
		t.Fatalf("new agy/cache overwritten: %q, %v", got, err)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	old := oldStore(t)
	before := snapshot(t, old)
	newRoot := filepath.Join(t.TempDir(), "tycswap")

	rep, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}, DryRun: true})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !rep.DryRun {
		t.Error("report not marked dry run")
	}
	_, files, _ := rep.Counts()
	if files == 0 {
		t.Error("dry run listed no files")
	}
	found := false
	for _, e := range rep.Entries {
		if e.From == "claude-swap.log" && e.To == "tycswap.log" {
			found = true
		}
	}
	if !found {
		t.Errorf("dry run does not show the log rename: %+v", rep.Entries)
	}
	if _, err := os.Lstat(newRoot); !os.IsNotExist(err) {
		t.Errorf("dry run created the new store: %v", err)
	}
	if !equalMaps(before, snapshot(t, old)) {
		t.Error("dry run changed the old store")
	}
}

func TestNoOldStore(t *testing.T) {
	_, err := Run(Options{NewRoot: filepath.Join(t.TempDir(), "n"), OldRoots: []string{filepath.Join(t.TempDir(), "absent")}})
	if !errors.Is(err, ErrNoOldStore) {
		t.Errorf("err = %v, want ErrNoOldStore", err)
	}
}

func TestFindOldPrefersFirstWithData(t *testing.T) {
	empty := t.TempDir()
	old := oldStore(t)
	if got, ok := FindOld([]string{filepath.Join(t.TempDir(), "absent"), empty, old}); !ok || got != old {
		t.Errorf("FindOld = %q, %v; want %q", got, ok, old)
	}
}

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// TestRunResumesAnInterruptedCopy: a rerun after a copy that stopped part-way
// copies what is missing, verifies what is there, removes a leftover temp
// file, and keeps the new store's own log.
func TestRunResumesAnInterruptedCopy(t *testing.T) {
	old := oldStore(t)
	newRoot := filepath.Join(t.TempDir(), "tycswap")
	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
		t.Fatal(err)
	}
	// Simulate the interruption: later files never arrived, a temp file was
	// left, and a command since wrote its own log line.
	for _, rel := range []string{"settings.json", "mappings.json", "codex/sequence.json"} {
		if err := os.Remove(filepath.Join(newRoot, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(filepath.Join(newRoot, "sessions")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(newRoot, "configs", ".tycswap-migrate-123.tmp"), "half", 0o600)
	write(t, filepath.Join(newRoot, "tycswap.log"), "new log\n", 0o600)

	rep, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}})
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if !rep.Resumed {
		t.Error("not reported as resumed")
	}
	for _, rel := range []string{"settings.json", "mappings.json", "codex/sequence.json", "sessions/1-a_example.com/.tycswap-shared.json"} {
		if _, err := os.Stat(filepath.Join(newRoot, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s not copied on resume: %v", rel, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(newRoot, "tycswap.log")); string(b) != "new log\n" {
		t.Errorf("the new store's log was overwritten: %q", b)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "configs", ".tycswap-migrate-123.tmp")); !os.IsNotExist(err) {
		t.Error("leftover temp file kept")
	}
	verified := strings.Join(rep.Verified, ",")
	if !strings.Contains(verified, "sequence.json") {
		t.Errorf("verified = %v", rep.Verified)
	}
}

// TestRunResumeRefusesConflictsAndForeignData: a file changed since the
// interrupted copy, or data that is not from the old store, refuses the rerun
// before anything is written.
func TestRunResumeRefusesConflictsAndForeignData(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, newRoot string)
		want  error
	}{
		{"changed file", func(t *testing.T, newRoot string) {
			write(t, filepath.Join(newRoot, "settings.json"), `{"changed":true}`, 0o600)
		}, ErrConflict},
		{"foreign file", func(t *testing.T, newRoot string) {
			write(t, filepath.Join(newRoot, "configs", "mine.json"), `{}`, 0o600)
		}, ErrNotEmpty},
		{"file where a dir belongs", func(t *testing.T, newRoot string) {
			if err := os.RemoveAll(filepath.Join(newRoot, "sessions")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(newRoot, "sessions"), "x", 0o600)
		}, ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := oldStore(t)
			newRoot := filepath.Join(t.TempDir(), "tycswap")
			if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(newRoot, "mappings.json")); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, newRoot)
			_, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}})
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), newRoot) {
				t.Fatalf("err = %v, want %v naming the store", err, tc.want)
			}
			if _, err := os.Stat(filepath.Join(newRoot, "mappings.json")); !os.IsNotExist(err) {
				t.Error("a refused resume copied files")
			}
		})
	}
}

func containsPath(xs []string, slashPath string) bool {
	for _, x := range xs {
		if filepath.ToSlash(x) == slashPath {
			return true
		}
	}
	return false
}

// TestDryRunOfAResumeRemovesNothing: a dry run over a half-filled store
// reports the resume and leaves the interrupted run's temp file in place; the
// temp file goes only in the real run, under the lock.
func TestDryRunOfAResumeRemovesNothing(t *testing.T) {
	old := oldStore(t)
	newRoot := filepath.Join(t.TempDir(), "tycswap")
	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(newRoot, "mappings.json")); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(newRoot, "configs", ".tycswap-migrate-123.tmp")
	write(t, tmp, "half", 0o600)
	before := snapshot(t, newRoot)

	rep, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}, DryRun: true})
	if err != nil || !rep.Resumed {
		t.Fatalf("dry run = %+v, %v; want a resumed report", rep, err)
	}
	if !equalMaps(before, snapshot(t, newRoot)) {
		t.Error("the dry run changed the new store")
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Errorf("the dry run removed the temp file: %v", err)
	}

	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Error("the real run kept the temp file")
	}
	if _, err := os.Stat(filepath.Join(newRoot, "mappings.json")); err != nil {
		t.Errorf("the real run did not copy the missing file: %v", err)
	}
}

// TestResumeRestoresTheStoreModes: a rerun gives a verified file 0600 and a
// verified directory 0700 again, the modes a fresh copy writes; a dry run
// leaves them.
func TestResumeRestoresTheStoreModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no POSIX modes")
	}
	old := oldStore(t)
	newRoot := filepath.Join(t.TempDir(), "tycswap")
	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
		t.Fatal(err)
	}
	seq := filepath.Join(newRoot, "sequence.json")
	cfg := filepath.Join(newRoot, "configs")
	for p, m := range map[string]os.FileMode{seq: 0o644, cfg: 0o755} {
		if err := os.Chmod(p, m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(seq); fi.Mode().Perm() != 0o644 {
		t.Errorf("dry run changed the file mode to %v", fi.Mode().Perm())
	}
	rep, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}})
	if err != nil || !rep.Resumed {
		t.Fatalf("rerun = %+v, %v", rep, err)
	}
	if fi, _ := os.Stat(seq); fi.Mode().Perm() != 0o600 {
		t.Errorf("verified file mode = %v, want 0600", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(cfg); fi.Mode().Perm() != 0o700 {
		t.Errorf("verified dir mode = %v, want 0700", fi.Mode().Perm())
	}
}

// statusline.json is each store owner's derived state: the old
// store's is another tool's and is never copied, the new store's own does not
// make the store non-empty, and a resumed copy keeps it.
func TestStatuslineStateIsNeverCopiedAndNeverBlocks(t *testing.T) {
	old := oldStore(t)
	write(t, filepath.Join(old, statuslineFile), `{"producer":"other-tool"}`, 0o600)
	newRoot := filepath.Join(t.TempDir(), "tycswap")
	write(t, filepath.Join(newRoot, statuslineFile), `{"producer":"tycswap"}`, 0o600)
	if !IsEmpty(newRoot) {
		t.Fatal("a store holding only its own statusline.json counts as empty")
	}
	rep, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !containsPath(rep.Skipped, statuslineFile) {
		t.Errorf("skipped = %v, want the old statusline.json reported as skipped", rep.Skipped)
	}
	if b, _ := os.ReadFile(filepath.Join(newRoot, statuslineFile)); string(b) != `{"producer":"tycswap"}` {
		t.Errorf("new store's statusline.json = %q, want its own kept", b)
	}
	if _, err := Run(Options{NewRoot: newRoot, OldRoots: []string{old}}); err != nil {
		t.Errorf("rerun over a complete copy plus statusline.json: %v", err)
	}
}
