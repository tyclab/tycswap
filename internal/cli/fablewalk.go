// fablewalk.go — a sign-in walk's answers, read a byte at a time, and each
// sign-in's errors, whose last line names a failure (DESIGN A114, A137).
package cli

import (
	"fmt"
	"io"
	"strings"
)

// readAnswerLine reads one line a byte at a time: the sign-in's claude reads
// the same stdin next, so nothing past the line may be taken from it.
func readAnswerLine(in io.Reader) (string, bool) {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := in.Read(b)
		if n == 1 && b[0] == '\n' {
			return string(line), true
		}
		if n == 1 {
			line = append(line, b[0])
		}
		if err != nil {
			return string(line), len(line) > 0
		}
	}
}

// signInErrors is a sign-in's stderr: it passes everything on and keeps the
// text, whose last Error line is the reason a failed sign-in names. claude's
// login is handed the stream underneath (loginStderr), so it keeps the
// terminal itself.
type signInErrors struct {
	io.Writer
	text strings.Builder
}

func (w *signInErrors) Write(p []byte) (int, error) {
	w.text.Write(p)
	return w.Writer.Write(p)
}

func (w *signInErrors) reason(code int) string {
	lines := strings.Split(w.text.String(), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSuffix(strings.TrimPrefix(lines[i], ansiRed), ansiReset)
		if reason, ok := strings.CutPrefix(line, "Error: "); ok {
			return reason
		}
	}
	return fmt.Sprintf("exit %d", code)
}

// loginStderr is the stream claude's login writes its errors to: the
// terminal's own under a walk's signInErrors, never a pipe, which a browser
// it starts could hold open past the login's exit.
func loginStderr(w io.Writer) io.Writer {
	if e, ok := w.(*signInErrors); ok {
		return e.Writer
	}
	return w
}
