//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/store"
)

// A Mythos login selected for an account whose catalog offers Mythos stays
// selected through a tick that finds no answer: cvp.json removed is no
// evidence the account stopped serving Mythos (DESIGN A136).
func TestCatalogMythosSelectionSurvivesATickWithoutAnswers(t *testing.T) {
	sw, from, _ := mythosTickFixture(t, 30, 30, false)
	root := sw.BackupDir()
	// No force: only the catalog says Account-2 runs Mythos.
	setRecord(t, sw, "2", store.MythosMarkKey, false)
	data, err := sw.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	answer := cvp.Result{Status: cvp.Granted, Tier: "Defense Access", Models: mythosCatalog.Models, CheckedAt: time.Now().UTC()}
	if _, err := cvp.Record(root, store.CVPKey(data, "2"), answer); err != nil {
		t.Fatal(err)
	}
	if !sw.Store.MythosFor(data, "2") {
		t.Fatal("fixture: Account-2's catalog does not make it run Mythos")
	}
	if err := store.SeedMythosSelection(root, from); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cvp.Path(root)); err != nil {
		t.Fatal(err)
	}
	runCodex(t, "", "auto", "--once")
	if got, err := store.SelectedMythosDigest(root); err != nil || got != filepath.Base(from) {
		t.Fatalf("the tick dropped the selection: %q, %v", got, err)
	}
}
