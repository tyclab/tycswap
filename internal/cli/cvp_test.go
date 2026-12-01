// Tests for the model catalog check and Mythos from it (DESIGN A136).
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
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

// A catalog that offers Mythos makes an account run Mythos everywhere the
// mark is read; --disallow decides against it and --auto gives it back.
func TestCatalogMythosUntilTheOperatorSaysOtherwise(t *testing.T) {
	sw := catalogSwitcher(t)
	useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &plainCatalog, "2": &mythosCatalog, "5": &plainCatalog})
	cvpRound(context.Background(), sw)
	list := func() string {
		t.Helper()
		code, out, errb := runCLI(t, []string{"mythos", "--list"}, false, false)
		if code != 0 {
			t.Fatalf("mythos --list: %d %q", code, errb)
		}
		return out
	}
	if got := list(); got != "2\n" || !anyMythosMark(sw) {
		t.Fatalf("mythos --list = %q", got)
	}
	code, out, _ := runCLI(t, []string{"list", "--json"}, false, false)
	var doc struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 || len(doc.Accounts) < 2 {
		t.Fatalf("list --json: %d %v %q", code, err, out)
	}
	bob := doc.Accounts[1]
	if login, _ := bob["mythosLogin"].(map[string]any); bob["mythos"] != true || bob["mythosBy"] != "catalog" || login["status"] != "sign in again" {
		t.Fatalf("list row %v", bob)
	}
	if offered, _ := bob["offered"].([]any); len(offered) != 3 || offered[1] != "mythos" {
		t.Fatalf("offered %v", bob["offered"])
	}
	if code, _, errb := runCLI(t, []string{"mythos", "--disallow", "2"}, false, false); code != 0 || list() != "" {
		t.Fatalf("--disallow: %d %q, list %q", code, errb, list())
	}
	if code, _, errb := runCLI(t, []string{"mythos", "--auto", "2"}, false, false); code != 0 || list() != "2\n" {
		t.Fatalf("--auto: %d %q, list %q", code, errb, list())
	}
	data, _ := sw.ReadSequence()
	if _, set := store.MythosMarkFrom(data, "2"); set {
		t.Fatal("--auto left an explicit mark")
	}
}

func TestCVPCommand(t *testing.T) {
	sw := catalogSwitcher(t)
	fake := useFakeCatalog(t, sw, map[string]*oauth.ModelCatalog{"1": &plainCatalog, "2": &mythosCatalog, "5": &plainCatalog})
	code, out, errb := runCLI(t, []string{"cvp"}, false, false)
	if code != 0 || errb != "" {
		t.Fatalf("cvp: %d %q", code, errb)
	}
	for _, want := range []string{"1  alice@example.com  CVP: not checked yet", "3  key@example.com    CVP: not checked (API-key account)", "Mythos: no"} {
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
	// Without its Fable mark account 1's catalog decides Fable, and says so.
	if code, _, errb := runCLI(t, []string{"fable", "--disallow", "1"}, false, false); code != 0 {
		t.Fatalf("fable --disallow: %d %q", code, errb)
	}
	code, out, _ = runCLI(t, []string{"fable", "--list"}, false, false)
	if code != 0 || !strings.Contains(out, "Fable: yes, model catalog") {
		t.Fatalf("fable --list: %d\n%s", code, out)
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
	for _, mode := range []string{"current login", "new sign-in"} {
		t.Run(mode, func(t *testing.T) {
			f := newLoginFixture(t)
			args := []string{"add"}
			if mode == "new sign-in" {
				args = append(args, "--login")
			} else {
				f.writeLive(t, "b@example.com", "test-access-b", "test-refresh-b")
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
			if code, out, errb := f.run(t, append(args, "--slot", "4")...); code != 0 {
				t.Fatalf("add: %d %s %s", code, out, errb)
			}
			if strings.Join(checked, ",") != "4" {
				t.Fatalf("checked %v", checked)
			}
		})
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
