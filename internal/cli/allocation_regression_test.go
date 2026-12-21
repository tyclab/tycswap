//go:build linux

package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// boundMythosLogin is where the placement takes a resume of session that is
// recorded on a Mythos login: that login while it serves model.
func boundMythosLogin(t *testing.T, root, model, session string) (mythosPlacement, error) {
	t.Helper()
	scope, err := reporting.SessionBinding(root, session)
	if err != nil {
		return mythosPlacement{}, err
	}
	digest, ok := strings.CutPrefix(scope, "mythos/")
	if !ok {
		t.Fatalf("session %s is bound to %q, no Mythos login", session, scope)
	}
	set, err := loadStartSettings(root)
	if err != nil {
		t.Fatal(err)
	}
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	return chooseMythosLogin(placementFor(sw.Store, false).view, model, mythosLoginRequest{bound: digest}, set)
}

func TestFableTickSkipsOpusOnlyAllocation(t *testing.T) {
	fx := atFableLimit
	fx.logins = []string{"2", "3", "4"}
	fx.usage = map[string][3]float64{"1": {10, 10, 30}, "2": {10, 20, 100}, "3": {5, 10, 10}, "4": {40, 50, 40}}
	sw, _ := fx.build(t)
	setRecord(t, sw, "3", store.ModelsKey, []string{"opus"})
	setRecord(t, sw, "4", store.ModelsKey, []string{"fable"})
	code, out, message := runCodex(t, "", "auto", "--once", "--json")
	_, fable, _ := splitByStore(t, out)
	ev := eventOf(fable, "switch")
	if code != 0 || ev == nil || fmt.Sprint(ev["to"].(map[string]any)["number"]) != "4" {
		t.Fatalf("exit %d, events %s, message %s", code, out, message)
	}
}

func TestDedicatedResumeRespectsScopedReset(t *testing.T) {
	sw, _ := fableStartLogin(t, fableTickFixture{def: "1", off: true}, "2", "3", "4")
	setRecord(t, sw, "1", "mythos", true, store.ModelsKey, []string{"opus", "mythos"})
	dir := store.MythosLoginDir(sw.BackupDir(), fableEmail("1"), "")
	writeFile(t, filepath.Join(dir, ".credentials.json"), dryCreds("synthetic-eligible", "synthetic-refresh"))
	const id = "11111111-2222-4333-8444-555555555555"
	if _, err := reporting.RecordDefaultSessionModel(sw.BackupDir(), id, "opus", "mythos/"+filepath.Base(dir), sw.Clk.Now()); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []time.Duration{time.Hour, -time.Hour} {
		window := map[string]any{"name": "Opus", "pct": 100.0, "resets_at": sw.Clk.Now().Add(offset).Format(time.RFC3339)}
		u := map[string]any{"five_hour": map[string]any{"pct": 5.0}, "seven_day": map[string]any{"pct": 30.0}, "scoped": []any{window}}
		if err := sw.Usage.Record(map[string]usage.FetchRecord{"1": {Usage: u}}, map[string]usage.Identity{"1": {Email: fableEmail("1")}}); err != nil {
			t.Fatal(err)
		}
		placement, err := boundMythosLogin(t, sw.BackupDir(), "opus", id)
		// At its limit the recorded login leaves the Opus resume to the placement.
		if offset > 0 && (!errors.Is(err, errNoMythosQuota) || placement.dir != "") || offset < 0 && (err != nil || placement.dir != dir) {
			t.Fatalf("reset offset %v: placement %+v, err %v", offset, placement, err)
		}
	}
}

func TestDedicatedStartupHookBindsBeforeFirstStatusLine(t *testing.T) {
	sw, _ := fableStartLogin(t, fableTickFixture{def: "1", off: true}, "2", "3", "4")
	root := sw.BackupDir()
	dir := store.MythosLoginDir(root, fableEmail("1"), "")
	const session = "aaaaaaaa-bbbb-4ccc-8ccc-dddddddddddd"
	setRecord(t, sw, "1", "mythos", true, store.ModelsKey, []string{"mythos", "opus"})
	writeFile(t, filepath.Join(dir, ".credentials.json"), dryCreds("synthetic-eligible", "synthetic-refresh"))
	link, err := reporting.CreateSessionLink(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(secureStorageEnv, link)
	t.Setenv(startFamilyEnv, "mythos")
	code, stdout, stderr := runCodex(t, `{"source":"startup","session_id":"`+session+`","model":"`+fixtureMythosModel+`"}`, "start", "--started")
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("hook exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	family, scope, ok := reporting.RecordedSession(root, session)
	if !ok || family != "mythos" || scope != "mythos/"+filepath.Base(dir) {
		t.Fatalf("startup association %q %q present=%v", family, scope, ok)
	}
	resume, err := boundMythosLogin(t, root, "mythos", session)
	if err != nil || resume.dir != dir {
		t.Fatalf("resume before status: got %+v, err %v", resume, err)
	}
}

func TestRecordedBindingSurvivesSharedObservationAndCorruptState(t *testing.T) {
	sw, _ := fableStartLogin(t, fableTickFixture{def: "1", off: true}, "2", "3", "4")
	root := sw.BackupDir()
	dir := store.MythosLoginDir(root, fableEmail("1"), "")
	const id = "12345678-1234-4234-8234-123456789abc"
	setRecord(t, sw, "1", "mythos", true)
	writeFile(t, filepath.Join(dir, ".credentials.json"), dryCreds("synthetic-grant", "synthetic-refresh"))
	now := sw.Clk.Now()
	old := fmt.Sprintf(`{"schemaVersion":1,"sessions":{%q:{"family":"mythos","seenAt":%d,"store":%q}}}`, id, now.Unix(), "mythos/"+filepath.Base(dir))
	path := filepath.Join(root, "default_models.json")
	writeFile(t, path, old)
	if _, err := reporting.RecordDefaultSessionModel(root, id, "opus", "", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := reporting.RecordDefaultSessionModel(root, "unrelated", "sonnet", "", now.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, seen, ok := reporting.RecordedSession(root, id); !ok || seen != "" {
		t.Fatalf("observed store %q, found %v", seen, ok)
	}
	got, err := boundMythosLogin(t, root, "opus", id)
	if err != nil || got.dir != dir {
		t.Fatalf("bound resume %+v: %v", got, err)
	}
	writeFile(t, path, "{")
	if _, err := reporting.SessionBinding(root, id); err == nil {
		t.Fatal("resume accepted an unreadable saved identity")
	}
	if _, err := reporting.RecordDefaultSessionModel(root, id, "opus", "", now); err == nil {
		t.Fatal("status write replaced corrupt state")
	}
	if after := readOrAbsent(t, path); after != "{" {
		t.Fatalf("corrupt file was changed to %q", after)
	}
}
