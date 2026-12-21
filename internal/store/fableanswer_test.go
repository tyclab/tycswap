//go:build linux

package store

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/cvp"
)

// unreadableLogins is a credential store whose logins cannot be read; it
// counts who asked.
type unreadableLogins struct {
	credstore.Store
	reads int
}

func (c *unreadableLogins) ReadBackup(_, _ string) (string, error) {
	c.reads++
	return "", errors.New("unreadable")
}

func (c *unreadableLogins) ReadActive() (string, error) {
	c.reads++
	return "", errors.New("unreadable")
}

// The one answer, a row per scenario of the requirements "One answer says
// whether an account runs Fable" and "The Fable answer reads no stored login",
// each with a stored login that names another plan and with an unreadable one,
// on the default scope and on the Fable scope.
func TestFableAnswer(t *testing.T) {
	const with, without = "claude-fable-5-1", "claude-opus-5-5"
	planned := func(plan string) string {
		return `{"oauthAccount":{"emailAddress":"one@example.com","organizationUuid":"org-1","planDisplayName":"` + plan + `"}}`
	}
	yes := func(by, plan string) FableAnswer { return FableAnswer{Capable: true, By: by, Plan: plan} }
	no := func(by, plan string) FableAnswer { return FableAnswer{By: by, Plan: plan} }
	for _, tc := range []struct {
		name        string
		fields      string // of the roster entry, beside its identity
		model       string // the model the known model list offers, "" for no known list
		live, saved string // the live and the saved configuration
		login       string // the plan the stored login names
		want        FableAnswer
	}{
		{name: "1, an API-key account", fields: `,"kind":"api_key","plan":"Max","fableContinue":true`, model: with, login: "max", want: no(FableAPIKey, "")},
		{name: "2, the list offers Fable", fields: `,"plan":"Pro"`, model: with, login: "pro", want: yes(FableByCatalog, "Pro")},
		{name: "2, the list offers Fable, forced", fields: `,"plan":"Pro","fableContinue":true`, model: with, login: "pro", want: yes(FableByCatalog, "Pro")},
		{name: "3, the list offers none, forced", fields: `,"plan":"Max","fableContinue":true`, model: without, login: "max", want: yes(FableByForced, "Max")},
		{name: "4, the list offers none", fields: `,"plan":"Max"`, model: without, login: "max", want: no(FableByCatalog, "Max")},
		{name: "5, the plan Max", fields: `,"plan":"Max"`, login: "pro", want: yes(FableByPlan, "Max")},
		{name: "5, the plan max_20x", fields: `,"plan":"max_20x"`, login: "pro", want: yes(FableByPlan, "max_20x")},
		{name: "5, the plan Ultra, forced", fields: `,"plan":"Ultra","fableContinue":true`, login: "pro", want: yes(FableByPlan, "Ultra")},
		{name: "6, the plan Pro, forced", fields: `,"plan":"Pro","fableContinue":true`, login: "max", want: yes(FableByForced, "Pro")},
		{name: "6, no plan, forced", fields: `,"plan":"","fableContinue":true`, login: "max", want: yes(FableByForced, "")},
		{name: "7, the plan Pro", fields: `,"plan":"Pro"`, login: "max", want: no(FableByPlan, "Pro")},
		{name: "7, the plan Free", fields: `,"plan":"Free"`, login: "max", want: no(FableByPlan, "Free")},
		{name: "8, a plan of another name", fields: `,"plan":"Team"`, login: "max", want: no(FableUnknown, "Team")},
		{name: "the plan comes from the roster", fields: `,"plan":"Ultra"`, live: planned("Pro"), saved: planned("Pro"), login: "pro", want: yes(FableByPlan, "Ultra")},
		{name: "an entry with an empty plan", fields: `,"plan":""`, live: planned("Max"), saved: planned("Max"), login: "max", want: no(FableUnknown, "")},
		{name: "no plan field, the live configuration", live: planned("Ultra"), saved: planned("Pro"), login: "pro", want: yes(FableByPlan, "Ultra")},
		{name: "no plan field, the saved configuration", live: `{"oauthAccount":{"emailAddress":"two@example.com","planDisplayName":"Pro"}}`, saved: planned("Max"), login: "pro", want: yes(FableByPlan, "Max")},
		{name: "no plan field, the live configuration of another organization", live: `{"oauthAccount":{"emailAddress":"one@example.com","organizationUuid":"org-2","planDisplayName":"Ultra"}}`, login: "max", want: no(FableUnknown, "")},
		{name: "no plan field, no configuration names one", login: "max", want: no(FableUnknown, "")},
	} {
		for _, unreadable := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, unreadable login %v", tc.name, unreadable), func(t *testing.T) {
				s := fableFreshStore(t)
				writeSequenceRaw(t, s, `{"activeAccountNumber":1,"sequence":[1],"accounts":{"1":{"email":"one@example.com","organizationUuid":"org-1"`+tc.fields+`}}}`)
				if err := s.Creds.WriteBackup("1", "one@example.com", `{"claudeAiOauth":{"accessToken":"at-1","refreshToken":"rt-1","subscriptionType":"`+tc.login+`"}}`); err != nil {
					t.Fatal(err)
				}
				if tc.live != "" {
					writeGlobalConfig(t, s, tc.live)
				}
				if tc.saved != "" {
					writeBackupConfig(t, s, "1", "one@example.com", tc.saved)
				}
				data, err := s.ReadSequence()
				if err != nil {
					t.Fatal(err)
				}
				if tc.model != "" {
					if _, err := cvp.Record(s.BackupDir(), CVPKey(data, "1"), cvp.Result{Status: cvp.None, Models: []string{tc.model}, CheckedAt: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}); err != nil {
						t.Fatal(err)
					}
				}
				logins := &unreadableLogins{Store: s.Creds}
				if unreadable {
					s.Creds = logins
				}
				for scope, view := range map[string]*Store{"default": s, "one read": s.OneRead(), "Fable": s.ForFable()} {
					if got := view.FableEntitlement(data, "1"); got != tc.want {
						t.Errorf("%s scope: %+v, want %+v", scope, got, tc.want)
					}
					if got := view.FableCapable("1"); got != tc.want.Capable {
						t.Errorf("%s scope: FableCapable = %v, want %v", scope, got, tc.want.Capable)
					}
				}
				if logins.reads != 0 {
					t.Errorf("%d reads of a stored login", logins.reads)
				}
			})
		}
	}
}

// One read operation reads each configuration's plan once, so two questions of
// one list or dashboard build cannot differ; Fresh and a store outside a read
// operation see a change at once.
func TestOneReadKeepsTheFableAnswer(t *testing.T) {
	const live, saved = "one@example.com", "two@example.com"
	config := func(email, plan string) string {
		return `{"oauthAccount":{"emailAddress":"` + email + `","organizationUuid":"org-1","planDisplayName":"` + plan + `"}}`
	}
	s := fableFreshStore(t)
	writeSequenceRaw(t, s, `{"activeAccountNumber":1,"sequence":[1,2],"accounts":{"1":{"email":"`+live+`","organizationUuid":"org-1"},"2":{"email":"`+saved+`","organizationUuid":"org-1"}}}`)
	data, err := s.ReadSequence()
	if err != nil {
		t.Fatal(err)
	}
	write := func(plan string) {
		writeGlobalConfig(t, s, config(live, plan))
		writeBackupConfig(t, s, "2", saved, config(saved, plan))
	}
	for name, view := range map[string]*Store{"one read": s.OneRead(), "dashboard": s.DashboardRead()} {
		write("Ultra")
		for _, num := range []string{"1", "2"} {
			if a := view.FableEntitlement(data, num); !a.Capable || a.Plan != "Ultra" {
				t.Fatalf("%s, Account-%s: %+v", name, num, a)
			}
		}
		write("Pro")
		for _, num := range []string{"1", "2"} {
			if a := view.ForFable().FableEntitlement(data, num); !a.Capable || a.Plan != "Ultra" {
				t.Errorf("%s, Account-%s asked again: %+v, want the first answer", name, num, a)
			}
			for after, now := range map[string]*Store{"fresh": view.Fresh(), "a store of its own": s} {
				if a := now.FableEntitlement(data, num); a.Capable || a.Plan != "Pro" {
					t.Errorf("%s, Account-%s, %s: %+v, want the plan Pro", name, num, after, a)
				}
			}
		}
	}
}
