//go:build linux

// Package lifecycle holds the account mutating operations as free functions over
// *store.Store: add, add-token, remove, move, swap, alias set/unset/list,
// disable/enable, and purge. core.Switcher composes it (thin delegations); the
// TUI reaches it only through core's façade.
//
// Implements account lifecycle and honours the Python original's
// fail-closed-vs-best-effort split verbatim: transactional pre-commit clears
// (DeleteBackupStrict, the move/swap required-clears) return errors that abort
// the commit; post-commit cleanup, .prev handling, session-profile moves, and
// mapping pruning are best-effort (log/continue). The whole resolve-validate-
// mutate span of move/swap runs under one FileLock acquisition (non-reentrant),
// and the sequence.json write is THE commit point.
//
// Interactive prompts go through the package-level Prompter seam (not a function
// parameter, so the signatures stay as they are); assume-yes callers
// (the TUI) skip prompting, and EOF/interrupt maps to Python's "Cancelled"
// behaviour. Human-facing output is written to the package-level Output writer.
package lifecycle

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mattn/go-isatty"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/storenames"
	"github.com/tyclab/tycswap/internal/usage"
)

// outputSeam is the permanently-installed, concurrency-safe writer behind
// Output. Its destination is swapped atomically (see RedirectOutput) so the TUI
// can silence lifecycle output while a background goroutine writes concurrently,
// with no data race (FINDING 5). It starts at os.Stdout.
var outputSeam = newSyncWriter(os.Stdout)

// Output is where human-facing lifecycle messages land (Python's print/warning
// to stdout). Production writers reach the terminal through the atomically-
// swappable outputSeam; the CLI/tests may replace Output wholesale.
var Output io.Writer = outputSeam

// syncWriter is an io.Writer whose destination can be swapped atomically. Writes
// and swaps are safe to interleave across goroutines.
type syncWriter struct {
	dst atomic.Pointer[io.Writer]
}

func newSyncWriter(w io.Writer) *syncWriter {
	sw := &syncWriter{}
	sw.dst.Store(&w)
	return sw
}

func (w *syncWriter) Write(p []byte) (int, error) { return (*w.dst.Load()).Write(p) }

// swap atomically installs next and returns the previously-installed writer.
func (w *syncWriter) swap(next io.Writer) io.Writer { return *w.dst.Swap(&next) }

// RedirectOutput atomically points the human-output seam at w and returns a
// closure that restores the previous destination. Both the redirect and the
// restore are atomic swaps, so it is safe to call concurrently with goroutines
// writing to Output.
func RedirectOutput(w io.Writer) (restore func()) {
	prev := outputSeam.swap(w)
	return func() { outputSeam.swap(prev) }
}

type Prompter interface {
	Prompt(message string) (line string, ok bool)
	Secret(message string) (line string, ok bool)
	StdinLine() (line string, ok bool)
}

var ActivePrompter Prompter = StdPrompter{}

// Shared so successive prompts do not drop buffered bytes.
var stdinReader = bufio.NewReader(os.Stdin)

type StdPrompter struct{}

// stripInputNewline mirrors Python's universal-newline input(): drop the trailing
// LF and a single CR immediately before it (CRLF → ""), leaving every other byte
// intact. It deliberately does NOT TrimSpace — Python compares .lower()=="y", so
// a "y " answer must remain "y " and fail the match, matching Python.
func stripInputNewline(line string) string {
	line = strings.TrimRight(line, "\n")
	return strings.TrimSuffix(line, "\r")
}

func (StdPrompter) Prompt(message string) (string, bool) {
	fmt.Fprint(Output, message)
	line, err := stdinReader.ReadString('\n')
	if line == "" && err != nil {
		return "", false
	}
	return stripInputNewline(line), true
}

type terminalControl interface {
	isTerminal() bool
	disableEcho() (restore func() error, err error)
}

// activeTerminal is the terminalControl seam; tests swap it.
var activeTerminal terminalControl = stdTerminal{}

func StdinIsTerminal() bool {
	return stdTerminal{}.isTerminal() || isatty.IsCygwinTerminal(os.Stdin.Fd())
}

func (StdPrompter) Secret(message string) (string, bool) {
	fmt.Fprint(Output, message)
	if !activeTerminal.isTerminal() {
		return readLineFallback()
	}
	restore, err := activeTerminal.disableEcho()
	if err != nil {
		// Echo control unavailable despite a terminal: getpass.fallback_getpass
		// prints this exact warning to the prompt stream, then reads with echo
		// on (no suppressed-echo newline to restore).
		fmt.Fprintln(Output, "Warning: Password input may be echoed.")
		return readLineFallback()
	}
	// Registered so cli's SIGINT handler restores echo before os.Exit(130); the deferred restore never runs on that path.
	id := RegisterCleanup(func() { _ = restore() })
	defer func() {
		Unregister(id)
		_ = restore()
		fmt.Fprintln(Output)
	}()
	line, rerr := stdinReader.ReadString('\n')
	if line == "" && rerr != nil {
		return "", false
	}
	return stripInputNewline(line), true
}

var (
	cleanupMu   sync.Mutex
	cleanups    = map[uint64]func(){}
	cleanupNext uint64
	runMu       sync.Mutex
)

// RegisterCleanup records fn and returns a token for Unregister. Threadsafe.
func RegisterCleanup(fn func()) uint64 {
	cleanupMu.Lock()
	defer cleanupMu.Unlock()
	cleanupNext++
	id := cleanupNext
	cleanups[id] = fn
	return id
}

func Unregister(id uint64) {
	cleanupMu.Lock()
	defer cleanupMu.Unlock()
	delete(cleanups, id)
}

// RunCleanups runs the registered cleanups once; a second caller waits for the
// first, so neither a signal nor an exit ends the process with one halfway.
func RunCleanups() {
	runMu.Lock()
	defer runMu.Unlock()
	cleanupMu.Lock()
	fns := make([]func(), 0, len(cleanups))
	for _, fn := range cleanups {
		fns = append(fns, fn)
	}
	cleanups = map[uint64]func(){}
	cleanupMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func readLineFallback() (string, bool) {
	line, err := stdinReader.ReadString('\n')
	if line == "" && err != nil {
		return "", false
	}
	return stripInputNewline(line), true
}

func (StdPrompter) StdinLine() (string, bool) {
	line, err := stdinReader.ReadString('\n')
	if line == "" && err != nil {
		return "", false
	}
	return stripInputNewline(line), true
}

// emitLine writes one already-styled line to Output.
func emitLine(s string) { fmt.Fprintln(Output, s) }

// emitWarning writes a yellow warning line to Output (warnings →
// stdout, yellow).
func emitWarning(msg string) { fmt.Fprintln(Output, printer.Yellowed(msg)) }

// logInfof / logErrorf / logWarningf are nil-safe logger shims.
func logInfof(s *store.Store, format string, a ...any) {
	if s.Log != nil {
		s.Log.Infof(format, a...)
	}
}
func logErrorf(s *store.Store, format string, a ...any) {
	if s.Log != nil {
		s.Log.Errorf(format, a...)
	}
}
func logWarningf(s *store.Store, format string, a ...any) {
	if s.Log != nil {
		s.Log.Warningf(format, a...)
	}
}

func timestamp(s *store.Store) string {
	return s.Clk.Now().UTC().Format("2006-01-02T15:04:05Z")
}

// displayTag is _get_display_tag: the org name if truthy, else "personal";
// Claude.ai's "<email>'s Organization" placeholder is personal.
func displayTag(email, orgName string) string {
	if name := ccfile.DisplayOrgName(email, orgName); name != "" {
		return name
	}
	return "personal"
}

// validateEmail is the path-safety rule for an email that names store files
// (storenames.ValidEmail): add, add-token and remove accept every address a
// file name can carry. The import holds exports to claude-swap's stricter
// pattern (storenames.StrictEmail) as its own contract.
func validateEmail(email string) bool { return storenames.ValidEmail(email) }

var aliasRE = regexp.MustCompile(`^[a-z0-9_.-]+$`)

func normalizeAlias(name string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return "", errors.New("alias cannot be empty")
	}
	if isDigits(normalized) {
		return "", fmt.Errorf("alias '%s' cannot be purely numeric (reserved for slot numbers)", name)
	}
	if strings.HasPrefix(normalized, "-") {
		return "", fmt.Errorf("alias '%s' cannot start with '-' (would be read as a command flag)", name)
	}
	if !aliasRE.MatchString(normalized) {
		return "", fmt.Errorf("alias '%s' may only contain letters, digits, '-', '_', and '.'", name)
	}
	return normalized, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// readActiveCredential maps the store's active-credential read to add's two
// CredentialReadError cases: a hard read failure (Python's
// None) → "Failed to read credentials for current account"; a clean empty →
// "No credentials found for current account".
func readActiveCredential(s *store.Store) (string, error) {
	value, err := s.Creds.ReadActive()
	if err != nil {
		return "", cerr.CredentialRead("Failed to read credentials for current account")
	}
	if value == "" {
		return "", cerr.CredentialRead("No credentials found for current account")
	}
	return value, nil
}

func rejectLiveAPIKeyCapture(creds string) error {
	if credstore.LooksLikeAPIKey(creds) {
		return cerr.Validation("Active login is an API-key account. Add it with 'tycswap --add-token sk-ant-api...' instead of --add-account.")
	}
	if oauth.TokensWiped(creds) {
		return cerr.Validation("The live login carries no tokens (Claude Code clears them when a refresh is rejected); sign in again first: tycswap add --login")
	}
	return nil
}

// readLiveConfigText reads the live ~/.claude.json text, mapping the two Python
// error cases.
func readLiveConfigText() (string, error) {
	raw, err := os.ReadFile(paths.GetGlobalConfigPath())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", cerr.Config("Claude config file not found")
		}
		if errors.Is(err, fs.ErrPermission) {
			return "", cerr.Config("Permission denied reading Claude config")
		}
		return "", err
	}
	return string(raw), nil
}

// clearDeadToken lifts any dead-token quarantine on a slot after a fresh
// credential lands. Best-effort.
func clearDeadToken(s *store.Store, num, email, org string) {
	_ = s.Usage.ClearDeadToken([]string{num}, map[string]usage.Identity{num: {Email: email, OrgUUID: org}})
}

// clearRejection runs without the roster lock and the state lock.
func clearRejection(scope *store.Store, num string) {
	logRejectionStays(scope, num, autoswitch.ClearRejection(scope.StatePath(), num))
}

// logRejectionStays: the sign-in stands when its account's entry cannot be removed.
func logRejectionStays(scope *store.Store, num string, err error) {
	if err != nil {
		logWarningf(scope, "The rejection entry of account %s stays after its sign-in: %v", num, err)
	}
}

// afterDisplace runs once add-token's displacement of another account is
// committed, inside the roster lock; tests stand a rival writer in that window.
var afterDisplace = func() {}

// ---- ordered account records -------------------------------------------------
//
// Account records are stored as json.RawMessage so the absence of the optional
// alias/kind/disabled keys survives. Python mutates dicts, which
// preserve insertion order and append new keys at the end; a Go map cannot, and
// new records must stay byte-identical to Python-produced fixtures (add-token
// parity). This ordered record reproduces Python dict semantics: decode keeps
// key order, set() updates in place or appends, del() removes, encode() emits
// with HTML escaping off (so <, >, & survive; non-ASCII → UTF-8, the same
// accepted deviation as store.marshalIndent2). store.WriteSequence re-indents.

type record struct {
	keys []string
	vals map[string]any
}

func newRecord() *record { return &record{vals: map[string]any{}} }

func decodeRecord(raw json.RawMessage) *record {
	r := newRecord()
	if len(raw) == 0 {
		return r
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if _, err := dec.Token(); err != nil { // opening '{'
		return r
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			break
		}
		key, _ := keyTok.(string)
		var val any
		if err := dec.Decode(&val); err != nil {
			break
		}
		r.set(key, val)
	}
	return r
}

func (r *record) has(key string) bool { _, ok := r.vals[key]; return ok }

func (r *record) str(key string) string {
	s, _ := r.vals[key].(string)
	return s
}

func (r *record) boolVal(key string) bool {
	b, _ := r.vals[key].(bool)
	return b
}

func (r *record) set(key string, val any) {
	if _, ok := r.vals[key]; !ok {
		r.keys = append(r.keys, key)
	}
	r.vals[key] = val
}

func (r *record) del(key string) {
	if _, ok := r.vals[key]; !ok {
		return
	}
	delete(r.vals, key)
	for i, k := range r.keys {
		if k == key {
			r.keys = append(r.keys[:i], r.keys[i+1:]...)
			break
		}
	}
}

func (r *record) encode() (json.RawMessage, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range r.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := marshalNoHTML(k)
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		vb, err := marshalNoHTML(r.vals[k])
		if err != nil {
			return nil, err
		}
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return json.RawMessage(append([]byte(nil), buf.Bytes()...)), nil
}

// marshalNoHTML marshals a value with HTML escaping disabled and no trailing
// newline (Python json.dumps parity; non-ASCII stays UTF-8).
func marshalNoHTML(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// putRecord encodes rec back into data.Accounts[num].
func putRecord(data *store.SequenceData, num string, rec *record) error {
	// A false Mythos or Fable word of an earlier version decides nothing and
	// goes with the record's next write.
	for _, key := range []string{store.MythosMarkKey, store.FableMarkKey} {
		if value, set := rec.vals[key].(bool); set && !value {
			rec.del(key)
		}
	}
	nb, err := rec.encode()
	if err != nil {
		return err
	}
	data.Accounts[num] = nb
	return nil
}

// recordAt returns the decoded record for a slot key and whether it exists.
func recordAt(data *store.SequenceData, num string) (*record, bool) {
	if data == nil {
		return nil, false
	}
	raw, ok := data.Accounts[num]
	if !ok {
		return nil, false
	}
	return decodeRecord(raw), true
}

// ---- sequence []int helpers --------------------------------------------------

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func removeInt(xs []int, v int) []int {
	out := xs[:0:0]
	for _, x := range xs {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

// parseSlot parses a decimal slot key; ok=false for non-digit input.
func parseSlot(num string) (int, bool) {
	if !isDigits(num) {
		return 0, false
	}
	n := 0
	for _, r := range num {
		n = n*10 + int(r-'0')
	}
	return n, true
}

// setActive sets data.activeAccountNumber to n (Python int(account_num)).
func setActive(data *store.SequenceData, n int) {
	v := n
	data.ActiveAccountNumber = &v
}

// trimLower is Python's .strip().lower() for answer comparison.
func trimLower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// trimSpace is Python's str.strip().
func trimSpace(s string) string { return strings.TrimSpace(s) }

// ---- token payload blobs (Python json.dumps parity) --------------------------
//
// json.dumps uses ", "/": " separators (Go's json.Marshal is compact); the
// add-token config-blob fixture is byte-exact, so these reproduce Python's
// spacing. String values are JSON-escaped with HTML escaping off (a token/email
// with <>& stays literal); non-ASCII → UTF-8 (accepted deviation).

func jsonStringLit(s string) string {
	b, _ := marshalNoHTML(s)
	return string(b)
}

// setupTokenCredentials builds the setup-token credential blob:
// {"claudeAiOauth": {"accessToken": "<token>", "scopes": ["user:inference"]}}.
func setupTokenCredentials(token string) string {
	return `{"claudeAiOauth": {"accessToken": ` + jsonStringLit(token) + `, "scopes": ["user:inference"]}}`
}

// tokenConfigBlob builds the add-token config blob: org fields are
// JSON null here, while the sequence record stores "".
func tokenConfigBlob(email string) string {
	return `{"oauthAccount": {"emailAddress": ` + jsonStringLit(email) + `, "accountUuid": "", "organizationUuid": null, "organizationName": null}}`
}
