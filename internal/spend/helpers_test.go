//go:build linux

package spend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// base is the synthetic transcripts' clock: every record is stamped from it.
var base = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

func at(min int) string { return base.Add(time.Duration(min) * time.Minute).Format(time.RFC3339Nano) }

// fx is one temporary box: a home with every client's folders, a backup
// root, a state home and a private cache, all below t.TempDir().
type fx struct {
	t    *testing.T
	root string
	cfg  Config
}

func newFx(t *testing.T) *fx {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv(ArchiveEnv, "")
	return &fx{t: t, root: root, cfg: Config{
		Home:       home,
		BackupRoot: filepath.Join(home, ".local", "share", "tycswap"),
		CodexHome:  filepath.Join(home, ".codex"),
		AgyHome:    filepath.Join(home, ".gemini", "antigravity-cli"),
		StateHome:  filepath.Join(home, ".local", "state"),
		CacheDir:   filepath.Join(root, "cache"),
		Location:   time.UTC,
		SaveEvery:  time.Nanosecond,
	}}
}

func (f *fx) archive() string {
	a := filepath.Join(f.root, "archive")
	f.cfg.ArchiveDir = a
	if err := os.MkdirAll(a, 0o755); err != nil {
		f.t.Fatal(err)
	}
	return a
}

func (f *fx) claudeDir() string { return filepath.Join(f.cfg.Home, ".claude", "projects") }
func (f *fx) parked() string {
	return filepath.Join(f.cfg.StateHome, "flakelab", "state-sync", "diverged")
}
func (f *fx) repo() string { return filepath.Join(f.cfg.Home, "git", "alpha") }

// write replaces path with lines, each ending in a newline.
func (f *fx) write(path string, lines ...string) string {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return path
}

func (f *fx) appendRaw(path, text string) {
	f.t.Helper()
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		f.t.Fatal(err)
	}
	defer fh.Close()
	if _, err := fh.WriteString(text); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) service() *Service {
	f.t.Helper()
	s, err := New(f.cfg)
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

// cold counts everything again from nothing: a fresh service, no cache.
func (f *fx) cold() Snapshot {
	f.t.Helper()
	c := f.cfg
	c.CacheDir = filepath.Join(f.t.TempDir(), "cold")
	s, err := New(c)
	if err != nil {
		f.t.Fatal(err)
	}
	return s.Refresh()
}

// parity fails unless a warm snapshot counts exactly what a cold one does.
func parity(t *testing.T, warm, cold Snapshot) {
	t.Helper()
	w, c := counted(warm), counted(cold)
	if w != c {
		t.Fatalf("warm and cold scans differ:\nwarm %s\ncold %s", w, c)
	}
}

func counted(s Snapshot) string {
	b, _ := json.Marshal(struct {
		S []Session
		R []RateLimit
		L int
		F int
		Q int
		A int
	}{s.Sessions, s.RateLimits, s.Coverage.SkippedLines, s.Coverage.SkippedFiles, s.Coverage.Quarantined, s.Coverage.AmbiguousForks})
	return string(b)
}

// tokens sums a provider's four components over a snapshot.
func tokens(s Snapshot, provider string) (in, cw, cr, out int64) {
	for _, se := range s.Sessions {
		if se.Provider != provider {
			continue
		}
		for _, sl := range se.Slices {
			in += sl.Input
			cw += sl.CacheWrite
			cr += sl.CacheRead
			out += sl.Output
		}
	}
	return
}

func total(s Snapshot, provider string) int64 {
	in, cw, cr, out := tokens(s, provider)
	return in + cw + cr + out
}

func session(t *testing.T, s Snapshot, provider, id string) Session {
	t.Helper()
	for _, se := range s.Sessions {
		if se.Provider == provider && se.ID == id {
			return se
		}
	}
	t.Fatalf("no %s session %q in %s", provider, id, counted(s))
	return Session{}
}

func byModel(se Session) map[string]int64 {
	m := map[string]int64{}
	for _, sl := range se.Slices {
		m[sl.Model] += sl.Total()
	}
	return m
}

func byProject(s Snapshot, provider string) map[string]int64 {
	m := map[string]int64{}
	for _, se := range s.Sessions {
		if se.Provider == provider {
			for _, sl := range se.Slices {
				m[sl.Project] += sl.Total()
			}
		}
	}
	return m
}

// jsonl encodes one record as the clients write it: compact, with <, > and
// & unescaped.
func jsonl(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// settle waits until no scan or cache write of s is running.
func settle(s *Service) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.running {
		s.idle.Wait()
	}
}

type obj = map[string]any

// assistant is one Claude assistant record: usage is input, cache write,
// cache read, output.
func assistant(sid, msg, req string, minute int, model, cwd string, usage [4]int64, extra obj) string {
	r := obj{"type": "assistant", "timestamp": at(minute), "sessionId": sid, "uuid": sid + "-" + msg + "-" + req + "-" + at(minute),
		"cwd": cwd, "message": obj{"id": msg, "model": model, "role": "assistant",
			"content": []any{obj{"type": "text", "text": "x"}},
			"usage": obj{"input_tokens": usage[0], "cache_creation_input_tokens": usage[1],
				"cache_read_input_tokens": usage[2], "output_tokens": usage[3]}}}
	if req != "" {
		r["requestId"] = req
	}
	for k, v := range extra {
		r[k] = v
	}
	return jsonl(r)
}

func userText(sid, text string, minute int) string {
	return jsonl(obj{"type": "user", "timestamp": at(minute), "sessionId": sid,
		"message": obj{"role": "user", "content": []any{obj{"type": "text", "text": text}}}})
}

func codexMetaLine(minute int, payload obj) string {
	return jsonl(obj{"timestamp": at(minute), "type": "session_meta", "payload": payload})
}

func codexTurnLine(minute int, model, cwd string) string {
	return jsonl(obj{"timestamp": at(minute), "type": "turn_context", "payload": obj{"model": model, "cwd": cwd}})
}

// codexCount is a token_count event: running totals of input (cached
// included), cached input, output (reasoning included) and reasoning.
func codexCount(minute int, in, cached, out, reasoning int64, limits obj) string {
	p := obj{"type": "token_count", "info": obj{"total_token_usage": obj{"input_tokens": in, "cached_input_tokens": cached,
		"output_tokens": out, "reasoning_output_tokens": reasoning, "total_tokens": in + out}}}
	if limits != nil {
		p["rate_limits"] = limits
	}
	return jsonl(obj{"timestamp": at(minute), "type": "event_msg", "payload": p})
}

func agyLine(step int, typ, status string, minute int, model string, in, cr, out int64) string {
	r := obj{"type": typ, "status": status, "step_index": step, "created_at": at(minute), "source": "MODEL",
		"input_tokens": in, "cache_read_tokens": cr, "output_tokens": out}
	if model != "" {
		r["model"] = model
	}
	return jsonl(r)
}

// redact stands in for the state sync's secret gate on one value.
func redact(rule string) string { return "[REDACTED:" + rule + "]" }
