//go:build linux

package reporting

import (
	"os"
	"testing"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/settings"
)

// A linked Mythos session on the default login turns the share off: moving
// the shared login would also move the sessions beside it.
func TestLinkedMythosSessionTurnsTheShareOff(t *testing.T) {
	if os.Getppid() <= 1 {
		t.Skip("no live process left to stand for a session")
	}
	s, now := shareRoster.store(t)
	link, err := CreateSessionLink(s.BackupDir(), s.DefaultProfileDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BindSessionLink(s.BackupDir(), "s-linked", link, "opus", "", SessionBindOptions{}, now); err != nil {
		t.Fatal(err)
	}
	if err := UpdateSessionLink(s.BackupDir(), "s-linked", link, now, func(l *SessionLink) error { l.Family = "mythos"; return nil }); err != nil {
		t.Fatal(err)
	}
	liveSessionAs(t, s.DefaultProfileDir(), os.Getppid(), "s-linked")
	r := DefaultSessionPolicyResult(s, settings.Default(), now)
	if got := r.ReservedRank("2"); r.ShareApplies() || got != autoswitch.RankReserved {
		t.Fatalf("share applies %v, the account over its share ranks %d; want the reservation's %d", r.ShareApplies(), got, autoswitch.RankReserved)
	}
}
