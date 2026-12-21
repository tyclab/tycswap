package release

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dist(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func linuxWindowsDist(t *testing.T, tag, flavour string) string {
	files := map[string]string{}
	for _, n := range LinuxWindowsAssets(tag) {
		files[n] = n + flavour
	}
	return dist(t, files)
}

func publisher(c *Client, tag, dir string, publish bool) Publisher {
	return Publisher{API: c, Tag: tag, Notes: "- notes for " + tag, HasNotes: true, Publish: publish, Dist: dir, Log: io.Discard}
}

func sumsLine(name, body string) string { return sum([]byte(body)) + "  " + name + "\n" }

// The release appears with its Linux and Windows builds, their sums and its
// notes all present, holding exactly four assets.
func TestPublishMakesTheReleaseVisible(t *testing.T) {
	f, c := newFakeGitHub(t)
	ctx := context.Background()
	const tag = "v0.24.0"
	if err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(ctx); err != nil {
		t.Fatal(err)
	}
	snap, ok := f.published[tag]
	if !ok {
		t.Fatal("the release was not published")
	}
	wantAssets := append(LinuxWindowsAssets(tag), SumsName)
	if len(snap.Assets) != 4 || strings.Join(snap.Assets, ",") != strings.Join(sortStrings(wantAssets), ",") {
		t.Errorf("visible with %v, want %v", snap.Assets, wantAssets)
	}
	win := "tycswap_v0.24.0_windows_amd64.exe"
	if snap.Body != "- notes for v0.24.0" || len(ParseSums(snap.Sums)) != 3 || !strings.Contains(snap.Sums, sumsLine(win, win+" bytes")) || snap.Latest != "true" {
		t.Errorf("visible with body %q, sums %q, latest %s", snap.Body, snap.Sums, snap.Latest)
	}
}

// A finished or historical published release is left alone by a rerun, even
// one whose builds came out with other bytes or whose assets predate this
// release layout: nothing is uploaded, deleted or edited.
func TestRerunOfAFinishedReleaseChangesNothing(t *testing.T) {
	f, c := newFakeGitHub(t)
	ctx := context.Background()
	const tag = "v0.24.0"
	if err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(ctx); err != nil {
		t.Fatal(err)
	}
	f.release(tag).Body = "edited by hand"
	n := len(f.writes())
	if err := publisher(c, tag, linuxWindowsDist(t, tag, " rebuilt"), true).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if extra := f.writes()[n:]; len(extra) != 0 {
		t.Errorf("a rerun wrote %v", extra)
	}
	if win, _ := f.file(tag, "tycswap_v0.24.0_windows_amd64.exe"); win != "tycswap_v0.24.0_windows_amd64.exe bytes" {
		t.Errorf("windows build replaced: %q", win)
	}
	if f.release(tag).Body != "edited by hand" {
		t.Error("notes overwritten")
	}

	// Historical published release carrying 5 assets and missing SHA256SUMS
	// plus an unfinished upload: still untouched with zero writes.
	const histTag = "v0.23.0"
	hist := f.addRelease(histTag, false, "historical notes")
	for _, n := range LinuxWindowsAssets(histTag) {
		f.attach(hist, n, []byte(n+" old"))
	}
	f.attach(hist, "tycswap_v0.23.0_darwin_arm64", []byte("old darwin"))
	f.attach(hist, "tycswap_v0.23.0_darwin_amd64", []byte("partial"))
	hist.assets[len(hist.assets)-1].State = "starter"
	n = len(f.writes())
	if err := publisher(c, histTag, linuxWindowsDist(t, histTag, " rebuilt"), true).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if extra := f.writes()[n:]; len(extra) != 0 {
		t.Errorf("historical published release wrote %v", extra)
	}
	if len(hist.assets) != 5 || hist.Body != "historical notes" {
		t.Errorf("historical release mutated: assets=%d body=%q", len(hist.assets), hist.Body)
	}
}

// Half a release (one build uploaded, then the job died) is finished by the
// rerun, and an upload GitHub never completed is replaced.
func TestARerunFinishesAHalfRelease(t *testing.T) {
	f, c := newFakeGitHub(t)
	const tag = "v0.24.0"
	rel := f.addRelease(tag, true, PlaceholderNotes)
	f.attach(rel, "tycswap_v0.24.0_linux_amd64", []byte("tycswap_v0.24.0_linux_amd64 bytes"))
	f.attach(rel, "tycswap_v0.24.0_linux_arm64", []byte("partial"))
	rel.assets[1].State = "starter"
	if err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	arm, _ := f.file(tag, "tycswap_v0.24.0_linux_arm64")
	snap := f.published[tag]
	if arm != "tycswap_v0.24.0_linux_arm64 bytes" || len(ParseSums(snap.Sums)) != 3 || snap.Body != "- notes for v0.24.0" {
		t.Errorf("arm64 %q, published %+v", arm, snap)
	}
}

// A hand-pushed tag whose commit names no section stays a draft with the
// placeholder, as before; a person writes the notes and publishes.
func TestAHandTagWithoutNotesStaysADraft(t *testing.T) {
	f, c := newFakeGitHub(t)
	p := publisher(c, "v0.24.0", linuxWindowsDist(t, "v0.24.0", " bytes"), false)
	p.Notes, p.HasNotes = "", false
	if err := p.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := f.release("v0.24.0"); !r.Draft || r.Body != PlaceholderNotes {
		t.Errorf("release %+v", r.Release)
	}
}

func TestPublishRefuses(t *testing.T) {
	const tag = "v0.24.0"
	t.Run("a sums line that disagrees with its build", func(t *testing.T) {
		f, c := newFakeGitHub(t)
		rel := f.addRelease(tag, true, "notes")
		f.attach(rel, "tycswap_v0.24.0_windows_amd64.exe", []byte("replaced"))
		f.attach(rel, SumsName, []byte(sumsLine("tycswap_v0.24.0_windows_amd64.exe", "original")))
		err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(context.Background())
		if err == nil || !strings.Contains(err.Error(), "a published hash never changes") {
			t.Errorf("error %v", err)
		}
	})
	for _, tc := range []struct {
		name string
		sums string
	}{
		{"conflicting duplicate sums bad then good", sumsLine("tycswap_v0.24.0_windows_amd64.exe", "wrong") + sumsLine("tycswap_v0.24.0_windows_amd64.exe", "original")},
		{"conflicting duplicate sums good then bad", sumsLine("tycswap_v0.24.0_windows_amd64.exe", "original") + sumsLine("tycswap_v0.24.0_windows_amd64.exe", "wrong")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFakeGitHub(t)
			rel := f.addRelease(tag, true, "notes")
			f.attach(rel, "tycswap_v0.24.0_windows_amd64.exe", []byte("original"))
			f.attach(rel, SumsName, []byte(tc.sums))
			err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(context.Background())
			if err == nil || !strings.Contains(err.Error(), "a published hash never changes") {
				t.Fatalf("error = %v, want hash mismatch refusal", err)
			}
			if !f.release(tag).Draft {
				t.Error("draft was published despite conflicting SHA256SUMS")
			}
		})
	}
	t.Run("unexpected local file in dist on a new tag makes no API writes", func(t *testing.T) {
		f, c := newFakeGitHub(t)
		d := linuxWindowsDist(t, tag, " bytes")
		if err := os.WriteFile(filepath.Join(d, "extra.bin"), []byte("bad"), 0o600); err != nil {
			t.Fatal(err)
		}
		err := publisher(c, tag, d, true).Run(context.Background())
		if err == nil || !strings.Contains(err.Error(), "unexpected local build") {
			t.Fatalf("error = %v, want unexpected local build error", err)
		}
		if writes := f.writes(); len(writes) != 0 {
			t.Errorf("bad dist made API writes: %v", writes)
		}
		if f.release(tag) != nil {
			t.Error("empty draft was created for bad dist")
		}
	})
	t.Run("same-name asset replaced after syncSums refuses to publish", func(t *testing.T) {
		f, c := newFakeGitHub(t)
		f.onGetRelease = func(rel *fakeRelease) {
			f.onGetRelease = nil
			for i, a := range rel.assets {
				if a.Name == "tycswap_v0.24.0_linux_amd64" {
					rel.assets[i] = &fakeAsset{Asset{ID: f.id(), Name: a.Name, State: "uploaded"}, []byte("tampered")}
				}
			}
		}
		err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(context.Background())
		if err == nil || !strings.Contains(err.Error(), "changed during publication") {
			t.Fatalf("error = %v, want asset-changed refusal", err)
		}
		if !f.release(tag).Draft {
			t.Error("draft was published after asset replacement")
		}
		if _, ok := f.published[tag]; ok {
			t.Error("release was recorded as published")
		}
	})
	t.Run("publishing without a Windows build", func(t *testing.T) {
		f, c := newFakeGitHub(t)
		d := linuxWindowsDist(t, tag, " bytes")
		_ = os.Remove(filepath.Join(d, "tycswap_v0.24.0_windows_amd64.exe"))
		err := publisher(c, tag, d, true).Run(context.Background())
		if err == nil || !strings.Contains(err.Error(), "stays a draft") || !f.release(tag).Draft {
			t.Errorf("error %v", err)
		}
	})
	t.Run("two releases already carry the tag", func(t *testing.T) {
		f, c := newFakeGitHub(t)
		f.addRelease(tag, true, "a")
		f.addRelease(tag, true, "b")
		if err := publisher(c, tag, linuxWindowsDist(t, tag, ""), true).Run(context.Background()); err == nil {
			t.Error("no error")
		}
	})
	draftCases := []struct {
		name  string
		setup func(f *fakeGitHub, rel *fakeRelease)
	}{
		{"a draft carrying an unexpected build for that version", func(f *fakeGitHub, rel *fakeRelease) {
			f.attach(rel, "tycswap_v0.24.0_darwin_arm64", []byte("extra"))
		}},
		{"a draft carrying a wrong-version binary", func(f *fakeGitHub, rel *fakeRelease) {
			f.attach(rel, "tycswap_v0.23.9_linux_amd64", []byte("wrong tag"))
		}},
		{"a draft carrying an unrelated asset", func(f *fakeGitHub, rel *fakeRelease) {
			f.attach(rel, "notes.txt", []byte("unrelated"))
		}},
		{"a draft carrying an unexpected starter asset beside an interrupted expected upload", func(f *fakeGitHub, rel *fakeRelease) {
			f.attach(rel, "tycswap_v0.24.0_linux_arm64", []byte("partial"))
			rel.assets[len(rel.assets)-1].State = "starter"
			f.attach(rel, "tycswap_v0.24.0_darwin_amd64", []byte("partial extra"))
			rel.assets[len(rel.assets)-1].State = "starter"
		}},
	}
	for _, tc := range draftCases {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFakeGitHub(t)
			rel := f.addRelease(tag, true, "notes")
			f.attach(rel, "tycswap_v0.24.0_linux_amd64", []byte("tycswap_v0.24.0_linux_amd64 bytes"))
			wantSums := sumsLine("tycswap_v0.24.0_linux_amd64", "tycswap_v0.24.0_linux_amd64 bytes")
			f.attach(rel, SumsName, []byte(wantSums))
			tc.setup(f, rel)
			n := len(f.writes())
			err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(context.Background())
			if err == nil || !strings.Contains(err.Error(), "unexpected asset") {
				t.Fatalf("error = %v, want unexpected asset error", err)
			}
			if extra := f.writes()[n:]; len(extra) != 0 {
				t.Errorf("refused draft made API writes: %v", extra)
			}
			if !f.release(tag).Draft {
				t.Error("draft was published despite unexpected asset")
			}
			if gotSums, ok := f.file(tag, SumsName); !ok || gotSums != wantSums {
				t.Errorf("SHA256SUMS changed: got %q (%v), want %q", gotSums, ok, wantSums)
			}
		})
	}
}

// Another run created the release between this run's look and its own
// creation: the older one is kept and this run's draft deleted.
func TestTwoRunsCreatingTheReleaseKeepOne(t *testing.T) {
	f, c := newFakeGitHub(t)
	const tag = "v0.24.0"
	f.onCreate = func() {
		f.onCreate = nil
		f.putRelease(1, tag, true, "other run")
	}
	if err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	var mine int
	for _, r := range f.releases {
		if r.TagName == tag {
			mine++
		}
	}
	if mine != 1 || f.published[tag].Body != "- notes for v0.24.0" {
		t.Errorf("%d releases for the tag, published %+v", mine, f.published[tag])
	}
}

// When the list right after the create does not show the other run's draft
// yet, each run keeps its own and the tag ends with two releases: ensure's
// clean-up cannot prevent that alone, so the workflow never runs two
// publishes of one tag at once.
func TestTwoRunsCreatingTheReleaseSplitWhenTheListLags(t *testing.T) {
	f, c := newFakeGitHub(t)
	const tag = "v0.24.0"
	f.onCreate = func() {
		f.onCreate = nil
		f.putRelease(1, tag, true, "other run")
		f.unlisted = map[int64]bool{1: true}
	}
	if err := publisher(c, tag, linuxWindowsDist(t, tag, " bytes"), true).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	var mine int
	for _, r := range f.releases {
		if r.TagName == tag {
			mine++
		}
	}
	if mine != 2 || f.releases[1] == nil || f.published[tag].Body != "- notes for v0.24.0" {
		t.Errorf("%d releases for the tag, the other run's kept %v, published %+v", mine, f.releases[1] != nil, f.published[tag])
	}
}

// A version published after a greater one is not marked latest, so clients
// keep being offered the greater one.
func TestLatestOnlyForTheGreatestVersion(t *testing.T) {
	f, c := newFakeGitHub(t)
	f.addRelease("v0.24.1", false, "newer")
	if err := publisher(c, "v0.24.0", linuxWindowsDist(t, "v0.24.0", " bytes"), true).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.published["v0.24.0"].Latest; got != "false" {
		t.Errorf("make_latest %s", got)
	}
}

func sortStrings(in []string) []string {
	out := append([]string{}, in...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
