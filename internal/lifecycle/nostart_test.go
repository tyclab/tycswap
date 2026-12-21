//go:build linux

package lifecycle

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tyclab/tycswap/internal/store"
)

const conversionLine = "Converted the start marks of"

// writeRoster writes sequence.json exactly as given and returns its bytes.
func writeRoster(t *testing.T, s *store.Store, accounts string) string {
	t.Helper()
	body := `{"activeAccountNumber": 1, "lastUpdated": "2026-07-17T08:00:00Z", "sequence": [1, 2, 3, 4], "accounts": {` + accounts + `}}`
	if err := os.WriteFile(s.SequenceFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return body
}

func rosterBytes(t *testing.T, s *store.Store) string {
	t.Helper()
	b, err := os.ReadFile(s.SequenceFile)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// conversionLines are the log lines about start marks.
func conversionLines(t *testing.T, s *store.Store) []string {
	t.Helper()
	raw, _ := os.ReadFile(filepath.Join(s.BackupDir(), "tycswap.log"))
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, conversionLine) {
			out = append(out, line)
		}
	}
	return out
}

// wantMarks checks the marks as read and as written: noStart on want alone
// (an API-key entry's mark is read as none) and startLogin on no entry.
func wantMarks(t *testing.T, s *store.Store, want []string) {
	t.Helper()
	data := readSeq(t, s)
	if got := store.NoStartNumbers(data); !reflect.DeepEqual(got, want) {
		t.Fatalf("marked %v, want %v", got, want)
	}
	if strings.Contains(rosterBytes(t, s), `"startLogin"`) {
		t.Fatalf("the written roster keeps a start mark:\n%s", rosterBytes(t, s))
	}
	for _, num := range want {
		if !rec(t, data, num).boolVal(store.NoStartKey) {
			t.Fatalf("Account-%s is not written with the no-start mark", num)
		}
	}
}

func wantConversionLog(t *testing.T, s *store.Store, accounts string) {
	t.Helper()
	lines := conversionLines(t, s)
	if accounts == "" {
		if len(lines) != 0 {
			t.Fatalf("log lines about start marks: %q", lines)
		}
		return
	}
	if len(lines) != 1 || !strings.Contains(lines[0], ": "+accounts+" carried startLogin") {
		t.Fatalf("log lines %q, want one naming %s", lines, accounts)
	}
}

const legacyRoster = `
	"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": true},
	"2": {"email": "b@example.com", "organizationUuid": ""},
	"3": {"email": "c@example.com", "organizationUuid": ""},
	"4": {"email": "d@example.com", "organizationUuid": "", "kind": "api_key", "noStart": true}`

func TestNoStartConversionWrittenByNextWriter(t *testing.T) {
	t.Run("Commands that do not write the roster", func(t *testing.T) {
		s := newStore(t)
		body := writeRoster(t, s, legacyRoster)
		data, err := s.SequenceMigrated()
		if err != nil {
			t.Fatal(err)
		}
		if got := store.NoStartNumbers(data); !reflect.DeepEqual(got, []string{"2", "3"}) {
			t.Fatalf("start --list reads %v", got)
		}
		if rosterBytes(t, s) != body {
			t.Fatal("a read rewrote the roster")
		}
		wantConversionLog(t, s, "")
	})

	t.Run("A list that fills a missing field", func(t *testing.T) {
		s := newStore(t)
		writeRoster(t, s, `
			"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": true},
			"2": {"email": "b@example.com"},
			"3": {"email": "c@example.com", "organizationUuid": ""}`)
		if _, err := s.SequenceMigrated(); err != nil {
			t.Fatal(err)
		}
		wantMarks(t, s, []string{"2", "3"})
		if !rec(t, readSeq(t, s), "2").has("organizationUuid") {
			t.Fatal("the missing field was not filled")
		}
		wantConversionLog(t, s, "Account-1")
		written := rosterBytes(t, s)
		if _, err := s.SequenceMigrated(); err != nil {
			t.Fatal(err)
		}
		if rosterBytes(t, s) != written {
			t.Fatal("a second list wrote the roster again")
		}
		wantConversionLog(t, s, "Account-1")
	})

	t.Run("The first command that writes", func(t *testing.T) {
		s := newStore(t)
		writeRoster(t, s, legacyRoster)
		if _, _, err := SetAlias(s, "3", "third"); err != nil {
			t.Fatal(err)
		}
		wantMarks(t, s, []string{"2", "3"})
		if rec(t, readSeq(t, s), "1").has(store.NoStartKey) {
			t.Fatal("the account that carried the start mark was marked")
		}
		wantConversionLog(t, s, "Account-1")
	})

	t.Run("The first writer changes a mark or removes an account", func(t *testing.T) {
		t.Run("allow", func(t *testing.T) {
			s := newStore(t)
			writeRoster(t, s, legacyRoster)
			if err := SetNoStart(s, "2", false); err != nil {
				t.Fatal(err)
			}
			wantMarks(t, s, []string{"3"})
			wantConversionLog(t, s, "Account-1")
		})
		t.Run("remove", func(t *testing.T) {
			s := newStore(t)
			writeRoster(t, s, legacyRoster)
			if err := RemoveAccount(s, "1", true); err != nil {
				t.Fatal(err)
			}
			if _, ok := readSeq(t, s).Accounts["1"]; ok {
				t.Fatal("Account-1 not removed")
			}
			wantMarks(t, s, []string{"2", "3"})
			wantConversionLog(t, s, "Account-1")
		})
	})

	t.Run("A roster whose start marks are all false", func(t *testing.T) {
		for _, tc := range []struct {
			name, accounts string
			want           []string
		}{
			{"without a no-start mark", `
				"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": false},
				"2": {"email": "b@example.com", "organizationUuid": ""}`, nil},
			{"with a valid OAuth no-start mark", `
				"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": false},
				"2": {"email": "b@example.com", "organizationUuid": "", "noStart": true},
				"3": {"email": "c@example.com", "organizationUuid": ""}`, []string{"2"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := newStore(t)
				writeRoster(t, s, tc.accounts)
				if got := store.NoStartNumbers(readSeq(t, s)); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("start --list reads %v before the write", got)
				}
				if _, _, err := SetAlias(s, "1", "first"); err != nil {
					t.Fatal(err)
				}
				wantMarks(t, s, tc.want)
				wantConversionLog(t, s, "")
			})
		}
	})

	t.Run("Only an API-key account carries a true start mark", func(t *testing.T) {
		s := newStore(t)
		writeRoster(t, s, `
			"1": {"email": "a@example.com", "organizationUuid": ""},
			"2": {"email": "b@example.com", "organizationUuid": ""},
			"3": {"email": "c@example.com", "organizationUuid": "", "kind": "api_key", "startLogin": true}`)
		if got := store.NoStartNumbers(readSeq(t, s)); got != nil {
			t.Fatalf("start --list reads %v before the write", got)
		}
		if _, _, err := SetAlias(s, "1", "first"); err != nil {
			t.Fatal(err)
		}
		wantMarks(t, s, nil)
		wantConversionLog(t, s, "")
	})

	t.Run("A roster carrying both a true OAuth no-start mark and a start mark", func(t *testing.T) {
		s := newStore(t)
		writeRoster(t, s, `
			"1": {"email": "a@example.com", "organizationUuid": "", "noStart": true},
			"2": {"email": "b@example.com", "organizationUuid": "", "startLogin": true},
			"3": {"email": "c@example.com", "organizationUuid": ""}`)
		if got := store.NoStartNumbers(readSeq(t, s)); !reflect.DeepEqual(got, []string{"1"}) {
			t.Fatalf("start --list reads %v before the write", got)
		}
		if _, _, err := SetAlias(s, "3", "third"); err != nil {
			t.Fatal(err)
		}
		wantMarks(t, s, []string{"1"})
		wantConversionLog(t, s, "")
	})

	t.Run("A second command that writes", func(t *testing.T) {
		s := newStore(t)
		writeRoster(t, s, legacyRoster)
		if _, _, err := SetAlias(s, "3", "third"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := SetAlias(s, "2", "second"); err != nil {
			t.Fatal(err)
		}
		wantMarks(t, s, []string{"2", "3"})
		if err := SetNoStart(s, "1", true); err != nil {
			t.Fatal(err)
		}
		wantMarks(t, s, []string{"1", "2", "3"})
		wantConversionLog(t, s, "Account-1")
	})
}

func TestSetNoStart(t *testing.T) {
	t.Run("Marking by alias", func(t *testing.T) {
		s := newStore(t)
		writeRoster(t, s, `
			"1": {"email": "a@example.com", "organizationUuid": "", "alias": "work", "disabled": true, "futureField": {"retained": true}},
			"2": {"email": "b@example.com", "organizationUuid": ""}`)
		if err := SetNoStart(s, "WORK", true); err != nil {
			t.Fatal(err)
		}
		r := rec(t, readSeq(t, s), "1")
		if !r.boolVal(store.NoStartKey) || !r.boolVal("disabled") || r.str("alias") != "work" || !r.has("futureField") {
			t.Fatalf("entry after marking: %+v", r.vals)
		}
		wantMarks(t, s, []string{"1"})
		if err := SetNoStart(s, "work", false); err != nil {
			t.Fatal(err)
		}
		if r := rec(t, readSeq(t, s), "1"); r.has(store.NoStartKey) || !r.boolVal("disabled") || r.str("alias") != "work" || !r.has("futureField") {
			t.Fatalf("entry after allowing: %+v", r.vals)
		}
	})

	// A start mark of an earlier version and an entry without its
	// organization field: a write would convert and fill both.
	const unwritten = `
		"1": {"email": "a@example.com", "organizationUuid": "", "startLogin": true},
		"2": {"email": "b@example.com"},
		"3": {"email": "c@example.com", "organizationUuid": ""},
		"4": {"email": "d@example.com", "organizationUuid": "", "kind": "api_key"}`

	t.Run("Repeating the command", func(t *testing.T) {
		s := newStore(t)
		body := writeRoster(t, s, unwritten)
		if err := SetNoStart(s, "1", false); err != nil {
			t.Fatalf("allowing an unmarked account: %v", err)
		}
		if err := SetNoStart(s, "c@example.com", true); err != nil {
			t.Fatalf("marking a marked account: %v", err)
		}
		if rosterBytes(t, s) != body {
			t.Fatalf("a repeated command rewrote the roster:\n%s", rosterBytes(t, s))
		}
		wantConversionLog(t, s, "")
	})

	t.Run("An unknown account", func(t *testing.T) {
		s := newStore(t)
		body := writeRoster(t, s, unwritten)
		for _, id := range []string{"9", "nobody@example.com", "nobody"} {
			for _, marked := range []bool{true, false} {
				if err := SetNoStart(s, id, marked); err == nil {
					t.Fatalf("SetNoStart(%q, %v) accepted an unknown account", id, marked)
				}
			}
		}
		if rosterBytes(t, s) != body {
			t.Fatal("a refused command rewrote the roster")
		}
		wantConversionLog(t, s, "")
	})

	t.Run("An API-key account", func(t *testing.T) {
		s := newStore(t)
		body := writeRoster(t, s, unwritten)
		for _, marked := range []bool{true, false} {
			err := SetNoStart(s, "4", marked)
			if err == nil || !strings.Contains(err.Error(), "an API-key account starts no session") {
				t.Fatalf("SetNoStart(4, %v) = %v", marked, err)
			}
		}
		if rosterBytes(t, s) != body {
			t.Fatal("a refused command rewrote the roster")
		}
		wantConversionLog(t, s, "")
	})
}

func TestNoStartBelongsToTheEntry(t *testing.T) {
	const live = `{"claudeAiOauth":{"accessToken":"fake","refreshToken":"fake-refresh"}}`
	t.Run("Removed and added again", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(2), switchable("1", "a@example.com"), switchable("2", "b@example.com"))
		if err := SetNoStart(s, "1", true); err != nil {
			t.Fatal(err)
		}
		if err := RemoveAccount(s, "1", true); err != nil {
			t.Fatal(err)
		}
		seedLiveLogin(t, s, "a@example.com", "", "", "", live)
		if err := AddAccount(s, nil, true, nil); err != nil {
			t.Fatal(err)
		}
		data := readSeq(t, s)
		num := s.FindAccountSlot(data, "a@example.com", "")
		if num == "" {
			t.Fatal("account not added again")
		}
		if rec(t, data, num).has(store.NoStartKey) {
			t.Fatalf("the new entry carries the mark: %s", data.Accounts[num])
		}
	})

	t.Run("Signed in again", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(2), switchable("1", "a@example.com"), switchable("2", "b@example.com"))
		if err := SetNoStart(s, "1", true); err != nil {
			t.Fatal(err)
		}
		seedLiveLogin(t, s, "a@example.com", "", "", "", live)
		if err := AddAccount(s, nil, true, nil); err != nil {
			t.Fatal(err)
		}
		wantMarks(t, s, []string{"1"})
	})
}

// A new account carries no mark, whatever the others carry, and adding it
// beside a marked account names it and tycswap start --disallow.
func TestNoStartNewAccount(t *testing.T) {
	const live = `{"claudeAiOauth":{"accessToken":"fake","refreshToken":"fake-refresh"}}`
	t.Run("Added beside marked accounts", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(1), acct{num: "1", email: "a@example.com", noStart: true}, acct{num: "2", email: "b@example.com", noStart: true})
		seedLiveLogin(t, s, "c@example.com", "", "", "", live)
		added, err := SaveLogin(s, LiveLogin, nil, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		if rec(t, readSeq(t, s), added.Number).has(store.NoStartKey) {
			t.Fatalf("Account-%s was added with the mark", added.Number)
		}
		want := "Account-" + added.Number + " may start sessions"
		if !strings.Contains(added.NoStartHint, want) || !strings.Contains(added.NoStartHint, "tycswap start --disallow "+added.Number) {
			t.Fatalf("hint %q", added.NoStartHint)
		}
	})
	t.Run("No marks exist", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(1), acct{num: "1", email: "a@example.com"})
		seedLiveLogin(t, s, "c@example.com", "", "", "", live)
		added, err := SaveLogin(s, LiveLogin, nil, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		if added.NoStartHint != "" {
			t.Fatalf("hint without marks: %q", added.NoStartHint)
		}
	})
	t.Run("Signed in again", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(1), switchable("1", "a@example.com"), acct{num: "2", email: "b@example.com", noStart: true})
		seedLiveLogin(t, s, "a@example.com", "", "", "", live)
		added, err := SaveLogin(s, LiveLogin, nil, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		if added.NoStartHint != "" {
			t.Fatalf("hint for an account in the roster: %q", added.NoStartHint)
		}
	})
	t.Run("Setup token beside marked accounts", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(1), acct{num: "1", email: "a@example.com", noStart: true})
		out := captureOut(t)
		hint, err := AddTokenNoting(s, "sk-ant-oat01-SOME-TOKEN", "", sp("c@example.com"), nil, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := out.String(); strings.Count(got, "tycswap start --disallow 2") != 1 || !strings.Contains(got, "Account-2 may start sessions") {
			t.Fatalf("output %q", got)
		}
		// The dashboard shows the same line.
		if !strings.Contains(out.String(), hint) || !strings.Contains(hint, "start --disallow 2") {
			t.Fatalf("noted %q", hint)
		}
	})
	t.Run("API key beside marked accounts", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(1), acct{num: "1", email: "a@example.com", noStart: true})
		out := captureOut(t)
		if err := AddAccountFromToken(s, "sk-ant-api03-VERBATIM-KEY-VALUE", nil, nil, true); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "start --disallow") {
			t.Fatalf("an API-key account takes no mark, output %q", out.String())
		}
	})
	t.Run("Setup token without marks", func(t *testing.T) {
		s := newStore(t)
		seed(t, s, ip(1), acct{num: "1", email: "a@example.com"})
		out := captureOut(t)
		if err := AddAccountFromToken(s, "sk-ant-oat01-SOME-TOKEN", sp("c@example.com"), nil, true); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "start --disallow") {
			t.Fatalf("hint without marks: %q", out.String())
		}
	})
}
