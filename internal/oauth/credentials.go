//go:build linux

// Credential-shape helpers: OAuth-payload extraction, access-token extraction,
// near-expiry test, and the debug token-status summary.
//
// Implements extract_access_token, extract_oauth_data,
// is_oauth_token_expired, build_token_status. Credentials
// are a JSON string whose top-level object may carry a claudeAiOauth object; expiresAt is epoch milliseconds.

package oauth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/tyclab/tycswap/internal/ccfile"
)

// decodeCredsMap parses a credentials JSON string into a map using json.Number
// (preserving int-vs-float), returning nil,false when the payload is not a JSON
// object.
func decodeCredsMap(creds string) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader([]byte(creds)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	m, ok := v.(map[string]any)
	return m, ok
}

// ExtractOAuthData returns the claudeAiOauth object from a credentials JSON
// string, or nil. Returns nil on invalid JSON, a non-object payload, or a
// missing/non-object claudeAiOauth (guarding data being a dict before
// the .get chain).
func ExtractOAuthData(creds string) map[string]any {
	m, ok := decodeCredsMap(creds)
	if !ok {
		return nil
	}
	oauth, ok := m["claudeAiOauth"].(map[string]any)
	if !ok {
		return nil
	}
	return oauth
}

// AccountOnly drops the seat-wide keys; a blob without any returns byte for byte, else re-encoded compact as Claude Code writes it.
func AccountOnly(creds string) string {
	m, ok := decodeCredsMap(creds)
	if !ok {
		return creds
	}
	dropped := false
	for _, key := range ccfile.SeatWideKeys {
		if _, present := m[key]; present {
			delete(m, key)
			dropped = true
		}
	}
	if !dropped {
		return creds
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return creds
	}
	return string(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
}

// SameAccountBlock reports whether a and b hold the same account part: equal
// once the seat-wide keys are set aside, whatever their key order or
// whitespace. Texts that are not JSON objects compare as bytes.
func SameAccountBlock(a, b string) bool {
	ma, okA := decodeCredsMap(a)
	mb, okB := decodeCredsMap(b)
	if !okA || !okB {
		return a == b
	}
	for _, key := range ccfile.SeatWideKeys {
		delete(ma, key)
		delete(mb, key)
	}
	return reflect.DeepEqual(ma, mb)
}

// ExtractAccessToken returns the OAuth access token from a credentials JSON
// string, or "" when absent/invalid. "" mirrors Python's None for the
// callers' `if not access_token` checks.
func ExtractAccessToken(creds string) string {
	oauth := ExtractOAuthData(creds)
	if oauth == nil {
		return ""
	}
	tok, _ := oauth["accessToken"].(string)
	return tok
}

// TokensWiped: creds is a JSON object with neither an access nor a refresh
// token under claudeAiOauth, as Claude Code leaves a rejected login.
func TokensWiped(creds string) bool {
	if _, ok := decodeCredsMap(creds); !ok {
		return false
	}
	oauth := ExtractOAuthData(creds)
	access, _ := oauth["accessToken"].(string)
	refresh, _ := oauth["refreshToken"].(string)
	return access == "" && refresh == ""
}

// ExpiresAtMS is the login's expiresAt in epoch milliseconds; ok is false
// when it is missing or not a number.
func ExpiresAtMS(creds string) (float64, bool) {
	return numFloat(ExtractOAuthData(creds)["expiresAt"])
}

// SignInEnds is when the sign-in behind the login ends, the zero time when
// the credential does not say. A token refresh does not move it.
func SignInEnds(creds string) time.Time {
	ms, ok := numFloat(ExtractOAuthData(creds)["refreshTokenExpiresAt"])
	if !ok || ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(ms)).UTC()
}

// SignInEnded: ends has come by now; the zero time, no recorded end, never has.
func SignInEnded(ends, now time.Time) bool {
	return !ends.IsZero() && !now.Before(ends)
}

// SignedInLater: a's sign-in is later than b's; copies of one differ by seconds.
func SignedInLater(a, b string) bool {
	endA, endB := SignInEnds(a), SignInEnds(b)
	return !endB.IsZero() && endA.Sub(endB) > time.Minute
}

// expiresAt is epoch milliseconds; a non-numeric value counts as not expired.
func IsOAuthTokenExpired(expiresAt any, now time.Time) bool {
	ms, ok := numFloat(expiresAt)
	if !ok {
		return false
	}
	nowMs := now.UnixMilli()
	return nowMs+OAuthExpiryBufferMS >= int64(ms)
}

// BuildTokenStatus returns a short debug summary of stored OAuth token state,
// or ok=false when the credential carries no OAuth data. now is
// injected for testing.
func BuildTokenStatus(creds string, now time.Time) (string, bool) {
	oauth := ExtractOAuthData(creds)
	if oauth == nil {
		return "", false
	}
	refreshStr := "no"
	if truthyStr(oauth["refreshToken"]) {
		refreshStr = "yes"
	}
	expiresAt := oauth["expiresAt"]
	ms, ok := numFloat(expiresAt)
	if !ok {
		return fmt.Sprintf("oauth: unknown expiry, refresh token %s", refreshStr), true
	}
	expiresUTC := time.UnixMilli(int64(ms)).UTC()
	state := "fresh"
	if IsOAuthTokenExpired(expiresAt, now) {
		state = "expired"
	}
	countdown, clock := formatResetAt(expiresUTC, now)
	return fmt.Sprintf(
		"oauth: %s, refresh token %s, expires %s in %s",
		state, refreshStr, clock, countdown,
	), true
}
