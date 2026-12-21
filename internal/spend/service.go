//go:build linux

package spend

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	agyauth "github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/atomicfile"
	codexauth "github.com/tyclab/tycswap/internal/codex/authfile"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/paths"
)

// ArchiveEnv names the replicated transcript archive: a state root holding
// claude/, codex/ and agy/ trees. Without it no archive is read.
const ArchiveEnv = "TYCSWAP_SPEND_ARCHIVE_DIR"

// ParserVersion changes whenever the readers count differently; a cache
// written by another version is not used.
const ParserVersion = 2

const cacheSchema = 1

// Config says where transcripts and the private cache are.
type Config struct {
	Home            string
	ClaudeConfigDir string
	BackupRoot      string
	CodexHome       string
	AgyHome         string
	StateHome       string
	ArchiveDir      string
	CacheDir        string
	Location        *time.Location
	Now             func() time.Time
	// RefreshAfter is how old a snapshot may be before a read starts a new
	// scan; HotWindow how recently a transcript must have been written for its
	// facts to stay in memory; SaveEvery how often the cache file is written.
	RefreshAfter time.Duration
	HotWindow    time.Duration
	SaveEvery    time.Duration
}

// ConfigFromEnv resolves every root from the effective HOME, XDG and client
// variables, as Claude Code, Codex, agy and flakelab's state sync do.
func ConfigFromEnv() Config {
	home, _ := os.UserHomeDir()
	c := Config{
		Home:            home,
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		BackupRoot:      paths.GetBackupRoot(),
		CodexHome:       codexauth.Home(),
		AgyHome:         agyauth.Home(),
		StateHome:       filepath.Join(home, ".local", "state"),
		ArchiveDir:      os.Getenv(ArchiveEnv),
	}
	c.CacheDir = filepath.Join(c.BackupRoot, "cache", "spend")
	return c
}

func (c Config) archiveDir() string {
	if c.ArchiveDir == "" || !filepath.IsAbs(c.ArchiveDir) {
		return ""
	}
	return filepath.Clean(c.ArchiveDir)
}

func (c Config) withDefaults() Config {
	if c.Location == nil {
		c.Location = time.Local
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.RefreshAfter <= 0 {
		c.RefreshAfter = time.Minute
	}
	if c.HotWindow <= 0 {
		c.HotWindow = 6 * time.Hour
	}
	if c.SaveEvery <= 0 {
		c.SaveEvery = 5 * time.Minute
	}
	return c
}

// policyKey identifies what a snapshot may hold: the roots allowed (the
// archive among them or not), the parser version, the time zone and the
// home the roots were resolved from. A snapshot or cache file of another
// key is never served.
func (c Config) policyKey() string {
	b, _ := json.Marshal([]any{ParserVersion, c.archiveDir(), c.Home, c.ClaudeConfigDir, c.BackupRoot,
		c.CodexHome, c.AgyHome, c.StateHome, c.Location.String()})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

// ErrCacheInArchive refuses a cache directory inside the replicated archive.
var ErrCacheInArchive = errors.New("spend cache directory is inside the transcript archive")

// checkCacheDir refuses a cache directory that a link moves elsewhere or that
// lies inside the archive, so the cache never replicates.
func checkCacheDir(cacheDir, archive string) error {
	if cacheDir == "" || !filepath.IsAbs(cacheDir) {
		return fmt.Errorf("spend cache directory must be absolute: %q", cacheDir)
	}
	real := realPath(cacheDir)
	if want := filepath.Join(realPath(filepath.Dir(cacheDir)), filepath.Base(cacheDir)); real != want {
		return fmt.Errorf("spend cache directory is a link: %s", cacheDir)
	}
	if archive != "" && within(real, realPath(archive)) {
		return ErrCacheInArchive
	}
	return nil
}

// realPath resolves the links of the longest existing prefix of p.
func realPath(p string) string {
	p = filepath.Clean(p)
	var rest []string
	for {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(append([]string{r}, rest...)...)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(append([]string{p}, rest...)...)
		}
		rest = append([]string{filepath.Base(p)}, rest...)
		p = parent
	}
}

func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// state is one published scan.
type state struct {
	key    string
	groups map[string]*groupResult
	status []RootStatus
	scanAt time.Time
	snap   Snapshot
}

// Service serves the last good snapshot and refreshes it in the background,
// one scan at a time.
type Service struct {
	mu          sync.Mutex
	idle        *sync.Cond
	cfg         Config
	sc          *scanner
	cur         *state
	loadedKey   string
	running     bool
	lastAttempt time.Time
	lastErr     string
	savedAt     time.Time
}

// New returns a Service for cfg; it refuses a cache directory in the archive.
func New(cfg Config) (*Service, error) {
	cfg = cfg.withDefaults()
	if err := checkCacheDir(cfg.CacheDir, cfg.archiveDir()); err != nil {
		return nil, err
	}
	s := &Service{cfg: cfg, sc: &scanner{projects: &projectNames{home: filepath.Clean(cfg.Home)}, hot: cfg.HotWindow}}
	s.idle = sync.NewCond(&s.mu)
	return s, nil
}

// SetArchiveDir changes the archive policy. A snapshot of the old policy is
// no longer served, a scan still running for it is not published, a cache
// save of it not yet written is dropped, and the new policy's first scan is
// saved at once.
func (s *Service) SetArchiveDir(dir string) error {
	if err := checkCacheDir(s.cfg.CacheDir, filepath.Clean(dir)); dir != "" && err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	before := s.cfg.policyKey()
	s.cfg.ArchiveDir = dir
	if s.cfg.policyKey() != before {
		s.savedAt = time.Time{}
	}
	return nil
}

// Snapshot returns the last good snapshot of the current policy (from memory,
// else from the cache file) and starts a scan when it is older than
// RefreshAfter. It never waits for a scan.
func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.cfg.Now()
	s.ensureLocked()
	if (s.cur == nil || now.Sub(s.cur.scanAt) >= s.cfg.RefreshAfter) && !s.running {
		s.startLocked()
	}
	return s.snapshotLocked(now)
}

// Rescan starts a scan now unless one runs, and returns the last good
// snapshot without waiting: a retry after reads failed.
func (s *Service) Rescan() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLocked()
	if !s.running {
		s.startLocked()
	}
	return s.snapshotLocked(s.cfg.Now())
}

// Refresh runs a scan now and returns its snapshot.
func (s *Service) Refresh() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.running {
		s.idle.Wait()
	}
	s.ensureLocked()
	s.startLocked()
	for s.running {
		s.idle.Wait()
	}
	return s.snapshotLocked(s.cfg.Now())
}

// ensureLocked drops a snapshot of another policy and, once per policy,
// loads the cache file written under it.
func (s *Service) ensureLocked() {
	key := s.cfg.policyKey()
	if s.cur != nil && s.cur.key != key {
		s.cur = nil
	}
	if s.cur == nil && s.loadedKey != key {
		s.loadedKey = key
		s.cur = s.load(key)
	}
}

func (s *Service) startLocked() {
	s.running = true
	s.lastAttempt = s.cfg.Now()
	cfg := s.cfg
	var prev map[string]*groupResult
	if s.cur != nil && s.cur.key == cfg.policyKey() {
		prev = s.cur.groups
	}
	go s.run(cfg, prev)
}

// scanStarted is a test seam that runs as a scan starts.
var scanStarted func()

func (s *Service) run(cfg Config, prev map[string]*groupResult) {
	if scanStarted != nil {
		scanStarted()
	}
	key := cfg.policyKey()
	res := s.sc.scan(cfg.roots(), cfg.archiveDir(), prev, cfg.Now())
	st := &state{key: key, groups: res.groups, status: res.status, scanAt: cfg.Now()}
	st.snap = assemble(st, cfg.archiveDir() != "")
	s.mu.Lock()
	published := s.cfg.policyKey() == key
	if published {
		s.cur = st
	}
	save := published && (s.savedAt.IsZero() || st.scanAt.Sub(s.savedAt) >= s.cfg.SaveEvery)
	if save {
		s.savedAt = st.scanAt
	}
	s.mu.Unlock()
	var err error
	if save {
		err = s.save(cfg, st)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if save {
		s.lastErr = ""
		if err != nil {
			s.lastErr = "cache not written: " + err.Error()
		}
	}
	// A scan of a policy that changed meanwhile is not served: scan again.
	s.running = false
	if s.cfg.policyKey() != key {
		s.startLocked()
	}
	s.idle.Broadcast()
}

func (s *Service) snapshotLocked(now time.Time) Snapshot {
	var snap Snapshot
	if s.cur != nil {
		snap = s.cur.snap
		snap.Coverage.AgeSeconds = now.Sub(s.cur.scanAt).Seconds()
	} else {
		snap.Coverage.ArchiveConfigured = s.cfg.archiveDir() != ""
		snap.Coverage.LogicalRoots = []RootStatus{}
		snap.Sessions, snap.RateLimits = []Session{}, []RateLimit{}
	}
	snap.Coverage.Refreshing = s.running
	if !s.lastAttempt.IsZero() {
		snap.Coverage.LastAttemptAt = s.lastAttempt.UTC()
	}
	snap.Coverage.LastError = s.lastErr
	return snap
}

// assemble builds a state's snapshot once, when it is published.
func assemble(st *state, archiveConfigured bool) Snapshot {
	snap := Snapshot{Sessions: []Session{}, RateLimits: []RateLimit{}}
	cov := &snap.Coverage
	cov.LogicalRoots = st.status
	cov.ArchiveConfigured = archiveConfigured
	cov.LastScanAt = st.scanAt.UTC()
	var from, to int64
	for _, g := range st.groups {
		snap.Sessions = append(snap.Sessions, g.Sessions...)
		snap.RateLimits = append(snap.RateLimits, g.RateLimits...)
		cov.SkippedLines += g.SkippedLines
		cov.SkippedFiles += g.SkippedFiles
		cov.Quarantined += g.Quarantined
		cov.AmbiguousForks += g.Ambiguous
		if g.Partial {
			cov.Partial++
		}
		for _, se := range g.Sessions {
			if len(se.Slices) == 0 {
				continue
			}
			if from == 0 || se.First < from {
				from = se.First
			}
			to = max(to, se.Last)
		}
	}
	for _, r := range st.status {
		cov.ArchivePresent = cov.ArchivePresent || (r.Archive && r.Present)
	}
	cov.DateFrom, cov.DateTo = unix(from), unix(to)
	sort.Slice(snap.Sessions, func(i, j int) bool {
		a, b := snap.Sessions[i], snap.Sessions[j]
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		return a.ID < b.ID
	})
	sort.SliceStable(snap.RateLimits, func(i, j int) bool { return snap.RateLimits[i].At < snap.RateLimits[j].At })
	snap.HasData = true
	return snap
}

// diskCache is the private cache file: counted numbers, model names, project
// names and file signatures, never a transcript's text.
type diskCache struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Policy        string                  `json:"policy"`
	ScanAt        int64                   `json:"scanAt"`
	Status        []RootStatus            `json:"status"`
	Groups        map[string]*groupResult `json:"groups"`
}

func (s *Service) cachePath() string { return filepath.Join(s.cfg.CacheDir, "cache.json") }

func (s *Service) load(key string) *state {
	data, err := os.ReadFile(s.cachePath())
	if err != nil {
		return nil
	}
	var dc diskCache
	if json.Unmarshal(data, &dc) != nil || dc.SchemaVersion != cacheSchema || dc.Policy != key || dc.Groups == nil {
		return nil
	}
	st := &state{key: key, groups: dc.Groups, status: dc.Status, scanAt: time.Unix(dc.ScanAt, 0)}
	st.snap = assemble(st, s.cfg.archiveDir() != "")
	return st
}

// save writes st, scanned under cfg, unless the policy changed before the
// write: the check is made under the cache lock, which every save holds.
func (s *Service) save(cfg Config, st *state) error {
	if err := checkCacheDir(cfg.CacheDir, cfg.archiveDir()); err != nil {
		return err
	}
	data, err := json.Marshal(diskCache{SchemaVersion: cacheSchema, Policy: st.key, ScanAt: st.scanAt.Unix(),
		Status: st.status, Groups: st.groups})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.CacheDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return filelock.New(filepath.Join(cfg.CacheDir, ".cache.lock"), 2*time.Second).With(func() error {
		s.mu.Lock()
		current := s.cfg.policyKey() == st.key
		s.mu.Unlock()
		if !current {
			return nil
		}
		return atomicfile.Write(filepath.Join(cfg.CacheDir, "cache.json"), data, atomicfile.Opts{})
	})
}
