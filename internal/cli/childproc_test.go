package cli

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/update"
)

// childRoleEnv makes the test binary play a child process instead of running
// tests, for the detached start, fake Claude Code and Windows console hand-off.
var childRoleEnv = brand.Sanitized().EnvPrefix + "_TEST_CHILD"

var (
	initExtraTestMain = func() {}
	runExtraTestChild = func(string) int { return 2 }
)

func TestMain(m *testing.M) {
	if role := os.Getenv(childRoleEnv); role != "" {
		os.Exit(runTestChild(role))
	}
	if len(os.Args) > 1 && (os.Args[1] == "app" || os.Args[1] == "_placement-ask") {
		fmt.Fprintf(os.Stderr, "test binary started as an %s child; refusing to run the tests\n", os.Args[1])
		os.Exit(3)
	}
	releaseAppConsole = func(s ioStreams) ioStreams { return s }
	restartSelf = func(string) error {
		fmt.Fprintln(os.Stderr, "restartSelf called without a test stub; not restarting the test binary")
		return errors.New("restartSelf is stubbed in tests")
	}
	update.ReleasesURL = "https://127.0.0.1:1/releases"
	initExtraTestMain()
	os.Exit(m.Run())
}

func runTestChild(role string) int {
	if role == "release-console" {
		before, std := consoleCountForTest(), stdHandlesForTest()
		s := releaseOwnConsole(ioStreams{in: os.Stdin, out: os.Stdout, err: os.Stderr})
		fmt.Fprintf(s.err, "count before: %d\nreleased\nconsole: %v\nreused handles: %s\n", before, hasConsole(), reusedHandlesAfterGC(std))
		return 0
	}
	return runExtraTestChild(role)
}
