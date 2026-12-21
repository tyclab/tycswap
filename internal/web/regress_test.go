//go:build linux

// Regression tests for the dashboard's hardening: provider-keyed routes, one
// session cookie per port, ?csrf= only on the event stream, the launch-token
// race, token status on the stream, coalesced engine events, sessions in
// `run` profiles, the accent stylesheet, and static checks on the UI (<bdi>
// around the rtl path, hidden empty chips, el() refusing unsafe attributes,
// the slider gated on a running engine). Every secret here is a fixed,
// low-entropy test value.
package web

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/procdetect"
)

// A codex: key reaches the Codex façade with the bare reference for the
// operations the terminal dashboard offers on a Codex row (switch, disable,
// enable, remove) and is refused for the rest (alias, move, swap: 404; the
// Claude-only switch flags: 400); a bare slot is refused rather than guessed;
// a Claude key reaches the Claude façade; no key ever reaches the other
// provider's façade.
func TestProviderKeyedRoutesNeverCrossProviders(t *testing.T) {
	h := newHarness(t, withCodex())
	for _, path := range []string{
		"/api/switch/codex:1", "/api/accounts/codex:2/disable", "/api/accounts/CODEX:2/enable",
		"/api/accounts/codex:ci/remove",
	} {
		if resp := h.post(path); resp.StatusCode != http.StatusOK {
			t.Errorf("%s: status %d, want 200", path, resp.StatusCode)
		}
	}
	want := []string{"SwitchTo(1)", "SetAccountDisabled(2,true)", "SetAccountDisabled(2,false)", "RemoveAccount(ci)"}
	if got := h.codex.Calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("codex calls %v, want %v", got, want)
	}
	for _, path := range []string{"/api/switch/codex:1?force=1", "/api/switch/codex:2?confirmAuthChange=1"} {
		if resp := h.post(path); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", path, resp.StatusCode)
		}
	}
	for _, tc := range []struct{ path, body string }{
		{"/api/accounts/codex:1/alias", `{"alias":"x"}`},
		{"/api/accounts/codex:1/move", `{"slot":"2"}`},
		{"/api/accounts/swap", `{"a":"claude:1","b":"codex:2"}`},
		{"/api/accounts/swap", `{"a":"codex:1","b":"claude:2"}`},
		{"/api/accounts/swap", `{"a":"codex:1","b":"codex:2"}`},
		{"/api/accounts/gemini:1/remove", ``},
	} {
		if resp := h.postJSON(tc.path, tc.body); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: status %d, want 404", tc.path, tc.body, resp.StatusCode)
		}
	}
	for _, path := range []string{"/api/switch/1", "/api/accounts/1/disable", "/api/switch/:1", "/api/switch/claude:", "/api/switch/codex:"} {
		if resp := h.post(path); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", path, resp.StatusCode)
		}
	}
	if resp := h.postJSON("/api/accounts/swap", `{"a":"1","b":"2"}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bare swap: status %d, want 400", resp.StatusCode)
	}
	if got := append(h.fa.Calls(), h.ops.Calls()...); len(got) != 0 {
		t.Fatalf("a Claude façade was reached through a Codex, foreign or bare key: %v", got)
	}
	if got := h.codex.Calls(); len(got) != len(want) {
		t.Fatalf("the Codex façade was reached through a refused route: %v", got)
	}
	if resp := h.post("/api/switch/claude:2"); resp.StatusCode != http.StatusOK {
		t.Fatalf("claude key: status %d", resp.StatusCode)
	}
	if got := h.fa.Calls(); len(got) != 1 || got[0] != "SwitchTo(2,true)" {
		t.Fatalf("calls %v", got)
	}
	// Every row carries the key the routes take.
	var st State
	if err := json.Unmarshal(readBody(t, h.get("/api/state")), &st); err != nil {
		t.Fatal(err)
	}
	for _, row := range st.Accounts {
		p, _ := row["provider"].(string)
		if (p != "claude" && p != "codex") || row["key"] != p+":"+strconv.Itoa(int(row["number"].(float64))) {
			t.Errorf("row %v lacks provider/key", row)
		}
	}
}

// Without Codex accounts at launch there is no Codex façade: every route
// given a codex: key, and the add route asked for the Codex login, answers
// 503 and reaches nothing.
func TestCodexOps_Nil503(t *testing.T) {
	h := newHarness(t)
	for _, path := range []string{
		"/api/switch/codex:1", "/api/accounts/codex:1/disable", "/api/accounts/codex:1/enable",
		"/api/accounts/codex:1/remove",
	} {
		if resp := h.post(path); resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s: status %d, want 503", path, resp.StatusCode)
		}
	}
	if resp := h.postJSON("/api/accounts/add", map[string]any{"provider": "codex"}); resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("add codex: status %d, want 503", resp.StatusCode)
	}
	if got := append(append(h.fa.Calls(), h.ops.Calls()...), h.codex.Calls()...); len(got) != 0 {
		t.Fatalf("a façade was reached: %v", got)
	}
}

// The cookie name carries the port, so two dashboards never share a cookie.
func TestCookieNamePerPort(t *testing.T) {
	a, b := newHarness(t), newHarness(t)
	if a.s.cookieName() == b.s.cookieName() {
		t.Fatalf("two dashboards share cookie name %q", a.s.cookieName())
	}
	if want := "tycswap_session_" + strconv.Itoa(a.s.Port()); a.s.cookieName() != want {
		t.Fatalf("cookie name %q, want %q", a.s.cookieName(), want)
	}
	resp := a.do(a.newReq(http.MethodGet, "/?token="+fixedLaunch, nil))
	var names []string
	for _, c := range resp.Cookies() {
		names = append(names, c.Name)
	}
	if len(names) != 1 || names[0] != a.s.cookieName() {
		t.Fatalf("Set-Cookie names %v, want [%s]", names, a.s.cookieName())
	}
	// The other dashboard's cookie (its name, this one's value) is no session here.
	req := a.newReq(http.MethodGet, "/api/state", nil)
	req.AddCookie(&http.Cookie{Name: b.s.cookieName(), Value: a.s.cookie})
	req.Header.Set(csrfHeader, a.s.Token())
	if resp := a.do(req); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("foreign-port cookie name: status %d, want 401", resp.StatusCode)
	}
}

// Concurrent redemptions of the launch token agree on exactly one winner, and
// the token is dead for everyone afterwards. Run with -race.
func TestConsumeLaunchConcurrent(t *testing.T) {
	h := newHarness(t)
	const n = 16
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok := h.s.consumeLaunch(fixedLaunch)
			_ = h.s.URL()
			if ok {
				mu.Lock()
				won++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if won != 1 {
		t.Fatalf("%d of %d concurrent redemptions succeeded, want exactly 1", won, n)
	}
	if h.s.consumeLaunch(fixedLaunch) {
		t.Fatal("the token redeemed again after the race")
	}
	if resp := h.do(h.newReq(http.MethodGet, "/?token="+fixedLaunch, nil)); resp.StatusCode != http.StatusForbidden || len(resp.Cookies()) != 0 {
		t.Fatalf("redeemed token over HTTP: %d with cookies %v, want 403 and none", resp.StatusCode, resp.Cookies())
	}
}

// A subscriber that asks for token status gets it on every state frame; a
// plain subscriber never does.
func TestSSETokenStatus(t *testing.T) {
	h := newHarness(t)
	resp := h.do(h.withCookie(h.newReq(http.MethodGet, "/api/events?tokenStatus=1&csrf="+h.s.Token(), nil)))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	ts := &sseStream{events: readSSE(resp), resp: resp}
	defer ts.close()
	plain := h.openSSE()
	defer plain.close()
	check := func(ev sseEvent, want bool) {
		t.Helper()
		var st State
		if err := json.Unmarshal([]byte(ev.data), &st); err != nil {
			t.Fatal(err)
		}
		v, has := st.Accounts[0]["tokenStatus"]
		if has != want {
			t.Fatalf("tokenStatus present=%v, want %v", has, want)
		}
		if want && v == "" {
			t.Fatalf("tokenStatus empty on the enriched stream")
		}
	}
	check(ts.nextState(t, timeout), true)
	check(plain.nextState(t, timeout), false)
	h.fireTick()
	check(ts.nextState(t, timeout), true)
	check(plain.nextState(t, timeout), false)
}

// Engine events that arrive together go out one `auto` frame each, then ONE
// state document for the batch, not one per event. The burst is queued while
// Serve is held inside a tick's state build, so the drain loop sees every
// event at once.
func TestAutoEventsCoalesced(t *testing.T) {
	const burst = 5
	h := newHarness(t, withAutoEventBuffer(burst))
	st := h.openSSE()
	defer st.close()
	st.nextState(t, timeout) // the subscriber's initial state

	gate := make(chan struct{})
	h.fa.mu.Lock()
	h.fa.gate = gate
	h.fa.mu.Unlock()
	h.fireTick() // Serve is now blocked in buildState, behind the gate
	for i := 0; i < burst; i++ {
		h.fireAuto(AutoEventView{At: float64(10 + i), Kind: "poll"})
	}
	h.fa.mu.Lock()
	h.fa.gate = nil
	h.fa.mu.Unlock()
	close(gate)

	// The tick's state, then burst `auto` frames, then one state for them all.
	autos, states := 0, 0
	for autos < burst || states < 2 {
		switch ev := st.next(t, timeout); ev.name {
		case "auto":
			autos++
		case "state":
			states++
		}
	}
	st.expectNone(t, 200*time.Millisecond)
	if autos != burst || states != 2 {
		t.Fatalf("%d auto frames and %d state frames for a burst of %d events, want %d and 2 (one for the tick, one for the batch)", autos, states, burst, burst)
	}
}

// Sessions started with `tycswap run` live in a session profile; they are
// listed with their slot, titled from that profile's transcripts, and Stop
// accepts their PID.
func TestSessionsInProfiles(t *testing.T) {
	backup := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	prof := filepath.Join(backup, "sessions", "2-bob_example.com")
	if err := os.MkdirAll(filepath.Join(prof, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	pid := os.Getpid() // alive for the duration of the test
	rec := `{"pid":` + strconv.Itoa(pid) + `,"sessionId":"sess-run","cwd":"/work/run","startedAt":1758276000000,"kind":"interactive","entrypoint":"cli"}`
	if err := os.WriteFile(filepath.Join(prof, "sessions", strconv.Itoa(pid)+".json"), []byte(rec), 0o600); err != nil {
		t.Fatal(err)
	}
	// A record whose file name disagrees with its pid field was not written
	// by that process (Claude Code writes sessions/<pid>.json): not listed,
	// so it can never be stopped as that pid.
	forged := `{"pid":` + strconv.Itoa(pid) + `,"sessionId":"forged","cwd":"/elsewhere","startedAt":1,"kind":"interactive","entrypoint":"cli"}`
	if err := os.WriteFile(filepath.Join(prof, "sessions", "999999.json"), []byte(forged), 0o600); err != nil {
		t.Fatal(err)
	}
	v := SessionsIn(backup)()
	for _, c := range v.Claude {
		if c.SessionID == "forged" {
			t.Fatalf("a session file named 999999.json carrying pid %d was listed: %+v", pid, c)
		}
	}
	// The test's own PID is alive on every platform (kill(pid, 0) on unix,
	// OpenProcess on Windows), and the file is named after it, so the
	// profile session must be listed; anything else is a regression.
	var found *procdetect.ClaudeSession
	for i := range v.Claude {
		if v.Claude[i].PID == pid {
			found = &v.Claude[i]
		}
	}
	if found == nil {
		t.Fatalf("the profile session for this process (pid %d) was not listed: %+v", pid, v)
	}
	if found.SessionID != "sess-run" || found.CWD != "/work/run" {
		t.Fatalf("listed session %+v, want the profile's record", *found)
	}
	if v.Profile[pid] != "2" || v.ConfigDir[pid] != prof {
		t.Fatalf("profile %q dir %q", v.Profile[pid], v.ConfigDir[pid])
	}
	h := newHarness(t)
	h.setSessions(v)
	var st State
	if err := json.Unmarshal(readBody(t, h.get("/api/state")), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Sessions.Claude) != 1 || st.Sessions.Claude[0].Profile != "2" {
		t.Fatalf("sessions %+v", st.Sessions.Claude)
	}
	if resp := h.post("/api/sessions/" + strconv.Itoa(pid) + "/stop"); resp.StatusCode != http.StatusOK {
		t.Fatalf("stop: status %d", resp.StatusCode)
	}
	if k := h.Killed(); len(k) != 1 || k[0] != pid {
		t.Fatalf("killed %v", k)
	}
}

// An IDE instance whose lock file appears under the default directory and
// under a session profile is one instance, listed once; a different port is
// another instance.
func TestSessionsInDedupsIDEInstances(t *testing.T) {
	backup := t.TempDir()
	def := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", def)
	pid := strconv.Itoa(os.Getpid())
	lock := func(dir, port, folder string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "ide"), 0o700); err != nil {
			t.Fatal(err)
		}
		body := `{"pid":` + pid + `,"ideName":"Editor","workspaceFolders":["` + folder + `"]}`
		if err := os.WriteFile(filepath.Join(dir, "ide", port+".lock"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prof := filepath.Join(backup, "sessions", "2-bob_example.com")
	lock(def, "51234", "/work/repo")
	lock(prof, "51234", "/work/repo") // the same instance, seen from the profile
	lock(prof, "51235", "/work/other")
	v := SessionsIn(backup)()
	if len(v.IDE) != 2 {
		t.Fatalf("IDE instances %+v, want the one on 51234 once and the one on 51235", v.IDE)
	}
	ports := map[int]int{}
	for _, i := range v.IDE {
		ports[i.Port]++
	}
	if ports[51234] != 1 || ports[51235] != 1 {
		t.Fatalf("ports %v, want 51234 and 51235 once each", ports)
	}
}

func TestAccentStylesheet(t *testing.T) {
	h := newHarness(t)
	if resp := h.do(h.newReq(http.MethodGet, "/static/accent.css", nil)); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("accent.css without cookie: %d", resp.StatusCode)
	}
	resp := h.do(h.withCookie(h.newReq(http.MethodGet, "/static/accent.css", nil)))
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") {
		t.Fatalf("accent.css: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if body := string(readBody(t, resp)); body != ":root { --brand: #5aa2ff; --brand-deep: #12356f; }\n" {
		t.Fatalf("accent.css = %q", body)
	}
	if got := accentCSS("#ffffff"); got != ":root { --brand: #ffffff; --brand-deep: #666666; }\n" {
		t.Fatalf("override = %q", got)
	}
}

func staticFile(t *testing.T, name string) string {
	t.Helper()
	b, err := staticFS.ReadFile("static/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// openTags is the opening tags of the element with id and of each element
// around it, innermost first; nil when no element has the id.
func openTags(page, id string) []string {
	void := map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}
	type open struct{ name, tag string }
	var stack []open
	page = regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(page, "")
	for _, m := range regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9-]*)[^>]*?(/?)>`).FindAllStringSubmatch(page, -1) {
		tag, name := m[0], strings.ToLower(m[2])
		if m[1] == "/" {
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].name == name {
					stack = stack[:i]
					break
				}
			}
			continue
		}
		around := stack
		if !void[name] && m[3] == "" {
			stack = append(stack, open{name, tag})
		}
		if strings.Contains(tag, ` id="`+id+`"`) {
			out := []string{tag}
			for i := len(around) - 1; i >= 0; i-- {
				out = append(out, around[i].tag)
			}
			return out
		}
	}
	return nil
}

// A tag inside an HTML comment is no element.
func TestOpenTagsSkipsComments(t *testing.T) {
	page := `<div id="a"><!-- <span> or <p class="x"> --><p id="b"></p></div>`
	if got, want := openTags(page, "b"), []string{`<p id="b">`, `<div id="a">`}; !reflect.DeepEqual(got, want) {
		t.Fatalf("openTags = %q, want %q", got, want)
	}
	if got := openTags(`<!-- <p id="b"> -->`, "b"); got != nil {
		t.Fatalf("openTags found an element in a comment: %q", got)
	}
}

// The header's update age ticks every second; outside the live region a
// screen reader does not read it out each time.
func TestStaticConnAgeNotAnnounced(t *testing.T) {
	tags := openTags(staticFile(t, "index.html"), "conn-age")
	if len(tags) == 0 {
		t.Fatal("index has no #conn-age")
	}
	for _, tag := range tags {
		if regexp.MustCompile(`aria-live=|role="(status|alert|log|timer|marquee)"`).MatchString(tag) {
			t.Errorf("#conn-age is inside the live region %s", tag)
		}
	}
	if tags := openTags(staticFile(t, "index.html"), "conn-text"); len(tags) == 0 || !strings.Contains(tags[0], `role="status"`) {
		t.Errorf("the connection state is not a live region: %v", tags)
	}
}

// The session group's path span is direction:rtl (ellipsis on the left), so
// the path itself must be isolated in a <bdi> or its "/" and "." are drawn at
// the wrong end.
func TestStaticSessionPathInBdi(t *testing.T) {
	css, js := staticFile(t, "style.css"), staticFile(t, "app.js")
	if !regexp.MustCompile(`\.path \{[^}]*direction: rtl`).MatchString(css) {
		t.Fatal("the precondition changed: .path is no longer direction:rtl")
	}
	if !strings.Contains(js, `el('span', { class: 'path', title: k }, [el('bdi', { text: k || '—' })])`) {
		t.Fatal("app.js does not wrap the session group path in <bdi>")
	}
}

// Empty chips (a count of nothing, a badge not yet known) are hidden.
func TestStaticEmptyChipHidden(t *testing.T) {
	if !regexp.MustCompile(`\.chip:empty\s*\{\s*display:\s*none;?\s*\}`).MatchString(staticFile(t, "style.css")) {
		t.Fatal("style.css lacks .chip:empty { display: none }")
	}
}

// runGuards runs one mode of testdata/guards.cjs over static/app.js.
func runGuards(t *testing.T, mode string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	if out, err := exec.Command(node, "testdata/guards.cjs", "static/app.js", mode).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", mode, err, out)
	}
}

// el() refuses href, src, style and on* attributes, so API data can never
// become a link, a script, a style or a handler; and no call site tries.
func TestStaticElRefusesUnsafeAttributes(t *testing.T) {
	js := staticFile(t, "app.js")
	// A key may be bare (style:) or quoted ('style':, "onclick":); both
	// forms must be caught, and a key is what follows "{", "," or space.
	unsafeKey := regexp.MustCompile(`el\('[a-z]+', \{[^}]*[\s{,]['"]?(href|src|srcdoc|style|formaction|action|on[a-z]+)['"]?\s*:`)
	if m := unsafeKey.FindString(js); m != "" {
		t.Fatalf("a call site passes an unsafe attribute: %s", m)
	}
	// The check itself must see every spelling.
	for _, bad := range []string{
		`el('a', { href: u })`, `el('a', { 'href': u })`, `el('a', { "href": u })`,
		`el('img', { class: 'x', src: u })`, `el('div', { text: t, 'style': s })`, `el('b', { onclick: f })`,
	} {
		if !unsafeKey.MatchString(bad) {
			t.Errorf("the unsafe-attribute check misses %s", bad)
		}
	}
	for _, ok := range []string{`el('details', { class: 'group', open: true })`, `el('span', { 'data-started': s, text: '' })`, `el('span', { class: 'action-x', text: 'icon' })`} {
		if unsafeKey.MatchString(ok) {
			t.Errorf("the unsafe-attribute check flags a safe call site: %s", ok)
		}
	}
	for _, bad := range []string{".innerHTML", "eval(", "new Function(", "document.write("} {
		if strings.Contains(js, bad) {
			t.Errorf("app.js uses %s", bad)
		}
	}
	runGuards(t, "el")
}

// After a restart the page's tokens are dead: the stream must stop retrying
// and say so, and token status comes from the stream, not a stale copy.
func TestStaticStreamStopsOnDeadSession(t *testing.T) {
	if strings.Contains(staticFile(t, "app.js"), "prev[String(a.number)] = a.tokenStatus") {
		t.Error("app.js still copies stale token status forward")
	}
	runGuards(t, "dead-session")
}

// The Codex rows: their own group after the Claude rows, with
// what the terminal dashboard offers on one — switch, disable / enable,
// remove — and nothing else; the add button for the codex CLI's login; the
// restart warning after a Codex switch; the Codex engine's tile and its
// events tagged in the log; and the Claude-only views reading Claude rows.
func TestStaticCodexRows(t *testing.T) {
	js, index := staticFile(t, "app.js"), staticFile(t, "index.html")
	row := regexp.MustCompile(`function codexRow\(a\) \{[\s\S]*?\n  \}`).FindString(js)
	if row == "" {
		t.Fatal("no codexRow in app.js")
	}
	for _, want := range []string{"'/api/switch/' + keyPath(a)", "'/enable'", "'/disable'", "'data-action': 'remove'", "chip('codex', 'kind')", "a.isActive || !a.switchable"} {
		if !strings.Contains(row, want) {
			t.Errorf("codexRow lacks %q", want)
		}
	}
	for _, refused := range []string{"force-switch", "'alias'", "'move'", "'swap'", "switch-api-key", "baseUrl", "tokenStatus"} {
		if strings.Contains(row, refused) {
			t.Errorf("codexRow offers %q, which the terminal dashboard does not on a Codex row", refused)
		}
	}
	for _, want := range []string{
		"el('tr', { class: 'provider-head' }", "var codex = codexRows(st);", "'add-current-codex': function", "{ provider: 'codex' }",
		"api('POST', url).then(codexRestartNote)", "if (a.codex) { tiles.appendChild(codexTile(st, a.codex)); }",
		// Only Codex rows: no "No managed accounts yet" over them.
		"$('accounts-empty').hidden = list.length > 0 || codex.length > 0 || agy.length > 0;",
		// The restart note is something to act on, not a failure.
		"restart it for the new account to take effect.', 'info');",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js lacks %q", want)
		}
	}
	for _, fn := range []string{"renderActiveStrip(st)", "renderSummary(st)", "rankCandidates(st)", "modelWindowNames(st)"} {
		body := regexp.MustCompile(`function ` + regexp.QuoteMeta(fn) + ` \{[\s\S]*?\n  \}`).FindString(js)
		if body == "" || !strings.Contains(body, "claudeRows(st)") || strings.Contains(body, "st.accounts") {
			t.Errorf("%s does not read the Claude rows alone", fn)
		}
	}
	if !regexp.MustCompile(`<button [^>]*id="add-current-codex"[^>]*data-action="add-current-codex"[^>]*hidden>`).MatchString(index) {
		t.Error("index.html lacks the hidden Add current Codex login button")
	}
}
