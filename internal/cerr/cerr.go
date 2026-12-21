// Package cerr is the typed error set; each Kind string equals the Python class name, the JSON error.type contract.
package cerr

import (
	"errors"
	"fmt"
)

type Kind string

const (
	KindConfig                Kind = "ConfigError"
	KindSwitch                Kind = "SwitchError"
	KindSession               Kind = "SessionError"
	KindValidation            Kind = "ValidationError"
	KindAccountNotFound       Kind = "AccountNotFoundError"
	KindCredential            Kind = "CredentialError"
	KindCredentialRead        Kind = "CredentialReadError"
	KindCredentialWrite       Kind = "CredentialWriteError"
	KindLock                  Kind = "LockError"
	KindClaudeCodeLockTimeout Kind = "ClaudeCodeLockTimeout"
	KindTransfer              Kind = "TransferError"
	KindMigration             Kind = "MigrationError"
)

// Error is a domain error carrying a Kind and message.
type Error struct {
	Kind    Kind
	Msg     string
	wrapped error
}

// Error returns the message alone, matching Python's str(exc).
func (e *Error) Error() string { return e.Msg }

func newError(kind Kind, format string, a ...any) *Error {
	return &Error{Kind: kind, Msg: fmt.Sprintf(format, a...)}
}

// Validation builds a ValidationError.
func Validation(format string, a ...any) *Error { return newError(KindValidation, format, a...) }

// Lock builds a LockError.
func Lock(format string, a ...any) *Error { return newError(KindLock, format, a...) }

func IsClaudeSwitchError(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

func TypeName(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return string(e.Kind)
	}
	return ""
}
