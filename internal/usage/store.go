//go:build linux

// The cache/usage.json table: identity-guarded rows with the lock protocol
// (a) lock-read-reserve (b) fetch unlocked (c) lock-merge-write.
//
// Implements on-disk format + legacy handling, UsageStore
// methods: entries/claim/reserve/record/set_poll_plan/clear_dead_token, _failure_backoff_s. Writes go through atomicfile (mkstemp → replace
// → chmod 0600/0700 on non-Windows); reads are lock-free (atomic replaces).
// LastGood is persisted verbatim as a map.
package usage

import (
	"crypto/rand"
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/filelock"
)

// Store is the per-account usage table backed by cache/usage.json under
// cache/.usage.lock. The clock supplies epoch-second wall time (Python's
// injectable clock() -> float seam).
type Store struct {
	path     string
	lockPath string
	clk      clock.Clock
	onChange func()
	history  *historySink
}

// PollPlan is a scheduler's per-slot (nextPollAt, pollIntervalS). Nil pointers
// clear the respective field.
type PollPlan struct {
	NextPollAt *float64
	IntervalS  *float64
}

// NewStore returns a Store for cache/usage.json under cacheDir.
func NewStore(cacheDir string, clk clock.Clock) *Store {
	return &Store{
		path:     filepath.Join(cacheDir, "usage.json"),
		lockPath: filepath.Join(cacheDir, ".usage.lock"),
		clk:      clk,
	}
}

func (s *Store) now() float64 { return clock.Seconds(s.clk) }

// SetOnChange installs fn to run after every committed Record or SetPollPlan,
// once the usage lock is released (store wires it to the statusline.json
// rebuild). Set it once, before the store is used.
func (s *Store) SetOnChange(fn func()) { s.onChange = fn }

func (s *Store) changed(err error) error {
	if err == nil && s.onChange != nil {
		s.onChange()
	}
	return err
}

// -- raw I/O ---------------------------------------------------------------

// readRows returns the accounts map (values are the raw per-row objects,
// usually map[string]any). Missing, unreadable, corrupt, non-dict, or
// schemaVersion != 2 files read as an empty map.
func (s *Store) readRows() map[string]any {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return map[string]any{}
	}
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return map[string]any{}
	}
	top, ok := raw.(map[string]any)
	if !ok || !numEqualsInt(top["schemaVersion"], SchemaVersion) {
		return map[string]any{}
	}
	accounts, ok := top["accounts"].(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return accounts
}

func (s *Store) writeRows(rows map[string]any) error {
	return atomicfile.WriteJSON(s.path, map[string]any{
		"schemaVersion": SchemaVersion,
		"accounts":      rows,
	}, atomicfile.Opts{})
}

// matches reports whether a stored row's identity equals id:
// row is a dict AND row["email"] == id.Email AND
// row.get("organizationUuid", "") == id.OrgUUID.
func matches(row any, id Identity) bool {
	m, ok := row.(map[string]any)
	if !ok {
		return false
	}
	if !valEqStr(m["email"], id.Email) {
		return false
	}
	org, present := m["organizationUuid"]
	if !present {
		// row.get("organizationUuid", "") default.
		org = ""
	}
	return valEqStr(org, id.OrgUUID)
}

func freshRow(id Identity) map[string]any {
	return map[string]any{"email": id.Email, "organizationUuid": id.OrgUUID}
}

// -- read model ------------------------------------------------------------

// Entries returns an identity-guarded snapshot for the given slots.
// A row that is missing or belongs to a different account yields an empty
// UsageEntry. Reads are lock-free.
func (s *Store) Entries(ids map[string]Identity) map[string]UsageEntry {
	now := s.now()
	rows := s.readRows()
	out := make(map[string]UsageEntry, len(ids))
	for num, id := range ids {
		row := rows[num]
		if !matches(row, id) {
			out[num] = UsageEntry{}
			continue
		}
		m := row.(map[string]any)
		fetchedAt := numPtr(m["fetchedAt"])
		var lastGood map[string]any
		if lg, ok := m["lastGood"].(map[string]any); ok {
			lastGood = lg
		}
		var ageS *float64
		if fetchedAt != nil {
			a := now - *fetchedAt
			ageS = &a
		}
		consecutiveFailures := intOf(m["consecutiveFailures"])
		nextPollAt := numPtr(m["nextPollAt"])
		lastAttemptAt := numPtr(m["lastAttemptAt"])
		trustExtended := ageS != nil && *ageS <= TrustMaxAgeS &&
			(consecutiveFailures > 0 ||
				(nextPollAt != nil && now < *nextPollAt) ||
				(lastAttemptAt != nil && (now-*lastAttemptAt) < ClaimTTLS))
		lastError, _ := m["lastError"].(string)
		skipReason, _ := m["skipReason"].(string)
		out[num] = UsageEntry{
			LastGood:            lastGood,
			LastGoodMeters:      metersOf(m["lastGoodMeters"]),
			FetchedAt:           fetchedAt,
			AgeS:                ageS,
			LastAttemptAt:       lastAttemptAt,
			ConsecutiveFailures: consecutiveFailures,
			LastError:           lastError,
			BackoffUntil:        numPtr(m["backoffUntil"]),
			NextPollAt:          nextPollAt,
			PollIntervalS:       numPtr(m["pollIntervalS"]),
			Last429At:           numPtr(m["last429At"]),
			AuthDeadStrikes:     intOf(m["authDeadStrikes"]),
			TrustExtended:       trustExtended,
			SkipReason:          skipReason,
			SkipAt:              numPtr(m["skipAt"]),
		}
	}
	return out
}

// -- writes ----------------------------------------------------------------

// mutate read-modify-writes rows for nums under the lock. A row whose stored
// identity mismatches is replaced with a fresh one first.
func (s *Store) mutate(ids map[string]Identity, nums []string, mutator func(num string, row map[string]any)) error {
	_, err := s.mutateIf(ids, nums, func(num string, row map[string]any) bool {
		mutator(num, row)
		return true
	})
	return err
}

// ForgetAccount drops the rows of a removed account, under whatever number an
// earlier move left them. Without one it takes no lock and writes nothing.
func (s *Store) ForgetAccount(id Identity) error {
	drop := func(rows map[string]any) bool {
		before := len(rows)
		maps.DeleteFunc(rows, func(_ string, row any) bool { return matches(row, id) })
		return len(rows) != before
	}
	if !drop(s.readRows()) {
		return nil
	}
	return s.changed(filelock.New(s.lockPath, 0).With(func() error {
		rows := s.readRows()
		if !drop(rows) {
			return nil
		}
		return s.writeRows(rows)
	}))
}

// mutateIf is mutate whose mutator reports whether it changed the row; when no
// row changed nothing is written and wrote is false.
func (s *Store) mutateIf(ids map[string]Identity, nums []string, mutator func(num string, row map[string]any) bool) (wrote bool, err error) {
	return s.mutateRows(ids, nums, true, mutator)
}

// mutateRows is mutateIf that, without create, passes over a slot whose row is
// gone or another account's: what was read for a removed account.
func (s *Store) mutateRows(ids map[string]Identity, nums []string, create bool, mutator func(num string, row map[string]any) bool) (wrote bool, err error) {
	lock := filelock.New(s.lockPath, 0)
	err = lock.With(func() error {
		rows := s.readRows()
		changed := false
		for _, num := range nums {
			id := ids[num]
			row, _ := rows[num].(map[string]any)
			if !matches(rows[num], id) {
				if !create {
					continue
				}
				row = freshRow(id)
				rows[num] = row
				changed = true
			}
			if mutator(num, row) {
				changed = true
			}
		}
		if !changed {
			return nil
		}
		wrote = true
		return s.writeRows(rows)
	})
	return wrote, err
}

// Claim stamps lastAttemptAt on the given slots. No-op for empty nums.
func (s *Store) Claim(nums []string, ids map[string]Identity) error {
	if len(nums) == 0 {
		return nil
	}
	now := s.now()
	return s.mutate(ids, nums, func(_ string, row map[string]any) {
		row["lastAttemptAt"] = now
	})
}

// Reserve atomically wins the right to fetch: it re-checks eligibility and
// stamps lastAttemptAt in one locked pass, returning only the slots won. An identity-mismatch slot is replaced and won immediately.
// respectPlans=true requires stale data and a due, missing or overlong plan;
// respectPlans=false is the auto engine's (poll-due OR stale).
func (s *Store) Reserve(nums []string, ids map[string]Identity, respectPlans bool) ([]string, error) {
	won, _, err := s.reserve(nums, ids, respectPlans, "", nil)
	return won, err
}

// Claim is what a reservation stamped on the slots it won: the time, a token
// no other claim carries (ReserveReleasable's only), and the quota-history
// generation each won slot's account had when its poll started.
type Claim struct {
	at    float64
	token string
	gens  map[string]string
}

// ReserveClaim is Reserve that also returns its claim, for RecordClaim.
func (s *Store) ReserveClaim(nums []string, ids map[string]Identity, respectPlans bool) ([]string, Claim, error) {
	won, at, err := s.reserve(nums, ids, respectPlans, "", nil)
	return won, Claim{at: at, gens: s.bind(won, ids)}, err
}

// ReserveClaimOther is ReserveClaim in which a rejection of the default login
// does not hold back the slots in other, which another login reads.
func (s *Store) ReserveClaimOther(nums []string, ids map[string]Identity, respectPlans bool, other map[string]bool) ([]string, Claim, error) {
	won, at, err := s.reserve(nums, ids, respectPlans, "", other)
	return won, Claim{at: at, gens: s.bind(won, ids)}, err
}

// ReserveReleasable is Reserve whose claims ReleaseClaims can end.
func (s *Store) ReserveReleasable(nums []string, ids map[string]Identity, respectPlans bool) ([]string, Claim, error) {
	c := Claim{token: rand.Text()}
	won, at, err := s.reserve(nums, ids, respectPlans, c.token, nil)
	c.at, c.gens = at, s.bind(won, ids)
	return won, c, err
}

func (s *Store) reserve(nums []string, ids map[string]Identity, respectPlans bool, token string, other map[string]bool) ([]string, float64, error) {
	if len(nums) == 0 {
		return nil, 0, nil
	}
	now := s.now()
	var won []string
	lock := filelock.New(s.lockPath, 0)
	err := lock.With(func() error {
		rows := s.readRows()
		for _, num := range nums {
			id := ids[num]
			row, _ := rows[num].(map[string]any)
			if !matches(rows[num], id) {
				row = freshRow(id)
				rows[num] = row
			} else if !rowDue(row, now, respectPlans) || rowStruck(row) && !other[num] {
				continue
			}
			row["lastAttemptAt"] = now
			if token == "" {
				delete(row, "claim")
			} else {
				row["claim"] = token
			}
			won = append(won, num)
		}
		if len(won) > 0 {
			return s.writeRows(rows)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return won, now, nil
}

// Due lists the slots Reserve would win now, without stamping them.
func (s *Store) Due(nums []string, ids map[string]Identity, respectPlans bool) []string {
	now := s.now()
	rows := s.readRows()
	var due []string
	for _, num := range nums {
		row, _ := rows[num].(map[string]any)
		if !matches(rows[num], ids[num]) || rowDue(row, now, respectPlans) && !rowStruck(row) {
			due = append(due, num)
		}
	}
	return due
}

// Record merges fetch outcomes. Success and failure are mutually
// exclusive writers: success resets the failure fields, failure never touches
// lastGood/fetchedAt (stale-on-error), and either clears the skip reason. A skip
// writes only skipReason/skipAt, and only when the reason changed, so skipAt
// reads "skipped since"; a sentinel without a reason is a no-op.
func (s *Store) Record(outcomes map[string]FetchRecord, ids map[string]Identity) error {
	return s.RecordClaim(Claim{}, outcomes, ids)
}

// RecordClaim is Record for the slots c reserved: their successful fetches
// are also sampled into quota history under the generation c bound. A failure
// is dropped when a login was stored after c: it is the replaced login's. One
// whose slot another reader claimed since still counts. An outcome whose
// reserved row is gone is dropped.
func (s *Store) RecordClaim(c Claim, outcomes map[string]FetchRecord, ids map[string]Identity) error {
	effective := make(map[string]FetchRecord, len(outcomes))
	for n, r := range outcomes {
		if r.SkipReason != "" || r.Sentinel == "" {
			effective[n] = r
		}
	}
	if len(effective) == 0 {
		return nil
	}
	now := s.now()
	nums := make([]string, 0, len(effective))
	for n := range effective {
		nums = append(nums, n)
	}
	wrote, err := s.mutateRows(ids, nums, c.at == 0, func(num string, row map[string]any) bool {
		rec := effective[num]
		if rec.SkipReason != "" {
			if valEqStr(row["skipReason"], rec.SkipReason) {
				return false
			}
			row["skipReason"] = rec.SkipReason
			row["skipAt"] = now
			return true
		}
		if stored, _ := row["loginStoredAt"].(float64); rec.Error != "" && c.at != 0 && stored >= c.at {
			return false
		}
		row["lastAttemptAt"] = now
		delete(row, "skipReason")
		delete(row, "skipAt")
		if rec.Error == "" {
			row["lastGood"] = rec.Usage
			row["lastGoodMeters"] = meterRows(rec.Meters)
			row["fetchedAt"] = now
			row["consecutiveFailures"] = 0
			row["lastError"] = nil
			row["backoffUntil"] = nil
			if !rec.OtherLogin {
				row["authDeadStrikes"] = 0 // a success proves the token is alive
			}
		} else {
			failures := intOf(row["consecutiveFailures"]) + 1
			row["consecutiveFailures"] = failures
			row["lastError"] = rec.Error
			if rec.Error == "http-429" {
				// Kept across later successes: the planner floors the cadence
				// while a 429 is recent.
				row["last429At"] = now
			}
			row["backoffUntil"] = now + failureBackoffS(failures, rec.RetryAfterS)
			if permanentAuthErrors[rec.Error] && !rec.OtherLogin {
				row["authDeadStrikes"] = intOf(row["authDeadStrikes"]) + 1
			}
		}
		return true
	})
	if err != nil || !wrote {
		return err
	}
	err = s.changed(nil)
	s.observe(effective, ids, c.gens, now)
	return err
}

// SetPollPlan persists the scheduler's per-slot (nextPollAt, pollIntervalS). A nil pointer clears the field. No-op for empty plans.
func (s *Store) SetPollPlan(plans map[string]PollPlan, ids map[string]Identity) error {
	return s.setPollPlan(plans, ids, true)
}

// UpdatePollPlan is SetPollPlan in the rows there are: a plan that follows a
// reading writes no row for an account removed since.
func (s *Store) UpdatePollPlan(plans map[string]PollPlan, ids map[string]Identity) error {
	return s.setPollPlan(plans, ids, false)
}

func (s *Store) setPollPlan(plans map[string]PollPlan, ids map[string]Identity, create bool) error {
	if len(plans) == 0 {
		return nil
	}
	nums := make([]string, 0, len(plans))
	for n := range plans {
		nums = append(nums, n)
	}
	_, err := s.mutateRows(ids, nums, create, func(num string, row map[string]any) bool {
		p := plans[num]
		row["nextPollAt"] = ptrVal(p.NextPollAt)
		row["pollIntervalS"] = ptrVal(p.IntervalS)
		return true
	})
	return s.changed(err)
}

// ClearDeadToken lifts the dead-token quarantine for slots whose credential was
// replaced: it resets the strike count and the failure/backoff state and ends
// a read under way. No-op for empty nums.
func (s *Store) ClearDeadToken(nums []string, ids map[string]Identity) error {
	if len(nums) == 0 {
		return nil
	}
	now := s.now()
	return s.mutate(ids, nums, func(_ string, row map[string]any) {
		clearFailure(row)
		endRead(row, now)
	})
}

// LoginReplaced ends a read of num's former login under way, and with that
// login the rejection it drew; a failure for now keeps its backoff.
func (s *Store) LoginReplaced(num string, id Identity) error {
	now := s.now()
	return s.mutate(map[string]Identity{num: id}, []string{num}, func(_ string, row map[string]any) {
		if rowStruck(row) {
			clearFailure(row)
		}
		endRead(row, now)
	})
}

func clearFailure(row map[string]any) {
	row["authDeadStrikes"] = 0
	row["consecutiveFailures"] = 0
	row["lastError"] = nil
	row["backoffUntil"] = nil
}

// endRead: a login was stored at now, so RecordClaim drops the failure of a
// read that began before.
func endRead(row map[string]any, now float64) {
	row["loginStoredAt"] = now
	row["lastAttemptAt"] = nil
}

// ForgetAttempts readies slots whose login was just replaced: the failure, a
// dead-login quarantine, the backoff and the claim of the last attempt end,
// and the next poll is due now; a reading younger than ServeTTLS still serves.
func (s *Store) ForgetAttempts(nums []string, ids map[string]Identity) error {
	if len(nums) == 0 {
		return nil
	}
	now := s.now()
	return s.changed(s.mutate(ids, nums, func(_ string, row map[string]any) {
		clearFailure(row)
		endRead(row, now)
		row["nextPollAt"] = now
	}))
}

// ReleaseClaims ends c on those of nums a stopped pass did not read, so the
// next pass reads them at once. A slot claimed, recorded or reassigned since
// keeps its row.
func (s *Store) ReleaseClaims(nums []string, c Claim, ids map[string]Identity) error {
	if len(nums) == 0 || c.token == "" {
		return nil
	}
	return filelock.New(s.lockPath, 0).With(func() error {
		rows := s.readRows()
		changed := false
		for _, num := range nums {
			if !matches(rows[num], ids[num]) {
				continue
			}
			row := rows[num].(map[string]any)
			if la := numPtr(row["lastAttemptAt"]); la != nil && *la == c.at && valEqStr(row["claim"], c.token) {
				row["lastAttemptAt"] = nil
				delete(row, "claim")
				changed = true
			}
		}
		if !changed {
			return nil
		}
		return s.writeRows(rows)
	})
}

// EndBackoffBefore ends the failure backoff of each slot whose newest attempt
// failed before changedAt[num]: a credential changed since may succeed. The
// failure count stays, so a new failure backs off as the next one would.
// Nothing is written unless a backoff ends.
func (s *Store) EndBackoffBefore(changedAt map[string]float64, ids map[string]Identity) error {
	if len(changedAt) == 0 {
		return nil
	}
	now := s.now()
	nums := make([]string, 0, len(changedAt))
	for n := range changedAt {
		nums = append(nums, n)
	}
	wrote, err := s.mutateIf(ids, nums, func(num string, row map[string]any) bool {
		bu, la := numPtr(row["backoffUntil"]), numPtr(row["lastAttemptAt"])
		if intOf(row["consecutiveFailures"]) == 0 || bu == nil || now >= *bu || la == nil || *la >= changedAt[num] {
			return false
		}
		row["backoffUntil"] = nil
		return true
	})
	if err != nil || !wrote {
		return err
	}
	return s.changed(nil)
}

func rowStruck(row map[string]any) bool { return intOf(row["authDeadStrikes"]) >= AuthDeadStrikes }

// rowDue evaluates a stored row's fetch eligibility under the write lock, but
// for a rejection of the default login (rowStruck).
func rowDue(row map[string]any, now float64, respectPlans bool) bool {
	if bu := numPtr(row["backoffUntil"]); bu != nil && now < *bu {
		return false
	}
	if la := numPtr(row["lastAttemptAt"]); la != nil && (now-*la) < ClaimTTLS {
		return false
	}
	fetchedAt := numPtr(row["fetchedAt"])
	stale := fetchedAt == nil || (now-*fetchedAt) > ServeTTLS
	nextPollAt := numPtr(row["nextPollAt"])
	pollDue := nextPollAt != nil && now >= *nextPollAt
	if respectPlans {
		// Old versions parked exhausted accounts until their reset, possibly
		// days away. Recover those persisted plans before their measurement
		// becomes unusable; backoff, quarantine and claims still win above.
		return stale && (pollDue || nextPollAt == nil || fetchedAt == nil || now-*fetchedAt >= ParkCapS)
	}
	return pollDue || stale
}

// FailureBackoffS is failureBackoffS without a Retry-After.
func FailureBackoffS(consecutiveFailures int) float64 {
	return failureBackoffS(consecutiveFailures, nil)
}

// failureBackoffS computes the failure backoff seconds. With no
// Retry-After it is 30·2^(n-1) capped at 600; Retry-After:0 floors at
// EDGE_BACKOFF_S (capped at 600); Retry-After:N>0 honors N (capped at 900) as a
// floor under the exponential curve.
func failureBackoffS(consecutiveFailures int, retryAfterS *float64) float64 {
	exp := consecutiveFailures - 1
	if exp < 0 {
		exp = 0
	}
	computed := math.Min(BackoffBaseS*math.Pow(2, float64(exp)), BackoffCapS)
	if retryAfterS == nil {
		return computed
	}
	if *retryAfterS == 0 {
		return math.Min(math.Max(computed, EdgeBackoffS), BackoffCapS)
	}
	return math.Max(math.Min(*retryAfterS, RetryAfterFloorCapS), computed)
}

// -- value helpers ---------------------------------------------------------

// valEqStr reports whether v is a string equal to s (mirrors Python's == which
// is False for a non-string, e.g. a JSON null).
func valEqStr(v any, s string) bool {
	str, ok := v.(string)
	return ok && str == s
}

// numPtr coerces an int/float JSON value to *float64, else nil.
func numPtr(v any) *float64 {
	switch x := v.(type) {
	case float64:
		return &x
	case float32:
		f := float64(x)
		return &f
	case int:
		f := float64(x)
		return &f
	case int64:
		f := float64(x)
		return &f
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return &f
		}
	}
	return nil
}

// intOf coerces a numeric JSON value to int (truncating), else 0 (Python
// int(x or 0)).
func intOf(v any) int {
	if p := numPtr(v); p != nil {
		return int(*p)
	}
	return 0
}

// numEqualsInt reports whether a JSON number value equals n.
func numEqualsInt(v any, n int) bool {
	p := numPtr(v)
	return p != nil && *p == float64(n)
}

// ptrVal dereferences a *float64 to an any (nil pointer -> nil, so JSON emits
// null).
func ptrVal(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
