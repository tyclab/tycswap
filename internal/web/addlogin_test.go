//go:build linux

package web

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// A new login becomes the active account and the answer names it.
func TestAddCurrentLogin_NewAccount(t *testing.T) {
	h := newHarness(t)
	h.fa.mu.Lock()
	h.fa.addResult = AddLoginResult{Number: "4", Email: "dave@example.com"}
	h.fa.mu.Unlock()
	resp := h.post("/api/accounts/add")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, readBody(t, resp))
	}
	res := decodeJSON(t, resp)["result"].(map[string]any)
	if res["number"] != "4" || res["email"] != "dave@example.com" || res["refreshed"] != false {
		t.Errorf("result %v", res)
	}
}

// A login that is one of the accounts already is refreshed, and says so.
func TestAddCurrentLogin_Refreshed(t *testing.T) {
	h := newHarness(t)
	h.fa.mu.Lock()
	h.fa.addResult = AddLoginResult{Number: "1", Email: "alice@example.com", Refreshed: true}
	h.fa.mu.Unlock()
	res, err := h.s.AddCurrentLogin()
	if err != nil {
		t.Fatal(err)
	}
	if !res.Refreshed || res.Number != "1" || res.Email != "alice@example.com" {
		t.Errorf("result %+v, want the active account refreshed", res)
	}
}

// Without a live login there is nothing to add: the dashboard says what the
// tray says, and nothing is tried.
func TestAddCurrentLogin_NoLogin(t *testing.T) {
	h := newHarness(t)
	h.setLogin("", false)
	resp := h.post("/api/accounts/add")
	body := string(readBody(t, resp))
	if resp.StatusCode != http.StatusInternalServerError || !strings.Contains(body, "Claude Code has no subscription login on this computer.") {
		t.Errorf("status %d: %s", resp.StatusCode, body)
	}
	for _, c := range h.fa.Calls() {
		if c == "SaveCurrentLogin()" {
			t.Errorf("SaveCurrentLogin ran without a login: %v", h.fa.Calls())
		}
	}
	if _, err := h.s.AddCurrentLogin(); !errors.Is(err, ErrNoLogin) {
		t.Errorf("AddCurrentLogin = %v, want ErrNoLogin", err)
	}
}
