//go:build linux

package cerr

import (
	"errors"
	"fmt"
	"testing"
)

func TestLinuxTypeNameRoundTrip(t *testing.T) {
	cases := []struct {
		err  *Error
		want string
	}{
		{Config("boom"), "ConfigError"},
		{Switch("boom"), "SwitchError"},
		{Session("boom"), "SessionError"},
		{AccountNotFound("boom"), "AccountNotFoundError"},
		{Credential("boom"), "CredentialError"},
		{CredentialRead("boom"), "CredentialReadError"},
		{CredentialWrite("boom"), "CredentialWriteError"},
		{ClaudeCodeLockTimeout("boom"), "ClaudeCodeLockTimeout"},
		{Transfer("boom"), "TransferError"},
		{Migration("boom"), "MigrationError"},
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

func TestLinuxErrorMessageAndFormatting(t *testing.T) {
	if e := Switch("boom"); e.Error() != "boom" {
		t.Errorf("Error() = %q, want %q", e.Error(), "boom")
	}
	if e := Config("Generated invalid JSON"); e.Error() != "Generated invalid JSON" {
		t.Errorf("Error() = %q", e.Error())
	}
	if e := AccountNotFound("no account %q at slot %d", "a@b.com", 3); e.Error() != `no account "a@b.com" at slot 3` {
		t.Errorf("Error() = %q", e.Error())
	}
}

func TestWrapUnwrapAndErrorsAs(t *testing.T) {
	cause := fmt.Errorf("underlying")
	e := Config("Generated invalid JSON").Wrap(cause)
	if !errors.Is(e, cause) {
		t.Errorf("errors.Is did not find wrapped cause")
	}
	var de *Error
	if !errors.As(e, &de) {
		t.Fatalf("errors.As(*Error) failed")
	}
	if de.Unwrap() != cause {
		t.Errorf("Unwrap() = %v, want %v", de.Unwrap(), cause)
	}
}
