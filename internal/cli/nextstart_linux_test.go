//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/store"
)

// A queued next start outlives a launch that fails, whose session link is
// removed, and an unlaunched child leaves no start hold; one queued anew while
// a start runs is no longer the request that start read: the start runs
// without it and leaves it queued.
func TestNextStartOutlivesAFailedLaunchAndARequeue(t *testing.T) {
	mythosStart := func(t *testing.T, spent float64) *ruleStart {
		r := ruleFixture(t, fableTickFixture{usage: map[string][3]float64{"2": {spent, spent, spent}}})
		r.sign(t, "2")
		r.list(t, "2", listBoth)
		return r
	}
	for name, spent := range map[string]float64{"a login with room": 10, "every login at its limit": 100} {
		t.Run("failed launch, "+name, func(t *testing.T) {
			r := mythosStart(t, spent)
			expectStartCode(t, 0, "--next", "mythos")
			queued, err := store.ReadNextStart(r.sw.BackupDir())
			if err != nil || queued.Model != mythosFamily {
				t.Fatalf("queued %+v, %v", queued, err)
			}
			startExec = func(_ string, args, env []string) (int, error) {
				r.rec.args, r.rec.env = args, env
				return 127, os.ErrNotExist
			}
			if msg := expectStartCode(t, 127); !strings.HasSuffix(msg, "tycswap start: Could not launch command: "+os.ErrNotExist.Error()+"\n") {
				t.Fatalf("notice %q", msg)
			}
			if got, err := store.ReadNextStart(r.sw.BackupDir()); err != nil || got != queued {
				t.Fatalf("next start after a failed launch = %+v, %v; want %+v", got, err, queued)
			}
			noStartVars(t, r.rec.env)
			if holds := holdsIn(t, r.sw.StatePath()); len(holds) != 0 {
				t.Fatalf("an unlaunched child left a start hold: %v", holds)
			}
			if link := envValue(r.rec.env, secureStorageEnv); link == "" || !slices.Equal(r.rec.args, []string{"/verified/claude", "--model", fixtureMythosModel}) {
				t.Fatalf("the failed launch was no Mythos start: %q on %q", r.rec.args, link)
			} else if _, err := os.Lstat(link); !os.IsNotExist(err) || linkCount(t) != 0 {
				t.Fatalf("the failed launch left its session link %s: %v", link, err)
			}
		})
	}
	t.Run("queued anew during the start", func(t *testing.T) {
		// Account-2 is at its limit and allocated to Opus alone: the Mythos
		// session that stays on its own login asks.
		r := mythosStart(t, 100)
		setRecord(t, r.sw, "2", store.ModelsKey, []string{"opus"})
		expectStartCode(t, 0, "--next", "mythos")
		original, err := store.ReadNextStart(r.sw.BackupDir())
		if err != nil {
			t.Fatal(err)
		}
		var requeued store.NextStartRequest
		r.answer(true, nil, func() {
			expectStartCode(t, 0, "--next", "mythos")
			if requeued, err = store.ReadNextStart(r.sw.BackupDir()); err != nil || requeued.ID == original.ID {
				t.Fatalf("the request was not queued anew: %+v, %v", requeued, err)
			}
		})
		expectStartCode(t, 23)
		if got, err := store.ReadNextStart(r.sw.BackupDir()); err != nil || got != requeued {
			t.Fatalf("next start = %+v, %v; want the new request %+v", got, err, requeued)
		}
		if r.rec.execs != 1 || !slices.Equal(r.rec.args, []string{"/verified/claude"}) || len(r.asks) != 1 {
			t.Fatalf("%d launches with %q after %d questions; want one plain start", r.rec.execs, r.rec.args, len(r.asks))
		}
		// Only the launched child's link remains, and no hold.
		noStartVars(t, r.rec.env)
		var links []string
		entries, err := os.ReadDir(filepath.Join(r.sw.BackupDir(), "links"))
		for _, entry := range entries {
			links = append(links, filepath.Join(r.sw.BackupDir(), "links", entry.Name()))
		}
		if holds := holdsIn(t, r.sw.StatePath()); err != nil || !slices.Equal(links, []string{envValue(r.rec.env, secureStorageEnv)}) || len(holds) != 0 {
			t.Fatalf("links %q (%v), holds %v; want only the child's link %q", links, err, holds, envValue(r.rec.env, secureStorageEnv))
		}
	})
}
