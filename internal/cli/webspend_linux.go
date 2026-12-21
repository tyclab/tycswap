//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	agystore "github.com/tyclab/tycswap/internal/agy/store"
	agyswitcher "github.com/tyclab/tycswap/internal/agy/switcher"
	agyusage "github.com/tyclab/tycswap/internal/agy/usagecache"
	"github.com/tyclab/tycswap/internal/clock"
	codexstore "github.com/tyclab/tycswap/internal/codex/store"
	codexswitcher "github.com/tyclab/tycswap/internal/codex/switcher"
	codexusage "github.com/tyclab/tycswap/internal/codex/usagecache"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/spend"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/usage"
	"github.com/tyclab/tycswap/internal/web"
)

// spendDeps serves the dashboard's Spend & Pace view: this box's transcripts
// (and the archive TYCSWAP_SPEND_ARCHIVE_DIR names, only when it names one)
// and the quota caches the three stores keep, read from disk.
func spendDeps(sw *core.Switcher, codexSw *codexswitcher.Switcher, agySw *agyswitcher.Switcher, logf func(string)) web.SpendDeps {
	q := quotaReader{claude: sw.Store, clk: sw.Clk}
	if codexSw != nil {
		q.codex = codexSw.Store()
	}
	if agySw != nil {
		q.agy = agySw.Store()
	}
	d := web.SpendDeps{Pace: q}
	if svc, err := spend.New(spend.ConfigFromEnv()); err != nil {
		logf("web: spend: " + err.Error())
	} else {
		d.Spend = svc
	}
	return d
}

// quotaReader is the Pace view's read of the usage tables and quota history:
// file reads only, never a fetch, a refresh or a client process.
type quotaReader struct {
	claude *store.Store
	codex  *codexstore.Store
	agy    *agystore.Store
	clk    clock.Clock
}

func (q quotaReader) Quotas() map[string]web.QuotaProvider {
	return map[string]web.QuotaProvider{
		spend.Claude: guardQuotas(q.claudeQuotas),
		spend.Codex:  guardQuotas(q.codexQuotas),
		spend.Agy:    guardQuotas(q.agyQuotas),
	}
}

// guardQuotas keeps one provider's failure to itself.
func guardQuotas(read func() web.QuotaProvider) (p web.QuotaProvider) {
	defer func() {
		if r := recover(); r != nil {
			p = web.QuotaProvider{Present: true, Err: fmt.Errorf("reading quota caches: %v", r)}
		}
	}()
	return read()
}

func (q quotaReader) claudeQuotas() web.QuotaProvider {
	if q.claude == nil {
		return web.QuotaProvider{}
	}
	data, err := q.claude.ReadSequence()
	if err != nil {
		return web.QuotaProvider{Present: true, Err: err}
	}
	if data == nil || len(data.Accounts) == 0 {
		return web.QuotaProvider{}
	}
	ids := map[string]usage.Identity{}
	for num, raw := range data.Accounts {
		var rec struct {
			Email string `json:"email"`
			Org   string `json:"organizationUuid"`
		}
		_ = json.Unmarshal(raw, &rec)
		ids[num] = usage.Identity{Email: rec.Email, OrgUUID: rec.Org}
	}
	active := ""
	if data.ActiveAccountNumber != nil {
		active = strconv.Itoa(*data.ActiveAccountNumber)
	}
	return quotaAccounts(q.claude.Usage, ids, active)
}

func (q quotaReader) codexQuotas() web.QuotaProvider {
	if q.codex == nil {
		return web.QuotaProvider{}
	}
	ids := map[string]usage.Identity{}
	for _, s := range q.codex.Slots() {
		ids[s.Number] = codexusage.IdentityFor(s)
	}
	return q.sideQuotas(spend.Codex, q.codex.CacheDir(), ids, q.codex.ActiveNumber())
}

func (q quotaReader) agyQuotas() web.QuotaProvider {
	if q.agy == nil {
		return web.QuotaProvider{}
	}
	ids := map[string]usage.Identity{}
	for _, s := range q.agy.Slots() {
		ids[s.Number] = agyusage.IdentityFor(s)
	}
	return q.sideQuotas(spend.Agy, q.agy.CacheDir(), ids, q.agy.ActiveNumber())
}

// sideQuotas reads a Codex or agy usage table the way its usage cache keeps
// it, without the cache and its client.
func (q quotaReader) sideQuotas(provider, cacheDir string, ids map[string]usage.Identity, active string) web.QuotaProvider {
	if len(ids) == 0 {
		return web.QuotaProvider{}
	}
	u := usage.NewStore(cacheDir, q.clk)
	u.EnableHistory(provider)
	return quotaAccounts(u, ids, active)
}

// quotaAccounts reads each account's last successful fetch (its time and
// the windows it reported) and quota history; a history file that cannot be
// read is the provider's error, never an empty history.
func quotaAccounts(u *usage.Store, ids map[string]usage.Identity, active string) web.QuotaProvider {
	p := web.QuotaProvider{Present: true}
	entries := u.Entries(ids)
	for num, id := range ids {
		e := entries[num]
		series, err := u.ReadQuotaHistory(id)
		if err != nil {
			return web.QuotaProvider{Present: true, Err: err}
		}
		a := web.QuotaAccount{Slot: num, Active: num == active, Failing: e.ConsecutiveFailures > 0, Series: series}
		if e.FetchedAt != nil {
			a.FetchedAt, a.Meters = *e.FetchedAt, e.LastGoodMeters
		}
		p.Accounts = append(p.Accounts, a)
	}
	sort.Slice(p.Accounts, func(i, j int) bool { return p.Accounts[i].Slot < p.Accounts[j].Slot })
	return p
}
