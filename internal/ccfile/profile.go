package ccfile

import "path/filepath"

// CredentialsFileName is a Claude Code config dir's plaintext credential file.
const CredentialsFileName = ".credentials.json"

// ReadProfileIdentity reads the oauthAccount of a CLAUDE_CONFIG_DIR profile's own .claude.json; ok=false without an email.
func ReadProfileIdentity(configDir string) (email, orgUUID string, ok bool) {
	return ReadOAuthIdentityFrom(filepath.Join(configDir, ".claude.json"))
}
