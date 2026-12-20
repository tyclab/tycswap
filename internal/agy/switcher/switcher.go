// switcher.go — the Agy provider's verbs: add, switch, rotate, remove, alias,
// disable, status, token diagnostics, renumbering and the one-pass read model.
// Parallel to internal/codex/switcher, governed by two invariants because the
// agy CLI owns ~/.gemini/antigravity-cli/antigravity-oauth-token (and its OS
// keyring entry where enabled) and writes refreshed tokens back to it:
//
//  1. The live login decides who is active. CurrentAccountNumber reads the live
//     identity and matches it to a slot; activeAccountKey in sequence.json
//     records intent only. A running agy session rewrites both the token and
//     id_token_email when it refreshes, reverting the live login back to its
//     own account until restarted.
//  2. tycswap never writes a refreshed token to the live login. Every quota read
//     runs agy usage --json on a copy of the login in a private temp HOME, and
//     agy may refresh that copy: Google keeps the refresh token on a refresh,
//     so the copy and the running agy's login stay valid side by side. A
//     refreshed copy goes to the slot's own snapshot under the Agy store lock,
//     only while the slot still holds that account_key and only when it
//     expires later than the stored one. The active slot's read uses whichever
//     of the live login and that snapshot expires later, so an idle agy's
//     expired login costs one refresh per token lifetime, not one per poll.
//
// All snapshot captures and token write-backs serialize under the Agy store's
// own file lock so concurrent reads and CLI switches cannot mix tokens across
// slots or contend with Claude/Codex operations.
package switcher

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tyclab/tycswap/internal/agy/api"
	"github.com/tyclab/tycswap/internal/agy/authfile"
	"github.com/tyclab/tycswap/internal/agy/procdetect"
	"github.com/tyclab/tycswap/internal/agy/store"
	"github.com/tyclab/tycswap/internal/agy/transfer"
	"github.com/tyclab/tycswap/internal/agy/usagecache"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/jsonout"
	"github.com/tyclab/tycswap/internal/keychain"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/oauth"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/platform"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/usage"
)

const ProviderID = reporting.ProviderAgy

const DefaultLockTimeout = 10 * time.Second

const usageThreshold = 100.0

const busyMsg = "Another tycswap process is using the Agy store; try again."

type Options struct {
	Root        string
	Keychain    keychain.KeychainClient
	Platform    platform.Platform
	Clock       clock.Clock
	Client      api.Client
	Stdout      io.Writer
	Stdin       io.Reader
	RunningPIDs func() []int
	LockTimeout time.Duration
}

type Switcher struct {
	st          *store.Store
	cache       *usagecache.Cache
	client      api.Client
	clk         clock.Clock
	out         io.Writer
	in          io.Reader
	runningPIDs func() []int
	lockTimeout time.Duration
	bgMu        sync.Mutex
	bgDone      chan struct{} // closed when the background pass ends; nil before the first

	readLive  func() map[string]any
	writeLive func(map[string]any) (string, error)
}

type SwitchResult struct {
	Number        string
	Email         string
	RunningPIDs   []int
	AlreadyActive bool
}

func New(o Options) *Switcher {
	clk := o.Clock
	if clk == nil {
		clk = clock.System{}
	}
	client := o.Client
	if client == nil {
		client = api.NewCLIClient()
	}
	st := store.New(store.Options{Root: o.Root, Keychain: o.Keychain, Clock: clk, Platform: o.Platform})
	s := &Switcher{
		st:          st,
		cache:       usagecache.New(st, client, clk),
		client:      client,
		clk:         clk,
		out:         o.Stdout,
		in:          o.Stdin,
		runningPIDs: o.RunningPIDs,
		lockTimeout: o.LockTimeout,
		readLive:    authfile.ReadLivePayload,
		writeLive:   authfile.WriteLiveAuth,
	}
	s.cache.SetOnUpdated(s.persistRefreshed)
	if s.out == nil {
		s.out = os.Stdout
	}
	if s.in == nil {
		s.in = os.Stdin
	}
	if s.runningPIDs == nil {
		s.runningPIDs = procdetect.RunningAgyPIDs
	}
	if s.lockTimeout <= 0 {
		s.lockTimeout = DefaultLockTimeout
	}
	return s
}

func (s *Switcher) Store() *store.Store      { return s.st }
func (s *Switcher) Cache() *usagecache.Cache { return s.cache }

func (s *Switcher) acquire(timeout time.Duration) (*store.Store, func(), error) {
	l := s.st.Lock()
	ok, err := l.Acquire(timeout)
	if err != nil {
		return nil, nil, cerr.Lock(busyMsg).Wrap(err)
	}
	if !ok {
		return nil, nil, cerr.Lock(busyMsg)
	}
	return l.Store(), func() { _ = l.Release() }, nil
}

func (s *Switcher) withLock(fn func(*store.Store) error) error {
	tx, release, err := s.acquire(s.lockTimeout)
	if err != nil {
		return err
	}
	defer release()
	return fn(tx)
}

func (s *Switcher) CurrentAccountNumber() string {
	_, number := s.liveSlot()
	return number
}

// liveSlot reads the live login once and names the slot it belongs to.
func (s *Switcher) liveSlot() (map[string]any, string) {
	payload := s.readLive()
	id := authfile.ParseIdentity(payload)
	if id == nil || !id.Identifiable() {
		return payload, ""
	}
	if slot := s.st.SlotForKey(id.AccountKey()); slot != nil {
		return payload, slot.Number
	}
	return payload, ""
}

func (s *Switcher) ResolveAccount(identifier string) (number, email, label string, err error) {
	slot, err := transfer.ResolveSlot(s.st, identifier)
	if err != nil {
		return "", "", "", err
	}
	return slot.Number, slot.Email, slot.DisplayLabel(), nil
}

func (s *Switcher) CaptureLive() error {
	return s.withLock(s.captureLive)
}

func (s *Switcher) captureLive(tx *store.Store) error {
	payload := authfile.ReadLivePayload()
	if payload == nil {
		return nil
	}
	id := authfile.ParseIdentity(payload)
	if id == nil || !id.Identifiable() {
		return nil
	}
	slot := tx.SlotForKey(id.AccountKey())
	if slot == nil {
		return nil
	}
	return tx.WriteSnapshot(slot.AccountKey, payload)
}

// payloadForUsage is the login a slot's quota read stages. live is the live
// login read once at the start of the pass, so it is the active slot's even if
// a running agy writes another account back mid-pass; of it and the slot's
// snapshot the active slot's read takes the one that expires later.
func (s *Switcher) payloadForUsage(slot store.Slot, live map[string]any, active string) map[string]any {
	stored := s.st.ReadSnapshot(slot.AccountKey)
	if slot.Number != active || expiresLater(stored, live) {
		return stored
	}
	return live
}

// expiresLater reports whether a's access token expires after b's.
func expiresLater(a, b map[string]any) bool {
	ea, eb := authfile.AccessTokenExpiry(a), authfile.AccessTokenExpiry(b)
	return ea != nil && (eb == nil || *ea > *eb)
}

func (s *Switcher) persistRefreshed(slot store.Slot, updated map[string]any) {
	id := authfile.ParseIdentity(updated)
	if id == nil || !id.Identifiable() || id.AccountKey() != slot.AccountKey {
		return
	}
	tx, release, err := s.acquire(s.lockTimeout)
	if err != nil {
		return
	}
	defer release()
	if tx.SlotForKey(slot.AccountKey) == nil || !expiresLater(updated, tx.ReadSnapshot(slot.AccountKey)) {
		return
	}
	_ = tx.WriteSnapshot(slot.AccountKey, updated)
}

func (s *Switcher) usageFor(ctx context.Context, slots []store.Slot, fetch map[string]bool, live map[string]any, active string) map[string]usage.UsageEntry {
	if len(slots) == 0 {
		return map[string]usage.UsageEntry{}
	}
	var wanted []store.Slot
	for _, sl := range slots {
		if fetch == nil || fetch[sl.Number] {
			wanted = append(wanted, sl)
		}
	}
	if len(wanted) == 0 {
		return s.cache.Entries(slots)
	}
	payloadFor := func(sl store.Slot) map[string]any { return s.payloadForUsage(sl, live, active) }
	refreshed := s.cache.Refresh(ctx, wanted, payloadFor, usageThreshold, active)

	entries := s.cache.Entries(slots)
	for num, e := range refreshed {
		entries[num] = e
	}
	return entries
}

// RefreshInBackground starts one quota pass over the due accounts unless one is
// already running or ctx has ended (a stop cancels before it waits, so no pass
// starts after it). The pass ends with ctx; WaitBackground waits for it.
func (s *Switcher) RefreshInBackground(ctx context.Context) {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	if s.bgDone != nil {
		select {
		case <-s.bgDone:
		default:
			return
		}
	}
	done := make(chan struct{})
	s.bgDone = done
	go func() {
		defer close(done)
		defer func() {
			if r := recover(); r != nil {
				log := api.Log
				if log == nil {
					log = logging.New(paths.GetBackupRoot(), false)
				}
				log.Warningf("Agy background quota read failed: %v", r)
			}
		}()
		_ = s.AccountsSnapshot(ctx, nil)
	}()
}

// WaitBackground waits up to timeout for the background pass, which a canceled
// ctx ends by stopping agy, so its staged copy of the login is deleted before
// the process exits. It reports whether no pass is left running.
func (s *Switcher) WaitBackground(timeout time.Duration) bool {
	s.bgMu.Lock()
	done := s.bgDone
	s.bgMu.Unlock()
	if done == nil {
		return true
	}
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// CachedSnapshot is AccountsSnapshot from stored usage only, for a caller that
// must not wait for agy usage --json (about 2 s an account): it reads the live
// login once and starts a background pass only when an account is due.
func (s *Switcher) CachedSnapshot(ctx context.Context) reporting.AccountsSnapshot {
	return s.snapshot(ctx, map[string]bool{}, true)
}

func (s *Switcher) AccountsSnapshot(ctx context.Context, fetch map[string]bool) reporting.AccountsSnapshot {
	return s.snapshot(ctx, fetch, false)
}

func (s *Switcher) snapshot(ctx context.Context, fetch map[string]bool, refreshDue bool) reporting.AccountsSnapshot {
	slots := s.st.Slots()
	if len(slots) == 0 {
		return reporting.AccountsSnapshot{
			Accounts: []reporting.AccountSnapshot{},
			TakenAt:  clock.Seconds(s.clk),
			Provider: ProviderID,
		}
	}
	live, active := s.liveSlot()
	entries := s.usageFor(ctx, slots, fetch, live, active)
	if refreshDue && s.cache.AnyDue(slots) {
		s.RefreshInBackground(ctx)
	}
	slots = s.st.Slots()
	rows := make([]reporting.AccountSnapshot, 0, len(slots))
	for _, sl := range slots {
		rows = append(rows, reporting.AccountSnapshot{
			Number:           sl.Number,
			Email:            sl.Email,
			OrgName:          sl.WorkspaceName,
			AccountKey:       sl.AccountKey,
			IsActive:         sl.Number == active,
			Kind:             "oauth",
			Switchable:       true,
			Usage:            entries[sl.Number],
			Alias:            sl.Alias,
			Plan:             sl.Plan,
			Disabled:         sl.Disabled,
			RotationEligible: !sl.Disabled,
			Provider:         ProviderID,
		})
	}
	return reporting.AccountsSnapshot{
		ActiveNumber: active,
		Accounts:     rows,
		TakenAt:      clock.Seconds(s.clk),
		Provider:     ProviderID,
	}
}

// Add stores the live login as the active slot; the next quota pass reads it.
func (s *Switcher) Add(ctx context.Context, alias string) (store.Slot, error) {
	payload := authfile.ReadLivePayload()
	var id *authfile.Identity
	if payload != nil {
		id = authfile.ParseIdentity(payload)
	}
	if payload == nil || id == nil {
		return store.Slot{}, cerr.Switch("No Agy login found. Run 'tycswap agy login' (or 'agy login') first.")
	}
	if !id.Identifiable() {
		return store.Slot{}, cerr.Switch("The current Agy login carries no email identity, so it cannot be told apart from another account.")
	}
	normalized := ""
	if alias != "" {
		n, err := NormalizeAlias(alias)
		if err != nil {
			return store.Slot{}, err
		}
		normalized = n
	}
	key := id.AccountKey()
	var slot store.Slot
	err := s.withLock(func(tx *store.Store) error {
		var err error
		slot, err = tx.UpsertSlot(key, store.Upsert{
			Email:         id.Email,
			WorkspaceName: id.Workspace,
			ProjectID:     id.ProjectID,
			AuthMode:      id.AuthMethod,
		})
		if err != nil {
			return err
		}
		if err := tx.WriteSnapshot(key, payload); err != nil {
			return err
		}
		if err := tx.SetActive(key); err != nil {
			return err
		}
		if normalized != "" {
			if err := tx.SetAlias(key, normalized); err != nil {
				return err
			}
			slot.Alias = normalized
		}
		return nil
	})
	if err != nil {
		return store.Slot{}, err
	}
	if err := s.cache.NewLogin(slot); err != nil {
		return slot, cerr.Switch("Agy account saved, but usage refresh could not be scheduled: %v", err).Wrap(err)
	}
	if updated := s.st.SlotForKey(key); updated != nil {
		slot = *updated
	}
	return slot, nil
}

func (s *Switcher) SwitchTo(ctx context.Context, identifier string) (SwitchResult, error) {
	slot, err := transfer.ResolveSlot(s.st, identifier)
	if err != nil {
		return SwitchResult{}, err
	}
	already := false
	err = s.withLock(func(tx *store.Store) error {
		if err := s.captureLive(tx); err != nil {
			return cerr.Switch("Failed to capture the live Agy login: %v", err).Wrap(err)
		}
		if s.CurrentAccountNumber() == slot.Number {
			already = true
			return tx.SetActive(slot.AccountKey)
		}
		target := tx.ReadSnapshot(slot.AccountKey)
		if target == nil {
			return cerr.Switch("Agy account %s has no stored credentials", slot.Number)
		}
		previousLive := authfile.ReadLivePayload()
		previousActive := tx.ActiveKey()

		if _, err := s.writeLive(target); err != nil {
			msg := fmt.Sprintf("Failed to activate Agy account: %v", err)
			if previousLive != nil {
				if _, rbErr := s.writeLive(previousLive); rbErr != nil {
					msg += fmt.Sprintf(" (rollback also failed: %v)", rbErr)
				}
			}
			if saErr := tx.SetActive(previousActive); saErr != nil {
				msg += fmt.Sprintf(" (restoring the active account also failed: %v)", saErr)
			}
			return cerr.Switch("%s", msg).Wrap(err)
		}
		return tx.SetActive(slot.AccountKey)
	})
	if err != nil {
		return SwitchResult{}, err
	}
	if already {
		return SwitchResult{Number: slot.Number, Email: slot.Email, RunningPIDs: []int{}, AlreadyActive: true}, nil
	}
	pids := s.runningPIDs()
	if pids == nil {
		pids = []int{}
	}
	return SwitchResult{Number: slot.Number, Email: slot.Email, RunningPIDs: pids}, nil
}

func (s *Switcher) Remove(identifier string, assumeYes bool) (removed bool, err error) {
	slot, err := transfer.ResolveSlot(s.st, identifier)
	if err != nil {
		return false, err
	}
	if slot.Number == s.CurrentAccountNumber() {
		fmt.Fprintln(s.out, printer.Yellowed(fmt.Sprintf("Warning: Agy account %s (%s) is currently active", slot.Number, termsafe.Strip(slot.Email))))
	}
	if !assumeYes {
		fmt.Fprintf(s.out, "Are you sure you want to permanently remove Agy account %s (%s)? [y/N] ", slot.Number, termsafe.Strip(slot.Email))
		line, _ := bufio.NewReader(s.in).ReadString('\n')
		if strings.ToLower(strings.TrimRight(line, "\r\n")) != "y" {
			fmt.Fprintln(s.out, printer.Dimmed("Cancelled"))
			return false, nil
		}
	}
	err = s.withLock(func(tx *store.Store) error {
		var rerr error
		removed, rerr = tx.RemoveSlot(slot.AccountKey)
		return rerr
	})
	if removed {
		s.cache.RetireHistory(slot)
	}
	return removed, err
}

func (s *Switcher) Alias(identifier, alias string) (string, string, error) {
	slot, err := transfer.ResolveSlot(s.st, identifier)
	if err != nil {
		return "", "", err
	}
	normalized, err := NormalizeAlias(alias)
	if err != nil {
		return "", "", err
	}
	if err := s.st.SetAlias(slot.AccountKey, normalized); err != nil {
		return "", "", err
	}
	return slot.Number, normalized, nil
}

func (s *Switcher) UnsetAlias(identifier string) (string, error) {
	slot, err := transfer.ResolveSlot(s.st, identifier)
	if err != nil {
		return "", err
	}
	return slot.Number, s.st.SetAlias(slot.AccountKey, "")
}

func (s *Switcher) SetAccountDisabled(identifier string, disabled bool) (string, error) {
	var number string
	err := s.withLock(func(tx *store.Store) error {
		slot, err := transfer.ResolveSlot(tx, identifier)
		if err != nil {
			return err
		}
		number = slot.Number
		return tx.SetDisabled(slot.AccountKey, disabled)
	})
	return number, err
}

func (s *Switcher) SwitchableAccountNumbers() []string {
	out := []string{}
	for _, sl := range s.st.Slots() {
		if !sl.Disabled {
			out = append(out, sl.Number)
		}
	}
	return out
}

func (s *Switcher) AccountNumbers() []string {
	out := []string{}
	for _, sl := range s.st.Slots() {
		out = append(out, sl.Number)
	}
	return out
}

type Status struct {
	Slot         *store.Slot
	Usage        usage.UsageEntry
	TotalManaged int
	TakenAt      time.Time
}

func (s *Switcher) Status(ctx context.Context) Status {
	slots := s.st.Slots()
	if len(slots) == 0 {
		return Status{TakenAt: s.clk.Now()}
	}
	live, number := s.liveSlot()
	if number == "" {
		return Status{TotalManaged: len(slots), TakenAt: s.clk.Now()}
	}
	entries := s.usageFor(ctx, slots, nil, live, number)
	slots = s.st.Slots()
	for i := range slots {
		if slots[i].Number == number {
			sl := slots[i]
			return Status{Slot: &sl, Usage: entries[number], TotalManaged: len(slots), TakenAt: s.clk.Now()}
		}
	}
	return Status{TotalManaged: len(slots), TakenAt: s.clk.Now()}
}

func (st Status) JSON() map[string]any {
	if st.Slot == nil {
		return map[string]any{"schemaVersion": jsonout.SchemaVersion, "provider": ProviderID, "active": nil}
	}
	state, u := jsonout.UsageFields(st.Usage.ShownValue())
	number, _ := strconv.Atoi(st.Slot.Number)
	var usageVal, sentinel, fetchedAt, age any
	if u != nil {
		usageVal = u
	}
	if s := UsageState(st.Usage); s != "" {
		sentinel = s
	}
	if st.Usage.FetchedAt != nil {
		fetchedAt = *st.Usage.FetchedAt
	}
	if st.Usage.AgeS != nil {
		age = *st.Usage.AgeS
	}
	return map[string]any{
		"schemaVersion": jsonout.SchemaVersion,
		"provider":      ProviderID,
		"active": map[string]any{
			"number":      number,
			"email":       st.Slot.Email,
			"workspace":   st.Slot.WorkspaceName,
			"alias":       st.Slot.Alias,
			"plan":        st.Slot.Plan,
			"managed":     true,
			"usageStatus": state,
			"usage":       usageVal,
			"sentinel":    sentinel,
			"fetchedAt":   fetchedAt,
			"ageSeconds":  age,
		},
		"totalManagedAccounts": st.TotalManaged,
	}
}

func (st Status) Render(w io.Writer) {
	if st.Slot == nil {
		fmt.Fprintf(w, "%s %s\n", printer.Bolded("Status:"), printer.Dimmed("No active Agy account"))
		return
	}
	ws := termsafe.Strip(st.Slot.WorkspaceName)
	if ws == "" {
		ws = "personal"
	}
	fmt.Fprintf(w, "%s %s (%s %s)\n", printer.Bolded("Status:"), printer.Accent("Agy-"+st.Slot.Number),
		termsafe.Strip(st.Slot.Email), printer.Muted("["+ws+"]"))
	fmt.Fprintf(w, "  %s\n", printer.Dimmed(fmt.Sprintf("Total managed Agy accounts: %d", st.TotalManaged)))
	for _, line := range usageLines(st.Usage, st.TakenAt) {
		fmt.Fprintf(w, "  %s\n", line)
	}
}

func UsageState(e usage.UsageEntry) string {
	if e.Sentinel != "" {
		return e.Sentinel
	}
	return e.Failure()
}

func UsageAge(e usage.UsageEntry) string {
	if e.LastGood == nil || e.AgeS == nil || (UsageState(e) == "" && *e.AgeS <= usage.ServeTTLS) {
		return ""
	}
	return printer.FormatElapsed(*e.AgeS)
}

func usageLines(e usage.UsageEntry, now time.Time) []string {
	var out []string
	appendWindow := func(label string, win map[string]any) {
		pct, ok := toFloat(win["pct"])
		if !ok {
			return
		}
		line := fmt.Sprintf("%s: %.0f%%", label, pct)
		if ra, _ := win["resets_at"].(string); ra != "" {
			if cd, _, ok := oauth.FormatReset(ra, now); ok {
				line += " " + printer.Muted("(resets in "+cd+")")
			}
		}
		out = append(out, line)
	}
	for _, w := range []struct{ key, label string }{{"five_hour", "5h"}, {"seven_day", "7d"}} {
		if win, ok := e.LastGood[w.key].(map[string]any); ok {
			appendWindow(w.label, win)
		}
	}
	for _, sw := range scopedWindows(e.LastGood) {
		label, _ := sw["name"].(string)
		if label == "" {
			label = "model"
		}
		appendWindow(termsafe.Strip(label), sw)
	}
	state, age := UsageState(e), UsageAge(e)
	switch {
	case state != "" && len(out) > 0 && age != "":
		return append([]string{printer.Dimmed("Usage: " + state + " · last seen " + age)}, out...)
	case state != "":
		return []string{printer.Dimmed("Usage: " + state)}
	case len(out) == 0:
		return []string{printer.Dimmed("Usage: unavailable")}
	case age != "":
		out[len(out)-1] += " " + printer.Muted("· "+age)
	}
	return out
}

func (s *Switcher) TokenStatus(identifier string) (map[string]any, error) {
	slot, err := transfer.ResolveSlot(s.st, identifier)
	if err != nil {
		return nil, err
	}
	payload := s.st.ReadSnapshot(slot.AccountKey)
	if payload == nil {
		return map[string]any{"number": slot.Number, "state": "no credentials"}, nil
	}
	rt := authfile.RefreshToken(payload)
	now := clock.Seconds(s.clk)
	var expiresAt, expiresIn any
	if exp := authfile.AccessTokenExpiry(payload); exp != nil {
		expiresAt, expiresIn = *exp, *exp-now
	}
	return map[string]any{
		"number":           slot.Number,
		"state":            "oauth",
		"expiresAt":        expiresAt,
		"expiresInSeconds": expiresIn,
		"hasRefreshToken":  rt != "",
	}, nil
}

func (s *Switcher) renumber(mapping map[string]string) error {
	return s.withLock(func(tx *store.Store) error { return tx.Renumber(mapping) })
}

func (s *Switcher) Swap(first, second string) (string, string, error) {
	a, err := transfer.ResolveSlot(s.st, first)
	if err != nil {
		return "", "", err
	}
	b, err := transfer.ResolveSlot(s.st, second)
	if err != nil {
		return "", "", err
	}
	if a.Number == b.Number {
		return "", "", cerr.Switch("Cannot swap an account with itself")
	}
	if err := s.renumber(map[string]string{a.AccountKey: b.Number, b.AccountKey: a.Number}); err != nil {
		return "", "", err
	}
	return a.Number, b.Number, nil
}

func (s *Switcher) Move(account, target string) (string, string, bool, error) {
	slot, err := transfer.ResolveSlot(s.st, account)
	if err != nil {
		return "", "", false, err
	}
	target = strings.TrimSpace(target)
	if n, err := strconv.Atoi(target); err != nil || !isDigits(target) || n < 1 {
		return "", "", false, cerr.Switch("'%s' is not a valid slot number", target)
	}
	if slot.Number == target {
		return slot.Number, target, false, nil
	}
	mapping := map[string]string{slot.AccountKey: target}
	swapped := false
	for _, o := range s.st.Slots() {
		if o.Number == target {
			mapping[o.AccountKey] = slot.Number
			swapped = true
			break
		}
	}
	if err := s.renumber(mapping); err != nil {
		return "", "", false, err
	}
	return slot.Number, target, swapped, nil
}

func (s *Switcher) Rotate(ctx context.Context) (SwitchResult, error) {
	candidates := s.SwitchableAccountNumbers()
	if len(candidates) == 0 {
		return SwitchResult{}, cerr.Switch("No rotatable Agy accounts")
	}
	active := s.CurrentAccountNumber()
	idx := -1
	for i, c := range candidates {
		if c == active {
			idx = i
		}
	}
	if active == "" || idx < 0 {
		return s.SwitchTo(ctx, candidates[0])
	}
	if len(candidates) == 1 {
		return SwitchResult{}, cerr.Switch("Only one rotatable Agy account — nothing to rotate to")
	}
	return s.SwitchTo(ctx, candidates[(idx+1)%len(candidates)])
}

func (s *Switcher) SwitchBest(ctx context.Context) (SwitchResult, error) {
	snap := s.AccountsSnapshot(ctx, nil)
	rotatable := map[string]bool{}
	for _, n := range s.SwitchableAccountNumbers() {
		rotatable[n] = true
	}
	active := s.CurrentAccountNumber()
	now := s.clk.Now()
	best := ""
	var bestPct *float64
	for _, a := range snap.Accounts {
		if !rotatable[a.Number] || a.Number == active {
			continue
		}
		pct := DecisionPctAt(a.Usage, now)
		if pct == nil {
			continue
		}
		if bestPct == nil || *pct < *bestPct {
			best, bestPct = a.Number, pct
		}
	}
	if best == "" {
		return SwitchResult{}, cerr.Switch("No Agy account with a known measurement to switch to")
	}
	return s.SwitchTo(ctx, best)
}

func DecisionPct(entry usage.UsageEntry) *float64 {
	return DecisionPctAt(entry, time.Now())
}

// DecisionPctAt reads entry's decision usage through oauth.AsOf at now so renewed windows score 0%.
func DecisionPctAt(entry usage.UsageEntry, now time.Time) *float64 {
	u, _ := entry.DecisionValue().(map[string]any)
	return BindingPct(oauth.AsOf(u, now))
}

// BindingPct returns the highest used percentage across Gemini's primary 5h and weekly windows.
func BindingPct(u map[string]any) *float64 {
	if u == nil {
		return nil
	}
	var best *float64
	consider := func(win map[string]any) {
		v, ok := toFloat(win["pct"])
		if !ok {
			return
		}
		if best == nil || v > *best {
			vv := v
			best = &vv
		}
	}
	for _, key := range []string{"five_hour", "seven_day"} {
		if win, ok := u[key].(map[string]any); ok {
			consider(win)
		}
	}
	return best
}

func scopedWindows(u map[string]any) []map[string]any {
	if u == nil {
		return nil
	}
	switch s := u["scoped"].(type) {
	case []any:
		var out []map[string]any
		for _, raw := range s {
			if m, ok := raw.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	case []map[string]any:
		return s
	}
	return nil
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
