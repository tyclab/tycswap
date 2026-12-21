//go:build linux

package ccfile

import "path/filepath"

const CredentialsFileName = ".credentials.json"

// ReadProfileIdentity reads oauthAccount from a CLAUDE_CONFIG_DIR profile's .claude.json.
func ReadProfileIdentity(configDir string) (email, orgUUID string, ok bool) {
	return ReadOAuthIdentityFrom(filepath.Join(configDir, ".claude.json"))
}
