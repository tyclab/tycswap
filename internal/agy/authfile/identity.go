//go:build linux

package authfile

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/platform"
)

const (
	AuthMethodConsumer = "consumer"
	AuthMethodGCP      = "gcp"
)

type Identity struct {
	Email      string
	AuthMethod string
	Unified    bool
	Workspace  string
	ProjectID  string
}

func (i Identity) AccountKey() string {
	return AccountKey(i.AuthMethod, i.Email)
}

func (i Identity) Identifiable() bool {
	return strings.TrimSpace(i.Email) != ""
}

func NormalizeAuthMethod(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), AuthMethodGCP) {
		return AuthMethodGCP
	}
	return AuthMethodConsumer
}

func AccountKey(authMethod, email string) string {
	return NormalizeAuthMethod(authMethod) + "::" + strings.ToLower(strings.TrimSpace(email))
}

func FileKey(key string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(key))
}

func DecodeJWTClaims(token any) map[string]any {
	s, ok := token.(string)
	if !ok || s == "" {
		return nil
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return nil
	}
	seg := strings.TrimRight(parts[1], "=")
	seg = strings.NewReplacer("+", "-", "/", "_").Replace(seg)
	raw, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return nil
	}
	v, err := decodeJSON(raw, false)
	if err != nil {
		return nil
	}
	claims, _ := v.(map[string]any)
	return claims
}

func decodeJSON(raw []byte, useNumber bool) (any, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if useNumber {
		dec.UseNumber()
	}
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data after JSON value")
	}
	return v, nil
}

func tokenMap(payload map[string]any) map[string]any {
	if tok, ok := payload["token"].(map[string]any); ok {
		return tok
	}
	if _, ok := payload["access_token"].(string); ok {
		return payload
	}
	if _, ok := payload["refresh_token"].(string); ok {
		return payload
	}
	return nil
}

func AccessToken(payload any) string {
	p, ok := payload.(map[string]any)
	if !ok {
		return ""
	}
	tok := tokenMap(p)
	if tok == nil {
		return ""
	}
	s, _ := tok["access_token"].(string)
	return strings.TrimSpace(s)
}

func RefreshToken(payload any) string {
	p, ok := payload.(map[string]any)
	if !ok {
		return ""
	}
	tok := tokenMap(p)
	if tok == nil {
		return ""
	}
	s, _ := tok["refresh_token"].(string)
	return strings.TrimSpace(s)
}

func AccessTokenExpiry(payload any) *float64 {
	p, ok := payload.(map[string]any)
	if !ok {
		return nil
	}
	tok := tokenMap(p)
	if tok == nil {
		return nil
	}
	if raw, ok := tok["expiry"].(string); ok && strings.TrimSpace(raw) != "" {
		if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw)); err == nil && !t.IsZero() {
			sec := float64(t.UnixNano()) / 1e9
			return &sec
		}
	}
	return nil
}

func strField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func ParseIdentity(payload any) *Identity {
	p, ok := payload.(map[string]any)
	if !ok || p == nil || tokenMap(p) == nil {
		return nil
	}
	method := NormalizeAuthMethod(strField(p, "auth_method"))
	email := strings.ToLower(strField(p, "id_token_email"))
	if email == "" {
		if claims := DecodeJWTClaims(p["id_token"]); len(claims) > 0 {
			email = strings.ToLower(strField(claims, "email"))
		}
	}
	if email == "" {
		if claims := DecodeJWTClaims(tokenMap(p)["id_token"]); len(claims) > 0 {
			email = strings.ToLower(strField(claims, "email"))
		}
	}
	unified, _ := p["unified"].(bool)
	projectID := strField(p, "project_id")
	workspace := strField(p, "organization_name")
	if workspace == "" && method == AuthMethodGCP && projectID != "" {
		workspace = projectID
	}
	return &Identity{
		Email:      email,
		AuthMethod: method,
		Unified:    unified,
		Workspace:  workspace,
		ProjectID:  projectID,
	}
}

// ReadLivePayload follows agy's storage order: keyring first when active, falling back to the token file only on miss or read error.
func ReadLivePayload() map[string]any {
	if kr := activeLiveKeyring(); kr != nil {
		if raw, found, err := kr.Get(LiveKeyringService, LiveKeyringAccount); err == nil && found && strings.TrimSpace(raw) != "" {
			if v, err := decodeJSON([]byte(raw), true); err == nil {
				if m, ok := v.(map[string]any); ok && tokenMap(m) != nil {
					return m
				}
			}
		}
	}
	for _, path := range liveCandidatePaths() {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		v, err := decodeJSON(raw, true)
		if err != nil {
			continue
		}
		if m, ok := v.(map[string]any); ok {
			return m
		}
	}
	return nil
}

func liveCandidatePaths() []string {
	if isTruthyEnv("AGY_UNIFIED_LOGIN") {
		return []string{UnifiedAuthPath(), LiveAuthPath()}
	}
	return []string{LiveAuthPath(), UnifiedAuthPath()}
}

func isTruthyEnv(key string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func ReadLiveIdentity() *Identity {
	payload := ReadLivePayload()
	if payload == nil {
		return nil
	}
	return ParseIdentity(payload)
}

type fileBackup struct {
	path    string
	data    []byte
	mode    os.FileMode
	existed bool
}

func captureFileBackup(path string) (fileBackup, error) {
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return fileBackup{path: path}, nil
	}
	if err != nil {
		return fileBackup{}, fmt.Errorf("stat %s: %w", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fileBackup{}, fmt.Errorf("read %s: %w", path, err)
	}
	mode := fi.Mode().Perm()
	if mode == 0 {
		mode = 0o600
	}
	return fileBackup{path: path, data: data, mode: mode, existed: true}, nil
}

func (b fileBackup) restore() error {
	if !b.existed {
		if err := os.Remove(b.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s during rollback: %w", b.path, err)
		}
		return nil
	}
	if err := atomicfile.Write(b.path, b.data, atomicfile.Opts{FileMode: b.mode, DirMode: 0o700}); err != nil {
		return fmt.Errorf("restore %s during rollback: %w", b.path, err)
	}
	return nil
}

// WriteLiveAuth writes the live token file and mirrors it to the unified file and OS keyring when active, rolling back written files on failure.
func WriteLiveAuth(payload map[string]any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return "", fmt.Errorf("encode agy live auth: %w", err)
	}
	blob := strings.TrimSuffix(buf.String(), "\n")

	path := LiveAuthPath()
	prevMain, err := captureFileBackup(path)
	if err != nil {
		return "", err
	}
	unifiedPath := UnifiedAuthPath()
	unified, _ := payload["unified"].(bool)
	unifiedEnv := isTruthyEnv("AGY_UNIFIED_LOGIN")
	writeUnified := false
	if unified || unifiedEnv {
		if _, err := os.Stat(unifiedPath); err == nil || unifiedEnv {
			writeUnified = true
		}
	}
	var prevUnified fileBackup
	if writeUnified {
		prevUnified, err = captureFileBackup(unifiedPath)
		if err != nil {
			return "", err
		}
	}

	if err := writePrivateJSON(path, payload); err != nil {
		return "", err
	}
	if writeUnified {
		if err := writePrivateJSON(unifiedPath, payload); err != nil {
			if rbErr := prevMain.restore(); rbErr != nil {
				return "", errors.Join(err, rbErr)
			}
			return "", err
		}
	}
	if kr := activeLiveKeyring(); kr != nil {
		if err := kr.Set(LiveKeyringService, LiveKeyringAccount, blob); err != nil {
			errs := []error{fmt.Errorf("write agy live keyring: %w", err)}
			if rbErr := prevMain.restore(); rbErr != nil {
				errs = append(errs, rbErr)
			}
			if writeUnified {
				if rbErr := prevUnified.restore(); rbErr != nil {
					errs = append(errs, rbErr)
				}
			}
			return "", errors.Join(errs...)
		}
	}
	return path, nil
}

func writePrivateJSON(path string, payload map[string]any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create agy home: %w", err)
	}
	opts := atomicfile.Opts{FileMode: 0o600}
	if !platform.IsWindows() {
		if fi, err := os.Stat(dir); err == nil {
			opts.DirMode = fi.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
		}
		if fi, err := os.Stat(path); err == nil {
			if m := fi.Mode().Perm() & 0o600; m != 0 {
				opts.FileMode = m
			}
		}
	}
	if err := atomicfile.WriteJSON(path, payload, opts); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
