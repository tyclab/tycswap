//go:build linux

package lifecycle

import (
	"testing"

	"github.com/tyclab/tycswap/internal/cvp"
)

// The Mythos sign-in enrols an account whose Mythos is derived, and refuses
// one whose explicit false overrides its catalog.
func TestMythosSignInTakesADerivedAccount(t *testing.T) {
	s := fableMarkStore(t)
	recordCatalog(t, s, "2", cvp.Granted, offersMythos)
	src := loginAs(t, "b@example.com", "", planCreds("at-m2", "rt-m2", "max"))
	if num, err := AddMythosLogin(s, src, nil); err != nil || num != "2" {
		t.Fatalf("derived account: %q, %v", num, err)
	}
	if login, _ := s.MythosLogin(readSeq(t, s), "2"); !login.Ready {
		t.Fatalf("login %+v not ready", login)
	}
	if err := SetMythos(s, "2", false); err != nil {
		t.Fatal(err)
	}
	if _, ready := s.MythosLoginReady(readSeq(t, s), "2"); ready {
		t.Fatal("an explicit false left the login ready")
	}
}
