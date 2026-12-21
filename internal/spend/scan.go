//go:build linux

package spend

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// fileFacts is what one read of one transcript copy found, and where the next
// read of the same file goes on from.
type fileFacts struct {
	src     *source
	sig     fileSig
	sidecar fileSig
	offset  int64
	lines   int
	crc     uint32
	skipped int
	failed  bool
	claude  *claudeFacts
	codex   *codexFacts
	agy     *agyFacts
}

var errMissing = errors.New("transcript is gone")

// readFacts brings prev up to the file as it is now. An unchanged file is not
// opened; a file that only grew is read on from where prev stopped while
// every byte before that point is unchanged (its CRC-32C); anything else (a
// rewrite of the same size or time, a new inode, a .zst, a changed sidecar)
// is read again whole. A file that changed while it was read is checked
// again on the next scan.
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
			f.claude = &claudeFacts{sidecarFork: isFork(src.sidecar)}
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
	res, err := readLines(src.path, isZst(src.path), f.offset, f.lines, f.crc, sink)
	f.offset, f.lines, f.crc = res.Offset, res.Lines, res.CRC
	f.skipped += skipped + res.Oversized
	if err != nil {
		f.failed = true
		return f, nil
	}
	if after, err := statSig(src.path); err != nil || after != sig {
		f.sig = fileSig{Path: src.path, Dev: sig.Dev, Ino: sig.Ino}
	}
	return f, nil
}

func appendable(f *fileFacts, sig, side fileSig) bool {
	if isZst(f.src.path) || f.sig.Dev != sig.Dev || f.sig.Ino != sig.Ino || f.sig.Ino == 0 ||
		sig.Size < f.offset || f.sidecar != side {
		return false
	}
	crc, ok := prefixCRC(f.src.path, f.offset)
	return ok && crc == f.crc
}

func isFork(sidecar string) bool {
	if sidecar == "" {
		return false
	}
	data, err := readPlainFile(sidecar)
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
	// Partial marks a conversation counted while a copy's root could not be
	// read: it keeps at least what it had, the copies it lost included.
	Partial bool `json:"partial,omitempty"`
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
// exist", or an archive that is not mounted or left as an empty mountpoint),
// or with a copy missing from a root that had an unreadable folder, is
// counted from the copies it has and keeps at least its previous counts, so
// it neither loses the unreadable copy nor stops counting the others.
func (sc *scanner) scan(rs []*root, archiveBase string, prev map[string]*groupResult, now time.Time) scanResult {
	d := discover(rs)
	if archiveBase != "" && !mounted(archiveBase) {
		for _, r := range rs {
			if r.archive {
				d.unavailable[r.name] = true
			}
		}
	}
	for i, st := range d.status {
		d.status[i].Unreadable = d.unavailable[st.Name] || d.partial[st.Name]
	}
	out := scanResult{groups: map[string]*groupResult{}, status: d.status}
	from := exactFrom(now)
	keep := map[string]*fileFacts{}
	keys := make([]string, 0, len(d.groups))
	for k := range d.groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		p := coarsen(prev[key], from)
		lost := p != nil && (anyUnavailable(p.Roots, d.unavailable) ||
			anyUnavailable(p.Roots, d.partial) && lostMember(p, d.groups[key]))
		g, facts := sc.group(key, d.groups[key], archiveBase, p)
		g = coarsen(g, from)
		if lost {
			g = atLeast(p, g)
		}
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
			out.groups[key] = atLeast(coarsen(g, from), nil)
		}
	}
	sc.facts = keep
	return out
}

// mounted reports whether the archive directory is there with something in
// it: a missing, unreadable or empty one is an archive that is not mounted.
func mounted(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	names, err := f.Readdirnames(1)
	return err == nil && len(names) > 0
}

// atLeast is a conversation counted from the copies it has now (cur, nil for
// none) while prev also held copies that cannot be read: each count is the
// larger of the two, which both never exceed, and the lost copies stay
// members so the next scan treats the conversation the same way until they
// can be read again.
func atLeast(prev, cur *groupResult) *groupResult {
	if cur == nil || cur == prev {
		g := *prev
		g.Partial = true
		return &g
	}
	g := *cur
	g.Partial = true
	have := map[string]bool{}
	for _, m := range g.Members {
		have[m.Path] = true
	}
	g.Members = append([]fileSig(nil), g.Members...)
	for _, m := range prev.Members {
		if !have[m.Path] {
			g.Members = append(g.Members, m)
		}
	}
	sortSigs(g.Members)
	roots := map[string]bool{}
	for _, r := range append(append([]string(nil), prev.Roots...), cur.Roots...) {
		roots[r] = true
	}
	g.Roots = g.Roots[:0:0]
	for r := range roots {
		g.Roots = append(g.Roots, r)
	}
	sort.Strings(g.Roots)
	g.Newest = max(prev.Newest, cur.Newest)
	g.Quarantined, g.Ambiguous = max(prev.Quarantined, cur.Quarantined), max(prev.Ambiguous, cur.Ambiguous)
	g.Sessions = mergeSessions(prev.Sessions, cur.Sessions)
	g.RateLimits = mergeLimits(prev.RateLimits, cur.RateLimits)
	return &g
}

func mergeSessions(prev, cur []Session) []Session {
	out := append([]Session(nil), cur...)
	for _, p := range prev {
		i := slices.IndexFunc(out, func(s Session) bool { return s.Provider == p.Provider && s.ID == p.ID })
		if i < 0 {
			out = append(out, p)
			continue
		}
		s := &out[i]
		if p.First != 0 && (s.First == 0 || p.First < s.First) {
			s.First = p.First
		}
		s.Last = max(s.Last, p.Last)
		s.Canceled, s.Errored, s.Unmeasured = max(s.Canceled, p.Canceled), max(s.Errored, p.Errored), max(s.Unmeasured, p.Unmeasured)
		s.Subagent, s.AutoReview = s.Subagent || p.Subagent, s.AutoReview || p.AutoReview
		s.CacheWriteUnreported = s.CacheWriteUnreported || p.CacheWriteUnreported
		if s.Parent == "" {
			s.Parent = p.Parent
		}
		byKey := map[sliceKey]Slice{}
		for _, sl := range s.Slices {
			byKey[keyOf(sl)] = sl
		}
		for _, sl := range p.Slices {
			k := keyOf(sl)
			c, ok := byKey[k]
			if !ok {
				byKey[k] = sl
				continue
			}
			c.Input, c.CacheWrite = max(c.Input, sl.Input), max(c.CacheWrite, sl.CacheWrite)
			c.CacheRead, c.Output = max(c.CacheRead, sl.CacheRead), max(c.Output, sl.Output)
			byKey[k] = c
		}
		s.Slices = sortedSlices(byKey)
	}
	return out
}

func mergeLimits(prev, cur []RateLimit) []RateLimit {
	seen := map[string]bool{}
	var out []RateLimit
	for _, rl := range append(append([]RateLimit(nil), cur...), prev...) {
		k, _ := json.Marshal(rl)
		if !seen[string(k)] {
			seen[string(k)] = true
			out = append(out, rl)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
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
	if prev != nil && prev.SkippedFiles == 0 && !prev.Partial && sameSigs(prev.Members, cur.Members) && sameSigs(prev.Sidecars, cur.Sidecars) {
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
