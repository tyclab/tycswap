//go:build linux

package cli

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/core"
	"github.com/tyclab/tycswap/internal/paths"
	"github.com/tyclab/tycswap/internal/reporting"
	"github.com/tyclab/tycswap/internal/settings"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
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
		err = startSessionAsker(*result.question)
	}
	return result, err
}

func evaluateSessionPlacement(sw *core.Switcher, id, path, reportedModel, requested string, observe, wait bool, expected, actor string) (sessionMoveResult, error) {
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
			source.LaunchDefault = startFamilyIsDefault()
			if digest := os.Getenv(recoveredFableEnv); validMythosDigest(digest) {
				source.FableBinding = "fable/" + digest
			}
		}
		repair = append(repair, source)
	}
	err := reporting.MoveSessionLink(sw.Store, actor, id, path, wait, func(locked *store.Store, rec *reporting.SessionLink) error {
		// A waiting move can retry after a client refresh. Each attempt produces its own result.
		result = sessionMoveResult{}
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
		if err != nil {
			if explicit || expected != "" {
				return err
			}
			rec.Question = ""
			result.line = err.Error()
			rec.LastMoveDeferral = result.line
			return nil
		}
		if target.dir == "" {
			target.dir = rec.Target
		}
		if target.dir != rec.Target && !explicit && target.allocation != "" {
			fingerprint := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{rec.Token, rec.Target, model, target.dir, target.number, identity, target.name, target.allocation}, "\x00"))))
			prefix := fingerprint + "/"
			if expected != "" && !strings.HasPrefix(expected, prefix) {
				return errors.New("the account or allocation changed while awaiting the placement answer")
			}
			if !(strings.HasPrefix(rec.Question, prefix) && strings.HasSuffix(rec.Question, "/approved")) {
				result.line = "Waiting for the allocation decision for this " + model + " session."
				if !strings.HasPrefix(rec.Question, prefix) {
					rec.Question = prefix + rand.Text()
				}
				if reason := allocationDeferral(rec.Question, model); reason != "" {
					result.line = reason
				} else {
					result.question = &sessionQuestion{
						id: rec.ID, path: filepath.Join(view.BackupDir(), "links", rec.Token), model: reportedModel, placementModel: model, claim: rec.Question, actor: actor,
						text: fmt.Sprintf("Use %s’s shared quota for this %s session? It is allocated to %s.", termsafe.Strip(target.name), model, target.allocation),
					}
				}
				rec.LastMoveDeferral = result.line
				return nil
			}
		} else if expected != "" {
			return errors.New("the placement changed while awaiting the answer")
		}
		rec.Target, rec.Question, rec.ResumeMythos = target.dir, "", ""
		rec.Placed, rec.MythosFallback = true, target.fallback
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
	}, repair...)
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

func answerSessionQuestion(sw *core.Switcher, q sessionQuestion, granted bool, answerErr error) error {
	answer := "/approved"
	if answerErr != nil {
		answer = "/unanswered"
	} else if !granted {
		answer = "/declined"
	}
	err := reporting.MoveSessionLink(sw.Store, q.actor, q.id, q.path, false, func(_ *store.Store, rec *reporting.SessionLink) error {
		if rec.Question != q.claim || rec.Family != reporting.ClaudeFamily(q.model) {
			return errors.New("the session changed while awaiting the placement answer")
		}
		rec.Question += answer
		if reason := allocationDeferral(answer, q.placementModel); reason != "" {
			rec.LastMoveDeferral = reason
		}
		return nil
	})
	if err != nil || answer != "/approved" {
		return err
	}
	_, err = evaluateSessionPlacement(sw, q.id, q.path, q.model, "", false, false, q.claim+answer, q.actor)
	return err
}

func sessionDestination(p *placementInputs, rec *reporting.SessionLink, wanted, model string, explicit bool) (mythosPlacement, string, error) {
	view := p.view
	root, source := view.BackupDir(), rec.Target
	var target mythosPlacement
	if wanted == mythosFamily {
		var err error
		// Unreadable settings place with the defaults.
		set := settings.Load(root)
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
			if mythosLoginIsReady(view, source) {
				return mythosPlacement{dir: source, fallback: true}, source, nil
			}
		}
		if err == nil && recorded != nil {
			target.notice = "the recorded Mythos login is unavailable: " + recorded.Error()
		}
		return target, target.dir, err
	}
	target.dir = view.DefaultProfileDir()
	key := ""
	if wanted == "fable" {
		if source != paths.FableStoreDir(root) {
			// A running session cannot take ownership of a login reserved for native recovery.
			parked, err := store.FableAllocationParked(root)
			if err != nil {
				return target, "", err
			}
			readers, err := store.ReadFableReaders(root)
			if err != nil {
				return target, "", err
			}
			if parked || readers.InUse() {
				return target, "", cerr.Validation("the Fable login is reserved for a parked or recovered native session")
			}
			if readers.Identity != "" {
				busy, err := view.FableStoreBusy()
				if err != nil {
					return target, "", err
				}
				if busy {
					return target, "", cerr.Validation("the Fable login is reserved for a parked or recovered native session")
				}
			}
		}
		st := p.fableStore()
		if st.Usable {
			held := explicit || rec.Wanted == "fable"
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

// mythosLoginIsReady: dir is a ready Mythos login.
func mythosLoginIsReady(view *store.Store, dir string) bool {
	data, err := view.SequenceForUpdate()
	if err != nil {
		return false
	}
	for _, n := range data.Sequence {
		if login, ready := view.MythosLoginReady(data, strconv.Itoa(n)); ready && filepath.Clean(login) == filepath.Clean(dir) {
			return true
		}
	}
	return false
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
