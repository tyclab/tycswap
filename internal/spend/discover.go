//go:build linux

package spend

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// root is one logical source root: a name, the provider it holds and the
// directories it covers (a session-profile root covers one per profile).
type root struct {
	name     string
	provider string
	archive  bool
	diverged bool
	dirs     []string
	layout   string // "claude", "codex", "agy-brain", "agy-flat"
}

// source is one transcript file and the conversation it is a copy of.
type source struct {
	root     *root
	path     string
	group    string
	parent   string
	subagent bool
	sidecar  string
}

func (s *source) local() bool    { return !s.root.archive }
func (s *source) diverged() bool { return s.root.diverged }

// fileSig is what a file's stat says about it; equal signatures mean the
// file was not written since. Missing is a sidecar that does not exist.
type fileSig struct {
	Path    string `json:"path"`
	Dev     uint64 `json:"dev,omitempty"`
	Ino     uint64 `json:"ino,omitempty"`
	Size    int64  `json:"size,omitempty"`
	MtimeNs int64  `json:"mtime,omitempty"`
	CtimeNs int64  `json:"ctime,omitempty"`
	Missing bool   `json:"missing,omitempty"`
}

// statSig stats path without following a final symlink. A missing file is a
// Missing signature and no error; any other failure is returned as transient.
func statSig(path string) (fileSig, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileSig{Path: path, Missing: true}, nil
	}
	if err != nil {
		return fileSig{Path: path}, err
	}
	sig := fileSig{Path: path, Size: fi.Size(), MtimeNs: fi.ModTime().UnixNano()}
	if !fi.Mode().IsRegular() {
		return fileSig{Path: path, Missing: true}, nil
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		sig.Dev, sig.Ino = st.Dev, st.Ino
		sig.CtimeNs = st.Ctim.Sec*1e9 + st.Ctim.Nsec
	}
	return sig, nil
}

// roots lists the logical roots the configuration allows: this box's always,
// the archive's only when an archive directory is configured.
func (c Config) roots() []*root {
	var rs []*root
	add := func(name, provider, layout string, archive, diverged bool, dirs ...string) {
		var keep []string
		for _, d := range dirs {
			if d != "" {
				keep = append(keep, filepath.Clean(d))
			}
		}
		rs = append(rs, &root{name: name, provider: provider, layout: layout, archive: archive, diverged: diverged, dirs: keep})
	}
	claudeLive := []string{filepath.Join(c.Home, ".claude", "projects")}
	if c.ClaudeConfigDir != "" {
		claudeLive = append(claudeLive, filepath.Join(c.ClaudeConfigDir, "projects"))
	}
	add("claude:live", Claude, "claude", false, false, claudeLive...)
	add("claude:sessions", Claude, "claude", false, false, globDirs(filepath.Join(c.BackupRoot, "sessions", "*", "projects"))...)
	add("claude:groups", Claude, "claude", false, false, globDirs(filepath.Join(c.BackupRoot, "groups", "*", "profile", "projects"))...)
	parked := filepath.Join(c.StateHome, "flakelab", "state-sync", "diverged")
	add("claude:parked", Claude, "claude", false, true, parked)
	add("codex:sessions", Codex, "codex", false, false, filepath.Join(c.CodexHome, "sessions"))
	add("codex:archived", Codex, "codex", false, false, filepath.Join(c.CodexHome, "archived_sessions"))
	add("codex:parked", Codex, "codex", false, true, filepath.Join(parked, "codex"))
	add("agy:brain", Agy, "agy-brain", false, false, filepath.Join(c.AgyHome, "brain"))
	add("agy:parked", Agy, "agy-flat", false, true, filepath.Join(parked, "agy"))
	if a := c.archiveDir(); a != "" {
		add("archive:claude", Claude, "claude", true, false, filepath.Join(a, "claude", "projects"))
		add("archive:claude-diverged", Claude, "claude", true, true, filepath.Join(a, "claude", "diverged"))
		add("archive:codex", Codex, "codex", true, false, filepath.Join(a, "codex", "sessions"))
		add("archive:codex-diverged", Codex, "codex", true, true, filepath.Join(a, "codex", "diverged"))
		add("archive:agy", Agy, "agy-flat", true, false, filepath.Join(a, "agy", "conversations"))
		add("archive:agy-diverged", Agy, "agy-flat", true, true, filepath.Join(a, "agy", "diverged"))
	}
	return rs
}

func globDirs(pattern string) []string {
	m, _ := filepath.Glob(pattern)
	sort.Strings(m)
	return m
}

// discovery is what one walk of the roots found: unavailable roots could not
// be read at all this time, partial ones had a folder that could not be read.
type discovery struct {
	groups      map[string][]*source
	status      []RootStatus
	unavailable map[string]bool
	partial     map[string]bool
}

// discover walks every root. Directory links below a root are not followed and
// file links are skipped; a file reached twice (same device and inode) counts
// once, so two names for one root read it once.
func discover(rs []*root) discovery {
	d := discovery{groups: map[string][]*source{}, unavailable: map[string]bool{}, partial: map[string]bool{}}
	seenDir := map[string]bool{}
	seenFile := map[[2]uint64]bool{}
	for _, r := range rs {
		st := RootStatus{Name: r.name, Archive: r.archive}
		for _, dir := range r.dirs {
			real, err := filepath.EvalSymlinks(dir)
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					d.unavailable[r.name] = true
				}
				continue
			}
			if seenDir[real] {
				continue
			}
			seenDir[real] = true
			if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
				continue
			}
			st.Present = true
			found, partial, err := walkRoot(r, real)
			if err != nil {
				d.unavailable[r.name] = true
			}
			if partial {
				d.partial[r.name] = true
			}
			for _, s := range found {
				if sig, err := statSig(s.path); err == nil && !sig.Missing {
					id := [2]uint64{sig.Dev, sig.Ino}
					if sig.Ino != 0 && seenFile[id] {
						continue
					}
					seenFile[id] = true
				}
				st.Files++
				d.groups[s.group] = append(d.groups[s.group], s)
			}
		}
		d.status = append(d.status, st)
	}
	return d
}

// walkRoot lists the transcripts below one root directory; partial reports a
// folder below it that could not be read.
func walkRoot(r *root, dir string) (out []*source, partial bool, err error) {
	if r.layout == "agy-brain" {
		out, err = walkAgyBrain(r, dir)
		return out, false, err
	}
	err = filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			partial = partial || !errors.Is(err, fs.ErrNotExist)
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		if e.IsDir() {
			// The parked Claude root also holds Codex's and agy's parked trees.
			if r.layout == "claude" && r.diverged && (rel == "codex" || rel == "agy") {
				return fs.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() {
			return nil
		}
		if s := classify(r, rel, path); s != nil {
			out = append(out, s)
		}
		return nil
	})
	return out, partial, err
}

// classify maps a file below a root to the conversation it is a copy of, or
// nil when it is not a transcript of that root's layout.
func classify(r *root, rel, path string) *source {
	parts := strings.Split(rel, string(filepath.Separator))
	name := parts[len(parts)-1]
	switch r.layout {
	case "claude":
		stem, ok := strings.CutSuffix(name, ".jsonl")
		if !ok {
			return nil
		}
		group, ok := copyStem(stem, r.diverged)
		if !ok {
			return nil
		}
		s := &source{root: r, path: path, group: Claude + ":" + group}
		// An agent lives in <session>/subagents/, a workflow run's agent in
		// <session>/subagents/workflows/<run>/.
		switch {
		case len(parts) == 2:
		case strings.HasPrefix(group, "agent-") && len(parts) >= 4 && parts[2] == "subagents" &&
			(len(parts) == 4 || len(parts) == 6 && parts[3] == "workflows"):
			s.subagent, s.parent = true, parts[1]
			s.sidecar = filepath.Join(filepath.Dir(path), group+".meta.json")
		default:
			return nil
		}
		return s
	case "codex":
		base := strings.TrimSuffix(name, ".zst")
		stem, ok := strings.CutSuffix(base, ".jsonl")
		if !ok || !strings.HasPrefix(stem, "rollout-") {
			return nil
		}
		group, ok := copyStem(stem, r.diverged)
		if !ok {
			return nil
		}
		return &source{root: r, path: path, group: Codex + ":" + group}
	case "agy-flat":
		stem, ok := strings.CutSuffix(name, ".jsonl")
		if !ok || len(parts) != 1 {
			return nil
		}
		group, ok := copyStem(stem, r.diverged)
		if !ok {
			return nil
		}
		return &source{root: r, path: path, group: Agy + ":" + group}
	}
	return nil
}

// copyStem is the conversation a file stem names: a diverged copy is named
// <stem>.<stamp>-<distro>, any other has no dot in its stem.
func copyStem(stem string, diverged bool) (string, bool) {
	i := strings.IndexByte(stem, '.')
	switch {
	case stem == "":
		return "", false
	case diverged && i > 0:
		return stem[:i], true
	case i < 0:
		return stem, true
	}
	return "", false
}

// walkAgyBrain finds agy's full transcripts, one per conversation folder,
// without descending into the folders' other files.
func walkAgyBrain(r *root, dir string) ([]*source, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []*source
	for _, e := range entries {
		if !e.IsDir() || strings.ContainsRune(e.Name(), '.') {
			continue
		}
		path := filepath.Join(dir, e.Name(), ".system_generated", "logs", "transcript_full.jsonl")
		if !plainPath(dir, path) {
			continue
		}
		out = append(out, &source{root: r, path: path, group: Agy + ":" + e.Name()})
	}
	return out, nil
}

// readPlainFile reads path when it is a regular file and not a link, as
// statSig sees it: a sidecar behind a link is no sidecar.
func readPlainFile(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	return io.ReadAll(io.LimitReader(f, 1<<20))
}

// plainPath reports whether path below base exists as a regular file reached
// through no link.
func plainPath(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return false
	}
	p := base
	parts := strings.Split(rel, string(filepath.Separator))
	for i, seg := range parts {
		p = filepath.Join(p, seg)
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&fs.ModeSymlink != 0 {
			return false
		}
		if i == len(parts)-1 {
			return fi.Mode().IsRegular()
		}
	}
	return false
}
