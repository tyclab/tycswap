//go:build linux

package spend

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// hashWindow is how many bytes at the start of a transcript, and before the
// point a read stopped, must be unchanged for a grown file to be read on from
// there instead of again from the start.
const hashWindow = 4096

// fileFacts is what one read of one transcript copy found, and where the next
// read of the same file goes on from.
type fileFacts struct {
	src     *source
	sig     fileSig
	sidecar fileSig
	offset  int64
	lines   int
	head    [32]byte
	tail    [32]byte
	skipped int
	failed  bool
	claude  *claudeFacts
	codex   *codexFacts
	agy     *agyFacts
}

var errMissing = errors.New("transcript is gone")

// readFacts brings prev up to the file as it is now. An unchanged file is not
// opened; a file that only grew is read on from where prev stopped while its
// first bytes and the bytes before that point are unchanged; anything else
// (a rewrite of the same size or time, a new inode, a .zst, a changed
// sidecar) is read again whole.
func readFacts(src *source, prev *fileFacts) (*fileFacts, error) {
	sig, err := statSig(src.path)
	if err != nil {
		return nil, err
	}
	if sig.Missing {
		return nil, errMissing
	}
	var side fileSig
	if src.sidecar != "" {
		if side, err = statSig(src.sidecar); err != nil {
			return nil, err
		}
	}
	if prev != nil && prev.sig == sig && prev.sidecar == side && !prev.failed {
		prev.src = src
		return prev, nil
	}
	f := prev
	if f == nil || f.failed || !appendable(f, sig, side) {
		f = &fileFacts{}
		switch src.root.provider {
		case Claude:
			f.claude = &claudeFacts{forkWait: isFork(src.sidecar)}
		case Codex:
			f.codex = &codexFacts{}
		case Agy:
			f.agy = &agyFacts{}
		}
	}
	f.src, f.sig, f.sidecar = src, sig, side
	skipped := 0
	sink := func(idx int, line []byte) {
		switch {
		case f.claude != nil:
			f.claude.line(idx, line, &skipped)
		case f.codex != nil:
			f.codex.line(idx, line, &skipped)
		case f.agy != nil:
			f.agy.line(idx, line, &skipped)
		}
	}
	res, err := readLines(src.path, isZst(src.path), f.offset, f.lines, sink)
	f.offset, f.lines = res.Offset, res.Lines
	f.skipped += skipped + res.Oversized
	if err != nil {
		f.failed = true
		return f, nil
	}
	if !isZst(src.path) {
		f.head, f.tail = windowHashes(src.path, f.offset)
	}
	return f, nil
}

func appendable(f *fileFacts, sig, side fileSig) bool {
	if isZst(f.src.path) || f.sig.Dev != sig.Dev || f.sig.Ino != sig.Ino || sig.Size <= f.sig.Size || f.sidecar != side {
		return false
	}
	head, tail := windowHashes(f.src.path, f.offset)
	return head == f.head && tail == f.tail
}

// windowHashes hashes the first hashWindow bytes before offset and the
// hashWindow bytes that end at offset.
func windowHashes(path string, offset int64) (head, tail [32]byte) {
	file, err := os.Open(path)
	if err != nil {
		return head, tail
	}
	defer file.Close()
	read := func(from, n int64) [32]byte {
		buf := make([]byte, n)
		if _, err := file.ReadAt(buf, from); err != nil && !errors.Is(err, io.EOF) {
			return [32]byte{}
		}
		return sha256.Sum256(buf)
	}
	return read(0, min(hashWindow, offset)), read(max(0, offset-hashWindow), min(hashWindow, offset))
}

func isFork(sidecar string) bool {
	if sidecar == "" {
		return false
	}
	data, err := os.ReadFile(sidecar)
	if err != nil {
		return false
	}
	var m struct {
		IsFork bool `json:"isFork"`
	}
	return json.Unmarshal(data, &m) == nil && m.IsFork
}

// groupResult is one conversation as counted, and the state of the files it
// was counted from: when none of them changed, it is used as it is.
type groupResult struct {
	Members      []fileSig   `json:"members"`
	Sidecars     []fileSig   `json:"sidecars,omitempty"`
	Roots        []string    `json:"roots"`
	Newest       int64       `json:"newest"`
	Sessions     []Session   `json:"sessions,omitempty"`
	RateLimits   []RateLimit `json:"rateLimits,omitempty"`
	SkippedLines int         `json:"skippedLines,omitempty"`
	SkippedFiles int         `json:"skippedFiles,omitempty"`
	Quarantined  int         `json:"quarantined,omitempty"`
	Ambiguous    int         `json:"ambiguous,omitempty"`
}

// projectNames names the project a working directory belongs to: the git
// checkout that holds it (a linked worktree by its main checkout), else the
// folder's own name. Names are kept once found, so a deleted worktree keeps
// the name it had.
type projectNames struct {
	home  string
	mu    sync.Mutex
	known map[string]string
}

func (p *projectNames) label(cwd string) string {
	if cwd == "" {
		return ProjectUnknown
	}
	cwd = filepath.Clean(cwd)
	p.mu.Lock()
	defer p.mu.Unlock()
	if n, ok := p.known[cwd]; ok {
		return n
	}
	n := p.resolve(cwd)
	if p.known == nil {
		p.known = map[string]string{}
	}
	p.known[cwd] = n
	return n
}

func (p *projectNames) resolve(cwd string) string {
	if cwd == p.home {
		return "~"
	}
	for d := cwd; d != p.home && d != filepath.Dir(d); d = filepath.Dir(d) {
		git := filepath.Join(d, ".git")
		fi, err := os.Lstat(git)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			return filepath.Base(d)
		}
		if main := mainCheckout(d, git); main != "" {
			return filepath.Base(main)
		}
		return filepath.Base(d)
	}
	return filepath.Base(cwd)
}

// mainCheckout is the main checkout of the linked worktree dir whose .git
// file is git, or "" when it cannot be read.
func mainCheckout(dir, git string) string {
	data, err := os.ReadFile(git)
	if err != nil {
		return ""
	}
	line, ok := strings.CutPrefix(strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0]), "gitdir:")
	if !ok {
		return ""
	}
	gitdir := strings.TrimSpace(line)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(dir, gitdir)
	}
	common, err := os.ReadFile(filepath.Join(gitdir, "commondir"))
	if err != nil {
		return ""
	}
	c := strings.TrimSpace(strings.SplitN(string(common), "\n", 2)[0])
	if !filepath.IsAbs(c) {
		c = filepath.Join(gitdir, c)
	}
	c = filepath.Clean(c)
	if filepath.Base(c) == ".git" {
		return filepath.Dir(c)
	}
	return strings.TrimSuffix(c, ".git")
}

// scanResult is one pass over every root.
type scanResult struct {
	groups map[string]*groupResult
	status []RootStatus
}

// scanner holds what survives between passes in one process: the facts of
// recently written transcripts, so a growing one is read on, not again.
type scanner struct {
	facts    map[string]*fileFacts
	projects *projectNames
	hot      time.Duration
}

// scan counts every conversation the roots hold, reusing prev's result for a
// conversation none of whose files changed. A conversation with a copy under
// a root that cannot be read right now (an error other than "does not
// exist", or an archive that is not mounted), or with a copy missing from a
// root that had an unreadable folder, keeps its previous result rather than
// being counted without that copy or dropped.
func (sc *scanner) scan(rs []*root, archiveBase string, prev map[string]*groupResult, now time.Time) scanResult {
	d := discover(rs)
	if archiveBase != "" {
		if _, err := os.Stat(archiveBase); err != nil {
			for _, r := range rs {
				if r.archive {
					d.unavailable[r.name] = true
				}
			}
		}
	}
	out := scanResult{groups: map[string]*groupResult{}, status: d.status}
	keep := map[string]*fileFacts{}
	keys := make([]string, 0, len(d.groups))
	for k := range d.groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if p := prev[key]; p != nil && (anyUnavailable(p.Roots, d.unavailable) ||
			anyUnavailable(p.Roots, d.partial) && lostMember(p, d.groups[key])) {
			out.groups[key] = p
			continue
		}
		g, facts := sc.group(key, d.groups[key], archiveBase, prev[key])
		if g == nil {
			continue
		}
		out.groups[key] = g
		if now.Unix()-g.Newest <= int64(sc.hot/time.Second) {
			for _, f := range facts {
				keep[f.src.path] = f
			}
		}
	}
	for key, g := range prev {
		if _, done := out.groups[key]; !done && (anyUnavailable(g.Roots, d.unavailable) || anyUnavailable(g.Roots, d.partial)) {
			out.groups[key] = g
		}
	}
	sc.facts = keep
	return out
}

// lostMember reports whether a file prev was counted from is not among srcs.
func lostMember(prev *groupResult, srcs []*source) bool {
	have := map[string]bool{}
	for _, s := range srcs {
		have[s.path] = true
	}
	for _, m := range prev.Members {
		if !have[m.Path] {
			return true
		}
	}
	return false
}

func anyUnavailable(roots []string, unavailable map[string]bool) bool {
	for _, r := range roots {
		if unavailable[r] {
			return true
		}
	}
	return false
}

// group counts one conversation; facts are the copies' facts it used.
func (sc *scanner) group(key string, srcs []*source, archiveBase string, prev *groupResult) (*groupResult, []*fileFacts) {
	provider, id, _ := strings.Cut(key, ":")
	var agySidecar string
	if provider == Agy && archiveBase != "" {
		agySidecar = filepath.Join(archiveBase, "agy", "conversations", id+".meta.json")
	}
	cur := &groupResult{}
	rootSet := map[string]bool{}
	for _, s := range srcs {
		sig, err := statSig(s.path)
		if err != nil {
			return prev, nil
		}
		cur.Members = append(cur.Members, sig)
		cur.Newest = max(cur.Newest, sig.MtimeNs/1e9)
		rootSet[s.root.name] = true
		if s.sidecar != "" {
			side, err := statSig(s.sidecar)
			if err != nil {
				return prev, nil
			}
			cur.Sidecars = append(cur.Sidecars, side)
		}
	}
	if agySidecar != "" {
		side, err := statSig(agySidecar)
		if err != nil {
			return prev, nil
		}
		cur.Sidecars = append(cur.Sidecars, side)
	}
	for r := range rootSet {
		cur.Roots = append(cur.Roots, r)
	}
	sort.Strings(cur.Roots)
	sortSigs(cur.Members)
	sortSigs(cur.Sidecars)
	if prev != nil && sameSigs(prev.Members, cur.Members) && sameSigs(prev.Sidecars, cur.Sidecars) {
		var kept []*fileFacts
		for _, s := range srcs {
			if f := sc.facts[s.path]; f != nil {
				kept = append(kept, f)
			}
		}
		return prev, kept
	}
	var copies []*fileFacts
	for _, s := range srcs {
		f, err := readFacts(s, sc.facts[s.path])
		if errors.Is(err, errMissing) {
			continue
		}
		if err != nil {
			return prev, nil
		}
		if f.failed {
			cur.SkippedFiles++
		}
		cur.SkippedLines += f.skipped
		copies = append(copies, f)
	}
	sort.SliceStable(copies, func(i, j int) bool {
		a, b := copies[i], copies[j]
		if a.src.diverged() != b.src.diverged() {
			return !a.src.diverged()
		}
		if a.lines != b.lines {
			return a.lines > b.lines
		}
		if a.src.local() != b.src.local() {
			return a.src.local()
		}
		return a.src.path < b.src.path
	})
	switch provider {
	case Claude:
		if s, ok := reconcileClaude(id, copies, sc.projects); ok {
			cur.Sessions = []Session{s}
		}
	case Codex:
		s, rls, q, amb := reconcileCodex(id, copies, sc.projects)
		if len(s.Slices) > 0 || len(rls) > 0 {
			cur.Sessions = []Session{s}
		}
		cur.RateLimits, cur.Quarantined, cur.Ambiguous = rls, q, amb
	case Agy:
		if s, ok := reconcileAgy(id, copies, readAgyMeta(agySidecar), sc.projects); ok {
			cur.Sessions = []Session{s}
		}
	}
	return cur, copies
}

func sortSigs(s []fileSig) { sort.Slice(s, func(i, j int) bool { return s[i].Path < s[j].Path }) }

func sameSigs(a, b []fileSig) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
