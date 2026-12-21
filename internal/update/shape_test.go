// Install-shape detection with fake paths.
package update

import (
	"path/filepath"
	"testing"
)

func TestDetectInstallShape(t *testing.T) {
	home := string(filepath.Separator) + filepath.Join("home", "fake")
	gobin := string(filepath.Separator) + filepath.Join("opt", "gobin")
	gopath := string(filepath.Separator) + filepath.Join("gopath", "custom")

	envWith := func(vals map[string]string) func(string) string {
		return func(k string) string { return vals[k] }
	}

	cases := []struct {
		name    string
		exePath string
		getenv  func(string) string
		homeDir string
		want    InstallShape
	}{
		{
			name:    "GOBIN set, binary inside it",
			exePath: filepath.Join(gobin, "tycswap"),
			getenv:  envWith(map[string]string{"GOBIN": gobin}),
			homeDir: home,
			want:    ShapeGoInstall,
		},
		{
			name:    "GOBIN set, binary elsewhere",
			exePath: filepath.Join(string(filepath.Separator), "usr", "local", "bin", "tycswap"),
			getenv:  envWith(map[string]string{"GOBIN": gobin}),
			homeDir: home,
			want:    ShapeUnknown,
		},
		{
			name:    "GOPATH set, binary in GOPATH/bin",
			exePath: filepath.Join(gopath, "bin", "tycswap"),
			getenv:  envWith(map[string]string{"GOPATH": gopath}),
			homeDir: home,
			want:    ShapeGoInstall,
		},
		{
			name:    "no GOBIN/GOPATH, binary in default $HOME/go/bin",
			exePath: filepath.Join(home, "go", "bin", "tycswap"),
			getenv:  envWith(nil),
			homeDir: home,
			want:    ShapeGoInstall,
		},
		{
			name: "GOPATH set to something else, binary still in $HOME/go/bin",
			// $HOME/go/bin is always checked, even when
			// GOPATH points elsewhere.
			exePath: filepath.Join(home, "go", "bin", "tycswap"),
			getenv:  envWith(map[string]string{"GOPATH": gopath}),
			homeDir: home,
			want:    ShapeGoInstall,
		},
		{
			name:    "no env, binary in an unrelated dir",
			exePath: filepath.Join(string(filepath.Separator), "usr", "bin", "tycswap"),
			getenv:  envWith(nil),
			homeDir: home,
			want:    ShapeUnknown,
		},
		{
			name:    "empty exePath",
			exePath: "",
			getenv:  envWith(map[string]string{"GOBIN": gobin}),
			homeDir: home,
			want:    ShapeUnknown,
		},
		{
			name:    "nil getenv treated as all-unset",
			exePath: filepath.Join(home, "go", "bin", "tycswap"),
			getenv:  nil,
			homeDir: home,
			want:    ShapeGoInstall,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectInstallShape(tc.exePath, tc.getenv, tc.homeDir)
			if got != tc.want {
				t.Errorf("DetectInstallShape(%q) = %v, want %v", tc.exePath, got, tc.want)
			}
		})
	}
}

func TestInstallShapeString(t *testing.T) {
	if got := ShapeGoInstall.String(); got != "go-install" {
		t.Errorf("ShapeGoInstall.String() = %q, want go-install", got)
	}
	if got := ShapeUnknown.String(); got != "unknown" {
		t.Errorf("ShapeUnknown.String() = %q, want unknown", got)
	}
}
