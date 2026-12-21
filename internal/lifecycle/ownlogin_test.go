//go:build linux

package lifecycle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/store"
)

func TestOwnLoginWithoutMythos(t *testing.T) {
	t.Run("An account that does not run Mythos", func(t *testing.T) {
		s := fableMarkStore(t)
		data := readSeq(t, s)
		if err := DecideSignIn(s, data, LineageMythos, "2", false); err != nil {
			t.Fatalf("DecideSignIn refused non-Mythos OAuth account: %v", err)
		}
		num, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-own2", "rt-own2", "max")), ip(2))
		if err != nil || num != "2" {
			t.Fatalf("AddMythosLogin = (%q, %v), want (\"2\", nil)", num, err)
		}
		data = readSeq(t, s)
		dir, ok := s.OwnLoginSignedIn(data, "2")
		if !ok || dir != store.MythosLoginDir(s.BackupDir(), "b@example.com", "") {
			t.Fatalf("OwnLoginSignedIn(2) = (%q, %v), want signed in", dir, ok)
		}
		if _, ready := s.MythosLoginReady(data, "2"); ready {
			t.Fatal("non-Mythos own login was marked ready as a Mythos login")
		}
	})

	t.Run("An account whose model list offers neither model", func(t *testing.T) {
		s := fableMarkStore(t)
		recordCatalog(t, s, "2", cvp.None, []string{"claude-opus-5-5"})
		want := "Account-2's model list offers neither Fable nor Mythos: no session starts on its own login."
		wantValidation(t, "DecideSignIn neither", DecideSignIn(s, readSeq(t, s), LineageMythos, "2", false), want)
		if s.IsStartAccount(readSeq(t, s), "2") {
			t.Fatal("an account that offers neither model is a start account")
		}
		// A force to Mythos makes its own login its Mythos login, as before.
		setRecordKey(t, s, "2", store.MythosMarkKey, true)
		if err := DecideSignIn(s, readSeq(t, s), LineageMythos, "2", false); err != nil {
			t.Fatalf("forced Mythos account refused: %v", err)
		}
	})

	t.Run("An API-key account", func(t *testing.T) {
		s := fableMarkStore(t)
		err := DecideSignIn(s, readSeq(t, s), LineageMythos, "4", false)
		wantValidation(t, "DecideSignIn API-key", err, "Account d@example.com is not stored yet: add it first with tycswap add --login.")
		_, err = AddMythosLogin(s, loginAs(t, "d@example.com", "", planCreds("at-k4", "rt-k4", "max")), ip(4))
		wantValidation(t, "AddMythosLogin API-key", err, "Account d@example.com is not stored yet: add it first with tycswap add --login.")
		credPath := filepath.Join(store.MythosLoginDir(s.BackupDir(), "d@example.com", ""), ccfile.CredentialsFileName)
		if _, statErr := os.Stat(credPath); !os.IsNotExist(statErr) {
			t.Fatalf("refused API-key sign-in left credential file: %v", statErr)
		}
	})

	t.Run("Disabled account that does not run Mythos", func(t *testing.T) {
		s := fableMarkStore(t)
		recordCatalog(t, s, "2", cvp.None, noMythos)
		setRecordKey(t, s, "2", "disabled", true)
		if err := DecideSignIn(s, readSeq(t, s), LineageMythos, "2", false); err != nil {
			t.Fatalf("DecideSignIn refused the own login of a disabled account: %v", err)
		}
		if num, err := AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-own2", "rt-own2", "max")), ip(2)); err != nil || num != "2" {
			t.Fatalf("AddMythosLogin = (%q, %v), want (\"2\", nil)", num, err)
		}
		if _, err := os.Stat(filepath.Join(store.MythosLoginDir(s.BackupDir(), "b@example.com", ""), ccfile.CredentialsFileName)); err != nil {
			t.Fatalf("the sign-in was not stored: %v", err)
		}
		if selected, err := store.SelectedMythosDigest(s.BackupDir()); err != nil || selected != "" {
			t.Errorf("Mythos login in use %q, %v, want none", selected, err)
		}
		if _, ready := s.MythosLoginReady(readSeq(t, s), "2"); ready || s.CanTakeStart(readSeq(t, s), "2") {
			t.Error("the own login of the disabled account is offered or takes a start")
		}
		setRecordKey(t, s, "2", "disabled", false)
		if _, ready := s.MythosLoginReady(readSeq(t, s), "2"); ready || !s.CanTakeStart(readSeq(t, s), "2") {
			t.Error("once enabled, the own login takes a start and is no Mythos login")
		}
	})

	t.Run("Disabled account whose model list offers neither model", func(t *testing.T) {
		s := fableMarkStore(t)
		recordCatalog(t, s, "2", cvp.None, []string{"claude-opus-5-5"})
		setRecordKey(t, s, "2", "disabled", true)
		wantValidation(t, "DecideSignIn", DecideSignIn(s, readSeq(t, s), LineageMythos, "2", false),
			"Account-2's model list offers neither Fable nor Mythos: no session starts on its own login.")
	})
}
