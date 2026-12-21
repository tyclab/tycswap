//go:build linux

package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestAccountSetupUsesAuthenticatedFixedAction(t *testing.T) {
	calls := 0
	h := newHarness(t, func(_ *harness, d *Deps) { d.AccountSetup = func(string) error { calls++; return nil } })
	resp := h.postJSON("/api/accounts/setup", map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d: %s", resp.StatusCode, readBody(t, resp))
	}
	resp.Body.Close()
	if calls != 1 {
		t.Fatal(calls)
	}
	resp = h.postJSON("/api/accounts/setup", map[string]any{"command": "arbitrary command"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatal(resp.StatusCode)
	}
	resp.Body.Close()
	if calls != 1 {
		t.Fatal("unknown input launched a process")
	}
}

func TestAccountSetupReportsUnavailableDesktop(t *testing.T) {
	h := newHarness(t, func(_ *harness, d *Deps) {
		d.AccountSetup = func(string) error { return fmt.Errorf("no desktop terminal") }
	})
	resp := h.postJSON("/api/accounts/setup", map[string]any{})
	if resp.StatusCode != http.StatusServiceUnavailable || decodeError(t, resp) != "no desktop terminal" {
		t.Fatal("missing terminal was not reported")
	}
}

func TestAccountSetupOnlyAcceptsFixedMenuSections(t *testing.T) {
	var got string
	h := newHarness(t, func(_ *harness, d *Deps) {
		d.AccountSetup = func(section string) error { got = section; return nil }
	})
	for _, section := range []string{"main", "add", "manage", "groups", "transfer", "", "main; echo unsafe", "--help"} {
		got = ""
		resp := h.postJSON("/api/accounts/setup", map[string]any{"section": section})
		resp.Body.Close()
		if ValidMenuSection(section) {
			if resp.StatusCode != http.StatusOK || got != section {
				t.Fatalf("%q did not reach menu: %d %q", section, resp.StatusCode, got)
			}
		} else if resp.StatusCode != http.StatusBadRequest || got != "" {
			t.Fatalf("invalid section reached launcher: %q", section)
		}
	}
}

// A sign-in section opens the sign-in walk, of every account or of account
// N, and says so; any other text after login: is refused.
func TestAccountSetupOpensTheSignIn(t *testing.T) {
	var got string
	h := newHarness(t, func(_ *harness, d *Deps) {
		d.AccountSetup = func(section string) error { got = section; return nil }
	})
	for section, command := range map[string]string{"login": "[login]", "login:12": "[login 12]"} {
		got = ""
		resp := h.postJSON("/api/accounts/setup", map[string]any{"section": section})
		var body struct{ Message string }
		if err := json.Unmarshal(readBody(t, resp), &body); err != nil {
			t.Fatal(err)
		}
		if got != section || body.Message != "Sign-in opened in a terminal." || fmt.Sprint(SetupCommand(section)) != command {
			t.Fatalf("%q: reached %q, message %q, command %q", section, got, body.Message, SetupCommand(section))
		}
	}
	for _, section := range []string{"login:", "login:x", "login:1 2", "login:1234567", "logins"} {
		got = ""
		resp := h.postJSON("/api/accounts/setup", map[string]any{"section": section})
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest || got != "" {
			t.Fatalf("invalid section %q reached the launcher (%d)", section, resp.StatusCode)
		}
	}
	if fmt.Sprint(SetupCommand("add")) != "[menu add]" {
		t.Fatalf("a menu section runs %q", SetupCommand("add"))
	}
}

func TestAccountSetupTargetsOneDesktopAndDoesNotReplay(t *testing.T) {
	h := newHarness(t, func(_ *harness, d *Deps) {
		d.AccountSetup = func(string) error { t.Error("launched on headless server"); return nil }
	})
	browser, stopBrowser := h.s.hub.subscribe(false)
	defer stopBrowser()
	first, stopFirst := h.s.hub.subscribe(false, true)
	second, stopSecond := h.s.hub.subscribe(false, true)
	resp := h.postJSON("/api/accounts/setup", map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	resp.Body.Close()
	count := 0
	for _, ch := range []<-chan event{first, second} {
		select {
		case ev := <-ch:
			if ev.name != "account-setup" {
				t.Fatal(ev.name)
			}
			count++
		default:
		}
	}
	if count != 1 {
		t.Fatalf("targeted %d desktops", count)
	}
	select {
	case <-browser:
		t.Fatal("sent setup to browser")
	default:
	}
	stopFirst()
	stopSecond()
	newDesktop, stopNew := h.s.hub.subscribe(false, true)
	defer stopNew()
	select {
	case <-newDesktop:
		t.Fatal("replayed setup after reconnect")
	default:
	}
}

// A sign-in handed to the tray says it is a sign-in, a menu section a menu.
func TestAccountSetupInTheTraySaysWhatItOpens(t *testing.T) {
	h := newHarness(t, func(_ *harness, d *Deps) {
		d.AccountSetup = func(string) error { t.Error("launched on headless server"); return nil }
	})
	desktop, stop := h.s.hub.subscribe(false, true)
	defer stop()
	for section, want := range map[string]string{
		"add":     "Menu requested in the tray. Continue in the terminal window.",
		"login":   "Sign-in requested in the tray. Continue in the terminal window.",
		"login:3": "Sign-in requested in the tray. Continue in the terminal window.",
	} {
		resp := h.postJSON("/api/accounts/setup", map[string]any{"section": section})
		var body struct{ Message string }
		if err := json.Unmarshal(readBody(t, resp), &body); err != nil || body.Message != want {
			t.Fatalf("%q: message %q (%v), want %q", section, body.Message, err, want)
		}
		<-desktop
	}
}
