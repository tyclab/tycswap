//go:build linux

package spend

import (
	"bytes"
	"encoding/json"
	"sort"
)

type agyRecord struct {
	Type      string `json:"type"`
	Status    string `json:"status"`
	StepIndex *int   `json:"step_index"`
	CreatedAt string `json:"created_at"`
	Model     string `json:"model"`
	Input     count  `json:"input_tokens"`
	CacheRead count  `json:"cache_read_tokens"`
	Output    count  `json:"output_tokens"`
}

// Kinds of agy records that carry or should carry tokens.
const (
	agyPlanner = iota + 1
	agyCheckpoint
	agyUnclassified
	agyUnmeasured
)

type agyStep struct {
	kind      int
	createdAt string
	ts        int64
	model     string
	status    string
	tok       [3]int64 // input, cache read, output
	intact    bool     // the record's type survived the copy
}

// better reports whether st is a more faithful record of a step than prev:
// it is measured where prev is not, its type survived the copy where prev's
// did not, or its model did.
func (st agyStep) better(prev agyStep) bool {
	if m, p := st.kind != agyUnmeasured, prev.kind != agyUnmeasured; m != p {
		return m
	}
	if st.intact != prev.intact {
		return st.intact
	}
	return redacted(prev.model) && st.model != "" && !redacted(st.model)
}

// agyFacts is what one agy transcript copy holds, by step index.
type agyFacts struct {
	steps map[int]agyStep
	order []int
}

func (f *agyFacts) line(_ int, b []byte, skipped *int) {
	if !bytes.Contains(b, []byte(`_tokens"`)) && !bytes.Contains(b, []byte(`"PLANNER_RESPONSE"`)) {
		return
	}
	var r agyRecord
	if err := json.Unmarshal(b, &r); err != nil {
		*skipped++
		return
	}
	if r.StepIndex == nil {
		return
	}
	measured := r.Input.ok || r.CacheRead.ok || r.Output.ok
	st := agyStep{createdAt: r.CreatedAt, model: r.Model, status: r.Status, intact: !redacted(r.Type),
		tok: [3]int64{r.Input.v, r.CacheRead.v, r.Output.v}}
	switch {
	case r.Type == "PLANNER_RESPONSE" && measured:
		st.kind = agyPlanner
	case r.Type == "PLANNER_RESPONSE":
		st.kind = agyUnmeasured
	case r.Type == "CHECKPOINT" && r.Status == "DONE" && measured:
		st.kind = agyCheckpoint
	case redacted(r.Type) && measured && r.Model != "" && !redacted(r.Model):
		st.kind = agyPlanner
	case redacted(r.Type) && measured:
		st.kind = agyUnclassified
	default:
		return
	}
	ts, ok := parseTime(r.CreatedAt)
	if !ok {
		*skipped++
		return
	}
	st.ts = ts
	if f.steps == nil {
		f.steps = map[int]agyStep{}
	}
	prev, dup := f.steps[*r.StepIndex]
	if !dup {
		f.order = append(f.order, *r.StepIndex)
	} else if st.kind == agyUnmeasured && prev.kind != agyUnmeasured {
		// A later record of the step without usage keeps the measured one.
		return
	}
	f.steps[*r.StepIndex] = st
}

// agyMeta is the archive's sidecar for one conversation.
type agyMeta struct {
	Workspaces []string `json:"workspaces"`
	Parent     *string  `json:"parent"`
}

func readAgyMeta(path string) *agyMeta {
	if path == "" {
		return nil
	}
	data, err := readPlainFile(path)
	if err != nil {
		return nil
	}
	var m agyMeta
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return &m
}

// reconcileAgy counts one conversation from all its copies, best first. The
// main copies (this box's, the archive's) are one transcript: each step is
// read from the first copy whose record kept its type, so this box's intact
// copy wins over an archive copy the gate redacted. A parked diverged branch
// adds the steps the main copies do not have at the same index and time.
// Workspace and parent come from the archive's sidecar only; without one the
// project is unknown.
func reconcileAgy(id string, copies []*fileFacts, meta *agyMeta, projects *projectNames) (Session, bool) {
	b := newSessionBuilder(Agy, id)
	b.s.CacheWriteUnreported = true
	project := ProjectUnknown
	if meta != nil {
		if len(meta.Workspaces) > 0 && meta.Workspaces[0] != "" {
			project = projects.label(meta.Workspaces[0])
		}
		if meta.Parent != nil && *meta.Parent != "" {
			b.s.Subagent, b.s.Parent = true, *meta.Parent
		}
	}
	main := map[int]agyStep{}
	for _, local := range []bool{true, false} {
		for _, c := range copies {
			if c.agy == nil || c.src.diverged() || c.src.local() != local {
				continue
			}
			for _, i := range c.agy.order {
				st := c.agy.steps[i]
				if prev, ok := main[i]; !ok || st.better(prev) {
					main[i] = st
				}
			}
		}
	}
	type branchKey struct {
		step  int
		stamp string
	}
	branch := map[branchKey]agyStep{}
	for _, c := range copies {
		if c.agy == nil || !c.src.diverged() {
			continue
		}
		for _, i := range c.agy.order {
			st := c.agy.steps[i]
			if m, ok := main[i]; ok && m.createdAt == st.createdAt {
				continue
			}
			k := branchKey{i, st.createdAt}
			if prev, ok := branch[k]; !ok || st.better(prev) {
				branch[k] = st
			}
		}
	}
	steps := make([]agyStep, 0, len(main)+len(branch))
	for _, st := range main {
		steps = append(steps, st)
	}
	for _, st := range branch {
		steps = append(steps, st)
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].ts < steps[j].ts })
	for _, st := range steps {
		model := modelLabel(st.model)
		switch st.kind {
		case agyUnmeasured:
			b.s.Unmeasured++
			b.seen(st.ts)
			continue
		case agyCheckpoint:
			model = ModelCompaction
		case agyUnclassified:
			model = ModelUnclassified
		}
		switch st.status {
		case "CANCELED":
			b.s.Canceled++
		case "ERROR":
			b.s.Errored++
		}
		b.add(st.ts, model, project, st.tok[0], 0, st.tok[1], st.tok[2])
	}
	return b.done()
}
