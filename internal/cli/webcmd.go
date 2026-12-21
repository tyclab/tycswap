package cli

import (
	"fmt"
	"html"
	neturl "net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/brand"
	"github.com/tyclab/tycswap/internal/browser"
)

var (
	browserGOOS   = runtime.GOOS
	launchBrowser = browser.Open
	userCacheDir  = os.UserCacheDir
)

const redirectFileTTL = 30 * time.Second

func redirectDir(name string) (string, error) {
	if run := os.Getenv("XDG_RUNTIME_DIR"); run != "" {
		dir := filepath.Join(run, name)
		if err := os.MkdirAll(dir, 0o700); err == nil {
			return dir, nil
		}
	}
	base, err := userCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

var openBrowser = func(url string) error {
	if browserGOOS == "windows" {
		return launchBrowser(url)
	}
	b := brand.Sanitized()
	dir, err := redirectDir(b.Name)
	if err != nil {
		return fmt.Errorf("cannot create a private directory for the redirect page: %w", err)
	}
	f, err := os.CreateTemp(dir, b.RedirectFilePrefix+"*.html")
	if err != nil {
		return fmt.Errorf("cannot write the redirect page: %w", err)
	}
	name := f.Name()
	_ = f.Chmod(0o600)
	page := "<!doctype html><meta charset=\"utf-8\"><meta http-equiv=\"refresh\" content=\"0;url=" + html.EscapeString(url) + "\"><title>" + b.DisplayName + "</title><p>Opening the " + b.DisplayName + " dashboard…</p>"
	if _, err := f.WriteString(page); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return fmt.Errorf("cannot write the redirect page: %w", err)
	}
	_ = f.Close()
	time.AfterFunc(redirectFileTTL, func() { _ = os.Remove(name) })
	return launchBrowser(fileURL(name))
}

func fileURL(path string) string {
	p := strings.ReplaceAll(filepath.ToSlash(path), `\`, "/")
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&neturl.URL{Scheme: "file", Path: p}).String()
}

var notifyContext = signal.NotifyContext
