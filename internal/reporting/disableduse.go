//go:build linux

package reporting

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/store"
)

// DisabledUse is what still uses a disabled account.
type DisabledUse struct {
	Default, Fable bool
	// MythosSessions are the linked sessions, of every model, on its Mythos
	// login; nil when they cannot be read.
	MythosSessions *int
}

// disabledUse is nil for an account that is not disabled.
func disabledUse(s *store.Store, data *store.SequenceData, info AccountInfo, fable *fableView) *DisabledUse {
	num := strconv.Itoa(info.Number)
	if !recordDisabled(data, num) {
		return nil
	}
	use := &DisabledUse{Default: info.IsActive, Fable: fable != nil && fable.live.Slot == num}
	if n, err := countLinksOnLogin(s.BackupDir(), store.MythosLoginDir(s.BackupDir(), info.Email, info.OrgUUID)); err == nil {
		use.MythosSessions = &n
	}
	return use
}

// By names what still uses the account, "" for nothing.
func (u *DisabledUse) By() string {
	if u == nil {
		return ""
	}
	var by []string
	if u.Default {
		by = append(by, "the default login")
	}
	if u.Fable {
		by = append(by, "the Fable store")
	}
	if n := u.MythosSessions; n != nil && *n == 1 {
		by = append(by, "1 session on its Mythos login")
	} else if n != nil && *n > 1 {
		by = append(by, fmt.Sprintf("%d sessions on its Mythos login", *n))
	}
	if last := len(by) - 1; last > 0 {
		return strings.Join(by[:last], ", ") + " and " + by[last]
	}
	return strings.Join(by, "")
}

// Marker is list's marker of a disabled account, "" for an enabled one.
func (u *DisabledUse) Marker() string {
	if u == nil {
		return ""
	}
	if by := u.By(); by != "" {
		return "(disabled, still in use by " + by + ")"
	}
	return "(disabled)"
}

// DisabledMark is " (disabled)" after a disabled account's name, else "".
func DisabledMark(data *store.SequenceData, num string) string {
	if recordDisabled(data, num) {
		return " (disabled)"
	}
	return ""
}

// ParkingLine is the parked Fable store's line, with the account it is ready
// for marked while disabled.
func ParkingLine(p *store.FableParking, data *store.SequenceData) string {
	line := p.Description()
	if p == nil || p.ReadyAccount == "" {
		return line
	}
	name := "Account-" + p.ReadyAccount
	return strings.Replace(line, name, name+DisabledMark(data, p.ReadyAccount), 1)
}
