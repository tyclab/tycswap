package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/oauth"
)

// RefreshDeclined is the RefreshOutcome error of a guarded refresh that was
// not attempted: the lock was busy, the slot became the live login or has a
// live session, or its backup is gone.
const RefreshDeclined = "refresh_declined"

// SendRefresh sends c's refresh of creds, subject's login ("account 3"), and
// logs it to the store's log as oauth.LoggedRefresh does. The client bounds
// the request. The refresh stays in flight, and an exit waits for it, until
// the caller runs stored once the successor is written (DESIGN A129).
func (s *Store) SendRefresh(ctx context.Context, c oauth.Client, subject, creds string) (out oauth.RefreshOutcome, stored func()) {
	stored = oauth.HoldRefresh()
	return oauth.LoggedRefresh(ctx, c, s.Log, subject, creds), stored
}

// Why RefreshDefaultLiveGuarded sent nothing.
var (
	ErrNoLiveLogin    = errors.New("no login in the live store")
	ErrLiveChanged    = errors.New("live credential changed since it was read; refresh skipped")
	ErrLiveInUse      = errors.New("a Claude Code client or session uses the live login")
	ErrNotSlotLineage = errors.New("the live login is not the slot's lineage")
)

// RefreshDefaultLiveGuarded refreshes the store's live login, account num's,
// under WithLiveLocks, so no successor waits for a lock (DESIGN A129). Under
// the locks the live login is read again, and nothing is sent when it is not
// held, a client or session uses it, or it is not slot num's lineage. The
// successor goes into the live store with its seat-wide keys as read there,
// then into slot num; a slot that could not take it gets it from the next
// pass's harvest. err says why nothing was sent or the live store could not
// take the successor.
func (s *Store) RefreshDefaultLiveGuarded(ctx context.Context, c oauth.Client, num, email, held string) (oauth.RefreshOutcome, error) {
	out := oauth.RefreshOutcome{Error: RefreshDeclined}
	var why error
	err := s.WithLiveLocks(func() error {
		live, _, err := s.Creds.ReadActive()
		switch {
		case err != nil || live == "":
			why = ErrNoLiveLogin
		case !oauth.SameAccountBlock(live, held):
			why = ErrLiveChanged
		case s.ClientRunning() || len(s.LiveSessionPidsFor(num, email)) > 0:
			why = ErrLiveInUse
		case !s.holdsAccountLineage(num, email, live):
			why = ErrNotSlotLineage
		}
		if why != nil {
			return nil
		}
		var stored func()
		out, stored = s.SendRefresh(ctx, c, "account "+num, live)
		defer stored()
		if out.Credentials == "" {
			return nil
		}
		if err := s.Creds.WriteActiveAccount(out.Credentials); err != nil {
			if s.Log != nil {
				s.Log.Warningf("Refreshed the login of account %s but could not store it: %v", num, err)
			}
			why = fmt.Errorf("refreshed login could not be stored (%v); sign account %s in again with tycswap login %s --lineage default", err, num, num)
			out = oauth.RefreshOutcome{Error: oauth.ErrRefreshFailed}
			return nil
		}
		if err := s.WriteAccountCredentials(num, email, oauth.AccountOnly(out.Credentials)); err != nil && s.Log != nil {
			s.Log.Warningf("Refreshed the login of account %s; its slot could not take a copy (%v), the next list stores it", num, err)
		}
		return nil
	})
	if err != nil {
		why = fmt.Errorf("refresh skipped: %w", err)
	}
	return out, why
}

// holdsAccountLineage reports whether slot num's stored login is live's
// account part or lineage.
func (s *Store) holdsAccountLineage(num, email, live string) bool {
	backup, _ := s.ReadAccountCredentials(num, email)
	return oauth.SameAccountBlock(live, backup) || fingerprintsEqual(live, backup)
}

// WithLiveLocks runs fn under the store lock and AcquireLiveLocks.
func (s *Store) WithLiveLocks(fn func() error) error {
	return s.Lock.With(func() error {
		release, err := s.AcquireLiveLocks()
		if err != nil {
			return err
		}
		defer release()
		return fn()
	})
}

// AcquireLiveLocks takes Claude Code's credential, config and storage-write
// locks of the store's live login, the order a switch takes them after the
// store lock (spec 03§7.4, DESIGN A55); release frees them in reverse.
// Nothing is held when err is set.
func (s *Store) AcquireLiveLocks() (release func(), err error) {
	acquire := []func() (*cclock.Handle, error){
		func() (*cclock.Handle, error) { return cclock.AcquireCredentials(0, s.Clk) },
		func() (*cclock.Handle, error) { return cclock.Acquire(cclock.ConfigLockDir(), 0, s.Clk) },
		func() (*cclock.Handle, error) { return cclock.AcquireStorageWrite(0, s.Clk) },
	}
	if s.group != "" {
		dir := s.ProfileDir()
		acquire = []func() (*cclock.Handle, error){
			func() (*cclock.Handle, error) { return cclock.AcquireProfileCredentials(dir, 0, s.Clk) },
			func() (*cclock.Handle, error) { return cclock.Acquire(s.GlobalConfigPath()+".lock", 0, s.Clk) },
			func() (*cclock.Handle, error) { return cclock.AcquireProfileStorageWrite(dir, 0, s.Clk) },
		}
	}
	var held []*cclock.Handle
	release = func() {
		for i := len(held) - 1; i >= 0; i-- {
			held[i].Release()
		}
	}
	for _, take := range acquire {
		h, err := take()
		if err != nil {
			release()
			return func() {}, err
		}
		held = append(held, h)
	}
	return release, nil
}

// The lock is taken BEFORE the refresh: a rotated refresh token may die once issued, so an unpersistable refresh must not run.
// Under it the slot is re-checked and the backup re-read; a lineage that moved on is returned as stored, unrefreshed.
func (s *Store) RefreshBackupGuarded(ctx context.Context, c oauth.Client, num, email, held string) oauth.RefreshOutcome {
	s = s.Fresh()
	return s.refreshStoredLogin(ctx, c, num, email, held, func() bool {
		owner, err := s.CredentialOwner(num)
		if err != nil || owner.Scope != "" {
			return true
		}
		if cur := s.CurrentAccountNumber(); cur != nil && *cur == num {
			return true // became the live login: Claude Code owns its token now
		}
		return len(s.LiveSessionPidsFor(num, email)) > 0 // a session in its former profile owns this lineage
	}, storedLoginWords{subject: "account " + num,
		unstored: "Refreshed the token for account %s but could not store it: %v",
		skipped:  "Skipped the token refresh for account %s: %v"})
}

// storedLoginWords are what a stored login's refresh names: the subject of
// its log line and the texts of its two warnings.
type storedLoginWords struct{ subject, unstored, skipped string }

// refreshStoredLogin is the guarded refresh of account num's login stored in
// st, under st's store lock: nothing is sent while declined says the login is
// another's to refresh, a lineage that moved on comes back as stored, and only
// that login's file is written (RefreshBackupGuarded, RefreshFableBackupGuarded).
func (st *Store) refreshStoredLogin(ctx context.Context, c oauth.Client, num, email, held string, declined func() bool, words storedLoginWords) oauth.RefreshOutcome {
	out := oauth.RefreshOutcome{Error: RefreshDeclined}
	err := st.Lock.With(func() error {
		if declined() {
			return nil
		}
		backup, _ := st.ReadAccountCredentials(num, email)
		if backup == "" {
			return nil
		}
		if !fingerprintsEqual(backup, held) {
			// Someone else moved the lineage on. Their credential is on disk
			// already; use it if it is a credential at all.
			if oauth.ExtractAccessToken(backup) != "" {
				out = oauth.RefreshOutcome{Credentials: backup}
			}
			return nil
		}
		var stored func()
		out, stored = st.SendRefresh(ctx, c, words.subject, backup)
		defer stored()
		if out.Credentials == "" {
			return nil
		}
		if werr := st.WriteAccountCredentials(num, email, out.Credentials); werr != nil {
			if st.Log != nil {
				st.Log.Warningf(words.unstored, num, werr)
			}
			out = oauth.RefreshOutcome{Error: oauth.ErrRefreshFailed}
		}
		return nil
	})
	if err != nil && st.Log != nil {
		st.Log.Debugf(words.skipped, num, err)
	}
	return out
}

// fingerprintsEqual reports whether two credentials share a refresh-token
// lineage.
func fingerprintsEqual(a, b string) bool {
	fa := oauth.CredentialFingerprint(a)
	fb := oauth.CredentialFingerprint(b)
	return fa != nil && fb != nil && *fa == *fb
}
