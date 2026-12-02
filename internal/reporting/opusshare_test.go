// Tests for the Opus share: what an account keeps of its week for Fable and
// Mythos and the classes the default rotation ranks by (DESIGN A140).
package reporting

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

// noShare is the default settings with the Opus share off: what a test of the
// reservation without it decides with (DESIGN A140).
func noShare() settings.AutoSwitchSettings {
	s := settings.Default()
	s.FableReserve = 0
	return s
}

// shareOff turns the Opus share off in s's settings.json.
func shareOff(t *testing.T, s *store.Store) {
	t.Helper()
	if _, err := settings.SetSetting(s.BackupDir(), "autoswitch.fableReserve", "0"); err != nil {
		t.Fatal(err)
	}
}

func shareUsage(week, window float64, name string) *oauth.Usage {
	u := &oauth.Usage{}
	if week >= 0 {
		u.SevenDay = &oauth.Window{Pct: week}
	}
	if window >= 0 {
		u.Scoped = []oauth.ScopedWindow{{Name: name, Pct: window}}
	}
	return u
}

// The reserve is share × (100 − window %) / 100 of the week; an account is
// within its share while its week headroom is greater. No Fable or Mythos, a
// window at its bar or the rule off is no reserve; a missing reading is no
// answer, never "over" (DESIGN A140).
func TestOpusShareRule(t *testing.T) {
	fable := []string{"fable"}
	two := &oauth.Usage{SevenDay: &oauth.Window{Pct: 50}, Scoped: []oauth.ScopedWindow{{Name: "Fable", Pct: 80}, {Name: "Mythos", Pct: 20}}}
	fullest := &oauth.Usage{SevenDay: &oauth.Window{Pct: 30}, Scoped: []oauth.ScopedWindow{{Name: "Fable", Pct: 20}, {Name: "Weekly Fable", Pct: 60}}}
	for name, tc := range map[string]struct {
		u         *oauth.Usage
		families  []string
		share     float64
		known     bool
		none      bool
		reserve   float64
		over      bool
		free      float64
		windowFor string
	}{
		"fresh window keeps half the week": {u: shareUsage(30, 0, "Fable"), families: fable, share: 50, known: true, reserve: 50, free: 20, windowFor: "Fable"},
		"week at half is over":             {u: shareUsage(50, 0, "Fable"), families: fable, share: 50, known: true, reserve: 50, over: true, windowFor: "Fable"},
		"half the window left keeps 25":    {u: shareUsage(74, 50, "Fable"), families: fable, share: 50, known: true, reserve: 25, free: 1, windowFor: "Fable"},
		"week at 75 with half left":        {u: shareUsage(75, 50, "Fable"), families: fable, share: 50, known: true, reserve: 25, over: true, windowFor: "Fable"},
		"window just under its bar":        {u: shareUsage(96, 94, "Fable"), families: fable, share: 50, known: true, reserve: 3, free: 1, windowFor: "Fable"},
		"window at its bar":                {u: shareUsage(90, 95, "Fable"), families: fable, share: 50, known: true, none: true},
		"window spent":                     {u: shareUsage(99, 100, "Fable"), families: fable, share: 50, known: true, none: true},
		"another share":                    {u: shareUsage(30, 20, "Fable"), families: fable, share: 25, known: true, reserve: 20, free: 50, windowFor: "Fable"},
		"rule off":                         {u: shareUsage(90, 0, "Fable"), families: fable, share: 0, known: true, none: true},
		"runs neither":                     {u: shareUsage(90, 0, "Fable"), share: 50, known: true, none: true},
		"no reading":                       {families: fable, share: 50},
		"no week reading":                  {u: shareUsage(-1, 10, "Fable"), families: fable, share: 50},
		"no window reading":                {u: shareUsage(90, -1, "Fable"), families: fable, share: 50},
		"Mythos on its own window":         {u: shareUsage(30, 40, "Mythos"), families: []string{"mythos"}, share: 50, known: true, reserve: 30, free: 40, windowFor: "Mythos"},
		"Mythos metered by Fable (A111)":   {u: shareUsage(30, 40, "Fable"), families: []string{"mythos"}, share: 50, known: true, reserve: 30, free: 40, windowFor: "Fable"},
		"the family with the most room":    {u: two, families: []string{"fable", "mythos"}, share: 50, known: true, reserve: 40, free: 10, windowFor: "Mythos"},
		"a family's fullest window binds":  {u: fullest, families: fable, share: 50, known: true, reserve: 20, free: 50, windowFor: "Weekly Fable"},
		"an allocation leaving it out":     {u: two, families: []string{"fable"}, share: 50, known: true, reserve: 10, free: 40, windowFor: "Fable"},
	} {
		t.Run(name, func(t *testing.T) {
			got, known := opusShareFrom(tc.u, tc.families, tc.share, 95)
			if known != tc.known {
				t.Fatalf("known = %v, want %v (%+v)", known, tc.known, got)
			}
			if !tc.known || tc.none {
				if got != nil {
					t.Fatalf("share %+v, want none", got)
				}
				return
			}
			if got == nil || math.Abs(got.Reserve-tc.reserve) > 1e-9 || got.Over != tc.over || math.Abs(got.Free-tc.free) > 1e-9 || got.Window != tc.windowFor {
				t.Fatalf("share %+v, want reserve %v, over %v, free %v on %s", got, tc.reserve, tc.over, tc.free, tc.windowFor)
			}
		})
	}
}

// shareAccount is one account of a share fixture: its week and Fable window
// (below 0: none reported), plan, kind and catalog.
type shareAccount struct {
	week, fable float64
	plan        string // "ultra" when empty
	planInLogin bool   // only the stored login names the plan
	apiKey      bool
	catalog     []string // a known catalog's models; none when nil
	noUsage     bool
	noFable     bool     // no Fable login
	models      []string // an explicit allocation
}

// shareFixture is a roster in sequence order with the default login on live,
// the Fable store on fableLive with a Fable login for every OAuth account, an
// Opus session on the default login and a live session on the Mythos login
// of mythosBusy.
type shareFixture struct {
	order      []string
	accounts   map[string]shareAccount
	live       string
	fableLive  string
	mythosBusy string
}

func (fx shareFixture) store(t *testing.T) (*store.Store, time.Time) {
	t.Helper()
	clk := testutil.FixedClock(t, fixedNow)
	now := clk.Now()
	s := newStore(t, clk, nil)
	s.Platform = platform.Linux
	records, rows := map[string]any{}, map[string]any{}
	var seq []int
	reset := now.Add(3 * 24 * time.Hour).UTC().Format(time.RFC3339)
	for _, num := range fx.order {
		a := fx.accounts[num]
		n, _ := strconv.Atoi(num)
		seq = append(seq, n)
		email := "acct" + num + "@example.com"
		plan := a.plan
		if plan == "" {
			plan = "ultra"
		}
		rec := map[string]any{"email": email, "organizationUuid": "", "organizationName": "", "subscriptionType": plan}
		if a.models != nil {
			rec[store.ModelsKey] = a.models
		}
		creds := oauthCreds("at"+num, "rt"+num, 0)
		if a.planInLogin {
			delete(rec, "subscriptionType")
			creds = `{"claudeAiOauth":{"accessToken":"at` + num + `","refreshToken":"rt` + num + `","subscriptionType":"` + plan + `"}}`
		}
		if a.apiKey {
			rec["kind"] = "api_key"
			creds = `{"apiKey":"sk-ant-api-test-` + num + `"}`
		}
		records[num] = rec
		writeBackup(t, s, num, email, creds, `{"oauthAccount":{"emailAddress":"`+email+`"}}`)
		if num == fx.live {
			writeLiveConfig(t, s, email, "")
			writeActiveCreds(t, s, creds)
		}
		if a.noUsage || a.apiKey {
			continue
		}
		last := map[string]any{"five_hour": map[string]any{"pct": 5.0, "resets_at": reset}}
		if a.week >= 0 {
			last["seven_day"] = map[string]any{"pct": a.week, "resets_at": reset}
		}
		if a.fable >= 0 {
			last["scoped"] = []any{map[string]any{"name": "Fable", "pct": a.fable, "resets_at": reset}}
		}
		rows[num] = map[string]any{"email": email, "organizationUuid": "", "fetchedAt": clock.Seconds(clk) - 60, "lastGood": last}
	}
	live, _ := strconv.Atoi(fx.live)
	raw, err := json.Marshal(map[string]any{"activeAccountNumber": live, "lastUpdated": "x", "sequence": seq, "accounts": records})
	if err != nil {
		t.Fatal(err)
	}
	writeSequenceRaw(t, s, string(raw))
	writeUsageRows(t, s, rows)
	for _, num := range fx.order {
		if models := fx.accounts[num].catalog; models != nil {
			keepCVP(t, s, num, cvp.None, models)
		}
	}
	if fx.fableLive != "" {
		f, err := s.ForFable()
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetupFableDirectories(); err != nil {
			t.Fatal(err)
		}
		for _, num := range fx.order {
			if a := fx.accounts[num]; !a.apiKey && !a.noFable {
				if err := f.WriteAccountCredentials(num, "acct"+num+"@example.com", oauthCreds("fat"+num, "frt"+num, 0)); err != nil {
					t.Fatal(err)
				}
			}
		}
		putFableStore(t, s, oauthCreds("fat"+fx.fableLive, "frt"+fx.fableLive, 0))
	}
	liveSessionAs(t, s.DefaultProfileDir(), os.Getpid(), "s-opus")
	if _, err := RecordDefaultSessionModel(s.BackupDir(), "s-opus", "claude-opus-5-5", "", now); err != nil {
		t.Fatal(err)
	}
	if fx.mythosBusy != "" {
		if os.Getppid() <= 1 {
			t.Skip("no live process left to stand for a session")
		}
		liveSessionAs(t, s.DefaultProfileDir(), os.Getppid(), "s-mythos")
		scope := "mythos/" + store.AccountIdentityDigest("acct"+fx.mythosBusy+"@example.com", "")
		if _, err := RecordDefaultSessionModel(s.BackupDir(), "s-mythos", "claude-mythos-5-2", scope, now); err != nil {
			t.Fatal(err)
		}
	}
	return s, now
}

func ranksOf(r PolicyResult, nums []string) map[string]int {
	out := map[string]int{}
	for _, num := range nums {
		out[num] = r.ReservedRank(num)
	}
	return out
}

// The classes of DESIGN A140, best first: no reserve (a window spent, a plan
// or a catalog without Fable, an API key, an allocation without Fable and
// Mythos), within the share, the Fable
// store's account and the account whose Mythos login is in use within it,
// and over the share last, the Fable store's and the busy Mythos login's
// accounts included. An account without a reading ranks as without the rule.
// With the share off the ranks are those of A131.
func TestOpusShareClasses(t *testing.T) {
	within := shareAccount{week: 20, fable: 10}
	over := shareAccount{week: 70, fable: 10}
	accounts := map[string]shareAccount{
		"1": within, "2": within, "3": within, "4": over,
		"5":  {week: 70, fable: 100},
		"6":  {week: 70, fable: 10, plan: "pro"},
		"7":  {week: 70, fable: 10, catalog: []string{"claude-opus-5-5", "claude-sonnet-5-5"}},
		"8":  {apiKey: true},
		"9":  {noUsage: true},
		"10": {week: 20, fable: 30, noFable: true},
		"11": {week: 70, fable: 10, models: []string{"opus"}},
	}
	order := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}
	s, now := shareFixture{order: order, accounts: accounts, live: "1", fableLive: "2", mythosBusy: "3"}.store(t)
	r := DefaultSessionPolicyResult(s, settings.Default(), now)
	want := map[string]int{"1": 1, "2": 2, "3": 3, "4": 4, "5": 0, "6": 0, "7": 0, "8": 0, "9": 0, "10": 1, "11": 0}
	if got := ranksOf(r, order); !reflect.DeepEqual(got, want) {
		t.Fatalf("ranks %v, want %v", got, want)
	}
	if got := rankFrom(t, s, r, "1", now); len(got) != 8 || !reflect.DeepEqual(got[4:], []string{"10", "2", "3", "4"}) {
		t.Fatalf("a default tick off 1 tries %v; want 5, 6, 7, 11 first, then 10, 2, 3 and 4 last", got)
	}
	if !r.Reserved("4") || r.Reserved("5") || r.ShareReason("4") != "over its Opus share: week 70%, Fable 10%, 45% kept for Fable and Mythos" {
		t.Fatalf("reserved 4 %v, 5 %v; reason %q", r.Reserved("4"), r.Reserved("5"), r.ShareReason("4"))
	}
	// Within its share, an account the reservation without the rule leaves
	// alone (no Fable login beside a usable Fable store, A102) ranks after
	// the free ones but does not hand over: the default login may use it.
	if !r.Reserved("1") || r.Reserved("10") {
		t.Fatalf("hand-over off 1 %v, off 10 %v; want 1 only", r.Reserved("1"), r.Reserved("10"))
	}
	off := DefaultSessionPolicyResult(s, noShare(), now)
	if got, want := ranksOf(off, order), map[string]int{"1": 1, "2": 2, "3": 3, "4": 1, "5": 0, "6": 0, "7": 0, "8": 0, "9": 0, "10": 0, "11": 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("share off: ranks %v, want A131's %v", got, want)
	}

	accounts["2"], accounts["3"] = over, over
	s, now = shareFixture{order: order, accounts: accounts, live: "1", fableLive: "2", mythosBusy: "3"}.store(t)
	r = DefaultSessionPolicyResult(s, settings.Default(), now)
	if got := ranksOf(r, []string{"2", "3"}); got["2"] != 4 || got["3"] != 4 {
		t.Fatalf("over their share, the Fable store's and the busy Mythos login's accounts rank %v, want 4", got)
	}

	accounts["2"] = shareAccount{noUsage: true}
	s, now = shareFixture{order: order, accounts: accounts, live: "1", fableLive: "2"}.store(t)
	if got := DefaultSessionPolicyResult(s, settings.Default(), now).ReservedRank("2"); got != 2 {
		t.Fatalf("the Fable store's account without a reading ranks %d, want 2 as without the rule", got)
	}
}

// Beside a usable Fable store the share orders the accounts while the policy
// follows no live session on the default login: none lives, or each runs on
// the Fable store (DESIGN A102, A140).
func TestShareAppliesWithoutAFollowedSession(t *testing.T) {
	for name, unfollow := range map[string]func(*testing.T, *store.Store, time.Time){
		"no live session": func(t *testing.T, s *store.Store, _ time.Time) {
			if err := os.RemoveAll(filepath.Join(s.DefaultProfileDir(), "sessions")); err != nil {
				t.Fatal(err)
			}
		},
		"only a Fable store session": func(t *testing.T, s *store.Store, now time.Time) {
			liveSessionAs(t, s.DefaultProfileDir(), os.Getpid(), "s-fable")
			if _, err := RecordDefaultSessionModel(s.BackupDir(), "s-fable", "claude-fable-5-1", "fable", now); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, now := shareFixture{order: []string{"1", "2", "3"}, live: "1", fableLive: "3", accounts: map[string]shareAccount{
				"1": {week: 20, fable: 10}, "2": {week: 70, fable: 10}, "3": {week: 20, fable: 10}}}.store(t)
			unfollow(t, s, now)
			r := DefaultSessionPolicyResult(s, settings.Default(), now)
			if got := r.ReservedRank("2"); !r.ShareApplies() || got != autoswitch.RankOverShare {
				t.Fatalf("share applies %v, the account over its share ranks %d; want %d", r.ShareApplies(), got, autoswitch.RankOverShare)
			}
		})
	}
}

// An account the rule cannot read, here without a week reading, ranks as
// without the rule: reserved while it has Fable room (DESIGN A140).
func TestUnreadAccountKeepsItsReservedRank(t *testing.T) {
	s, now := shareFixture{order: []string{"1", "2"}, live: "1", accounts: map[string]shareAccount{
		"1": {week: 20, fable: 10}, "2": {week: -1, fable: 10}}}.store(t)
	on, off := DefaultSessionPolicyResult(s, settings.Default(), now), DefaultSessionPolicyResult(s, noShare(), now)
	if !on.ShareApplies() || on.ReservedRank("2") != autoswitch.RankReserved || off.ReservedRank("2") != autoswitch.RankReserved {
		t.Fatalf("share applies %v; ranks %d with the share, %d without; want %d", on.ShareApplies(), on.ReservedRank("2"), off.ReservedRank("2"), autoswitch.RankReserved)
	}
}

// An account whose catalog offers Mythos and not Fable keeps its reserve for
// Mythos, on the Fable window that meters it (DESIGN A111, A136, A140).
func TestMythosEntitlementKeepsAReserve(t *testing.T) {
	s, now := shareFixture{order: []string{"1", "2"}, live: "1", accounts: map[string]shareAccount{
		"1": {week: 20, fable: 10}, "2": {week: 70, fable: 10, catalog: []string{"claude-opus-5-5", "claude-mythos-5-2"}}}}.store(t)
	r := DefaultSessionPolicyResult(s, settings.Default(), now)
	if got, why := r.ReservedRank("2"), r.ShareReason("2"); got != autoswitch.RankOverShare || why != "over its Opus share: week 70%, Fable 10%, 45% kept for Fable and Mythos" {
		t.Fatalf("rank %d, reason %q; want over its share", got, why)
	}
}

// Where only the plan decides Fable and only the stored login names it, the
// policy keeps the reserve, reading the login as its reservation does; the
// answer the surfaces show reads no login and shows none (DESIGN A107, A140).
func TestOnlyThePolicyReadsThePlanFromTheLogin(t *testing.T) {
	s, now := shareFixture{order: []string{"1", "2"}, live: "1", accounts: map[string]shareAccount{
		"1": {week: 20, fable: 10}, "2": {week: 70, fable: 10, planInLogin: true}}}.store(t)
	if got := DefaultSessionPolicyResult(s, settings.Default(), now).ReservedRank("2"); got != autoswitch.RankOverShare {
		t.Fatalf("the policy ranks the account %d, want over its share (%d)", got, autoswitch.RankOverShare)
	}
	data, err := s.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	value := CollectUsageEntries(s, BuildAccountsInfo(s), map[string]bool{})["2"].DecisionValue()
	counter := &fableAnswerReads{Store: s.Creds, reads: map[string]int{}}
	s.Creds = counter
	if share, _ := OpusShareFor(s, data, "2", value, settings.Default(), now); share != nil || len(counter.reads) != 0 {
		t.Fatalf("the surfaces' answer: share %+v after login reads %v, want none and none", share, counter.reads)
	}
}

// shareRoster: 1 within its share (live), 2 over it, 3 with its Fable window
// spent, no Fable store.
var shareRoster = shareFixture{order: []string{"1", "2", "3"}, live: "1", accounts: map[string]shareAccount{
	"1": {week: 20, fable: 10}, "2": {week: 70, fable: 10}, "3": {week: 70, fable: 100}}}

// An idle Opus start takes the classes as the engine does while the share
// applies; without it a reserved account ranks with the free ones (A131).
func TestStartRankFollowsTheClasses(t *testing.T) {
	s, now := shareRoster.store(t)
	on := DefaultSessionPolicyResult(s, settings.Default(), now)
	if got := []int{on.StartRank("1"), on.StartRank("2"), on.StartRank("3")}; !reflect.DeepEqual(got, []int{1, 4, 0}) {
		t.Fatalf("share on: start ranks %v, want 1, 4, 0", got)
	}
	off := DefaultSessionPolicyResult(s, noShare(), now)
	if off.ReservedRank("2") != 1 || off.StartRank("2") != 0 || off.StartRank("1") != 0 {
		t.Fatalf("share off: ranks %d, start ranks %d %d; want reserved, started as free", off.ReservedRank("2"), off.StartRank("1"), off.StartRank("2"))
	}
}

// list, status and the account snapshot carry the one answer: JSON one
// opusShare object per row with a reserve, text a marker on an account over
// its share and the numbers under its usage; nothing with the share off.
func TestListStatusAndSnapshotShowTheShare(t *testing.T) {
	s, _ := shareRoster.store(t)
	payload, err := ListAccounts(s, false, true, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	rows := listRows(t, roundTrip(t, payload))
	if got := rows["1"]["opusShare"]; !reflect.DeepEqual(got, map[string]any{"reserve": 45.0, "free": 35.0, "over": false, "weekPct": 20.0, "window": "Fable", "windowPct": 10.0}) {
		t.Fatalf("row 1 opusShare %v", got)
	}
	if got := rows["2"]["opusShare"].(map[string]any); got["over"] != true || got["free"] != 0.0 {
		t.Fatalf("row 2 opusShare %v", got)
	}
	if _, has := rows["3"]["opusShare"]; has {
		t.Fatal("an account with its window spent carries a share")
	}
	var buf bytes.Buffer
	infos := BuildAccountsInfo(s)
	renderAccounts(&buf, s, infos, CollectUsageEntries(s, infos, map[string]bool{}), false)
	text := buf.String()
	if strings.Count(text, "("+OverShareMarker+")") != 1 || !strings.Contains(text, "  2: acct2@example.com [personal] ("+OverShareMarker+")") {
		t.Fatalf("list marks:\n%s", text)
	}
	for _, line := range []string{"• 45% of the week kept for Fable and Mythos (week 20%, Fable window 10%) · other models: 35% left",
		"• 45% of the week kept for Fable and Mythos (week 70%, Fable window 10%) · over its Opus share"} {
		if !strings.Contains(text, line) {
			t.Fatalf("list lacks %q:\n%s", line, text)
		}
	}
	status, err := Status(s, true)
	if err != nil {
		t.Fatal(err)
	}
	if active := status.(map[string]any)["active"].(map[string]any); active["opusShare"].(map[string]any)["reserve"] != 45.0 {
		t.Fatalf("status --json active %v", active)
	}
	buf.Reset()
	renderStatus(&buf, s)
	if !strings.Contains(buf.String(), "• 45% of the week kept for Fable and Mythos (week 20%, Fable window 10%) · other models: 35% left") || strings.Contains(buf.String(), OverShareMarker) {
		t.Fatalf("status:\n%s", buf.String())
	}
	snap := Snapshot(s, map[string]bool{})
	if snap.Accounts[0].OpusShare == nil || snap.Accounts[0].OpusShare.Over || snap.Accounts[1].OpusShare == nil || !snap.Accounts[1].OpusShare.Over || snap.Accounts[2].OpusShare != nil {
		t.Fatalf("snapshot shares %+v %+v %+v", snap.Accounts[0].OpusShare, snap.Accounts[1].OpusShare, snap.Accounts[2].OpusShare)
	}
	shareOff(t, s)
	payload, _ = ListAccounts(s, false, true, map[string]bool{})
	if raw := jsonString(roundTrip(t, payload)); strings.Contains(raw, "opusShare") {
		t.Fatalf("list --json with the share off: %s", raw)
	}
}

// status marks an active account over its share as list marks its row.
func TestStatusMarksTheActiveAccountOverItsShare(t *testing.T) {
	fx := shareRoster
	fx.live = "2"
	s, _ := fx.store(t)
	var buf bytes.Buffer
	renderStatus(&buf, s)
	if !strings.Contains(buf.String(), "Status: Account-2 (acct2@example.com [personal]) ("+OverShareMarker+")\n") {
		t.Fatalf("status:\n%s", buf.String())
	}
}

// The surfaces read a cached value as of now: a Fable window whose reset has
// passed since the fetch reads 0 %, so the account keeps half its week.
func TestSurfacesReadTheShareAsOfNow(t *testing.T) {
	s, now := shareFixture{order: []string{"1"}, live: "1", accounts: map[string]shareAccount{"1": {week: 20, fable: 100}}}.store(t)
	row := usageRow(t, s, "1")
	window := row["lastGood"].(map[string]any)["scoped"].([]any)[0].(map[string]any)
	window["resets_at"] = now.Add(-time.Minute).UTC().Format(time.RFC3339)
	writeUsageRows(t, s, map[string]any{"1": row})
	payload, err := ListAccounts(s, false, true, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := listRows(t, roundTrip(t, payload))["1"]["opusShare"].(map[string]any); got["reserve"] != 50.0 || got["windowPct"] != 0.0 {
		t.Fatalf("opusShare %v, want 50 kept on a renewed Fable window", got)
	}
}

// The counting caption names the accounts kept for Fable and Mythos as it
// names the reserved ones without the share, and those over it.
func TestCountingCaptionNamesTheShare(t *testing.T) {
	s, _ := shareRoster.store(t)
	if got, want := CountedForSwitch(s).Caption, "counting 5h + 7d; no live Fable session — accounts kept for Fable and Mythos: 1; over their Opus share: 2"; got != want {
		t.Fatalf("caption %q, want %q", got, want)
	}
	shareOff(t, s)
	if got, want := CountedForSwitch(s).Caption, "counting 5h + 7d; no live Fable session — accounts with Fable room reserved: 1, 2"; got != want {
		t.Fatalf("share off: caption %q, want %q", got, want)
	}
}
