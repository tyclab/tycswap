package lifecycle

import (
	"testing"

	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/store"
)

// --force none drops the Mythos selection of the account it takes off
// Mythos on a known catalog answer; an account whose catalog still offers
// Mythos keeps it, and on an unknown answer nothing is deleted (DESIGN A138).
func TestForceNoneDropsASelectionItInvalidates(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		models       []string
		kept         bool
	}{
		{"a catalog without Mythos", cvp.None, noMythos, false},
		{"a catalog with Mythos", cvp.Granted, offersMythos, true},
		{"no catalog answer", "", nil, true},
		{"an unknown catalog answer", cvp.Unknown, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fableMarkStore(t)
			if err := SetForce(s, "2", []string{ForceMythos}); err != nil {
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
			if err := SetForce(s, "2", nil); err != nil {
				t.Fatal(err)
			}
			digest, err := store.SelectedMythosDigest(s.BackupDir())
			if err != nil || (digest != "") != tc.kept {
				t.Fatalf("selection after --force none: %q, %v; want kept %v", digest, err, tc.kept)
			}
		})
	}
}
