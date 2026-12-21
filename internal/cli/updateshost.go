package cli

import (
	"os"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/update"
)

const updateApplyTimeout = 25 * time.Minute

var checkoutCommand = strings.TrimPrefix(update.CheckoutHint, "built from a checkout: ")

func upgradeHint(exe string, plat platform.Platform) string {
	return methodHint(upgradePlan(exe), plat)
}

var buildSource = update.DetectBuildSource

func upgradePlan(exe string) update.Plan {
	home, _ := os.UserHomeDir()
	return update.UpgradePlan(buildSource(), exe, os.Getenv, home)
}

func methodHint(p update.Plan, plat platform.Platform) string {
	switch {
	case p.Method == update.MethodCheckout:
		return checkoutCommand
	case p.Method == update.MethodPackageManager:
		return p.Updater()
	case p.Method == update.MethodGoInstall && plat == platform.Windows,
		p.Method == update.MethodGoInstallElsewhere:
		return "go install " + update.ModulePath + "@latest"
	case p.Method == update.MethodGoInstall, p.Method == update.MethodDownload:
		return ""
	}
	return "download it from " + update.ReleasesURL
}

func brandName() string { return brand.Sanitized().Name }

func lastOutputLine(out, fallback string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return fallback
}
