//go:build linux

package spend

import (
	"path/filepath"
	"slices"
	"testing"
)

const opus = "claude-opus-5-5"

func TestClaudeInterleavedStreamingCountsEachResponseOnceAtItsLargest(t *testing.T) {
	f := newFx(t)
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"),
		assistant("s1", "A", "rA", 0, opus, f.repo(), [4]int64{0, 0, 0, 10}, nil),
		assistant("s1", "B", "rB", 1, opus, f.repo(), [4]int64{0, 0, 0, 2}, nil),
		assistant("s1", "A", "rA", 2, opus, f.repo(), [4]int64{0, 0, 0, 11}, nil),
		// A late, smaller copy of A never takes usage back.
		assistant("s1", "A", "rA", 3, opus, f.repo(), [4]int64{0, 0, 0, 4}, nil))
	if got := total(f.cold(), Claude); got != 13 {
		t.Fatalf("total = %d, want 13", got)
	}
}

func TestClaudeForkAgentCountsFromItsDirectiveOn(t *testing.T) {
	f := newFx(t)
	dir := filepath.Join(f.claudeDir(), "-alpha")
	f.write(filepath.Join(dir, "s1.jsonl"), assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 1000, 0}, nil))
	sub := filepath.Join(dir, "s1", "subagents")
	f.write(filepath.Join(sub, "agent-f1.meta.json"), `{"agentType":"fork","isFork":true}`)
	f.write(filepath.Join(sub, "agent-f1.jsonl"),
		assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 1000, 0}, obj{"isSidechain": true}),
		userText("s1", "<fork-boilerplate>go on</fork-boilerplate>", 1),
		assistant("s1", "m7", "r7", 2, opus, f.repo(), [4]int64{0, 0, 300, 3}, obj{"isSidechain": true}))
	snap := f.cold()
	if got := total(snap, Claude); got != 1303 {
		t.Fatalf("total = %d, want 1303", got)
	}
	agent := session(t, snap, Claude, "agent-f1")
	if !agent.Subagent || agent.Parent != "s1" || byModel(agent)[opus] != 303 {
		t.Fatalf("fork agent = %+v", agent)
	}
}

func TestClaudeForkedSessionCopiesCountWhereTheyWereMade(t *testing.T) {
	f := newFx(t)
	dir := filepath.Join(f.claudeDir(), "-alpha")
	f.write(filepath.Join(dir, "s-main.jsonl"), assistant("s-main", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 1000, 0}, nil))
	f.write(filepath.Join(dir, "s-fork.jsonl"),
		assistant("s-fork", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 1000, 0}, obj{"requestSessionId": "s-main"}),
		assistant("s-fork", "m5", "r5", 5, opus, f.repo(), [4]int64{0, 0, 40, 2}, nil))
	if got := total(f.cold(), Claude); got != 1042 {
		t.Fatalf("total = %d, want 1042", got)
	}
}

func TestClaudeSubagentsCountUnderTheirParent(t *testing.T) {
	f := newFx(t)
	dir := filepath.Join(f.claudeDir(), "-alpha")
	f.write(filepath.Join(dir, "s1.jsonl"), assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 800, 0}, nil))
	f.write(filepath.Join(dir, "s1", "subagents", "agent-a1.jsonl"),
		assistant("s1", "m9", "r9", 1, opus, f.repo(), [4]int64{0, 0, 180, 20}, obj{"isSidechain": true}))
	snap := f.cold()
	if got := total(snap, Claude); got != 1000 {
		t.Fatalf("total = %d, want 1000", got)
	}
	if a := session(t, snap, Claude, "agent-a1"); !a.Subagent || a.Parent != "s1" {
		t.Fatalf("subagent = %+v", a)
	}
}

// Only assistant records carry an API response's usage: any other record
// that repeats a usage block (a cost or state summary) is not a response.
func TestClaudeNonAssistantUsageRecordsAreIgnored(t *testing.T) {
	f := newFx(t)
	usage := obj{"input_tokens": 500, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 0, "output_tokens": 500}
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"),
		assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{1, 2, 3, 4}, nil),
		jsonl(obj{"type": "cost-state", "timestamp": at(1), "sessionId": "s1", "uuid": "c1", "message": obj{"id": "m1", "usage": usage}, "note": "assistant"}),
		jsonl(obj{"type": "cost-state", "timestamp": at(2), "sessionId": "s1", "uuid": "c2", "usage": usage, "role": "assistant"}))
	if got := total(f.cold(), Claude); got != 10 {
		t.Fatalf("total = %d, want 10", got)
	}
}

func TestClaudeMissingIDsCountByRecordUUIDElseFromOneCopy(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	noReq := func(uuid string, out int64) string {
		return assistant("s1", "", "", 0, opus, f.repo(), [4]int64{0, 0, 0, out}, obj{"uuid": uuid})
	}
	keyless := func(out int64) string {
		return jsonl(obj{"type": "assistant", "timestamp": at(1), "sessionId": "s1",
			"message": obj{"model": opus, "usage": obj{"input_tokens": 0, "output_tokens": out}}})
	}
	lines := []string{noReq("u1", 7), noReq("u1", 9), keyless(5)}
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), lines...)
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s1.jsonl"), lines...)
	f.write(filepath.Join(a, "claude", "diverged", "-alpha", "s1.20261220T100000Z-other.jsonl"), keyless(5))
	if got := total(f.cold(), Claude); got != 14 {
		t.Fatalf("total = %d, want 14 (u1 once at 9, the keyless record once)", got)
	}
}

func TestClaudeMythosAndRedactedKeepTheirOwnSeries(t *testing.T) {
	f := newFx(t)
	models := []string{"claude-opus-5-5", "claude-fable-5-1", "claude-sonnet-4-6", "claude-haiku-4-5", "claude-opus-4-1", "claude-sonnet-4-5"}
	var lines []string
	for i, m := range models {
		lines = append(lines, assistant("s1", m, "r", i, m, f.repo(), [4]int64{0, 0, 0, int64(1000 * (i + 1))}, nil))
	}
	lines = append(lines,
		assistant("s1", "my", "r", 10, "claude-mythos-5-2", f.repo(), [4]int64{0, 0, 0, 7}, nil),
		assistant("s1", "red", "r", 11, redact("generic-api-key"), f.repo(), [4]int64{0, 0, 0, 3}, nil))
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"), lines...)
	se := session(t, f.cold(), Claude, "s1")
	m := byModel(se)
	if m["claude-mythos-5-2"] != 7 || m[ModelRedacted] != 3 {
		t.Fatalf("by model = %v", m)
	}
	if ModelFamily(Claude, "claude-mythos-5-2") != "Mythos" || ModelFamily(Codex, "claude-mythos-5-2") != "Mythos" ||
		ModelFamily(Claude, ModelRedacted) != ModelRedacted || ModelFamily(Claude, "claude-fable-5-1") != "Fable" {
		t.Fatal("model families wrong")
	}
	series := ModelSeries(m, 3)
	if !slices.Contains(series, "claude-mythos-5-2") || !slices.Contains(series, ModelRedacted) || series[len(series)-1] != SeriesOther {
		t.Fatalf("series = %v; Mythos and Redacted must stay out of Other", series)
	}
	if len(series) != 4 || series[0] != "claude-sonnet-4-5" {
		t.Fatalf("series = %v, want the largest model, Mythos, Redacted and Other", series)
	}
}

func TestClaudeRetiredAndGroupProfilesAndParkedCopiesCountOnce(t *testing.T) {
	f := newFx(t)
	rec := func(sid string, out int64) string {
		return assistant(sid, "m-"+sid, "r", 0, opus, f.repo(), [4]int64{0, 0, 0, out}, nil)
	}
	f.write(filepath.Join(f.cfg.BackupRoot, "sessions", "3-review", "projects", "-alpha", "s-ret.jsonl"), rec("s-ret", 100))
	// Retiring a profile copied its history into the default projects too.
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s-ret.jsonl"), rec("s-ret", 100))
	f.write(filepath.Join(f.cfg.BackupRoot, "groups", "g1", "profile", "projects", "-alpha", "s-grp.jsonl"), rec("s-grp", 20))
	f.write(filepath.Join(f.parked(), "-alpha", "s-ret.20261220T100000Z-otherbox.jsonl"), rec("s-ret", 100),
		assistant("s-ret", "m-branch", "r", 9, opus, f.repo(), [4]int64{0, 0, 0, 3}, nil))
	snap := f.cold()
	if got := total(snap, Claude); got != 123 {
		t.Fatalf("total = %d, want 123", got)
	}
	if p := byProject(snap, Claude); p["alpha"] != 123 {
		t.Fatalf("projects = %v", p)
	}
}

func TestClaudeProjectIsTheMainCheckoutOfALinkedWorktree(t *testing.T) {
	f := newFx(t)
	main := filepath.Join(f.cfg.Home, "git", "tool")
	wt := filepath.Join(f.cfg.Home, "git", "worktrees", "tool", "feature")
	f.write(filepath.Join(main, ".git", "worktrees", "feature", "commondir"), "../..")
	f.write(filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(main, ".git", "worktrees", "feature"))
	f.write(filepath.Join(f.claudeDir(), "-wt", "s1.jsonl"),
		assistant("s1", "m1", "r1", 0, opus, filepath.Join(wt, "sub"), [4]int64{0, 0, 0, 5}, nil),
		assistant("s1", "m2", "r2", 1, opus, f.cfg.Home, [4]int64{0, 0, 0, 1}, nil),
		assistant("s1", "m3", "r3", 2, opus, "", [4]int64{0, 0, 0, 1}, nil))
	p := byProject(f.cold(), Claude)
	if p["tool"] != 5 || p["~"] != 1 || p[ProjectUnknown] != 1 {
		t.Fatalf("projects = %v", p)
	}
}

func TestClaudeForkDirectiveIsFoundWhenItsBracketsAreEscaped(t *testing.T) {
	f := &claudeFacts{}
	skipped := 0
	f.line(0, []byte(`{"type":"user","message":{"content":[{"type":"text","text":"\u003cfork-boilerplate\u003ego"}]}}`), &skipped)
	if !f.forked {
		t.Fatal("an escaped fork directive was not recognized")
	}
}

// A fork agent is a fork in every copy: an archive copy that came without
// its sidecar, or a fork whose sidecar never reached any copy, still skips
// the parent history it repeats.
func TestClaudeForkIsAForkInEveryCopyWithOrWithoutItsSidecar(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	fork := func(agent string) []string {
		return []string{
			assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 6, 0}, obj{"isSidechain": true}),
			userText("s1", "<fork-boilerplate>go on</fork-boilerplate>", 1),
			assistant("s1", "m-"+agent, "r7", 2, opus, f.repo(), [4]int64{0, 0, 2, 1}, obj{"isSidechain": true}),
		}
	}
	dir := filepath.Join(f.claudeDir(), "-alpha")
	f.write(filepath.Join(dir, "s1.jsonl"), assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 6, 0}, nil))
	f.write(filepath.Join(dir, "s1", "subagents", "agent-f1.meta.json"), `{"agentType":"fork","isFork":true}`)
	f.write(filepath.Join(dir, "s1", "subagents", "agent-f1.jsonl"), fork("f1")...)
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s1", "subagents", "agent-f1.jsonl"), fork("f1")...)
	// A second fork exists only as an archive copy without a sidecar.
	f.write(filepath.Join(a, "claude", "projects", "-alpha", "s1", "subagents", "agent-f2.jsonl"), fork("f2")...)
	if got := total(f.cold(), Claude); got != 6+3+3 {
		t.Fatalf("total = %d, want %d: the parent once and each fork's own response once", got, 6+3+3)
	}
}

// Workflow runs keep their agents one level deeper, under
// subagents/workflows/<run>/.
func TestClaudeWorkflowSubagentsCountUnderTheirParent(t *testing.T) {
	f := newFx(t)
	dir := filepath.Join(f.claudeDir(), "-alpha")
	f.write(filepath.Join(dir, "s1.jsonl"), assistant("s1", "m1", "r1", 0, opus, f.repo(), [4]int64{0, 0, 0, 1}, nil))
	f.write(filepath.Join(dir, "s1", "subagents", "workflows", "run-1", "agent-w1.jsonl"),
		assistant("s1", "m2", "r2", 1, opus, f.repo(), [4]int64{0, 0, 5, 2}, obj{"isSidechain": true}))
	snap := f.cold()
	if got := total(snap, Claude); got != 8 {
		t.Fatalf("total = %d, want 8", got)
	}
	if w := session(t, snap, Claude, "agent-w1"); !w.Subagent || w.Parent != "s1" {
		t.Fatalf("workflow agent = %+v", w)
	}
}

// A later record of the same response with a counter missing (null) is not
// a complete measurement: it never replaces a complete one, however large.
func TestClaudeIncompleteRecordNeverReplacesACompleteOne(t *testing.T) {
	f := newFx(t)
	partial := jsonl(obj{"type": "assistant", "timestamp": at(1), "sessionId": "s1", "requestId": "rA", "uuid": "u2",
		"message": obj{"id": "A", "model": opus, "usage": obj{"input_tokens": 100, "output_tokens": nil}}})
	f.write(filepath.Join(f.claudeDir(), "-alpha", "s1.jsonl"),
		assistant("s1", "A", "rA", 0, opus, f.repo(), [4]int64{10, 0, 0, 2}, nil), partial)
	if in, _, _, out := tokens(f.cold(), Claude); in != 10 || out != 2 {
		t.Fatalf("input %d, output %d; want the complete record's 10 and 2", in, out)
	}
}
