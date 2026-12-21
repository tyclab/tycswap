//go:build linux

// Package storemigrate implements `tycswap migrate`: a one-time COPY of the store
// this fork came from (claude-swap's data directory) into tycswap's own store.
//
// The rule is "copy once, never touch the old store":
// the old directory may still belong to another installed tool, so this package
// only ever reads it. It copies only into a store that is empty or holds a part
// of this same copy: a rerun after an interrupted copy resumes it (copies what
// is missing, verifies byte for byte what is there), and anything else in the
// new store refuses the run, so it can never merge or clobber.
// The layout inside the store is unchanged; only two kinds of name change on
// the way: the log (claude-swap.log* → tycswap.log*) and the per-profile marker
// files (.cswap-* → .tycswap-*).
package storemigrate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
)

// Store modes: every directory 0700, every file 0600, whatever the source had.
const (
	dirMode  fs.FileMode = 0o700
	fileMode fs.FileMode = 0o600
)

const (
	oldLogName    = "claude-swap.log"
	newLogName    = "tycswap.log"
	oldMarkerPfx  = ".cswap-"
	newMarkerPfx  = ".tycswap-"
	lockName      = ".lock"
	codexDir      = "codex"
	agyDir        = "agy"
	cacheDir      = "cache"
	migrationsLog = ".migrations.json"
	// statuslineFile is derived state each store's owner rebuilds from its
	// own roster and cache: the old store's (another tool's) is
	// never copied, and the new store's own never makes it non-empty.
	statuslineFile = "statusline.json"
)

// ErrNoOldStore is returned when no old store with data exists.
var ErrNoOldStore = errors.New("no old store to copy")

// ErrNotEmpty is returned (wrapped) when the new store holds data that is not
// part of a copy of the old store.
var ErrNotEmpty = errors.New("the tycswap store is not empty")

// ErrConflict is returned (wrapped) when a path the copy would write already
// exists in the new store with different content.
var ErrConflict = errors.New("the tycswap store differs from the old store")

// Options configures Run. Zero fields take the production defaults.
type Options struct {
	// NewRoot is tycswap's store; default paths.GetBackupRoot().
	NewRoot string
	// OldRoots are the candidate old stores in preference order; default
	// paths.OldBackupRoots().
	OldRoots []string
	// DryRun reports what would be copied and writes nothing.
	DryRun bool
}

// Entry is one copied path, relative to the store roots.
type Entry struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"` // "dir" | "file" | "symlink"
}

// Report is what Run copied (or, in a dry run, would copy).
type Report struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	DryRun  bool     `json:"dryRun"`
	Entries []Entry  `json:"entries"`
	Skipped []string `json:"skipped"`
	// Verified lists paths (relative to To) a resumed run found already
	// copied, byte for byte; they were not written again.
	Verified []string `json:"verified"`
	// Resumed is true when the new store already held part of the copy.
	Resumed bool `json:"resumed"`
}

// Counts returns the number of directories, files and symlinks in the report.
func (r Report) Counts() (dirs, files, links int) {
	for _, e := range r.Entries {
		switch e.Kind {
		case "dir":
			dirs++
		case "file":
			files++
		case "symlink":
			links++
		}
	}
	return
}

// IsEmpty reports whether root is absent or holds nothing but what any run lays
// down without user data: the lock file, the cache, the log, the migrations
// ledger, and codex/ or agy/ directories holding only the same.
func IsEmpty(root string) bool {
	return onlyThrowaway(root, true)
}

func onlyThrowaway(dir string, top bool) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return os.IsNotExist(err)
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case isLockFile(name), name == cacheDir:
			continue
		case top && (strings.HasPrefix(name, newLogName) || strings.HasPrefix(name, oldLogName)):
			continue
		case top && (name == migrationsLog || name == statuslineFile):
			continue
		case top && (name == codexDir || name == agyDir) && e.IsDir():
			if onlyThrowaway(filepath.Join(dir, name), false) {
				continue
			}
		}
		return false
	}
	return true
}

// FindOld returns the first candidate that is a directory holding data.
func FindOld(roots []string) (string, bool) {
	for _, r := range roots {
		if r == "" {
			continue
		}
		if fi, err := os.Stat(r); err == nil && fi.IsDir() && !IsEmpty(r) {
			return r, true
		}
	}
	return "", false
}

// Hint is the one-line notice every other command prints on stderr while the
// new store is empty and an old one exists; "" when there is nothing to say.
func Hint(newRoot string, oldRoots []string) string {
	if !IsEmpty(newRoot) {
		return ""
	}
	old, ok := FindOld(oldRoots)
	if !ok || samePath(old, newRoot) {
		return ""
	}
	return fmt.Sprintf("a claude-swap store exists at %s; `tycswap migrate` copies it once", old)
}

// Run copies the old store into the new one, once. It never writes, moves or
// deletes anything under the old root.
func Run(o Options) (Report, error) {
	if o.NewRoot == "" {
		o.NewRoot = paths.GetBackupRoot()
	}
	if o.OldRoots == nil {
		o.OldRoots = paths.OldBackupRoots()
	}

	old, ok := FindOld(o.OldRoots)
	if !ok || samePath(old, o.NewRoot) {
		return Report{To: o.NewRoot, DryRun: o.DryRun}, ErrNoOldStore
	}
	rep := Report{From: old, To: o.NewRoot, DryRun: o.DryRun}

	plan, err := planTree(old)
	if err != nil {
		return rep, err
	}
	if !IsEmpty(o.NewRoot) {
		// Check only: nothing is removed before the lock is held.
		if err := checkResumable(o.NewRoot, plan, false); err != nil {
			return rep, err
		}
		rep.Resumed = true
	}

	if !o.DryRun {
		// Hold tycswap's own store lock so no tycswap command writes the new
		// store mid-copy. The old store is not locked: it is only read, and its
		// owner writes every file by atomic rename, so each file read is whole.
		if err := os.MkdirAll(o.NewRoot, dirMode); err != nil {
			return rep, fmt.Errorf("create %s: %w", o.NewRoot, err)
		}
		lock := filelock.New(filepath.Join(o.NewRoot, lockName), 0)
		got, err := lock.Acquire(0)
		if err != nil {
			return rep, fmt.Errorf("lock %s: %w", o.NewRoot, err)
		}
		if !got {
			return rep, fmt.Errorf("lock %s: another tycswap command holds it; retry when it finishes", o.NewRoot)
		}
		defer lock.Release()
		// Re-check under the lock: a command may have written in between.
		// Temp files an interrupted copy left are removed in this pass only.
		if !IsEmpty(o.NewRoot) {
			if err := checkResumable(o.NewRoot, plan, true); err != nil {
				return rep, err
			}
			rep.Resumed = true
		}
	}

	if err := copyTree(old, o.NewRoot, o.DryRun, &rep); err != nil {
		return rep, err
	}
	return rep, nil
}

// newName maps one path component of the old store to its name in the new one.
func newName(name string, top bool) string {
	if top && strings.HasPrefix(name, oldLogName) {
		return newLogName + strings.TrimPrefix(name, oldLogName)
	}
	if strings.HasPrefix(name, oldMarkerPfx) {
		return newMarkerPfx + strings.TrimPrefix(name, oldMarkerPfx)
	}
	return name
}

// copyTree copies the old store's tree into dst.
func copyTree(src, dst string, dryRun bool, rep *Report) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		parts := strings.Split(rel, string(filepath.Separator))
		for i := range parts {
			parts[i] = newName(parts[i], i == 0)
		}
		toRel := filepath.Join(parts...)
		target := filepath.Join(dst, toRel)
		name := d.Name()

		switch {
		case d.Type()&fs.ModeSymlink != 0:
			// A session profile links shared items into ~/.claude; copy the
			// link itself, never what it points at.
			link, err := os.Readlink(p)
			if err != nil {
				return fmt.Errorf("read link %s: %w", p, err)
			}
			if existing, err := os.Readlink(target); err == nil {
				if existing != link {
					return conflict(dst, toRel)
				}
				rep.Verified = append(rep.Verified, toRel)
				return nil
			}
			rep.Entries = append(rep.Entries, Entry{From: rel, To: toRel, Kind: "symlink"})
			if dryRun {
				return nil
			}
			if err := os.Symlink(link, target); err != nil {
				return fmt.Errorf("link %s: %w", target, err)
			}
		case d.IsDir():
			if fi, err := os.Lstat(target); err == nil {
				if !fi.IsDir() {
					return conflict(dst, toRel)
				}
				// Created by an interrupted run; its contents are checked
				// one by one. Its mode is set again: a resumed copy promises
				// the store's modes as much as a fresh one.
				return pinMode(target, dirMode, dryRun)
			}
			rep.Entries = append(rep.Entries, Entry{From: rel, To: toRel, Kind: "dir"})
			if dryRun {
				return nil
			}
			if err := os.MkdirAll(target, dirMode); err != nil {
				return fmt.Errorf("create %s: %w", target, err)
			}
			if err := os.Chmod(target, dirMode); err != nil {
				return fmt.Errorf("chmod %s: %w", target, err)
			}
		case d.Type().IsRegular():
			if isLockFile(name) {
				// Lock files carry no data and are created on demand; the
				// new root's lock is the one this run holds.
				rep.Skipped = append(rep.Skipped, rel)
				return nil
			}
			if toRel == statuslineFile {
				// The old producer's derived state; tycswap
				// publishes its own on its next write.
				rep.Skipped = append(rep.Skipped, rel)
				return nil
			}
			if _, err := os.Lstat(target); err == nil {
				if throwawayTop(toRel) {
					// The new store's own log, cache or ledger, written since
					// the interrupted run: keep it.
					rep.Skipped = append(rep.Skipped, rel)
					return nil
				}
				same, err := sameFile(p, target)
				if err != nil {
					return err
				}
				if !same {
					return conflict(dst, toRel)
				}
				rep.Verified = append(rep.Verified, toRel)
				return pinMode(target, fileMode, dryRun)
			}
			rep.Entries = append(rep.Entries, Entry{From: rel, To: toRel, Kind: "file"})
			if dryRun {
				return nil
			}
			if err := copyFile(p, target); err != nil {
				return err
			}
		default:
			rep.Skipped = append(rep.Skipped, rel)
		}
		return nil
	})
}

// planned is one path the copy would write, keyed by its path in the new store.
type planned struct {
	src  string // absolute path in the old store
	kind string // "dir" | "file" | "symlink"
}

// planTree maps every path the copy would write (relative to the new root) to
// its source, applying the same name changes copyTree does.
func planTree(src string) (map[string]planned, error) {
	plan := map[string]planned{}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		rel, err := filepath.Rel(src, p)
		if err != nil || rel == "." {
			return err
		}
		parts := strings.Split(rel, string(filepath.Separator))
		for i := range parts {
			parts[i] = newName(parts[i], i == 0)
		}
		toRel := filepath.Join(parts...)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			plan[toRel] = planned{p, "symlink"}
		case d.IsDir():
			plan[toRel] = planned{p, "dir"}
		case toRel == statuslineFile:
			// Not copied (see statuslineFile).
		case d.Type().IsRegular() && !isLockFile(d.Name()):
			plan[toRel] = planned{p, "file"}
		}
		return nil
	})
	return plan, err
}

// checkResumable accepts a non-empty new store only when everything in it is
// throwaway or part of this copy: every other path must be one the copy
// writes, of the same kind, and a file byte for byte the source's, a symlink
// pointing at the same target. A file a previous run left half-written cannot
// exist (files are written by temp file and rename); such temp files are
// accepted, and removed only when removeTemps is set, which Run does in the
// pass under the store lock and never in a dry run: an unlocked pass must not
// remove a temp file a run in progress is about to rename. Nothing else is
// written.
func checkResumable(newRoot string, plan map[string]planned, removeTemps bool) error {
	return filepath.WalkDir(newRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("read %s: %w", p, err)
		}
		rel, err := filepath.Rel(newRoot, p)
		if err != nil || rel == "." {
			return err
		}
		name := d.Name()
		top := !strings.Contains(rel, string(filepath.Separator))
		switch {
		case d.IsDir() && name == cacheDir:
			return filepath.SkipDir
		case isLockFile(name):
			return nil
		case top && (name == migrationsLog || name == statuslineFile || strings.HasPrefix(name, newLogName)):
			return nil
		case top && d.IsDir() && (name == codexDir || name == agyDir) && plan[rel].kind == "" && onlyThrowaway(p, false):
			return filepath.SkipDir
		case strings.HasPrefix(name, ".tycswap-migrate-") && strings.HasSuffix(name, ".tmp"):
			if removeTemps {
				return os.Remove(p) // left by an interrupted copyFile
			}
			return nil
		}
		want, ok := plan[rel]
		if !ok {
			return fmt.Errorf("%w: %s holds %s, which is not part of a copy of the old store; "+
				"migrate copies only into an empty store or resumes its own copy, and never merges", ErrNotEmpty, newRoot, rel)
		}
		switch want.kind {
		case "dir":
			if !d.IsDir() {
				return conflict(newRoot, rel)
			}
		case "symlink":
			a, aerr := os.Readlink(want.src)
			b, berr := os.Readlink(p)
			if aerr != nil || berr != nil || a != b {
				return conflict(newRoot, rel)
			}
		case "file":
			if !d.Type().IsRegular() {
				return conflict(newRoot, rel)
			}
			same, err := sameFile(want.src, p)
			if err != nil {
				return err
			}
			if !same {
				return conflict(newRoot, rel)
			}
		}
		return nil
	})
}

func conflict(root, rel string) error {
	return fmt.Errorf("%w: %s already exists in %s with other content than the old store's; "+
		"nothing was copied — move it aside (or remove the store with `tycswap purge`) and run migrate again", ErrConflict, rel, root)
}

// throwawayTop reports whether rel (in the new store) is the log, the cache or
// the migrations ledger, which the new store may have written itself.
func throwawayTop(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if parts[0] == cacheDir || ((parts[0] == codexDir || parts[0] == agyDir) && len(parts) > 1 && parts[1] == cacheDir) {
		return true
	}
	return len(parts) == 1 && (parts[0] == migrationsLog || strings.HasPrefix(parts[0], newLogName))
}

func sameFile(a, b string) (bool, error) {
	x, err := os.ReadFile(a)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", a, err)
	}
	y, err := os.ReadFile(b)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", b, err)
	}
	return bytes.Equal(x, y), nil
}

// copyFile writes src's bytes to dst as a 0600 file, atomically (temp file in
// dst's directory, then rename), so an interrupted copy leaves no torn file.
func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}
	return writeFile(dst, data)
}

// pinMode gives an existing path the store's mode when the copy is real:
// a verified file 0600, a verified directory 0700. Windows has no POSIX
// modes to pin.
func pinMode(path string, mode fs.FileMode, dryRun bool) error {
	if dryRun || platform.IsWindows() {
		return nil
	}
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	return nil
}

// writeFile writes data to dst by temp file and rename, mode 0600.
func writeFile(dst string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tycswap-migrate-*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op after a successful rename
	if err := tmp.Chmod(fileMode); err != nil && !platform.IsWindows() {
		tmp.Close()
		return fmt.Errorf("chmod %s: %w", dst, err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write %s: %w", dst, err)
	}
	if err := atomicfile.SyncFile(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	if err := os.Rename(name, dst); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	atomicfile.SyncDir(filepath.Dir(dst))
	return nil
}

// isLockFile reports whether name is one of the store's lock files (.lock,
// .settings.lock, .mappings.lock, .autoswitch_state.lock): they carry no data
// and are created on demand.
func isLockFile(name string) bool {
	return name == lockName || (strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".lock"))
}

func samePath(a, b string) bool {
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	if ea == nil && eb == nil {
		return ra == rb
	}
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	return aa == bb
}
