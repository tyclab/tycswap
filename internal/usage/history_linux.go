//go:build linux

package usage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/oauth"
)

// Quota history bounds: a sample is kept HistoryMaxAgeS, a series keeps at
// most HistoryMaxSamples, and the file stays under HistoryMaxBytes. An
// unchanged reading is sampled again after HistoryHeartbeatS so a flat slope
// stays visible. A reading for an account removed less than LatePollS ago
// is a poll that started before the removal and is dropped.
var (
	HistoryMaxAgeS    = 30 * 86400.0
	HistoryMaxSamples = 2000
	HistoryMaxBytes   = 4 << 20
	HistoryHeartbeatS = 1800.0
	LatePollS         = 300.0
	historyLockWait   = 2 * time.Second
)

const historySchema = 1

// QuotaSample is one reading of one window.
type QuotaSample struct {
	At       float64 `json:"t"`
	Pct      float64 `json:"pct"`
	ResetsAt int64   `json:"resetsAt,omitempty"`
}

// QuotaSeries is one window of one account generation in one reset cycle.
// Generation is opaque and private: it joins history to the identity table
// and never leaves this package's files.
type QuotaSeries struct {
	Generation string        `json:"gen"`
	Meter      string        `json:"meter"`
	Scope      string        `json:"scope,omitempty"`
	DurationS  float64       `json:"durationS,omitempty"`
	Cycle      int64         `json:"cycle"`
	Samples    []QuotaSample `json:"samples"`
}

type historyFile struct {
	SchemaVersion int            `json:"schemaVersion"`
	Provider      string         `json:"provider"`
	Series        []*QuotaSeries `json:"series"`
}

// binding ties an account identity to the generation its samples carry.
type binding struct {
	Email      string  `json:"email"`
	Org        string  `json:"organizationUuid"`
	Generation string  `json:"gen"`
	BoundAt    float64 `json:"boundAt"`
	RetiredAt  float64 `json:"retiredAt,omitempty"`
}

type identityFile struct {
	SchemaVersion int       `json:"schemaVersion"`
	Bindings      []binding `json:"bindings"`
}

// historySink writes one provider's quota history beside its usage table.
type historySink struct {
	provider string
	dir      string
	// failWrite is a test seam standing in for a failing disk.
	failWrite func(path string) error
}

func (h *historySink) historyPath() string  { return filepath.Join(h.dir, "quota-history.json") }
func (h *historySink) identityPath() string { return filepath.Join(h.dir, "quota-identities.json") }
func (h *historySink) lockPath() string     { return filepath.Join(h.dir, ".quota-history.lock") }

// EnableHistory records quota samples of this table's successful fetches,
// under provider's name, beside the table.
func (s *Store) EnableHistory(provider string) {
	s.history = &historySink{provider: provider, dir: filepath.Dir(s.path)}
}

// RetireHistory ends id's generation: a later account of the same identity
// starts a new one, and a poll still in flight for id is dropped.
func (s *Store) RetireHistory(id Identity) {
	h := s.history
	if h == nil {
		return
	}
	now := s.now()
	_ = h.locked(func(ids *identityFile, _ *historyFile) bool {
		changed := false
		for i := range ids.Bindings {
			b := &ids.Bindings[i]
			if b.Email == id.Email && b.Org == id.OrgUUID && b.RetiredAt == 0 {
				b.RetiredAt, changed = now, true
			}
		}
		return changed
	})
}

// observe samples the windows of committed successful fetches. It runs after
// the usage lock is released, takes only its own lock, and its failure never
// touches the committed usage.
func (s *Store) observe(records map[string]FetchRecord, ids map[string]Identity, now float64) {
	h := s.history
	if h == nil {
		return
	}
	type reading struct {
		id     Identity
		meters []oauth.Meter
	}
	var readings []reading
	for num, rec := range records {
		id := ids[num]
		if rec.Error != "" || rec.Sentinel != "" || rec.SkipReason != "" || len(rec.Meters) == 0 || (id.Email == "" && id.OrgUUID == "") {
			continue
		}
		readings = append(readings, reading{id, rec.Meters})
	}
	if len(readings) == 0 {
		return
	}
	_ = h.locked(func(idf *identityFile, hf *historyFile) bool {
		for _, r := range readings {
			gen, ok := idf.generation(r.id, now)
			if !ok {
				continue
			}
			for _, m := range r.meters {
				hf.add(gen, m, now)
			}
		}
		hf.prune(now)
		idf.prune(now)
		return true
	})
}

// locked runs fn on both files under the history lock and writes them when
// fn reports a change. The identity table is written first: a binding
// without samples is harmless, samples without their binding are not.
func (h *historySink) locked(fn func(*identityFile, *historyFile) bool) error {
	return filelock.New(h.lockPath(), historyLockWait).With(func() error {
		idf := readIdentities(h.identityPath())
		hf := readHistory(h.historyPath())
		hf.Provider = h.provider
		if !fn(idf, hf) {
			return nil
		}
		if err := h.write(h.identityPath(), idf); err != nil {
			return err
		}
		return h.write(h.historyPath(), hf)
	})
}

func (h *historySink) write(path string, v any) error {
	if h.failWrite != nil {
		if err := h.failWrite(path); err != nil {
			return err
		}
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data, atomicfile.Opts{})
}

func readIdentities(path string) *identityFile {
	var f identityFile
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &f) == nil && f.SchemaVersion == historySchema {
		return &f
	}
	return &identityFile{SchemaVersion: historySchema}
}

func readHistory(path string) *historyFile {
	var f historyFile
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &f) == nil && f.SchemaVersion == historySchema {
		return &f
	}
	return &historyFile{SchemaVersion: historySchema}
}

// generation is id's live generation, a new one when id has none, and ok
// false for a reading of an account retired less than LatePollS ago.
func (f *identityFile) generation(id Identity, now float64) (string, bool) {
	var retired float64
	for _, b := range f.Bindings {
		if b.Email != id.Email || b.Org != id.OrgUUID {
			continue
		}
		if b.RetiredAt == 0 {
			return b.Generation, true
		}
		retired = math.Max(retired, b.RetiredAt)
	}
	if retired > 0 && now-retired < LatePollS {
		return "", false
	}
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	gen := hex.EncodeToString(raw[:])
	f.Bindings = append(f.Bindings, binding{Email: id.Email, Org: id.OrgUUID, Generation: gen, BoundAt: now})
	return gen, true
}

// prune drops bindings retired longer ago than their samples are kept.
func (f *identityFile) prune(now float64) {
	kept := f.Bindings[:0]
	for _, b := range f.Bindings {
		if b.RetiredAt == 0 || now-b.RetiredAt < HistoryMaxAgeS {
			kept = append(kept, b)
		}
	}
	f.Bindings = kept
}

// resetCycle names the reset a reading counts toward: its reset time to the
// nearest five minutes, so the seconds a provider's reset time wanders
// between polls do not split one cycle. 0 is a window without a reset time.
func resetCycle(resetsAt string) (cycle, at int64) {
	t, err := time.Parse(time.RFC3339Nano, resetsAt)
	if err != nil {
		return 0, 0
	}
	at = t.Unix()
	return int64(math.Round(float64(at)/300)) * 300, at
}

// add samples one window. A reading is recorded when it differs from the
// series' previous one, or when that one is HistoryHeartbeatS old; a reading
// at the same instant replaces the one recorded then.
func (f *historyFile) add(gen string, m oauth.Meter, now float64) {
	if math.IsNaN(m.Pct) || math.IsInf(m.Pct, 0) {
		return
	}
	cycle, at := resetCycle(m.ResetsAt)
	var s *QuotaSeries
	for _, c := range f.Series {
		if c.Generation == gen && c.Meter == m.Name && c.Cycle == cycle {
			s = c
			break
		}
	}
	if s == nil {
		s = &QuotaSeries{Generation: gen, Meter: m.Name, Cycle: cycle}
		f.Series = append(f.Series, s)
	}
	s.Scope, s.DurationS = m.Scope, m.DurationS
	sample := QuotaSample{At: now, Pct: m.Pct, ResetsAt: at}
	i := sort.Search(len(s.Samples), func(i int) bool { return s.Samples[i].At > now })
	if i > 0 {
		prev := s.Samples[i-1]
		if prev.At == now {
			s.Samples[i-1] = sample
			return
		}
		if prev.Pct == m.Pct && prev.ResetsAt == at && now-prev.At < HistoryHeartbeatS {
			return
		}
	}
	s.Samples = append(s.Samples, QuotaSample{})
	copy(s.Samples[i+1:], s.Samples[i:])
	s.Samples[i] = sample
}

// prune keeps samples younger than HistoryMaxAgeS, the newest
// HistoryMaxSamples of each series, and drops the oldest samples of the
// whole file until it fits HistoryMaxBytes.
func (f *historyFile) prune(now float64) {
	for _, s := range f.Series {
		i := sort.Search(len(s.Samples), func(i int) bool { return now-s.Samples[i].At < HistoryMaxAgeS })
		s.Samples = s.Samples[i:]
		if n := len(s.Samples) - HistoryMaxSamples; n > 0 {
			s.Samples = s.Samples[n:]
		}
	}
	f.dropEmpty()
	for {
		data, err := json.Marshal(f)
		if err != nil || len(data) <= HistoryMaxBytes {
			return
		}
		var all []float64
		for _, s := range f.Series {
			for _, x := range s.Samples {
				all = append(all, x.At)
			}
		}
		if len(all) == 0 {
			return
		}
		sort.Float64s(all)
		cut := all[max(len(all)/20, 1)-1]
		for _, s := range f.Series {
			i := sort.Search(len(s.Samples), func(i int) bool { return s.Samples[i].At > cut })
			s.Samples = s.Samples[i:]
		}
		f.dropEmpty()
	}
}

func (f *historyFile) dropEmpty() {
	kept := f.Series[:0]
	for _, s := range f.Series {
		if len(s.Samples) > 0 {
			kept = append(kept, s)
		}
	}
	f.Series = kept
}

// QuotaHistory returns the recorded series of the account id names now, read
// without a lock (the files are replaced whole), oldest sample first, with
// the generation left out. It is nil without history or a live generation.
func (s *Store) QuotaHistory(id Identity) []QuotaSeries {
	h := s.history
	if h == nil {
		return nil
	}
	gen := ""
	for _, b := range readIdentities(h.identityPath()).Bindings {
		if b.Email == id.Email && b.Org == id.OrgUUID && b.RetiredAt == 0 {
			gen = b.Generation
		}
	}
	if gen == "" {
		return nil
	}
	var out []QuotaSeries
	for _, sr := range readHistory(h.historyPath()).Series {
		if sr.Generation == gen {
			c := *sr
			c.Generation = ""
			c.Samples = append([]QuotaSample(nil), sr.Samples...)
			out = append(out, c)
		}
	}
	return out
}
