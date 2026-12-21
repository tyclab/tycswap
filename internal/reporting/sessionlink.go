//go:build linux

package reporting

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/atomicfile"
	"github.com/tyclab/tycswap/internal/cclock"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/filelock"
	"github.com/tyclab/tycswap/internal/logging"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/store"
)

type SessionLink struct {
	ID     string `json:"-"`
	Family string `json:"-"`
	// Binding is the session record's resume identity, read only.
	Binding          string `json:"-"`
	Token            string `json:"token"`
	PID              int    `json:"pid"`
	ProcStart        string `json:"procStart"`
	Target           string `json:"target"`
	Wanted           string `json:"wanted,omitempty"`
	ResumeMythos     string `json:"resumeMythos,omitempty"`
	Question         string `json:"question,omitempty"`
	SharedMythos     bool   `json:"sharedMythos,omitempty"`
	ObservePending   bool   `json:"observePending,omitempty"`
	LastMoveDeferral string `json:"lastMoveDeferral,omitempty"`
	// Placed: the session's first placement has run. A start's link begins
	// unplaced on the launch login; a saved link without the field is placed.
	Placed bool `json:"placed"`
	// MythosFallback: a Mythos session stays on the own login it came up on,
	// at its limit, for want of a Mythos login with room; its status lines
	// place it afresh until one has room.
	MythosFallback bool `json:"mythosFallback,omitempty"`
	// FableAdmission is the recovered Fable login (its digest) this launch
	// was prepared and registered for: its first session may enter the store
	// once; no later session in the process inherits it.
	FableAdmission string `json:"fableAdmission,omitempty"`
}

func (l *SessionLink) UnmarshalJSON(raw []byte) error {
	type fields SessionLink
	v := fields{Placed: true}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	*l = SessionLink(v)
	return nil
}

// wantsMythos: the session on the link wants a Mythos login.
func (l *SessionLink) wantsMythos(family string) bool {
	return l.Wanted == "mythos" || l.Wanted == "" && family == "mythos"
}

func linkOwner(token string) (int, string, bool) {
	parts := strings.Split(token, "-")
	if len(parts) != 3 {
		return 0, "", false
	}
	pid, err := strconv.Atoi(parts[0])
	start, e := strconv.ParseUint(parts[1], 10, 64)
	_, hexErr := hex.DecodeString(parts[2])
	return pid, parts[1], err == nil && pid > 1 && e == nil && start > 0 && len(parts[2]) == 32 && hexErr == nil
}

func IsSessionLink(root, path string) bool {
	_, _, ok := linkOwner(filepath.Base(path))
	return ok && filepath.Dir(path) == filepath.Join(root, "links") && filepath.Clean(path) == path
}

func SessionTargetScope(root, target string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch target {
	case filepath.Join(home, ".claude"):
		return "", nil
	case paths.FableStoreDir(root):
		return "fable", nil
	}
	digest := filepath.Base(target)
	if filepath.Dir(target) == store.MythosLoginRoot(root) && len(digest) == 64 {
		if _, err := hex.DecodeString(digest); err == nil {
			return "mythos/" + digest, nil
		}
	}
	return "", errors.New("invalid session login folder")
}

func checkTarget(root, target string) error {
	scope, err := SessionTargetScope(root, target)
	if err != nil {
		return err
	}
	dir, err := filepath.EvalSymlinks(target)
	if err != nil {
		return err
	}
	if scope != "" {
		base, err := filepath.EvalSymlinks(root)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, target)
		if err != nil || dir != filepath.Join(base, rel) {
			return errors.New("login folder contains a symlink")
		}
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("session login is not a directory")
	}
	return nil
}

func linksDir(root string) (string, error) {
	dir := filepath.Join(root, "links")
	fi, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() || fi.Mode().Perm() != 0700 {
		return "", errors.New("session links require a private links directory")
	}
	return dir, nil
}

func ResolveSessionLink(root, path string) (string, error) {
	if !IsSessionLink(root, path) {
		return "", errors.New("invalid session link path")
	}
	if _, err := linksDir(root); err != nil {
		return "", err
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", err
	}
	if err := checkTarget(root, target); err != nil {
		return "", err
	}
	return target, nil
}

func CreateSessionLink(root, target string) (string, error) {
	if warn, err := paths.CheckPrivateRoot(root); err != nil {
		return "", err
	} else if warn != "" {
		return "", errors.New(warn)
	}
	if err := checkTarget(root, target); err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	if err := os.Chmod(root, 0700); err != nil {
		return "", err
	}
	dir := filepath.Join(root, "links")
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	if _, err := linksDir(root); err != nil {
		return "", err
	}
	start, ok := procdetect.ProcStartTime(os.Getpid())
	if !ok {
		return "", errors.New("cannot identify the session process")
	}
	token := fmt.Sprintf("%d-%s-%x", os.Getpid(), start, randBytes())
	path := filepath.Join(dir, token)
	if err := os.Symlink(target, path); err != nil {
		return "", err
	}
	if _, err := ResolveSessionLink(root, path); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func randBytes() []byte {
	var b [16]byte
	rand.Read(b[:])
	return b[:]
}

func savedLink(root, id string, rec defaultSessionModel) (SessionLink, bool, error) {
	if rec.bad != nil {
		return SessionLink{}, false, rec.bad.err
	}
	if rec.Link == nil {
		return SessionLink{}, false, nil
	}
	link := *rec.Link
	link.ID, link.Family, link.Binding = id, rec.Family, rec.Binding
	pid, start, ok := linkOwner(link.Token)
	scope, err := SessionTargetScope(root, link.Target)
	if !ok || link.PID != pid || link.ProcStart != start || err != nil || scope != rec.Store {
		return SessionLink{}, false, errors.New("invalid saved session link binding")
	}
	return link, true, nil
}

func LookupSessionLink(root, id string) (SessionLink, bool, error) {
	records, err := loadDefaultSessionModels(root)
	if err != nil {
		return SessionLink{}, false, err
	}
	return savedLink(root, id, records[id])
}

func LinkedSessions(root string) ([]SessionLink, error) {
	records, err := loadDefaultSessionModels(root)
	if err != nil {
		return nil, err
	}
	var links []SessionLink
	for id, rec := range records {
		if rec.bad != nil {
			continue
		}
		link, ok, err := savedLink(root, id, rec)
		if err != nil {
			return nil, err
		}
		if ok && procdetect.RecordAlive(link.PID, link.ProcStart, "") {
			links = append(links, link)
		}
	}
	return links, nil
}

func withLinkRecords(root string, deadline time.Time, fn func(map[string]defaultSessionModel, *filelock.FileLock) error) error {
	if _, err := linksDir(root); err != nil {
		return err
	}
	return withSessionRecords(root, deadline, fn)
}

// withSessionRecords runs fn under the store lock and the session-record lock
// with the records and the store lock it holds, which fn may lend.
func withSessionRecords(root string, deadline time.Time, fn func(map[string]defaultSessionModel, *filelock.FileLock) error) error {
	withLock := func(name string, body func(*filelock.FileLock) error) error {
		timeout := filelock.DefaultTimeout
		if !deadline.IsZero() {
			timeout = time.Until(deadline)
			if timeout <= 0 {
				return cerr.Lock("Timed out waiting for %s", name)
			}
		}
		lock := filelock.New(filepath.Join(root, name), timeout)
		return lock.With(func() error { return body(lock) })
	}
	return withLock(".lock", func(storeLock *filelock.FileLock) error {
		return withLock(".default_models.lock", func(*filelock.FileLock) error {
			// flock can succeed on its final poll, just past the acquisition deadline.
			if !deadline.IsZero() && !time.Now().Before(deadline) {
				return cerr.Lock("Timed out waiting for the session store locks")
			}
			records, err := loadDefaultSessionModels(root)
			if err != nil {
				return err
			}
			return fn(records, storeLock)
		})
	})
}

// BindSessionLink binds the link at path to session id with the family of
// model, else the session's recorded family, and returns the family bound.
func BindSessionLink(root, id, path, model, scope string, now time.Time) (string, error) {
	return BindStartedSession(root, id, path, model, scope, SessionBindOptions{}, now)
}

// SessionBindOptions is what a start hands its session's binding beside the
// model.
type SessionBindOptions struct {
	// Fallback is the family the start read from a settings default: it binds
	// only where neither the model nor the session's record names one.
	Fallback string
	// ReturnMythos: a Mythos session then moves to the Mythos login whose
	// digest it is ("" for none) while that has room, as a resume returns to
	// its recorded login.
	ReturnMythos string
	// Answer is the owner's answer to the start's allocation question, an
	// approved claim: the link's first binding takes it as its session's
	// question, and no later session in the process gets it.
	Answer string
	// Deadline bounds the wait for the session records' locks (zero for the
	// default wait).
	Deadline time.Time
	// FableAdmission is the recovered Fable login (its digest) the start
	// prepared and registered this launch for, "" for none.
	FableAdmission string
}

// BindStartedSession binds as BindSessionLink does, with what the start
// handed on, and returns the family bound: Claude Code's model, else the
// start's explicit override (both in model), else the session's recorded
// family, else opt.Fallback.
func BindStartedSession(root, id, path, model, scope string, opt SessionBindOptions, now time.Time) (string, error) {
	if id == "" || !IsSessionLink(root, path) {
		return "", errors.New("missing session id or invalid session link")
	}
	var family string
	err := withLinkRecords(root, opt.Deadline, func(records map[string]defaultSessionModel, _ *filelock.FileLock) error {
		previous, bound, err := bindSessionLink(root, id, path, sessionBind{model: model, fallback: opt.Fallback, scope: scope, returnMythos: opt.ReturnMythos, answer: opt.Answer, admission: opt.FableAdmission}, now, records)
		if err != nil {
			return err
		}
		if err := saveSessionModels(root, records); err != nil {
			return err
		}
		family = bound
		previous.log(root, id)
		return nil
	})
	return family, err
}

// sessionBind is what a binding is asked to bind: the reported or explicit
// model, the settings default fallback, the scope the process observed, the
// Mythos login a resume returns to, the start's allocation answer and the
// recovered Fable login the launch is admitted to.
type sessionBind struct {
	model, fallback, scope, returnMythos, answer, admission string
}

// bindSessionLink updates one locked snapshot and returns transfers to log
// after it is saved, and the family bound.
func bindSessionLink(root, id, path string, in sessionBind, now time.Time, records map[string]defaultSessionModel) (*linkTakeover, string, error) {
	scope := in.scope
	target, err := ResolveSessionLink(root, path)
	if err != nil {
		return nil, "", err
	}
	targetStore, _ := SessionTargetScope(root, target)
	launchBinding := ""
	if targetStore == "fable" && strings.HasPrefix(scope, "fable/") {
		launchBinding, scope = scope, "fable"
	}
	if targetStore != scope {
		return nil, "", errors.New("session store changed before binding")
	}
	token := filepath.Base(path)
	pid, start, _ := linkOwner(token)
	if actual, alive := procdetect.ProcStartTime(pid); !alive || actual != start {
		return nil, "", errors.New("session process ended")
	}
	rec := records[id]
	marker := records[displacedKey(id, pid)]
	if marker.bad != nil {
		return nil, "", marker.bad.err
	}
	if marker.Binding == token {
		return nil, "", errDisplaced
	}
	var previous linkTakeover
	for other, rec := range records {
		displaced := strings.HasPrefix(other, displacedPrefix) && rec.Binding == token
		if other == id || !displaced && !recordNamesToken(rec, token) {
			continue
		}
		// A nested client inherits its parent's link but runs in another process.
		if rec.bad != nil || !registryRuns(id, path) {
			return nil, "", errors.New("link is already bound to another session")
		}
		if displaced {
			delete(records, other)
		} else {
			previous.sessions = append(previous.sessions, other)
		}
	}
	var replaced error
	if rec.bad != nil {
		// One damaged record refuses no resume: a running process that holds
		// the link it names keeps it, else the binding replaces it.
		if held, pid, start := damagedRecordLink(rec); held != "" && held != token && procdetect.RecordAlive(pid, start, "") {
			return nil, "", errors.New("session already has a live link")
		}
		replaced, rec = rec.bad.err, defaultSessionModel{}
	}
	old, ok, err := savedLink(root, id, rec)
	if err != nil {
		return nil, "", err
	}
	if ok && old.Token != token && procdetect.RecordAlive(old.PID, old.ProcStart, "") {
		if old.PID == pid || !registryRuns(id, path) {
			return nil, "", errors.New("session already has a live link")
		}
		records[displacedKey(id, old.PID)] = displacedRecord(rec)
		previous.pid = old.PID
	}
	// The record is read once, before it is replaced: also a record without a
	// link names the session's family and the login it is bound to.
	family, wanted := ClaudeFamily(in.model), old.Wanted
	if family == "" {
		family = rec.Family
	}
	if family == "" {
		family = ClaudeFamily(in.fallback)
	}
	if ok && old.Token == token {
		return nil, family, nil
	}
	// A link that moves to another session in its process keeps its placement.
	placed := false
	for _, other := range previous.sessions {
		if l := records[other].Link; l != nil && l.Placed {
			placed = true
		}
		records[other] = withoutLink(records[other])
	}
	if family != rec.Family && wanted != "" && SessionLoginForFamily(rec.Family) == wanted && SessionLoginForFamily(family) != wanted {
		wanted = ""
	}
	link := SessionLink{Token: token, PID: pid, ProcStart: start, Target: target, Wanted: wanted, Family: family, ObservePending: true,
		LastMoveDeferral: old.LastMoveDeferral, Placed: placed}
	// What the start handed on holds for the link's first session only: a
	// session that takes the link over in the process gets neither the
	// answer nor the recovered Fable login, and keeps only its own record's.
	first := len(previous.sessions) == 0
	binding := ""
	if first || launchBinding == rec.Binding {
		binding = launchBinding
	}
	if first {
		link.Question = in.answer
		if targetStore != "fable" && validDigest(in.admission) {
			link.FableAdmission = in.admission
		}
	}
	if wantsMythos := wanted == "mythos" || wanted == "" && family == "mythos"; wantsMythos {
		digest := old.ResumeMythos
		if validDigest(in.returnMythos) {
			digest = in.returnMythos
		} else if recorded, dedicated := strings.CutPrefix(rec.binding(), "mythos/"); digest == "" && dedicated {
			digest = recorded
		}
		// Also the login the session came up on: its record keeps it there
		// over a fresh ranking.
		link.ResumeMythos = digest
	}
	// A wait on the launch login keeps the recorded recovered Fable login,
	// which a resume of another model drops.
	if binding == "" && targetStore != "fable" && strings.HasPrefix(rec.Binding, "fable/") && (family == "fable" || family == "") {
		binding = rec.Binding
	}
	records[id] = defaultSessionModel{Family: link.Family, Store: targetStore, Binding: binding, Link: &link,
		SeenAt: float64(now.UnixNano()) / 1e9}
	expireSessionModels(records, now)
	previous.replaced = replaced
	return &previous, link.Family, nil
}

// damagedRecordLink is the link token a damaged record still names and its
// process, "" when it names none.
func damagedRecordLink(rec defaultSessionModel) (string, int, string) {
	var saved struct {
		Link struct{ Token string }
	}
	if rec.bad == nil || json.Unmarshal(rec.bad.raw, &saved) != nil {
		return "", 0, ""
	}
	pid, start, ok := linkOwner(saved.Link.Token)
	if !ok {
		return "", 0, ""
	}
	return saved.Link.Token, pid, start
}

// validDigest: digest names a Mythos login folder.
func validDigest(digest string) bool {
	_, err := hex.DecodeString(digest)
	return len(digest) == 64 && err == nil
}

// registryRuns: the native session registry shows the process that owns the
// link at path running session id.
func registryRuns(id, path string) bool {
	pid, start, _ := linkOwner(filepath.Base(path))
	sessions, err := procdetect.LocalSessions(procdetect.GetClaudeDir())
	if err != nil {
		return false
	}
	for i := range sessions {
		if s := &sessions[i]; s.PID == pid && s.ProcStart == start && s.SessionID == id && registryCoversLink(s, path) {
			return true
		}
	}
	return false
}

// withoutLink is rec once its session gave up its link, as an ended session's
// record: a resume that had not reached its recorded Mythos login keeps it,
// and a launch login it was not placed on is no login it is bound to.
func withoutLink(rec defaultSessionModel) defaultSessionModel {
	if rec.Link != nil {
		if rec.Link.ResumeMythos != "" && rec.binding() == "" {
			rec.Binding = "mythos/" + rec.Link.ResumeMythos
		}
		if strings.HasPrefix(rec.Store, "mythos/") && !rec.Link.Placed {
			rec.Store = ""
		}
	}
	rec.Link = nil
	return rec
}

type linkTakeover struct {
	sessions []string
	pid      int
	// replaced: the session's damaged record that the binding replaced.
	replaced error
}

func (t *linkTakeover) log(root, id string) {
	if t == nil {
		return
	}
	short := id[:min(8, len(id))]
	if t.replaced != nil {
		logging.New(root, false).Infof("Session %s replaced its damaged record and is placed as a new session: %v", short, t.replaced)
	}
	if t.pid != 0 {
		logging.New(root, false).Infof("Session %s resumed in another process; PID %d keeps its login", short, t.pid)
	}
	for _, other := range t.sessions {
		logging.New(root, false).Infof("Session %s took over the link of session %s", short, other[:min(8, len(other))])
	}
}

// A damaged sibling still owns a token that is recognizable in its saved link.
func recordNamesToken(rec defaultSessionModel, token string) bool {
	if rec.bad == nil {
		return rec.Link != nil && rec.Link.Token == token
	}
	var saved struct {
		Link struct{ Token string }
	}
	return json.Unmarshal(rec.bad.raw, &saved) == nil && saved.Link.Token == token
}

func SessionLoginForFamily(family string) string {
	if family == "mythos" || family == "fable" {
		return family
	}
	return "default"
}

func withSessionRefreshLock(source string, timeout time.Duration, fn func() error) error {
	lock, err := cclock.AcquireOAuthRefresh(source, timeout)
	if err != nil {
		return err
	}
	defer lock.Release()
	return fn()
}

func committedLinkRecord(root string, rec defaultSessionModel) (defaultSessionModel, error) {
	old := rec.Before
	rec.Before = nil
	if old.Link == nil || rec.Link == nil || old.Link.Token != rec.Link.Token || old.Before != nil {
		return rec, errors.New("invalid pending session move")
	}
	path := filepath.Join(root, "links", rec.Link.Token)
	if !IsSessionLink(root, path) {
		return rec, errors.New("invalid pending session link")
	}
	actual, err := os.Readlink(path)
	switch {
	case os.IsNotExist(err):
		// With no commit point the last confirmed identity is the only one safe to resume.
		return withoutLink(*old), nil
	case err != nil:
		return rec, err
	case actual == rec.Link.Target:
		return rec, nil
	case actual == old.Link.Target:
		return *old, nil
	default:
		return rec, errors.New("pending session move points at an unexpected folder")
	}
}

func currentSessionLink(root, id, path string, records map[string]defaultSessionModel) (SessionLink, error) {
	if id == "" && IsSessionLink(root, path) {
		for candidate, rec := range records {
			if rec.Link != nil && rec.Link.Token == filepath.Base(path) {
				id = candidate
				break
			}
		}
	}
	link, ok, err := savedLink(root, id, records[id])
	if err != nil {
		return SessionLink{}, err
	}
	if pid, _, valid := linkOwner(filepath.Base(path)); valid && records[displacedKey(id, pid)].Binding == filepath.Base(path) {
		return SessionLink{}, errDisplaced
	}
	if !ok {
		return SessionLink{}, errNoSessionBinding
	}
	bound := filepath.Join(root, "links", link.Token)
	if path != "" && path != bound {
		// Recovery rechecks the native owner and records any displaced copy under the same locks.
		pid, _, _ := linkOwner(filepath.Base(path))
		if !procdetect.RecordAlive(link.PID, link.ProcStart, "") || link.PID != pid && IsSessionLink(root, path) && registryRuns(id, path) {
			return SessionLink{}, errNoSessionBinding
		}
		return SessionLink{}, cerr.Validation("session does not own this link")
	}
	target, err := ResolveSessionLink(root, bound)
	if err != nil {
		return SessionLink{}, err
	}
	if target != link.Target || !procdetect.RecordAlive(link.PID, link.ProcStart, "") {
		return SessionLink{}, cerr.Validation("session link binding is no longer current")
	}
	return link, nil
}

// UseSessionLink retries client contention. Each attempt reads the binding and
// recomputes the proposed move. The decision must have no external side effects.
func UseSessionLink(root, id, path string, now time.Time, decide func(*SessionLink) error, recovery ...SessionLinkRecovery) error {
	return (sessionMoveLog{}).apply(root, id, path, now, true, withoutView(decide), recovery...)
}

// UpdateSessionLink defers automatic moves when the client's refresh lock is busy.
func UpdateSessionLink(root, id, path string, now time.Time, decide func(*SessionLink) error, recovery ...SessionLinkRecovery) error {
	return (sessionMoveLog{}).update(root, id, path, now, time.Time{}, nil, withoutView(decide), recovery...)
}

func withoutView(decide func(*SessionLink) error) func(*store.Store, *SessionLink) error {
	return func(_ *store.Store, rec *SessionLink) error { return decide(rec) }
}

// MoveSessionLink records placement outcomes under the same locks as the link
// transaction. Explicit use retries client contention; automatic moves try once.
// decide reads through the view it is handed: view under the store lock the
// guard holds, which it takes instead of asking for the file again.
func MoveSessionLink(view *store.Store, actor, id, path string, wait bool, decide func(*store.Store, *SessionLink) error, recovery ...SessionLinkRecovery) error {
	return (sessionMoveLog{view, actor}).apply(view.BackupDir(), id, path, view.Clk.Now(), wait, decide, recovery...)
}

func (log sessionMoveLog) apply(root, id, path string, now time.Time, wait bool, decide func(*store.Store, *SessionLink) error, recovery ...SessionLinkRecovery) error {
	if !wait {
		return log.update(root, id, path, now, time.Time{}, nil, decide, recovery...)
	}
	var source SessionLink
	return cclock.RetryOAuthRefresh(func(deadline time.Time) error {
		return log.update(root, id, path, now, deadline, &source, decide, recovery...)
	})
}

func (log sessionMoveLog) update(root, id, path string, now, deadline time.Time, original *SessionLink, decide func(*store.Store, *SessionLink) error, recovery ...SessionLinkRecovery) error {
	return withLinkRecords(root, deadline, func(records map[string]defaultSessionModel, storeLock *filelock.FileLock) error {
		return storeLock.Lend(func(lent *filelock.FileLock) error {
			if log.view != nil {
				log.view = log.view.UnderLock(lent)
			}
			return log.commit(root, id, path, now, deadline, original, records, decide, recovery)
		})
	})
}

func (log sessionMoveLog) commit(root, id, path string, now, deadline time.Time, original *SessionLink, records map[string]defaultSessionModel, decide func(*store.Store, *SessionLink) error, recovery []SessionLinkRecovery) (result error) {
	if original != nil && original.Token != "" {
		// A legacy writer can strip this binding between attempts. Give
		// repair the verified ID and link, and check its source before it writes.
		id, path = original.ID, filepath.Join(root, "links", original.Token)
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		if target != original.Target {
			refusal := cerr.Validation("the session binding changed while waiting for the refresh lock. Retry the move.")
			// Only the current authenticated binding may retain this refusal.
			if log.view != nil {
				if current, err := currentSessionLink(root, id, path, records); err == nil {
					return log.outcome(root, records, records[id], current, current, refusal)
				}
			}
			return refusal
		}
	}
	link, err := sessionLinkForUpdate(root, id, path, records, now, recovery)
	if err != nil {
		return err
	}
	if original != nil && original.Token == "" {
		*original = link
	}
	id = link.ID
	old := records[id]
	before := link
	if log.view != nil {
		// The client guard is released before this runs. Both tycswap
		// locks still protect the account identities and the last refusal.
		defer func() {
			result = log.outcome(root, records, old, before, link, result)
		}()
	}
	if err := decide(log.view, &link); err != nil {
		return err
	}
	if link.Target != before.Target {
		link.MythosFallback = false
	}
	scope, scopeErr := SessionTargetScope(root, link.Target)
	// A Mythos session on the default login keeps counting as Mythos demand
	// there until it leaves it, changes family or is moved by hand.
	if link.Family != "mythos" || scopeErr != nil || scope != "" || link.Wanted != before.Wanted {
		link.SharedMythos = false
	}
	if link == before {
		return nil
	}
	if link.ID != before.ID || link.Token != before.Token || link.PID != before.PID || link.ProcStart != before.ProcStart {
		return errors.New("cannot change the session process binding")
	}
	if scopeErr != nil {
		return scopeErr
	}
	next := defaultSessionModel{Link: &link, Family: link.Family, Store: scope, SeenAt: float64(now.UnixNano()) / 1e9}
	if strings.HasPrefix(old.Binding, "fable/") && scope != "fable" && link.Family == "fable" {
		// The recorded recovered Fable login stays the session's resume
		// identity while it runs outside the store.
		next.Binding = old.Binding
	}
	// A launch admitted to the recovered Fable login whose session is placed
	// elsewhere, or a process that leaves the store, reads that login no
	// more: its registration goes, every other reader's stays.
	beforeScope, _ := SessionTargetScope(root, before.Target)
	release := scope != "fable" && (before.FableAdmission != "" && link.FableAdmission == "" || beforeScope == "fable")
	releaseReader := func() {
		if release && log.view != nil {
			f := log.view.ForFable()
			_ = f.WithFableLocks(func() error { return f.ReleaseFableReader(link.PID, before.FableAdmission) })
		}
	}
	if link.Target == before.Target {
		next.Binding = old.Binding
		records[id] = next
		if err := saveSessionModels(root, records); err != nil {
			return err
		}
		releaseReader()
		// The first placement on the login it came up on makes that login the
		// Mythos login in use when none is.
		if link.Placed && !before.Placed && strings.HasPrefix(scope, "mythos/") && link.wantsMythos(link.Family) {
			return store.SeedMythosSelection(root, link.Target)
		}
		return nil
	}
	link.LastMoveDeferral = ""
	if err := checkTarget(root, link.Target); err != nil {
		return err
	}
	if !deadline.IsZero() && !time.Now().Before(deadline) {
		return errors.New("timed out preparing the session move")
	}
	return withSessionRefreshLock(before.Target, 0, func() error {
		bound := filepath.Join(root, "links", link.Token)
		tmp := filepath.Join(root, "links", "."+link.Token)
		// An interrupted mover may have left its staging link before rename.
		if err := removeStagedLink(tmp); err != nil {
			return err
		}
		if err := os.Symlink(link.Target, tmp); err != nil {
			return err
		}
		defer os.Remove(tmp)
		finish := func() error {
			// The symlink is the commit point. Readers recover either complete record after a crash.
			next.Before = &old
			records[id] = next
			if err := saveSessionModels(root, records); err != nil {
				return err
			}
			if strings.HasPrefix(scope, "mythos/") {
				if err := store.SeedMythosSelection(root, link.Target); err != nil {
					return err
				}
			}
			if err := os.Rename(tmp, bound); err != nil {
				return err
			}
			atomicfile.SyncDir(filepath.Dir(bound))
			next.Before = nil
			records[id] = next
			// If compaction fails, the durable pending record already describes the committed move.
			_ = saveSessionModels(root, records)
			return nil
		}
		if scope == "fable" && link.FableAdmission != "" {
			return admitLaunch(log.view, root, &link, &next, finish)
		}
		if scope == "fable" {
			if err := releaseRecoveredFableForMove(log.view, root); err != nil {
				return err
			}
		}
		if err := finish(); err != nil {
			return err
		}
		releaseReader()
		return nil
	})
}

// admitLaunch enters the first session of a launch admitted to the recovered
// Fable login into the store, under the Fable locks the lent store lock
// allows: the store is still unparked, the launch's process still runs and
// is registered as a reader of that login, and the store's live login is
// still its account's. The session's record then names the recovered login
// and the admission is used up.
func admitLaunch(view *store.Store, root string, link *SessionLink, next *defaultSessionModel, finish func() error) error {
	reserved := cerr.Validation("the Fable login is reserved for a parked or recovered native session")
	if view == nil {
		return reserved
	}
	f := view.ForFable()
	return f.WithFableLocks(func() error {
		parked, err := store.FableAllocationParked(root)
		if err != nil {
			return err
		}
		readers, err := store.ReadFableReaders(root)
		if err != nil {
			return err
		}
		if parked || readers.Identity != link.FableAdmission || !slices.Contains(readers.PIDs, link.PID) || !procdetect.RecordAlive(link.PID, link.ProcStart, "") || !liveFableLoginIs(view, readers.Identity) {
			return reserved
		}
		next.Binding = "fable/" + readers.Identity
		link.FableAdmission = ""
		return finish()
	})
}

// liveFableLoginIs: the Fable store's live login, verified from its
// credential, is the account whose identity digest is identity.
func liveFableLoginIs(view *store.Store, identity string) bool {
	live := view.FableStore().Live
	if live.Slot == "" || live.Source == store.SourceConfig || live.Source == store.SourceLastInstall {
		return false
	}
	data, err := view.SequenceForUpdate()
	if err != nil {
		return false
	}
	_, email, org, err := view.ResolveAccountFrom(data, live.Slot)
	return err == nil && store.AccountIdentityDigest(email, org) == identity
}

func releaseRecoveredFableForMove(view *store.Store, root string) error {
	readers, err := store.ReadFableReaders(root)
	if err != nil || readers.Identity == "" {
		return err
	}
	if view == nil {
		return cerr.Validation("the Fable login is reserved for a parked or recovered native session")
	}
	f := view.ForFable()
	return f.WithFableLocks(func() error {
		parked, err := store.FableAllocationParked(root)
		if err != nil {
			return err
		}
		if parked {
			return cerr.Validation("the Fable login is reserved for a parked or recovered native session")
		}
		return f.ReleaseIdleFableReaders()
	})
}

func removeStagedLink(path string) error {
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return errors.New("unexpected file at staged session link")
	}
	return os.Remove(path)
}

func PruneSessionLinks(root string) error {
	if _, err := linksDir(root); os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Join(root, defaultModelsFile)); os.IsNotExist(err) {
			return nil
		}
	} else if err != nil {
		return err
	}
	return withSessionRecords(root, time.Time{}, func(records map[string]defaultSessionModel, _ *filelock.FileLock) error {
		var entries []os.DirEntry
		dir, err := linksDir(root)
		if err == nil {
			entries, err = os.ReadDir(dir)
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		var ended []string
		for _, entry := range entries {
			if entry.Type().IsRegular() && strings.HasPrefix(entry.Name(), ".") && strings.HasSuffix(entry.Name(), ".ask") {
				token := strings.TrimSuffix(entry.Name()[1:], ".ask")
				pid, start, valid := linkOwner(token)
				if valid && !procdetect.RecordAlive(pid, start, "") {
					ended = append(ended, filepath.Join(dir, entry.Name()))
				}
				continue
			}
			if entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			token, staged := strings.CutPrefix(entry.Name(), ".")
			pid, start, owned := linkOwner(token)
			if owned && (staged || !procdetect.RecordAlive(pid, start, "")) {
				ended = append(ended, filepath.Join(dir, entry.Name()))
			}
		}
		dirty := expireSessionModels(records, time.Now())
		for _, rec := range records {
			if rec.recovered {
				dirty = true
				break
			}
		}
		if len(ended) == 0 && !dirty {
			return nil
		}
		// Save recovered bindings before deleting the links that resolved a pending move.
		if len(records) > 0 || dirty {
			if err := saveSessionModels(root, records); err != nil {
				return err
			}
		}
		for _, path := range ended {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		return nil
	})
}
