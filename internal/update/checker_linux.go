//go:build linux

package update

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/platform"
)

func (c Checker) getenv() func(string) string {
	if c.Getenv != nil {
		return c.Getenv
	}
	return os.Getenv
}

func (c Checker) homeDir() string {
	if c.HomeDir != "" {
		return c.HomeDir
	}
	h, _ := os.UserHomeDir()
	return h
}

// CheckForUpdate returns a notice when a newer version exists, else "".
func (c Checker) CheckForUpdate(exePath, currentVersion string, plat platform.Platform) string {
	cachePath := filepath.Join(c.CacheDir, "update_check.json")
	now := clock.Seconds(c.clock())

	var latest string
	if cached, ok := ReadCache(cachePath, CacheTTL.Seconds(), now); ok {
		latest, _ = cached.(string)
	} else {
		latest = c.fetchLatestTag(plat)
		var data any
		if latest != "" {
			data = latest
		}
		_ = WriteCache(cachePath, data, now)
	}

	if latest == "" || !semver.IsValid(latest) || !semver.IsValid(currentVersion) {
		return ""
	}
	if semver.Compare(latest, currentVersion) <= 0 {
		return ""
	}

	hint := UpgradeHint(UpgradePlan(DetectBuildSource(), exePath, c.getenv(), c.homeDir()), plat)
	return fmt.Sprintf(
		"A newer version of tycswap is available (%s). You are using %s. %s",
		strings.TrimPrefix(latest, "v"), strings.TrimPrefix(currentVersion, "v"), hint,
	)
}

func (c Checker) fetchLatestTag(plat platform.Platform) string {
	ctx, cancel := context.WithTimeout(context.Background(), FetchTimeout)
	defer cancel()
	tag, err := c.latestTag(ctx, plat)
	if err != nil {
		return ""
	}
	return tag
}
