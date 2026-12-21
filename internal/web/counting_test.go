//go:build linux

package web

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/usage"
)

// The caption says in one line what auto-switch counts and why, for each
// way the count comes about, the Opus share's classes
// included.
func TestCountingCaption(t *testing.T) {
	for name, tc := range map[string]struct {
		in   CountingView
		want string
	}{
		"sessions-fable-counted": {CountingView{Mode: "sessions", Models: []string{"Fable"}, Sessions: []string{"fable", "opus"}},
			"counting 5h + 7d + Fable (live Fable sessions)"},
		"sessions-fable-unservable": {CountingView{Mode: "sessions", Models: []string{}, Sessions: []string{"fable"}, Unservable: []string{"Fable"}},
			"counting 5h + 7d; Fable not counted: no usable account can serve it"},
		"sessions-no-fable-session": {CountingView{Mode: "sessions", Models: []string{}, Sessions: []string{"opus"}, Reserved: []string{"3", "11"}},
			"counting 5h + 7d; no live Fable session — accounts with Fable room reserved: 3, 11"},
		"sessions-opus-share": {CountingView{Mode: "sessions", Models: []string{}, Sessions: []string{"opus"}, Reserved: []string{"1"}, FableReserve: 50, OverShare: []string{"2"}},
			"counting 5h + 7d; no live Fable session — accounts kept for Fable and Mythos: 1; over their Opus share: 2"},
		"sessions-none-reported": {CountingView{Mode: "sessions", Models: []string{}},
			"counting 5h + 7d; no live session has reported its model"},
		"hosted": {CountingView{Mode: "hosted", Models: []string{}},
			"counting 5h + 7d (the engine hosted here does not follow sessions)"},
	} {
		if got := countingCaption(tc.in); got != tc.want {
			t.Errorf("%s: caption %q, want %q", name, got, tc.want)
		}
	}
}

// The state document carries the engine host's count with its caption, and
// the last tick of a scheduler that runs the ticks elsewhere.
func TestStateCarriesCountingAndLastTick(t *testing.T) {
	h := newHarness(t)
	at := 1758276100.0
	h.auto.mu.Lock()
	h.auto.view.Counting = &CountingView{Mode: "sessions", Models: []string{}, Sessions: []string{"opus"}, Unservable: []string{}, Reserved: []string{"2"}}
	h.auto.view.LastTickAt = &at
	h.auto.mu.Unlock()
	var st struct {
		Auto struct {
			LastTickAt *float64 `json:"lastTickAt"`
			Counting   struct {
				Mode     string   `json:"mode"`
				Reserved []string `json:"reserved"`
				Caption  string   `json:"caption"`
			} `json:"counting"`
		} `json:"auto"`
	}
	if err := json.Unmarshal(readBody(t, h.get("/api/state")), &st); err != nil {
		t.Fatal(err)
	}
	c := st.Auto.Counting
	if c.Mode != "sessions" || len(c.Reserved) != 1 || c.Caption != "counting 5h + 7d; no live Fable session — accounts with Fable room reserved: 2" {
		t.Fatalf("counting = %+v", c)
	}
	if st.Auto.LastTickAt == nil || *st.Auto.LastTickAt != at {
		t.Fatalf("lastTickAt = %v, want %v", st.Auto.LastTickAt, at)
	}
}

// The dashboard's rows read cached usage through oauth.AsOf for every
// provider normalized onto five_hour/seven_day/scoped, so a window whose reset
// has passed reads 0 % with no reset time until the next poll lands.
func TestStateRowsReadRenewedWindows(t *testing.T) {
	h := newHarness(t)
	past := testNow.Add(-time.Minute).UTC().Format(time.RFC3339)
	future := "2026-09-22T00:00:00Z"
	snap := sampleSnapshot()
	snap.Accounts[0].Usage.LastGood = map[string]any{
		"five_hour": map[string]any{"pct": 100.0, "resets_at": past, "countdown": "0m", "clock": "09:59"},
		"seven_day": map[string]any{"pct": 30.0, "resets_at": future},
	}
	snap.Accounts = append(snap.Accounts,
		reporting.AccountSnapshot{
			Number: "1", Provider: reporting.ProviderAgy, Email: "agy@example.com", Kind: "oauth",
			Usage: usage.UsageEntry{
				LastGood: map[string]any{
					"five_hour": map[string]any{"pct": 29.0, "resets_at": past, "countdown": "0m", "clock": "09:59"},
					"seven_day": map[string]any{"pct": 19.0, "resets_at": future},
					"scoped":    []any{map[string]any{"name": "Claude/GPT", "pct": 40.0, "resets_at": past, "countdown": "0m"}},
				},
				FetchedAt: f64(1758276000),
				AgeS:      f64(10.26),
			},
		},
		reporting.AccountSnapshot{
			Number: "1", Provider: reporting.ProviderCodex, Email: "codex@example.com", Kind: "oauth",
			Usage: usage.UsageEntry{
				LastGood: map[string]any{
					"five_hour": map[string]any{"pct": 55.0, "resets_at": past, "countdown": "0m"},
					"seven_day": map[string]any{"pct": 12.0, "resets_at": future},
				},
				FetchedAt: f64(1758276000),
				AgeS:      f64(10.26),
			},
		},
	)
	h.fa.mu.Lock()
	h.fa.snap = snap
	h.fa.mu.Unlock()
	var st struct {
		Accounts []struct {
			Provider string `json:"provider"`
			Email    string `json:"email"`
			Usage    struct {
				FiveHour map[string]any   `json:"fiveHour"`
				SevenDay map[string]any   `json:"sevenDay"`
				Scoped   []map[string]any `json:"scoped"`
			} `json:"usage"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(readBody(t, h.get("/api/state")), &st); err != nil {
		t.Fatal(err)
	}
	wantWeek := map[string]float64{
		"alice@example.com": 30.0,
		"agy@example.com":   19.0,
		"codex@example.com": 12.0,
	}
	seen := 0
	for _, a := range st.Accounts {
		wk, ok := wantWeek[a.Email]
		if !ok {
			continue
		}
		seen++
		five, week := a.Usage.FiveHour, a.Usage.SevenDay
		if five["pct"] != 0.0 || five["resetsAt"] != nil || five["countdown"] != nil || week["pct"] != wk || week["resetsAt"] != future {
			t.Fatalf("%s (%s): 5h %v, 7d %v; want 5h renewed (0 %%, no reset), 7d pct=%v reset=%s", a.Email, a.Provider, five, week, wk, future)
		}
		if a.Provider == reporting.ProviderAgy {
			if len(a.Usage.Scoped) != 1 || a.Usage.Scoped[0]["pct"] != 0.0 || a.Usage.Scoped[0]["resetsAt"] != nil || a.Usage.Scoped[0]["countdown"] != nil {
				t.Fatalf("agy scoped = %v; want renewed (0 %%, no reset)", a.Usage.Scoped)
			}
		}
	}
	if seen != len(wantWeek) {
		t.Fatalf("checked %d accounts, want %d", seen, len(wantWeek))
	}
}
