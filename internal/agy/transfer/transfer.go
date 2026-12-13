// Package transfer implements export, import and purge for Agy accounts.
package transfer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/store"
	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/storenames"
	"github.com/tyclab/tycswap/internal/termsafe"
)

const ExportVersion = 1

const Provider = "agy"

const Warning = "This file contains live OAuth tokens for the accounts below. " +
	"Anyone who can read it can use those accounts. Keep it private and " +
	"delete it once imported."

type exportAccount struct {
	AccountKey    string         `json:"accountKey"`
	Email         string         `json:"email"`
	Plan          string         `json:"plan"`
	WorkspaceName string         `json:"workspaceName"`
	ProjectID     string         `json:"projectId,omitempty"`
	Alias         string         `json:"alias"`
	Disabled      bool           `json:"disabled"`
	AuthMode      string         `json:"authMode"`
	Auth          map[string]any `json:"auth"`
}

type exportDoc struct {
	Version  int             `json:"version"`
	Provider string          `json:"provider"`
	Warning  string          `json:"warning"`
	Accounts []exportAccount `json:"accounts"`
}

func Export(st *store.Store, destination, account string, stdout io.Writer) (int, error) {
	slots := st.Slots()
	if account != "" {
		target, err := ResolveSlot(st, account)
		if err != nil {
			return 0, err
		}
		var only []store.Slot
		for _, s := range slots {
			if s.Number == target.Number {
				only = append(only, s)
			}
		}
		slots = only
	}
	if len(slots) == 0 {
		return 0, cerr.Transfer("No Agy accounts to export")
	}

	accounts := []exportAccount{}
	for _, s := range slots {
		payload := st.ReadSnapshot(s.AccountKey)
		if payload == nil {
			continue
		}
		accounts = append(accounts, exportAccount{
			AccountKey: s.AccountKey, Email: s.Email, Plan: s.Plan,
			WorkspaceName: s.WorkspaceName, ProjectID: s.ProjectID,
			Alias: s.Alias, Disabled: s.Disabled,
			AuthMode: s.AuthMode, Auth: payload,
		})
	}
	if len(accounts) == 0 {
		return 0, cerr.Transfer("No Agy accounts with stored credentials to export")
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(exportDoc{ExportVersion, Provider, Warning, accounts}); err != nil {
		return 0, cerr.Transfer("cannot encode export: %s", err.Error()).Wrap(err)
	}
	blob := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))

	if destination == "-" {
		if stdout == nil {
			stdout = os.Stdout
		}
		if _, err := stdout.Write(append(blob, '\n')); err != nil {
			return 0, err
		}
		return len(accounts), nil
	}

	path := expandUser(destination)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return 0, cerr.Transfer("Cannot write %s: %s", destination, err.Error()).Wrap(err)
	}
	if err := writeExportFile(path, blob); err != nil {
		return 0, cerr.Transfer("Cannot write %s: %s", destination, err.Error()).Wrap(err)
	}
	return len(accounts), nil
}

func writeExportFile(path string, blob []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tycswap-agy-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(name)
		}
	}()
	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0o600); err != nil {
			tmp.Close()
			return err
		}
	}
	if _, err := tmp.Write(blob); err != nil {
		tmp.Close()
		return err
	}
	if err := atomicfile.SyncFile(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	atomicfile.SyncDir(filepath.Dir(path))
	committed = true
	return nil
}

func Import(st *store.Store, source string, force bool, stdin io.Reader) (int, error) {
	var raw []byte
	var err error
	if source == "-" {
		if stdin == nil {
			stdin = os.Stdin
		}
		raw, err = readLimited(stdin)
	} else {
		var f *os.File
		if f, err = os.Open(expandUser(source)); err == nil {
			raw, err = readLimited(f)
			f.Close()
		}
	}
	if err != nil {
		return 0, cerr.Transfer("Cannot read %s: %s", source, err.Error()).Wrap(err)
	}
	if len(raw) > MaxImportBytes {
		return 0, cerr.Transfer("%s is larger than %d MiB; refusing to import it", source, MaxImportBytes>>20)
	}

	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		var probe any
		if json.Unmarshal(raw, &probe) == nil {
			return 0, cerr.Transfer("%s is not a tycswap export", source)
		}
		return 0, cerr.Transfer("%s is not valid JSON: %s", source, err.Error()).Wrap(err)
	}
	if document == nil {
		return 0, cerr.Transfer("%s is not a tycswap export", source)
	}

	if p, has := document["provider"]; has && string(bytes.TrimSpace(p)) != "null" {
		name, isStr := stringValue(p)
		if !isStr {
			name = strings.TrimSpace(string(p))
		}
		if !isStr || name != Provider {
			return 0, cerr.Transfer("%s is a '%s' export, not an Agy one", source, name)
		}
	}
	if v, ok := pyInt(document["version"]); ok && v > ExportVersion {
		return 0, cerr.Transfer("%s uses export version %d, newer than this tycswap understands", source, v)
	}

	var rows []json.RawMessage
	if json.Unmarshal(document["accounts"], &rows) != nil || len(rows) == 0 {
		return 0, cerr.Transfer("%s contains no accounts", source)
	}

	if err := validateRows(rows); err != nil {
		return 0, err
	}

	imported := 0
	err = st.WithLock(func(st *store.Store) error {
		existing := map[string]bool{}
		for _, s := range st.Slots() {
			existing[s.AccountKey] = true
		}
		for _, r := range rows {
			var row map[string]json.RawMessage
			if json.Unmarshal(r, &row) != nil || row == nil {
				continue
			}
			key, _ := stringValue(row["accountKey"])
			payload, ok := decodeObject(row["auth"])
			if key == "" || !ok {
				continue
			}
			if id := authfile.ParseIdentity(payload); id != nil && id.Identifiable() && id.AccountKey() != key {
				continue
			}
			if existing[key] && !force {
				continue
			}
			if _, err := st.UpsertSlot(key, store.Upsert{
				Email:         pyStr(row["email"], ""),
				Plan:          termsafe.Strip(pyStr(row["plan"], "")),
				WorkspaceName: termsafe.Strip(pyStr(row["workspaceName"], "")),
				ProjectID:     termsafe.Strip(pyStr(row["projectId"], "")),
				AuthMode:      pyStr(row["authMode"], authfile.AuthMethodConsumer),
			}); err != nil {
				return err
			}
			if alias, _ := stringValue(row["alias"]); alias != "" {
				if norm, valid := store.ValidAlias(alias); valid {
					if err := st.SetAlias(key, norm); err != nil {
						return err
					}
				}
			}
			if truthy(row["disabled"]) {
				if err := st.SetDisabled(key, true); err != nil {
					return err
				}
			}
			if err := st.WriteSnapshot(key, payload); err != nil {
				return err
			}
			imported++
		}
		return nil
	})
	return imported, err
}

const maxAliasLen = 64

func validateRows(rows []json.RawMessage) error {
	for _, r := range rows {
		var row map[string]json.RawMessage
		if json.Unmarshal(r, &row) != nil || row == nil {
			continue
		}
		key, _ := stringValue(row["accountKey"])
		if _, ok := decodeObject(row["auth"]); key == "" || !ok {
			continue
		}
		if termsafe.HasControl(key) {
			return cerr.Transfer("invalid accountKey in imported account: %q contains a control character", key)
		}
		if email, isStr := stringValue(row["email"]); isStr && email != "" && !storenames.ValidEmail(email) {
			return cerr.Transfer("invalid email in imported account: %q", email)
		}
		if alias, isStr := stringValue(row["alias"]); isStr && alias != "" {
			if len(alias) > maxAliasLen {
				return cerr.Transfer("invalid alias for %s: longer than %d bytes", key, maxAliasLen)
			}
			if strings.IndexFunc(alias, termsafe.IsControl) >= 0 {
				return cerr.Transfer("invalid alias for %s: %q contains a control character", key, alias)
			}
		}
	}
	return nil
}

const MaxImportBytes = 8 << 20

func readLimited(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, MaxImportBytes+1))
}

func Purge(st *store.Store, assumeYes bool, in io.Reader, out io.Writer) (bool, error) {
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	root := st.Root()

	if err := guardRoot(root); err != nil {
		return false, err
	}
	if err := checkLockPath(root); err != nil {
		return false, err
	}
	slots, err := purgeSlots(st)
	if err != nil {
		return false, err
	}
	if len(slots) == 0 && rootHasNoData(root) {
		io.WriteString(out, "No tycswap Agy data to remove.\n")
		return false, nil
	}

	if !assumeYes {
		io.WriteString(out, "Remove "+strconv.Itoa(len(slots))+" managed Agy account(s) and all tycswap Agy "+
			"data? Your ~/.gemini/antigravity-cli login is left alone. [y/N] ")
		line, _ := bufio.NewReader(in).ReadString('\n')
		line = strings.TrimSuffix(strings.TrimRight(line, "\n"), "\r")
		if strings.ToLower(line) != "y" {
			io.WriteString(out, "Cancelled\n")
			return false, nil
		}
	}

	if err := checkLockPath(root); err != nil {
		return false, err
	}
	var (
		count  int
		purged bool
	)
	err = st.WithLock(func(tx *store.Store) error {
		lockedSlots, err := purgeSlots(tx)
		if err != nil {
			return err
		}
		for _, s := range lockedSlots {
			if err := tx.DeleteSnapshot(s.AccountKey); err != nil {
				return err
			}
		}
		removedAny, err := purgeContents(root)
		if err != nil {
			return err
		}
		count = len(lockedSlots)
		purged = len(lockedSlots) > 0 || removedAny
		return nil
	})
	if err != nil {
		return false, err
	}
	if !purged {
		io.WriteString(out, "No tycswap Agy data to remove.\n")
		return false, nil
	}
	io.WriteString(out, "Removed "+strconv.Itoa(count)+" Agy account(s) and "+root+"\n")
	return true, nil
}

func purgeSlots(st *store.Store) ([]store.Slot, error) {
	if st.UsesKeychain() {
		return st.PurgeSlots()
	}
	return st.Slots(), nil
}

func checkLockPath(root string) error {
	lockPath := filepath.Join(root, ".lock")
	info, err := os.Lstat(lockPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return cerr.Transfer("refusing to follow symlink %s", lockPath)
	}
	if !info.Mode().IsRegular() {
		return cerr.Transfer("refusing non-regular lock file %s", lockPath)
	}
	return nil
}

// Every writer must keep locking the same file, including during purge.
func purgeContents(root string) (bool, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	removedAny := false
	for _, entry := range entries {
		if entry.Name() == ".lock" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			return removedAny, err
		}
		removedAny = true
	}
	return removedAny, nil
}

func rootHasNoData(root string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return os.IsNotExist(err)
	}
	for _, entry := range entries {
		if entry.Name() != ".lock" || !entry.Type().IsRegular() {
			return false
		}
	}
	return true
}

func guardRoot(root string) error {
	if strings.TrimSpace(root) == "" {
		return cerr.Transfer("refusing to purge: the Agy store root is empty")
	}
	r, err := resolvePath(root)
	if err != nil {
		return cerr.Transfer("refusing to purge %s: cannot resolve it: %s", root, err.Error()).Wrap(err)
	}
	home := authfile.Home()
	h, err := resolvePath(home)
	if err != nil {
		return cerr.Transfer("refusing to purge %s: cannot resolve the agy home %s: %s", root, home, err.Error()).Wrap(err)
	}
	if h == r || strings.HasPrefix(h, withSeparator(r)) {
		return cerr.Transfer("refusing to purge %s: it contains the agy login at %s", r, h)
	}
	return nil
}

func resolvePath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	cur, rest := abs, ""
	for {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			return filepath.Clean(filepath.Join(real, rest)), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

func withSeparator(p string) string {
	if strings.HasSuffix(p, string(filepath.Separator)) {
		return p
	}
	return p + string(filepath.Separator)
}

func expandUser(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path[1:], "/"))
		}
	}
	return path
}

func decodeObject(raw json.RawMessage) (map[string]any, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

func stringValue(raw json.RawMessage) (string, bool) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '"' {
		return "", false
	}
	var s string
	if json.Unmarshal(t, &s) != nil {
		return "", false
	}
	return s, true
}

func truthy(raw json.RawMessage) bool {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return false
}

func pyInt(raw json.RawMessage) (int, bool) {
	s := strings.TrimSpace(string(raw))
	switch s {
	case "true":
		return 1, true
	case "false":
		return 0, true
	}
	if s == "" || strings.ContainsAny(s, ".eE\"") {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func pyStr(raw json.RawMessage, def string) string {
	if !truthy(raw) {
		return def
	}
	if s, ok := stringValue(raw); ok {
		return s
	}
	if t := strings.TrimSpace(string(raw)); t != "true" {
		return t
	}
	return "True"
}
