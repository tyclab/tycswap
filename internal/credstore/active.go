//go:build linux

// The active credential (Claude Code's own store): the ordered OAuth-then-
// managed-key read and the single-axis write that clears the opposite axis,
// using the plaintext .credentials.json and primaryApiKey in ~/.claude.json.
//
// Delegates the file I/O to internal/ccfile.

package credstore

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/tyclab/tycswap/internal/ccfile"
	"github.com/tyclab/tycswap/internal/cerr"
)

// ReadActive tries the OAuth file first so a file login is never misread as
// an API key. Seat-wide-only files read as absent.
func (s *FileKeychainStore) ReadActive() (string, error) {
	raw, existsFile, rerr := ccfile.ReadCredentialsFileAt(s.credentialsPath())
	if rerr != nil {
		s.log.Errorf("Failed to read credentials file: %v", rerr)
		return "", rerr
	}
	if existsFile && strings.TrimSpace(raw) != "" && !ccfile.SeatWideOnly(raw) {
		return raw, nil // raw text, NOT stripped
	}
	if s.fileOnly {
		return "", nil
	}

	if key := s.readManagedKey(); key != "" {
		return key, nil
	}
	return "", nil
}

func (s *FileKeychainStore) readManagedKey() string {
	if cfg := s.readGlobalConfig(); cfg != nil {
		if k, ok := cfg["primaryApiKey"].(string); ok && k != "" {
			return k
		}
	}
	return ""
}

// readGlobalConfig is the lenient ~/.claude.json read: absent or
// unreadable → nil (with a warning on a genuine error).
func (s *FileKeychainStore) readGlobalConfig() map[string]any {
	m, err := ccfile.ReadGlobalConfig()
	if err != nil {
		s.log.Warningf("Failed to read global config: %v", err)
		return nil
	}
	return m
}

// WriteActive writes Claude Code's active credential, enforcing a single auth
// axis: a managed key clears OAuth and vice-versa.
func (s *FileKeychainStore) WriteActive(creds string) error {
	if LooksLikeAPIKey(creds) {
		if s.fileOnly {
			return errFileOnlyKey
		}
		return s.writeManagedCredentials(strings.TrimSpace(creds))
	}
	if err := s.writeOAuthCredentials(creds); err != nil {
		return err
	}
	s.clearManagedKey()
	return nil
}

var errFileOnlyKey = cerr.CredentialWrite("This credential store holds OAuth logins only")

// WriteActiveAccount writes a stored account credential as Claude Code's active
// one, carrying the live credential's seat-wide remainder (MCP server
// logins, client secrets and plugin secrets under ccfile.SeatWideKeys) over
// it. API keys delegate to WriteActive. WriteActive itself stays verbatim for
// rollback and refresh writes.
func (s *FileKeychainStore) WriteActiveAccount(creds string) error {
	if LooksLikeAPIKey(creds) {
		return s.WriteActive(creds)
	}
	merged, err := ccfile.SpliceCredentials(creds, s.readLiveOAuth())
	if err != nil {
		s.log.Warningf("Writing the stored credential without the live MCP server logins and plugin secrets; they could not be carried over it: %v", err)
	}
	return s.WriteActive(merged)
}

// ClearActive keeps the login's seat-wide part; a key or login still readable afterwards is an error, as Claude Code would send it.
func (s *FileKeychainStore) ClearActive() error {
	s.clearOAuthLogin()
	s.clearManagedKey()
	if left, err := s.ReadActive(); err != nil || left != "" {
		if err == nil {
			err = errors.New("a login or a managed key is still readable")
		}
		return cerr.CredentialWrite("Could not take the login off Claude Code's credential store: %v", err).Wrap(err)
	}
	return nil
}

// readLiveOAuth returns the live plaintext OAuth credential text for the
// carry-over, "" when absent or unreadable. Unlike ReadActive it returns a
// value holding seat-wide keys only.
func (s *FileKeychainStore) readLiveOAuth() string {
	raw, _, err := ccfile.ReadCredentialsFileAt(s.credentialsPath())
	if err != nil {
		s.log.Warningf("Could not read the live credentials file; the live MCP server logins and plugin secrets will not be carried over: %v", err)
		return ""
	}
	return raw
}

// ReadLiveOAuth is readLiveOAuth for a caller that must restore the live
// credential exactly, a seat-wide-only one included.
func (s *FileKeychainStore) ReadLiveOAuth() string { return s.readLiveOAuth() }

// writeOAuthCredentials writes Claude Code's active OAuth credential file.
func (s *FileKeychainStore) writeOAuthCredentials(creds string) error {
	if err := ccfile.WriteCredentialsFileAt(s.credentialsPath(), creds); err != nil {
		return cerr.CredentialWrite("Failed to write credentials: %v", err)
	}
	return nil
}

// writeManagedCredentials activates a managed API key in ~/.claude.json,
// recording its approved form, then clears OAuth.
func (s *FileKeychainStore) writeManagedCredentials(apiKey string) error {
	approved := ApprovedForm(apiKey)
	mutate := func(cfg map[string]any) {
		responses, ok := cfg["customApiKeyResponses"].(map[string]any)
		if !ok {
			responses = map[string]any{}
		}
		approvedList, ok := responses["approved"].([]any)
		if !ok {
			approvedList = []any{}
		}
		found := false
		for _, v := range approvedList {
			if str, _ := v.(string); str == approved {
				found = true
				break
			}
		}
		if !found {
			approvedList = append(approvedList, approved)
		}
		responses["approved"] = approvedList
		if _, ok := responses["rejected"]; !ok {
			responses["rejected"] = []any{}
		}
		cfg["customApiKeyResponses"] = responses
		cfg["primaryApiKey"] = apiKey
	}
	if err := ccfile.UpdateGlobalConfig(mutate); err != nil {
		return cerr.CredentialWrite("Failed to write managed API key: %v", err)
	}

	// Drop the OAuth login so it cannot shadow the key; the seat-wide part stays.
	s.clearOAuthLogin()
	return nil
}

func (s *FileKeychainStore) clearManagedKey() {
	if s.fileOnly {
		return
	}
	cfg := s.readGlobalConfig()
	if cfg != nil {
		if v, ok := cfg["primaryApiKey"]; ok && v != nil {
			if err := ccfile.UpdateGlobalConfig(func(c map[string]any) { delete(c, "primaryApiKey") }); err != nil {
				s.log.Warningf("Failed to clear primaryApiKey: %v", err)
			}
		}
	}
}

// clearOAuthLogin clears the active OAuth login for a managed key and writes
// the live credential's seat-wide part back in its place. Without a seat-wide
// part, or when it cannot be written, the credential file is removed.
func (s *FileKeychainStore) clearOAuthLogin() {
	if rest, ok := ccfile.SeatWidePart(s.readLiveOAuth()); ok {
		if err := s.writeOAuthCredentials(rest); err == nil {
			return
		} else {
			s.log.Warningf("Could not keep the MCP server logins and plugin secrets beside the API key; clearing them with the OAuth login: %v", err)
		}
	}
	s.clearOAuthCredential()
}

// clearOAuthCredential removes the active OAuth plaintext file (best-effort).
func (s *FileKeychainStore) clearOAuthCredential() {
	p := s.credentialsPath()
	if exists(p) {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			s.log.Warningf("Failed to remove credentials file: %v", err)
		}
	}
}
