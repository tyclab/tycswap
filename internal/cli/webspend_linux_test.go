//go:build linux

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	codexstore "github.com/tyclab/tycswap/internal/codex/store"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/spend"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/web"
)

// TestQuotaReaderReadsTheCachesOnly: the Pace view reads each provider's
// usage table and quota history from disk under a temp HOME, by slot, and a
// broken provider stays an error of its own.
func TestQuotaReaderReadsTheCachesOnly(t *testing.T) {
	sw := fixtureSwitcher(t)
	t.Setenv(spend.ArchiveEnv, "")
	ids := map[string]usage.Identity{"2": {Email: "bob@example.com"}}
	rec := map[string]usage.FetchRecord{"2": {
		Usage:  map[string]any{"seven_day": map[string]any{"pct": 40.0}},
		Meters: []oauth.Meter{{Name: "seven_day", DurationS: 604800, Pct: 40, ResetsAt: "2099-01-01T00:00:00+00:00"}},
	}}
	_, claim, err := sw.Store.Usage.ReserveClaim([]string{"2"}, ids, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := sw.Store.Usage.RecordClaim(claim, rec, ids); err != nil {
		t.Fatal(err)
	}
	codexDir := t.TempDir()
	q := quotaReader{claude: sw.Store, codex: codexstore.New(codexstore.Options{Root: codexDir}), clk: sw.Clk}
	got := q.Quotas()

	cl := got[spend.Claude]
	if !cl.Present || cl.Err != nil || len(cl.Accounts) != 4 {
		t.Fatalf("claude %+v", cl)
	}
	var bob web.QuotaAccount
	for _, a := range cl.Accounts {
		if a.Slot == "2" {
			bob = a
		}
		if a.Slot == "1" && !a.Active {
			t.Fatal("slot 1 is the fixture's active account")
		}
	}
	if len(bob.Series) != 1 || bob.Series[0].Meter != "seven_day" || bob.Series[0].Samples[0].Pct != 40 || bob.FetchedAt == 0 {
		t.Fatalf("slot 2 %+v", bob)
	}
	if got[spend.Codex].Present || got[spend.Agy].Present {
		t.Fatalf("no Codex or agy slots, but %+v", got)
	}
	if entries, _ := os.ReadDir(codexDir); len(entries) != 0 {
		t.Fatalf("reading wrote into the Codex store: %v", entries)
	}

	// The side tables are read the way their caches keep them.
	dir := filepath.Join(t.TempDir(), "cache")
	side := usage.NewStore(dir, sw.Clk)
	side.EnableHistory(spend.Codex)
	cid := map[string]usage.Identity{"1": {Email: "c@example.com", OrgUUID: "acct-1"}}
	_, sideClaim, err := side.ReserveClaim([]string{"1"}, cid, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := side.RecordClaim(sideClaim, map[string]usage.FetchRecord{"1": {Usage: map[string]any{}, Meters: []oauth.Meter{{Name: "primary", DurationS: 18000, Pct: 12}}}}, cid); err != nil {
		t.Fatal(err)
	}
	p := q.sideQuotas(spend.Codex, dir, cid, "1")
	if !p.Present || len(p.Accounts) != 1 || !p.Accounts[0].Active || len(p.Accounts[0].Series) != 1 {
		t.Fatalf("codex %+v", p)
	}

	broken := guardQuotas(func() web.QuotaProvider { panic(errors.New("bad table")) })
	if !broken.Present || broken.Err == nil {
		t.Fatalf("a panicking reader must turn into an error: %+v", broken)
	}
}

// TestSpendDepsWithoutAnArchive: the spend service starts with no archive
// configured and the Pace reader always.
func TestSpendDepsWithoutAnArchive(t *testing.T) {
	sw := fixtureSwitcher(t)
	t.Setenv(spend.ArchiveEnv, "")
	var logs []string
	d := spendDeps(sw, nil, nil, func(s string) { logs = append(logs, s) })
	if d.Spend == nil || d.Pace == nil || len(logs) != 0 {
		t.Fatalf("deps %+v logs %v", d, logs)
	}
	// Refresh waits for its scan, so nothing writes after the test ends.
	if snap := d.Spend.(*spend.Service).Refresh(); snap.Coverage.ArchiveConfigured || !snap.HasData {
		t.Fatalf("one scan of an empty home: %+v", snap.Coverage)
	}
}
