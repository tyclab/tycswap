//go:build linux

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/store"
)

// A queued next start outlives a launch that fails, and an unlaunched child
// leaves no start hold; one queued anew while a start runs is no longer the
// request that start read: the start runs without it and leaves it queued.
func TestNextStartOutlivesAFailedLaunchAndARequeue(t *testing.T) {
	for _, tc := range []struct {
		name    string
		fixture func(t *testing.T) (*core.Switcher, *startRecord)
	}{
		{"a login with room", func(t *testing.T) (*core.Switcher, *startRecord) {
			sw, child, _ := menuStartFixture(t)
			return sw, child
		}},
		{"every login at its limit", func(t *testing.T) (*core.Switcher, *startRecord) {
			sw, child, _ := noMythosRoom(t)
			return sw, child
		}},
	} {
		t.Run("failed launch, "+tc.name, func(t *testing.T) {
			sw, child := tc.fixture(t)
			expectStartCode(t, 0, "--next", "mythos")
			queued, err := store.ReadNextStart(sw.BackupDir())
			if err != nil || queued.Model != mythosFamily {
				t.Fatalf("queued %+v, %v", queued, err)
			}
			startExec = func(_ string, args, env []string) (int, error) {
				child.args, child.env = args, env
				return 127, os.ErrNotExist
			}
			if msg := expectStartCode(t, 127); !strings.HasSuffix(msg, "tycswap start: Could not launch command: "+os.ErrNotExist.Error()+"\n") {
				t.Fatalf("notice %q", msg)
			}
			if got, err := store.ReadNextStart(sw.BackupDir()); err != nil || got != queued {
				t.Fatalf("next start after a failed launch = %+v, %v; want %+v", got, err, queued)
			}
			if holds := holdsIn(t, sw.StatePath()); len(holds) != 0 {
				t.Fatalf("an unlaunched child left a start hold: %v", holds)
			}
			if link := envValue(child.env, secureStorageEnv); link == "" || !slices.Equal(child.args[1:], []string{"--model", fixtureMythosModel}) {
				t.Fatalf("the failed launch was no Mythos start: %q on %q", child.args, link)
			} else if _, err := os.Lstat(link); !os.IsNotExist(err) {
				t.Fatalf("the failed launch left its session link %s: %v", link, err)
			}
		})
	}
	t.Run("queued anew during the start", func(t *testing.T) {
		sw, child, set := noMythosRoom(t)
		set("2", store.ModelsKey, []string{"opus"})
		set("3", store.ModelsKey, []string{"opus"})
		expectStartCode(t, 0, "--next", "mythos")
		original, err := store.ReadNextStart(sw.BackupDir())
		if err != nil {
			t.Fatal(err)
		}
		var requeued store.NextStartRequest
		saved := askPlacement
		t.Cleanup(func() { askPlacement = saved })
		askPlacement = func(ioStreams, string, string, bool) (bool, error) {
			expectStartCode(t, 0, "--next", "mythos")
			if requeued, err = store.ReadNextStart(sw.BackupDir()); err != nil || requeued.ID == original.ID {
				t.Fatalf("the request was not queued anew: %+v, %v", requeued, err)
			}
			return true, nil
		}
		expectStartCode(t, 23)
		if got, err := store.ReadNextStart(sw.BackupDir()); err != nil || got != requeued {
			t.Fatalf("next start = %+v, %v; want the new request %+v", got, err, requeued)
		}
		if child.execs != 1 || !slices.Equal(child.args, []string{"/verified/claude"}) {
			t.Fatalf("%d launches with %q; want one plain start", child.execs, child.args)
		}
		// Only the launched child's link and hold remain.
		hold, links := envValue(child.env, startHoldEnv), []string{}
		entries, err := os.ReadDir(filepath.Join(sw.BackupDir(), "links"))
		for _, entry := range entries {
			links = append(links, filepath.Join(sw.BackupDir(), "links", entry.Name()))
		}
		holds := holdsIn(t, sw.StatePath())
		if err != nil || !slices.Equal(links, []string{envValue(child.env, secureStorageEnv)}) || len(holds) != len(slices.DeleteFunc([]string{hold}, func(h string) bool { return h == "" })) || hold != "" && holds[hold] == nil {
			t.Fatalf("links %q (%v), holds %v; want only the child's link %q and hold %q", links, err, holds, envValue(child.env, secureStorageEnv), hold)
		}
	})
}
