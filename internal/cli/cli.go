package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mattn/go-isatty"

	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/sessprofile"
)

// ioStreams bundles the CLI's own I/O (the switcher's human output still goes
// to os.Stdout, matching Python). Injected so tests capture what the front
// controller itself writes.
type ioStreams struct {
	in  io.Reader
	out io.Writer
	err io.Writer
}

// Main is the process entry point. cmd/tycswap does os.Exit(cli.Main()).
func Main() int {
	printer.ForceUTF8Output() // spec 08§1 step 1 (force_utf8_output)
	// _use_native_tls (step 2) is intentionally dropped — Go's crypto/tls uses
	// the platform verifier natively (DESIGN Deviation 4).

	prog := progName(os.Args[0])
	streams := ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr}
	installSigint(streams)
	return awaitExit(run(prog, os.Args[1:], streams, isTTY(os.Stdin), isTTY(os.Stdout) && isTTY(os.Stderr)))
}

// run is the testable front controller. argv excludes the program name.
func run(prog string, argv []string, s ioStreams, stdinTTY, stdoutTTY bool) int {
	if len(argv) > 0 && argv[0] == "_placement-ask" {
		return sessionAskerCommand(argv[1:])
	}
	if len(argv) > 0 && argv[0] == "start" {
		return startCommand(prog, argv[1:], s)
	}
	menuKeepLaunch()
	dropFableStoreEnv()
	if len(argv) > 0 && removedProfileCommands[argv[0]] {
		return removedProfileCommand(prog, argv[0], s.err)
	}
	if len(argv) > 1 && argv[0] == "recovery" && argv[1] == "record" {
		return removedRecoveryCommand(prog, s.err)
	}
	// Profile-aware launchers and hooks retain the inherited Claude profile.
	hook := len(argv) > 1 && argv[0] == "groups" && argv[1] == "guard"
	if !hook {
		neutralizePinnedSessionProfile(s.err)
	}

	printOldStoreHint(argv, s.err)

	// The store holds credentials and the lock file: before any command reads
	// or writes it, refuse one another local user owns and make one that is
	// writable by group or other private; a mode chmod cannot change is one
	// warning line on stderr.
	if !isHelpOrVersion(argv) {
		warning, err := paths.CheckPrivateRoot(paths.GetBackupRoot())
		if err != nil {
			errorTo(s.err, err.Error())
			return 1
		}
		if warning != "" {
			fmt.Fprintln(s.err, printer.Yellowed("warning: "+warning))
		}
		// The engine's on/off lives in settings.json, where every tick path
		// reads it; a choice the app remembered elsewhere moves there before
		// any command looks. Housekeeping, so it never fails the command.
		if err := migrateAutoSwitchChoice(paths.GetBackupRoot()); err != nil {
			logging.New(paths.GetBackupRoot(), debugRequested(argv)).Debugf("auto-switch choice not moved to settings.json: %v", err)
		}
	}

	if humanTerminal(stdinTTY, stdoutTTY) {
		if code, handled := promptMissingArguments(argv, s); handled {
			return code
		}
	}

	// Pre-dispatch on the first token (spec 08§1 step 4). Each must be the
	// first argument (DESIGN Deviation 10): `tycswap --debug auto` is unsupported.
	if len(argv) > 0 {
		switch argv[0] {
		case "menu":
			return menuCommand(prog, argv[1:], s, stdinTTY && stdoutTTY)
		case "groups":
			return groupsCommand(prog, argv[1:], s)
		case "auto":
			return autoCommand(prog, argv[1:], s)
		case "config":
			return configCommand(prog, argv[1:], s)
		case "alias":
			return aliasCommand(prog, argv[1:], s)
		case "use":
			return useCommand(prog, argv[1:], s)
		case "models":
			return modelsCommand(prog, argv[1:], s)
		case "mythos":
			return mythosCommand(prog, argv[1:], s)
		case "cvp":
			return cvpCommand(prog, argv[1:], s)
		case "swap":
			return swapCommand(prog, argv[1:], s)
		case "move":
			return moveCommand(prog, argv[1:], s)
		case "codex":
			return codexCommand(prog, argv[1:], s)
		case "migrate":
			return migrateCommand(prog, argv[1:], s)
		case "fable":
			return fableCommand(prog, argv[1:], s, stdinTTY && stdoutTTY)
		case "login":
			return loginCommand(prog, argv[1:], s, stdinTTY && stdoutTTY)
		case "web":
			return webCommand(prog, argv[1:], s)
		case "app":
			return appCommand(prog, argv[1:], s)
		}
	}

	// `tycswap add --login` runs a login before it stores anything; a plain add
	// falls through to the main parser (handled == false).
	if len(argv) > 0 && (argv[0] == "add" || argv[0] == "--add-account") {
		if code, handled := addCommand(prog, argv[1:], s); handled {
			return code
		}
	}

	if len(argv) == 0 && humanTerminal(stdinTTY, stdoutTTY) {
		return runHumanMenu(prog, "", s)
	}

	// Memorable verbs → legacy flags (spec 08§1 step 6, §2).
	argv = translateSubcommand(argv)

	// Main flag parser (step 7): parse → cross-flag validate → dispatch.
	pr := parseArgs(prog, argv, s.out, s.err)
	if pr.done {
		return pr.code
	}
	if vr := crossFlagValidate(prog, pr.p, s.err); vr.done {
		return vr.code
	}
	setSigintJSON(pr.p.json)
	return dispatchMain(prog, pr.p, s)
}

// Restore the launching shell's default profile for commands outside a group.
func neutralizePinnedSessionProfile(stderr io.Writer) {
	cfg := os.Getenv("CLAUDE_CONFIG_DIR")
	if cfg == "" {
		return
	}
	if !sessprofile.IsSessionProfileDir(paths.GetBackupRoot(), cfg) {
		return
	}
	_ = os.Unsetenv("CLAUDE_CONFIG_DIR")
	advice := unpinAdvice
	if original := os.Getenv("TYCSWAP_DEFAULT_PROFILE_DIR"); os.Getenv("TYCSWAP_DEFAULT_PROFILE_UNPINNED") != "true" && filepath.IsAbs(original) && !sessprofile.IsSessionProfileDir(paths.GetBackupRoot(), original) {
		_ = os.Setenv("CLAUDE_CONFIG_DIR", original)
		advice = "Set CLAUDE_CONFIG_DIR back to " + original + " so plain claude stops using that profile."
	}
	io.WriteString(stderr, printer.Dimmed("CLAUDE_CONFIG_DIR names a retired tycswap profile; operating on the default login. "+advice)+"\n")
}

// unpinAdvice: tycswap ignores a former profile in CLAUDE_CONFIG_DIR, but
// claude, plain or through tycswap start, still reads it.
const unpinAdvice = "Unset it so plain claude stops using that profile: unset CLAUDE_CONFIG_DIR (fish: set -e CLAUDE_CONFIG_DIR; PowerShell: Remove-Item Env:CLAUDE_CONFIG_DIR)."

// removedProfileCommands are the per-account profile commands the operator
// removed on 2026-11-10 (DESIGN A92); they exit 2 like an unknown command.
var removedProfileCommands = map[string]bool{"run": true, "env": true, "map": true, "unmap": true}

func removedProfileCommand(prog, name string, stderr io.Writer) int {
	start := "Start plain claude"
	if sessprofile.IsSessionProfileDir(paths.GetBackupRoot(), os.Getenv("CLAUDE_CONFIG_DIR")) {
		start = "CLAUDE_CONFIG_DIR still names a former tycswap profile: unset it first (unset CLAUDE_CONFIG_DIR; fish: set -e CLAUDE_CONFIG_DIR; " +
			"PowerShell: Remove-Item Env:CLAUDE_CONFIG_DIR), then start plain claude"
	}
	fmt.Fprintf(stderr, "%s: error: %s %s was removed: every Claude session uses the shared default login, which tycswap switches. "+
		"%s; claude --resume <id> continues a former profile's conversation there.\n", prog, prog, name, start)
	return 2
}

// removedRecoveryCommand answers `recovery record` since the handover after a
// limit was removed (DESIGN A95). It is the lifecycle hook a former group
// session may still run (A78), so it fails open: exit 2 would block the prompt.
func removedRecoveryCommand(prog string, stderr io.Writer) int {
	fmt.Fprintf(stderr, "%s: error: %s recovery was removed: a session parked on a limit goes on when the login has room.\n", prog, prog)
	return 0
}

func isTTY(f *os.File) bool {
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}

// debugRequested reports a --debug before any "--": run() needs it before the
// command's own parser has read its flags.
func debugRequested(argv []string) bool {
	for _, tok := range argv {
		if tok == "--" {
			return false
		}
		if tok == "--debug" {
			return true
		}
	}
	return false
}

// isHelpOrVersion reports whether argv only asks for help or the version,
// which touch no store.
func isHelpOrVersion(argv []string) bool {
	if len(argv) != 1 {
		return false
	}
	switch argv[0] {
	case "-h", "--help", "help", "--version", "version", "-V":
		return true
	}
	return false
}
