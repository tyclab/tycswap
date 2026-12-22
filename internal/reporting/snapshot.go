//go:build linux

package reporting

import (
	"strconv"

	"github.com/tyclab/tycswap/internal/autoswitch"
	"github.com/tyclab/tycswap/internal/clock"
	"github.com/tyclab/tycswap/internal/cvp"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/trayview"
	"github.com/tyclab/tycswap/internal/usage"
)

// Email, OrgName and Alias are stored values from exports, APIs and other tools' files: text renderers must termsafe.Strip them.
type AccountSnapshot struct {
	Number   string
	Email    string
	OrgName  string
	OrgUUID  string
	IsActive bool
	Kind     string // "oauth" | "api_key"
	BaseURL  string
	// Switchable reports that the slot has both a stored credential and a stored
	// config backup, independent of the disabled flag (store.AccountIsSwitchable).
	Switchable bool
	Usage      usage.UsageEntry
	Alias      string
	Plan       string // plan name Claude Code reports for the login, "" when unknown
	NoStart    bool   // the no-start mark
	Mythos     bool   // runs Mythos
	MythosBy   string // what decided Mythos: store.MythosByCatalog, MythosByForced or ""
	// FableCapable and FableBy are the Fable answer and what decided it
	// (store.FableEntitlement).
	FableCapable bool
	FableBy      string
	// CVP is the account's last model catalog answer, nil without one.
	CVP      *cvp.Result
	Disabled bool // held out of auto-rotation (still a valid explicit target)
	// DisabledUse is what still uses the account; nil while it is enabled.
	DisabledUse *DisabledUse
	// Excludes the engine's transient quarantine: necessary, not sufficient, for an automatic pick.
	RotationEligible     bool
	OwnershipBlockReason string
	// Quarantine is the engine's entry that holds the default login out, nil for none.
	Quarantine      *autoswitch.QuarantineEntry
	AtLimit         bool
	LimitingWindows []string
	// "" means ProviderClaude so existing literals keep working; read it through ProviderName or Key.
	Provider string
	// Codex identifies accounts by a stable key even if two workspaces have the same display name.
	AccountKey string `json:"-"`
	// FableLogin is the account's Fable login; nil without one.
	FableLogin  *FableLogin
	MythosLogin *MythosLogin
	// Logins is the account's three logins; nil for Codex.
	Logins *AccountLogins
	Models []string
	// OpusShare is what the account keeps of its week for Fable and Mythos;
	// nil without a reserve or a reading (OpusShareFor).
	OpusShare *OpusShare
}

const (
	ProviderClaude = trayview.ProviderClaude
	ProviderCodex  = trayview.ProviderCodex
	ProviderAgy    = trayview.ProviderAgy
)

func providerOrDefault(p string) string {
	if p == "" {
		return ProviderClaude
	}
	return p
}

func (a AccountSnapshot) ProviderName() string { return providerOrDefault(a.Provider) }

// Key returns "<provider>:<number>", the identity that stays unique once more
// than one provider is listed (claude-swap PR #252 models.py
// AccountSnapshot.key). Slot numbers are per-provider, so "1" names a Claude
// account and a Codex one; any surface that shows both — the dashboard, the
// tray — must address rows by Key, never by Number, or a keystroke aimed
// at one provider lands on the other.
func (a AccountSnapshot) Key() string { return a.ProviderName() + ":" + a.Number }

func (a AccountSnapshot) DisplayTag() string { return displayTag(a.Email, a.OrgName) }

// DefaultLogin is the row's default login, the zero value without logins:
// SentinelNoteFor's remedy for a dead login.
func (a AccountSnapshot) DefaultLogin() LoginState {
	if a.Logins == nil {
		return LoginState{}
	}
	return a.Logins.Default
}

// AccountsSnapshot is the coherent one-pass view of every managed account (Python's
// models.py AccountsSnapshot). ActiveNumber is "" when there is no active
// managed account. The type name is fixed by the frozen tui.Facade interface, so the producing free function is Snapshot rather than a
// same-named function.
type AccountsSnapshot struct {
	ActiveNumber string
	Accounts     []AccountSnapshot
	TakenAt      float64
	Provider     string
	// Fable is the Fable store as status --json shows it; nil while no
	// account has a Fable login.
	Fable  map[string]any
	Mythos map[string]any
	// StartRefusedWarning is StartRefusedWarning's text, "" without one.
	StartRefusedWarning string
}

func (s AccountsSnapshot) ProviderName() string { return providerOrDefault(s.Provider) }

// Snapshot takes one coherent snapshot of every managed account. fetch has CollectUsageEntries semantics: nil makes every
// stale account eligible; a set restricts which accounts may be fetched.
// *core.Switcher's frozen AccountsSnapshot method delegates here.
func Snapshot(s *store.Store, fetch map[string]bool) *AccountsSnapshot {
	s = passStore(s.OneRead(), fetch)
	infos := BuildAccountsInfo(s)
	entries := CollectUsageEntries(s, infos, fetch)
	data, _ := s.ReadSequence()
	models := configuredModels(s)
	fable := readFableView(s, data)
	mythos := readMythosView(s, data)
	logins := loginsFrom(s, data, fable, mythos, infos)
	health := s.LoginHealth(data, LineageDefault)
	set := settings.Load(s.BackupDir())

	var activeNumber string
	accounts := make([]AccountSnapshot, 0, len(infos))
	for _, info := range infos {
		num := strconv.Itoa(info.Number)
		if info.IsActive {
			activeNumber = num
		}
		atLimit, limiting := atLimitFor(entries[num].DecisionValue(), models, s.Clk.Now())
		switchable := s.AccountIsSwitchable(num)
		disabled := recordDisabled(data, num)
		ownershipBlock := s.RotationOwnershipBlockReason(num)
		runsMythos := s.MythosEntitlement(data, num)
		runsFable := s.FableEntitlement(data, num)
		var check *cvp.Result
		if r, ok := s.CVPResult(data, num); ok {
			check = &r
		}
		var allocation []string
		if rec, ok := recordFor(data, num); ok {
			if _, has := rec[store.ModelsKey]; !has {
				allocation = []string{}
			} else if models, valid := store.ModelsFrom(data, num); valid {
				allocation = models
			}
		}
		var accountLogins *AccountLogins
		if l, ok := logins[num]; ok {
			accountLogins = &l
		}
		share, _ := OpusShareFor(s, data, num, entries[num].DecisionValue(), set, s.Clk.Now())
		accounts = append(accounts, AccountSnapshot{
			OpusShare:            share,
			Logins:               accountLogins,
			Number:               num,
			Email:                info.Email,
			OrgName:              info.OrgName,
			OrgUUID:              info.OrgUUID,
			IsActive:             info.IsActive,
			Kind:                 s.AccountKindFor(num),
			BaseURL:              info.BaseURL,
			Switchable:           switchable,
			Usage:                entries[num],
			Alias:                info.Alias,
			Plan:                 info.Plan,
			Disabled:             disabled,
			DisabledUse:          disabledUse(s, data, info, fable),
			NoStart:              store.NoStartFrom(data, num),
			Mythos:               runsMythos.Allowed,
			MythosBy:             runsMythos.By,
			FableCapable:         runsFable.Capable,
			FableBy:              runsFable.By,
			CVP:                  check,
			RotationEligible:     rotationEligible(data, switchable, disabled, s.AccountKindFor(num)) && ownershipBlock == "",
			OwnershipBlockReason: ownershipBlock,
			Quarantine:           health[num].Entry,
			AtLimit:              atLimit,
			LimitingWindows:      limiting,
			Provider:             ProviderClaude,
			FableLogin:           fable.login(num), MythosLogin: mythos.logins[num], Models: allocation,
		})
	}
	snap := &AccountsSnapshot{
		ActiveNumber: activeNumber, Mythos: mythos.object, StartRefusedWarning: StartRefusedWarning(s, data),
		Accounts: accounts,
		TakenAt:  clock.Seconds(s.Clk),
		Provider: ProviderClaude,
	}
	if fable != nil {
		snap.Fable = fable.object(s, data, entries[fable.live.Slot].AccountReading())
	}
	return snap
}

// A nil roster carries no disabled information, so no slot is eligible: fail closed like store.RotationEligible.
func rotationEligible(data *store.SequenceData, switchable, disabled bool, kind string) bool {
	return data != nil && switchable && !disabled && kind != "api_key"
}

// UsageFetchStamps returns each managed slot's fetchedAt from the usage store — a
// pure file read, no fetching or credential access. The TUI watch view diffs consecutive stamps to flash rows
// whose usage just refreshed. A slot with no stamp yields a nil pointer.
func UsageFetchStamps(s *store.Store) map[string]*float64 {
	data, _ := s.ReadSequence()
	if data == nil {
		return map[string]*float64{}
	}
	identities := make(map[string]usage.Identity, len(data.Accounts))
	for num, raw := range data.Accounts {
		rec := decodeRecord(raw)
		identities[num] = usage.Identity{Email: recStr(rec, "email"), OrgUUID: recStr(rec, "organizationUuid")}
	}
	out := make(map[string]*float64, len(identities))
	for num, entry := range s.Usage.Entries(identities) {
		out[num] = entry.FetchedAt
	}
	return out
}
