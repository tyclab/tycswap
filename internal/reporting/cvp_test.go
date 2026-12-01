package reporting

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/testutil"
)

const (
	orgA = "00000000-0000-4000-8000-00000000000a"
	orgB = "00000000-0000-4000-8000-00000000000b"
)

var (
	catalogGrant = &oauth.ModelCatalog{Models: []string{"claude-opus-5-5", "claude-mythos-5-2", "claude-fable-5-2", "claude-sonnet-5-5"}, ProgramBadge: "CVP: Defense Access"}
	catalogNone  = &oauth.ModelCatalog{Models: []string{"claude-opus-5-5", "claude-fable-5-2", "claude-haiku-5-0"}}
)

func keepCVP(t *testing.T, s *store.Store, num, status string, models []string) {
	t.Helper()
	data, err := s.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	r := cvp.Result{Status: status, Models: models, CheckedAt: time.Date(2026, 7, 17, 11, 0, 0, 0, time.UTC)}
	switch status {
	case cvp.Granted:
		r.Tier = "Defense Access"
	case cvp.Unknown:
		r.Reason = "model catalog: HTTP 503"
	}
	if _, err := cvp.Record(s.BackupDir(), store.CVPKey(data, num), r); err != nil {
		t.Fatal(err)
	}
}

// The list marks a grant and an unknown check, carries every answer and
// the families offered in its JSON, and shows Mythos and Fable from the
// catalog, with JSON saying which decided (DESIGN A136).
func TestListAndSnapshotShowTheCatalog(t *testing.T) {
	clk := testutil.FixedClock(t, fixedNow)
	s := newStore(t, clk, nil)
	writeLiveConfig(t, s, "alice@example.com", "")
	writeSequenceRaw(t, s, `{
  "activeAccountNumber": 1, "lastUpdated": "x", "sequence": [1, 2, 3, 4, 5, 6],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": "", "organizationName": ""},
    "2": {"email": "bob@example.com", "organizationUuid": "", "organizationName": ""},
    "3": {"email": "carol@example.com", "organizationUuid": "", "organizationName": ""},
    "4": {"email": "dan@example.com", "organizationUuid": "", "organizationName": ""},
    "5": {"email": "eve@example.com", "organizationUuid": "", "organizationName": "", "mythos": false},
    "6": {"email": "fay@example.com", "organizationUuid": "", "organizationName": ""}
  }
}`)
	writeActiveCreds(t, s, oauthCreds("at1", "rt1", 0))
	for num, email := range map[string]string{"2": "bob", "3": "carol", "4": "dan", "5": "eve", "6": "fay"} {
		writeBackup(t, s, num, email+"@example.com", oauthCreds("at"+num, "rt"+num, 0), `{"oauthAccount":{"emailAddress":"`+email+`@example.com"}}`)
	}
	keepCVP(t, s, "1", cvp.Granted, catalogGrant.Models)
	keepCVP(t, s, "2", cvp.Granted, []string{"claude-opus-5-5"})
	keepCVP(t, s, "3", cvp.Unknown, nil)
	keepCVP(t, s, "4", cvp.None, catalogNone.Models)
	keepCVP(t, s, "5", cvp.Granted, catalogGrant.Models)

	infos := BuildAccountsInfo(s)
	var buf bytes.Buffer
	renderAccounts(&buf, s, infos, CollectUsageEntries(s, infos, nil), false)
	out := buf.String()
	for _, want := range []string{
		"1: alice@example.com [personal] (active) (Fable) (Mythos) (CVP: Defense Access)",
		"2: bob@example.com [personal] (CVP: Defense Access)\n",
		"3: carol@example.com [personal] (CVP ?)\n",
		"4: dan@example.com [personal] (Fable)\n",
		"5: eve@example.com [personal] (Fable) (Mythos) (CVP: Defense Access)\n",
		"6: fay@example.com [personal]\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
	// A box without any Mythos login names no Mythos sign-in (DESIGN A137).
	// An earlier version's explicit false decides nothing (DESIGN A138).
	if strings.Count(out, "(Mythos)") != 2 || strings.Contains(out, "Mythos login") {
		t.Errorf("accounts 1 and 5 run Mythos, and no Mythos login is named:\n%s", out)
	}

	got, err := ListAccounts(s, false, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := got.(map[string]any)["accounts"].([]any)
	row := func(i int) map[string]any { return rows[i].(map[string]any) }
	if r := row(0); r["mythos"] != true || r["mythosBy"] != "catalog" || r["fableCapable"] != true || r["fableBy"] != "catalog" || !reflect.DeepEqual(r["offered"], []string{"fable", "mythos", "opus", "sonnet"}) {
		t.Errorf("row 1 %v", r)
	}
	wantCVP := map[string]any{"status": "granted", "tier": "Defense Access", "checkedAt": "2026-07-17T11:00:00Z"}
	if c, _ := row(0)["cvp"].(map[string]any); !reflect.DeepEqual(c, wantCVP) {
		t.Errorf("row 1 cvp %v", c)
	}
	if r := row(1); r["mythos"] != nil || r["mythosBy"] != nil || r["fableCapable"] != nil || r["fableBy"] != "catalog" || !reflect.DeepEqual(r["offered"], []string{"opus"}) {
		t.Errorf("a grant without a Mythos model runs Mythos: %v", r)
	}
	if c, _ := row(2)["cvp"].(map[string]any); c["status"] != "unknown" || c["reason"] != "model catalog: HTTP 503" || row(2)["offered"] != nil || row(2)["fableBy"] != nil {
		t.Errorf("row 3 %v", row(2))
	}
	if c, _ := row(3)["cvp"].(map[string]any); c["status"] != "none" || c["tier"] != nil || !reflect.DeepEqual(row(3)["offered"], []string{"fable", "haiku", "opus"}) {
		t.Errorf("row 4 %v", row(3))
	}
	if r := row(4); r["mythos"] != true || r["mythosBy"] != "catalog" {
		t.Errorf("an explicit false over a Mythos catalog: %v", r)
	}
	for _, key := range []string{"cvp", "mythosBy", "mythos", "offered", "fableCapable", "fableBy"} {
		if _, present := row(5)[key]; present {
			t.Errorf("an unchecked account has %s: %v", key, row(5))
		}
	}

	for _, a := range Snapshot(s, nil).Accounts {
		wantBy := map[string]string{"1": store.MythosByCatalog, "5": store.MythosByCatalog}[a.Number]
		if a.Mythos != (a.Number == "1" || a.Number == "5") || a.MythosBy != wantBy || (a.CVP != nil) != (a.Number != "6") {
			t.Errorf("snapshot %s: Mythos=%v by %q cvp %+v", a.Number, a.Mythos, a.MythosBy, a.CVP)
		}
		fable, fableBy := a.Number == "1" || a.Number == "4" || a.Number == "5", ""
		if a.Number != "3" && a.Number != "6" {
			fableBy = store.FableByCatalog
		}
		if a.FableCapable != fable || a.FableBy != fableBy {
			t.Errorf("snapshot %s: Fable=%v by %q", a.Number, a.FableCapable, a.FableBy)
		}
	}
}

// A Mythos session restricts the login to the accounts whose catalog
// offers Mythos, as to marked ones (DESIGN A106, A136).
func TestPolicyCountsCatalogMythosAccounts(t *testing.T) {
	clk := testutil.FixedClock(t, fixedNow)
	s := newStore(t, clk, nil)
	writeSequenceRaw(t, s, `{
  "activeAccountNumber": 1, "lastUpdated": "x", "sequence": [1, 2, 3],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": ""},
    "2": {"email": "bob@example.com", "organizationUuid": ""},
    "3": {"email": "carol@example.com", "organizationUuid": ""}
  }
}`)
	keepCVP(t, s, "1", cvp.None, catalogGrant.Models)
	keepCVP(t, s, "2", cvp.Granted, catalogNone.Models)
	keepCVP(t, s, "3", cvp.Unknown, nil)
	data, _ := s.ReadSequence()
	if got := strings.Join(markedForMythos(s, data), ","); got != "1" {
		t.Fatalf("accounts that run Mythos: %q", got)
	}
}

// CVPToken takes the credential the usage fetch takes: an inactive account's
// unexpired backup, nothing for an API key or an account without one.
func TestCVPTokenTakesTheFetchCredential(t *testing.T) {
	clk := testutil.FixedClock(t, fixedNow)
	s := newStore(t, clk, nil)
	writeLiveConfig(t, s, "alice@example.com", "")
	writeSequenceRaw(t, s, `{
  "activeAccountNumber": 1, "lastUpdated": "x", "sequence": [1, 2, 3, 4],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": ""},
    "2": {"email": "bob@example.com", "organizationUuid": ""},
    "3": {"email": "carol@example.com", "organizationUuid": "", "kind": "api_key"},
    "4": {"email": "dan@example.com", "organizationUuid": ""}
  }
}`)
	future := clk.Now().Add(time.Hour).UnixMilli()
	writeActiveCreds(t, s, oauthCreds("at1", "rt1", future))
	writeBackup(t, s, "2", "bob@example.com", oauthCreds("at2", "rt2", future), `{"oauthAccount":{"emailAddress":"bob@example.com"}}`)
	writeBackup(t, s, "3", "carol@example.com", "sk-ant-api03-key", `{}`)
	for num, want := range map[string][2]string{
		"2": {"at2", ""},
		"3": {"", "API-key account"},
		"4": {"", "no credentials"},
		"9": {"", "no such account"},
	} {
		auth := CVPToken(context.Background(), s, num)
		if auth.Token != want[0] || auth.Reason != want[1] {
			t.Errorf("Account-%s: token %q, reason %q; want %q, %q", num, auth.Token, auth.Reason, want[0], want[1])
		}
	}
}

// The check asks the catalog with the account's token and keeps its answer:
// a grant, none, another organization's answer as unknown, no request for
// an account without a token, and a failed request after a known answer
// keeps that answer.
func TestCheckCVPAsksTheCatalog(t *testing.T) {
	clk := testutil.FixedClock(t, fixedNow)
	var asked []string
	failing := false
	client := &oauth.FakeClient{ModelCatalogFn: func(_ context.Context, token string) (*oauth.ModelCatalog, error) {
		asked = append(asked, token)
		if failing {
			return nil, &oauth.HTTPError{Code: 503}
		}
		cat := map[string]oauth.ModelCatalog{"at2": *catalogGrant, "at3": *catalogNone, "at5": *catalogGrant}[token]
		cat.OrgUUID = map[string]string{"at2": orgA, "at3": orgA, "at5": orgB}[token]
		return &cat, nil
	}}
	s := newStore(t, clk, client)
	writeLiveConfig(t, s, "alice@example.com", "")
	writeSequenceRaw(t, s, `{
  "activeAccountNumber": 1, "lastUpdated": "x", "sequence": [1, 2, 3, 4, 5],
  "accounts": {
    "1": {"email": "alice@example.com", "organizationUuid": ""},
    "2": {"email": "bob@example.com", "organizationUuid": "`+orgA+`"},
    "3": {"email": "carol@example.com", "organizationUuid": "`+orgA+`"},
    "4": {"email": "dan@example.com", "organizationUuid": ""},
    "5": {"email": "eve@example.com", "organizationUuid": "`+orgA+`"}
  }
}`)
	future := clk.Now().Add(time.Hour).UnixMilli()
	writeActiveCreds(t, s, oauthCreds("at1", "rt1", future))
	for num, email := range map[string]string{"2": "bob", "3": "carol", "5": "eve"} {
		writeBackup(t, s, num, email+"@example.com", oauthCreds("at"+num, "rt"+num, future), `{"oauthAccount":{"emailAddress":"`+email+`@example.com"}}`)
	}
	for num, want := range map[string]cvp.Result{
		"2": {Status: cvp.Granted, Tier: "Defense Access", Models: catalogGrant.Models, CheckedAt: clk.Now().UTC()},
		"3": {Status: cvp.None, Models: catalogNone.Models, CheckedAt: clk.Now().UTC()},
		"4": cvp.UnknownResult(clk.Now(), "no credentials"),
		"5": cvp.UnknownResult(clk.Now(), "token belongs to another organization"),
	} {
		if got, _ := CheckCVP(context.Background(), s, num); !reflect.DeepEqual(got, want) {
			t.Errorf("Account-%s: %+v, want %+v", num, got, want)
		}
	}
	if !sameSet(asked, []string{"at2", "at3", "at5"}) {
		t.Errorf("asked with %v", asked)
	}
	data, _ := s.ReadSequence()
	if !s.MythosFor(data, "2") || s.MythosFor(data, "3") || s.MythosFor(data, "5") {
		t.Errorf("Mythos: 2 %v, 3 %v, 5 %v", s.MythosFor(data, "2"), s.MythosFor(data, "3"), s.MythosFor(data, "5"))
	}
	failing = true
	kept, _ := CheckCVP(context.Background(), s, "2")
	if kept.Status != cvp.Granted || kept.FailedAt == nil || kept.Failure != "model catalog: HTTP 503" || !s.MythosFor(data, "2") {
		t.Errorf("a failed check after a grant: %+v", kept)
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, x := range a {
		seen[x]++
	}
	for _, x := range b {
		seen[x]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}
