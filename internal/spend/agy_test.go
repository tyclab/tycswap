//go:build linux

package spend

import (
	"path/filepath"
	"testing"
)

const gemini = "gemini-3-pro"

func (f *fx) agyLocal(id string) string {
	return filepath.Join(f.cfg.AgyHome, "brain", id, ".system_generated", "logs", "transcript_full.jsonl")
}

func TestAgyLocalIntactRecordWinsOverTheRedactedArchiveCopy(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	const id = "0c1d2e3f-0000-4000-8000-000000000001"
	f.write(f.agyLocal(id),
		agyLine(1, "PLANNER_RESPONSE", "DONE", 0, gemini, 100, 400, 20),
		agyLine(2, "CHECKPOINT", "DONE", 1, "", 50, 0, 5))
	f.write(filepath.Join(a, "agy", "conversations", id+".jsonl"),
		agyLine(1, redact("rule"), "DONE", 0, redact("rule"), 100, 400, 20),
		agyLine(2, "CHECKPOINT", "DONE", 1, "", 50, 0, 5))
	snap := f.cold()
	se := session(t, snap, Agy, id)
	m := byModel(se)
	if m[gemini] != 520 || m[ModelCompaction] != 55 || m[ModelUnclassified] != 0 || len(m) != 2 {
		t.Fatalf("by model = %v; want the local planner once and the checkpoint once under compaction", m)
	}
	if !se.CacheWriteUnreported {
		t.Fatal("agy reports no cache write: it must be marked unreported")
	}
	if p := byProject(snap, Agy); p[ProjectUnknown] != 575 {
		t.Fatalf("projects = %v; without a sidecar the workspace is unknown", p)
	}
}

func TestAgySidecarNamesWorkspaceAndParent(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	const id = "0c1d2e3f-0000-4000-8000-000000000002"
	f.write(filepath.Join(a, "agy", "conversations", id+".jsonl"), agyLine(1, "PLANNER_RESPONSE", "DONE", 0, gemini, 10, 0, 1))
	f.write(filepath.Join(a, "agy", "conversations", id+".meta.json"),
		jsonl(obj{"workspaces": []string{f.repo()}, "parent": "0c1d2e3f-0000-4000-8000-000000000009"}))
	snap := f.cold()
	se := session(t, snap, Agy, id)
	if !se.Subagent || se.Parent != "0c1d2e3f-0000-4000-8000-000000000009" || byProject(snap, Agy)["alpha"] != 11 {
		t.Fatalf("session = %+v, projects %v", se, byProject(snap, Agy))
	}
}

func TestAgyKeepsCanceledErroredAndUnmeasuredStepsExplicit(t *testing.T) {
	f := newFx(t)
	const id = "0c1d2e3f-0000-4000-8000-000000000003"
	f.write(f.agyLocal(id),
		agyLine(1, "PLANNER_RESPONSE", "CANCELED", 0, gemini, 10, 0, 1),
		agyLine(2, "PLANNER_RESPONSE", "ERROR", 1, gemini, 20, 0, 0),
		jsonl(obj{"type": "PLANNER_RESPONSE", "status": "DONE", "step_index": 3, "created_at": at(2), "model": gemini}),
		agyLine(4, "CHECKPOINT", "RUNNING", 3, "", 99, 0, 0),
		agyLine(5, "USER_INPUT", "DONE", 4, "", 77, 0, 0))
	se := session(t, f.cold(), Agy, id)
	if se.Canceled != 1 || se.Errored != 1 || se.Unmeasured != 1 || byModel(se)[gemini] != 31 || len(byModel(se)) != 1 {
		t.Fatalf("session = %+v", se)
	}
}

func TestAgyParkedBranchAddsOnlyItsOwnSteps(t *testing.T) {
	f := newFx(t)
	const id = "0c1d2e3f-0000-4000-8000-000000000004"
	f.write(f.agyLocal(id), agyLine(1, "PLANNER_RESPONSE", "DONE", 0, gemini, 10, 0, 1))
	f.write(filepath.Join(f.parked(), "agy", id+".20261220T100000Z-boxb.jsonl"),
		agyLine(1, "PLANNER_RESPONSE", "DONE", 0, gemini, 10, 0, 1),
		agyLine(2, "PLANNER_RESPONSE", "DONE", 5, gemini, 30, 0, 3))
	if got := total(f.cold(), Agy); got != 44 {
		t.Fatalf("total = %d, want 44", got)
	}
}

// A measured DONE step beats the same step still RUNNING without usage,
// wherever each copy is.
func TestAgyMeasuredStepBeatsAnUnmeasuredLocalOne(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	const id = "0c1d2e3f-0000-4000-8000-000000000005"
	f.write(f.agyLocal(id), jsonl(obj{"type": "PLANNER_RESPONSE", "status": "RUNNING", "step_index": 1, "created_at": at(0), "model": gemini}))
	f.write(filepath.Join(a, "agy", "conversations", id+".jsonl"), agyLine(1, "PLANNER_RESPONSE", "DONE", 0, gemini, 20, 0, 10))
	se := session(t, f.cold(), Agy, id)
	if byModel(se)[gemini] != 30 || se.Unmeasured != 0 {
		t.Fatalf("session = %+v; want the archive's 30 tokens and no unmeasured step", se)
	}
}
