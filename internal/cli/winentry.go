package cli

import (
	"fmt"
	"slices"
)

func nativeWindowsMain(prog string, argv []string, s ioStreams) int {
	name := brandName()
	wslLine := name + " runs in WSL; the Windows build is the tray only (" + name + " app --remote URL --token-file PATH)."
	if len(argv) == 0 || argv[0] != "app" {
		fmt.Fprintln(s.err, wslLine)
		return 1
	}
	args := argv[1:]
	if slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		fmt.Fprintln(s.err, wslLine)
		return 1
	}
	o, err := parseAppArgs(args)
	if err != nil {
		// Scan args using parseAppArgs's value-flag table to tell whether the
		// failed invocation targeted --remote (dangling --remote included).
		targeted := false
		for i := 0; i < len(args); i++ {
			flagName, inlineVal, hasInline, isVal := matchAppValueFlag(args[i])
			if !isVal {
				continue
			}
			if hasInline {
				if flagName == "--remote" {
					targeted = inlineVal != ""
				}
				continue
			}
			if i+1 >= len(args) {
				if flagName == "--remote" {
					targeted = true
				}
				continue
			}
			i++
			if flagName == "--remote" {
				targeted = args[i] != ""
			}
		}
		if targeted {
			return subError(prog+" app", s.err, err.Error())
		}
		fmt.Fprintln(s.err, wslLine)
		return 1
	}
	if o.remote == "" {
		fmt.Fprintln(s.err, wslLine)
		return 1
	}
	if o.autostart != "" {
		return appAutostart(o.autostart, autostartConfig(o), s)
	}
	s = releaseAppConsole(s)
	return runRemoteApp(o, s)
}
