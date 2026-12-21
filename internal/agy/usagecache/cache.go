//go:build linux

// Package usagecache adapts Agy quota fetches onto the shared usage.Store and poll planner.
package usagecache

import (
	"context"
	"os"

	"github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/store"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/usage"
)

const SentinelNoCredentials = "no credentials"

var nonFailureSentinels = map[string]bool{
	api.SentinelMissingAuth: true,
	SentinelNoCredentials:   true,
}

type PayloadFor func(s store.Slot) map[string]any

type OnUpdated func(s store.Slot, updated map[string]any)

type Cache struct {
	st        *store.Store
	client    api.Client
	clk       clock.Clock
	usage     *usage.Store
	onUpdated OnUpdated
}

func New(st *store.Store, client api.Client, clk clock.Clock) *Cache {
	if clk == nil {
		clk = clock.System{}
	}
	u := usage.NewStore(st.CacheDir(), clk)
	u.EnableHistory("agy")
	return &Cache{st: st, client: client, clk: clk, usage: u}
}

// RetireHistory ends the quota history of a removed account's slot.
func (c *Cache) RetireHistory(s store.Slot) { c.usage.RetireHistory(IdentityFor(s)) }

// SetOnUpdated registers a callback invoked when a fetch yields a refreshed token payload.
func (c *Cache) SetOnUpdated(fn OnUpdated) {
	c.onUpdated = fn
}

func IdentityFor(s store.Slot) usage.Identity {
	return usage.Identity{Email: s.Email, OrgUUID: s.AccountKey}
}

func (c *Cache) Identities(slots []store.Slot) map[string]usage.Identity {
	out := make(map[string]usage.Identity, len(slots))
	for _, s := range slots {
		out[s.Number] = IdentityFor(s)
	}
	return out
}

func (c *Cache) Entries(slots []store.Slot) map[string]usage.UsageEntry {
	return withSignInNeeded(c.usage.Entries(c.Identities(slots)))
}

// withSignInNeeded shows an account whose newest read ended in agy's sign-in
// prompt as needing a new login; that failure backs off as any other does. A
// pass that found no login to read keeps its own sentinel.
func withSignInNeeded(entries map[string]usage.UsageEntry) map[string]usage.UsageEntry {
	for num, e := range entries {
		if e.Failure() == api.SentinelReloginRequired && (e.Sentinel == "" || e.Sentinel == e.Failure()) {
			entries[num] = usage.WithSentinel(e, jsonout.UsageReloginRequired)
		}
	}
	return entries
}

// AnyDue reports whether Refresh would read any of slots now.
func (c *Cache) AnyDue(slots []store.Slot) bool {
	numbers := make([]string, len(slots))
	for i, s := range slots {
		numbers[i] = s.Number
	}
	return len(c.usage.Due(numbers, c.Identities(slots), true)) > 0
}

func (c *Cache) Refresh(ctx context.Context, slots []store.Slot, payloadFor PayloadFor, threshold float64, activeNumber string) map[string]usage.UsageEntry {
	return c.refresh(ctx, slots, payloadFor, threshold, activeNumber, true)
}

// NewLogin readies a slot a fresh login just landed in: its failure, backoff
// and last claim end and the next pass reads it unless its reading is still
// fresh, so an add waits for no agy run.
func (c *Cache) NewLogin(slot store.Slot) error {
	return c.usage.ForgetAttempts([]string{slot.Number}, c.Identities([]store.Slot{slot}))
}

func (c *Cache) refresh(ctx context.Context, slots []store.Slot, payloadFor PayloadFor, threshold float64, activeNumber string, respectPlans bool) map[string]usage.UsageEntry {
	if len(slots) == 0 {
		return map[string]usage.UsageEntry{}
	}
	byNumber := make(map[string]store.Slot, len(slots))
	numbers := make([]string, 0, len(slots))
	for _, s := range slots {
		if _, dup := byNumber[s.Number]; !dup {
			numbers = append(numbers, s.Number)
		}
		byNumber[s.Number] = s
	}
	identities := c.Identities(slots)
	if _, listed := byNumber[activeNumber]; listed {
		c.endWaitOnNewLogin(activeNumber, identities)
	}

	var claims []string
	var claim usage.Claim
	if ctx.Err() == nil {
		// A stopped pass claims nothing: a claim holds the slot from the next pass.
		claims, claim, _ = c.usage.ReserveReleasable(numbers, identities, respectPlans)
	}

	sentinels := map[string]string{}
	if len(claims) > 0 {
		before := c.usage.Entries(identities)
		outcomes := make(map[string]usage.FetchRecord, len(claims))
		plans := map[string]usage.PollPlan{}

		for _, num := range claims {
			if ctx.Err() != nil {
				break
			}
			slot := byNumber[num]
			var payload map[string]any
			if payloadFor != nil {
				payload = payloadFor(slot)
			}
			rec, plan := c.fetchOne(ctx, slot, payload, before[num], threshold, num == activeNumber)
			if rec.Error == api.SentinelCanceled {
				// The pass ended, not the account's read: nothing to back off from.
				break
			}
			outcomes[num] = rec
			if plan != nil {
				plans[num] = *plan
			}
		}

		_ = c.usage.RecordClaim(claim, outcomes, identities)
		_ = c.usage.SetPollPlan(plans, identities)
		// A stop ends the pass; the slots it claimed and did not read are due again.
		var unread []string
		for _, num := range claims {
			if _, read := outcomes[num]; !read {
				unread = append(unread, num)
			}
		}
		_ = c.usage.ReleaseClaims(unread, claim, identities)

		for num, rec := range outcomes {
			if rec.Sentinel != "" {
				sentinels[num] = rec.Sentinel
			} else if rec.Error != "" {
				sentinels[num] = rec.Error
			}
		}
	}

	entries := c.usage.Entries(identities)
	for num, sentinel := range sentinels {
		entries[num] = usage.WithSentinel(entries[num], sentinel)
	}
	return withSignInNeeded(entries)
}

var liveLoginChangedAt = func() (float64, bool) {
	fi, err := os.Stat(authfile.LiveAuthPath())
	if err != nil {
		return 0, false
	}
	return float64(fi.ModTime().UnixNano()) / 1e9, true
}

func (c *Cache) endWaitOnNewLogin(active string, identities map[string]usage.Identity) {
	e := c.usage.Entries(map[string]usage.Identity{active: identities[active]})[active]
	if e.Failure() == "" || !e.InBackoff(clock.Seconds(c.clk)) || e.LastAttemptAt == nil {
		return
	}
	if changed, ok := liveLoginChangedAt(); ok && changed > *e.LastAttemptAt {
		_ = c.usage.EndBackoffBefore(map[string]float64{active: changed}, identities)
	}
}

func (c *Cache) fetchOne(ctx context.Context, slot store.Slot, payload map[string]any, prev usage.UsageEntry, threshold float64, isActive bool) (usage.FetchRecord, *usage.PollPlan) {
	if payload == nil {
		return usage.FetchRecord{Sentinel: SentinelNoCredentials}, nil
	}
	// agy may refresh the staged copy; the slot keeps it, the live login stays agy's.
	result := c.client.FetchUsage(ctx, payload)
	if result.UpdatedPayload != nil && c.onUpdated != nil {
		c.onUpdated(slot, result.UpdatedPayload)
	}
	if result.Usage != nil {
		now := clock.Seconds(c.clk)
		recent429 := prev.Last429At != nil && (now-*prev.Last429At) < usage.Recent429WindowS
		next, interval := usage.PlanAfterFetch(usage.PlanInput{
			PrevIntervalS: prev.PollIntervalS,
			PrevUsage:     prev.LastGood,
			NewUsage:      result.Usage,
			IsActive:      isActive,
			Threshold:     threshold,
			Models:        nil,
			Recent429:     recent429,
			Now:           now,
		})
		return usage.FetchRecord{Usage: result.Usage, Meters: result.Meters}, &usage.PollPlan{NextPollAt: &next, IntervalS: &interval}
	}
	sentinel := result.Sentinel
	if sentinel == "" {
		sentinel = api.SentinelBadResponse
	}
	if nonFailureSentinels[sentinel] {
		return usage.FetchRecord{Sentinel: sentinel}, nil
	}
	return usage.FetchRecord{Error: sentinel, RetryAfterS: result.RetryAfterS}, nil
}
