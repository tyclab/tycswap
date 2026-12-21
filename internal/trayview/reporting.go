package trayview

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/termsafe"
)

const (
	ProviderClaude = "claude"
	ProviderCodex  = "codex"
	ProviderAgy    = "agy"
)

const (
	LineageDefault = "default"
	LineageFable   = "fable"
	LineageMythos  = "mythos"
)

const (
	LoginOK          = "ok"
	LoginInUse       = "in use"
	LoginNone        = "none"
	LoginSignInAgain = "sign in again"
	FableLoginOK     = "ok"
)

const OverShareMarker = "over Opus share"

type LoginState struct {
	Lineage    string    `json:"-"`
	Status     string    `json:"status"`
	Needed     bool      `json:"needed,omitempty"`
	Offered    bool      `json:"-"`
	SignInEnds time.Time `json:"signInEnds,omitzero"`
}

func (l LoginState) Ending() bool {
	return l.Needed && (l.Status == LoginOK || l.Status == LoginInUse)
}

type AccountLogins struct {
	Default LoginState `json:"default"`
	Fable   LoginState `json:"fable"`
	Mythos  LoginState `json:"mythos"`
}

func (a AccountLogins) Each() []LoginState { return []LoginState{a.Default, a.Fable, a.Mythos} }

func (a AccountLogins) Needed() []LoginState {
	return slices.DeleteFunc(a.Each(), func(l LoginState) bool { return !l.Needed })
}

func (a AccountLogins) Of(lineage string) LoginState {
	switch lineage {
	case LineageFable:
		return a.Fable
	case LineageMythos:
		return a.Mythos
	}
	return a.Default
}

func LineageName(lineage string) string {
	switch lineage {
	case LineageFable:
		return "Fable login"
	case LineageMythos:
		return "Mythos login"
	}
	return "default login"
}

func (l LoginState) Label() string {
	name := LineageName(l.Lineage)
	if l.Ending() {
		return name + ": sign-in ends " + l.EndClock()
	}
	switch l.Status {
	case LoginOK:
		return name
	case LoginInUse, LoginSignInAgain:
		return name + ": " + l.Status
	case LoginNone:
		return "no " + name
	}
	return ""
}

func (l LoginState) EndClock() string { return l.SignInEnds.Local().Format("Jan 2 15:04") }

func (l LoginState) Shown() bool {
	switch l.Status {
	case LoginOK, LoginInUse, LoginSignInAgain:
		return true
	case LoginNone:
		return l.Needed
	}
	return false
}

func (l LoginState) Remedy(num string) string {
	if l.Status != LoginNone && l.Status != LoginSignInAgain && !l.Ending() {
		return ""
	}
	if !l.Needed {
		return LoginRemedy([]string{num}) + " --lineage " + l.Lineage
	}
	return LoginRemedy([]string{num})
}

func LoginRemedy(nums []string) string {
	nums = slices.Compact(slices.Clone(nums))
	if len(nums) == 1 {
		return "tycswap login " + nums[0]
	}
	return "tycswap login"
}

type MythosLogin struct {
	ChoiceNote string    `json:"-"`
	Live       bool      `json:"live"`
	Status     string    `json:"status"`
	Selectable bool      `json:"selectable"`
	SignInEnds time.Time `json:"-"`
}

func (l *MythosLogin) Label() string {
	if l == nil {
		return ""
	}
	state := LoginState{Lineage: LineageMythos, Status: l.Status}
	switch {
	case l.Status == FableLoginOK && l.Live:
		state.Status = LoginInUse
	case l.Status == "":
		return "Mythos login: unavailable"
	}
	if label := state.Label(); label != "" {
		return label
	}
	return "Mythos login: " + l.Status
}

// MythosLoginLine formats both the local snapshot and one received over JSON.
func MythosLoginLine(obj map[string]any) string {
	if obj == nil {
		return ""
	}
	var summary struct {
		Number          *int
		Email           string
		CountedWindows  []string
		AtLimit         bool
		LimitingWindows []string
		ResetClock      string
		LinkedSessions  *int
		Reason          string
		ChoiceNote      string
	}
	raw, err := json.Marshal(obj)
	if err != nil || json.Unmarshal(raw, &summary) != nil {
		return "Mythos login: unreadable summary"
	}
	head := "Mythos login: "
	if summary.Number == nil {
		if summary.Reason != "" {
			return head + termsafe.Strip(summary.Reason)
		}
		if _, present := obj["number"]; !present {
			return head + "selection unavailable"
		}
		return head + "none selected"
	}
	parts := []string{fmt.Sprintf("Account-%d (%s)", *summary.Number, termsafe.Strip(summary.Email))}
	if len(summary.CountedWindows) == 0 {
		parts = append(parts, "usage unavailable")
	} else {
		parts = append(parts, "counting "+termsafe.Strip(strings.Join(summary.CountedWindows, " + ")))
	}
	if summary.AtLimit {
		limit := "at limit: " + termsafe.Strip(strings.Join(summary.LimitingWindows, ", "))
		if summary.ResetClock != "" {
			limit += " until " + termsafe.Strip(summary.ResetClock)
		}
		parts = append(parts, limit)
	}
	if summary.LinkedSessions != nil {
		word := "linked sessions"
		if *summary.LinkedSessions == 1 {
			word = "linked session"
		}
		parts = append(parts, fmt.Sprintf("%d %s", *summary.LinkedSessions, word))
	} else if summary.Reason == "" {
		parts = append(parts, "linked session count unavailable")
	}
	if summary.Reason != "" {
		parts = append(parts, termsafe.Strip(summary.Reason))
	}
	line := head + strings.Join(parts, ", ")
	if summary.ChoiceNote != "" {
		line += ". " + termsafe.Strip(summary.ChoiceNote)
	}
	return line
}
