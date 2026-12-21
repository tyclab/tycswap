//go:build linux

package update

import "testing"

func TestUpgradeHint(t *testing.T) {
	cases := []struct {
		name string
		plan Plan
		want string
	}{
		{"go-install, linux", Plan{Method: MethodGoInstall}, "Run `tycswap upgrade` to update."},
		{"download, linux", Plan{Method: MethodDownload}, "Run `tycswap upgrade` to update."},
		{"checkout", Plan{Method: MethodCheckout}, "This binary was built from a checkout: git pull && make install."},
		{"Nix", Plan{Method: MethodPackageManager, Manager: "Nix"},
			"It was installed by a package manager: update it with Nix (it is in the Nix store)."},
		{"go install by hand", Plan{Method: MethodGoInstallElsewhere}, "Run `tycswap upgrade` for upgrade instructions."},
		{"manual, linux", Plan{Method: MethodManual}, "Run `tycswap upgrade` for upgrade instructions."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := UpgradeHint(tc.plan); got != tc.want {
				t.Errorf("UpgradeHint(%+v) = %q, want %q", tc.plan, got, tc.want)
			}
		})
	}
}
