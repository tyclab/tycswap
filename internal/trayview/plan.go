package trayview

import (
	"net/url"
	"strings"
)

const Granted = "granted"

// FableUnknown is a row's "fableBy" where nothing says whether it runs Fable.
const FableUnknown = "unknown"

const FileFollowupNote = "New account is active on your next message — no restart needed."

func PlanExcludesFable(plan string) bool {
	plan = strings.ToLower(strings.TrimSpace(plan))
	return plan == "pro" || plan == "free"
}

func Host(baseURL string) string {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return ""
	}
	return u.Host
}
