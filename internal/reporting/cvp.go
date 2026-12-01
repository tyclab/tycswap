package reporting

import (
	"context"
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
// (cvp.Family, the matcher that decides Mythos and Fable); nil without a
// known catalog.
func OfferedFamilies(r cvp.Result) []string {
	if !r.Known() {
		return nil
	}
	return r.Families()
}

func cvpFieldsFor(s *store.Store, data *store.SequenceData, num string) (fields map[string]any, offered []string) {
	if r, ok := s.CVPResult(data, num); ok {
		return CVPFields(r), OfferedFamilies(r)
	}
	return nil, nil
}

// CheckCVP asks the model catalog for account num now, with a token from
// CVPToken, and keeps the answer under the identity CVPToken resolved
// (DESIGN A136); it returns what is kept, and noAnswer when the network gave
// none (a transport failure, a timeout, a refresh without a verdict). The
// caller holds cvp.CheckLock.
func CheckCVP(ctx context.Context, s *store.Store, num string) (kept cvp.Result, noAnswer bool) {
	now := s.Clk.Now()
	auth := CVPToken(ctx, s, num)
	if auth.Key == "" {
		if auth.Reason == "" {
			auth.Reason = "no account identity"
		}
		return cvp.UnknownResult(now, auth.Reason), false
	}
	res, noAnswer := cvp.UnknownResult(now, auth.Reason), auth.NoAnswer
	switch {
	case auth.Token == "":
	case s.OAuth == nil:
		res.Reason = "no network client"
	default:
		cat, err := s.OAuth.ModelCatalog(ctx, auth.Token)
		res, noAnswer = cvp.FromCatalog(cat, err, auth.Org, now), oauth.NoAnswer(err)
	}
	prev, had := cvp.Lookup(s.BackupDir(), auth.Key)
	kept, err := cvp.Record(s.BackupDir(), auth.Key, res)
	if s.Log == nil {
		return kept, noAnswer
	}
	if err != nil {
		s.Log.Warningf("Model catalog of Account-%s not kept: %v", num, err)
	}
	if had && cvp.SameAnswer(prev, kept) {
		s.Log.Debugf("Model catalog of Account-%s: %s", num, CVPSummary(res))
	} else {
		s.Log.Infof("Model catalog of Account-%s: %s", num, CVPSummary(res))
	}
	return kept, noAnswer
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
	cvpDeadLogin     = "its login needs a sign-in again"
)

// CVPAuth is what CVPToken found for an account's catalog request: a valid
// access token or why there is none, and the account's identity key and
// organization from the roster read that chose the credential.
type CVPAuth struct {
	Token, Reason string
	Key, Org      string
	NoAnswer      bool // a refresh got no verdict from the network
}

// CVPToken is the token for account num's catalog request (DESIGN A136). It
// takes the credential the usage fetch takes and refreshes it only where the
// fetch would, through the same guarded paths: the live login's while nothing
// owns it and it is the slot's lineage (RefreshDefaultLiveGuarded), an
// inactive backup's while no session runs on it (RefreshBackupGuarded). An
// owned credential that expired is left to its owner, and a live credential
// it cannot attribute to the slot gives no token. One roster read decides the
// credential and the identity it is kept under.
func CVPToken(ctx context.Context, s *store.Store, num string) CVPAuth {
	s = s.Fresh()
	view := s.OneRead()
	data, _ := view.SequenceMigrated()
	var info *AccountInfo
	for _, candidate := range accountsInfoFrom(view, data) {
		if strconv.Itoa(candidate.Number) == num {
			info = &candidate
			break
		}
	}
	if info == nil {
		return CVPAuth{Reason: "no such account"}
	}
	auth := cvpCredential(ctx, s, *info)
	auth.Key, auth.Org = store.CVPKey(data, num), info.OrgUUID
	return auth
}

func cvpCredential(ctx context.Context, s *store.Store, info AccountInfo) CVPAuth {
	num := strconv.Itoa(info.Number)
	switch sentinel, why := staticUsageSentinel(s, info); sentinel {
	case "":
	case jsonout.UsageAPIKey:
		return CVPAuth{Reason: "API-key account"}
	case jsonout.UsageTokenExpired:
		return CVPAuth{Reason: skipOwnerExpired}
	default:
		if why == "" {
			why = sentinel
		}
		return CVPAuth{Reason: why}
	}
	if s.Usage != nil && s.Usage.Entries(cvpIdentity(info))[num].TokenDead() {
		return CVPAuth{Reason: cvpDeadLogin}
	}
	owner, err := s.CredentialOwner(num)
	if err != nil || owner.Uncertain {
		return CVPAuth{Reason: "credential owner unknown"}
	}
	if owner.Scope != "" && (owner.Scope != "default" || s.GroupID() != "" || paths.GetClaudeConfigHome() != s.ProfileDir()) {
		creds, _ := s.ReadOwnedCredentials(num, info.Email)
		return usableToken(s, creds, skipOwnerExpired)
	}
	if info.IsActive {
		return activeCVPToken(ctx, s, info)
	}
	return inactiveCVPToken(ctx, s, info)
}

func cvpIdentity(info AccountInfo) map[string]usage.Identity {
	return map[string]usage.Identity{strconv.Itoa(info.Number): {Email: info.Email, OrgUUID: info.OrgUUID}}
}

// tokenOf is creds' access token and whether it expired; "" for none.
func tokenOf(s *store.Store, creds string) (string, bool) {
	token := oauth.ExtractAccessToken(creds)
	return token, token != "" && oauth.IsOAuthTokenExpired(oauth.ExtractOAuthData(creds)["expiresAt"], s.Clk.Now())
}

// usableToken is creds' token while it holds, else why not.
func usableToken(s *store.Store, creds, expired string) CVPAuth {
	switch token, old := tokenOf(s, creds); {
	case token == "":
		return CVPAuth{Reason: skipNoCredential}
	case old:
		return CVPAuth{Reason: expired}
	default:
		return CVPAuth{Token: token}
	}
}

// afterRefresh is the token a guarded refresh left, or why none. An
// invalid_grant is recorded in the usage store as the usage fetch records it,
// a strike that marks the login dead; a transient failure is no answer.
func afterRefresh(s *store.Store, info AccountInfo, out oauth.RefreshOutcome) CVPAuth {
	if out.Credentials != "" {
		return usableToken(s, out.Credentials, cvpNoRefresh)
	}
	if out.Error == oauth.ErrInvalidGrant && s.Usage != nil {
		num := strconv.Itoa(info.Number)
		if err := s.Usage.Record(map[string]usage.FetchRecord{num: {Error: oauth.ErrInvalidGrant}}, cvpIdentity(info)); err != nil && s.Log != nil {
			s.Log.Warningf("Dead login of Account-%s not recorded: %v", num, err)
		}
	}
	reason := cvpNoRefresh
	if out.Error != "" {
		reason += ": " + out.Error
	}
	return CVPAuth{Reason: reason, NoAnswer: out.Error == oauth.ErrTransient}
}

// activeCVPToken is fetchActiveUsage's rule: an owned live credential is used
// while it holds, never refreshed; one that is not the slot's backup lineage
// gives no token.
func activeCVPToken(ctx context.Context, s *store.Store, info AccountInfo) CVPAuth {
	num := strconv.Itoa(info.Number)
	if s.ClientRunning() || len(s.LiveSessionPidsFor(num, info.Email)) > 0 {
		return usableToken(s, info.Creds, skipOwnerExpired)
	}
	backup, _ := s.ReadAccountCredentials(num, info.Email)
	if !oauth.SameAccountBlock(info.Creds, backup) && !fingerprintsEqual(info.Creds, backup) {
		return CVPAuth{Reason: skipBackupMismatch(num)}
	}
	if token, old := tokenOf(s, info.Creds); token == "" || !old {
		return usableToken(s, info.Creds, "")
	}
	if s.OAuth == nil {
		return CVPAuth{Reason: cvpNoRefresh}
	}
	out, why := s.RefreshDefaultLiveGuarded(ctx, s.OAuth, num, info.Email, info.Creds)
	if why != nil {
		return CVPAuth{Reason: declineReason(why, num)}
	}
	return afterRefresh(s, info, out)
}

// inactiveCVPToken is fetchAccountUsage's rule for an inactive account: a
// fresh former-profile credential, read only; else the backup, refreshed
// under the store lock only while no session runs on the account.
func inactiveCVPToken(ctx context.Context, s *store.Store, info AccountInfo) CVPAuth {
	num := strconv.Itoa(info.Number)
	live := len(s.LiveSessionPidsFor(num, info.Email)) > 0
	dir := s.SessionDir(num, info.Email)
	if creds, ok := sessprofile.ReadSessionCredentials(reportKC, dir); ok && !sessprofile.SessionIdentityDrifted(dir, info.Email, info.OrgUUID) {
		token, old := tokenOf(s, creds)
		switch {
		case token != "" && !old:
			return CVPAuth{Token: token}
		case token != "" && live:
			return CVPAuth{Reason: cvpLiveRefreshes}
		}
	}
	if token, old := tokenOf(s, info.Creds); token == "" || !old {
		return usableToken(s, info.Creds, "")
	}
	if live {
		return CVPAuth{Reason: cvpLiveRefreshes}
	}
	if s.OAuth == nil {
		return CVPAuth{Reason: cvpNoRefresh}
	}
	return afterRefresh(s, info, s.RefreshBackupGuarded(ctx, s.OAuth, num, info.Email, info.Creds))
}
