// Tests for where the catalog check runs (DESIGN A136): the side rounds of
// the scheduled tick, the auto loop and the dashboard's hosted engine.
package cli

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	codexauto "github.com/tyclab/tycswap/internal/codex/autoswitch"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
)

type roundKey struct{}

// recordSideRounds replaces the check with a recorder of the contexts it
// got and of the Codex ticks src had served by then.
func recordSideRounds(t *testing.T, src *fakeCodexSource) *[]sideRound {
	t.Helper()
	var calls []sideRound
	prev := cvpSideRound
	cvpSideRound = func(ctx context.Context, _ *core.Switcher) {
		r := sideRound{ctx: ctx}
		if src != nil {
			r.codexTicks = src.Snapshots()
		}
		calls = append(calls, r)
	}
	t.Cleanup(func() { cvpSideRound = prev })
	return &calls
}

type sideRound struct {
	ctx        context.Context
	codexTicks int
}

// The scheduled tick checks while auto-switch is off and on, after the Codex
// tick; a dry run and the status line's observation never check.
func TestScheduledTicksRunTheCheck(t *testing.T) {
	sw := fixtureSwitcher(t)
	useSwitcher(t, sw)
	src := &fakeCodexSource{activePct: 10, accounts: 2}
	useCodexSource(t, src)
	calls := recordSideRounds(t, src)
	for _, step := range []struct {
		name  string
		on    bool
		argv  []string
		calls int
	}{
		{"off", false, []string{"auto", "--once"}, 1},
		{"off, a dry run", false, []string{"auto", "--once", "--dry-run"}, 1},
		{"off, the status line", false, []string{"auto", "--observe"}, 1},
		{"on", true, []string{"auto", "--once"}, 2},
		{"on, a dry run", true, []string{"auto", "--once", "--dry-run"}, 2},
		{"on, the status line", true, []string{"auto", "--observe"}, 2},
	} {
		if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", map[bool]string{false: "false", true: "true"}[step.on]); err != nil {
			t.Fatal(err)
		}
		before, had := src.Snapshots(), len(*calls)
		runCodex(t, nearBarLine, step.argv...)
		if len(*calls) != step.calls {
			t.Fatalf("%s: %d checks, want %d", step.name, len(*calls), step.calls)
		}
		if step.on && len(*calls) > had && (*calls)[had].codexTicks <= before {
			t.Fatalf("%s: the check ran before the Codex tick", step.name)
		}
	}
}

// The loop's round and the hosted engine's round pass their context to the
// check, after the Codex tick; a dry run never checks.
func TestLoopRoundsRunTheCheckAfterCodex(t *testing.T) {
	sw := fixtureSwitcher(t)
	if _, err := settings.SetSetting(sw.BackupDir(), "autoswitch.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	calls := recordSideRounds(t, nil)
	ctx := context.WithValue(context.Background(), roundKey{}, "round")
	var order []string
	codexTick := func(got context.Context) {
		if got != ctx {
			t.Error("the Codex tick got another context")
		}
		order = append(order, "codex")
	}
	prev := cvpSideRound
	cvpSideRound = func(got context.Context, s *core.Switcher) {
		order = append(order, "check")
		prev(got, s)
	}
	t.Cleanup(func() { cvpSideRound = prev })
	emit := func(autoswitch.Event) {}
	merged := settings.Load(sw.BackupDir())
	autoSideRound(ctx, sw, merged, emit, false, false, codexTick)
	autoSideRound(ctx, sw, merged, emit, true, false, codexTick)
	if strings.Join(order, ",") != "codex,check,codex" || len(*calls) != 1 || (*calls)[0].ctx != ctx {
		t.Fatalf("loop rounds: %v, %d checks", order, len(*calls))
	}

	src := &fakeCodexSource{activePct: 10, accounts: 2}
	*calls = nil
	cvpSideRound = func(got context.Context, _ *core.Switcher) {
		*calls = append(*calls, sideRound{ctx: got, codexTicks: src.Snapshots()})
	}
	newAutoFacade(sw, nil).codexRound(ctx, codexauto.New(src, 90, 10))
	if len(*calls) != 1 || (*calls)[0].ctx != ctx || (*calls)[0].codexTicks != 1 {
		t.Fatalf("hosted round: %+v", *calls)
	}
}

// Without a roster, the commands that list accounts (cvp, models --list,
// login) answer with an empty list and exit 0; none dereferences a roster
// that is not there.
func TestCatalogCommandsWithoutARoster(t *testing.T) {
	cleanHome(t)
	for _, argv := range [][]string{{"cvp"}, {"cvp", "--check"}, {"models", "--list"}} {
		if code, out, errb := runCLI(t, argv, false, false); code != 0 || out != "" {
			t.Errorf("%v: %d %q %q", argv, code, out, errb)
		}
	}
	for _, argv := range [][]string{{"login", "--list"}, {"login"}, {"fable", "--login"}} {
		code, out, errb := runCLI(t, argv, false, false)
		if runtime.GOOS == "darwin" && argv[0] == "fable" {
			// macOS has no Fable store: the command refuses before it lists.
			if code != 1 || out != "" || !strings.Contains(errb, store.ErrFableUnsupported.Error()) {
				t.Errorf("%v on macOS: %d %q %q", argv, code, out, errb)
			}
			continue
		}
		if code != 0 || !strings.Contains(out+errb, "needs a sign-in") {
			t.Errorf("%v: %d %q %q", argv, code, out, errb)
		}
	}
	for _, argv := range [][]string{{"cvp", "--json"}, {"cvp", "--check", "--json"}, {"models", "--list", "--json"}, {"login", "--list", "--json"}} {
		code, out, errb := runCLI(t, argv, false, false)
		var doc struct {
			Accounts []any `json:"accounts"`
		}
		if err := json.Unmarshal([]byte(out), &doc); code != 0 || err != nil || doc.Accounts == nil || len(doc.Accounts) != 0 {
			t.Errorf("%v: %d %q %q", argv, code, out, errb)
		}
	}
	for _, argv := range [][]string{{"cvp", "--check", "1"}, {"login", "1"}} {
		if code, _, _ := runCLI(t, argv, false, false); code != 1 {
			t.Errorf("%v without a roster: %d", argv, code)
		}
	}
}

// A Mythos start right after one account's answer arrived (add checked it)
// stays on its start login: the next side round answers every account, not
// the first one without an answer.
func TestMythosStartAfterPartialAnswersStaysOnItsStartLogin(t *testing.T) {
	usage := map[string][3]float64{"1": {50, 50, 50}, "2": {50, 50, 50}, "5": {10, 10, 10}}
	sw, _ := mythosStart(t, "", usage, []string{"2"}, nil)
	if _, err := sw.SwitchTo("2", true); err != nil {
		t.Fatal(err)
	}
	useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &mythosCatalog, "2": &mythosCatalog, "5": &mythosCatalog})
	checkAddedAccount(sw, "5", nil)
	cvpRound(context.Background(), sw)
	stderr := startModel(t, "claude-mythos-5-2")
	if liveSlot(sw) != "2" {
		t.Fatalf("a Mythos start moved the start login to Account-%s: %q", liveSlot(sw), stderr)
	}
}

// A known answer whose models name no family says nothing after its time,
// never a bare "offers".
func TestCVPRowNamesOffersOnlyWithAFamily(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	r := cvpRow{Checked: true, Result: cvp.Result{Status: cvp.None, Models: []string{"gpt-5"}, CheckedAt: now.Add(-2 * time.Hour)}}
	if got := r.text(now); got != "CVP: none, checked 2026-12-01 10:00 UTC (2h ago)" {
		t.Fatalf("row %q", got)
	}
}
