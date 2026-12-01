package lifecycle

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/switching"
)

// --force none drops the Mythos selection of the account it takes off
// Mythos on a known catalog answer; an account whose catalog still offers
// Mythos keeps it, and on an unknown answer nothing is deleted (DESIGN A138).
func TestForceNoneDropsASelectionItInvalidates(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		models       []string
		kept         bool
		selection    string
	}{
		{"a catalog without Mythos", cvp.None, noMythos, false, MythosSelectionDropped},
		{"a catalog with Mythos", cvp.Granted, offersMythos, true, ""},
		{"no catalog answer", "", nil, true, MythosSelectionUnverifiable},
		{"an unknown catalog answer", cvp.Unknown, nil, true, MythosSelectionUnverifiable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fableMarkStore(t)
			if _, err := SetForce(s, "2", []string{ForceMythos}); err != nil {
				t.Fatal(err)
			}
			if _, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-m2", "rt-m2", "max")), ip(2)); err != nil {
				t.Fatal(err)
			}
			if err := store.SelectMythosLogin(s.BackupDir(), store.MythosLoginDir(s.BackupDir(), "b@example.com", "")); err != nil {
				t.Fatal(err)
			}
			if tc.status != "" {
				recordCatalog(t, s, "2", tc.status, tc.models)
			}
			result, err := SetForce(s, "2", nil)
			if err != nil {
				t.Fatal(err)
			}
			if want := (ForceResult{Number: "2", Removed: []string{ForceMythos}, MythosSelection: tc.selection}); !reflect.DeepEqual(result, want) {
				t.Fatalf("--force none: %+v, want %+v", result, want)
			}
			digest, err := store.SelectedMythosDigest(s.BackupDir())
			if err != nil || (digest != "") != tc.kept {
				t.Fatalf("selection after --force none: %q, %v; want kept %v", digest, err, tc.kept)
			}
		})
	}
}

// --force names the whole forced set and says what it did (DESIGN A138):
// forcing Mythos on the Fable store's account, whose Fable an earlier
// version forced, removes that force, says so, and says that the Fable store
// lost its login and is parked; naming both keeps both and changes nothing.
func TestForceSaysWhatItDid(t *testing.T) {
	s := fableMarkStore(t)
	setRecordKey(t, s, "5", store.FableMarkKey, true)
	if _, err := AddFableLogin(s, loginAs(t, "e@example.com", "", planCreds("at-f5", "rt-f5", "")), ip(5)); err != nil {
		t.Fatal(err)
	}
	f, err := s.ForFable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := switching.SwitchFable(f, "5", switching.FableSwitchOptions{}); err != nil {
		t.Fatal(err)
	}
	result, err := SetForce(s, "5", []string{ForceMythos, ForceFable})
	if want := (ForceResult{Number: "5", Forced: []string{ForceMythos, ForceFable}}); err != nil || !reflect.DeepEqual(result, want) {
		t.Fatalf("--force mythos,fable: %+v, %v; want %+v", result, err, want)
	}
	if !f.FableStore().On {
		t.Fatal("keeping the Fable force took the Fable store off Account-5")
	}
	result, err = SetForce(s, "5", []string{ForceMythos})
	if want := (ForceResult{Number: "5", Forced: []string{ForceMythos}, Removed: []string{ForceFable}, FableStore: FableStoreEmptied}); err != nil || !reflect.DeepEqual(result, want) {
		t.Fatalf("--force mythos: %+v, %v; want %+v", result, err, want)
	}
	parked, err := store.FableAllocationParked(s.BackupDir())
	if _, statErr := os.Stat(filepath.Join(paths.FableStoreDir(s.BackupDir()), ".credentials.json")); err != nil || !parked || !os.IsNotExist(statErr) {
		t.Fatalf("after --force mythos: parked %v (%v), store credential %v", parked, err, statErr)
	}
	if got := store.ForceCommand(readSeq(t, s), "5", store.ForceFable); got != "tycswap models 5 --force mythos,fable" {
		t.Fatalf("the hint to force Fable back: %q", got)
	}
}
