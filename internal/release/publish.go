package release

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/semver"
)

// SumsName is the checksum file every published release carries; tycswap
// upgrade verifies a downloaded build against its line there.
const SumsName = "SHA256SUMS"

// PlaceholderNotes is a draft's body while no CHANGELOG section names its
// version: a tag pushed by hand, as before.
const PlaceholderNotes = "Release notes to follow; see CHANGELOG.md."

// binaryPrefix starts the name of every build of tag.
func binaryPrefix(tag string) string { return "tycswap_" + tag + "_" }

// LinuxWindowsAssets are the builds a release carries.
func LinuxWindowsAssets(tag string) []string {
	p := binaryPrefix(tag)
	return []string{p + "linux_amd64", p + "linux_arm64", p + "windows_amd64.exe"}
}

func expectedBuildSet(tag string) map[string]bool {
	out := make(map[string]bool, 3)
	for _, name := range LinuxWindowsAssets(tag) {
		out[name] = true
	}
	return out
}

func allowedDraftAssetSet(tag string) map[string]bool {
	out := expectedBuildSet(tag)
	out[SumsName] = true
	return out
}

// Publisher adds a directory of builds to tag's release and keeps its
// SHA256SUMS equal to the release's builds. It never replaces a build, and
// changes the notes of a draft only; Publish makes the draft visible once
// the Linux and Windows builds and their sums are there.
type Publisher struct {
	API      *Client
	Tag      string
	Notes    string
	HasNotes bool
	Publish  bool
	Dist     string
	Log      io.Writer
}

func (p Publisher) logf(format string, args ...any) {
	fmt.Fprintf(p.Log, format+"\n", args...)
}

// Run is idempotent: an already-published release is left untouched, a draft
// carrying unexpected assets is refused before any write, and a valid draft is
// completed and published once all expected builds and SHA256SUMS are attached.
func (p Publisher) Run(ctx context.Context) error {
	mine, err := p.releases(ctx)
	if err != nil {
		return err
	}
	if len(mine) > 1 {
		return fmt.Errorf("%d releases carry tag %s; delete all but one", len(mine), p.Tag)
	}
	if len(mine) == 1 && !mine[0].Draft {
		p.logf("release %s is already published; leaving it untouched", p.Tag)
		return nil
	}
	local, err := p.localBuilds()
	if err != nil {
		return err
	}
	var rel Release
	if len(mine) == 1 {
		rel = mine[0]
	} else {
		rel, err = p.createDraft(ctx)
		if err != nil {
			return err
		}
		if !rel.Draft {
			p.logf("release %s is already published; leaving it untouched", p.Tag)
			return nil
		}
	}
	assets, err := p.API.Assets(ctx, rel.ID)
	if err != nil {
		return err
	}
	allowed := allowedDraftAssetSet(p.Tag)
	for _, a := range assets {
		if !allowed[a.Name] {
			return fmt.Errorf("draft release %s carries unexpected asset %s; it stays a draft", p.Tag, a.Name)
		}
	}
	have := map[string]bool{}
	for _, a := range assets {
		if a.State != "uploaded" {
			p.logf("removing the unfinished upload %s", a.Name)
			if err := p.API.DeleteAsset(ctx, a.ID); err != nil && !isStatus(err, 404) {
				return err
			}
			continue
		}
		have[a.Name] = true
	}
	known := map[int64]string{}
	for _, name := range sortedKeys(local) {
		if have[name] {
			p.logf("%s is already attached; it stays as it is", name)
			continue
		}
		data, err := os.ReadFile(local[name])
		if err != nil {
			return err
		}
		switch uploaded, err := p.API.UploadAsset(ctx, rel, name, data); {
		case errors.Is(err, errAssetExists):
			p.logf("%s was attached by another run meanwhile", name)
		case err != nil:
			return err
		default:
			if uploaded.ID != 0 {
				known[uploaded.ID] = sum(data)
			}
			p.logf("attached %s", name)
		}
	}
	sums, buildIDs, err := p.syncSums(ctx, rel, known)
	if err != nil {
		return err
	}
	return p.finish(ctx, rel, sums, buildIDs)
}

// createDraft creates tag's draft release and deduplicates against a concurrent
// creator when the listing after create already shows the older draft.
func (p Publisher) createDraft(ctx context.Context) (Release, error) {
	body := PlaceholderNotes
	if p.HasNotes {
		body = p.Notes
	}
	created, err := p.API.CreateDraft(ctx, p.Tag, "tycswap "+p.Tag, body)
	if err != nil {
		return Release{}, err
	}
	p.logf("created the draft release %s", p.Tag)
	mine, err := p.releases(ctx)
	if err != nil || len(mine) == 0 {
		return created, err
	}
	if mine[0].ID != created.ID {
		p.logf("another run created release %s first; deleting this run's draft", p.Tag)
		return mine[0], p.API.DeleteRelease(ctx, created.ID)
	}
	return mine[0], nil
}

func (p Publisher) releases(ctx context.Context) ([]Release, error) {
	all, err := p.API.Releases(ctx)
	var mine []Release
	for _, r := range all {
		if r.TagName == p.Tag {
			mine = append(mine, r)
		}
	}
	sort.Slice(mine, func(i, j int) bool { return mine[i].ID < mine[j].ID })
	return mine, err
}

// localBuilds are Dist's regular files matching tag's expected builds.
func (p Publisher) localBuilds() (map[string]string, error) {
	entries, err := os.ReadDir(p.Dist)
	if err != nil {
		return nil, err
	}
	expected := expectedBuildSet(p.Tag)
	out := map[string]string{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if !expected[e.Name()] {
			return nil, fmt.Errorf("release %s refuses unexpected local build %s in %s", p.Tag, e.Name(), p.Dist)
		}
		out[e.Name()] = filepath.Join(p.Dist, e.Name())
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s holds no build of %s", p.Dist, p.Tag)
	}
	return out, nil
}

// syncSums makes the release's SHA256SUMS list each of its expected builds by
// the hash of the bytes attached, until a pass finds it so. An unexpected asset
// or a line that disagrees with its build stops the run.
func (p Publisher) syncSums(ctx context.Context, rel Release, known map[int64]string) (map[string]string, map[string]int64, error) {
	expected := expectedBuildSet(p.Tag)
	allowed := allowedDraftAssetSet(p.Tag)
	for {
		assets, err := p.API.Assets(ctx, rel.ID)
		if err != nil {
			return nil, nil, err
		}
		var sumsAsset *Asset
		builds := map[string]string{}
		buildIDs := map[string]int64{}
		for _, a := range assets {
			if !allowed[a.Name] {
				return nil, nil, fmt.Errorf("draft release %s carries unexpected asset %s; it stays a draft", p.Tag, a.Name)
			}
			switch {
			case a.State != "uploaded":
			case a.Name == SumsName:
				sumsAsset = &a
			case expected[a.Name]:
				if known[a.ID] == "" {
					data, err := p.API.DownloadAsset(ctx, a.ID)
					if err != nil {
						return nil, nil, err
					}
					known[a.ID] = sum(data)
				}
				builds[a.Name] = known[a.ID]
				buildIDs[a.Name] = a.ID
			}
		}
		want := RenderSums(builds)
		if sumsAsset != nil {
			data, err := p.API.DownloadAsset(ctx, sumsAsset.ID)
			if err != nil {
				return nil, nil, err
			}
			if string(data) == want {
				return builds, buildIDs, nil
			}
			if err := verifySumsLines(string(data), builds); err != nil {
				return nil, nil, err
			}
			if err := p.API.DeleteAsset(ctx, sumsAsset.ID); err != nil && !isStatus(err, 404) {
				return nil, nil, err
			}
		}
		if _, err := p.API.UploadAsset(ctx, rel, SumsName, []byte(want)); err != nil && !errors.Is(err, errAssetExists) {
			return nil, nil, err
		}
		p.logf("wrote %s for %d builds", SumsName, len(builds))
	}
}

// verifySumsLines rejects any line in an existing SHA256SUMS that disagrees
// with its attached build or repeats a name with conflicting hashes.
func verifySumsLines(text string, builds map[string]string) error {
	seen := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		name, h := strings.TrimPrefix(f[1], "*"), strings.ToLower(f[0])
		if b, ok := builds[name]; ok && b != h {
			return fmt.Errorf("%s gives %s for %s, but the attached file hashes to %s: a published hash never changes; find out who replaced it", SumsName, h, name, b)
		}
		if prev, dup := seen[name]; dup && prev != h {
			return fmt.Errorf("%s has conflicting hashes for %s: a published hash never changes; find out who replaced it", SumsName, name)
		}
		seen[name] = h
	}
	return sc.Err()
}

// finish writes the notes into a draft and publishes it when asked and
// complete; a published release is left as it is, hand edits included.
func (p Publisher) finish(ctx context.Context, rel Release, sums map[string]string, buildIDs map[string]int64) error {
	rel, err := p.API.GetRelease(ctx, rel.ID)
	if err != nil {
		return err
	}
	if !rel.Draft {
		p.logf("release %s is published; its notes stay as they are", p.Tag)
		return nil
	}
	fields := map[string]any{}
	if p.HasNotes && rel.Body != p.Notes {
		fields["body"] = p.Notes
	}
	if p.Publish {
		if err := p.verifyDraftAssets(ctx, rel.ID, sums, buildIDs); err != nil {
			return err
		}
		latest, err := p.isLatest(ctx)
		if err != nil {
			return err
		}
		fields["draft"], fields["make_latest"] = false, fmt.Sprint(latest)
	}
	if len(fields) == 0 {
		p.logf("release %s stays a draft until a person publishes it", p.Tag)
		return nil
	}
	if _, err := p.API.UpdateRelease(ctx, rel.ID, fields); err != nil {
		return err
	}
	if p.Publish {
		p.logf("published release %s", p.Tag)
	}
	return nil
}

// verifyDraftAssets checks that relID holds exactly the three expected builds
// (with unchanged asset IDs) and SHA256SUMS, all uploaded, with SHA256SUMS
// matching sums.
func (p Publisher) verifyDraftAssets(ctx context.Context, relID int64, sums map[string]string, buildIDs map[string]int64) error {
	assets, err := p.API.Assets(ctx, relID)
	if err != nil {
		return err
	}
	allowed := allowedDraftAssetSet(p.Tag)
	uploaded := make(map[string]Asset, len(allowed))
	for _, a := range assets {
		if !allowed[a.Name] {
			return fmt.Errorf("draft release %s carries unexpected asset %s; it stays a draft", p.Tag, a.Name)
		}
		if a.State != "uploaded" {
			return fmt.Errorf("draft release %s has unfinished upload %s; it stays a draft", p.Tag, a.Name)
		}
		if _, dup := uploaded[a.Name]; dup {
			return fmt.Errorf("draft release %s has duplicate asset %s; it stays a draft", p.Tag, a.Name)
		}
		uploaded[a.Name] = a
	}
	expected := LinuxWindowsAssets(p.Tag)
	for _, name := range expected {
		a, ok := uploaded[name]
		if !ok || sums[name] == "" {
			return fmt.Errorf("release %s lacks %s; it stays a draft", p.Tag, name)
		}
		if a.ID != buildIDs[name] {
			return fmt.Errorf("draft release %s asset %s changed during publication; it stays a draft", p.Tag, name)
		}
	}
	sumsAsset, ok := uploaded[SumsName]
	if !ok {
		return fmt.Errorf("release %s lacks %s; it stays a draft", p.Tag, SumsName)
	}
	if len(uploaded) != len(expected)+1 || len(sums) != len(expected) {
		return fmt.Errorf("draft release %s has %d assets; expected %d; it stays a draft", p.Tag, len(uploaded), len(expected)+1)
	}
	data, err := p.API.DownloadAsset(ctx, sumsAsset.ID)
	if err != nil {
		return err
	}
	if string(data) != RenderSums(sums) {
		return fmt.Errorf("release %s %s does not match the attached builds; it stays a draft", p.Tag, SumsName)
	}
	return nil
}

// isLatest: no published release carries a greater version.
func (p Publisher) isLatest(ctx context.Context) (bool, error) {
	all, err := p.API.Releases(ctx)
	if err != nil {
		return false, err
	}
	for _, r := range all {
		if !r.Draft && !r.Prerelease && semver.IsValid(r.TagName) && semver.Compare(r.TagName, p.Tag) > 0 {
			p.logf("%s is published already; %s is not marked latest", r.TagName, p.Tag)
			return false, nil
		}
	}
	return true, nil
}

// RenderSums is sha256sum's output for builds, sorted by name.
func RenderSums(builds map[string]string) string {
	var b strings.Builder
	for _, name := range sortedKeys(builds) {
		b.WriteString(builds[name] + "  " + name + "\n")
	}
	return b.String()
}

// ParseSums reads sha256sum's lines ("<hash>  <name>" or " *<name>").
func ParseSums(text string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 2 {
			out[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return out
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
