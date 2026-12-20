//go:build linux

package spend

import (
	"path/filepath"
	"testing"
)

const gpt = "gpt-5.5-codex"

func (f *fx) rollout(name string) string {
	return filepath.Join(f.cfg.CodexHome, "sessions", "2026", "12", "20", name+".jsonl")
}

func TestCodexImpossibleSpikeIsQuarantinedWithoutBreakingTheBaseline(t *testing.T) {
	f := newFx(t)
	f.write(f.rollout("rollout-a"),
		codexMetaLine(0, obj{"id": "a", "cwd": f.repo(), "source": "cli"}),
		codexTurnLine(0, gpt, f.repo()),
		codexCount(1, 100, 0, 10, 0, nil),
		codexCount(2, 200, 150, 20, 0, nil), // 150 more cached than 100 more input
		codexCount(3, 300, 160, 30, 0, nil))
	snap := f.cold()
	in, cw, cr, out := tokens(snap, Codex)
	if in != 140 || cr != 160 || out != 30 || cw != 0 {
		t.Fatalf("tokens = %d/%d/%d/%d, want fresh 140, cached 160, output 30", in, cw, cr, out)
	}
	if snap.Coverage.Quarantined != 1 {
		t.Fatalf("quarantined = %d, want 1", snap.Coverage.Quarantined)
	}
	if !session(t, snap, Codex, "rollout-a").CacheWriteUnreported {
		t.Fatal("Codex reports no cache write: it must be marked unreported")
	}
}

// A total that only makes sense after the quarantined one drops the jump and
// counts on from there; a shrinking total starts a new baseline uncounted.
func TestCodexRecoversAfterAJumpAndAReset(t *testing.T) {
	f := newFx(t)
	f.write(f.rollout("rollout-b"),
		codexTurnLine(0, gpt, f.repo()),
		codexCount(1, 100, 0, 10, 0, nil),
		codexCount(2, 200, 150, 20, 0, nil),
		codexCount(3, 210, 155, 25, 0, nil),
		codexCount(4, 50, 0, 5, 0, nil),
		codexCount(5, 60, 0, 6, 0, nil),
		jsonl(obj{"timestamp": at(6), "type": "event_msg", "payload": obj{"type": "token_count", "info": obj{
			"total_token_usage": obj{"input_tokens": nil, "output_tokens": 9}}}}))
	if got := total(f.cold(), Codex); got != 110+15+11 {
		t.Fatalf("total = %d, want %d", got, 110+15+11)
	}
}

func TestCodexSubagentChildCountsOnlyAfterItsHistoryOrdinal(t *testing.T) {
	f := newFx(t)
	f.write(f.rollout("rollout-child"),
		codexMetaLine(0, obj{"id": "child", "cwd": f.repo(), "source": obj{"subagent": obj{"thread_spawn": obj{"parent_thread_id": "p"}}},
			"thread_source": "subagent", "parent_thread_id": "p", "subagent_history_start_ordinal": 3}),
		codexMetaLine(0, obj{"id": "p", "cwd": "/elsewhere"}),
		codexCount(0, 5000, 0, 100, 0, nil),
		codexTurnLine(1, gpt, f.repo()),
		codexCount(2, 5600, 0, 130, 0, nil))
	snap := f.cold()
	if got := total(snap, Codex); got != 630 {
		t.Fatalf("child adds %d, want 630", got)
	}
	se := session(t, snap, Codex, "rollout-child")
	if !se.Subagent || se.Parent != "p" || se.AutoReview {
		t.Fatalf("child = %+v", se)
	}
	if p := byProject(snap, Codex); p["alpha"] != 630 {
		t.Fatalf("projects = %v; the parent's repeated meta must not move the child", p)
	}
}

func TestCodexGuardianReviewIsAutoReviewAndModelsFollowTurnContext(t *testing.T) {
	f := newFx(t)
	f.write(f.rollout("rollout-r"),
		codexMetaLine(0, obj{"id": "r", "cwd": f.repo(), "source": obj{"subagent": obj{"other": "guardian"}}}),
		codexTurnLine(0, "gpt-5.4", f.repo()),
		codexCount(1, 100, 0, 10, 0, nil),
		codexTurnLine(2, gpt, f.repo()),
		codexCount(3, 150, 20, 15, 5, nil))
	se := session(t, f.cold(), Codex, "rollout-r")
	if !se.AutoReview || !se.Subagent {
		t.Fatalf("guardian review = %+v", se)
	}
	if m := byModel(se); m["gpt-5.4"] != 110 || m[gpt] != 55 {
		t.Fatalf("by model = %v", m)
	}
}

func TestCodexRateLimitsAreKeptAtZeroTokenDelta(t *testing.T) {
	f := newFx(t)
	limits := obj{"limit_id": "codex", "primary": obj{"used_percent": 42.5, "window_minutes": 300, "resets_at": 1797770000},
		"secondary": obj{"used_percent": 7.0, "window_minutes": 10080, "resets_at": 1798200000}, "rate_limit_reached_type": nil}
	f.write(f.rollout("rollout-l"),
		jsonl(obj{"timestamp": at(0), "type": "event_msg", "payload": obj{"type": "token_count", "info": nil, "rate_limits": limits}}),
		codexCount(1, 100, 0, 10, 0, nil),
		codexCount(2, 100, 0, 10, 0, limits))
	snap := f.cold()
	if len(snap.RateLimits) != 2 {
		t.Fatalf("rate limits = %+v, want both observations", snap.RateLimits)
	}
	rl := snap.RateLimits[1]
	if rl.LimitID != "codex" || rl.Primary == nil || rl.Primary.UsedPct != 42.5 || rl.Primary.WindowMinutes != 300 ||
		rl.Secondary == nil || rl.Secondary.ResetsAt != 1798200000 {
		t.Fatalf("rate limit = %+v", rl)
	}
	if total(snap, Codex) != 110 {
		t.Fatalf("total = %d", total(snap, Codex))
	}
}

// The archive keeps a rollout, a diverged branch of it, and a branch of that
// branch: each shared prefix counts once, a branch's own growth once.
func TestCodexDivergedForksBaselineRecursively(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	shared := []string{codexTurnLine(0, gpt, f.repo()), codexCount(1, 100, 0, 10, 0, nil), codexCount(2, 200, 0, 20, 0, nil)}
	f.write(filepath.Join(a, "codex", "sessions", "2026", "12", "20", "rollout-f.jsonl"),
		append(shared, codexCount(3, 300, 0, 30, 0, nil))...)
	// The secret gate rewrote the branch's turn context; timestamps and
	// totals still match.
	branch := []string{codexTurnLine(0, redact("rule"), redact("rule")), shared[1], shared[2],
		codexCount(4, 250, 0, 25, 0, nil), codexCount(5, 260, 0, 26, 0, nil)}
	f.write(filepath.Join(a, "codex", "diverged", "2026", "12", "20", "rollout-f.20261220T110000Z-boxb.jsonl"), branch...)
	f.write(filepath.Join(a, "codex", "diverged", "2026", "12", "20", "rollout-f.20261220T120000Z-boxc.jsonl"),
		branch[0], branch[1], branch[2], branch[3], codexCount(6, 270, 0, 27, 0, nil))
	snap := f.cold()
	want := int64(330) + (55 + 11) + 22
	if got := total(snap, Codex); got != want {
		t.Fatalf("total = %d, want %d", got, want)
	}
	if snap.Coverage.AmbiguousForks != 0 {
		t.Fatalf("ambiguous = %d", snap.Coverage.AmbiguousForks)
	}
}

func TestCodexBranchSharingNothingIsFlaggedAmbiguous(t *testing.T) {
	f := newFx(t)
	f.write(f.rollout("rollout-x"), codexCount(1, 100, 0, 10, 0, nil), codexCount(2, 200, 0, 20, 0, nil))
	f.write(filepath.Join(f.parked(), "codex", "2026", "12", "20", "rollout-x.20261220T100000Z-boxb.jsonl"),
		codexCount(7, 500, 0, 50, 0, nil), codexCount(8, 510, 0, 51, 0, nil))
	snap := f.cold()
	if snap.Coverage.AmbiguousForks != 1 || total(snap, Codex) != 220+11 {
		t.Fatalf("ambiguous %d, total %d; want 1 and %d", snap.Coverage.AmbiguousForks, total(snap, Codex), 220+11)
	}
}

func TestCodexArchivedSessionsAndCopiesCountOnce(t *testing.T) {
	f := newFx(t)
	a := f.archive()
	lines := []string{codexTurnLine(0, gpt, f.repo()), codexCount(1, 100, 0, 10, 0, nil)}
	f.write(filepath.Join(f.cfg.CodexHome, "archived_sessions", "rollout-old.jsonl"), lines...)
	f.write(filepath.Join(a, "codex", "sessions", "2026", "12", "20", "rollout-old.jsonl"), lines...)
	if got := total(f.cold(), Codex); got != 110 {
		t.Fatalf("total = %d, want 110", got)
	}
}
