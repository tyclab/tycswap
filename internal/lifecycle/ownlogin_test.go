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
		setRecordKey(t, s, "2", "disabled", true)
		err := DecideSignIn(s, readSeq(t, s), LineageMythos, "2", false)
		wantValidation(t, "DecideSignIn disabled", err, "Account-2 is disabled. Enable it with tycswap enable 2.")
		_, err = AddMythosLogin(s, loginAs(t, "b@example.com", "", planCreds("at-own2", "rt-own2", "max")), ip(2))
		wantValidation(t, "AddMythosLogin disabled", err, "Account-2 is disabled. Enable it with tycswap enable 2.")
		if _, ok := s.OwnLoginSignedIn(readSeq(t, s), "2"); ok {
			t.Fatal("disabled account stored an own login")
		}
	})
}
