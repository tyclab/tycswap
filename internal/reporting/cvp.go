package reporting

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/sessprofile"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
)

// CVPFields is a catalog answer as list JSON and the dashboard carry it
// (DESIGN A136): status and checkedAt, the tier of a grant, the reason of
// an unknown answer, and a later failed check kept beside a known one.
func CVPFields(r cvp.Result) map[string]any {
	out := map[string]any{"status": r.Status, "checkedAt": r.CheckedAt.UTC().Format(time.RFC3339)}
	if r.Tier != "" {
		out["tier"] = r.Tier
	}
	if r.Reason != "" {
		out["reason"] = r.Reason
	}
	if r.FailedAt != nil {
		out["failedAt"], out["failure"] = r.FailedAt.UTC().Format(time.RFC3339), r.Failure
	}
	return out
}

// OfferedFamilies are the model families a known catalog offers, sorted
// (opus, fable, mythos, sonnet, haiku); nil without a known catalog.
func OfferedFamilies(r cvp.Result) []string {
	if !r.Known() {
		return nil
	}
	out := []string{}
	for _, id := range r.Models {
		if f := ModelFamily(id); f != "" && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out
}

func cvpFieldsFor(s *store.Store, data *store.SequenceData, num string) (fields map[string]any, offered []string) {
	if r, ok := s.CVPResult(data, num); ok {
		return CVPFields(r), OfferedFamilies(r)
	}
	return nil, nil
}

// CheckCVP asks the model catalog for account num now, with a token from
// CVPToken, and keeps the answer (DESIGN A136); it returns what is kept.
// The caller holds cvp.CheckLock.
func CheckCVP(s *store.Store, num string) cvp.Result {
	now := s.Clk.Now()
	data, err := s.ReadSequence()
	if err != nil {
		return cvp.UnknownResult(now, err.Error())
	}
	_, _, org, err := s.ResolveAccountFrom(data, num)
	if err != nil {
		return cvp.UnknownResult(now, err.Error())
	}
	res := cvp.UnknownResult(now, "")
	if token, why := CVPToken(s, num); token == "" {
		res.Reason = why
	} else if s.OAuth == nil {
		res.Reason = "no network client"
	} else {
		cat, err := s.OAuth.ModelCatalog(context.Background(), token)
		res = cvp.FromCatalog(cat, err, org, now)
	}
	kept, err := cvp.Record(s.BackupDir(), store.CVPKey(data, num), res)
	if err != nil && s.Log != nil {
		s.Log.Warningf("Model catalog of Account-%s not kept: %v", num, err)
	}
	if s.Log != nil {
		s.Log.Infof("Model catalog of Account-%s: %s", num, CVPSummary(res))
	}
	return kept
}

// CVPSummary says an answer in a few words.
func CVPSummary(r cvp.Result) string {
	switch r.Status {
	case cvp.Granted:
		return "CVP granted (" + r.Tier + ")"
	case cvp.None:
		return "no CVP grant"
	}
	return "unknown: " + r.Reason
}

// CVPLabel is the list's marker text for a check: "CVP: <tier>" for a
// grant, "CVP ?" for an unknown answer, "" for none or no check.
func CVPLabel(r cvp.Result, ok bool) string {
	switch {
	case !ok || r.Status == cvp.None:
		return ""
	case r.Status == cvp.Granted:
		return "CVP: " + r.Tier
	}
	return "CVP ?"
}

const (
	cvpLiveRefreshes = "token expired; its live session refreshes it"
	cvpNoRefresh     = "expired token could not be refreshed"
)

// CVPToken is a valid access token for account num's catalog request
// (DESIGN A136), or "" and why not. It takes the
// credential the usage fetch takes and refreshes it only where the fetch
// would, through the same guarded paths: the live login's while nothing owns
// it (RefreshDefaultLiveGuarded), an inactive backup's while no session runs
// on it (RefreshBackupGuarded). An owned credential that expired is left to
// its owner.
func CVPToken(s *store.Store, num string) (token, reason string) {
	s = s.Fresh()
	var info *AccountInfo
	for _, candidate := range BuildAccountsInfo(s) {
		if strconv.Itoa(candidate.Number) == num {
			info = &candidate
			break
		}
	}
	if info == nil {
		return "", "no such account"
	}
	switch sentinel, why := staticUsageSentinel(s, *info); sentinel {
	case "":
	case jsonout.UsageAPIKey:
		return "", "API-key account"
	case jsonout.UsageTokenExpired:
		return "", skipOwnerExpired
	default:
		if why == "" {
			why = sentinel
		}
		return "", why
	}
	ids := map[string]usage.Identity{num: {Email: info.Email, OrgUUID: info.OrgUUID}}
	if s.Usage != nil && s.Usage.Entries(ids)[num].TokenDead() {
		return "", "its login needs a sign-in again"
	}
	owner, err := s.CredentialOwner(num)
	if err != nil || owner.Uncertain {
		return "", "credential owner unknown"
	}
	if owner.Scope != "" && (owner.Scope != "default" || s.GroupID() != "" || paths.GetClaudeConfigHome() != s.ProfileDir()) {
		creds, _ := s.ReadOwnedCredentials(num, info.Email)
		return usableToken(s, creds, skipOwnerExpired)
	}
	if info.IsActive {
		return activeCVPToken(s, num, info.Email, info.Creds)
	}
	return inactiveCVPToken(s, *info)
}

// tokenOf is creds' access token and whether it expired; "" for none.
func tokenOf(s *store.Store, creds string) (string, bool) {
	token := oauth.ExtractAccessToken(creds)
	return token, token != "" && oauth.IsOAuthTokenExpired(oauth.ExtractOAuthData(creds)["expiresAt"], s.Clk.Now())
}

// usableToken is creds' token while it holds, else why not.
func usableToken(s *store.Store, creds, expired string) (string, string) {
	switch token, old := tokenOf(s, creds); {
	case token == "":
		return "", skipNoCredential
	case old:
		return "", expired
	default:
		return token, ""
	}
}

// activeCVPToken is fetchActiveUsage's rule: an owned or unattributed live
// credential is used while it holds, never refreshed.
func activeCVPToken(s *store.Store, num, email, creds string) (string, string) {
	if s.ClientRunning() || len(s.LiveSessionPidsFor(num, email)) > 0 {
		return usableToken(s, creds, skipOwnerExpired)
	}
	backup, _ := s.ReadAccountCredentials(num, email)
	if !oauth.SameAccountBlock(creds, backup) && !fingerprintsEqual(creds, backup) {
		return usableToken(s, creds, skipBackupMismatch(num))
	}
	if token, old := tokenOf(s, creds); token == "" || !old {
		return usableToken(s, creds, "")
	}
	if s.OAuth == nil {
		return "", cvpNoRefresh
	}
	out, why := s.RefreshDefaultLiveGuarded(backgroundCtx(), s.OAuth, num, email, creds)
	if why != nil {
		return "", declineReason(why, num)
	}
	return usableToken(s, out.Credentials, cvpNoRefresh)
}

// inactiveCVPToken is fetchAccountUsage's rule for an inactive account: a
// fresh former-profile credential, read only; else the backup, refreshed
// under the store lock only while no session runs on the account.
func inactiveCVPToken(s *store.Store, info AccountInfo) (string, string) {
	num := strconv.Itoa(info.Number)
	live := len(s.LiveSessionPidsFor(num, info.Email)) > 0
	dir := s.SessionDir(num, info.Email)
	if creds, ok := sessprofile.ReadSessionCredentials(reportKC, dir); ok && !sessprofile.SessionIdentityDrifted(dir, info.Email, info.OrgUUID) {
		token, old := tokenOf(s, creds)
		switch {
		case token != "" && !old:
			return token, ""
		case token != "" && live:
			return "", cvpLiveRefreshes
		}
	}
	if token, old := tokenOf(s, info.Creds); token == "" || !old {
		return usableToken(s, info.Creds, "")
	}
	if live {
		return "", cvpLiveRefreshes
	}
	if s.OAuth == nil {
		return "", cvpNoRefresh
	}
	out := s.RefreshBackupGuarded(backgroundCtx(), s.OAuth, num, info.Email, info.Creds)
	if out.Credentials == "" && out.Error != "" {
		return "", cvpNoRefresh + ": " + out.Error
	}
	return usableToken(s, out.Credentials, cvpNoRefresh)
}
