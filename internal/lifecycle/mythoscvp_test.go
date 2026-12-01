// Tests for Mythos from the model catalog (DESIGN A136): an explicit mark
// decides, without one an account runs Mythos when its last known catalog
// lists a Mythos model, and every reader takes that answer.
package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/store"
)

var (
	offersMythos = []string{"claude-opus-5-5", "claude-mythos-5-2", "claude-fable-5-2"}
	noMythos     = []string{"claude-opus-5-5", "claude-fable-5-2"}
)

func recordCatalog(t *testing.T, s *store.Store, num, status string, models []string) {
	t.Helper()
	key := store.CVPKey(readSeq(t, s), num)
	if key == "" {
		t.Fatalf("no identity for Account-%s", num)
	}
	r := cvp.Result{Status: status, Models: models, CheckedAt: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}
	if status == cvp.Granted {
		r.Tier = "Defense Access"
	}
	if status == cvp.Unknown {
		r.Reason = "model catalog: HTTP 503"
	}
	if _, err := cvp.Record(s.BackupDir(), key, r); err != nil {
		t.Fatal(err)
	}
}

func TestMythosEntitlementFromTheCatalog(t *testing.T) {
	derived := store.MythosAnswer{Allowed: true, Known: true, By: store.MythosByCatalog}
	known := store.MythosAnswer{Known: true}
	forced := store.MythosAnswer{Allowed: true, Known: true, By: store.MythosByForced}
	for _, tc := range []struct {
		name, num, status string
		models            []string
		mythos            any
		want              store.MythosAnswer
	}{
		{"no catalog", "1", "", nil, nil, store.MythosAnswer{}},
		{"a catalog with Mythos and a grant", "1", cvp.Granted, offersMythos, nil, derived},
		{"a catalog with Mythos, no badge", "2", cvp.None, offersMythos, nil, derived},
		{"a grant without a Mythos model", "1", cvp.Granted, noMythos, nil, known},
		{"no grant, no Mythos model", "2", cvp.None, noMythos, nil, known},
		{"an unknown catalog", "2", cvp.Unknown, nil, nil, store.MythosAnswer{}},
		{"an API key with a Mythos catalog", "4", cvp.Granted, offersMythos, nil, store.MythosAnswer{}},
		{"forced without a catalog", "2", "", nil, true, forced},
		{"forced without a Mythos model", "3", cvp.None, noMythos, true, forced},
		{"forced with a Mythos catalog", "1", cvp.Granted, offersMythos, true, derived},
		{"an earlier version's false with a Mythos catalog", "1", cvp.Granted, offersMythos, false, derived},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fableMarkStore(t)
			if tc.status != "" {
				recordCatalog(t, s, tc.num, tc.status, tc.models)
			}
			if tc.mythos != nil {
				setRecordKey(t, s, tc.num, store.MythosMarkKey, tc.mythos)
			}
			data := readSeq(t, s)
			if got := s.MythosEntitlement(data, tc.num); got != tc.want {
				t.Fatalf("MythosEntitlement(%s) = %+v, want %+v", tc.num, got, tc.want)
			}
			if s.MythosFor(data, tc.num) != tc.want.Allowed || s.MythosCapable(tc.num) != tc.want.Allowed {
				t.Fatalf("MythosFor/MythosCapable disagree with %+v", tc.want)
			}
			login, err := s.MythosLogin(data, tc.num)
			if err != nil || (login.Dir != "") != tc.want.Allowed || login.SignedIn || login.Ready {
				t.Fatalf("MythosLogin = %+v, %v: a Mythos account without its login needs a sign-in", login, err)
			}
			if _, ready := s.MythosLoginReady(data, tc.num); ready {
				t.Fatal("ready without a Mythos login")
			}
		})
	}
}

// The answer is kept by identity: it follows the account to another slot
// and does not stay in the slot for another identity, which reads its own.
func TestCatalogAnswerFollowsIdentity(t *testing.T) {
	s := fableMarkStore(t)
	recordCatalog(t, s, "2", cvp.Granted, offersMythos)
	recordCatalog(t, s, "3", cvp.None, noMythos)
	if _, _, _, err := MoveAccount(s, "2", "7"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := MoveAccount(s, "3", "2"); err != nil {
		t.Fatal(err)
	}
	data := readSeq(t, s)
	if !s.MythosFor(data, "7") || s.MythosFor(data, "2") {
		t.Fatalf("after the moves: 7 %v, 2 %v", s.MythosFor(data, "7"), s.MythosFor(data, "2"))
	}
	if r, ok := s.CVPResult(data, "7"); !ok || r.Tier != "Defense Access" {
		t.Fatalf("result after the move: %+v %v", r, ok)
	}
	if r, ok := s.CVPResult(data, "2"); !ok || r.Status != cvp.None || r.OffersMythos() {
		t.Fatalf("slot 2 now holds Account-3's identity and reads %+v %v", r, ok)
	}
}

// selectDerivedMythosLogin gives Account-2, whose catalog offers Mythos, a
// signed-in Mythos login and selects it.
func selectDerivedMythosLogin(t *testing.T, s *store.Store) string {
	t.Helper()
	recordCatalog(t, s, "2", cvp.Granted, offersMythos)
	login, err := s.MythosLogin(readSeq(t, s), "2")
	if err != nil || login.Dir == "" {
		t.Fatalf("Mythos login %+v, %v", login, err)
	}
	if err := os.MkdirAll(login.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(login.Dir, ccfile.CredentialsFileName), []byte(planCreds("at-m2", "rt-m2", "max")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SelectMythosLogin(s.BackupDir(), login.Dir); err != nil {
		t.Fatal(err)
	}
	return filepath.Base(login.Dir)
}

// The Mythos selection goes only when a known catalog says the account does
// not serve Mythos, or it is disabled: without an answer it stays.
func TestMythosSelectionNeedsEvidenceToGo(t *testing.T) {
	for _, tc := range []struct {
		name          string
		stays, refuse bool
		then          func(*testing.T, *store.Store)
	}{
		{"the catalog still offers Mythos", true, false, func(*testing.T, *store.Store) {}},
		{"cvp.json removed", true, true, func(t *testing.T, s *store.Store) {
			if err := os.Remove(cvp.Path(s.BackupDir())); err != nil {
				t.Fatal(err)
			}
		}},
		{"cvp.json of a newer schema", true, true, func(t *testing.T, s *store.Store) {
			if err := os.WriteFile(cvp.Path(s.BackupDir()), []byte(`{"schemaVersion": 2, "accounts": {}}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"a known catalog without Mythos", false, false, func(t *testing.T, s *store.Store) {
			key := store.CVPKey(readSeq(t, s), "2")
			if _, err := cvp.Record(s.BackupDir(), key, cvp.Result{Status: cvp.None, Models: noMythos, CheckedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}); err != nil {
				t.Fatal(err)
			}
		}},
		{"a false under the force's key is ignored", true, false, func(t *testing.T, s *store.Store) { setRecordKey(t, s, "2", store.MythosMarkKey, false) }},
		{"disabled", false, false, func(t *testing.T, s *store.Store) { setRecordKey(t, s, "2", "disabled", true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fableMarkStore(t)
			digest := selectDerivedMythosLogin(t, s)
			tc.then(t, s)
			err := s.ClearInvalidMythosSelection(readSeq(t, s))
			got, _ := store.SelectedMythosDigest(s.BackupDir())
			if stays := got == digest; stays != tc.stays {
				t.Fatalf("selection %q (stays %v, want %v), %v", got, stays, tc.stays, err)
			}
			if refused := err != nil && strings.Contains(err.Error(), "model catalog is not known"); refused != tc.refuse || err != nil && !refused {
				t.Fatalf("error %v, want a refusal %v", err, tc.refuse)
			}
		})
	}
}

// remove drops the removed account's answer and keeps the others'.
func TestRemoveDropsTheCatalogAnswer(t *testing.T) {
	s := fableMarkStore(t)
	recordCatalog(t, s, "2", cvp.Granted, offersMythos)
	recordCatalog(t, s, "3", cvp.None, noMythos)
	data := readSeq(t, s)
	removed, kept := store.CVPKey(data, "2"), store.CVPKey(data, "3")
	if err := RemoveAccount(s, "2", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := cvp.Lookup(s.BackupDir(), removed); ok {
		t.Fatal("the removed account's answer stayed")
	}
	if _, ok := cvp.Lookup(s.BackupDir(), kept); !ok {
		t.Fatal("another account's answer went")
	}
}

// Fable in one order (DESIGN A138): a known catalog decides, without one, or
// with an unknown answer, the plan rule as before; a force wins over both.
func TestFableEntitlementFromTheCatalog(t *testing.T) {
	for _, tc := range []struct {
		name, num, status string
		models            []string
		mark              any
		want              store.FableAnswer
	}{
		{"an unknown plan, a catalog with Fable", "5", cvp.None, noMythos, nil, store.FableAnswer{Capable: true, By: store.FableByCatalog}},
		{"a max plan, a catalog without Fable", "1", cvp.Granted, []string{"claude-opus-5-5"}, nil, store.FableAnswer{By: store.FableByCatalog, Plan: "max"}},
		{"a max plan, an unknown answer", "1", cvp.Unknown, nil, nil, store.FableAnswer{Capable: true, By: store.FableByPlan, Plan: "max"}},
		{"an earlier version's false over a catalog with Fable", "1", cvp.None, noMythos, false, store.FableAnswer{Capable: true, By: store.FableByCatalog, Plan: "max"}},
		{"forced over a catalog without Fable", "5", cvp.None, []string{"claude-opus-5-5"}, true, store.FableAnswer{Capable: true, By: store.FableByForced}},
		{"a pro plan forced over a catalog without Fable", "3", cvp.None, []string{"claude-opus-5-5"}, true, store.FableAnswer{Capable: true, By: store.FableByForced, Plan: "pro"}},
		{"forced over a catalog with Fable", "1", cvp.None, noMythos, true, store.FableAnswer{Capable: true, By: store.FableByCatalog, Plan: "max"}},
		{"an API key with a catalog", "4", cvp.None, noMythos, nil, store.FableAnswer{By: store.FableAPIKey}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fableMarkStore(t)
			recordCatalog(t, s, tc.num, tc.status, tc.models)
			if tc.mark != nil {
				setRecordKey(t, s, tc.num, store.FableMarkKey, tc.mark)
			}
			data := readSeq(t, s)
			if got := s.FableEntitlement(data, tc.num); got != tc.want {
				t.Fatalf("FableEntitlement(%s) = %+v, want %+v", tc.num, got, tc.want)
			}
			if s.FableCapable(tc.num) != tc.want.Capable {
				t.Fatal("FableCapable disagrees")
			}
			got, ok := s.FableFromCatalog(data, tc.num)
			fromCatalog := tc.want.By == store.FableByCatalog || tc.want.By == store.FableByForced
			if ok != fromCatalog || ok && (got.Capable != tc.want.Capable || got.By != tc.want.By) {
				t.Fatalf("FableFromCatalog = %+v, %v", got, ok)
			}
		})
	}
	s := fableMarkStore(t)
	recordCatalog(t, s, "2", cvp.None, []string{"claude-opus-5-5"})
	err := FablePlanRefusal(s, readSeq(t, s), "2")
	if err == nil || !strings.Contains(err.Error(), "model catalog offers no Fable model") || !strings.Contains(err.Error(), "tycswap models 2 --force fable") {
		t.Fatalf("refusal %v", err)
	}
}
