// Tests for the model catalog check and Mythos from it (DESIGN A136).
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
)

var (
	mythosCatalog = oauth.ModelCatalog{Models: []string{"claude-opus-5-5", "claude-mythos-5-2", "claude-fable-5-2"}, ProgramBadge: "CVP: Defense Access"}
	plainCatalog  = oauth.ModelCatalog{Models: []string{"claude-opus-5-5", "claude-fable-5-2"}}
)

// fakeCatalog answers the store's catalog requests per account, from the
// token CVPToken gives each, and records the accounts asked in order.
type fakeCatalog struct {
	answers map[string]*oauth.ModelCatalog // by account; nil answers an HTTP 503
	offline map[string]bool                // accounts whose request gets no answer
	asked   []string
}

var errOffline = &url.Error{Op: "Get", URL: "https://example.invalid", Err: &net.OpError{Op: "dial", Err: errors.New("network is unreachable")}}

func useFakeCatalog(t *testing.T, sw *core.Switcher, answers map[string]*oauth.ModelCatalog) *fakeCatalog {
	t.Helper()
	f := &fakeCatalog{answers: answers}
	byToken := map[string]string{}
	for _, num := range []string{"1", "2", "5"} {
		auth := reporting.CVPToken(context.Background(), sw.Store, num)
		if auth.Token == "" {
			t.Fatalf("no token for Account-%s: %s", num, auth.Reason)
		}
		byToken[auth.Token] = num
	}
	sw.Store.OAuth = &oauth.FakeClient{ModelCatalogFn: func(_ context.Context, token string) (*oauth.ModelCatalog, error) {
		num := byToken[token]
		f.asked = append(f.asked, num)
		if f.offline[num] {
			return nil, errOffline
		}
		if cat := f.answers[num]; cat != nil {
			return cat, nil
		}
		return nil, &oauth.HTTPError{Code: 503}
	}}
	return f
}

func (f *fakeCatalog) take() string {
	got := strings.Join(f.asked, ",")
	f.asked = nil
	return got
}

func catalogSwitcher(t *testing.T) *core.Switcher {
	t.Helper()
	sw, _ := mythosStart(t, "", map[string][3]float64{"1": {10, 20, 30}, "2": {10, 20, 30}, "5": {10, 20, 30}}, nil, nil)
	return sw
}

// A side round checks every due account, one after the other: none checked
// first, in roster order, then the oldest; never the API-key account. A
// fresh answer is not due, a day-old one is, an unknown one or a failed
// check after an hour. A check another process holds checks nothing.
func TestCVPRoundChecksEveryDueAccount(t *testing.T) {
	sw := catalogSwitcher(t)
	fake := useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &mythosCatalog, "5": &plainCatalog})
	clk := sw.Clk.(*clock.Fake)
	ctx := context.Background()
	for _, want := range []string{"1,2,5", ""} {
		cvpRound(ctx, sw)
		if got := fake.take(); got != want {
			t.Fatalf("round checked %q, want %q", got, want)
		}
	}
	clk.Advance(61 * time.Minute)
	cvpRound(ctx, sw)
	cvpRound(ctx, sw)
	if got := fake.take(); got != "2" {
		t.Fatalf("after an hour: %q, want only the unknown account", got)
	}
	clk.Advance(24 * time.Hour)
	held, done, released := make(chan bool), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(released)
		release, ok := cvp.CheckLock(sw.BackupDir(), time.Second)
		held <- ok
		<-done
		release()
	}()
	if !<-held {
		t.Fatal("check lock")
	}
	cvpRound(ctx, sw)
	close(done)
	<-released
	if got := fake.take(); got != "" {
		t.Fatalf("a round checked %q while another process held the lock", got)
	}
	fake.answers["1"] = nil
	cvpRound(ctx, sw)
	if got := fake.take(); got != "1,5,2" {
		t.Fatalf("after a day: %q, the oldest first, past an HTTP error, the API key never", got)
	}
	data, _ := sw.ReadSequence()
	if r, _ := sw.Store.CVPResult(data, "1"); r.Status != cvp.Granted || r.FailedAt == nil || !sw.Store.MythosFor(data, "1") {
		t.Fatalf("a failed check dropped account 1's known answer: %+v", r)
	}
	clk.Advance(30 * time.Minute)
	cvpRound(ctx, sw)
	if got := fake.take(); got != "" {
		t.Fatalf("the failed check came back after half an hour: %q", got)
	}
	clk.Advance(31 * time.Minute)
	cvpRound(ctx, sw)
	if got := fake.take(); got != "1,2" {
		t.Fatalf("the failed checks after an hour: %q", got)
	}
}

// A round stops at the first check the network gave no answer, so an
// offline box sends one request a round; a cancelled round checks nothing.
func TestCVPRoundStopsWithoutANetwork(t *testing.T) {
	sw := catalogSwitcher(t)
	fake := useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &mythosCatalog, "2": &mythosCatalog, "5": &plainCatalog})
	fake.offline = map[string]bool{"1": true, "2": true, "5": true}
	clk := sw.Clk.(*clock.Fake)
	for _, want := range []string{"1", "2", "5"} {
		cvpRound(context.Background(), sw)
		if got := fake.take(); got != want {
			t.Fatalf("an offline round asked %q, want one request, %s's", got, want)
		}
		clk.Advance(61 * time.Minute)
	}
	fake.offline = nil
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	cvpRound(cancelled, sw)
	if got := fake.take(); got != "" {
		t.Fatalf("a cancelled round asked %q", got)
	}
	cvpRound(context.Background(), sw)
	if got := fake.take(); got != "1,2,5" {
		t.Fatalf("back online: %q", got)
	}
}

// A catalog that offers Mythos makes an account run Mythos everywhere
// Mythos is read; models --force mythos makes one serve it that its catalog
// does not offer, --force none clears it, an earlier version's false decides
// nothing, and the removed mythos command says what replaces it (DESIGN A138).
func TestCatalogMythosAndTheForce(t *testing.T) {
	sw := catalogSwitcher(t)
	useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &plainCatalog, "2": &mythosCatalog, "5": &plainCatalog})
	cvpRound(context.Background(), sw)
	list := func() string {
		t.Helper()
		data, err := sw.ReadSequence()
		if err != nil {
			t.Fatal(err)
		}
		var out string
		for _, num := range []string{"1", "2", "3", "5"} {
			if a := sw.Store.MythosEntitlement(data, num); a.Allowed {
				out += num + " " + a.By + "\n"
			}
		}
		return out
	}
	if got := list(); got != "2 catalog\n" || !anyMythosMark(sw) {
		t.Fatalf("accounts that run Mythos = %q", got)
	}
	code, out, _ := runCLI(t, []string{"list", "--json"}, false, false)
	var doc struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 || len(doc.Accounts) < 2 {
		t.Fatalf("list --json: %d %v %q", code, err, out)
	}
	bob := doc.Accounts[1]
	// A box without any Mythos login names none and asks for none (DESIGN A137).
	logins, _ := bob["logins"].(map[string]any)
	mythos, _ := logins["mythos"].(map[string]any)
	wantLogin := reporting.LoginNone
	if runtime.GOOS == "darwin" {
		wantLogin = reporting.LoginNotApplicable // macOS keeps no separate logins (DESIGN A100)
	}
	if bob["mythos"] != true || bob["mythosBy"] != "catalog" || bob["mythosLogin"] != nil || mythos["status"] != wantLogin || mythos["needed"] != nil {
		t.Fatalf("list row %v", bob)
	}
	if offered, _ := bob["offered"].([]any); len(offered) != 3 || offered[1] != "mythos" {
		t.Fatalf("offered %v", bob["offered"])
	}
	for _, form := range [][]string{{"mythos", "--disallow", "2"}, {"mythos", "--allow", "1"}, {"mythos", "--auto", "2"}, {"mythos", "--list"}, {"mythos"}} {
		code, out, errb := runCLI(t, form, false, false)
		want := "tycswap: error: tycswap " + strings.Join(form[:min(2, len(form))], " ") + " was removed: tycswap cvp shows what each account is offered, " +
			"tycswap models ID SET excludes a model, tycswap models ID --force mythos|fable|mythos,fable sets what is forced.\n"
		if code != 2 || out != "" || errb != want || list() != "2 catalog\n" {
			t.Fatalf("%v: exit %d out %q stderr %q, Mythos %q", form, code, out, errb, list())
		}
	}
	if code, _, errb := runCLI(t, []string{"models", "1", "--force", "mythos"}, false, false); code != 0 || list() != "1 forced\n2 catalog\n" {
		t.Fatalf("--force mythos: %d %q, Mythos %q", code, errb, list())
	}
	if code, out, _ := runCLI(t, []string{"cvp"}, false, false); code != 0 || !strings.Contains(out, "Mythos: yes, forced") || !strings.Contains(out, "Mythos: yes, offered") {
		t.Fatalf("cvp after the force:\n%s", out)
	}
	if code, _, errb := runCLI(t, []string{"models", "2", "--force", "mythos"}, false, false); code != 0 || list() != "1 forced\n2 catalog\n" {
		t.Fatalf("a redundant force: %d %q, Mythos %q", code, errb, list())
	}
	if code, out, _ := runCLI(t, []string{"models", "--list", "--json"}, false, false); code != 0 || strings.Count(out, `"forced"`) != 1 {
		t.Fatalf("models --list --json names a force only where it changes the answer:\n%s", out)
	}
	if code, _, errb := runCLI(t, []string{"models", "1", "--force", "none"}, false, false); code != 0 || list() != "2 catalog\n" {
		t.Fatalf("--force none: %d %q, Mythos %q", code, errb, list())
	}
	setRecord(t, sw, "2", store.MythosMarkKey, false)
	if list() != "2 catalog\n" {
		t.Fatalf("an earlier version's false took Account-2 off its catalog: %q", list())
	}
}

func TestCVPCommand(t *testing.T) {
	sw := catalogSwitcher(t)
	fake := useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &plainCatalog, "2": &mythosCatalog, "5": &plainCatalog})
	code, out, errb := runCLI(t, []string{"cvp"}, false, false)
	if code != 0 || errb != "" {
		t.Fatalf("cvp: %d %q", code, errb)
	}
	for _, want := range []string{"1  alice@example.com  CVP: not checked yet", "3  key@example.com    CVP: not checked (API-key account)", "Mythos: unknown"} {
		if !strings.Contains(out, want) {
			t.Errorf("cvp lacks %q:\n%s", want, out)
		}
	}
	if code, out, errb = runCLI(t, []string{"cvp", "--check", "bob@example.com"}, false, false); code != 0 || fake.take() != "2" {
		t.Fatalf("cvp --check bob: %d %q", code, errb)
	}
	if !strings.Contains(out, "2  bob@example.com  CVP: Defense Access, checked ") || !strings.Contains(out, ", offers fable mythos opus  Mythos: yes, offered") || strings.Contains(out, "alice") {
		t.Fatalf("cvp --check bob:\n%s", out)
	}
	if code, _, errb = runCLI(t, []string{"cvp", "--check"}, false, false); code != 0 || fake.take() != "1,2,5" {
		t.Fatalf("cvp --check: %d %q", code, errb)
	}
	// A failed check later shows beside the kept answer, with both ages.
	sw.Clk.(*clock.Fake).Advance(3 * time.Hour)
	fake.answers["2"] = nil
	if code, out, errb = runCLI(t, []string{"cvp", "--check", "2"}, false, false); code != 0 || fake.take() != "2" {
		t.Fatalf("cvp --check 2: %d %q", code, errb)
	}
	if !strings.Contains(out, "CVP: Defense Access, checked ") || !strings.Contains(out, " UTC (3h ago), offers fable mythos opus; last check failed ") ||
		!strings.Contains(out, " UTC (just now): model catalog: HTTP 503  Mythos: yes, offered") {
		t.Fatalf("a failed check after a grant:\n%s", out)
	}
	code, out, _ = runCLI(t, []string{"cvp", "--json"}, false, false)
	var doc struct {
		SchemaVersion int              `json:"schemaVersion"`
		Accounts      []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 || doc.SchemaVersion != 1 || len(doc.Accounts) != 4 {
		t.Fatalf("cvp --json: %d %v\n%s", code, err, out)
	}
	bob := doc.Accounts[1]
	if c, _ := bob["cvp"].(map[string]any); bob["mythos"] != true || bob["mythosBy"] != "catalog" || c["status"] != "granted" || c["tier"] != "Defense Access" {
		t.Fatalf("bob %v", bob)
	}
	if c, _ := doc.Accounts[2]["cvp"].(map[string]any); c["status"] != "unknown" || c["reason"] != "API-key account" {
		t.Fatalf("API key %v", doc.Accounts[2])
	}
	if c, _ := doc.Accounts[0]["cvp"].(map[string]any); c["status"] != "none" || doc.Accounts[0]["mythos"] != false {
		t.Fatalf("alice %v", doc.Accounts[0])
	}
	for _, step := range []struct {
		args  []string
		code  int
		inErr string
	}{
		{[]string{"cvp", "2"}, 2, "an account goes with --check"},
		{[]string{"cvp", "--check", "1", "2"}, 2, "unexpected argument: 2"},
		{[]string{"cvp", "--all"}, 2, "unrecognized option: --all"},
		{[]string{"cvp", "--check", "9"}, 1, ""},
	} {
		if code, _, errb := runCLI(t, step.args, false, false); code != step.code || !strings.Contains(errb, step.inErr) {
			t.Errorf("%v: %d %q", step.args, code, errb)
		}
	}
	if got := fake.take(); got != "" {
		t.Fatalf("a refused command checked %s", got)
	}
	if code, out, _ := runCLI(t, []string{"cvp", "--help"}, false, false); code != 0 || !strings.Contains(out, "cvp [--json] | --check [ID] [--json]") {
		t.Fatalf("help: %d %q", code, out)
	}
	// Without its Fable force account 1's catalog decides Fable, and cvp says
	// so, as fable --list did.
	if code, _, errb := runCLI(t, []string{"models", "1", "--force", "none"}, false, false); code != 0 {
		t.Fatalf("models --force none: %d %q", code, errb)
	}
	code, out, _ = runCLI(t, []string{"cvp"}, false, false)
	if code != 0 || !strings.Contains(out, "Fable: yes, offered") {
		t.Fatalf("cvp: %d\n%s", code, out)
	}
}

// add's check says what it found, and that another check held it off; an
// API-key account is not checked.
func TestCheckAfterAddSaysWhatItFound(t *testing.T) {
	sw := catalogSwitcher(t)
	fake := useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"2": &mythosCatalog})
	var out strings.Builder
	checkAddedAccount(sw, "1", &out)
	checkAddedAccount(sw, "2", &out)
	checkAddedAccount(sw, "3", &out)
	if got := fake.take(); got != "1,2" {
		t.Fatalf("asked %q", got)
	}
	want := "Model catalog of Account-1: unknown: model catalog: HTTP 503\nModel catalog of Account-2: CVP granted (Defense Access)\n"
	if out.String() != want {
		t.Fatalf("add said %q", out.String())
	}
	prev := cvpAddWait
	cvpAddWait = 10 * time.Millisecond
	t.Cleanup(func() { cvpAddWait = prev })
	release, ok := cvp.CheckLock(sw.BackupDir(), time.Second)
	if !ok {
		t.Fatal("check lock")
	}
	done := make(chan string)
	go func() {
		var held strings.Builder
		checkAddedAccount(sw, "5", &held)
		done <- held.String()
	}()
	said := <-done
	release()
	if said != "Model catalog of Account-5: not checked, another check is running; tycswap cvp --check 5 checks it\n" || fake.take() != "" {
		t.Fatalf("a held check: %q", said)
	}
}

// Both forms of add hand the stored account to the check.
func TestAddChecksTheAddedAccount(t *testing.T) {
	for _, mode := range []string{"current login", "new sign-in", "current login, --json"} {
		t.Run(mode, func(t *testing.T) {
			f := newLoginFixture(t)
			args := []string{"add"}
			if mode == "new sign-in" {
				args = append(args, "--login")
			} else {
				f.writeLive(t, "b@example.com", "test-access-b", "test-refresh-b")
			}
			asJSON := strings.HasSuffix(mode, "--json")
			if asJSON {
				args = append(args, "--json")
			}
			var checked []string
			prev := cvpAfterAdd
			cvpAfterAdd = func(_ *core.Switcher, num string, out io.Writer) {
				checked = append(checked, num)
				if out == nil {
					t.Error("human add got no output for its check")
				}
			}
			t.Cleanup(func() { cvpAfterAdd = prev })
			code, out, errb := f.run(t, append(args, "--slot", "4")...)
			if asJSON {
				// add takes no --json: it is refused before anything is stored
				// or checked, so no check can print into a JSON document.
				if code != 2 || out != "" || len(checked) != 0 || !strings.Contains(errb, "--json can only be used with") {
					t.Fatalf("add --json: %d %q %q, checked %v", code, out, errb, checked)
				}
				return
			}
			if code != 0 {
				t.Fatalf("add: %d %s %s", code, out, errb)
			}
			if strings.Join(checked, ",") != "4" {
				t.Fatalf("checked %v", checked)
			}
		})
	}
}

// A disabled account's catalog is checked too, and enable checks the account
// at once, as add does; disable checks nothing (DESIGN A138).
func TestDisabledAccountsAreChecked(t *testing.T) {
	sw := catalogSwitcher(t)
	fake := useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &plainCatalog, "2": &mythosCatalog, "5": &plainCatalog})
	setRecord(t, sw, "5", "disabled", true)
	cvpRound(context.Background(), sw)
	if got := fake.take(); got != "1,2,5" {
		t.Fatalf("the round checked %q, want the disabled account too", got)
	}
	if code, out, _ := runCLI(t, []string{"cvp"}, false, false); code != 0 || strings.Contains(out, "not checked (disabled)") || !strings.Contains(out, "5  ") {
		t.Fatalf("cvp:\n%s", out)
	}
	var checked []string
	prev := cvpAfterAdd
	cvpAfterAdd = func(_ *core.Switcher, num string, out io.Writer) {
		checked = append(checked, num)
		if out == nil {
			t.Error("enable's check got no output")
		}
	}
	t.Cleanup(func() { cvpAfterAdd = prev })
	if code, _, errb := runCLI(t, []string{"enable", "5"}, false, false); code != 0 {
		t.Fatalf("enable: %d %q", code, errb)
	}
	if code, _, errb := runCLI(t, []string{"disable", "2"}, false, false); code != 0 {
		t.Fatalf("disable: %d %q", code, errb)
	}
	if strings.Join(checked, ",") != "5" {
		t.Fatalf("checked %v, want enable's account only", checked)
	}
}

// The tray names Fable from the catalog and a grant beside the Mythos tag,
// as the list does.
func TestTrayCVPTag(t *testing.T) {
	sh, _, _ := newTestShell(t)
	claude := panelRow("claude", 1, "work", "", nil, nil, nil)
	unknown := panelRow("claude", 2, "home", "", nil, nil, nil)
	claude["mythos"], claude["cvp"] = true, map[string]any{"status": "granted", "tier": "Defense Access"}
	claude["fableCapable"], claude["fableBy"] = true, "catalog"
	unknown["cvp"], unknown["fableBy"] = map[string]any{"status": "unknown", "reason": "x"}, "catalog"
	p := sh.panelAt(panelState(claude, unknown), panelNow)
	if got := rowByID(t, p, "claude:1").Tag; got != "runs Fable · Mythos · CVP: Defense Access" {
		t.Fatalf("tag %q", got)
	}
	if got := rowByID(t, p, "claude:2").Tag; got != "" {
		t.Fatalf("unknown tag %q", got)
	}
	items := gaugeGroup([]map[string]any{claude}, nil, "all", "Accounts")
	if len(items) != 1 || !strings.Contains(items[0].Sub, "runs Fable · Mythos · CVP: Defense Access") {
		t.Fatalf("menu %+v", items)
	}
}
