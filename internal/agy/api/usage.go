//go:build linux

package api

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/oauth"
)

const (
	SentinelMissingAuth     = "MissingAuth"
	SentinelCLINotFound     = "agy not found"
	SentinelReloginRequired = "relogin required"
	SentinelTimeout         = "timeout"
	SentinelCanceled        = "canceled"
	SentinelCLIError        = "agy error"
	SentinelBadResponse     = "bad-response"
)

type UsageFetch struct {
	Usage          map[string]any
	Meters         []oauth.Meter
	UpdatedPayload map[string]any
	Sentinel       string
	RetryAfterS    *float64
}

func normalizeResetTime(raw any) string {
	s, ok := raw.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.IsZero() {
		return ""
	}
	return formatUTCPlusZero(t)
}

func formatUTCPlusZero(t time.Time) string {
	u := t.UTC()
	s := u.Format("2006-01-02T15:04:05")
	if us := u.Nanosecond() / 1000; us != 0 {
		s += fmt.Sprintf(".%06d", us)
	}
	return s + "+00:00"
}

func strField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func usedPctFromBucket(b map[string]any) (float64, bool) {
	if remVal, has := b["remaining_fraction"]; has && remVal != nil {
		rem, ok := number(remVal)
		if !ok || math.IsNaN(rem) || math.IsInf(rem, 0) {
			return 0, false
		}
		if rem < 0 {
			rem = 0
		} else if rem > 1 {
			rem = 1
		}
		return math.Round((1.0-rem)*1000) / 10, true
	}
	if dis, _ := b["disabled"].(bool); dis {
		return 100, true
	}
	if amtVal, has := b["remaining_amount"]; has && amtVal != nil {
		amt, ok := number(amtVal)
		if !ok || math.IsNaN(amt) || math.IsInf(amt, 0) {
			return 0, false
		}
		if amt <= 0 {
			return 100, true
		}
		return 0, false
	}
	if normalizeResetTime(b["reset_time"]) != "" {
		return 100, true
	}
	return 0, false
}

func bucketWindowSlot(b map[string]any) string {
	win := strings.ToLower(strField(b, "window"))
	id := strings.ToLower(strField(b, "id"))
	switch {
	case win == "5h" || strings.Contains(win, "5h") || strings.HasSuffix(id, "-5h"):
		return "five_hour"
	case win == "weekly" || win == "7d" || strings.Contains(win, "week") || strings.HasSuffix(id, "-weekly") || strings.HasSuffix(id, "-7d"):
		return "seven_day"
	}
	return ""
}

func bucketEntry(b map[string]any, now time.Time) (map[string]any, float64, bool) {
	pct, ok := usedPctFromBucket(b)
	if !ok {
		return nil, 0, false
	}
	var pctVal any = pct
	if pct == math.Trunc(pct) {
		pctVal = int(pct)
	}
	entry := map[string]any{"pct": pctVal}
	if resetsAt := normalizeResetTime(b["reset_time"]); resetsAt != "" {
		entry["resets_at"] = resetsAt
		if cd, ck, ok := oauth.FormatReset(resetsAt, now); ok {
			entry["countdown"] = cd
			entry["clock"] = ck
		}
	}
	return entry, pct, true
}

func normalizeGroupName(name string) string {
	trimmed := strings.TrimSpace(name)
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "claude") && strings.Contains(lower, "gpt") {
		return "Claude/GPT"
	}
	trimmed = strings.TrimSuffix(trimmed, " Models")
	trimmed = strings.TrimSuffix(trimmed, " models")
	if trimmed == "" {
		return "Other"
	}
	return trimmed
}

func isPrimaryGroup(name string, buckets []any) bool {
	if strings.Contains(strings.ToLower(name), "gemini") {
		return true
	}
	for _, raw := range buckets {
		if b, ok := raw.(map[string]any); ok {
			if strings.HasPrefix(strings.ToLower(strField(b, "id")), "gemini-") {
				return true
			}
		}
	}
	return false
}

func BuildUsageResult(data any) map[string]any {
	return buildUsageResult(data, time.Now().UTC())
}

func extractQuotaGroups(data any) ([]struct {
	name    string
	buckets []any
}, bool) {
	env, ok := data.(map[string]any)
	if !ok {
		return nil, false
	}
	if status := strField(env, "status"); status != "" && !strings.EqualFold(status, "SUCCESS") {
		return nil, false
	}
	cmd, ok := env["command"].(map[string]any)
	if !ok {
		return nil, false
	}
	if name := strField(cmd, "name"); name != "" && name != "usage" {
		return nil, false
	}
	payload, ok := cmd["data"].(map[string]any)
	if !ok {
		return nil, false
	}
	rawGroups, ok := payload["groups"].([]any)
	if !ok || len(rawGroups) == 0 {
		return nil, false
	}
	groups := make([]struct {
		name    string
		buckets []any
	}, 0, len(rawGroups))
	for _, rg := range rawGroups {
		gm, ok := rg.(map[string]any)
		if !ok {
			return nil, false
		}
		bs, _ := gm["buckets"].([]any)
		if len(bs) == 0 {
			continue
		}
		groups = append(groups, struct {
			name    string
			buckets []any
		}{name: strField(gm, "name"), buckets: bs})
	}
	return groups, len(groups) > 0
}

func buildUsageResult(data any, now time.Time) map[string]any {
	groups, ok := extractQuotaGroups(data)
	if !ok {
		return nil
	}

	primaryIdx := 0
	for i, g := range groups {
		if isPrimaryGroup(g.name, g.buckets) {
			primaryIdx = i
			break
		}
	}

	result := map[string]any{}
	slotPct := map[string]float64{}
	for _, rb := range groups[primaryIdx].buckets {
		bm, ok := rb.(map[string]any)
		if !ok {
			return nil
		}
		slot := bucketWindowSlot(bm)
		if slot == "" {
			slot = "five_hour"
			if _, taken := result["five_hour"]; taken {
				slot = "seven_day"
			}
		}
		// Reject the snapshot if any primary bucket cannot be scored, and keep the fuller of two buckets on one window, so an exhausted window is never hidden.
		entry, pct, ok := bucketEntry(bm, now)
		if !ok {
			return nil
		}
		if prev, taken := slotPct[slot]; taken && prev >= pct {
			continue
		}
		result[slot], slotPct[slot] = entry, pct
	}

	var scoped []map[string]any
	for i, g := range groups {
		if i == primaryIdx {
			continue
		}
		var bestEntry map[string]any
		var bestPct float64
		var bestIsWeekly bool
		for _, rb := range g.buckets {
			bm, ok := rb.(map[string]any)
			if !ok {
				return nil
			}
			entry, pct, ok := bucketEntry(bm, now)
			if !ok {
				return nil
			}
			weekly := bucketWindowSlot(bm) == "seven_day"
			if bestEntry == nil || pct > bestPct || (pct == bestPct && weekly && !bestIsWeekly) {
				bestEntry = entry
				bestPct = pct
				bestIsWeekly = weekly
			}
		}
		if bestEntry != nil {
			bestEntry["name"] = normalizeGroupName(g.name)
			scoped = append(scoped, bestEntry)
		}
	}
	if len(scoped) > 0 {
		rawScoped := make([]any, len(scoped))
		for i := range scoped {
			rawScoped[i] = scoped[i]
		}
		result["scoped"] = rawScoped
	}

	if len(result) == 0 {
		return nil
	}
	return result
}

// Meters lists every bucket of every quota group as reported, named by group
// and bucket, which normalization folds to one window per slot or group.
func Meters(data any) []oauth.Meter {
	groups, _ := extractQuotaGroups(data)
	var out []oauth.Meter
	for _, g := range groups {
		for _, rb := range g.buckets {
			b, _ := rb.(map[string]any)
			pct, ok := usedPctFromBucket(b)
			if !ok {
				continue
			}
			id := strField(b, "id")
			if id == "" {
				id = strField(b, "window")
			}
			m := oauth.Meter{Name: g.name + "/" + id, Scope: normalizeGroupName(g.name), Pct: pct,
				ResetsAt: normalizeResetTime(b["reset_time"])}
			switch bucketWindowSlot(b) {
			case "five_hour":
				m.DurationS = 5 * 3600
			case "seven_day":
				m.DurationS = 7 * 86400
			}
			out = append(out, m)
		}
	}
	return out
}
