//go:build linux

package update

import (
	"testing"

	"github.com/tyclab/tycswap/internal/platform"
)

func TestUpgradeHint(t *testing.T) {
	cases := []struct {
		name string
		plan Plan
		plat platform.Platform
		want string
	}{
		{"go-install, linux", Plan{Method: MethodGoInstall}, platform.Linux, "Run `tycswap upgrade` to update."},
		{"download, linux", Plan{Method: MethodDownload}, platform.Linux, "Run `tycswap upgrade` to update."},
		{"checkout", Plan{Method: MethodCheckout}, platform.Linux, "This binary was built from a checkout: git pull && make install."},
		{"Nix", Plan{Method: MethodPackageManager, Manager: "Nix"}, platform.Linux,
			"It was installed by a package manager: update it with Nix (it is in the Nix store)."},
		{"go install by hand", Plan{Method: MethodGoInstallElsewhere}, platform.Linux, "Run `tycswap upgrade` for upgrade instructions."},
		{"manual, linux", Plan{Method: MethodManual}, platform.Linux, "Run `tycswap upgrade` for upgrade instructions."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := UpgradeHint(tc.plan, tc.plat); got != tc.want {
				t.Errorf("UpgradeHint(%+v, %v) = %q, want %q", tc.plan, tc.plat, got, tc.want)
			}
		})
	}
}
