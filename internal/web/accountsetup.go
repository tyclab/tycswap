package web

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (s *Server) handleAccountSetup(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if !decodeBody(w, r, &body) {
		return
	}
	section := "add"
	if raw, ok := body["section"]; ok {
		section = ""
		if json.Unmarshal(raw, &section) != nil {
			writeError(w, http.StatusBadRequest, "invalid menu section")
			return
		}
		delete(body, "section")
	}
	if len(body) != 0 || !ValidMenuSection(section) {
		writeError(w, http.StatusBadRequest, "choose add, manage, transfer, main, login or login:N")
		return
	}
	signIn := SetupCommand(section)[0] == "login"
	if s.hub.requestAccountSetup(section) {
		message := "Menu requested in the tray. Continue in the terminal window."
		if signIn {
			message = "Sign-in requested in the tray. Continue in the terminal window."
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": message})
		return
	}
	if unavailable(w, s.d.AccountSetup != nil, "account setup") {
		return
	}
	if err := s.d.AccountSetup(section); err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	message := "Interactive menu opened in a terminal."
	if signIn {
		message = "Sign-in opened in a terminal."
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": message})
}

// ValidMenuSection: section names a terminal the setup opens: a menu
// section, or "login" and "login:N", the sign-in walk of every account or
// of account N (DESIGN A137).
func ValidMenuSection(section string) bool {
	switch section {
	case "main", "add", "manage", "transfer", "login":
		return true
	}
	num, ok := strings.CutPrefix(section, "login:")
	if !ok || num == "" || len(num) > 6 {
		return false
	}
	for _, c := range num {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// SetupCommand is the tycswap command a setup terminal runs for a valid
// section: "menu <section>", "login" or "login N".
func SetupCommand(section string) []string {
	if section == "login" {
		return []string{"login"}
	}
	if num, ok := strings.CutPrefix(section, "login:"); ok {
		return []string{"login", num}
	}
	return []string{"menu", section}
}

// One connected desktop receives the request; reconnects never replay it.
func (h *hub) requestAccountSetup(section string) bool {
	data, _ := json.Marshal(map[string]string{"section": section})
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch, subscriber := range h.subs {
		if !subscriber.accountSetup {
			continue
		}
		select {
		case ch <- event{name: "account-setup", data: data}:
			return true
		default:
		}
	}
	return false
}
