//go:build linux

// addtoken.go — AddAccountFromToken: register a raw OAuth setup-token or a
// managed sk-ant-api… API key as a new account with no Anthropic API calls.
//
// Implements add_account_from_token: token acquisition ("-"/getpass),
// email defaulting to <label>-<slot>@token.local, the cross-kind collision guard,
// the kind-specific credential payload and the shared config blob (org fields
// JSON null in the blob but "" in the sequence record), refresh-in-
// place, and new/slotted add with displace/migrate.
//
// The roster discipline mirrors add.go: ONE read, taken inside the store
// FileLock through store.WithRosterLocked (absent → an empty roster; present but
// unparseable → refuse rather than overwrite records whose backups nothing else
// names). That single roster decides the placeholder email's slot, the
// auto-assigned slot and the cross-kind collision check, and is the object every
// WriteSequence below commits — nothing re-fetches it mid-flight, so no two of
// those decisions can answer from different rosters, and no other tycswap can
// commit between the read and the writes for this call's commit to erase.
//
// The overwrite confirmation is asked before the lock and its premise
// re-validated inside it (add.go's confirmDisplacement / revalidateDisplacement,
// shared verbatim). Token acquisition — a getpass prompt or a stdin read — also
// stays outside: it happens before any store work at all. The cross-kind
// collision is the one guard answered twice: once before that question, so a
// refusal never arrives after the user has authorized destroying a slot, and
// once inside the locked span, which is the answer that binds.
package lifecycle

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/tyclab/tycswap/internal/ccsettings"
	"github.com/tyclab/tycswap/internal/cerr"
	"github.com/tyclab/tycswap/internal/credstore"
	"github.com/tyclab/tycswap/internal/printer"
	"github.com/tyclab/tycswap/internal/store"
	"github.com/tyclab/tycswap/internal/termsafe"
)

// TokenOnCommandLineWarning is printed when add-token is given the token as an
// argument: argv is readable by every local user through ps, and the shell
// keeps it in its history.
const TokenOnCommandLineWarning = "Warning: a token on the command line is visible to other local users (ps) " +
	"and stays in your shell history; prefer 'tycswap add-token' (prompt) or 'tycswap add-token -' (stdin)."

// AddAccountFromToken registers token as a managed account. token
// "-" reads one stdin line; "" prompts securely. email nil/"" defaults to a
// slot-unique placeholder. slotArg nil auto-assigns.
func AddAccountFromToken(s *store.Store, token string, email, slotArg *string, assumeYes bool) error {
	return AddAccountFromTokenWithBaseURL(s, token, "", email, slotArg, assumeYes)
}

// With a baseURL the token is an API key whatever its shape (gateways mint their own); a refresh without a URL removes it.
func AddAccountFromTokenWithBaseURL(s *store.Store, token, baseURL string, email, slotArg *string, assumeYes bool) error {
	return addToken(s, token, baseURL, email, slotArg, assumeYes, nil)
}

// AddTokenNoting is AddAccountFromTokenWithBaseURL that also returns the
// no-start line it printed, "" for none, for a caller that shows it itself.
func AddTokenNoting(s *store.Store, token, baseURL string, email, slotArg *string, assumeYes bool) (string, error) {
	var hint string
	err := addToken(s, token, baseURL, email, slotArg, assumeYes, &hint)
	return hint, err
}

func addToken(s *store.Store, token, baseURL string, email, slotArg *string, assumeYes bool, noted *string) error {
	if baseURL != "" {
		v, err := ccsettings.ValidateBaseURL(baseURL)
		if err != nil {
			return cerr.Validation("Invalid --base-url: %v", err)
		}
		baseURL = v
	}
	switch token {
	case "-":
		line, _ := ActivePrompter.StdinLine()
		token = line
	case "":
		line, _ := ActivePrompter.Secret("Token: ")
		token = line
	default:
		emitWarning(TokenOnCommandLineWarning)
	}

	token = trimSpace(token)
	if token == "" {
		return cerr.Validation("Token cannot be empty")
	}

	isAPIKey := credstore.LooksLikeAPIKey(token)
	if baseURL != "" {
		// The key for an endpoint: an API key whatever it looks like, and one
		// that must survive being written into settings.json and sent as a
		// header.
		v, err := ccsettings.ValidateToken(token)
		if err != nil {
			return cerr.Validation("Invalid key for --base-url: %v", err)
		}
		token, isAPIKey = v, true
	}

	emailVal := ""
	if email != nil {
		emailVal = *email
	}
	if emailVal != "" && !validateEmail(emailVal) {
		return cerr.Validation("Invalid email format: %s", emailVal)
	}

	if err := s.SetupDirectories(); err != nil {
		return err
	}

	// slot resolution (Python slot is int|None).
	var slotPtr *int
	if slotArg != nil {
		n, err := strconv.Atoi(trimSpace(*slotArg))
		if err != nil {
			return cerr.Config("Slot number must be >= 1")
		}
		slotPtr = &n
	}
	// A pure argument check, settled before anything is asked: the locked body
	// rejects it too, but prompting first would ask the user to authorize
	// overwriting a slot the command is about to refuse.
	if slotPtr != nil && *slotPtr < 1 {
		return cerr.Config("Slot number must be >= 1")
	}

	// The confirmation, outside the lock the commit below holds. Whenever a slot
	// was named the identity being added is known without the roster — an
	// explicit --email, or the default e-mail placeholder, which is a pure function of that
	// slot number. The roster-derived placeholder belongs to the no-slot path,
	// where the question is unreachable.
	confirmEmail := emailVal
	if confirmEmail == "" && slotPtr != nil {
		confirmEmail = tokenPlaceholderEmail(isAPIKey, *slotPtr)
	}

	// The cross-kind collision is settled before the question, so the user is never asked to authorize an already refused add.
	// Advisory only: the check inside the locked span below is the guarantee.
	if slotPtr != nil && !assumeYes {
		if err := rejectCrossKindCollisionEarly(s, confirmEmail, isAPIKey); err != nil {
			return err
		}
	}

	confirmed, cancelled, err := confirmDisplacement(s, slotPtr, assumeYes, confirmEmail, "")
	if err != nil || cancelled {
		return err
	}

	var renumbered map[string]string
	var stored string
	if err := withRosterForDisplacing(s, slotPtr, confirmEmail, "", func(data *store.SequenceData, emptyFable func(string) error) error {
		// Email defaulting: note this may assign slotPtr for the
		// placeholder, from the roster this call commits.
		if emailVal == "" {
			if slotPtr == nil {
				n := s.NextAccountNumberFrom(data)
				slotPtr = &n
			}
			emailVal = tokenPlaceholderEmail(isAPIKey, *slotPtr)
		}

		if err := rejectCrossKindCollision(s, data, emailVal, isAPIKey); err != nil {
			return err
		}

		var credentials string
		if isAPIKey {
			credentials = token // raw key stored verbatim.
		} else {
			credentials = setupTokenCredentials(token)
		}
		config := tokenConfigBlob(emailVal)

		// Refresh-in-place: no slot and identity (email, "") exists.
		if slotPtr == nil {
			if accountNum := s.FindAccountSlot(data, emailVal, ""); accountNum != "" {
				stored = accountNum
				return addTokenRefreshInPlace(s, data, accountNum, emailVal, credentials, config, isAPIKey, baseURL)
			}
		}

		var (
			accountNum   string
			displaceSlot *displaceInfo
			migrateFrom  string
		)

		if slotPtr != nil {
			if *slotPtr < 1 {
				return cerr.Config("Slot number must be >= 1")
			}
			accountNum = strconv.Itoa(*slotPtr)

			if old := s.FindAccountSlot(data, emailVal, ""); old != "" && old != accountNum {
				migrateFrom = old
			}

			d, err := revalidateDisplacement(data, accountNum, emailVal, "", confirmed, assumeYes)
			if err != nil {
				return err
			}
			displaceSlot = d
		} else {
			accountNum = strconv.Itoa(s.NextAccountNumberFrom(data))
		}

		metadata := accountMetadata(s, data, emailVal, "")

		// Each branch mutates and commits the locked roster: the occupancy it was
		// decided from is the occupancy it is written into.
		if err := refuseLiveSessions(s, data, displaceSlot, migrateFrom); err != nil {
			return err
		}
		if displaceSlot != nil {
			if err := emptyFable(displaceSlot.num); err != nil {
				return err
			}
		}
		displaceFable, followFable, err := reslotFableLogins(s, data, displaceSlot, migrateFrom, accountNum, emailVal)
		if err != nil {
			return err
		}
		if displaceSlot != nil {
			if err := s.DeleteAccountFiles(displaceSlot.num, displaceSlot.email); err != nil {
				return err
			}
			if err := displaceFable(); err != nil {
				return err
			}
			if err := deleteMythosLogin(s, displaceSlot.email, displaceSlot.org); err != nil {
				return err
			}
			if n, ok := parseSlot(displaceSlot.num); ok {
				data.Sequence = removeInt(data.Sequence, n)
			}
			delete(data.Accounts, displaceSlot.num)
			if err := s.WriteSequence(data); err != nil {
				return err
			}
			afterDisplace()
		}

		if migrateFrom != "" {
			rec, _ := recordAt(data, migrateFrom)
			oldEmail := ""
			if rec != nil {
				oldEmail = rec.str("email")
			}
			if err := s.DeleteAccountFiles(migrateFrom, oldEmail); err != nil {
				return err
			}
			if n, ok := parseSlot(migrateFrom); ok {
				data.Sequence = removeInt(data.Sequence, n)
			}
			delete(data.Accounts, migrateFrom)
			if err := s.WriteSequence(data); err != nil {
				return err
			}
		}

		if err := s.WriteAccountCredentials(accountNum, emailVal, credentials); err != nil {
			return err
		}
		if err := s.WriteAccountConfig(accountNum, emailVal, config); err != nil {
			return err
		}
		clearDeadToken(s, accountNum, emailVal, "")
		stored = accountNum

		rec := newRecord()
		rec.set("email", emailVal)
		rec.set("uuid", "")
		rec.set("organizationUuid", "")
		rec.set("organizationName", "")
		rec.set("added", timestamp(s))
		carryAccountMetadata(rec, metadata)
		if isAPIKey {
			rec.set("kind", "api_key")
		}
		if baseURL != "" {
			rec.set("baseUrl", baseURL)
		}
		if err := putRecord(data, accountNum, rec); err != nil {
			return err
		}
		slotInt, _ := parseSlot(accountNum)
		if !containsInt(data.Sequence, slotInt) {
			data.Sequence = append(data.Sequence, slotInt)
			sort.Ints(data.Sequence)
		}
		data.LastUpdated = timestamp(s)
		if err := s.WriteSequence(data); err != nil {
			return err
		}
		followFable()
		if migrateFrom != "" {
			renumbered = map[string]string{migrateFrom: accountNum}
		}

		sourceLabel := "token"
		if isAPIKey {
			sourceLabel = "API key"
		}
		if baseURL != "" {
			sourceLabel += " for " + termsafe.Strip(ccsettings.Host(baseURL))
		}
		if s.Log != nil {
			s.Log.Infof("Added account %s from %s: %s", accountNum, sourceLabel, emailVal)
		}
		if migrateFrom != "" {
			emitLine(printer.Dimmed(fmt.Sprintf("Moved from slot %s → %s", migrateFrom, accountNum)))
		}
		emitLine(printer.Accent("Added") + " Account " + accountNum + ": " + emailVal + " " +
			printer.Muted("[personal]") + " " + printer.Muted("(from "+sourceLabel+")"))
		if !isAPIKey && metadata == nil {
			if hint := noStartHint(data, accountNum); hint != "" {
				emitLine(hint)
				if noted != nil {
					*noted = hint
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	clearRejection(s, stored)
	renumberFableState(s, renumbered)
	return nil
}

func tokenPlaceholderEmail(isAPIKey bool, slot int) string {
	label := "setup-token"
	if isAPIKey {
		label = "api-key"
	}
	return fmt.Sprintf("%s-%d@token.local", label, slot)
}

// addTokenRefreshInPlace refreshes a managed identity in place. The record's baseUrl is set exactly
// as given: the account is the key and the endpoint it was
// re-added with, so a refresh without a URL removes one it had.
func addTokenRefreshInPlace(s *store.Store, data *store.SequenceData, accountNum, email, credentials, config string, isAPIKey bool, baseURL string) error {
	rec, present := recordAt(data, accountNum)
	if !present {
		return cerr.Config("Existing account metadata for %s is inconsistent", email)
	}
	hadBaseURL := rec.str("baseUrl") != ""
	if err := s.WriteAccountCredentials(accountNum, email, credentials); err != nil {
		return err
	}
	if err := s.WriteAccountConfig(accountNum, email, config); err != nil {
		return err
	}
	clearDeadToken(s, accountNum, email, "")
	if baseURL != "" {
		rec.set("baseUrl", baseURL)
	} else {
		rec.del("baseUrl")
	}
	if baseURL != "" || hadBaseURL {
		if err := putRecord(data, accountNum, rec); err != nil {
			return err
		}
	}
	data.LastUpdated = timestamp(s)
	if err := s.WriteSequence(data); err != nil {
		return err
	}
	kindLabel := "token"
	if isAPIKey {
		kindLabel = "API key"
	}
	endpointNote := ""
	switch {
	case baseURL != "":
		endpointNote = " " + printer.Muted("(endpoint "+termsafe.Strip(ccsettings.Host(baseURL))+")")
	case hadBaseURL:
		endpointNote = " " + printer.Muted("(endpoint removed)")
	}
	if s.Log != nil {
		s.Log.Infof("Updated %s for account %s: %s", kindLabel, accountNum, email)
	}
	emitLine(printer.Accent("Updated "+kindLabel) + " for Account " + accountNum + " (" + email + " " + printer.Muted("[personal]") + ")." + endpointNote)
	if cur, org, ok := s.GetCurrentAccount(); ok && s.FindAccountSlot(data, cur, org) == accountNum {
		// The live login still has the old key (and endpoint): only a switch
		// writes it, and a plain switch to the account in use is a no-op.
		emitLine(printer.Dimmed("Account " + accountNum + " is the live login; activate the new " + kindLabel +
			" with: tycswap switch " + accountNum + " --force"))
	}
	return nil
}

// rejectCrossKindCollisionEarly answers the cross-kind collision ahead of the overwrite question,
// against a roster of its own. That roster is read the way every other advisory
// occupancy read is — classified and backfilled, under a lock it does not hold
// across the question — because the guard matches on the composite identity
// (email, organizationUuid): on a pre-v0.6.0 roster an un-backfilled record's
// absent org field would make this read match slots the locked check does not,
// and a fail-fast that disagrees with the guarantee refuses adds that are legal.
func rejectCrossKindCollisionEarly(s *store.Store, email string, isAPIKey bool) error {
	var advisory *store.SequenceData
	if err := s.WithRosterLocked(func(data *store.SequenceData) error {
		advisory = data
		return nil
	}); err != nil {
		return err
	}
	return rejectCrossKindCollision(s, advisory, email, isAPIKey)
}

// Answers from the caller's roster, so the slot inspected for a kind is the slot then overwritten.
func rejectCrossKindCollision(s *store.Store, data *store.SequenceData, email string, isAPIKey bool) error {
	slot := s.FindAccountSlot(data, email, "")
	if slot == "" {
		return nil
	}
	// The kind comes from that roster's own record, not from store.AccountKindFor
	// — that reads the file again, and a slot whose kind is read from one roster
	// and overwritten in another is the collision this guard exists to prevent.
	existingKind := "oauth"
	if rec, ok := recordAt(data, slot); ok && rec.str("kind") == "api_key" {
		existingKind = "api_key"
	}
	newKind := "oauth"
	if isAPIKey {
		newKind = "api_key"
	}
	if existingKind != newKind {
		existingLabel := "OAuth"
		if existingKind == "api_key" {
			existingLabel = "API-key"
		}
		newLabel := "OAuth"
		if isAPIKey {
			newLabel = "API-key"
		}
		return cerr.Validation(
			"'%s' already exists as an %s account (slot %s); cannot add it as an %s account. Pass a distinct --email.",
			email, existingLabel, slot, newLabel)
	}
	return nil
}
