//go:build linux

package cli

import (
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
	"golang.org/x/mod/semver"

	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/update"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/version"
)

// menuNow is the header's clock; tests fix it.
var menuNow = time.Now

// menuVersion is the version the header names: this binary's, after an
// upgrade from the menu the installed one's.
var menuVersion = version.Version

// menuInstalledVersion is the version of the binary on disk, which an
// upgrade replaced; this binary's when it gives none.
var menuInstalledVersion = func() string {
	out, err := exec.Command(exePath(), "--version").Output()
	fields := strings.Fields(string(out))
	if err != nil || len(fields) == 0 {
		return version.Version
	}
	v := "v" + strings.TrimPrefix(fields[len(fields)-1], "v")
	if !semver.IsValid(v) {
		return version.Version
	}
	return v
}

// menuWidth is the terminal's width, 80 when it reports none.
func menuWidth(w io.Writer) int {
	if f, ok := w.(*os.File); ok {
		if width, _, err := term.GetSize(f.Fd()); err == nil && width > 0 {
			return width
		}
	}
	return 80
}

// menuLogin is one login a Claude account must sign in.
type menuLogin struct{ lineage, num string }

// menuNeededLogins is every login the login model asks a sign-in for, in
// roster order.
func menuNeededLogins(accounts []reporting.AccountSnapshot) []menuLogin {
	var out []menuLogin
	for _, a := range accounts {
		if a.ProviderName() != reporting.ProviderClaude || a.Logins == nil {
			continue
		}
		for _, l := range a.Logins.Needed() {
			out = append(out, menuLogin{l.Lineage, a.Number})
		}
	}
	return out
}

// menuHeader is the status above the top screen, from cached state only: the
// snapshot reads the usage cache without fetching or refreshing a token, the
// update notice the last answer the update check stored.
func menuHeader(accounts []reporting.AccountSnapshot, readErr error, root string, width int) []string {
	now := menuNow()
	claude, codex, agy := 0, 0, 0
	for _, a := range accounts {
		switch a.ProviderName() {
		case reporting.ProviderCodex:
			codex++
		case reporting.ProviderAgy:
			agy++
		default:
			claude++
		}
	}
	head := fmt.Sprintf("tycswap %s · auto-switch %s", strings.TrimPrefix(menuVersion, "v"), onOffWord(autoSwitchOn(root)))
	if readErr == nil {
		head += " · " + plural(claude, "account")
	}
	if codex > 0 {
		head += fmt.Sprintf(" · %d Codex", codex)
	}
	if agy > 0 {
		head += fmt.Sprintf(" · %d Agy", agy)
	}
	lines := []string{head}
	lines = append(lines, menuLiveLogins(accounts, now)...)
	if readErr != nil {
		lines = append(lines, "  ! accounts unavailable: "+termsafe.Strip(readErr.Error()))
	} else if len(accounts) == 0 {
		lines = append(lines, "  ! No account yet: Add account… signs one in")
	}
	if line := menuSignInWarning(menuNeededLogins(accounts)); line != "" {
		lines = append(lines, line)
	}
	if latest := menuCachedRelease(root, now); latest != "" {
		lines = append(lines, "  ! Update waiting: tycswap "+strings.TrimPrefix(latest, "v")+" (Update and version…)")
	}
	for i, line := range lines {
		lines[i] = menuTruncate(line, width)
	}
	return lines
}

// menuLiveLogins is one line per live login: the default login, the Fable
// store and the selected Mythos login, with the windows list shows.
func menuLiveLogins(accounts []reporting.AccountSnapshot, now time.Time) []string {
	type row struct {
		name, family string
		a            reporting.AccountSnapshot
	}
	var rows []row
	for _, pick := range []struct {
		name, family string
		live         func(reporting.AccountSnapshot) bool
	}{
		{"default", "", func(a reporting.AccountSnapshot) bool { return a.IsActive }},
		{"Fable", "fable", func(a reporting.AccountSnapshot) bool { return a.FableLogin != nil && a.FableLogin.Live }},
		{"Mythos", "mythos", func(a reporting.AccountSnapshot) bool { return a.MythosLogin != nil && a.MythosLogin.Live }},
	} {
		i := slices.IndexFunc(accounts, func(a reporting.AccountSnapshot) bool {
			return a.ProviderName() == reporting.ProviderClaude && pick.live(a)
		})
		if i >= 0 {
			rows = append(rows, row{pick.name, pick.family, accounts[i]})
		}
	}
	numWidth, emailWidth := 0, 0
	for _, r := range rows {
		numWidth = max(numWidth, len(r.a.Number)+1)
		emailWidth = max(emailWidth, utf8.RuneCountInString(termsafe.Strip(r.a.Email)))
	}
	var out []string
	shown := map[string]bool{}
	for _, r := range rows {
		email := termsafe.Strip(r.a.Email)
		line := fmt.Sprintf("  %-8s %-*s %s", r.name, numWidth, "#"+r.a.Number, email)
		if figures := menuLoginUsage(r.a, r.family, now, shown[r.a.Number]); figures != "" {
			line += strings.Repeat(" ", emailWidth-utf8.RuneCountInString(email)+4) + figures
		}
		shown[r.a.Number] = true
		out = append(out, line)
	}
	return out
}

// menuLoginUsage is a login's usage on one line: list's figures as of now
// ("7d 12% · Fable 40%", with list's age note for an old reading) or, at a
// limit, list's wording and when the limiting windows renew ("at limit:
// Mythos · back Dec 5"). A repeated account shows only a limit.
func menuLoginUsage(a reporting.AccountSnapshot, family string, now time.Time, repeated bool) string {
	if a.Kind == "api_key" {
		return "API key"
	}
	if family != "" {
		a.Usage = a.Usage.AccountReading()
	}
	decision, _ := a.Usage.DecisionValue().(map[string]any)
	u := oauth.NewUsage(oauth.AsOf(decision, now))
	var limiting []string
	var back time.Time
	if family != "" {
		limiting, back = oauth.LimitingWindows(u, oauth.FamilyWindows(u, family))
	} else if a.AtLimit {
		limiting, back = oauth.LimitingWindows(u, a.LimitingWindows)
	}
	if len(limiting) > 0 {
		line := "at limit: " + termsafe.Strip(strings.Join(limiting, ", "))
		if !back.IsZero() {
			line += " · back " + menuWhen(back, now)
		}
		return line
	}
	if repeated {
		return ""
	}
	if a.Usage.Sentinel != "" {
		return reporting.SentinelNoteFor(a.Usage.Sentinel, a.Number, a.DefaultLogin())
	}
	if a.Usage.LastGood == nil {
		return "usage unavailable"
	}
	// list's age note past usage.ServeTTLS; past usage.TrustMaxAgeS, the
	// oldest reading the engine trusts, the figures are no longer shown.
	if a.Usage.FetchedAt == nil {
		return "usage not known"
	}
	fetched := time.Unix(0, int64(*a.Usage.FetchedAt*1e9))
	age, ago := now.Sub(fetched).Seconds(), printer.FormatAgeAt(fetched, now)
	if age > usage.TrustMaxAgeS {
		return "usage not known (last read " + ago + ")"
	}
	line := menuFigures(oauth.AsOf(a.Usage.LastGood, now))
	if age > usage.ServeTTLS {
		line += " · " + ago
	}
	return line
}

// menuFigures is list's usage rows as one line: 5h, 7d, then each scoped
// window by name.
func menuFigures(u map[string]any) string {
	var parts []string
	pct := func(label string, w any) {
		if m, ok := w.(map[string]any); ok && len(m) > 0 {
			if v, ok := asNumber(m["pct"]); ok {
				parts = append(parts, fmt.Sprintf("%s %.0f%%", label, v))
			}
		}
	}
	pct("5h", u["five_hour"])
	pct("7d", u["seven_day"])
	if scoped, ok := u["scoped"].([]any); ok {
		for _, w := range scoped {
			if m, ok := w.(map[string]any); ok {
				name, _ := m["name"].(string)
				pct(termsafe.Strip(name), m)
			}
		}
	}
	if len(parts) == 0 {
		return "usage unavailable"
	}
	return strings.Join(parts, " · ")
}

func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case interface{ Float64() (float64, error) }:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

// menuWhen is when the limiting windows renew: a time today, else the date.
func menuWhen(latest, now time.Time) string {
	local, today := latest.In(time.Local), now.In(time.Local)
	if local.YearDay() == today.YearDay() && local.Year() == today.Year() {
		return local.Format("15:04")
	}
	return local.Format("Jan 2")
}

// menuSignInWarning names the logins to sign in: "3 logins need a sign-in:
// Mythos on 7, 11, 12".
func menuSignInWarning(needed []menuLogin) string {
	if len(needed) == 0 {
		return ""
	}
	var groups []string
	for _, lineage := range reporting.Lineages {
		var nums []string
		for _, l := range needed {
			if l.lineage == lineage {
				nums = append(nums, l.num)
			}
		}
		if len(nums) > 0 {
			groups = append(groups, menuLineageWord(lineage)+" on "+strings.Join(nums, ", "))
		}
	}
	verb := "logins need"
	if len(needed) == 1 {
		verb = "login needs"
	}
	return fmt.Sprintf("  ! %d %s a sign-in: %s", len(needed), verb, strings.Join(groups, "; "))
}

func menuLineageWord(lineage string) string {
	switch lineage {
	case reporting.LineageFable:
		return "Fable"
	case reporting.LineageMythos:
		return "Mythos"
	}
	return "default"
}

// menuCachedRelease is the newer release the last update check stored, at
// any age; "" without one, and on a checkout build. It never asks the
// release page.
func menuCachedRelease(root string, now time.Time) string {
	cached, ok := update.ReadCache(filepath.Join(root, "cache", "update_check.json"), math.Inf(1), float64(now.Unix()))
	latest, _ := cached.(string)
	if !ok || update.CheckoutVersion(menuVersion) || !semver.IsValid(latest) || !semver.IsValid(menuVersion) || semver.Compare(latest, menuVersion) <= 0 {
		return ""
	}
	return latest
}
