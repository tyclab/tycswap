//go:build linux

package spend

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// count is a token counter as a transcript records it: only a non-negative
// integer is a measurement. A null or missing counter is not set.
type count struct {
	v       int64
	ok, set bool
}

// maxCount rejects counters no transcript can hold (overflow, corruption).
const maxCount = int64(1) << 50

func (c *count) UnmarshalJSON(b []byte) error {
	c.set = true
	s := string(b)
	if s == "null" {
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil && v >= 0 && v <= maxCount {
		c.v, c.ok = v, true
	}
	return nil
}

type claudeRecord struct {
	Type             string `json:"type"`
	SessionID        string `json:"sessionId"`
	RequestSessionID string `json:"requestSessionId"`
	RequestID        string `json:"requestId"`
	UUID             string `json:"uuid"`
	Timestamp        string `json:"timestamp"`
	Cwd              string `json:"cwd"`
	IsSidechain      bool   `json:"isSidechain"`
	Message          struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage *struct {
			Input      count `json:"input_tokens"`
			CacheWrite count `json:"cache_creation_input_tokens"`
			CacheRead  count `json:"cache_read_input_tokens"`
			Output     count `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// claudeObs is one API response as a copy recorded it, merged over the
// records that repeat it while it streams.
type claudeObs struct {
	ts        int64
	line      int
	model     string
	tok       [4]int64
	complete  bool
	cwd       string
	sidechain bool
}

func (o *claudeObs) sum() int64 { return o.tok[0] + o.tok[1] + o.tok[2] + o.tok[3] }

// merge folds a later observation of the same response into o: a complete
// usage (no counter null) beats an incomplete one, the largest of the same
// kind wins (the first of equals), the earliest time stays, and a readable
// model name replaces a missing or redacted one.
func (o *claudeObs) merge(n *claudeObs) {
	if n.complete && !o.complete || n.complete == o.complete && n.sum() > o.sum() {
		o.tok, o.complete = n.tok, n.complete
	}
	if n.ts < o.ts {
		o.ts = n.ts
	}
	if (o.model == "" || redacted(o.model)) && n.model != "" && !redacted(n.model) {
		o.model = n.model
	}
	if o.cwd == "" {
		o.cwd = n.cwd
	}
	o.sidechain = o.sidechain || n.sidechain
}

// claudeFacts is what one Claude transcript copy holds. A fork agent's
// transcript repeats its parent's history up to the user record that opens
// with <fork-boilerplate>: forkLine is that record's line, and sidecarFork
// what the copy's own sidecar says.
type claudeFacts struct {
	events      map[string]*claudeObs
	order       []string
	keyless     []claudeObs
	sidecarFork bool
	forked      bool
	forkLine    int
}

const forkMarker = "<fork-boilerplate>"

func (f *claudeFacts) line(idx int, b []byte, skipped *int) {
	// The marker's brackets may be written escaped (\u003c).
	if !f.forked && bytes.Contains(b, []byte("fork-boilerplate")) && forkDirective(b) {
		f.forked, f.forkLine = true, idx
		return
	}
	if !bytes.Contains(b, []byte(`"usage"`)) || !bytes.Contains(b, []byte(`"assistant"`)) {
		return
	}
	var r claudeRecord
	if err := json.Unmarshal(b, &r); err != nil {
		*skipped++
		return
	}
	u := r.Message.Usage
	if r.Type != "assistant" || u == nil {
		return
	}
	// A forked session's copies of its parent's records name the parent here;
	// they are counted where they were made.
	if r.RequestSessionID != "" && r.RequestSessionID != r.SessionID {
		return
	}
	ts, ok := parseTime(r.Timestamp)
	if !ok {
		*skipped++
		return
	}
	o := &claudeObs{ts: ts, line: idx, model: r.Message.Model, cwd: r.Cwd, sidechain: r.IsSidechain,
		tok:      [4]int64{u.Input.v, u.CacheWrite.v, u.CacheRead.v, u.Output.v},
		complete: u.Input.ok && u.Output.ok && (!u.CacheWrite.set || u.CacheWrite.ok) && (!u.CacheRead.set || u.CacheRead.ok)}
	var key string
	switch {
	case r.Message.ID != "" && r.RequestID != "":
		key = "k\x00" + r.SessionID + "\x00" + r.Message.ID + "\x00" + r.RequestID
	case r.UUID != "":
		key = "u\x00" + r.UUID
	default:
		f.keyless = append(f.keyless, *o)
		return
	}
	if prev := f.events[key]; prev != nil {
		prev.merge(o)
		return
	}
	if f.events == nil {
		f.events = map[string]*claudeObs{}
	}
	f.events[key] = o
	f.order = append(f.order, key)
}

func forkDirective(b []byte) bool {
	var r struct {
		Type    string `json:"type"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(b, &r) != nil || r.Type != "user" {
		return false
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(r.Message.Content, &blocks) != nil {
		return false
	}
	for _, bl := range blocks {
		if bl.Type == "text" && strings.HasPrefix(strings.TrimLeft(bl.Text, " \t\r\n"), forkMarker) {
			return true
		}
	}
	return false
}

// reconcileClaude counts one conversation from all its copies. A response is
// identified by (session, message id, request id), else by its record uuid,
// and counts once at its largest complete usage; a record carrying neither is
// counted from the representative copy only. copies are ranked best first.
// An agent is a fork when any copy's sidecar says so or any copy holds the
// fork directive; then every copy counts only what follows its directive.
func reconcileClaude(id string, copies []*fileFacts, projects *projectNames) (Session, bool) {
	merged := map[string]*claudeObs{}
	var order []string
	b := newSessionBuilder(Claude, id)
	fork := false
	for _, c := range copies {
		if c.claude != nil && c.src.subagent && (c.claude.sidecarFork || c.claude.forked) {
			fork = true
		}
	}
	own := func(f *claudeFacts, o *claudeObs) bool { return !fork || f.forked && o.line > f.forkLine }
	for _, c := range copies {
		f := c.claude
		if f == nil {
			continue
		}
		if c.src.subagent {
			b.s.Subagent, b.s.Parent = true, c.src.parent
		}
		for _, k := range f.order {
			o := f.events[k]
			if !own(f, o) {
				continue
			}
			if m := merged[k]; m != nil {
				m.merge(o)
				continue
			}
			cp := *o
			merged[k] = &cp
			order = append(order, k)
		}
	}
	add := func(o *claudeObs) {
		b.s.Subagent = b.s.Subagent || o.sidechain
		b.add(o.ts, modelLabel(o.model), projects.label(o.cwd), o.tok[0], o.tok[1], o.tok[2], o.tok[3])
	}
	sort.SliceStable(order, func(i, j int) bool { return merged[order[i]].ts < merged[order[j]].ts })
	for _, k := range order {
		add(merged[k])
	}
	if len(copies) > 0 && copies[0].claude != nil && !copies[0].src.diverged() {
		for i := range copies[0].claude.keyless {
			if o := &copies[0].claude.keyless[i]; own(copies[0].claude, o) {
				add(o)
			}
		}
	}
	return b.done()
}
