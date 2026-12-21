//go:build linux

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	codexauth "github.com/tyclab/tycswap/internal/codex/authfile"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/providers"
	"github.com/tyclab/tycswap/internal/reporting"
)

// menuPresence names the providers on this box: the menu shows a provider's
// entries only when it is present.
type menuPresence struct{ claude, codex, agy bool }

// has reports a provider by name; "" is an entry every provider shares.
func (p menuPresence) has(provider string) bool {
	switch provider {
	case reporting.ProviderClaude:
		return p.claude
	case reporting.ProviderCodex:
		return p.codex
	case reporting.ProviderAgy:
		return p.agy
	}
	return true
}

func (p menuPresence) any() bool { return p.claude || p.codex || p.agy }

// hint joins the command hints of the present providers.
func (p menuPresence) hint(claude, codex, agy string) string {
	var parts []string
	for _, part := range []struct {
		on   bool
		text string
	}{{p.claude, claude}, {p.codex, codex}, {p.agy, agy}} {
		if part.on && part.text != "" {
			parts = append(parts, part.text)
		}
	}
	return strings.Join(parts, ", ")
}

// menuProviders: a provider is present when the CLI tycswap runs for it is on
// the PATH, its login folder exists or tycswap stores accounts for it.
var menuProviders = func() menuPresence {
	return menuPresence{
		claude: onPath(claudeLookPath, "claude") || pathExists(paths.GetClaudeConfigHome()) || claudeAccountsStored(paths.GetBackupRoot()),
		codex:  onPath(codexLookPath, "codex") || pathExists(codexauth.Home()) || providers.CodexIsPresent(),
		agy:    onPath(agyLookPath, "agy") || agyHomePresent() || agyIsPresent(),
	}
}

func onPath(lookPath func(string) (string, error), name string) bool {
	_, err := lookPath(name)
	return err == nil
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func claudeAccountsStored(root string) bool {
	raw, err := os.ReadFile(filepath.Join(root, "sequence.json"))
	if err != nil {
		return false
	}
	var roster struct {
		Accounts map[string]json.RawMessage `json:"accounts"`
	}
	return json.Unmarshal(raw, &roster) == nil && len(roster.Accounts) > 0
}

// menuSharedVerbs serve every provider; any other verb without a codex or agy
// prefix is Claude's.
var menuSharedVerbs = []string{"auto", "config", "menu", "tui", "watch", "web", "app", "upgrade", "--version", "help"}

func menuCommandProvider(command string) string {
	verb, _, _ := strings.Cut(command, " ")
	switch {
	case verb == reporting.ProviderCodex || verb == reporting.ProviderAgy:
		return verb
	case slices.Contains(menuSharedVerbs, verb):
		return ""
	}
	return reporting.ProviderClaude
}

// menuOnly keeps items when their provider is present.
func menuOnly(present bool, items ...menuItem) []menuItem {
	if present {
		return items
	}
	return nil
}
