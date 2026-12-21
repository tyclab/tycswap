package cerr

import (
	"errors"
	"fmt"
	"testing"
)

func TestTypeNameRoundTrip(t *testing.T) {
	cases := []struct {
		err  *Error
		want string
	}{
		{Validation("boom"), "ValidationError"},
		{Lock("boom"), "LockError"},
	}
	for _, tt := range cases {
		if got := TypeName(tt.err); got != tt.want {
			t.Errorf("TypeName(%v) = %q, want %q", tt.err.Kind, got, tt.want)
		}
		if !IsClaudeSwitchError(tt.err) {
			t.Errorf("IsClaudeSwitchError(%q) = false", tt.want)
		}
	}
}

func TestErrorMessageIsBare(t *testing.T) {
	e := Lock("boom")
	if e.Error() != "boom" {
		t.Errorf("Error() = %q, want %q", e.Error(), "boom")
	}
	e2 := Validation("bad %q %d", "arg", 3)
	if e2.Error() != `bad "arg" 3` {
		t.Errorf("Error() = %q", e2.Error())
	}
}

func TestWrappedDomainError(t *testing.T) {
	wrapped := fmt.Errorf("context: %w", Lock("held"))
	if TypeName(wrapped) != "LockError" {
		t.Errorf("TypeName(wrapped) = %q, want LockError", TypeName(wrapped))
	}
	if !IsClaudeSwitchError(wrapped) {
		t.Errorf("IsClaudeSwitchError(wrapped) = false")
	}
}

func TestTypeNameNonDomainError(t *testing.T) {
	if got := TypeName(errors.New("plain")); got != "" {
		t.Errorf("TypeName(plain) = %q, want \"\"", got)
	}
	if IsClaudeSwitchError(errors.New("plain")) {
		t.Errorf("IsClaudeSwitchError(plain) = true")
	}
	if IsClaudeSwitchError(nil) {
		t.Errorf("IsClaudeSwitchError(nil) = true")
	}
}
