//go:build linux

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/usage"
)

func confirmStartAllocation(name, allocation, model string, exhausted bool, args []string, streams ioStreams) error {
	start := fmt.Sprintf("start %d", os.Getpid())
	if newID, _ := flagValue(args, "--session-id"); sessionUUID.MatchString(newID) {
		start = newID
	} else if resumed := resumedSession(args); sessionUUID.MatchString(resumed) {
		start = resumed
	}
	where := ""
	if cwd, err := os.Getwd(); err == nil {
		where = " in " + termsafe.Strip(filepath.Base(cwd))
	}
	family := "Claude"
	if model != "" {
		family = strings.ToUpper(model[:1]) + model[1:]
	}
	question := fmt.Sprintf("Use %s’s shared quota for this %s session%s? It is allocated to %s.", termsafe.Strip(name), family, where, allocation)
	if exhausted {
		question = fmt.Sprintf("Open this %s session%s on %s’s login? It is allocated to %s. Cached usage shows no remaining %s quota.", family, where, termsafe.Strip(name), allocation, family)
	}
	if stop := slices.Index(args, "--"); stop >= 0 {
		args = args[:stop]
	}
	curStart().ask(args, model)
	ok, err := askPlacement(streams, question, start, slices.Contains(args, "-p") || slices.Contains(args, "--print"))
	answer := map[bool]string{true: "use", false: "wait"}[ok]
	if err != nil {
		answer = "unanswered"
	}
	curStart().answered(answer)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s start deferred. Start again when an eligible placement is available", family)
	}
	return nil
}

func modelLimitWindows(entry usage.UsageEntry, family string, now time.Time) ([]string, time.Time) {
	return reporting.ModelLimitWindows(entry, family, now)
}
