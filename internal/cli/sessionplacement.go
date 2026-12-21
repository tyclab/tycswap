//go:build linux

package cli

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/procdetect"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
	"github.com/tyclab/tycswap/internal/usage"
)

func useCommand(prog string, args []string, streams ioStreams) int {
	const syntax = "use <mythos|fable|default> [--session ID]"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(streams.out, "usage:", prog, syntax)
		return 0
	}
	if len(args) != 1 && len(args) != 3 || !slices.Contains([]string{"mythos", "fable", "default"}, args[0]) {
		return subError(prog+" use", streams.err, "expected "+syntax)
	}
	id, path := "", sessionLinkPath
	if len(args) == 3 {
		if args[1] != "--session" || !sessionUUID.MatchString(args[2]) {
			return subError(prog+" use", streams.err, "expected --session followed by a session ID")
		}
		id, path = args[2], ""
	}
	if path == "" && id == "" {
		errorTo(streams.err, "Run tycswap use inside a linked Linux or WSL session, or pass --session ID.")
		return 1
	}
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	var result sessionMoveResult
	if err == nil {
		result, err = placeSession(sw, id, path, "", args[0], false, true, "use")
	}
	if err != nil {
		errorTo(streams.err, err.Error())
		return 1
	}
	if result.line != "" {
		fmt.Fprintln(streams.out, result.line)
	}
	return 0
}

func modelHint(wanted string) string {
	switch wanted {
	case "mythos":
		return "Mythos login ready: /model claude-mythos-5-2"
	case "fable":
		return "Fable login ready: /model fable"
	}
	return ""
}

type sessionMoveResult struct {
	line     string
	news     bool
	question *sessionQuestion
	// spent: the session moved onto a login at its limit.
	spent bool
	// diagnosis: why a resumed session is placed as a new one, for the
	// hook's log line only.
	diagnosis string
	// recovered: the move carried out an approval that had waited for the
	// client's token refresh.
	recovered bool
	// idleOpus: the hook's Opus session would ask for a default login that
	// is idle and can move; nothing was changed or asked.
	idleOpus bool
}

// pendingApproval ends an approved allocation claim whose move waits for the
// client's token refresh; the next observation carries it out.
const pendingApproval = "/pending"

// approvedClaim: question approves the placement whose fingerprint prefix
// begins it, its move carried out or still pending.
func approvedClaim(question, prefix string) bool {
	return strings.HasPrefix(question, prefix) && (strings.HasSuffix(question, "/approved") || strings.HasSuffix(question, "/approved"+pendingApproval))
}

// placementFingerprint names one allocation decision: the session's link and
// launch login, its model, and the destination's login, account and
// allocation.
func placementFingerprint(token, source, model string, target mythosPlacement, identity string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{token, source, model, target.dir, target.number, identity, target.name, target.allocation}, "\x00"))))
}

type sessionQuestion struct {
	id, path, model, placementModel, claim, text, actor string
}

// placeSession places a linked session. wait: a move retries while the client
// refreshes the source login's token, as an explicit use does and the
// SessionStart hook, which the session's first request follows;
// otherwise it is tried once and deferred.
func placeSession(sw *core.Switcher, id, path, reportedModel, requested string, observe, wait bool, actor string) (sessionMoveResult, error) {
	result, err := evaluateSessionPlacement(sw, id, path, reportedModel, requested, observe, wait, "", actor)
	if err == nil && result.question != nil {
		// The question runs detached: the caller does not wait for its answer.
		err = startSessionAsker(*result.question)
	}
	if err == nil && result.recovered && result.spent && actor != "hook" {
		// The approved move joined a login at its limit; the hook runs its own run.
		startedTick("")
	}
	return result, err
}

func evaluateSessionPlacement(sw *core.Switcher, id, path, reportedModel, requested string, observe, wait bool, expected, actor string) (sessionMoveResult, error) {
	return placeWithAnswer(sw, id, path, reportedModel, requested, observe, wait, time.Time{}, expected, "", actor, false)
}

// placeWithAnswer is evaluateSessionPlacement; with answer ("/approved",
// "/declined" or "/unanswered") it records the answer to the open question
// expected and, approved, makes the move it revalidates, in one transaction.
// idleOpus: the hook's first placement may propose the idle Opus move
// instead of asking (sessionMoveResult.idleOpus).
// until ends a waiting move (zero for the client's own bound).
func placeWithAnswer(sw *core.Switcher, id, path, reportedModel, requested string, observe, wait bool, until time.Time, expected, answer, actor string, idleOpus bool) (sessionMoveResult, error) {
	var result sessionMoveResult
	family := reporting.ClaudeFamily(reportedModel)
	// A session of no known model is placed by its hook alone; a status line
	// without a model leaves it as it is.
	if requested == "" && (strings.TrimSpace(reportedModel) == "" && actor != "hook" || !sessionUUID.MatchString(id)) {
		return result, nil
	}
	var repair []reporting.SessionLinkRecovery
	if expected == "" {
		source := reporting.SessionLinkRecovery{ObservedFamily: family}
		if path != "" && path == sessionLinkPath {
			source.LaunchFamily, source.ReturnMythos = os.Getenv(startFamilyEnv), startReturn()
			source.LaunchDefault, source.Answer = startFamilyIsDefault(), startAnswer()
			if digest := os.Getenv(recoveredFableEnv); validMythosDigest(digest) {
				source.FableBinding = "fable/" + digest
			}
		}
		repair = append(repair, source)
	}
	move := func(decide func(*store.Store, *reporting.SessionLink) error) error {
		if wait {
			return reporting.MoveSessionLinkUntil(sw.Store, actor, id, path, until, decide, repair...)
		}
		return reporting.MoveSessionLink(sw.Store, actor, id, path, false, decide, repair...)
	}
	err := move(func(locked *store.Store, rec *reporting.SessionLink) error {
		// A waiting move can retry after a client refresh. Each attempt produces its own result.
		result = sessionMoveResult{}
		unchanged := *rec
		place := placementFor(locked, false)
		if path != "" && path == sessionLinkPath {
			place.named = startReturn()
		}
		view := place.view
		if expected != "" && (rec.Question != expected || rec.Family != family) {
			return errors.New("the session changed while awaiting the placement answer")
		}
		oldFamily, oldTarget := rec.Family, rec.Target
		defer func() {
			rec.ObservePending = rec.ObservePending || rec.Family != oldFamily || rec.Target != oldTarget
			if observe {
				result.news, rec.ObservePending = rec.ObservePending, false
			}
		}()
		explicit := requested != ""
		wanted, model := requested, requested
		if explicit {
			model = explicitSessionModel(wanted, oldFamily)
		}
		if !explicit {
			rec.Family = family
			wanted, model = reporting.SessionLoginForFamily(family), family
			if rec.Wanted != "" && rec.Wanted != wanted {
				if reporting.SessionLoginForFamily(oldFamily) == rec.Wanted && oldFamily != "" {
					rec.Wanted = ""
				} else {
					wanted, model = rec.Wanted, rec.Wanted
				}
			}
		}
		if explicit || wanted != mythosFamily {
			rec.ResumeMythos = ""
		}
		// The login a session came up on is no placement: its first placement
		// takes it off also for a login at its limit.
		place.leaving = !explicit && (actor == "hook" || !rec.Placed) && wanted != mythosFamily && isMythosDirectory(view.BackupDir(), rec.Target)
		target, identity, err := sessionDestination(place, rec, wanted, model, explicit)
		// A session that stays on the own login it came up on, for its
		// destination cannot serve, answers that login's allocation.
		stayed := ""
		if err != nil && !errors.Is(err, errFableReserved) && !explicit && model != "" && isMythosDirectory(view.BackupDir(), rec.Target) {
			if stay, ok := ownLoginPlacement(view, rec.Target, model); ok && stay.allocation != "" {
				stayed, target, identity, err = err.Error(), stay, stay.dir, nil
			}
		}
		if err != nil {
			if explicit || expected != "" {
				return err
			}
			// An open or answered question stays: a status line that finds
			// the destination at its limit does not withdraw it.
			result.line = err.Error()
			rec.LastMoveDeferral = result.line
			return nil
		}
		if target.dir == "" {
			target.dir = rec.Target
		}
		approved := false
		// Also a login the session stays on asks where its allocation leaves
		// the model out.
		if !explicit && target.allocation != "" {
			prefix := placementFingerprint(rec.Token, rec.Target, model, target, identity) + "/"
			if expected != "" && !strings.HasPrefix(expected, prefix) {
				return errors.New("the account or allocation changed while awaiting the placement answer")
			}
			switch {
			case expected != "" && answer == "/approved":
				rec.Question, approved = expected+answer, true
			case expected != "" && answer != "":
				rec.Question = expected + answer
				result.line = allocationDeferral(rec.Question, model)
				rec.LastMoveDeferral = result.line
				return nil
			default:
				approved = approvedClaim(rec.Question, prefix)
			}
			if !approved && idleOpus && actor == "hook" && expected == "" && idleOpusDestination(view, path, model, target) {
				// The move of the idle default login runs outside these locks;
				// this proposal changes and asks nothing.
				*rec = unchanged
				result.idleOpus = true
				return nil
			}
			if !approved {
				result.line = "Waiting for the allocation decision for this " + model + " session."
				if !strings.HasPrefix(rec.Question, prefix) {
					rec.Question = prefix + rand.Text()
				}
				if reason := allocationDeferral(rec.Question, model); reason != "" {
					result.line = reason
				} else {
					text := fmt.Sprintf("Use %s’s shared quota for this %s session? It is allocated to %s.", termsafe.Strip(target.name), model, target.allocation)
					if stayed != "" {
						text = fmt.Sprintf("Use %s’s own login for this %s session while %s? It is allocated to %s.", termsafe.Strip(target.name), model, stayed, target.allocation)
					}
					result.question = &sessionQuestion{
						id: rec.ID, path: filepath.Join(view.BackupDir(), "links", rec.Token), model: reportedModel, placementModel: model, claim: rec.Question, actor: actor,
						text: text,
					}
				}
				rec.LastMoveDeferral = result.line
				return nil
			}
		} else if expected != "" {
			// The destination now permits the model: the question is stale
			// and the move needs no answer.
			rec.Question = ""
		}
		if stayed != "" {
			// The approved wait on the own login holds for it; the session is
			// not placed yet.
			result.line, rec.LastMoveDeferral = stayed, stayed
			return nil
		}
		claim := strings.TrimSuffix(rec.Question, pendingApproval)
		result.recovered = approved && claim != rec.Question
		rec.Target, rec.Question, rec.ResumeMythos = target.dir, "", ""
		if approved && rec.Target == oldTarget {
			// The approval of the login the session stays on holds for it.
			rec.Question = claim
		}
		rec.Placed, rec.MythosFallback = true, target.fallback
		if rec.Target != paths.FableStoreDir(view.BackupDir()) {
			// Placed elsewhere, the launch leaves the recovered Fable login.
			rec.FableAdmission = ""
		}
		if target.shared {
			rec.SharedMythos = true
		}
		result.diagnosis = target.notice
		result.spent = target.spent && oldTarget != rec.Target
		if explicit {
			rec.Wanted = requested
		}
		if rec.Wanted != reporting.SessionLoginForFamily(rec.Family) {
			result.line = modelHint(rec.Wanted)
		}
		if explicit && oldTarget == rec.Target {
			label, _ := reporting.SessionLoginOwner(view, rec.Target)
			result.line = strings.TrimSpace("Session is already on the " + label + ". " + result.line)
		}
		return nil
	})
	return result, err
}

func allocationDeferral(claim, model string) string {
	switch {
	case strings.HasSuffix(claim, "/declined"):
		return "The allocation decision deferred this " + model + " session move."
	case strings.HasSuffix(claim, "/unanswered"):
		return "No allocation decision was received for this " + model + " session move."
	}
	return ""
}

// answerSessionQuestion records the answer to q and, approved, makes the move
// it revalidates in the same transaction. Where the client's token refresh
// outlasts the wait, the approval is kept pending for the next observation,
// with the hook's authority the session's unplaced launch login carries.
func answerSessionQuestion(sw *core.Switcher, q sessionQuestion, granted bool, answerErr error) error {
	answer := "/approved"
	if answerErr != nil {
		answer = "/unanswered"
	} else if !granted {
		answer = "/declined"
	}
	result, err := placeWithAnswer(sw, q.id, q.path, q.model, "", false, answer == "/approved", time.Time{}, q.claim, answer, q.actor, false)
	if answer == "/approved" && cerr.TypeName(err) == string(cerr.KindClaudeCodeLockTimeout) {
		return reporting.MoveSessionLink(sw.Store, q.actor, q.id, q.path, false, func(_ *store.Store, rec *reporting.SessionLink) error {
			if rec.Question != q.claim || rec.Family != reporting.ClaudeFamily(q.model) {
				return errors.New("the session changed while awaiting the placement answer")
			}
			rec.Question = q.claim + answer + pendingApproval
			rec.LastMoveDeferral = "The approved move of this " + q.placementModel + " session waits for the client's token refresh."
			return nil
		})
	}
	if err == nil && result.spent {
		// The session joined a login at its limit: one run of both stores.
		startedTick("")
	}
	return err
}

// startAnswer is the allocation answer the start handed its session's hook
// (startAnswerEnv): an approved claim, "" for none.
func startAnswer() string {
	claim := os.Getenv(startAnswerEnv)
	fingerprint, _, _ := strings.Cut(claim, "/")
	if _, err := hex.DecodeString(fingerprint); err != nil || len(fingerprint) != 64 || !strings.HasSuffix(claim, "/approved") {
		return ""
	}
	return claim
}

// startAnswerFor is the claim the start hands on with startAnswerEnv once the
// owner answered "Use" for the session of model that comes up on the session
// link at link: it holds only for that link, its launch login, the model and
// the destination's login, account and allocation. "" where the placement
// asks nothing.
func startAnswerFor(s *store.Store, link, model string) (string, error) {
	source, err := os.Readlink(link)
	if err != nil {
		return "", err
	}
	family := reporting.ClaudeFamily(model)
	wanted := reporting.SessionLoginForFamily(family)
	p := placementFor(s, false)
	p.leaving = wanted != mythosFamily && isMythosDirectory(p.view.BackupDir(), source)
	rec := reporting.SessionLink{Token: filepath.Base(link), Target: source, Family: family}
	target, identity, err := sessionDestination(p, &rec, wanted, family, false)
	if err != nil && !errors.Is(err, errFableReserved) && family != "" && isMythosDirectory(p.view.BackupDir(), source) {
		// The session stays on its own login: the answer is that login's.
		if stay, ok := ownLoginPlacement(p.view, source, family); ok && stay.allocation != "" {
			target, identity, err = stay, stay.dir, nil
		}
	}
	if err != nil || target.allocation == "" {
		return "", err
	}
	if target.dir == "" {
		target.dir = source
	}
	return placementFingerprint(rec.Token, source, family, target, identity) + "/start/approved", nil
}

func sessionDestination(p *placementInputs, rec *reporting.SessionLink, wanted, model string, explicit bool) (mythosPlacement, string, error) {
	view := p.view
	root, source := view.BackupDir(), rec.Target
	var target mythosPlacement
	if wanted == mythosFamily {
		set, err := loadStartSettings(root)
		if err != nil {
			return target, "", err
		}
		var recorded error
		if rec.ResumeMythos != "" {
			target, err = chooseMythosLogin(view, model, mythosLoginRequest{bound: rec.ResumeMythos}, set)
			if errors.Is(err, errNoMythosQuota) && !set.Enabled && rec.ResumeMythos == p.named {
				if named, ok := namedMythosLogin(view, model, p.named); ok {
					return named, named.dir, nil
				}
			}
			if !errors.Is(err, errNoMythosQuota) && !errors.Is(err, errRecordedLoginUnavailable) {
				return target, target.dir, err
			}
			// An exhausted or lost original login yields to the normal Mythos selection.
			recorded = err
		}
		ownLogin := isMythosDirectory(root, source) && !explicit
		// A placed session keeps its Mythos login while it has room; the login
		// a session came up on, or stayed on for want of room, is placed afresh.
		if ownLogin && rec.Placed && !rec.MythosFallback {
			target, err = mythosTickPlacement(view, source, set, false)
			return target, target.dir, err
		}
		target, err = p.mythosMove()
		if ownLogin && errors.Is(err, errNoMythosQuota) {
			if def, ok := mythosDefaultFallback(p); ok && !rec.Placed {
				return def, def.dir, nil
			}
			if stay, ok := readyMythosLogin(view, source, model); ok {
				stay.fallback = true
				return stay, source, nil
			}
		}
		if err == nil && recorded != nil {
			target.notice = "the recorded Mythos login is unavailable: " + recorded.Error()
		}
		return target, target.dir, err
	}
	target.dir = view.DefaultProfileDir()
	key := ""
	admitted := false
	if wanted == "fable" {
		parked, err := store.FableAllocationParked(root)
		if err != nil {
			return target, "", err
		}
		readers, err := store.ReadFableReaders(root)
		if err != nil {
			return target, "", err
		}
		onStore := source == paths.FableStoreDir(root)
		// The launch the start prepared the recovered login for, and
		// registered as its reader, admits its first session; any other
		// reader, also one that inherited that launch's environment, waits.
		admitted = !onStore && !parked && rec.FableAdmission != "" && rec.FableAdmission == readers.Identity &&
			slices.Contains(readers.PIDs, rec.PID) && procdetect.RecordAlive(rec.PID, rec.ProcStart, "")
		// On the store, only the session recorded on the recovered login
		// keeps it; one that took its process over in-process holds no claim.
		claimed := onStore && (readers.Identity == "" || rec.Binding == "fable/"+readers.Identity)
		if !admitted && !claimed {
			busy := parked || readers.InUse()
			if !busy && readers.Identity != "" {
				if busy, err = view.FableStoreBusy(); err != nil {
					return target, "", err
				}
			}
			// A session that took over a registered reader's process
			// in-process leaves the store; any other keeps its place.
			takenOver := readers.Identity != "" && slices.Contains(readers.PIDs, rec.PID) && procdetect.RecordAlive(rec.PID, rec.ProcStart, "")
			if busy && onStore && !explicit && takenOver {
				return offReservedFable(p, rec, model)
			}
			if busy {
				return target, "", errFableReserved
			}
		}
		st := p.fableStore()
		if st.Usable {
			held := explicit || rec.Wanted == "fable" || admitted
			if held || !p.roomOnDefault() {
				target.dir, key = paths.FableStoreDir(root), "fable"
				view = view.ForFable()
			}
		} else if explicit || rec.Wanted == "fable" {
			return target, "", cerr.Validation("the Fable store has no usable login (%s)", st.Reason)
		}
	}
	if source == target.dir && !explicit {
		return target, "", nil
	}
	login := p.login(key, view)
	if login.err != nil {
		return target, "", login.err
	}
	num, email, org, err := login.owner.of(wanted)
	if err != nil {
		return target, "", err
	}
	if key == "" && view.AccountKindFor(num) == "api_key" {
		return target, "", cerr.Validation("the default login holds the API key of Account-%s, on which no OAuth session is placed", num)
	}
	if limits, _ := modelLimitWindows(login.entry, model, view.Clk.Now()); len(limits) > 0 {
		if !p.leaving {
			return target, "", cerr.Validation("Account-%s has no remaining quota for this session", num)
		}
		target.spent = true
	}
	target.number, target.name = num, store.AccountNameFrom(login.data, num)
	if models, set := store.ModelsFrom(login.data, num); set && (model == "opus" || model == "fable") && !slices.Contains(models, model) {
		target.allocation = strings.Join(models, ", ")
	}
	return target, store.AccountIdentityDigest(email, org), nil
}

// errFableReserved: the Fable store is parked or its recovered login has a
// reader that is not this session's.
var errFableReserved = cerr.Validation("the Fable login is reserved for a parked or recovered native session")

// offReservedFable is where a session goes that took over a reserved Fable
// store's reader in-process: the default login, else the first enabled own
// login whose account holds model in its allocation and has room for it.
// Else it keeps its place.
func offReservedFable(p *placementInputs, rec *reporting.SessionLink, model string) (mythosPlacement, string, error) {
	if def, identity, err := sessionDestination(p, rec, "default", model, false); err == nil {
		return def, identity, nil
	}
	view := p.view
	data, err := view.SequenceForUpdate()
	if err != nil {
		return mythosPlacement{}, "", errFableReserved
	}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		dir, ok := view.OwnLoginSignedIn(data, num)
		if models, set := store.ModelsFrom(data, num); !ok || set && !slices.Contains(models, model) {
			continue
		}
		_, email, org, err := view.ResolveAccountFrom(data, num)
		if err != nil {
			continue
		}
		entry := view.Usage.Entries(map[string]usage.Identity{num: {Email: email, OrgUUID: org}})[num]
		if limits, _ := modelLimitWindows(entry, model, view.Clk.Now()); len(limits) > 0 {
			continue
		}
		return mythosPlacement{dir: dir, number: num, name: store.AccountNameFrom(data, num)}, store.AccountIdentityDigest(email, org), nil
	}
	return mythosPlacement{}, "", errFableReserved
}

// ownLoginPlacement is the own login at dir as a placement while some OAuth
// account's own login it is, with its allocation question for model.
func ownLoginPlacement(view *store.Store, dir, model string) (mythosPlacement, bool) {
	data, err := view.SequenceForUpdate()
	if err != nil {
		return mythosPlacement{}, false
	}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if login, ok := view.OwnLoginSignedIn(data, num); ok && filepath.Clean(login) == filepath.Clean(dir) {
			stay := mythosPlacement{dir: dir, number: num, name: store.AccountNameFrom(data, num)}
			if models, explicit := store.ModelsFrom(data, num); explicit && !slices.Contains(models, model) {
				stay.allocation = strings.Join(models, ", ")
			}
			return stay, true
		}
	}
	return mythosPlacement{}, false
}

// mythosDefaultFallback is the default login for a new Mythos session that no
// Mythos login has room for, while its account, verified from its credential,
// is an enabled OAuth account that runs Mythos, holds Mythos in its
// allocation and has Mythos room. The session counts as Mythos demand there.
func mythosDefaultFallback(p *placementInputs) (mythosPlacement, bool) {
	view := p.view
	login := p.login("", view)
	if login.err != nil {
		return mythosPlacement{}, false
	}
	num, _, _, err := login.owner.of("default")
	if err != nil || view.AccountKindFor(num) != "oauth" || !view.MythosFor(login.data, num) || !allocatedMythos(login.data, num) || login.entry.TokenDead() {
		return mythosPlacement{}, false
	}
	if limits, _ := modelLimitWindows(login.entry, mythosFamily, view.Clk.Now()); len(limits) > 0 {
		return mythosPlacement{}, false
	}
	return mythosPlacement{dir: view.DefaultProfileDir(), number: num, name: store.AccountNameFrom(login.data, num), shared: true}, true
}

// readyMythosLogin is dir as a placement while it is a ready Mythos login,
// with its allocation question for model.
func readyMythosLogin(view *store.Store, dir, model string) (mythosPlacement, bool) {
	data, err := view.SequenceForUpdate()
	if err != nil {
		return mythosPlacement{}, false
	}
	for _, n := range data.Sequence {
		num := strconv.Itoa(n)
		if login, ready := view.MythosLoginReady(data, num); ready && filepath.Clean(login) == filepath.Clean(dir) {
			stay := mythosPlacement{dir: dir, number: num, name: store.AccountNameFrom(data, num)}
			if models, explicit := store.ModelsFrom(data, num); explicit && !slices.Contains(models, model) {
				stay.allocation = strings.Join(models, ", ")
			}
			return stay, true
		}
	}
	return mythosPlacement{}, false
}

// loginOwner is the account a login's credential names, as placement judges
// it; of says which login was asked about.
type loginOwner struct {
	num, email, org string
	unverified      bool
	err             error
}

func (o loginOwner) verified() bool { return !o.unverified && o.err == nil }

func (o loginOwner) of(wanted string) (num, email, org string, err error) {
	switch {
	case o.unverified:
		return "", "", "", cerr.Validation("cannot verify the current %s login for the session", wanted)
	case o.err != nil:
		return "", "", "", o.err
	}
	return o.num, o.email, o.org, nil
}

// verifiedLoginOwner is the enabled account whose login view's store holds,
// resolved from the credential itself: neither the shared config nor the
// last install is evidence enough.
func verifiedLoginOwner(view *store.Store, data *store.SequenceData) loginOwner {
	owner := view.ResolveOwnerSlot(data)
	if owner.Slot == "" || view.AccountKindFor(owner.Slot) == "oauth" && (owner.Source == store.SourceConfig || owner.Source == store.SourceLastInstall) {
		return loginOwner{unverified: true}
	}
	num, email, org, err := view.ResolveAccountFrom(data, owner.Slot)
	if err != nil {
		return loginOwner{err: err}
	}
	if store.DisabledFrom(data, num) {
		return loginOwner{err: cerr.Validation("Account-%s is disabled", num)}
	}
	return loginOwner{num: num, email: email, org: org}
}

func checkLinkedSession(id, model, actor string, wait bool) string {
	sw, err := newSwitcher(store.Options{Stderr: io.Discard})
	if err != nil {
		return err.Error()
	}
	result, err := placeSession(sw, id, sessionLinkPath, model, "", false, wait, actor)
	if err != nil {
		return err.Error()
	}
	return result.line
}

func explicitSessionModel(store, family string) string {
	if store != "default" {
		return store
	}
	if reporting.SessionLoginForFamily(family) == "default" {
		return family
	}
	return ""
}

// sessionMoveChoices previews explicit use against the current binding. The command
// checks it again under both store locks when the operator chooses a destination.
func sessionMoveChoices(sw *core.Switcher, id string) ([]string, error) {
	return placementFor(sw.Store, false).moveChoices(id)
}

// moveChoices is sessionMoveChoices on p's inputs.
func (p *placementInputs) moveChoices(id string) ([]string, error) {
	if !sessionUUID.MatchString(id) {
		return nil, cerr.AccountNotFound("session has no linked login binding")
	}
	view := p.view
	rec, err := p.sessionLink(id)
	if err != nil {
		return nil, err
	}
	rec.ResumeMythos = ""
	choices := []string{}
	var diagnostics, reasons []error
	seen := make(map[string]bool)
	for _, dest := range []string{"mythos", "fable", "default"} {
		target, _, err := sessionDestination(p, &rec, dest, explicitSessionModel(dest, rec.Family), true)
		if err == nil {
			if target.dir == rec.Target {
				continue
			}
			err = reporting.SessionTargetAvailable(view.BackupDir(), rec.Target, target.dir)
		}
		if err != nil {
			if errors.Is(err, reporting.ErrSessionRefreshing) {
				return nil, err // The source lock blocks every destination.
			}
			if seen[err.Error()] {
				continue
			}
			seen[err.Error()] = true
			reasons = append(reasons, err)
			if cerr.TypeName(err) != string(cerr.KindValidation) && !errors.Is(err, errNoMythosQuota) && !errors.Is(err, errNoMythosLogin) {
				diagnostics = append(diagnostics, err)
			}
			continue
		}
		choices = append(choices, dest)
	}
	if len(choices) == 0 {
		return choices, errors.Join(reasons...)
	}
	return choices, errors.Join(diagnostics...)
}
