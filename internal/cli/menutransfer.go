package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tyclab/tycswap/internal/reporting"
)

func menuFilePath(s ioStreams, title, initial string) (string, bool) {
	_, path, ok := askMenu(s, title, nil, initial)
	if !ok || strings.TrimSpace(path) == "" {
		return "", false
	}
	if path == "-" {
		fmt.Fprintln(s.err, "Choose a file path for the interactive menu.")
		return "", false
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(s.err, err)
			return "", false
		}
		if len(path) > 1 {
			path = filepath.Join(home, path[2:])
		} else {
			path = home
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return "", false
	}
	return abs, true
}

func menuStatusFile(s ioStreams) (*os.File, bool) {
	path, ok := menuFilePath(s, "Claude status-line JSON file", "")
	if !ok {
		return nil, false
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		fmt.Fprintln(s.err, "Choose an existing Claude status-line JSON file.")
		return nil, false
	}
	file, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return nil, false
	}
	return file, true
}

func menuTransferFile(s ioStreams, export bool, initial string) (string, bool) {
	title := "File to import"
	if export {
		title = "Save export to"
	}
	path, ok := menuFilePath(s, title, initial)
	if !ok {
		return "", false
	}
	if export {
		if _, err := os.Lstat(path); err == nil {
			fmt.Fprintln(s.err, "That path already exists. Choose a new export file.")
			return "", false
		} else if !os.IsNotExist(err) {
			fmt.Fprintln(s.err, err)
			return "", false
		}
		return path, true
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		fmt.Fprintln(s.err, "Choose an existing account export file.")
		return "", false
	}
	return path, true
}

func menuTransfer(s ioStreams) {
	menuLoop(s, "Import / export", func() []menuItem {
		return []menuItem{
			{label: "Export accounts…", hint: "export, codex export", run: stay(func(s ioStreams) { menuMoveAccounts(s, true) })},
			{label: "Import accounts…", hint: "import, codex import", run: stay(func(s ioStreams) { menuMoveAccounts(s, false) })},
			{label: "Copy the old claude-swap store…", hint: "migrate", run: menuMigrate},
			// purge asks its own question, which no flag answers; codex
			// purge's --yes answers the one the menu asked.
			menuShow("Remove all Claude data…", "purge"),
			menuAct("Remove all Codex data…", "Remove all Codex data?",
				[]string{"Every Codex account and all of tycswap's Codex data go; this cannot be undone."}, "codex", "purge", "--yes"),
		}
	})
}

// menuMigrate shows the dry run first, then copies on a confirmation.
func menuMigrate(s ioStreams) int {
	if menuRun(s, "migrate", "--dry-run") == 0 {
		menuDo(s, "Copy the old claude-swap store now?", []string{"The dry run above shows what is copied."}, "migrate")
	}
	return menuStay
}

func menuMoveAccounts(s ioStreams, export bool) {
	provider, ok := menuChoose(s, "Which accounts?", []string{"Claude", "Codex"})
	if !ok {
		return
	}
	// The parser takes the file right after the verb, the options after it.
	args, opts := []string{}, []string{}
	name, display := reporting.ProviderClaude, "Claude"
	if provider == 1 {
		name, display = reporting.ProviderCodex, "Codex"
		args = append(args, "codex")
	}
	var selected *reporting.AccountSnapshot
	if export {
		args = append(args, "export")
		scope, ok := menuChoose(s, "Export which accounts?", []string{"All " + display + " accounts", "Choose one account…"})
		if !ok {
			return
		}
		if scope == 1 {
			a, code := menuSelectProviderAccount(s, "Export which account?", name)
			if code != 0 {
				return
			}
			selected = &a
			opts = append(opts, "--account", a.Number)
		}
		if provider == 0 {
			full, ok := menuChoose(s, "Export what?", []string{"Accounts and their logins", "Also the full ~/.claude.json (--full)"})
			if !ok {
				return
			}
			if full == 1 {
				opts = append(opts, "--full")
			}
		}
	} else {
		args = append(args, "import")
	}
	initial := ""
	if export {
		initial = name + "-accounts.tycswap"
	}
	path, ok := menuTransferFile(s, export, initial)
	if !ok {
		return
	}
	question, above := "Export to this file?", []string{path, "The file contains account tokens."}
	if !export {
		mode, ok := menuChoose(s, "Accounts already saved here", []string{"Keep existing accounts", "Replace matching accounts"})
		if !ok {
			return
		}
		question, above = "Import accounts from this file?", []string{path, "Matching accounts already saved here are kept."}
		if mode == 1 {
			opts = append(opts, "--force")
			above[1] = "Matching accounts already saved here are replaced."
		}
	}
	if !menuConfirm(s, question, above...) {
		return
	}
	if selected != nil && !menuAccountCurrent(s, *selected) {
		return
	}
	menuRun(s, append(append(args, path), opts...)...)
}
