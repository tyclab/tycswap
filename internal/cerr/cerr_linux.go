//go:build linux

package cerr

func (e *Error) Unwrap() error { return e.wrapped }

func (e *Error) Wrap(cause error) *Error {
	e.wrapped = cause
	return e
}

func Config(format string, a ...any) *Error { return newError(KindConfig, format, a...) }

func Switch(format string, a ...any) *Error { return newError(KindSwitch, format, a...) }

func Session(format string, a ...any) *Error { return newError(KindSession, format, a...) }

func AccountNotFound(format string, a ...any) *Error {
	return newError(KindAccountNotFound, format, a...)
}

func Credential(format string, a ...any) *Error { return newError(KindCredential, format, a...) }

func CredentialRead(format string, a ...any) *Error {
	return newError(KindCredentialRead, format, a...)
}

func CredentialWrite(format string, a ...any) *Error {
	return newError(KindCredentialWrite, format, a...)
}

func ClaudeCodeLockTimeout(format string, a ...any) *Error {
	return newError(KindClaudeCodeLockTimeout, format, a...)
}

func Transfer(format string, a ...any) *Error { return newError(KindTransfer, format, a...) }

func Migration(format string, a ...any) *Error { return newError(KindMigration, format, a...) }
