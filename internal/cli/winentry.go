package cli

import (
	"fmt"
	"slices"
)

func nativeWindowsOnlyLine() string {
	name := brandName()
	return name + " runs in WSL; the Windows build is the tray only (" + name + " app --remote URL --token-file PATH)."
}

func nativeWindowsMain(prog string, argv []string, s ioStreams) int {
	if len(argv) == 0 || argv[0] != "app" {
		fmt.Fprintln(s.err, nativeWindowsOnlyLine())
		return 1
	}
	args := argv[1:]
	if slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		fmt.Fprintln(s.err, nativeWindowsOnlyLine())
		return 1
	}
	o, err := parseAppArgs(args)
	if err != nil {
		if appTargetsRemote(args) {
			return subError(prog+" app", s.err, err.Error())
		}
		fmt.Fprintln(s.err, nativeWindowsOnlyLine())
		return 1
	}
	if o.remote == "" {
		fmt.Fprintln(s.err, nativeWindowsOnlyLine())
		return 1
	}
	if o.autostart != "" {
		return appAutostart(o.autostart, autostartConfig(o), s)
	}
	s = releaseAppConsole(s)
	return runRemoteApp(o, s)
}

// appTargetsRemote scans args using parseAppArgs's value-flag table to tell
// whether a failed `app` invocation targeted `--remote` (including a dangling
// `--remote` without a value, which takes precedence over the non-remote catch-all).
func appTargetsRemote(args []string) bool {
	targeted := false
	for i := 0; i < len(args); i++ {
		name, inlineVal, hasInline, isVal := matchAppValueFlag(args[i])
		if !isVal {
			continue
		}
		if hasInline {
			if name == "--remote" {
				targeted = inlineVal != ""
			}
			continue
		}
		if i+1 >= len(args) {
			if name == "--remote" {
				targeted = true
			}
			continue
		}
		i++
		if name == "--remote" {
			targeted = args[i] != ""
		}
	}
	return targeted
}
