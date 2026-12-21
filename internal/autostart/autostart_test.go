package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestXDGEnableDisable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	c := Config{Home: home, Exe: "/home/me/go/bin/tycswap", GOOS: "linux"}

	if err := Enable(c); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(home, ".config", "autostart", Label+".desktop")
	body, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Desktop Entry]", "Type=Application", "Exec=/home/me/go/bin/tycswap app", "X-GNOME-Autostart-enabled=true"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("desktop entry lacks %q:\n%s", want, body)
		}
	}
	if on, _ := Enabled(c); !on {
		t.Error("Enabled = false after Enable")
	}
	if err := Disable(c); err != nil {
		t.Fatal(err)
	}
	if on, _ := Enabled(c); on {
		t.Error("Enabled = true after Disable")
	}
}

func TestXDGHonoursConfigHomeAndQuotes(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	c := Config{Home: "/ignored", Exe: `/opt/my tools/tycswap`, Args: []string{"app", `--token-file`, `/tmp/a?b/remote.token`}, GOOS: "linux"}
	if err := Enable(c); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(cfg, "autostart", Label+".desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `Exec="/opt/my tools/tycswap" app --token-file "/tmp/a?b/remote.token"`) {
		t.Errorf("Exec quoting wrong:\n%s", body)
	}
}

func TestUnsupportedPlatform(t *testing.T) {
	c := Config{Home: t.TempDir(), Exe: "/x", GOOS: "plan9"}
	if err := Enable(c); err != ErrUnsupported {
		t.Errorf("Enable = %v", err)
	}
	if err := Disable(c); err != ErrUnsupported {
		t.Errorf("Disable = %v", err)
	}
	if _, err := Enabled(c); err != ErrUnsupported {
		t.Errorf("Enabled = %v", err)
	}
}

// A remote tray's entry carries its flags on every platform:
// the Run value and the desktop entry both render
// `app --remote URL --token-file PATH`, a UNC path with a space quoted the
// way each reader expects.
func TestRemoteArgsRenderedOnEveryPlatform(t *testing.T) {
	const url = "http://127.0.0.1:7337"
	unc := `\\wsl.localhost\Ubuntu\home\me\.local\share\tycswap\remote.token`
	spaced := `\\wsl.localhost\Ubuntu-24 LTS\home\me\remote.token`

	c := Config{Home: "/h", Exe: `C:\Users\me\go\bin\tycswap.exe`, Args: []string{"app", "--remote", url, "--token-file", unc}}
	if got, want := registryCommand(c), `"C:\Users\me\go\bin\tycswap.exe" app --remote http://127.0.0.1:7337 --token-file `+unc; got != want {
		t.Errorf("Run value = %s, want %s", got, want)
	}
	c.Args[4] = spaced
	if got, want := registryCommand(c), `"C:\Users\me\go\bin\tycswap.exe" app --remote http://127.0.0.1:7337 --token-file "`+spaced+`"`; got != want {
		t.Errorf("Run value with a space = %s, want %s", got, want)
	}

	c = Config{Home: "/home/me", Exe: "/usr/local/bin/tycswap", Args: []string{"app", "--remote", url, "--token-file", "/mnt/wsl/my distro/remote.token"}}
	if entry, want := xdgDesktopEntry(c), `Exec=/usr/local/bin/tycswap app --remote http://127.0.0.1:7337 --token-file "/mnt/wsl/my distro/remote.token"`; !strings.Contains(entry, want) {
		t.Errorf("desktop entry lacks %q:\n%s", want, entry)
	}
}

func TestLabelNamesEveryEntry(t *testing.T) {
	c := Config{Home: "/h", Exe: "/x", Label: Label + ".remote"}.withDefaults()
	if got := filepath.Base(xdgPath(c)); got != "io.github.tyclab.tycswap.remote.desktop" {
		t.Errorf("desktop entry = %q", got)
	}
	if d := (Config{Home: "/h", Exe: "/x"}).withDefaults(); d.Label != Label {
		t.Errorf("default label = %q", d.Label)
	}
}

// The desktop entry names the program and says what it is, in the build's brand.
func TestEntriesCarryTheBrand(t *testing.T) {
	c := Config{Home: "/home/me", Exe: "/x", GOOS: "linux"}.withDefaults()
	entry := xdgDesktopEntry(c)
	for _, want := range []string{"Name=tycswap\n", "Comment=Claude account switcher\n"} {
		if !strings.Contains(entry, want) {
			t.Errorf("desktop entry lacks %q:\n%s", want, entry)
		}
	}
}
