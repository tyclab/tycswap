//go:build linux

// Tests for the accounts that need a Fable sign-in on the dashboard.
package web

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/providers"
)

// The state's fable object carries the set the snapshot names.
func TestStateCarriesTheFableSignInSet(t *testing.T) {
	h := newHarness(t, withFable(&fakeFable{}), func(h *harness, d *Deps) {
		h.fa.snap.Fable["withoutLogin"] = []int{3, 5}
	})
	fable, _ := stateOf(t, h)["fable"].(map[string]any)
	if got := fable["withoutLogin"]; !reflect.DeepEqual(got, []any{3.0, 5.0}) {
		t.Fatalf("fable.withoutLogin = %v, want [3 5]", got)
	}
}

// The notice and the row's chip and Sign in…, over the node harness of the
// Fable page; the notice sits above the tabs, outside the header and the
// Dashboard panel, and its warn level comes from the colour variables.
func TestAppJSFableSignIn(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; Fable sign-in page test skipped")
	}
	// The warning reaches the page through the dashboard's merged snapshot source.
	h := newHarness(t, func(h *harness, d *Deps) {
		h.fa.snap.OwnStartLoginWarning = "No start login has a Mythos login of its own."
		d.Snapshot = providers.NewMultiSnapshotSource(context.Background(), h.fa, nil, nil)
	})
	served := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(served, readBody(t, h.get("/api/state")), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, "testdata/fable.cjs", "static/app.js", "signin", served).CombinedOutput(); err != nil {
		t.Errorf("Fable sign-in page: %v\n%s", err, out)
	}
	html := staticFile(t, "index.html")
	header, notice, tabs := strings.Index(html, "</header>"), strings.Index(html, `id="fable-signin"`), strings.Index(html, `<nav class="tabs"`)
	if header < 0 || notice < header || notice > tabs {
		t.Fatalf("the sign-in notice is not between the header and the tabs (header ends %d, notice %d, tabs %d)", header, notice, tabs)
	}
	around := openTags(html, "fable-signin")
	if len(around) < 2 || !strings.HasPrefix(around[1], "<body") || !regexp.MustCompile(`class="wrap [^"]*"`).MatchString(around[0]) || !strings.Contains(around[0], " hidden") {
		t.Errorf("the sign-in notice is not a hidden .wrap container of its own on the page: %v", around)
	}
	for _, id := range []string{"auth-overrides", "own-start-login"} {
		if tags := openTags(html, id); len(tags) < 2 || !strings.Contains(tags[1], `id="onboard"`) {
			t.Errorf("#%s left the Dashboard panel's notices: %v", id, tags)
		}
	}
	start := strings.LastIndex(html[:notice], "<")
	element := html[start : start+strings.Index(html[start:], "</button>")]
	for _, want := range []string{`class="notice notice-warn"`, `role="status"`, `id="fable-signin-text"`, `<code id="fable-signin-command">{{.Name}} login</code>`,
		`id="fable-signin-button"`, `data-action="account-setup"`} {
		if !strings.Contains(element, want) {
			t.Errorf("the sign-in notice lacks %s: %s", want, element)
		}
	}
	guide := html[strings.Index(html, `id="g-trouble"`):]
	guide = guide[:strings.Index(guide, "</article>")]
	// One case and one remedy for a login to sign in, a dead default login
	// and its quarantine included.
	c := regexp.MustCompile(`<li class="g-case">[^\n]*needs a sign-in[^\n]*</li>`).FindString(guide)
	for _, want := range []string{"above the tabs", "<em>sign in again</em>", "<em>Quarantine</em>", "<code>{{.Name}} login</code>", "<strong>Sign in…</strong>"} {
		if !strings.Contains(c, want) {
			t.Errorf("the Guide's case for a login to sign in lacks %s: %q", want, c)
		}
	}
	if n := strings.Count(guide, "Quarantine"); n != 1 || strings.Contains(guide, "re-login needed") {
		t.Errorf("the Guide's Something looks wrong names a dead login in another case too (Quarantine %d times, re-login needed %v)", n, strings.Contains(guide, "re-login needed"))
	}
	for _, gone := range []string{"need a Fable sign-in", "the notice above the accounts"} {
		if strings.Contains(html, gone) {
			t.Errorf("the page still says %q", gone)
		}
	}
	rule := regexp.MustCompile(`(?m)^\.notice-warn \{[^}]*\}`).FindString(staticFile(t, "style.css"))
	if !strings.Contains(rule, "var(--warn)") || regexp.MustCompile(`\dpx`).MatchString(rule) {
		t.Errorf(".notice-warn = %q, want the warn colour variable and no pixel size", rule)
	}
}
