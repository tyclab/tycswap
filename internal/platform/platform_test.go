package platform

import "testing"

func TestStringAndIsWindowsConsistent(t *testing.T) {
	cases := map[Platform]string{
		Linux:   "linux",
		WSL:     "wsl",
		Windows: "windows",
		Unknown: "unknown",
	}
	for p, want := range cases {
		if got := p.String(); got != want {
			t.Errorf("%v.String() = %q, want %q", int(p), got, want)
		}
	}
	// Detect and IsWindows must agree about Windows.
	if (Detect() == Windows) != IsWindows() {
		t.Errorf("Detect()==Windows (%v) disagrees with IsWindows() (%v)", Detect() == Windows, IsWindows())
	}
}

func TestZeroPlatformIsNoSystem(t *testing.T) {
	var zero Platform
	for _, named := range []Platform{Linux, WSL, Windows, Unknown} {
		if zero == named {
			t.Fatalf("zero Platform matches %s (%d)", named, named)
		}
	}
	if got := zero.String(); got != "unknown" {
		t.Errorf("zero Platform.String() = %q, want \"unknown\"", got)
	}
}
